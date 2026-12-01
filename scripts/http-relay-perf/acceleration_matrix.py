"""Interleave source-bound, single-business-stream baseline/off/on comparisons."""

import argparse
from dataclasses import asdict, dataclass
import json
import os
from pathlib import Path
import platform
import shutil
import statistics
import subprocess
import sys
import time

from matrix_inputs import (
    HERE,
    NRE,
    NRE_BASE,
    RILL_BASE,
    logged,
    native_app,
    output,
    prepare,
    read,
    revision,
    sha,
    write,
)

MIB = 1024 * 1024
GROUP = ("base", "off", "on")
ORDERS = (GROUP, ("on", "off", "base"), ("off", "base", "on"))
NATIVE_ORDERS = (("off", "on", "base"), ("base", "on", "off"), ("on", "off", "base"))


@dataclass(frozen=True)
class Case:
    name: str
    segment: str
    topology: str
    protocol: str
    profile: str
    size: int
    mode: str = "relay"
    consumer: str = "plain"
    variants: tuple = GROUP
    repeated: bool = False
    hop: str = "first"
    drop: str = ""
    mixed_node: str = ""
    fallback: str = ""
    transport: str = "tls_tcp"
    seek: bool = False


def cases():
    core = [
        Case(
            "player-loss1",
            "client",
            "direct",
            "http",
            "loss1",
            2 * MIB,
            "client",
            "rillight",
            repeated=True,
        ),
        Case("tcp-node-loss3", "relay", "single", "tcp", "loss3", 2 * MIB, repeated=True),
    ]
    auxiliary = [
        Case(
            "http-direct",
            "client",
            "direct",
            "http",
            "healthy",
            2 * MIB,
            "none",
            variants=("base", "off"),
        ),
        Case("http-single", "relay", "single", "http", "healthy", 2 * MIB),
        Case("http-double", "relay2", "double", "http", "healthy", 2 * MIB, hop="second"),
        Case("http-latency", "relay", "single", "http", "latency", 2 * MIB),
        Case(
            "tcp-second-quic",
            "relay2",
            "double",
            "tcp",
            "latency",
            2 * MIB,
            hop="second",
            transport="quic",
        ),
        Case("both-client-loss", "client", "single", "http", "loss1", 2 * MIB, "both", "rillight"),
        Case(
            "both-node-loss",
            "relay2",
            "double",
            "http",
            "loss1",
            2 * MIB,
            "both",
            "rillight",
            hop="second",
        ),
        Case(
            "drop-player",
            "client",
            "direct",
            "http",
            "healthy",
            4 * MIB,
            "client",
            "rillight",
            ("on",),
            drop="client",
        ),
        Case(
            "drop-node",
            "relay",
            "single",
            "tcp",
            "healthy",
            4 * MIB,
            variants=("on",),
            drop="relay",
        ),
        Case(
            "drop-node-quic",
            "relay2",
            "double",
            "tcp",
            "healthy",
            4 * MIB,
            variants=("on",),
            hop="second",
            drop="relay2",
            transport="quic",
        ),
        Case(
            "player-seek",
            "client",
            "direct",
            "http",
            "latency",
            4 * MIB,
            "client",
            "rillight",
            ("on",),
            seek=True,
        ),
        Case(
            "older-listener",
            "relay",
            "single",
            "tcp",
            "healthy",
            2 * MIB,
            variants=("on",),
            mixed_node="relay-b",
            fallback="relay",
        ),
        Case(
            "older-sender",
            "relay",
            "single",
            "tcp",
            "healthy",
            2 * MIB,
            variants=("on",),
            mixed_node="agent-a",
            fallback="relay",
        ),
        Case(
            "older-final-hop",
            "relay2",
            "double",
            "http",
            "healthy",
            2 * MIB,
            variants=("on",),
            hop="second",
            mixed_node="relay-c",
            fallback="relay2",
        ),
        Case(
            "older-http-entry",
            "client",
            "direct",
            "http",
            "healthy",
            2 * MIB,
            "none",
            "fallback",
            ("on",),
        ),
    ]
    return core, auxiliary


def ultra_cases():
    return [
        Case(
            "player-800ms-clean",
            "client",
            "direct",
            "http",
            "ultra800-clean",
            2 * MIB,
            "client",
            "rillight",
            repeated=True,
        ),
        Case(
            "player-1500ms-clean",
            "client",
            "direct",
            "http",
            "ultra1500-clean",
            2 * MIB,
            "client",
            "rillight",
            repeated=True,
        ),
        Case(
            "node-800ms-clean", "relay", "single", "tcp", "ultra800-clean", 2 * MIB, repeated=True
        ),
        Case(
            "node-1500ms-clean", "relay", "single", "tcp", "ultra1500-clean", 2 * MIB, repeated=True
        ),
        Case(
            "player-800ms",
            "client",
            "direct",
            "http",
            "ultra800",
            2 * MIB,
            "client",
            "rillight",
            repeated=True,
        ),
        Case(
            "player-1500ms",
            "client",
            "direct",
            "http",
            "ultra1500",
            2 * MIB,
            "client",
            "rillight",
            repeated=True,
        ),
        Case("node-800ms", "relay", "single", "tcp", "ultra800", 2 * MIB, repeated=True),
        Case("node-1500ms", "relay", "single", "tcp", "ultra1500", 2 * MIB, repeated=True),
    ]


def selected(suite):
    core, aux = cases()
    if suite == "smoke":
        return [
            Case("smoke-mtls", "relay", "single", "tcp", "healthy", 512 * 1024),
            Case(
                "smoke-player", "client", "direct", "http", "healthy", 2 * MIB, "client", "rillight"
            ),
        ]
    return {
        "core": core,
        "aux": aux,
        "native": [],
        "linux-native": [],
        "ultra": ultra_cases(),
        "full": core + aux + ultra_cases(),
        "prepare": [],
    }[suite]


def linux_prefix():
    if platform.system() == "Darwin":
        output(["colima", "ssh", "--", "true"])
        return ["colima", "ssh", "--", "sudo", "-n"]
    if platform.system() == "Linux":
        return [] if os.geteuid() == 0 else ["sudo", "-n"]
    raise ValueError("Run on Linux or macOS with a running Colima instance")


def relative(root, path):
    return str(path.relative_to(root))


def verify_digest(path, digest):
    if not path.is_file() or sha(path) != digest:
        raise ValueError(f"Missing or changed evidence: {path}")


def required_unique(evidence, segment, server, port, size):
    # TLS data bytes <= observed transport payload, since the fixed input is
    # served without compression. Bound how much each connection HAD to carry
    # because all the others together could not have delivered the whole file.
    volumes = {
        k: v.get("distinctTCPSequenceBytes", v["wirePayloadBytes"])
        for k, v in evidence["links"][segment]["directions"].items()
        if f" {server}:{port} -> " in k
    }
    total = sum(volumes.values())
    return {k: max(0, size - (total - v)) for k, v in volumes.items()} if total >= size else {}


def run_case(args, case, label, trial, paths, prefix, out):
    mode = case.mode if label == "on" else "none"
    select = "baseline" if label == "base" else "candidate"
    node_label = "baseline" if case.consumer == "fallback" else select
    target = out / f"{case.name}-{trial}-{label}"
    cmd = [*prefix, "env", "PYTHONDONTWRITEBYTECODE=1"]
    if case.seek:
        from sample_transfer import generate_media

        media = out / "seek-media.bin"
        if not media.exists():
            generate_media(media, case.size)
        import hashlib

        with media.open("rb") as f:
            f.seek(case.size // 2)
            digest = hashlib.sha256(f.read()).hexdigest()
        cmd.append("SAMPLE_SEEK_SHA256=" + digest)
    cmd += [
        "python3",
        str(HERE / "segmented.py"),
        "--harness",
        str(paths["harness"]),
        "--node",
        str(paths[node_label + "-node"]),
        "--segment",
        case.segment,
        "--topology",
        case.topology,
        "--protocol",
        case.protocol,
        "--profile",
        case.profile,
        "--bytes",
        str(case.size),
        "--trials",
        "1",
        "--timeout",
        str(args.timeout),
        "--output",
        str(target),
        "--acceleration",
        mode,
        "--relay-hop",
        case.hop,
        "--transport",
        case.transport,
    ]
    if args.seed_mode != "off":
        cmd.extend(["--netem-seed", str((args.seed_base + 98317 * (trial - 1)) % (1 << 32))])
        if args.seed_mode == "required":
            cmd.append("--require-seed")
    if case.topology != "direct":
        cmd.append("--fixture-mtls")
    if case.mixed_node:
        cmd += [
            "--peer-node",
            case.mixed_node + "=" + str(paths["baseline-node"]),
            "--expect-legacy-hop",
            case.fallback,
        ]
    if case.drop:
        cmd += ["--drop-lane", case.drop]
    if case.seek:
        cmd += ["--media", str(media)]
    if case.consumer in ("rillight", "fallback"):
        cmd += ["--https", "--client-command", str(paths[select + "-client"])]
        if case.consumer == "fallback":
            cmd += ["--expect-fallback"]
        elif label == "on":
            cmd += ["--expect-negotiated"]
        if case.seek:
            cmd += ["--seek-at=" + str(case.size // 2)]
    print(f"{case.name} trial {trial} {label}", flush=True)
    with (out / (target.name + ".log")).open("w") as stream:
        rc = subprocess.run(cmd, stdout=stream, stderr=subprocess.STDOUT).returncode
    row = {"case": case.name, "trial": trial, "label": label, "exit": rc, "passed": False}
    raw = target / "trial-1/result.json"
    if not raw.is_file():
        row["operationalFailure"] = True
        row["failure"] = "missing raw trial result"
        return row
    row["raw"] = {"path": relative(out, raw), "sha256": sha(raw)}
    data = read(raw)
    manifest = target / "manifest.json"
    if not manifest.is_file():
        row["operationalFailure"] = True
        row["failure"] = "missing trial manifest"
        return row
    row["manifest"] = {"path": relative(out, manifest), "sha256": sha(manifest)}
    meta = read(manifest)
    origin = data.get("origin", {})
    if not origin or not data.get("netem"):
        row["operationalFailure"] = True
    row["origin"] = {
        k: origin.get(k)
        for k in ("peak", "attempts", "rejected", "httpAccepts", "tcpAccepts", "writtenBytes")
    }
    row.update(
        client=data.get("client", {}),
        rttMs=data.get("rttMs", []),
        netem=data.get("netem"),
        resources=data.get("processResources"),
    )
    try:
        if meta["nodeSHA256"] != sha(paths[node_label + "-node"]) or meta["harnessSHA256"] != sha(
            paths["harness"]
        ):
            raise ValueError("node or harness identity mismatch")
        if case.mixed_node and meta["peerSHA256"].get(case.mixed_node) != sha(
            paths["baseline-node"]
        ):
            raise ValueError("mixed peer identity mismatch")
        if rc or data.get("passed") is not True:
            raise ValueError(data.get("failure", "fixture returned nonzero"))
        c = row["client"]
        wanted = case.size // 2 if case.seek else case.size
        if c.get("complete") is not True or c.get("verifiedBytes") != wanted:
            raise ValueError("client did not verify the requested range")
        if not case.seek and c.get("sha256") != meta["mediaSHA256"]:
            raise ValueError("content SHA256 differs from manifest")
        if case.seek and c.get("sha256") != digest:
            raise ValueError("seek suffix SHA256 differs from reference")
        if (
            origin["attempts"] != (2 if case.seek else 1)
            or origin["peak"] != 1
            or origin["rejected"] != 0
        ):
            raise ValueError("source single-read contract failed")
        if case.protocol == "tcp" and origin["tcpAccepts"] != 1:
            raise ValueError("more than one target accept")
        if case.consumer == "fallback" and c.get("nreSessions") != 0:
            raise ValueError("expected ordinary GET fallback")
        if mode in ("client", "both") and not (
            c.get("nreSessions", 0) >= 1
            and c.get("nreLane0Bytes", 0) > 0
            and c.get("nreLane1Bytes", 0) > 0
        ):
            raise ValueError("missing player lane delivery evidence")
        if case.drop and (
            not data.get("fault") or (case.drop == "client" and c.get("nreLaneRetries", 0) < 1)
        ):
            raise ValueError("missing live connection failure/recovery evidence")
        if mode in ("relay", "both") and not case.fallback and not case.drop:
            hop = "relay2" if case.hop == "second" else "relay"
            server, port = ("10.77.0.4", 9444) if hop == "relay2" else ("10.77.0.3", 9443)
            bounds = required_unique(data, hop, server, port, wanted)
            row["nodeLaneMinimumUniqueBytes"] = bounds
            if sum(v > 0 for v in bounds.values()) < 2:
                raise ValueError(
                    "insufficient evidence of different useful bytes on two node connections"
                )
        row["passed"] = True
    except (KeyError, TypeError, ValueError) as exc:
        if "identity mismatch" in str(exc):
            row["operationalFailure"] = True
        row["failure"] = str(exc)
    return row


READ_METRICS = (
    "firstBodyMs",
    "deliveryMiBps",
    "steadyMiBps",
    "gapsOver500ms",
    "gapTotalMs",
    "maxGapMs",
    "seconds",
)


def paired_effect(before, after, higher_is_better):
    """Separate the paired direction from evidence above empirical run variation."""
    if len(before) < 3 or len(before) != len(after) or any(v is None for v in before + after):
        return {"evidence": "insufficient"}
    median = statistics.median

    def mad(values):
        center = median(values)
        return median(abs(v - center) for v in values)

    delta = [(a - b) * (1 if higher_is_better else -1) for b, a in zip(before, after)]
    center = median(delta)
    spread = max(mad(before), mad(after), mad(delta))
    direction = "favorable" if center > 0 else "adverse" if center < 0 else "flat"
    if all(v == 0 for v in before + after):
        effect = "unchanged-at-zero"
    elif min(before) == max(before) == min(after) == max(after):
        effect = "unchanged"
    elif abs(center) <= spread:
        effect = "within-observed-variation"
    elif sum(v > 0 for v in delta) > len(delta) / 2 and center > 0:
        effect = "favorable-beyond-observed-variation"
    elif sum(v < 0 for v in delta) > len(delta) / 2 and center < 0:
        effect = "adverse-beyond-observed-variation"
    else:
        effect = "mixed"
    return {
        "pairedDirection": direction,
        "benefitMedian": center,
        "observedVariationMAD": spread,
        "offMAD": mad(before),
        "onMAD": mad(after),
        "deltaMAD": mad(delta),
        "pairedBenefits": delta,
        "evidence": effect,
    }


def summarize(rows, plan):
    summary = []
    for case in plan:
        groups = {}
        for label in case.variants:
            subset = [r for r in rows if r["case"] == case.name and r["label"] == label]
            ok = [r for r in subset if r["passed"]]
            groups[label] = {
                "trials": len(subset),
                "completed": len(ok),
                "successOnlyMedian": {
                    k: (
                        statistics.median([r["client"][k] for r in ok])
                        if ok and all(isinstance(r["client"].get(k), (float, int)) for r in ok)
                        else None
                    )
                    for k in READ_METRICS
                },
            }
            groups[label]["range"] = {
                k: [min(values), max(values)]
                for k in READ_METRICS
                if (
                    values := [
                        r["client"][k] for r in ok if isinstance(r["client"].get(k), (int, float))
                    ]
                )
            }
        result = {"case": case.name, "groups": groups}
        if case.repeated:
            by = {
                label: {
                    r["trial"]: r
                    for r in rows
                    if r["case"] == case.name and r["label"] == label and r["passed"]
                }
                for label in ("off", "on")
            }
            pairs = []
            for trial in sorted(set(by["off"]) & set(by["on"])):
                comparisons = {}
                for k in READ_METRICS:
                    before, after = by["off"][trial]["client"].get(k), by["on"][trial][
                        "client"
                    ].get(k)
                    comparisons[k] = (
                        after - before if before is not None and after is not None else None
                    )
                pairs.append({"trial": trial, "deltaOnMinusOff": comparisons})
            speed = [p["deltaOnMinusOff"]["steadyMiBps"] for p in pairs]
            gaps = [p["deltaOnMinusOff"]["gapTotalMs"] for p in pairs]
            complete = (
                groups["on"]["completed"] == groups["off"]["completed"] == groups["on"]["trials"]
                and len(pairs) >= 3
            )
            clean = all(
                r["client"].get("gapTotalMs") == 0
                for label in ("off", "on")
                for r in by[label].values()
            )
            keys = sorted(set(by["off"]) & set(by["on"]))
            effects = {
                k: paired_effect(
                    [by["off"][i]["client"].get(k) for i in keys],
                    [by["on"][i]["client"].get(k) for i in keys],
                    higher,
                )
                for k, higher in (
                    ("steadyMiBps", True),
                    ("gapTotalMs", False),
                    ("gapsOver500ms", False),
                )
            }
            speed_e = effects["steadyMiBps"]["evidence"]
            gap_e = effects["gapTotalMs"]["evidence"]
            if not complete or any(v is None for v in speed + gaps):
                assessment = "insufficient"
                direction = "incomplete paired samples"
            elif (
                speed_e == "adverse-beyond-observed-variation"
                or gap_e == "adverse-beyond-observed-variation"
            ):
                assessment = "regressed"
                direction = "adverse paired change beyond observed run variation"
            elif (
                speed_e == "favorable-beyond-observed-variation"
                and gap_e == "favorable-beyond-observed-variation"
            ):
                assessment = "improved"
                direction = "both transfer speed and cumulative delivery stalls improved above observed variation"
            elif (
                speed_e == "favorable-beyond-observed-variation"
                and gap_e == "unchanged-at-zero"
                and clean
            ):
                assessment = "throughput-improved-no-stalls-observed"
                direction = "transfer speed improved above variation; no stalls observed in either group; a reduction cannot be measured"
            else:
                assessment = "insufficient"
                direction = "paired direction is descriptive; speed and pause improvement above variation not established"
            result["empiricalEffects"] = effects
            overlaps = {}
            for k in READ_METRICS:
                if k in groups["off"]["range"] and k in groups["on"]["range"]:
                    lhs, rhs = groups["off"]["range"][k], groups["on"]["range"][k]
                    overlaps[k] = max(lhs[0], rhs[0]) <= min(lhs[1], rhs[1])
            result.update(
                pairedTrials=pairs,
                observedDirection=direction,
                assessment=assessment,
                overlappingObservedRanges=overlaps,
                zeroStallsInBoth=clean if complete else None,
            )
        summary.append(result)
    return summary


def production_id(repo, ref, paths, ignored_prefix=""):
    import hashlib

    items = subprocess.check_output(["git", "-C", repo, "ls-tree", "-r", "-z", ref, *paths]).split(
        b"\0"
    )
    keep = [
        r
        for r in items
        if r
        and (not ignored_prefix or not r.split(b"\t", 1)[1].decode().startswith(ignored_prefix))
    ]
    return hashlib.sha256(b"\0".join(keep)).hexdigest()


def native_bindings(refs, paths, args):
    return {
        label: {
            "nreRef": r["nre"],
            "rillightRef": r["rillight"],
            "nreProduction": production_id(
                NRE, r["nre"], ["go-agent", "plugin-sdk"], "go-agent/testing/proxyperf/"
            ),
            "rillightProduction": production_id(
                args.rillight_root,
                r["rillight"],
                [
                    "lib",
                    "packages",
                    "linux" if platform.system() == "Linux" else "macos",
                    "pubspec.yaml",
                    "pubspec.lock",
                ],
            ),
            "nodeSHA256": sha(paths[label + "-node"]),
            "harnessSHA256": sha(paths["harness"]),
        }
        for label, r in refs.items()
    }


def import_native_receipt(path, expected, media, system, args):
    from build_native_fixture import digest, expected_inputs, COMMAND
    from matrix_native import experiment, delivery_checks

    doc = read(path)
    if doc.get("format") != "nre-native-samples/2":
        raise ValueError(
            "This receipt predates source/build/experiment-bound native acceptance; keep it as historical evidence"
        )
    media_info = {k: (sha(p), p.stat().st_size) for k, p in media.items()}
    selected = {name for name, _ in args.views}
    accepted = []
    seen = set()
    build_inputs = {}
    for row in doc["samples"]:
        group = row["label"]
        profile = row["profile"]
        trial = row["trial"]
        if profile not in selected or trial > args.native_trials:
            continue
        key = (profile, trial, group)
        if (
            key in seen
            or trial < 1
            or group not in GROUP
            or (profile.endswith("-lane") and group != "on")
        ):
            raise ValueError("Unexpected or duplicate native receipt sample")
        seen.add(key)
        if row.get("platform") != system:
            raise ValueError("Native sample platform mismatch")
        cfg = experiment(args, group, trial, profile, system)
        if row.get("experiment") != cfg:
            raise ValueError("Native profile, seed, fault, or window mismatch")
        b = row["bindings"]
        want = expected["baseline" if group == "base" else "candidate"]
        if any(
            b.get(k) != want[k]
            for k in ("nreProduction", "rillightProduction", "harnessSHA256", "nodeSHA256")
        ):
            raise ValueError("Native sample source/helper/node identity mismatch")
        if (b.get("mediaSHA256"), b.get("mediaBytes")) != media_info[profile.startswith("ultra")]:
            raise ValueError("Native sample media mismatch for its profile")
        platform_name = system.lower().replace("darwin", "macos")
        ref = want["rillightRef"]
        if ref not in build_inputs:
            build_inputs[ref] = expected_inputs(args.rillight_root, ref, platform_name)
        build = b.get("nativeBuild", {})
        outputs = build.get("outputs", {})
        if not (
            build.get("format") == "nre-native-build/1"
            and build.get("exitCode") == 0
            and all(
                build.get("inputs", {}).get(k) == v
                for k, v in build_inputs[ref].items()
                if k != "ref"
            )
            and build.get("command") == [i.replace("{platform}", platform_name) for i in COMMAND]
            and build.get("sdkManifestSHA256")
            and build.get("buildLogSHA256")
            and outputs.get("bundleTreeSHA256")
            and outputs.get("executableSHA256")
            and outputs.get("appAotSHA256") == b.get("appAotSHA256")
            and b.get("appAotSHA256")
            and outputs.get("coreSHA256") == b.get("coreSHA256")
            and b.get("coreSHA256")
            and b.get("nativeBuildDigest") == digest(build)
        ):
            raise ValueError("Native receipt lacks matching real build/source/output provenance")
        launcher = (
            HERE / "linux_native_client.py"
            if system == "Linux"
            else args.rillight_root / "tool/acceleration_playback_smoke.py"
        )
        if b.get("nativeLauncherSHA256") != sha(launcher) or b.get("networkDriverSHA256") != {
            f: sha(HERE / f) for f in ("segmented.py", "sample_link.py", "sample_transfer.py")
        }:
            raise ValueError("Native receipt was captured with different measurement code")
        if digest(row["raw"]) != row["rawDigest"] or digest(
            {
                k: row[k]
                for k in (
                    "label",
                    "trial",
                    "profile",
                    "platform",
                    "bindings",
                    "experiment",
                    "rawDigest",
                )
            }
        ) != row.get("sampleDigest"):
            raise ValueError("Changed native trial or experimental bindings")
        problem = delivery_checks(row["raw"], profile, group, system, cfg)
        if problem:
            raise ValueError("Unusable native receipt: " + problem)
        accepted.append(row)
    return accepted


def sample_media(args, out, long=False):
    supplied = args.long_media if long else args.media
    if supplied:
        supplied = supplied.resolve(strict=True)
        digest = args.long_media_sha256 if long else args.media_sha256
        if digest:
            verify_digest(supplied, digest)
        return supplied
    p = out / ("long.mp4" if long else "control.mp4")
    logged(
        [
            "ffmpeg",
            "-nostdin",
            "-hide_banner",
            "-loglevel",
            "error",
            "-y",
            "-f",
            "lavfi",
            "-i",
            "testsrc2=size=512x288:rate=24",
            "-f",
            "lavfi",
            "-i",
            "sine=frequency=400:sample_rate=48000",
            "-t",
            "120" if long else "12",
            "-c:v",
            "libx264",
            "-b:v",
            "1M",
            "-maxrate",
            "1200k",
            "-bufsize",
            "2M",
            "-g",
            "24",
            "-preset",
            "ultrafast",
            "-c:a",
            "aac",
            "-b:a",
            "64k",
            "-movflags",
            "+faststart",
            p,
        ],
        out / (p.stem + "-media.log"),
    )
    return p


def native_cases(suite):
    if suite in ("core", "aux", "smoke", "prepare"):
        return []
    normal = [("loss1", False)] if suite != "ultra" else []
    return normal + [
        ("ultra800-clean", False),
        ("ultra800", False),
        ("ultra800-lane", False),
        ("ultra1500-clean", False),
        ("ultra1500", True),
    ]


def run_views(args, refs, paths, prefix, out):
    from matrix_native import prepare_linux_view, measure_linux, export_native_row

    system = platform.system()
    # The designated Debian acceptance uses Linux. Colima is an optional macOS
    # transport/development path and identifies its own renderer explicitly.
    engine = system
    if args.suite == "linux-native" and engine != "Linux":
        raise ValueError("Run --suite linux-native on the Debian Linux machine")
    expected = native_bindings(refs, paths, args)
    media = {
        long: sample_media(args, out, long)
        for long in {
            p.startswith("ultra")
            for p, _ in args.views
            if system != "Darwin" or not p.startswith("ultra")
        }
    }
    existing = []
    if args.native_receipt:
        receipt = read(args.native_receipt)
        if receipt.get("format") not in ("nre-native-samples/1", "nre-native-samples/2"):
            raise ValueError("Unsupported native sample receipt")
        if engine == "Linux" and any(
            r.get("platform", "Darwin") != "Linux" for r in receipt["samples"]
        ):
            # Preserve historical macOS evidence as an appendix; run every
            # required Linux display sample locally.
            import hashlib

            for r in receipt["samples"]:
                digest = hashlib.sha256(
                    json.dumps(r["raw"], sort_keys=True, separators=(",", ":")).encode()
                ).hexdigest()
                if digest != r["rawDigest"]:
                    raise ValueError("Changed auxiliary native sample")
            write(
                out / "auxiliary-native.json",
                {
                    "sourceSHA256": sha(args.native_receipt),
                    "countsTowardLinuxAcceptance": False,
                    "receipt": receipt,
                },
            )
        else:
            if args.native_receipt_harness:
                for item in expected.values():
                    item["harnessSHA256"] = sha(args.native_receipt_harness)
            existing = import_native_receipt(args.native_receipt, expected, media, engine, args)
            for item in expected.values():
                item["harnessSHA256"] = sha(paths["harness"])

    rows = []
    programs = {}
    for profile, outage in args.views:
        if system == "Darwin" and profile.startswith("ultra"):
            continue
        long = profile.startswith("ultra")
        for trial in range(1, args.native_trials + 1):
            for group in NATIVE_ORDERS[(trial - 1) % len(NATIVE_ORDERS)]:
                if profile.endswith("-lane") and group != "on":
                    continue
                key = "baseline" if group == "base" else "candidate"
                match = next(
                    (
                        r
                        for r in existing
                        if r["profile"] == profile and r["trial"] == trial and r["label"] == group
                    ),
                    None,
                )
                if match:
                    rows.append(match)
                    continue
                if key not in programs:
                    programs[key] = (prepare_linux_view if system == "Linux" else native_app)(
                        args, refs[key]["rillight"], key, out
                    )
                app, app_id = programs[key]
                d = out / f"native-{profile}-{trial}-{group}"
                try:
                    if system == "Linux":
                        raw, meta = measure_linux(
                            args,
                            group,
                            trial,
                            profile,
                            outage,
                            app,
                            paths[key + "-node"],
                            paths["harness"],
                            media[long],
                            d,
                            prefix,
                        )
                    else:
                        cmd = [
                            sys.executable,
                            args.rillight_root / "tool/acceleration_playback_smoke.py",
                            "--nre-root",
                            NRE,
                            "--media",
                            media[long],
                            "--node",
                            paths[key + "-node"],
                            "--app",
                            app,
                            "--out",
                            d,
                            "--route",
                            "online",
                            "--netem",
                            profile,
                            "--linux-harness",
                            paths["harness"],
                        ]
                        if group == "on":
                            cmd.append("--enabled")
                        with (out / (d.name + ".log")).open("w") as log:
                            subprocess.run(cmd, stdout=log, stderr=subprocess.STDOUT)
                        raw = read(d / "network/trial-1/result.json")
                        meta = read(d / "network/manifest.json")
                    row = export_native_row(
                        group,
                        trial,
                        profile,
                        engine,
                        raw,
                        meta,
                        {**expected[key], **app_id},
                        d,
                        args,
                    )
                except (OSError, ValueError, KeyError, subprocess.SubprocessError) as exc:
                    row = {
                        "label": group,
                        "trial": trial,
                        "profile": profile,
                        "platform": system,
                        "operationalFailure": True,
                        "raw": {"passed": False, "failure": str(exc)},
                    }
                rows.append(row)
                write(
                    out / "native-receipt.json", {"format": "nre-native-samples/2", "samples": rows}
                )
    write(out / "native-receipt.json", {"format": "nre-native-samples/2", "samples": rows})
    return rows


def summarize_views(views):
    def metrics(row):
        raw = row["raw"]
        c = raw["client"]
        phases = [c["beforeSeek"], c["afterSeek"]]
        return {
            "firstFrameMs": (
                c["visibleFirstFrameMs"] if row["platform"] == "Linux" else c["firstFrameMs"]
            ),
            "backendFirstFrameMs": c.get("backendFirstFrameMs", c["firstFrameMs"]),
            "seekMs": c["seekRecoveryMs"],
            "observedMs": sum(p["sampleMs"] for p in phases),
            "frameGapCount": sum(p["sampledFrameGapsOver500ms"] for p in phases),
            "frameGapMs": sum(p["frameGapTotalMs"] for p in phases),
            "bufferingMs": sum(p["sampledBufferingMs"] for p in phases),
            "recoveryMs": raw.get("outage", {}).get(
                "confirmedRecoveryMs", raw.get("fault", {}).get("confirmedPlaybackProgressMs")
            ),
        }

    result = []
    for profile in dict.fromkeys(v["profile"] for v in views):
        groups = {}
        for label in GROUP:
            subset = [v for v in views if v["profile"] == profile and v["label"] == label]
            completed = [metrics(v) for v in subset if v["raw"].get("passed")]
            by = (
                {k: [x[k] for x in completed if x[k] is not None] for k in completed[0]}
                if completed
                else {}
            )
            groups[label] = {
                "trials": len(subset),
                "completed": len(completed),
                "median": {k: statistics.median(x) for k, x in by.items() if x},
                "range": {k: [min(x), max(x)] for k, x in by.items() if x},
            }
        off, on = groups["off"], groups["on"]
        paired = {k: on["median"][k] - v for k, v in off["median"].items() if k in on["median"]}
        native_pairs = {
            g: {
                r["trial"]: metrics(r)
                for r in views
                if r["profile"] == profile and r["label"] == g and r["raw"].get("passed")
            }
            for g in ("off", "on")
        }
        common = sorted(set(native_pairs["off"]) & set(native_pairs["on"]))
        effects = {
            k: paired_effect(
                [native_pairs["off"][i][k] for i in common],
                [native_pairs["on"][i][k] for i in common],
                False,
            )
            for k in ("firstFrameMs", "seekMs", "frameGapMs", "bufferingMs", "recoveryMs")
        }
        outcome = "descriptive"
        if profile.endswith("-lane"):
            outcome = (
                "actual single-lane fault recovery"
                if groups["on"]["completed"] == groups["on"]["trials"]
                and groups["on"]["trials"] > 0
                else "recovery unverified"
            )
        elif profile.startswith("ultra"):
            if not paired or not all(
                g["trials"] == g["completed"] and g["trials"] >= 3 for g in (off, on)
            ):
                outcome = "insufficient"
            elif any(
                effects[k]["evidence"] == "adverse-beyond-observed-variation"
                for k in ("firstFrameMs", "frameGapMs")
            ):
                outcome = "startup or sustained playback median regression"
            elif profile == "ultra1500" and "recoveryMs" not in paired:
                outcome = "recovery unverified"
            elif effects["firstFrameMs"][
                "evidence"
            ] == "favorable-beyond-observed-variation" and effects["frameGapMs"]["evidence"] in (
                "unchanged-at-zero",
                "favorable-beyond-observed-variation",
            ):
                outcome = (
                    "visible startup improved; no stalls observed in either group"
                    if effects["frameGapMs"]["evidence"] == "unchanged-at-zero"
                    else "visible startup and sustained playback improved above variation"
                )
            else:
                outcome = "native improvements not established above observed variation"
        result.append(
            {
                "profile": profile,
                "groups": groups,
                "medianOnMinusOff": paired,
                "pairedEmpiricalEffects": effects,
                "assessment": outcome,
            }
        )
    return result


def render_report(out, summary, views, status, native_summary):
    content = [
        "# Long-haul acceleration verification",
        "",
        f"Run status: {status}.",
        "",
        "## Single-flow transfer",
        "",
        "| Case | Group | Complete / tried | First body ms | Effective MiB/s | Steady MiB/s | Gaps ≥500 ms | Gap total ms | Max gap ms |",
        "| --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |",
    ]

    def fmt(v):
        return "—" if v is None else f"{v:.3f}".rstrip("0").rstrip(".")

    for s in summary:
        for label, g in s["groups"].items():
            m = g["successOnlyMedian"]
            cells = [s["case"], label, f"{g['completed']} / {g['trials']}"] + [
                fmt(m[k]) for k in READ_METRICS[:-1]
            ]
            content.append("| " + " | ".join(cells) + " |")
    content += [
        "",
        "Medians use completed, verified trials. Failed baseline samples remain in the denominator and raw artifacts.",
        "",
        "## Within-trial comparison",
        "",
    ]
    content += [
        f"- {s['case']}: {s['observedDirection']}." for s in summary if "observedDirection" in s
    ]
    for s in summary:
        effects = s.get("empiricalEffects", {})
        if effects:
            for label, key in (
                ("Steady speed", "steadyMiBps"),
                ("Cumulative pauses", "gapTotalMs"),
            ):
                e = effects[key]
                content.append(
                    f"  - {label}: paired direction {e.get('pairedDirection','unknown')}, "
                    f"benefit median {fmt(e.get('benefitMedian'))}, observed variation {fmt(e.get('observedVariationMAD'))}; "
                    f"{e['evidence']}."
                )
    if views:
        content += [
            "",
            "## Actual native playback",
            "",
            "| Profile | Group | Trial | Visible first frame ms (Linux) | Backend first frame ms | Seek ms | Frame gaps ≥500 ms | Buffering ms | Recovery ms | Result |",
            "| --- | --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | --- |",
        ]
        for v in views:
            r = v["raw"]
            c = r.get("client", {})
            w = [c.get(k, {}) for k in ("beforeSeek", "afterSeek")]
            content.append(
                "| "
                + " | ".join(
                    [
                        v["profile"],
                        v["label"],
                        str(v["trial"]),
                        fmt(c.get("visibleFirstFrameMs")),
                        fmt(c.get("backendFirstFrameMs", c.get("firstFrameMs"))),
                        fmt(c.get("seekRecoveryMs")),
                        (
                            fmt(sum(p.get("sampledFrameGapsOver500ms", 0) for p in w))
                            if r.get("passed")
                            else "—"
                        ),
                        (
                            fmt(sum(p.get("sampledBufferingMs", 0) for p in w))
                            if r.get("passed")
                            else "—"
                        ),
                        fmt(c.get("recoveryAfterRestoreMs")),
                        (
                            "completed"
                            if r.get("passed")
                            else str(r.get("failure", "failed")).replace("|", "/")
                        ),
                    ]
                )
                + " |"
            )
    if native_summary:
        content += ["", "### Native end-to-end comparisons", ""]
        for row in native_summary:
            d = row["medianOnMinusOff"]
            content.append(
                f"- {row['profile']} ({row['assessment']}). On minus off: first frame {fmt(d.get('firstFrameMs'))} ms, "
                f"seek {fmt(d.get('seekMs'))} ms, cumulative frame gaps {fmt(d.get('frameGapMs'))} ms, "
                f"buffering {fmt(d.get('bufferingMs'))} ms, post-restore recovery {fmt(d.get('recoveryMs'))} ms."
            )
    content += [
        "",
        "Per-trial content hashes, actual RTT, kernel packet/drop counts, source attempts and connection counts, first-write/close events, CPU time, RSS, peer identities and failures are retained in the run directory. These local emulations do not measure public transit.",
    ]
    (out / "REPORT.md").write_text("\n".join(content) + "\n")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument(
        "--rillight-root",
        type=Path,
        default=Path(os.environ.get("NRE_MATRIX_RILLIGHT_ROOT", NRE.parent / "Rillight")),
    )
    p.add_argument("--candidate-nre", default="HEAD")
    p.add_argument("--candidate-rillight", default="HEAD")
    p.add_argument("--out", type=Path)
    p.add_argument(
        "--suite",
        choices=("full", "core", "aux", "ultra", "native", "linux-native", "smoke", "prepare"),
        default="full",
    )
    p.add_argument("--list", action="store_true")
    p.add_argument("--rounds", type=int, default=3)
    p.add_argument("--native-trials", type=int, default=3)
    p.add_argument(
        "--case",
        action="append",
        help="Run only specified transfer cases; explicitly use --native-profile to combine native tests",
    )
    p.add_argument(
        "--native-profile",
        action="append",
        choices=(
            "loss1",
            "ultra800-clean",
            "ultra800",
            "ultra800-lane",
            "ultra1500-clean",
            "ultra1500",
        ),
    )
    p.add_argument("--long-media-sha256", default=os.environ.get("NRE_MATRIX_LONG_MEDIA_SHA256"))
    p.add_argument("--media-sha256", default=os.environ.get("NRE_MATRIX_MEDIA_SHA256"))
    p.add_argument(
        "--measurement-only",
        action="store_true",
        help="Still reject candidate correctness failures; collect and report uncertain or regressing performance without the R5 performance exit code",
    )
    p.add_argument("--timeout", type=int, default=300)
    p.add_argument("--seed-base", type=int, default=731)
    p.add_argument("--seed-mode", choices=("auto", "required", "off"), default="auto")
    p.add_argument(
        "--cache",
        type=Path,
        default=Path(
            os.environ.get("NRE_MATRIX_CACHE", Path.home() / ".cache/nre-acceleration-matrix")
        ),
    )
    p.add_argument("--reuse-build", type=Path)
    p.add_argument("--builder-image", default=os.environ.get("NRE_MATRIX_DART_IMAGE"))
    for field, env in [
        ("dart-sdk", "NRE_MATRIX_DART_SDK"),
        ("pub-cache", "NRE_MATRIX_PUB_CACHE"),
        ("base-bundle", "NRE_MATRIX_BASE_BUNDLE"),
        ("candidate-bundle", "NRE_MATRIX_CANDIDATE_BUNDLE"),
        ("native-base-app", "NRE_MATRIX_NATIVE_BASE_APP"),
        ("native-candidate-app", "NRE_MATRIX_NATIVE_CANDIDATE_APP"),
        ("native-receipt", "NRE_MATRIX_NATIVE_RECEIPT"),
        ("native-receipt-harness", "NRE_MATRIX_NATIVE_RECEIPT_HARNESS"),
        ("media", "NRE_MATRIX_MEDIA"),
        ("long-media", "NRE_MATRIX_LONG_MEDIA"),
    ]:
        p.add_argument(
            "--" + field, type=Path, default=Path(os.environ[env]) if os.environ.get(env) else None
        )
    a = p.parse_args()
    if a.seed_mode == "auto" and platform.system() == "Linux":
        try:
            osinfo = platform.freedesktop_os_release()
            if osinfo.get("ID") == "debian" and osinfo.get("VERSION_ID") == "13":
                a.seed_mode = "required"
        except (AttributeError, OSError):
            pass

    if a.rounds < 1 or a.native_trials < 1 or a.timeout < 30:
        p.error("rounds/trials must be positive; use at least a 30s timeout")
    if a.rounds < 3 and not a.measurement_only and a.suite in ("full", "core", "ultra"):
        p.error(
            "formal comparative transfer cases require three rounds; use --measurement-only for exploratory samples"
        )
    a.rillight_root = a.rillight_root.resolve()
    plan = selected(a.suite)
    if a.case:
        known = {c.name for c in plan}
        if set(a.case) - known:
            p.error("one or more requested cases are outside the selected suite")
        plan = [c for c in plan if c.name in a.case]
    a.views = native_cases(a.suite)
    if a.native_profile:
        if set(a.native_profile) - {n for n, _ in a.views}:
            p.error("native profile outside the selected suite")
        a.views = [pair for pair in a.views if pair[0] in a.native_profile]
    elif a.case:
        a.views = []
    if a.list:
        print(json.dumps({"transfer": [asdict(x) for x in plan], "native": a.views}, indent=2))
        return 0
    out = (a.out or HERE / "matrix-runs" / str(time.time_ns())).resolve()
    out.mkdir(parents=True, exist_ok=False)
    print(f"Evidence directory: {out}", flush=True)
    rows = []
    views = []
    error = None
    try:
        refs = {
            "baseline": {
                "nre": revision(NRE, NRE_BASE),
                "rillight": revision(a.rillight_root, RILL_BASE),
            },
            "candidate": {
                "nre": revision(NRE, a.candidate_nre),
                "rillight": revision(a.rillight_root, a.candidate_rillight),
            },
        }
        write(
            out / "run.json",
            {
                "format": 1,
                "suite": a.suite,
                "refs": refs,
                "transferPlan": [asdict(x) for x in plan],
                "nativePlan": a.views,
                "rounds": a.rounds,
                "nativeTrials": a.native_trials,
                "host": platform.platform(),
                "driverSHA256": {
                    f.name: sha(f)
                    for f in (
                        HERE / "acceleration_matrix.py",
                        HERE / "matrix_inputs.py",
                        HERE / "matrix_native.py",
                        HERE / "build_native_fixture.py",
                        HERE / "linux_native_client.py",
                        HERE / "sample_link.py",
                        HERE / "sample_transfer.py",
                        HERE / "segmented.py",
                    )
                },
            },
        )
        prefix = linux_prefix()
        paths = prepare(a, refs, out, prefix)
        if a.suite == "prepare":
            write(
                out / "summary.json",
                {"status": "inputs-prepared", "scope": "prepare", "measurements": 0},
            )
            print(f"Verified input builds: {out/'build.json'}", flush=True)
            return 0
        for c in plan:
            for t in range(1, (a.rounds if c.repeated else 1) + 1):
                for label in ORDERS[(t - 1) % len(ORDERS)]:
                    if label not in c.variants:
                        continue
                    row = run_case(a, c, label, t, paths, prefix, out)
                    rows.append(row)
                    with (out / "transfers.jsonl").open("a") as f:
                        f.write(json.dumps(row, separators=(",", ":")) + "\n")
        if a.views:
            views = run_views(a, refs, paths, prefix, out)
    except (OSError, ValueError, RuntimeError, KeyError, subprocess.SubprocessError) as exc:
        error = str(exc)
        print(error, file=sys.stderr)
    if not views and (out / "native-receipt.json").exists():
        views = read(out / "native-receipt.json").get("samples", [])
    summary = summarize(rows, plan)
    failures = [r for r in rows if not r["passed"] and r["label"] != "base"]
    bad_views = [v for v in views if not v["raw"].get("passed") and v["label"] != "base"]
    missing = any(
        g["trials"] != (a.rounds if c.repeated else 1)
        for c, s in zip(plan, summary)
        for g in s["groups"].values()
    )
    operational = any(r.get("operationalFailure") for r in rows + views)
    status = (
        "incomplete"
        if error or missing or operational
        else "candidate-failed" if failures or bad_views else "measurements-complete"
    )
    native_summary = summarize_views(views)
    native_targets = [
        s["profile"]
        for s in native_summary
        if s["assessment"]
        not in (
            "descriptive",
            "visible startup improved; no stalls observed in either group",
            "visible startup and sustained playback improved above variation",
            "actual single-lane fault recovery",
        )
    ]
    targets = [
        s
        for s in summary
        if s.get("assessment")
        and s["assessment"] not in ("improved", "throughput-improved-no-stalls-observed")
    ]
    if not a.measurement_only and status == "measurements-complete" and (targets or native_targets):
        status = "performance-goal-not-demonstrated"
    if platform.system() != "Linux" and a.suite == "full" and status == "measurements-complete":
        status = "auxiliary-macos-complete-linux-pending"
    write(
        out / "summary.json",
        {
            "status": status,
            "nativeSummary": native_summary,
            "unmetNativeTargets": native_targets,
            "measurementOnly": a.measurement_only,
            "unmetTransferTargets": [[s["case"], s["assessment"]] for s in targets],
            "scope": a.suite,
            "error": error,
            "transfer": summary,
            "baselineFailures": [
                r["raw"] for r in rows if r["label"] == "base" and not r["passed"] and "raw" in r
            ],
            "candidateFailures": [r.get("raw", r.get("failure")) for r in failures],
            "nativeTrials": len(views),
            "nativeFailures": [[r["profile"], r["label"], r["trial"]] for r in bad_views],
            "performanceReview": "Inspect individual and aggregate directions; measurement completion alone does not establish every R5 performance goal.",
        },
    )
    render_report(out, summary, views, status, native_summary)
    print(f"{status}: {out/'REPORT.md'}", flush=True)
    return 0 if status == "measurements-complete" else 1


if __name__ == "__main__":
    sys.exit(main())
