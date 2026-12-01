"""Finite, verifiable HTTP and half-closed TCP transfers for segmented.py."""
import contextlib
import hashlib
import http.client
import http.server
import json
import os
import re
import socket
import socketserver
import ssl
import sys
import threading
import time
import traceback
import urllib.parse
from pathlib import Path


def file_digest(path):
    with path.open("rb") as source:
        digest = hashlib.sha256()
        for chunk in iter(lambda: source.read(1 << 20), b""):
            digest.update(chunk)
        return digest.hexdigest()


def generate_media(path, size):
    # Different blocks have different contents, including at aligned offsets.
    with path.open("xb") as f:
        for offset in range(0, size, 65536):
            f.write(hashlib.shake_256(offset.to_bytes(8, "big")).digest(min(65536, size - offset)))


def byte_range(header, size):
    if not header:
        return 0, size, 200
    match = re.fullmatch(r"bytes=(\d*)-(\d*)", header)
    if not match or not any(match.groups()):
        raise ValueError("invalid range")
    first, last = match.groups()
    if first:
        start = int(first)
        end = min(int(last) + 1, size) if last else size
    else:
        start, end = max(size - int(last), 0), size
    if not 0 <= start < end <= size:
        raise ValueError("unsatisfiable range")
    return start, end, 206


class Origin:
    def __init__(self, path):
        self.path = path
        self.size = path.stat().st_size
        self.etag = '"' + file_digest(path) + '"'
        self.lock = threading.Lock()
        self.events = []
        self.data = dict(httpAccepts=0, tcpAccepts=0, attempts=0, rejected=0,
                         active=0, peak=0, attemptedPeak=0, writtenBytes=0)

    def count(self, key, amount=1):
        with self.lock:
            self.data[key] += amount

    def event(self, name, **values):
        with self.lock:
            if len(self.events) < 512:
                self.events.append({"event": name, "timeNs": time.monotonic_ns(), **values})

    @contextlib.contextmanager
    def lease(self):
        with self.lock:
            d = self.data
            d["attempts"] += 1
            d["attemptedPeak"] = max(d["attemptedPeak"], d["active"] + 1)
            allowed = d["active"] == 0
            if allowed:
                d["active"] += 1
                d["peak"] = max(d["peak"], d["active"])
            else:
                d["rejected"] += 1
        try:
            yield allowed
        finally:
            if allowed:
                self.count("active", -1)

    def send(self, write, offset, length):
        self.event("writeStarted", offset=offset, length=length)
        with self.path.open("rb") as source:
            source.seek(offset)
            while length:
                chunk = source.read(min(65536, length))
                if not chunk:
                    raise OSError("fixture file was truncated")
                write(chunk)
                self.count("writtenBytes", len(chunk))
                length -= len(chunk)
        self.event("writeFinished")


class MediaHTTP(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def do_GET(self):
        self.serve_media(True)

    def do_HEAD(self):
        self.serve_media(False)

    def serve_media(self, body):
        origin = self.server.origin
        if urllib.parse.urlsplit(self.path).path != "/media":
            self.send_error(404)
            return
        request_range = self.headers.get("Range")
        if self.headers.get("If-Range", origin.etag) != origin.etag:
            request_range = None
        try:
            start, end, code = byte_range(request_range, origin.size)
        except ValueError:
            self.send_response(416)
            self.send_header("Content-Range", f"bytes */{origin.size}")
            self.send_header("Content-Length", "0")
            self.end_headers()
            return
        guard = origin.lease() if body else contextlib.nullcontext(True)
        with guard as allowed:
            if not allowed:
                self.send_error(403, "Only one active origin read is allowed")
                return
            self.send_response(code)
            self.send_header("Content-Type", os.environ.get("SAMPLE_MEDIA_TYPE", "application/octet-stream"))
            self.send_header("Accept-Ranges", "bytes")
            self.send_header("ETag", origin.etag)
            self.send_header("Content-Length", str(end - start))
            if code == 206:
                self.send_header("Content-Range", f"bytes {start}-{end - 1}/{origin.size}")
            self.end_headers()
            if body:
                try:
                    origin.send(self.wfile.write, start, end - start)
                except (BrokenPipeError, ConnectionResetError):
                    origin.event("writeDisconnected")
                    self.close_connection = True


class MediaTCP(socketserver.StreamRequestHandler):
    def handle(self):
        self.request.settimeout(20)
        # A reply is produced only after the target sees the client's FIN.
        if self.rfile.read(10) != b"NRE/1\n":
            return
        with self.server.origin.lease() as allowed:
            if allowed:
                self.server.origin.send(self.wfile.write, 0, self.server.origin.size)


class StatsHTTP(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        origin = self.server.origin
        with origin.lock:
            payload = json.dumps({**origin.data, "events": origin.events}).encode()
        self.send_response(200)
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)


class CountAccepts:
    def get_request(self):
        result = super().get_request()
        self.origin.count(self.accept_key)
        self.origin.event("accept", transport=self.accept_key, peer=str(result[1]))
        return result

    def shutdown_request(self, request):
        try:
            super().shutdown_request(request)
        finally:
            self.origin.event("socketClosed", transport=self.accept_key)


class CountedHTTP(CountAccepts, http.server.ThreadingHTTPServer):
    accept_key = "httpAccepts"


class CountedTCP(CountAccepts, socketserver.ThreadingTCPServer):
    allow_reuse_address = True
    daemon_threads = True
    accept_key = "tcpAccepts"


def run_origin(path):
    origin = Origin(path)
    with contextlib.ExitStack() as stack:
        for cls, port, handler in [(CountedHTTP, 9002, MediaHTTP), (CountedTCP, 9004, MediaTCP),
                                   (http.server.ThreadingHTTPServer, 9005, StatsHTTP)]:
            server = stack.enter_context(cls(("", port), handler))
            server.origin = origin
            threading.Thread(target=server.serve_forever, daemon=True).start()
        threading.Event().wait()


def read_chunks(read, size, expected, started, result):
    hasher = hashlib.sha256()
    first = previous = steady_start = None
    steady_bytes = count = gaps = 0
    longest = total_gap = 0.0
    try:
        while True:
            chunk = read(65536)
            now = time.monotonic()
            if not chunk:
                result["eofNs"] = time.monotonic_ns()
                break
            if first is None:
                first = now
            if previous is not None:
                gap = now - previous
                longest = max(longest, gap)
                if gap >= 0.5:
                    gaps += 1
                    total_gap += gap
            previous = now
            count += len(chunk)
            hasher.update(chunk)
            if count > size:
                raise ValueError("unexpected trailing bytes")
            if steady_start is None and count >= size // 4:
                steady_start, steady_bytes = now, count
        if count != size or hasher.hexdigest() != expected:
            raise ValueError(f"media length or SHA256 mismatch ({count} bytes)")
        result["complete"] = True
    finally:
        elapsed = time.monotonic() - started
        result.update(bytes=count, sha256=hasher.hexdigest(), seconds=elapsed,
                      firstBodyMs=(first - started) * 1000 if first else None,
                      verifiedBytes=count if result["complete"] else 0,
                      deliveryMiBps=count / elapsed / (1 << 20),
                      steadyMiBps=((count - steady_bytes) / (previous - steady_start) / (1 << 20)
                                   if steady_start and previous > steady_start else None),
                      gapsOver500ms=gaps, gapTotalMs=total_gap * 1000, maxGapMs=longest * 1000)


def run_client():
    url = urllib.parse.urlsplit(os.environ["SAMPLE_URL"])
    size = int(os.environ["SAMPLE_BYTES"])
    expected = os.environ["SAMPLE_SHA256"]
    timeout = int(os.environ["SAMPLE_TIMEOUT"])
    result = {"complete": False, "verifiedBytes": 0}
    started = time.monotonic()
    result["startNs"] = time.monotonic_ns()
    try:
        if url.scheme == "tcp":
            with socket.create_connection((url.hostname, url.port), timeout=timeout) as sock:
                sock.sendall(b"NRE/1\n")
                sock.shutdown(socket.SHUT_WR)
                read_chunks(sock.recv, size, expected, started, result)
        else:
            args = {"timeout": timeout}
            cls = http.client.HTTPConnection
            if url.scheme == "https":
                cls = http.client.HTTPSConnection
                args["context"] = ssl.create_default_context(cafile=os.environ["SAMPLE_CA_CERT"])
            with contextlib.closing(cls(url.hostname, url.port, **args)) as conn:
                conn.request("GET", url.path, headers={"Accept-Encoding": "identity"})
                response = conn.getresponse()
                result["headersMs"] = (time.monotonic() - started) * 1000
                if response.status != 200 or int(response.getheader("Content-Length", -1)) != size:
                    raise ValueError(f"unexpected HTTP response {response.status}, length {response.getheader('Content-Length')}")
                read_chunks(response.read1, size, expected, started, result)
    except Exception as exc:
        result["error"] = str(exc)
        traceback.print_exc()
    Path(os.environ["SAMPLE_RESULT"]).write_text(json.dumps(result, indent=2) + "\n")
    return 0 if result["complete"] else 1


if __name__ == "__main__":
    if sys.argv[1] == "origin":
        run_origin(Path(sys.argv[2]))
    elif sys.argv[1] == "client":
        sys.exit(run_client())
    else:
        sys.exit("expected origin or client")
