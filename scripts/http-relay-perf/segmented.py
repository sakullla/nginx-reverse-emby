#!/usr/bin/env python3
"""Run finite single-flow trials through production proxyperf modules in isolated Linux namespaces."""
import argparse
import contextlib
import json
import os
import platform
import re
import shutil
import signal
import statistics
import subprocess
import sys
import tempfile
import time
import uuid
from pathlib import Path

from sample_transfer import file_digest, generate_media

HERE = Path(__file__).resolve().parent
NODES = {"client": "10.77.0.1", "agent-a": "10.77.0.2", "relay-b": "10.77.0.3",
         "relay-c": "10.77.0.4", "origin": "10.77.0.5"}
SEGMENTS = {"client": ("client", "agent-a"), "relay": ("agent-a", "relay-b"),
            "relay2": ("relay-b", "relay-c")}
# One-way delay, one-way jitter, independent random loss per direction, aggregate per-direction rate.
PROFILES = {"healthy": (0, 0, 0, 30), "latency": (100, 10, 0, 30),
            "loss1": (100, 10, 1, 30), "loss3": (150, 25, 3, 20),
            "ultra800": (400, 15, 1, 24), "ultra1500": (750, 20, 1, 20),
            "ultra800-clean": (400,15,0,24), "ultra1500-clean": (750,20,0,20)}
TOPOLOGIES = ["direct", "single", "double"]


def execute(argv, **kwargs):
    p = subprocess.run([str(s) for s in argv], capture_output=True, text=True, **kwargs)
    if p.returncode:
        raise RuntimeError(f"{' '.join(map(str, argv))} exited {p.returncode}: {p.stderr.strip()}")
    return p.stdout


def save(path, value):
    path.write_text(json.dumps(value, indent=2, allow_nan=False) + "\n")


def terminate(proc):
    if proc.poll() is None:
        try:
            os.killpg(proc.pid, signal.SIGTERM)
        except ProcessLookupError:
            proc.wait()
            return
        try:
            proc.wait(timeout=3)
        except subprocess.TimeoutExpired:
            os.killpg(proc.pid, signal.SIGKILL)
            proc.wait()


class Network:
    def __init__(self, stack):
        self.stack = stack
        self.prefix = "nre-" + uuid.uuid4().hex[:10]
        self.switch = self.create("switch")
        self.ns = {}
        self.ports = {}
        self.features = {}
        self.ip(self.switch, "link", "add", "br0", "type", "bridge")
        self.ip(self.switch, "link", "set", "br0", "up")
        for idx, (node, addr) in enumerate(NODES.items()):
            ns = self.create(node)
            port = "p" + str(idx)
            self.ns[node], self.ports[node] = ns, port
            self.ip(self.switch, "link", "add", port, "type", "veth", "peer", "name", "data0", "netns", ns)
            self.ip(self.switch, "link", "set", port, "master", "br0")
            self.ip(ns, "address", "add", addr + "/24", "dev", "data0")
            self.ip(ns, "link", "set", "lo", "up")
            for namespace, interface in ((self.switch, port), (ns, "data0")):
                self.ip(namespace, "link", "set", interface, "mtu", "1500", "up")
                self.run(namespace, "ethtool", "-K", interface, "tso", "off", "gso", "off", "gro", "off")
                features = self.run(namespace, "ethtool", "-k", interface)
                link = json.loads(self.ip(namespace, "-j", "link", "show", "dev", interface))[0]
                if link["mtu"] != 1500:
                    raise RuntimeError(f"unexpected MTU {link['mtu']} on {namespace}/{interface}")
                observed = {"mtu": link["mtu"]}
                for feature in ("tcp-segmentation-offload", "generic-segmentation-offload",
                                "generic-receive-offload"):
                    if not re.search(r"^" + feature + ": off", features, re.M):
                        raise RuntimeError(f"{feature} still enabled on {namespace}/{interface}")
                    observed[feature] = "off"
                self.features[f"{namespace}/{interface}"] = observed

    def create(self, suffix):
        name = self.prefix + "-" + suffix
        execute(["ip", "netns", "add", name])
        self.stack.callback(execute, ["ip", "netns", "del", name])
        return name

    @staticmethod
    def ip(ns, *args):
        return execute(["ip", "-n", ns, *args])

    @staticmethod
    def run(ns, *args):
        return execute(["ip", "netns", "exec", ns, *args])

    def process(self, node, argv, env, logfile):
        stream = self.stack.enter_context(logfile.open("w"))
        p = subprocess.Popen(["ip", "netns", "exec", self.ns[node], *argv], env=env,
                             stdout=stream, stderr=subprocess.STDOUT, start_new_session=True)
        self.stack.callback(terminate, p)
        return p

    def shape(self, segment, profile, seed=None, require_seed=False):
        left, right = SEGMENTS[segment]
        delay, jitter, loss, rate = PROFILES[profile]
        seeds = {}
        for direction,(source, target) in enumerate([(left, right), (right, left)]):
            # Queue on the bridge's egress toward the receiver, downstream of
            # the sender's TCP stack. All data connections share one qdisc.
            port = self.ports[target]
            self.run(self.switch, "tc", "qdisc", "add", "dev", port, "root", "handle", "1:",
                     "prio", "bands", "2", "priomap", *(["0"] * 16))
            emulation = ["limit", "10000", "rate", f"{rate}mbit"]
            if delay:
                emulation += ["delay", f"{delay}ms", f"{jitter}ms"]
            if loss:
                emulation += ["loss", f"{loss}%"]
            qdisc = ["tc", "qdisc", "add", "dev", port, "parent", "1:2", "handle", "20:", "netem", *emulation]
            chosen = None if seed is None else (seed + direction) % (1 << 32)
            try:
                self.run(self.switch, *qdisc, *(["seed", str(chosen)] if chosen is not None else []))
                seeds[target] = {"applied":chosen}
            except RuntimeError as exc:
                if chosen is None or require_seed:
                    raise
                self.run(self.switch, *qdisc)
                seeds[target] = {"applied":None, "requested":chosen, "unsupported":str(exc)}

            self.run(self.switch, "tc", "filter", "add", "dev", port, "parent", "1:",
                     "protocol", "ip", "prio", "1", "u32", "match", "ip", "src", NODES[source],
                     "match", "ip", "dst", NODES[target], "flowid", "1:2")

        return seeds

    def qdisc(self, segment):
        stats = {}
        for node in SEGMENTS[segment]:
            rows = json.loads(self.run(self.switch, "tc", "-s", "-j", "qdisc", "show",
                                       "dev", self.ports[node]))
            stats[node] = next(row for row in rows if row["kind"] == "netem")
        return stats


def request(net, node, url):
    return net.run(net.ns[node], "curl", "--noproxy", "*", "--max-time", "1", "-fsS", url)


def process_resources(proc):
    try:
        stat = Path(f"/proc/{proc.pid}/stat").read_text().rsplit(")", 1)[1].split()
        status = Path(f"/proc/{proc.pid}/status").read_text()
        peak = re.search(r"^VmHWM:\s+(\d+) kB", status, re.M)
        return {"cpuSeconds": (int(stat[11])+int(stat[12]))/os.sysconf("SC_CLK_TCK"),
                "peakRssKiB": int(peak.group(1)) if peak else None}
    except FileNotFoundError:
        return {}


def ready(net, url, processes):
    end = time.monotonic() + 25
    while time.monotonic() < end:
        for proc in processes:
            if proc.poll() is not None:
                raise RuntimeError(f"fixture process {proc.pid} exited {proc.returncode}; see process logs")
        try:
            request(net, "client", url)
            return
        except RuntimeError:
            time.sleep(0.1)
    raise RuntimeError(f"fixture readiness timed out for {url}")


def frontend_tls(net, work, env):
    name = "media.nre.test"
    openssl = ["openssl", "req", "-new", "-newkey", "rsa:2048", "-nodes"]
    ca, cert, key = work/"ca.pem", work/"server.pem", work/"server.key"
    execute(openssl + ["-x509", "-days", "1", "-subj", "/CN=NRE ephemeral fixture",
                       "-addext", "basicConstraints=critical,CA:TRUE", "-keyout", work/"ca.key", "-out", ca])
    execute(openssl + ["-subj", "/CN="+name, "-keyout", key, "-out", work/"server.csr"])
    extensions = work/"extensions"
    extensions.write_text("subjectAltName=DNS:"+name+"\nextendedKeyUsage=serverAuth\n")
    execute(["openssl", "x509", "-req", "-in", work/"server.csr", "-CA", ca, "-CAkey", work/"ca.key",
             "-CAcreateserial", "-days", "1", "-extfile", extensions, "-out", cert])
    env.update(HARNESS_FRONTEND_CERT=str(cert), HARNESS_FRONTEND_KEY=str(key),
               SAMPLE_CA_CERT=str(ca), SSL_CERT_FILE=str(ca))
    conf = Path("/etc/netns") / net.ns["client"]
    conf.mkdir(parents=True, exist_ok=False)
    net.stack.callback(shutil.rmtree, conf)
    (conf/"hosts").write_text("127.0.0.1 localhost\n" + NODES["agent-a"] + " " + name + "\n")
    return "https", name


def has_parallel_download(link, server, port):
    # Handshake-only connections are below 16KiB in this isolated fixture.
    # Endpoint offset/ACK instrumentation remains necessary to establish
    # distinct useful application bytes per lane.
    transfers = [v for key, v in link["directions"].items()
                 if f" {NODES[server]}:{port} -> " in key and
                 v.get("distinctTCPSequenceBytes", v["wirePayloadBytes"]) >= 16384]
    return any(a["firstNs"] < b["lastNs"] and b["firstNs"] < a["lastNs"]
               for i, a in enumerate(transfers) for b in transfers[i+1:])


def drop_lane(net, segment, flow):
    left, right = SEGMENTS[segment]
    if flow["protocol"] == "tcp":
        # Destroy one owned connection in its client namespace. The TCP reset
        # promptly reaches the peer; the listener and surviving lanes stay up.
        reply = net.run(net.ns[left], "ss", "-Knt", "src", flow["client"], "dst", flow["server"],
                        "sport", "=", ":"+str(flow["clientPort"]), "dport", "=", ":"+str(flow["port"]))
        if str(flow["clientPort"]) not in reply:
            raise RuntimeError("the selected TCP socket closed before fault injection")
    else:
        # A kernel UDP socket has no reset. Blackhole exactly this QUIC tuple
        # in both directions. Other ports keep sharing the same netem profile.
        for src, dst, sport, dport in [(left,right,flow["clientPort"],flow["port"]),
                                       (right,left,flow["port"],flow["clientPort"])]:
            iface = net.ports[dst]
            net.run(net.switch, "tc", "qdisc", "add", "dev", iface, "clsact")
            net.run(net.switch, "tc", "filter", "add", "dev", iface, "egress", "protocol", "ip",
                    "flower", "ip_proto", "udp", "src_ip", NODES[src], "dst_ip", NODES[dst],
                    "src_port", str(sport), "dst_port", str(dport), "action", "drop")


def temporary_outage(net, segment, duration, out, result):
    left,right=SEGMENTS[segment]
    installed=[]
    started=time.monotonic_ns()
    stats={}
    try:
        for src,dst in [(left,right),(right,left)]:
            port=net.ports[dst]
            net.run(net.switch,"tc","qdisc","add","dev",port,"clsact")
            installed.append(port)
            net.run(net.switch,"tc","filter","add","dev",port,"egress","protocol","ip",
                    "flower","src_ip",NODES[src],"dst_ip",NODES[dst],"action","drop")
        time.sleep(duration/1000)
        for port in installed:
            stats[port]=json.loads(net.run(net.switch,"tc","-j","-s","filter","show","dev",port,"egress"))
    finally:
        for port in installed:
            net.run(net.switch,"tc","qdisc","del","dev",port,"clsact")
    restored=time.monotonic_ns()
    save(out/"outage-tc.json",stats)
    result["outage"]={"segment":segment,"requestedMs":duration,"beginNs":started,"restoredNs":restored,
                      "elapsedMs":(restored-started)/1e6,"drops":sum(a.get("stats",{}).get("drops",0)
                      for rows in stats.values() for f in rows for a in f.get("options",{}).get("actions",[]))}
    save(out/"outage-restored.json",result["outage"])


def collect_trial(args, media, digest, out, result):
    with contextlib.ExitStack() as stack:
        work = Path(stack.enter_context(tempfile.TemporaryDirectory(prefix="nre-net-")))
        net = Network(stack)
        pki_dir = args.node_pki_dir
        if args.fixture_mtls:
            pki_dir = work/"identities"
            net.run(net.ns["client"], str(args.node), "--issue-fixture-pki", str(pki_dir))
        save(out/"offloads.json", net.features)
        env = {**os.environ, "NO_PROXY": "*", "no_proxy": "*",
               "HARNESS_CLIENT_ACCELERATION": "1" if args.acceleration in ("client", "both") else "0",
               "HARNESS_ACCELERATED_HOP": args.relay_hop if args.acceleration in ("relay", "both") else "",
               "HARNESS_RELAY_PKI": "1" if pki_dir else "0",
               "HARNESS_RELAY_TRANSPORT": args.transport,
               "HARNESS_MASTER_ADDR": NODES["client"] + ":8080",
               "HARNESS_RELAY_PUBLIC_HOST": NODES["relay-b"], "HARNESS_RELAY2_PUBLIC_HOST": NODES["relay-c"],
               "HARNESS_BACKEND_URL": f"http://{NODES['origin']}:9002",
               "NRE_MASTER_URL": f"http://{NODES['client']}:8080",
               "SAMPLE_MEDIA_TYPE": args.media_type}
        if pki_dir:
            env["NRE_PERF_PKI_DIR"] = str(pki_dir)
        scheme, name = frontend_tls(net, work, env) if args.https else ("http", NODES["agent-a"])
        for idx, variable in enumerate(["HARNESS_DIRECT_ADDRESS", "HARNESS_RELAY_ADDRESS", "HARNESS_RELAY2_ADDRESS"]):
            env[variable] = f"{scheme}://{name}:{8081 + idx}"
        commands = []
        origin = net.process("origin", [sys.executable, str(HERE/"sample_transfer.py"), "origin", str(media)],
                             env, out/"origin.log")
        commands.append(origin)
        stats_url = f"http://{NODES['origin']}:9005/"
        ready(net, stats_url, commands)
        commands.append(net.process("client", [str(args.harness)], {**env, "HARNESS_MODE": "sample-master"}, out/"master.log"))
        ready(net, env["NRE_MASTER_URL"]+"/healthz", commands)
        for node in ("relay-b", "relay-c", "agent-a"):
            data = work/node
            data.mkdir()
            commands.append(net.process(node, [str(args.peer_binaries.get(node,args.node))], {**env, "NRE_AGENT_ID": node, "NRE_DATA_DIR": str(data)},
                                        out/(node+".log")))
        ready(net, env["NRE_MASTER_URL"]+"/sample-ready", commands)
        result["netemSeeds"] = net.shape(args.segment, args.profile, args.netem_seed, args.require_seed)
        left, right = SEGMENTS[args.segment]
        rtt = json.loads(net.run(net.ns[left], sys.executable, str(HERE/"sample_link.py"), "rtt", NODES[right], str(max(1.5, 2 * PROFILES[args.profile][0]/1000 + 1))))
        result["rttMs"] = rtt
        if not any(value is not None for value in rtt):
            raise RuntimeError("all RTT probes failed")
        depth = TOPOLOGIES.index(args.topology)
        http_url = f"{scheme}://{name}:{8081 + depth}/media"
        url = http_url if args.protocol == "http" else f"tcp://{NODES['agent-a']}:{7201 + depth}"
        ports = {"client": (8081 if args.protocol == "http" else 7201) + depth,
                 "relay": 9443, "relay2": 9444}
        required_lanes = set()
        if args.acceleration in ("client", "both"):
            required_lanes.add("client")
        if args.acceleration in ("relay", "both"):
            if args.relay_hop in ("first", "both"):
                required_lanes.add("relay")
            if args.relay_hop in ("second", "both"):
                required_lanes.add("relay2")
        before = net.qdisc(args.segment)
        save(out/"qdisc-before.json", before)
        origin_before = json.loads(request(net, "client", stats_url))
        monitors = {}
        for segment in sorted(required_lanes | {args.segment}):
            sender, receiver = SEGMENTS[segment]
            path = out/f"{segment}-flows.json"
            monitor = net.process(sender, [sys.executable, str(HERE/"sample_link.py"), "observe",
                                  NODES[sender], NODES[receiver], str(ports[segment]), str(path),
                                  *([str(out/"cut-tuple.json")] if segment == args.drop_lane else []),
                                  *([str(out/"outage-ready")] if segment == args.drop_lane and args.native_drop else [])],
                                  env, out/f"{segment}-observer.log")
            monitors[segment] = (monitor, path)
            deadline = time.monotonic() + 3
            while not path.exists():
                if monitor.poll() is not None or time.monotonic() >= deadline:
                    raise RuntimeError(f"link observer for {segment} did not start")
                time.sleep(.02)
        labels = ["origin", "master", "relay-b", "relay-c", "agent-a"]
        cpu_before = [process_resources(proc)["cpuSeconds"] for proc in commands]
        cmd = args.client_command or [sys.executable, str(HERE/"sample_transfer.py"), "client"]
        if args.outage_ms or args.native_drop:
            env.update(SAMPLE_OUTAGE_READY=str(out/"outage-ready"), SAMPLE_OUTAGE_RESTORED=str(out/"outage-restored.json"),
                       SAMPLE_OUTAGE_ACK=str(out/"playback-resumed"), SAMPLE_RECOVERY_LIMIT_SECONDS=str(args.recovery_seconds))
        client = net.process("client", cmd, {**env, "SAMPLE_URL": url, "SAMPLE_HTTP_URL": http_url,
                             "SAMPLE_BYTES": str(media.stat().st_size), "SAMPLE_SHA256": digest,
                             "SAMPLE_TIMEOUT": str(args.timeout), "SAMPLE_RESULT": str(out/"client.json")},
                             out/"client.log")
        try:
            if args.outage_ms:
                limit = time.monotonic() + args.timeout
                marker = out/"outage-ready"
                while client.poll() is None and not marker.exists() and time.monotonic()<limit:
                    time.sleep(.025)
                if not marker.exists() or client.poll() is not None:
                    raise RuntimeError("real player did not signal an active presentation for the outage")
                temporary_outage(net,args.segment,args.outage_ms,out,result)
                result["outage"]["atRestore"]=net.qdisc(args.segment)
                restored_ns=result["outage"]["restoredNs"]
                ack=out/"playback-resumed"
                while not ack.exists() and client.poll() is None and (time.monotonic_ns()-restored_ns)<args.recovery_seconds*10**9:
                    time.sleep(.025)
                if not ack.exists():
                    raise RuntimeError("no confirmed native frame progress after segment restoration within recovery deadline")
                result["outage"]["confirmedRecoveryMs"]=(time.monotonic_ns()-restored_ns)/1e6
                exit_code=client.wait(timeout=max(.05,limit-time.monotonic()))
            elif args.drop_lane:
                limit = time.monotonic() + args.timeout
                trigger = out/"cut-tuple.json"
                while client.poll() is None and not trigger.exists() and time.monotonic() < limit:
                    time.sleep(.01)
                if not trigger.exists() or client.poll() is not None:
                    raise RuntimeError("a pair of payload-bearing lanes did not reach the fault trigger")
                flow = json.loads(trigger.read_text())
                origin_at_cut = json.loads(request(net,"client", stats_url)) if args.native_drop else {}
                drop_lane(net, args.drop_lane, flow)
                result["fault"] = {**flow, "segment": args.drop_lane, "timeNs": time.monotonic_ns()}
                if args.native_drop:
                    f=result["fault"]
                    save(out/"outage-restored.json",{"laneCutNs":f["timeNs"]})
                    ack=out/"playback-resumed";survivor=out/"surviving-flow.json"
                    while client.poll() is None and time.monotonic_ns()-f["timeNs"] < args.recovery_seconds*10**9:
                        if ack.exists() and "confirmedPlaybackProgressMs" not in f:
                            f["confirmedPlaybackProgressMs"]=(time.monotonic_ns()-f["timeNs"])/1e6
                        if survivor.exists() and "confirmedPlaybackProgressMs" in f:break
                        time.sleep(.015)
                    if not survivor.exists() or "confirmedPlaybackProgressMs" not in f:
                        raise RuntimeError("active native playback or surviving preexisting lane did not advance after one connection was cut")
                    f["survivor"]=json.loads(survivor.read_text())
                    after_cut=json.loads(request(net,"client",stats_url))
                    f["originAtCut"]={k:origin_at_cut[k] for k in ("attempts","httpAccepts","peak","rejected")}
                    f["originAtRecovery"]={k:after_cut[k] for k in ("attempts","httpAccepts","peak","rejected")}
                    if f["originAtCut"]!=f["originAtRecovery"] or after_cut["peak"]!=1 or after_cut["rejected"]:
                        raise RuntimeError("source read/connection changed while recovering the active native session")
                exit_code = client.wait(timeout=max(.01, limit - time.monotonic()))
            else:
                exit_code = client.wait(timeout=args.timeout)
        finally:
            terminate(client)
            for monitor, path in monitors.values():
                terminate(monitor)
            after = net.qdisc(args.segment)
            save(out/"qdisc-after.json", after)
            result["netem"] = {node: {key: after[node][key] - before[node][key]
                                      for key in ("packets", "bytes", "drops")} for node in before}
            result["origin"] = json.loads(request(net, "client", stats_url))
            result["fixtureProcessExitCodesAtVerdict"] = {name: proc.poll() for name, proc in zip(labels, commands)}
            result["processResources"] = {}
            for name, proc, start in zip(labels, commands, cpu_before):
                stats = process_resources(proc)
                if stats:
                    stats["cpuSeconds"] -= start
                result["processResources"][name] = stats
            save(out/"origin-before.json", origin_before)
            if (out/"client.json").exists():
                result["client"] = json.loads((out/"client.json").read_text())
            result["links"] = {k: json.loads(path.read_text()) for k, (_, path) in monitors.items()}
        client_result = result.get("client", {})
        if exit_code or client_result.get("complete") is not True:
            raise RuntimeError(f"client failed (exit {exit_code}); see client results")
        if args.outage_ms:
            if result["outage"]["drops"]<=0:
                raise RuntimeError("outage did not discard real traffic on the selected segment")
            receiver=SEGMENTS[args.segment][0]
            delivered=after[receiver]["bytes"]-result["outage"]["atRestore"][receiver]["bytes"]
            result["outage"]["receiverBytesAfterRestore"]=delivered
            if delivered<=0 or client_result.get("recoveryAfterRestoreMs") is None or client_result["recoveryAfterRestoreMs"]>1000*args.recovery_seconds:
                raise RuntimeError("traffic or actual player progress did not resume within the recovery bound")
        counts = result["origin"]
        if counts["peak"] != 1 or counts["rejected"] or counts["active"]:
            raise RuntimeError(f"origin single-read contract failed: {counts}")
        if not args.client_command:
            if args.protocol == "tcp" and counts["tcpAccepts"] != 1:
                raise RuntimeError(f"expected one target accept; got {counts['tcpAccepts']}")
            if counts["attempts"] != 1 or client_result.get("verifiedBytes") != media.stat().st_size:
                raise RuntimeError("finite read did not verify one complete source response")
        if not all(row["packets"] > 0 for row in result["netem"].values()):
            raise RuntimeError("selected segment did not carry the measured transfer")
        for segment, link in result["links"].items():
            if link["observerDrops"]:
                raise RuntimeError(f"packet observer lost local samples on {segment}")
            if segment == args.expect_legacy_hop:
                server = f" {NODES[SEGMENTS[segment][1]]}:{ports[segment]} -> "
                bulk = [v for k,v in link["directions"].items() if server in k
                        and v.get("distinctTCPSequenceBytes",v["wirePayloadBytes"]) >= 16384]
                if len(bulk) != 1:
                    raise RuntimeError(f"expected one ordinary download connection on {segment}, got {len(bulk)}")
            elif segment in required_lanes and not has_parallel_download(link, SEGMENTS[segment][1], ports[segment]):
                raise RuntimeError(f"no overlapping payload-bearing download connections on {segment}")
        if any(rc is not None for rc in result["fixtureProcessExitCodesAtVerdict"].values()):
            raise RuntimeError("fixture process exited before the verdict")

        result["passed"] = True


def main():
    p = argparse.ArgumentParser(description=__doc__)
    for item in ("harness", "node", "output"):
        p.add_argument("--"+item, type=Path, required=True)
    p.add_argument("--segment", choices=SEGMENTS, default="relay")
    p.add_argument("--topology", choices=TOPOLOGIES, default="single")
    p.add_argument("--protocol", choices=("http", "tcp"), default="http")
    p.add_argument("--profile", choices=PROFILES, default="loss1")
    p.add_argument("--netem-seed",type=int,help="First direction random seed, reverse uses the next seed")
    p.add_argument("--require-seed",action="store_true",help="Reject kernel/iproute2 builds that cannot apply the requested seed")
    p.add_argument("--bytes", type=int, default=8 << 20)
    p.add_argument("--trials", type=int, default=3)
    p.add_argument("--timeout", type=int, default=180)
    p.add_argument("--media", type=Path, help="Use these original file bytes instead of generating synthetic input")
    p.add_argument("--media-type", default="application/octet-stream")
    p.add_argument("--https", action="store_true", help="Issue an isolated CA and HTTPS entry certificate")
    p.add_argument("--node-pki-dir", type=Path, help="Candidate test identities for the proxyperf mTLS fixture")
    p.add_argument("--fixture-mtls", action="store_true", help="Issue and activate isolated PKI stores for all nodes before each trial")
    p.add_argument("--peer-node", action="append", default=[], metavar="NODE=FILE", help="Select a different version for one node in a mixed chain")
    p.add_argument("--expect-legacy-hop", choices=("relay","relay2"), help="Require ordinary TLS/QUIC transfer on this enabled mixed-version hop")
    p.add_argument("--transport", choices=("tls_tcp", "quic"), default="tls_tcp")
    p.add_argument("--acceleration", choices=("none", "client", "relay", "both"), default="none")
    p.add_argument("--native-drop",action="store_true",help="Arm the lane cut after actual native frames, verify a surviving existing connection plus frame progress and unchanged source lease")
    p.add_argument("--outage-ms",type=int,default=0,help="Blackhole both directions after the real native presenter signals readiness, then restore the original netem settings")
    p.add_argument("--recovery-seconds",type=int,default=45,help="Maximum observed recovery after restoring the segment")
    p.add_argument("--drop-lane", choices=SEGMENTS, help="Disconnect one payload-bearing lane during the transfer")
    p.add_argument("--relay-hop", choices=("first", "second", "both"), default="first")
    p.add_argument("--client-command", nargs=argparse.REMAINDER, help="Run this executable and args inside client netns")
    args = p.parse_args()
    if platform.system() != "Linux" or os.geteuid() != 0:
        p.error("Run as root inside a disposable Linux host or VM.")
    for attr in ("harness", "node", "media"):
        path = getattr(args, attr)
        if path:
            setattr(args, attr, path.resolve(strict=True))
    if args.node_pki_dir and args.fixture_mtls:
        p.error("choose existing test PKI stores or fresh fixture PKI")
    args.peer_binaries = {}
    for item in args.peer_node:
        name, sep, raw = item.partition("=")
        if not sep or name not in ("agent-a","relay-b","relay-c") or name in args.peer_binaries:
            p.error("peer-node must identify a unique module process")
        args.peer_binaries[name] = str(Path(raw).resolve(strict=True))
    if args.expect_legacy_hop and (not args.peer_node or args.acceleration not in ("relay","both")):
        p.error("expect-legacy-hop requires a mixed node configuration with node acceleration")
    if args.node_pki_dir:
        args.node_pki_dir = args.node_pki_dir.resolve(strict=True)
    if (args.netem_seed is not None and not 0<=args.netem_seed<2**32) or (args.require_seed and args.netem_seed is None):
        p.error("netem seed must be an unsigned 32-bit integer when required")
    if args.bytes <= 0 or args.trials < 1 or args.timeout < 1:
        p.error("bytes, trials and timeout must be positive")
    if TOPOLOGIES.index(args.topology) < list(SEGMENTS).index(args.segment):
        p.error("the selected topology does not traverse the shaped segment")
    if args.acceleration in ("relay", "both") and (args.topology == "direct" or (args.topology != "double" and args.relay_hop != "first")):
        p.error("the selected topology does not traverse the accelerated hop")
    if args.acceleration in ("client", "both") and not (args.https and args.client_command and args.protocol == "http"):
        p.error("client acceleration requires an HTTPS route and a protocol-aware client command")
    if args.native_drop and (args.drop_lane!="client" or not args.client_command or args.protocol!="http"):
        p.error("native single-lane fault requires a protocol-aware HTTP player and --drop-lane client")
    if args.outage_ms and (args.outage_ms<1 or args.outage_ms>60000 or not args.client_command or args.drop_lane or args.recovery_seconds<=0):
        p.error("bounded-outage tests require a native client marker, 1..60000ms, positive recovery limit and no simultaneous lane cut")
    if args.drop_lane:
        if args.drop_lane == "client" and args.acceleration not in ("client", "both"):
            p.error("a client lane can only be cut with client acceleration enabled")
        if args.drop_lane != "client":
            hop = "first" if args.drop_lane == "relay" else "second"
            if args.acceleration not in ("relay", "both") or args.relay_hop not in (hop, "both"):
                p.error("the requested cut requires acceleration on that node hop")
    args.output = args.output.resolve()
    args.output.mkdir(parents=True, exist_ok=False)
    rows = []
    with tempfile.TemporaryDirectory(prefix="nre-media-") as media_dir:
        path = args.media or Path(media_dir)/"media"
        if not args.media:
            generate_media(path, args.bytes)
        digest = file_digest(path)
        save(args.output/"manifest.json", {
            "schema": 1, "arguments": {k: str(v) if isinstance(v, Path) else v for k, v in vars(args).items()},
            "kernel": platform.release(), "tc": execute(["tc", "-V"]).strip(),
            "python": sys.version,
            "driverSHA256": {f: file_digest(HERE/f) for f in ("segmented.py", "sample_link.py", "sample_transfer.py")},
            "timeouts": {k: os.environ[k] for k in os.environ
                         if k.startswith(("NRE_RELAY_", "NRE_HTTP_")) and k.endswith("_TIMEOUT")},
            "nodeSHA256": file_digest(args.node), "harnessSHA256": file_digest(args.harness),
            "peerSHA256": {k:file_digest(Path(v)) for k,v in args.peer_binaries.items()},
            "mediaSHA256": digest, "mediaBytes": path.stat().st_size, "mtu": 1500,
            "oneWayDelayMs": PROFILES[args.profile][0], "oneWayJitterMs": PROFILES[args.profile][1],
            "lossPercentPerDirection": PROFILES[args.profile][2], "sharedMbitPerDirection": PROFILES[args.profile][3]})
        for trial in range(1, args.trials+1):
            out = args.output/f"trial-{trial}"
            out.mkdir()
            row = {"trial": trial, "passed": False}
            try:
                collect_trial(args, path, digest, out, row)
            except Exception as exc:
                row["failure"] = str(exc)
            save(out/"result.json", row)
            print(json.dumps(row), flush=True)
            rows.append(row)
    all_passed = all(row["passed"] for row in rows)
    summary = {"passed": all_passed, "completedTrials": sum(row["passed"] for row in rows), "trials": len(rows)}
    if all_passed and not args.client_command:
        summary["median"] = {k: statistics.median(r["client"][k] for r in rows)
                             for k in ("deliveryMiBps", "steadyMiBps", "firstBodyMs", "gapTotalMs", "maxGapMs")
                             if all(r["client"].get(k) is not None for r in rows)}
    save(args.output/"summary.json", summary)
    return 0 if all_passed else 1


if __name__ == "__main__":
    def interrupted(_signum, _frame):
        raise KeyboardInterrupt
    signal.signal(signal.SIGTERM, interrupted)
    sys.exit(main())
