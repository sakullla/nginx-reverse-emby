"""Build and attest an isolated Flutter playback target, or verify its prior build record."""

import argparse
import hashlib
import importlib.util
import json
import os
import stat
import subprocess
from datetime import datetime, timezone
from pathlib import Path

from matrix_inputs import logged, output, read, revision, sha, write

TARGET = "tool/acceleration_playback_smoke.dart"
HELPER = "tool/network_harness/segmented_client.dart"
SESSION = "lib/player/playback_transport_session.dart"
CONFIG = "macos/Runner/Configs/AppInfo.xcconfig"
COMMAND = ["flutter", "build", "{platform}", "--release", "--no-pub", "--target", TARGET]


def bundle_path(src, system):
    return src / (
        "build/linux/x64/release/bundle"
        if system == "linux"
        else "build/macos/Build/Products/Release/Rillight.app"
    )


def file_bytes(path):
    return os.fsencode(os.readlink(path)) if path.is_symlink() else path.read_bytes()


def expected_inputs(repo, ref, system):
    repo = repo.resolve()
    spec = importlib.util.spec_from_file_location(
        "fixture_build_overlay", repo / "tool/network_harness/prepare_native.py"
    )
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    patch = (
        module.OVERLAY
        if system == "macos"
        else module.OVERLAY.replace("Platform.isMacOS", "Platform.isLinux")
    )
    original = subprocess.check_output(["git", "-C", repo, "show", ref + ":" + SESSION])
    if original.count(module.MARKER.encode()) != 1:
        raise ValueError("Unknown native worker insertion point")
    patched = original.replace(module.MARKER.encode(), (patch + module.MARKER).encode())
    tracked = subprocess.check_output(
        [
            "git",
            "-C",
            repo,
            "ls-tree",
            "-rz",
            ref,
            "--",
            "lib",
            "packages",
            system,
            "pubspec.yaml",
            "pubspec.lock",
        ]
    )
    return {
        "ref": ref,
        "platform": system,
        "trackedTreeSHA256": hashlib.sha256(tracked).hexdigest(),
        "workerSourceSHA256": hashlib.sha256(original).hexdigest(),
        "patchedWorkerSHA256": hashlib.sha256(patched).hexdigest(),
        "fixtureDartSHA256": {d: sha(repo / d) for d in (TARGET, HELPER)},
    }


def inputs(src, repo, ref, system):
    src = src.resolve()
    repo = repo.resolve()
    if src == repo or (src / ".git").exists():
        raise ValueError("Use a private source archive, never a working repository")
    helper = repo / "tool/network_harness/prepare_native.py"
    spec = importlib.util.spec_from_file_location("fixture_build_overlay", helper)
    overlay_mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(overlay_mod)
    overlay = read(src / "fixture-overlay.json")
    patch = (
        overlay_mod.OVERLAY
        if system == "macos"
        else overlay_mod.OVERLAY.replace("Platform.isMacOS", "Platform.isLinux")
    )
    if overlay["onlyProductionOverlay"] != patch or overlay.get("platform", "macos") != system:
        raise ValueError("Fixture trust overlay does not match the selected revision and platform")
    tracked = subprocess.check_output(
        [
            "git",
            "-C",
            repo,
            "ls-tree",
            "-rz",
            ref,
            "--",
            "lib",
            "packages",
            system,
            "pubspec.yaml",
            "pubspec.lock",
        ]
    )
    algorithm = output(["git", "-C", repo, "rev-parse", "--show-object-format"])
    for item in tracked.split(b"\0"):
        if not item:
            continue
        meta, name = item.split(b"\t", 1)
        mode, kind, oid = meta.split()
        if kind != b"blob":
            raise ValueError("Unverified nested repository in native inputs")
        path = name.decode()
        data = file_bytes(src / path)
        if path == SESSION:
            if (
                hashlib.sha256(data).hexdigest() != overlay["patchedSHA256"]
                or data.count(patch.encode()) != 1
            ):
                raise ValueError("Unexpected playback worker source overlay")
            data = data.replace(patch.encode(), b"", 1)
        if system == "macos" and path == CONFIG:
            data = data.replace(
                b"PRODUCT_BUNDLE_IDENTIFIER = com.sakullla.rillight.acceleration.t7native\n",
                b"PRODUCT_BUNDLE_IDENTIFIER = com.sakullla.rillight\n",
            )
        git_hash = hashlib.new(
            algorithm, b"blob " + str(len(data)).encode() + b"\0" + data
        ).hexdigest()
        if git_hash.encode() != oid:
            raise ValueError(f"Native input changed from {ref}: {path}")
    drivers = {d: sha(src / d) for d in (TARGET, HELPER)}
    if drivers != {d: sha(repo / d) for d in drivers}:
        raise ValueError("Native measurement target differs")
    expected = expected_inputs(repo, overlay["revision"], system)
    requested = expected_inputs(repo, ref, system)
    if {k: v for k, v in expected.items() if k != "ref"} != {
        k: v for k, v in requested.items() if k != "ref"
    }:
        raise ValueError("The app source is not equivalent to the requested production revision")
    if (
        expected["patchedWorkerSHA256"] != sha(src / SESSION)
        or expected["fixtureDartSHA256"] != drivers
    ):
        raise ValueError("Native build worker or target inputs differ")
    return expected


def outputs(app, system):
    if system == "linux":
        aot = app / "lib/libapp.so"
        core = app / "lib/librillight_core.so"
        exe = app / "rillight"
    else:
        aot = app / "Contents/Frameworks/App.framework/App"
        core = app / "Contents/Frameworks/librillight_core.dylib"
        exe = app / "Contents/MacOS/Rillight"
    hashes = {}
    for path in sorted(app.rglob("*")):
        if path.is_symlink():
            hashes[path.relative_to(app).as_posix()] = "link:" + os.readlink(path)
        elif path.is_file():
            hashes[path.relative_to(app).as_posix()] = sha(path)
    return {
        "bundleTreeSHA256": digest(hashes),
        "bundleFiles": len(hashes),
        "executableSHA256": sha(exe),
        "appAotSHA256": sha(aot),
        "coreSHA256": sha(core),
    }


def digest(obj):
    return hashlib.sha256(
        json.dumps(obj, sort_keys=True, separators=(",", ":")).encode()
    ).hexdigest()


def validated_build(src, repo, ref, system, build):
    expected = inputs(src, repo, ref, system)
    app = bundle_path(src, system)
    record_path = src / "native-build.json"
    command = [x.replace("{platform}", system) for x in COMMAND]
    if build:
        sdk_name = "RILLIGHT_CORE_PREFIX" if system == "linux" else "RILLIGHT_MACOS_CORE_PREFIX"
        sdk = Path(os.environ[sdk_name])
        logged(
            [
                os.sys.executable,
                src / "packages/rillight_player/native/verify_core_dependencies.py",
                "--prefix",
                sdk,
                "--target",
                "linux-x64" if system == "linux" else "macos-universal",
                "--require-subtitles",
            ],
            src / "fixture-sdk.log",
        )
        # The private checkout has already resolved its dependencies. Record the
        # successful real build and verify that its tracked inputs stayed fixed.
        flutter = output(["flutter", "--version"])
        logged(command, src / "fixture-flutter-build.log", cwd=src)
        if inputs(src, repo, ref, system) != expected:
            raise ValueError("Source changed during native build")
        record = {
            "format": "nre-native-build/1",
            "inputs": expected,
            "outputs": outputs(app, system),
            "command": command,
            "exitCode": 0,
            "flutter": flutter,
            "sdkManifestSHA256": sha(sdk / "rillight-core-dependencies.json"),
            "buildLogSHA256": sha(src / "fixture-flutter-build.log"),
            "finishedUtc": datetime.now(timezone.utc).isoformat(),
        }
        write(record_path, record)
    if not record_path.is_file():
        raise ValueError(
            f"{app} lacks a contemporaneous native-build.json; rebuild with build_native_fixture.py"
        )
    record = read(record_path)
    if (
        record.get("format") != "nre-native-build/1"
        or record.get("inputs") != expected
        or record.get("command") != command
        or record.get("exitCode") != 0
        or record.get("outputs") != outputs(app, system)
        or record.get("buildLogSHA256") != sha(src / "fixture-flutter-build.log")
    ):
        raise ValueError("Native bundle differs from its recorded source/build/output binding")
    return app, {
        "nativeBuild": record,
        "nativeBuildDigest": digest(record),
        "appAotSHA256": record["outputs"]["appAotSHA256"],
        "coreSHA256": record["outputs"]["coreSHA256"],
    }


def main():
    p = argparse.ArgumentParser(description=__doc__)
    for k in ("source", "rillight-root"):
        p.add_argument("--" + k, required=True, type=Path)
    p.add_argument("--ref", required=True)
    p.add_argument("--platform", required=True, choices=("linux", "macos"))
    p.add_argument("--verify-only", action="store_true")
    a = p.parse_args()
    app, _ = validated_build(
        a.source.resolve(),
        a.rillight_root,
        revision(a.rillight_root, a.ref),
        a.platform,
        not a.verify_only,
    )
    print(app)


if __name__ == "__main__":
    main()
