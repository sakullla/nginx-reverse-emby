"""Actual Linux Flutter target builds and per-trial evidence binding."""

import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
from matrix_inputs import HERE, archive, logged, read, sha


def prepare_linux_view(args, ref, label, out):
    from build_native_fixture import validated_build

    supplied = args.native_base_app if label == "baseline" else args.native_candidate_app
    source = supplied.resolve(strict=True).parents[4] if supplied else out / ("linux-src-" + label)
    if not supplied:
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
                "Set RILLIGHT_CORE_PREFIX to the verified FFmpeg SDK or pass attested --native-*-app bundles"
            )
        logged(
            [
                "flutter",
                "pub",
                "get",
                "--enforce-lockfile",
                *(["--offline"] if os.environ.get("NRE_MATRIX_OFFLINE") == "1" else []),
            ],
            out / (label + "-flutter-pub.log"),
            cwd=source,
        )
    app, record = validated_build(source, args.rillight_root, ref, "linux", not supplied)
    if supplied and app != supplied.resolve():
        raise ValueError("Unexpected bundle path for the supplied source")
    logged(
        [sys.executable, source / "tool/linux_release_checks.py", "verify", app],
        out / (label + "-linux-closure.log"),
    )
    return app, record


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
        profile.removesuffix("-lane"),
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
    if profile.endswith("-lane"):
        cmd += ["--drop-lane", "client", "--native-drop"]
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


def experiment(args, group, trial, profile, engine):
    from segmented import PROFILES

    physical = profile.removesuffix("-lane")
    long = profile.startswith("ultra")
    delay, jitter, loss, rate = PROFILES[physical]
    seed = (
        (args.seed_base + 98317 * (trial - 1)) % (1 << 32)
        if engine == "Linux" and args.seed_mode != "off"
        else None
    )
    return {
        "profile": physical,
        "topology": "direct",
        "segment": "client",
        "protocol": "http",
        "https": True,
        "acceleration": "client" if group == "on" else "none",
        "transport": "tls_tcp",
        "drop_lane": "client" if profile.endswith("-lane") else None,
        "native_drop": profile.endswith("-lane"),
        "outage_ms": 2500 if profile == "ultra1500" else 0,
        "recovery_seconds": 45,
        "windowSeconds": 25 if long else 2,
        "seekMs": 55000 if long else 6000,
        "netem_seed": seed,
        "require_seed": bool(engine == "Linux" and args.seed_mode == "required"),
        "timeout": max(args.timeout, 300) if engine == "Linux" else 155,
        "oneWayDelayMs": delay,
        "oneWayJitterMs": jitter,
        "lossPercentPerDirection": loss,
        "sharedMbitPerDirection": rate,
        "mtu": 1500,
    }


def network_inputs(meta, raw, system):
    a = meta["arguments"]
    cfg = {
        k: a[k]
        for k in (
            "profile",
            "topology",
            "segment",
            "protocol",
            "https",
            "acceleration",
            "transport",
            "drop_lane",
            "native_drop",
            "outage_ms",
            "recovery_seconds",
            "netem_seed",
            "require_seed",
            "timeout",
        )
    }
    cfg.update(
        {
            k: meta[k]
            for k in (
                "oneWayDelayMs",
                "oneWayJitterMs",
                "lossPercentPerDirection",
                "sharedMbitPerDirection",
                "mtu",
            )
        }
    )
    if system == "Linux":
        cmd = a["client_command"]
        for flag, key in (("--window-seconds", "windowSeconds"), ("--seek-ms", "seekMs")):
            if flag not in cmd:
                raise ValueError("missing native measurement setting " + flag)
            cfg[key] = int(cmd[cmd.index(flag) + 1])
    else:
        cfg.update(windowSeconds=2, seekMs=6000)
    return cfg


def delivery_checks(raw, profile, group, engine, cfg):
    if not raw.get("passed"):
        return None
    c = raw.get("client", {})
    o = raw.get("origin", {})
    if o.get("peak") != 1 or o.get("rejected") != 0:
        return "source single-read invariant missing"
    facts = c.get("transportDiagnostics", {})
    if (
        c.get("routeMode") != "online"
        or facts.get("transportAttached") is not True
        or facts.get("transportWorkerExited") is not False
        or not facts.get("continuousTransfers")
    ):
        return "missing actual online playback isolate"
    if (
        not c.get("changingFlutterTexturePixels")
        or not isinstance(c.get("firstFrameMs"), (int, float))
        or c.get("seekTargetMs") != cfg["seekMs"]
        or not isinstance(c.get("seekRecoveryMs"), (int, float))
    ):
        return "missing genuine playback surface or seek evidence"
    if group == "on" and not (
        facts.get("nreSessions", 0) > 0
        and facts.get("nreLane0Bytes", 0) > 0
        and facts.get("nreLane1Bytes", 0) > 0
    ):
        return "missing negotiated lanes"
    if group != "on" and facts.get("nreSessions", 0) != 0:
        return "unexpected negotiation in control group"
    for phase in ("beforeSeek", "afterSeek"):
        w = c.get(phase, {})
        if (
            w.get("sampleMs", 0) < cfg["windowSeconds"] * 1000
            or w.get("framesAfter", 0) <= w.get("framesBefore", 0)
            or (engine == "Linux" and w.get("frameCounter") != "presentedFrames")
        ):
            return "actual sustained playback sampling settings did not match requested window"
    if engine == "Linux":
        timing = c.get("visibleFirstFrame", {})
        if not (
            isinstance(c.get("visibleFirstFrameMs"), (int, float))
            and timing.get("probes", 0) > 0
            and timing.get("sampleNs", 0) > timing.get("actionNs", 0) > 0
            and abs((timing["sampleNs"] - timing["actionNs"]) / 1e6 - c["visibleFirstFrameMs"])
            < 0.001
        ):
            return "missing independent startup-to-visible-pixels timing"
        if cfg["netem_seed"] is not None:
            seeds = raw.get("netemSeeds", {})
            for i, dest in enumerate(("agent-a", "client")):
                seed = (cfg["netem_seed"] + i) % (1 << 32)
                rec = seeds.get(dest, {})
                if rec.get("applied") != seed and (
                    cfg["require_seed"]
                    or rec.get("requested") != seed
                    or not rec.get("unsupported")
                ):
                    return "actual qdisc seed does not match requested trial"
    if cfg["outage_ms"]:
        f = raw.get("outage", {})
        if not (
            f.get("requestedMs") == cfg["outage_ms"]
            and f.get("drops", 0) > 0
            and f.get("receiverBytesAfterRestore", 0) > 0
            and 0 <= f.get("confirmedRecoveryMs", 1e30) <= cfg["recovery_seconds"] * 1000
        ):
            return "bounded path outage did not demonstrate recovery"
    elif raw.get("outage"):
        return "unexpected path outage"
    if cfg["native_drop"]:
        f = raw.get("fault", {})
        survivor = f.get("survivor", {})
        origin = f.get("originAtCut", {})
        pre, post = c.get("initial", {}), c.get("beforeSeek", {}).get("last", {})
        if not (
            f.get("segment") == "client"
            and f.get("protocol") == "tcp"
            and f.get("cutFlow") != survivor.get("flow")
            and survivor.get("flow") in f.get("preexistingPayloadFlows", [])
            and survivor.get("uniqueBytesAfterCut", 0) >= 16384
            and origin == f.get("originAtRecovery")
            and origin.get("peak") == 1
            and origin.get("attempts", 0) > 0
            and origin.get("rejected") == 0
            and 0 <= f.get("confirmedPlaybackProgressMs", 1e30) <= cfg["recovery_seconds"] * 1000
            and pre.get("coreSession")
            and pre.get("coreSession") == post.get("coreSession")
            and pre.get("timeline") is not None
            and pre.get("timeline") == post.get("timeline")
        ):
            return "missing retained playback session, surviving original lane, single-source continuity or actual native progress"
    elif raw.get("fault"):
        return "unexpected lane fault"
    return None


def export_native_row(group, trial, profile, engine, raw, meta, binding, out, args):
    from build_native_fixture import digest

    if (
        meta["nodeSHA256"] != binding["nodeSHA256"]
        or meta["harnessSHA256"] != binding["harnessSHA256"]
    ):
        raise ValueError("Native fixture binary identity mismatch")
    cfg = network_inputs(meta, raw, engine)
    if cfg != experiment(args, group, trial, profile, engine):
        raise ValueError("Actual native media/network profile differs from requested settings")
    failure = delivery_checks(raw, profile, group, engine, cfg)
    if failure:
        raw = {**raw, "passed": False, "failure": failure}
    row = {
        "label": group,
        "trial": trial,
        "profile": profile,
        "platform": engine,
        "bindings": {
            **binding,
            "mediaSHA256": meta["mediaSHA256"],
            "mediaBytes": meta["mediaBytes"],
            "networkDriverSHA256": meta["driverSHA256"],
            "nativeLauncherSHA256": (
                sha(HERE / "linux_native_client.py")
                if engine == "Linux"
                else sha(args.rillight_root / "tool/acceleration_playback_smoke.py")
            ),
        },
        "experiment": cfg,
        "raw": raw,
        "rawDigest": digest(raw),
        "directory": out.name,
    }
    row["sampleDigest"] = digest(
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
    )
    return row
