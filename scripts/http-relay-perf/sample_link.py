"""Timing and per-connection wire counters on the isolated segmented fixture."""
import bisect
import ctypes
import json
import os
import signal
import socket
import struct
import sys
import time
from pathlib import Path


def checksum(data):
    total = sum(struct.unpack(f"!{len(data)//2}H", data))
    total = (total & 65535) + (total >> 16)
    return ~(total + (total >> 16)) & 65535


def rtt(target, timeout=1.5):
    result = []
    identifier = os.getpid() & 65535
    with socket.socket(socket.AF_INET, socket.SOCK_RAW, socket.IPPROTO_ICMP) as sock:
        for seq in range(5):
            body = b"NRE-RTT!"
            prefix = struct.pack("!BBHHH", 8, 0, 0, identifier, seq)
            header = struct.pack("!BBHHH", 8, 0, checksum(prefix+body), identifier, seq)
            start = time.monotonic()
            sock.sendto(header+body, (target, 0))
            delay = None
            while time.monotonic() < start + timeout:
                sock.settimeout(max(.001, start + timeout - time.monotonic()))
                try:
                    packet, peer = sock.recvfrom(512)
                except socket.timeout:
                    break
                offset = (packet[0] & 15) * 4
                if peer[0] == target and packet[offset] == 0 and packet[offset+4:offset+8] == prefix[4:8]:
                    delay = (time.monotonic()-start)*1000
                    break
            result.append(delay)
    print(json.dumps(result))


class SequenceBytes:
    def __init__(self):
        self.ranges = []
        self.end = None

    def add(self, start, size):
        if self.end is not None:
            start = self.end + ((start - self.end + (1 << 31)) % (1 << 32)) - (1 << 31)
        end = start + size
        self.end = end if self.end is None else max(self.end, end)
        i = bisect.bisect_left(self.ranges, (start,))
        if i and self.ranges[i-1][1] >= start:
            i -= 1
        j = i
        while j < len(self.ranges) and self.ranges[j][0] <= end:
            start = min(start, self.ranges[j][0])
            end = max(end, self.ranges[j][1])
            j += 1
        self.ranges[i:j] = [(start, end)]

    def total(self):
        return sum(end-start for start, end in self.ranges)


def capture_buffers(sock, left, right):
    # The entry also forwards large bursts out its healthy interface. Drop
    # unrelated frames in the socket filter before they reach the observer
    # queue, and retain only the header prefix used by the counters.
    class Filter(ctypes.Structure):
        _fields_ = [("code", ctypes.c_ushort), ("jt", ctypes.c_ubyte),
                    ("jf", ctypes.c_ubyte), ("k", ctypes.c_uint32)]

    class Program(ctypes.Structure):
        _fields_ = [("length", ctypes.c_ushort), ("ops", ctypes.POINTER(Filter))]

    ip_left = int.from_bytes(socket.inet_aton(left), "big")
    ip_right = int.from_bytes(socket.inet_aton(right), "big")
    ld_word, jump_equal, ret = 0x20, 0x15, 0x06
    instructions = [(ld_word, 0, 0, 12),
                    (jump_equal, 0, 2, ip_left), (ld_word, 0, 0, 16), (jump_equal, 3, 4, ip_right),
                    (jump_equal, 0, 3, ip_right), (ld_word, 0, 0, 16), (jump_equal, 0, 1, ip_left),
                    (ret, 0, 0, 96), (ret, 0, 0, 0)]
    array = (Filter * len(instructions))(*(Filter(*row) for row in instructions))
    sock.setsockopt(socket.SOL_SOCKET, 26, bytes(Program(len(array), array)))  # SO_ATTACH_FILTER
    try:
        sock.setsockopt(socket.SOL_SOCKET, 33, 8 << 20)  # Linux SO_RCVBUFFORCE, private socket only
    except PermissionError:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF, 8 << 20)
    return sock.getsockopt(socket.SOL_SOCKET, socket.SO_RCVBUF)


def observe(left, right, service_port, destination, trigger=None, native_ready=None):
    # Only packet headers are read. Results identify synthetic 5-tuples and
    # ciphertext/transport volumes; application-level offsets are checked at the endpoints.
    done = False

    def stop(_signum, _frame):
        nonlocal done
        done = True

    signal.signal(signal.SIGTERM, stop)
    results, unique, choices = {}, {}, {}
    armed = native_ready is None
    previous = {}
    survivor_keys = set()
    cut_baseline = None
    cut_key = None
    next_poll = 0

    ips = {socket.inet_aton(left), socket.inet_aton(right)}
    with socket.socket(socket.AF_PACKET, socket.SOCK_DGRAM, socket.htons(0x0003)) as sock:
        buffer_bytes = capture_buffers(sock, left, right)
        sock.bind(("data0", 0x0003))
        sock.settimeout(.12)
        destination.write_text("{}\n")
        while True:
            try:
                packet, peer = sock.recvfrom(128)
            except socket.timeout:
                if done:
                    break
                continue
            if peer[1] != 0x0800 or len(packet) < 28 or {packet[12:16], packet[16:20]} != ips:
                continue
            proto = packet[9]
            off = (packet[0] & 15)*4
            if proto not in (6, 17) or len(packet) < off+8:
                continue
            src, dst = struct.unpack_from("!HH", packet, off)
            if service_port not in (src, dst):
                continue
            header = (packet[off+12] >> 4)*4 if proto == 6 else 8
            length = struct.unpack_from("!H", packet, 2)[0] - off - header
            if length <= 0:
                continue
            source = socket.inet_ntoa(packet[12:16])
            target = socket.inet_ntoa(packet[16:20])
            key = f"{'tcp' if proto == 6 else 'udp'} {source}:{src} -> {target}:{dst}"
            now = time.monotonic_ns()
            entry = results.setdefault(key, {"firstNs":now, "packetsWithPayload":0, "wirePayloadBytes":0})
            entry["lastNs"] = now
            entry["packetsWithPayload"] += 1
            entry["wirePayloadBytes"] += length
            if proto == 6:
                seq = struct.unpack_from("!I", packet, off+4)[0]
                if key not in unique:
                    unique[key] = SequenceBytes()
                unique[key].add(seq, length)
            if native_ready is not None and now >= next_poll:
                next_poll = now + 20_000_000
                if not armed and native_ready.exists():
                    armed = True
                    previous = {k:v.total() for k,v in unique.items()}
                cut = native_ready.parent/"outage-restored.json"
                if survivor_keys and cut_baseline is None and cut.exists():
                    cut_baseline = {k:unique[k].total() for k in survivor_keys if k != cut_key}
            if cut_baseline is not None and key in cut_baseline:
                delta = unique[key].total() - cut_baseline[key]
                if delta >= 16384:
                    survivor = native_ready.parent/"surviving-flow.json"
                    tmp=survivor.with_suffix(".tmp")
                    tmp.write_text(json.dumps({"flow":key,"uniqueBytesAfterCut":delta,"sampleNs":now}))
                    tmp.replace(survivor)
                    cut_baseline = {}
            if armed and trigger and source == right and src == service_port:
                volume = unique[key].total() if proto == 6 else entry["wirePayloadBytes"]
                if volume - previous.get(key,0) >= 16384:
                    choices[key] = {"protocol": "tcp" if proto == 6 else "udp", "server": right,
                                    "client": left, "port": src, "clientPort": dst, "wireBytes": volume}
                if len(choices) >= 2 and volume - previous.get(key,0) >= 65536:
                    temp = trigger.with_suffix(".tmp")
                    survivor_keys=set(choices)
                    cut_key=key
                    temp.write_text(json.dumps({**choices[key],"cutFlow":key,
                        "preexistingPayloadFlows":sorted(survivor_keys)}))
                    temp.replace(trigger)
                    trigger = None
        _, dropped = struct.unpack("=II", sock.getsockopt(263, 6, 8))
    for key, ranges in unique.items():
        results[key]["distinctTCPSequenceBytes"] = ranges.total()
    destination.write_text(json.dumps({"directions":results, "observerDrops":dropped, "receiveBufferBytes":buffer_bytes},indent=2)+"\n")


if __name__ == "__main__":
    if sys.argv[1] == "rtt":
        rtt(sys.argv[2], float(sys.argv[3]) if len(sys.argv) > 3 else 1.5)
    elif sys.argv[1] == "observe":
        observe(sys.argv[2], sys.argv[3], int(sys.argv[4]), Path(sys.argv[5]),
                Path(sys.argv[6]) if len(sys.argv) > 6 else None,
                Path(sys.argv[7]) if len(sys.argv) > 7 else None)
    else:
        sys.exit("expected rtt or observe")
