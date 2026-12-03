"""Run the Rillight Linux release target inside segmented.py's actual client namespace."""

import argparse
import contextlib
import hashlib
import json
import os
from pathlib import Path
import shutil
import struct
import subprocess
import sys
import tempfile
import time


def stop(p):
    if p.poll() is None:
        p.terminate()
        try:
            p.wait(timeout=3)
        except subprocess.TimeoutExpired:
            p.kill()
            p.wait()


def capture(pid, target, evidence, stage, probe=False):
    from PIL import Image

    if Path(f"/proc/{pid}/exe").resolve() != target:
        raise ValueError("validation process identity changed")
    found = subprocess.run(
        ["xdotool", "search", "--onlyvisible", "--pid", str(pid)], capture_output=True, text=True
    )
    candidates = []
    for window in found.stdout.split():
        if not window.isdecimal():
            continue
        geom = subprocess.check_output(
            ["xdotool", "getwindowgeometry", "--shell", window], text=True
        )
        dims = dict(x.split("=", 1) for x in geom.splitlines() if "=" in x)
        w, h = int(dims["WIDTH"]), int(dims["HEIGHT"])
        if w >= 320 and h >= 180:
            candidates.append((w * h, window))
    if not candidates:
        if probe:
            return None
        raise ValueError("no visible Rillight window belonging to validation PID")
    window = max(candidates)[1]
    # Never take a root-window or desktop image. Exclude window edges from the
    # pixel evidence to avoid measuring decorations instead of decoded video.
    data = subprocess.check_output(["xwd", "-silent", "-id", window])
    sampled_ns = time.monotonic_ns()
    header = struct.unpack(">25I", data[:100])
    if (
        header[1] != 7
        or header[7] != 0
        or header[11] not in (24, 32)
        or header[14:17] != (0xFF0000, 0xFF00, 0xFF)
    ):
        raise ValueError("unexpected XWD pixel layout")
    width, height = header[4:6]
    pixels = data[header[0] + 12 * header[19] :]
    image = Image.frombytes(
        "RGB", (width, height), pixels, "raw", "BGRX" if header[11] == 32 else "BGR", header[12], 1
    )
    video = image.crop((width // 5, height // 5, width * 4 // 5, height * 4 // 5))
    video.thumbnail((512, 288))
    samples = list(video.getdata())
    bins = {(r >> 4, g >> 4, b >> 4) for r, g, b in samples}
    colored = sum(max(rgb) - min(rgb) > 24 for rgb in samples)
    if colored / len(samples) < 0.05 or len(bins) < 4:
        if probe:
            return None
        raise ValueError("too few colored pixels in the displayed video area")
    video.save(evidence / ("texture-" + stage + ".png"))
    result = {
        "width": video.width,
        "height": video.height,
        "colorBins": len(bins),
        "windowId": int(window),
        "fingerprint": int.from_bytes(hashlib.sha256(video.tobytes()).digest()[:4], "big"),
    }
    tmp = evidence / ("x11-" + stage + ".tmp")
    tmp.write_text(json.dumps(result))
    tmp.replace(evidence / ("x11-" + stage + ".json"))
    return sampled_ns


def display_client(args):
    env = os.environ.copy()
    result_path = Path(env["SAMPLE_RESULT"])
    archive = result_path.parent / "native"
    archive.mkdir()
    result = {
        "complete": False,
        "routeMode": "online",
        "platform": "Linux",
        "renderer": "isolated X11 release application",
    }
    target = (args.bundle / "rillight").resolve(strict=True)
    with tempfile.TemporaryDirectory(
        prefix="rv-", dir="/tmp"
    ) as dirname, contextlib.ExitStack() as stack:
        work = Path(dirname)
        for name in ("run", "conf", "data", "cache", "state", "evidence"):
            (work / name).mkdir(mode=0o700)
        evidence = work / "evidence"
        shutil.copyfile(env["SAMPLE_CA_CERT"], evidence / "ca.pem")
        env.update(
            XDG_RUNTIME_DIR=str(work / "run"),
            XDG_CONFIG_HOME=str(work / "conf"),
            XDG_DATA_HOME=str(work / "data"),
            XDG_CACHE_HOME=str(work / "cache"),
            XDG_STATE_HOME=str(work / "state"),
            LANG="C.UTF-8",
            LC_ALL="C.UTF-8",
            LIBGL_ALWAYS_SOFTWARE="1",
            GDK_BACKEND="x11",
            GSETTINGS_BACKEND="memory",
            PULSE_SERVER="unix:" + str(work / "pulse"),
            PULSE_SINK="validation",
            RILLIGHT_ACCELERATION_EVIDENCE=str(evidence),
            SAMPLE_CA_CERT=str(evidence / "ca.pem"),
            SAMPLE_ROUTE="online",
            SAMPLE_NRE=env["HARNESS_CLIENT_ACCELERATION"],
            SAMPLE_INSTALL_FIXTURE_CA="1",
            SAMPLE_VISIBLE_START="1",
            SAMPLE_SEEK_MS=str(args.seek_ms),
            SAMPLE_WINDOW_SECONDS=str(args.window_seconds),
            SAMPLE_OPEN_LIMIT="95",
            SAMPLE_SEEK_LIMIT="70",
        )
        # Keep the fixture-specific trust inside the validation worker. The CA
        # need not be trusted by the Debian host or installed in its system store.
        for key in (
            "LD_LIBRARY_PATH",
            "LD_PRELOAD",
            "LD_AUDIT",
            "SAMPLE_FORWARD_PORT",
            "SSL_CERT_FILE",
        ):
            env.pop(key, None)
        try:
            pulse_log = stack.enter_context((archive / "pulse.log").open("w"))
            pulse = subprocess.Popen(
                [
                    "pulseaudio",
                    "-n",
                    "--daemonize=no",
                    "--exit-idle-time=-1",
                    "-L",
                    f"module-native-protocol-unix socket={work/'pulse'} auth-anonymous=1",
                    "-L",
                    "module-null-sink sink_name=validation rate=48000 channels=2",
                ],
                env=env,
                stdout=pulse_log,
                stderr=subprocess.STDOUT,
            )
            stack.callback(stop, pulse)
            deadline = time.monotonic() + 8
            while time.monotonic() < deadline:
                if pulse.poll() is not None:
                    raise RuntimeError("private PulseAudio failed to start")
                if (
                    subprocess.run(
                        ["pactl", "info"],
                        env=env,
                        stdout=subprocess.DEVNULL,
                        stderr=subprocess.DEVNULL,
                    ).returncode
                    == 0
                ):
                    break
                time.sleep(0.1)
            else:
                raise RuntimeError("private PulseAudio never became ready")
            log = stack.enter_context((archive / "player.log").open("w"))
            player = subprocess.Popen([str(target)], env=env, stdout=log, stderr=subprocess.STDOUT)
            stack.callback(stop, player)
            end = time.monotonic() + int(env["SAMPLE_TIMEOUT"]) - 1
            captured = set()
            play_action_ns = None
            first_visible_ns = None
            last_probe_ns = 0
            last_empty_ms = 0
            probes = 0
            while player.poll() is None and time.monotonic() < end:
                if play_action_ns is None:
                    ready = evidence / "play-ready"
                    if ready.is_file() and ready.read_text() == str(player.pid):
                        play_action_ns = time.monotonic_ns()
                        (evidence / "play-action").write_text(str(play_action_ns))
                if play_action_ns is not None and first_visible_ns is None and time.monotonic_ns() - last_probe_ns >= 60_000_000:
                    last_probe_ns = time.monotonic_ns()
                    probes += 1
                    first_visible_ns = capture(player.pid, target, evidence, "first-visible", probe=True)
                    if first_visible_ns is None:
                        last_empty_ms = (last_probe_ns - play_action_ns) / 1e6
                for stage in ("before", "after"):
                    marker = evidence / ("request-" + stage)
                    if (
                        stage not in captured
                        and marker.is_file()
                        and marker.read_text() == str(player.pid)
                    ):
                        capture(player.pid, target, evidence, stage)
                        captured.add(stage)
                time.sleep(0.025)
            if player.poll() is None:
                raise RuntimeError("native player timeout")
            row = evidence / "player.json"
            if row.is_file():
                result.update(json.loads(row.read_text()))
            result["appExit"] = player.returncode
            result["backendFirstFrameMs"] = result.get("firstFrameMs")
            result["visibleFirstFrameMs"] = ((first_visible_ns - play_action_ns) / 1e6
                                             if first_visible_ns is not None and play_action_ns is not None else None)
            result["visibleFirstFrame"] = {"action": "observer releases play before backend.open",
                "actionNs": play_action_ns, "sampleNs":first_visible_ns, "probes":probes,
                "lastEmptyProbeMs":last_empty_ms, "clock":"Linux monotonic"}
            if not result["visibleFirstFrameMs"]:
                raise RuntimeError("missing visible startup evidence in the validation window")
            if player.returncode or not result["complete"] or captured != {"before", "after"}:
                raise RuntimeError(
                    result.get("error", "missing genuine Linux playback or display samples")
                )
        except Exception as exc:
            result.update(complete=False, error=str(exc))
        finally:
            for file in evidence.glob("texture-*.png"):
                shutil.copyfile(file, archive / file.name)
            result_path.write_text(json.dumps(result, indent=2) + "\n")
    return 0 if result["complete"] else 1


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--bundle", required=True, type=Path)
    p.add_argument("--window-seconds", type=int, default=2)
    p.add_argument("--seek-ms", type=int, default=6000)
    p.add_argument("--in-display", action="store_true", help=argparse.SUPPRESS)
    args = p.parse_args()
    if not 1 <= args.window_seconds <= 120 or args.seek_ms <= 0:
        p.error("invalid sampling window or seek target")
    if args.in_display:
        return display_client(args)
    return subprocess.run(
        [
            "xvfb-run",
            "-a",
            "-s",
            "-screen 0 1280x720x24 +extension GLX +render -noreset",
            "dbus-run-session",
            "--",
            sys.executable,
            __file__,
            *sys.argv[1:],
            "--in-display",
        ]
    ).returncode


if __name__ == "__main__":
    sys.exit(main())
