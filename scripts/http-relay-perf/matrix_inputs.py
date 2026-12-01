"""Source-bound builds and reuse of the NRE/Rillight comparison executables."""

import hashlib
import importlib.util
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
NRE = HERE.parents[1]
NRE_BASE = "eeed4672d32fb7660efe6f85e326ec753580fb1a"
RILL_BASE = "4044caa73b1574d91d72e5790e88468b4df481a0"


def sha(path):
    h = hashlib.sha256()
    with path.open("rb") as stream:
        for chunk in iter(lambda: stream.read(1 << 20), b""):
            h.update(chunk)
    return h.hexdigest()


def write(path, obj):
    path.write_text(json.dumps(obj, ensure_ascii=False, indent=2, allow_nan=False) + "\n")


def read(path):
    return json.loads(path.read_text())


def output(cmd, **kw):
    return subprocess.check_output(list(map(str, cmd)), text=True, **kw).strip()


def revision(repo, ref):
    return output(["git", "-C", repo, "rev-parse", "--verify", ref + "^{commit}"])


def archive(repo, ref, dest, paths=()):
    dest.mkdir(parents=True, exist_ok=False)
    with subprocess.Popen(
        ["git", "-C", repo, "archive", ref, *paths], stdout=subprocess.PIPE
    ) as sender:
        subprocess.run(["tar", "-xf", "-", "-C", dest], stdin=sender.stdout, check=True)
        if sender.wait():
            raise RuntimeError(f"Could not export {ref}")


def logged(command, log, **kwargs):
    print("+", " ".join(map(str, command)), flush=True)
    with log.open("w") as stream:
        subprocess.run(
            list(map(str, command)), stdout=stream, stderr=subprocess.STDOUT, check=True, **kwargs
        )


def rill_spec(repo, ref, scratch):
    loader = importlib.util.spec_from_file_location(
        "matrix_player_inputs", repo / "tool/player_network_checks.py"
    )
    module = importlib.util.module_from_spec(loader)
    loader.loader.exec_module(module)
    return module.prepare_context(repo, scratch, ref, "tool/network_harness/segmented_client.dart")


def validate_bundle(root, expected, ref, arch):
    manifest = read(root / "manifest.json")
    if manifest.get("ref") != ref or any(manifest.get(k) != v for k, v in expected.items()):
        raise ValueError(f"{root}: Dart bundle source or driver mismatch for {ref}")
    directory = root / "native/bundle"
    actual = {
        p.relative_to(directory).as_posix(): sha(p) for p in directory.rglob("*") if p.is_file()
    }
    if (
        not actual
        or actual != manifest.get("bundle")
        or not any(p.startswith("lib/") for p in actual)
    ):
        raise ValueError(f"{root}: native bundle content changed or link hook is absent")
    binary = directory / "bin/segmented_client"
    with binary.open("rb") as stream:
        header = stream.read(20)
    if (
        header[:4] != b"\x7fELF"
        or int.from_bytes(header[18:20], "little") != {"arm64": 183, "amd64": 62}[arch]
    ):
        raise ValueError(f"{root}: executable is not built for Linux {arch}")
    return binary


def make_builder(args, dest):
    """Use supplied offline toolchain or build a pinned Dart SDK + clang image."""
    if args.builder_image:
        return args.builder_image
    sdk_line = (args.rillight_root / "tool/network_harness/Dockerfile").read_text().splitlines()[0]
    if not sdk_line.startswith("FROM dart:") or "@sha256:" not in sdk_line:
        raise ValueError("Network harness requires a pinned Dart SDK image")
    image = "nre-rillight-aot:" + hashlib.sha256(sdk_line.encode()).hexdigest()[:16]
    if subprocess.run(
        ["docker", "image", "inspect", image], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL
    ).returncode:
        context = dest / "dart-builder"
        context.mkdir()
        (context / "Dockerfile").write_text(
            sdk_line
            + "\nRUN apt-get update && apt-get install -y --no-install-recommends clang build-essential\n"
        )
        logged(["docker", "build", "-t", image, context], dest / "dart-builder.log")
    return image


def prepare(args, refs, out, linux):
    arch_name = output([*linux, "uname", "-m"])
    arch = {"x86_64": "amd64", "aarch64": "arm64", "arm64": "arm64"}.get(arch_name)
    if not arch:
        raise ValueError(f"Unsupported Linux validation architecture {arch_name}")
    overlay_dir = NRE / "go-agent/testing/proxyperf"
    overlays = {p.name: sha(p) for p in overlay_dir.glob("*.go") if not p.name.endswith("_test.go")}
    harness_files = {p.name: sha(p) for p in HERE.glob("*.go") if not p.name.endswith("_test.go")}
    harness_files["go.mod"] = sha(HERE / "go.mod")
    key = {"format": 1, "refs": refs, "arch": arch, "fixtureGo": overlays, "harness": harness_files}
    specs = {}
    for label in ("baseline", "candidate"):
        with tempfile.TemporaryDirectory() as tmp:
            specs[label] = rill_spec(args.rillight_root, refs[label]["rillight"], Path(tmp))
    key["dartInputs"] = {
        label: hashlib.sha256(json.dumps(spec, sort_keys=True).encode()).hexdigest()
        for label, spec in specs.items()
    }
    code = hashlib.sha256(json.dumps(key, sort_keys=True).encode()).hexdigest()[:24]
    cache = args.cache.resolve()
    cache.mkdir(parents=True, exist_ok=True)
    dest = cache / code if not args.reuse_build else args.reuse_build.resolve()
    receipt = dest / "build.json"

    def load():
        rec = read(receipt)
        if rec["inputs"] != key:
            raise ValueError("Build inputs differ from the supplied cached build")
        paths = {}
        for artifact in ("harness", "baseline-node", "candidate-node"):
            p = dest / artifact
            if sha(p) != rec["binaries"][artifact]:
                raise ValueError(f"Digest mismatch for {p}")
            paths[artifact] = p
        for label in ("baseline", "candidate"):
            paths[label + "-client"] = validate_bundle(
                dest / (label + "-bundle"), specs[label], refs[label]["rillight"], arch
            )
        write(out / "build.json", {**rec, "cacheDirectory": str(dest)})
        return paths

    if receipt.is_file() or args.reuse_build:
        return load()
    # Only publish reusable artifacts after both nodes and both Dart bundles validate.
    with tempfile.TemporaryDirectory(prefix=code + "-", dir=cache) as tmp:
        staging = Path(tmp)
        with tempfile.TemporaryDirectory(prefix="source-", dir=staging) as src:
            export = Path(src)
            env = {**os.environ, "CGO_ENABLED": "0", "GOOS": "linux", "GOARCH": arch}
            build = ["go", "build", "-trimpath", "-buildvcs=false"]
            logged(
                [*build, "-o", staging / "harness", "."],
                out / "harness-build.log",
                cwd=HERE,
                env=env,
            )
            for label in ("baseline", "candidate"):
                node = export / label
                archive(NRE, refs[label]["nre"], node, ["go-agent", "plugin-sdk"])
                fixture = node / "go-agent/testing/proxyperf"
                # Replace the test-only command; all production packages come from this exact revision.
                shutil.rmtree(fixture)
                fixture.mkdir()
                for name in overlays:
                    shutil.copyfile(overlay_dir / name, fixture / name)
                logged(
                    [
                        *build,
                        "-tags=integration",
                        "-o",
                        staging / (label + "-node"),
                        "./testing/proxyperf",
                    ],
                    out / (label + "-node-build.log"),
                    cwd=node / "go-agent",
                    env=env,
                )
                bundle = staging / (label + "-bundle")
                supplied = args.base_bundle if label == "baseline" else args.candidate_bundle
                if supplied:
                    validate_bundle(supplied, specs[label], refs[label]["rillight"], arch)
                    bundle.mkdir()
                    shutil.copyfile(supplied / "manifest.json", bundle / "manifest.json")
                    shutil.copytree(supplied / "native", bundle / "native")
                else:
                    cmd = [
                        sys.executable,
                        args.rillight_root / "tool/network_harness/build_segmented.py",
                        "--out",
                        bundle,
                        "--ref",
                        refs[label]["rillight"],
                    ]
                    if platform.system() != "Linux" or args.builder_image:
                        cmd += ["--docker-image", make_builder(args, export)]
                    for flag, path in (
                        ("--dart-sdk", args.dart_sdk),
                        ("--pub-cache", args.pub_cache),
                    ):
                        if path:
                            cmd.extend((flag, path))
                    logged(cmd, out / (label + "-dart-build.log"))
                    shutil.rmtree(bundle / "source")
                validate_bundle(bundle, specs[label], refs[label]["rillight"], arch)
        rec = {
            "inputs": key,
            "go": output(["go", "version"]),
            "binaries": {
                n: sha(staging / n) for n in ("harness", "baseline-node", "candidate-node")
            },
        }
        write(staging / "build.json", rec)
        try:
            staging.rename(dest)
        except OSError:
            if not receipt.is_file():
                raise
    return load()


def native_app(args, ref, label, out):
    supplied = args.native_base_app if label == "baseline" else args.native_candidate_app
    if supplied:
        app = supplied.resolve(strict=True)
        source = app.parents[5]
    else:
        source = out / ("macos-src-" + label)
        archive(args.rillight_root, ref, source)
        tool = args.rillight_root / "tool/network_harness/prepare_native.py"
        logged(
            [sys.executable, tool, "--checkout", source, "--ref", ref],
            out / (label + "-overlay.log"),
        )
        for key in (
            "RILLIGHT_MACOS_CORE_PREFIX",
            "RILLIGHT_MACOS_CORE_DYLIB",
            "RILLIGHT_MACOS_CORE_SHA256",
        ):
            if not os.environ.get(key):
                raise ValueError(
                    "Native target needs the verified macOS SDK/core environment, existing --native-*-app or --native-receipt"
                )
        logged(["flutter", "pub", "get"], out / (label + "-flutter-pub.log"), cwd=source)
        logged(
            [
                "flutter",
                "build",
                "macos",
                "--release",
                "--no-pub",
                "--target",
                "tool/acceleration_playback_smoke.dart",
            ],
            out / (label + "-app.log"),
            cwd=source,
        )
        app = source / "build/macos/Build/Products/Release/Rillight.app"
    overlay = read(source / "fixture-overlay.json")
    original = output(["git", "-C", args.rillight_root, "rev-parse", ref])
    source_file = overlay["path"]
    if (
        source_file != "lib/player/playback_transport_session.dart"
        or overlay["revision"] != original
    ):
        raise ValueError(f"{label}: native app overlay source mismatch")
    before = subprocess.check_output(
        ["git", "-C", args.rillight_root, "show", ref + ":" + source_file]
    )
    patched = (source / source_file).read_bytes()
    added = overlay["onlyProductionOverlay"].encode()
    if (
        not added
        or patched.count(added) != 1
        or patched.replace(added, b"", 1) != before
        or sha(source / source_file) != overlay["patchedSHA256"]
    ):
        raise ValueError(f"{label}: unexpected production edits in trust overlay")
    for harness in (
        "tool/acceleration_playback_smoke.dart",
        "tool/network_harness/segmented_client.dart",
    ):
        if sha(source / harness) != sha(args.rillight_root / harness):
            raise ValueError(f"{label}: app uses a different native measurement target")
    return app, {
        "rillight": ref,
        "trustOverlaySHA256": sha(source / "fixture-overlay.json"),
        "appAotSHA256": sha(app / "Contents/Frameworks/App.framework/App"),
        "coreSHA256": sha(app / "Contents/Frameworks/librillight_core.dylib"),
    }
