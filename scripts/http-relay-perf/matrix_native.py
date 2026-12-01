"""Actual Linux Flutter target builds and per-trial evidence binding."""

import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
from matrix_inputs import HERE, archive, logged, read, sha


def prepare_linux_view(args, ref, label, out):
    supplied = args.native_base_app if label == "baseline" else args.native_candidate_app
    if supplied:
        bundle = supplied.resolve(strict=True)
    else:
        source = out / ("linux-src-" + label)
        archive(args.rillight_root, ref, source)
        logged(
            [
                sys.executable,
                args.rillight_root / "tool/network_harness/prepare_native.py",
                "--platform",
                "linux",
                "--checkout",
                source,
                "--ref",
                ref,
            ],
            out / (label + "-linux-overlay.log"),
        )
        if not os.environ.get("RILLIGHT_CORE_PREFIX"):
            raise ValueError(
                "Set RILLIGHT_CORE_PREFIX to the verified Linux FFmpeg SDK or pass existing --native-*-app bundles"
            )
        logged(["flutter", "pub", "get"], out / (label + "-flutter-pub.log"), cwd=source)
        logged(
            [
                "flutter",
                "build",
                "linux",
                "--release",
                "--no-pub",
                "--target",
                "tool/acceleration_playback_smoke.dart",
            ],
            out / (label + "-linux-build.log"),
            cwd=source,
        )
        bundle = source / "build/linux/x64/release/bundle"
    # bundle, release, x64, linux, build, source
    source = bundle.parents[4]
    overlay = read(source / "fixture-overlay.json")
    before = subprocess.check_output(
        [
            "git",
            "-C",
            args.rillight_root,
            "show",
            ref + ":lib/player/playback_transport_session.dart",
        ]
    )
    file = source / "lib/player/playback_transport_session.dart"
    if (
        overlay["revision"] != ref
        or sha(file) != overlay["patchedSHA256"]
        or file.read_bytes().replace(overlay["onlyProductionOverlay"].encode(), b"", 1) != before
    ):
        raise ValueError("Unexpected Linux native worker source or trust overlay")
    for driver in (
        "tool/acceleration_playback_smoke.dart",
        "tool/network_harness/segmented_client.dart",
    ):
        if sha(source / driver) != sha(args.rillight_root / driver):
            raise ValueError("Linux bundle measurement target differs")
    logged(
        [sys.executable, source / "tool/linux_release_checks.py", "verify", bundle],
        out / (label + "-linux-closure.log"),
    )
    cores = list((bundle / "lib").glob("librillight_core.so*"))
    if not cores:
        raise ValueError("Linux bundle has no FFmpeg core")
    return bundle, {
        "rillight": ref,
        "appAotSHA256": sha(bundle / "lib/libapp.so"),
        "coreSHA256": sha(cores[0]),
        "trustOverlaySHA256": sha(source / "fixture-overlay.json"),
    }


def measure_linux(args, group, trial, profile, outage, app, node, harness, media, out, prefix):
    cmd = [
        *prefix,
        "env",
        "PYTHONDONTWRITEBYTECODE=1",
        "python3",
        HERE / "segmented.py",
        "--harness",
        harness,
        "--node",
        node,
        "--segment",
        "client",
        "--topology",
        "direct",
        "--protocol",
        "http",
        "--https",
        "--profile",
        profile,
        "--media",
        media,
        "--media-type",
        "video/mp4",
        "--output",
        out,
        "--trials",
        "1",
        "--timeout",
        str(max(args.timeout, 300)),
        "--acceleration",
        "client" if group == "on" else "none",
    ]
    if args.seed_mode != "off":
        cmd += ["--netem-seed", str((args.seed_base + 98317 * (trial - 1)) % (1 << 32))]
        if args.seed_mode == "required":
            cmd += ["--require-seed"]
    if outage:
        cmd += ["--outage-ms", "2500"]
    cmd += [
        "--client-command",
        "python3",
        HERE / "linux_native_client.py",
        "--bundle",
        app,
        "--window-seconds",
        "25" if profile.startswith("ultra") else "2",
        "--seek-ms",
        "55000" if profile.startswith("ultra") else "6000",
    ]
    with out.with_suffix(".log").open("w") as log:
        subprocess.run(list(map(str, cmd)), stdout=log, stderr=subprocess.STDOUT)
    return read(out / "trial-1/result.json"), read(out / "manifest.json")


def export_native_row(group, trial, profile, engine, raw, meta, binding, out):
    c = raw.get("client", {})
    if (
        meta["nodeSHA256"] != binding["nodeSHA256"]
        or meta["harnessSHA256"] != binding["harnessSHA256"]
    ):
        raise ValueError("Native fixture binary identity mismatch")
    failure = None
    if raw.get("passed"):
        facts = c.get("transportDiagnostics", {})
        if (
            c.get("routeMode") != "online"
            or facts.get("transportAttached") is not True
            or facts.get("transportWorkerExited") is not False
        ):
            failure = "missing actual online playback isolate"
        elif (
            not c.get("changingFlutterTexturePixels")
            or c.get("firstFrameMs") is None
            or c.get("seekRecoveryMs") is None
        ):
            failure = "missing frame, seek, or visible pixel evidence"
        elif group == "on" and (
            not facts.get("nreSessions")
            or not facts.get("nreLane0Bytes")
            or not facts.get("nreLane1Bytes")
        ):
            failure = "missing negotiated lanes"
        if profile.startswith("ultra") and engine == "Linux":
            for phase in ("beforeSeek", "afterSeek"):
                w = c.get(phase, {})
                if w.get("sampleMs", 0) < 25000 or w.get("framesAfter", 0) <= w.get(
                    "framesBefore", 0
                ):
                    failure = "long playback window did not show sustained real frames"
            if profile == "ultra1500":
                f = raw.get("outage", {})
                if not (
                    f.get("drops", 0) > 0
                    and f.get("receiverBytesAfterRestore", 0) > 0
                    and 0 <= f.get("confirmedRecoveryMs", 1e30) <= 45000
                ):
                    failure = "bounded path outage did not demonstrate recovery"
        if failure:
            raw = {**raw, "passed": False, "failure": failure}
    return {
        "label": group,
        "trial": trial,
        "profile": profile,
        "platform": engine,
        "bindings": {
            **binding,
            "mediaSHA256": meta["mediaSHA256"],
            "mediaBytes": meta["mediaBytes"],
        },
        "raw": raw,
        "rawDigest": hashlib.sha256(
            json.dumps(raw, sort_keys=True, separators=(",", ":")).encode()
        ).hexdigest(),
        "directory": out.name,
    }
