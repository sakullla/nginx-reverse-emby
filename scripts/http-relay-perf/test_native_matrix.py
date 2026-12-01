from copy import deepcopy
from pathlib import Path
from types import SimpleNamespace
import tempfile
from unittest import TestCase, mock

from acceleration_matrix import import_native_receipt
from build_native_fixture import digest, COMMAND, validated_build
from matrix_inputs import HERE, write, sha
from matrix_native import experiment, export_native_row


class NativeBindingTests(TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.work = Path(self.tmp.name)
        self.repo = HERE
        self.args = SimpleNamespace(
            seed_base=731,
            seed_mode="required",
            timeout=300,
            rillight_root=self.repo,
            native_trials=3,
            views=[("loss1", False), ("ultra1500", True), ("ultra800-lane", False)],
        )
        self.media = {}
        for long in (False, True):
            file = self.work / str(long)
            file.write_bytes(b"long-media" if long else b"short")
            self.media[long] = file
        self.binding = {
            k: "b" * 64
            for k in ("nreProduction", "rillightProduction", "nodeSHA256", "harnessSHA256")
        }
        self.binding["rillightRef"] = "r" * 40
        self.expected = {"candidate": self.binding, "baseline": self.binding}
        self.inputs = {"ref": "r" * 40, "trackedTreeSHA256": "c" * 64}
        self.build = {
            "format": "nre-native-build/1",
            "inputs": self.inputs,
            "outputs": {
                "appAotSHA256": "a" * 64,
                "coreSHA256": "c" * 64,
                "executableSHA256": "e" * 64,
                "bundleTreeSHA256": "f" * 64,
            },
            "command": [x.replace("{platform}", "linux") for x in COMMAND],
            "exitCode": 0,
            "buildLogSHA256": "0" * 64,
            "sdkManifestSHA256": "1" * 64,
        }

    def row(self, profile):
        group = "on"
        cfg = experiment(self.args, group, 2, profile, "Linux")
        long = profile.startswith("ultra")
        seeds = {
            "agent-a": {"applied": cfg["netem_seed"]},
            "client": {"applied": cfg["netem_seed"] + 1},
        }
        phase = {
            "sampleMs": cfg["windowSeconds"] * 1000,
            "framesBefore": 1,
            "framesAfter": 20,
            "frameCounter": "presentedFrames",
            "last": {"timeline": 1, "coreSession": "active"},
        }
        raw = {
            "passed": True,
            "origin": {"peak": 1, "rejected": 0},
            "netemSeeds": seeds,
            "client": {
                "routeMode": "online",
                "firstFrameMs": 1,
                "visibleFirstFrameMs": 3,
                "visibleFirstFrame": {"probes": 2, "actionNs": 1, "sampleNs": 3000001},
                "seekRecoveryMs": 2,
                "seekTargetMs": cfg["seekMs"],
                "changingFlutterTexturePixels": True,
                "initial": {"timeline": 1, "coreSession": "active"},
                "beforeSeek": phase,
                "afterSeek": phase,
                "transportDiagnostics": {
                    "transportAttached": True,
                    "transportWorkerExited": False,
                    "continuousTransfers": True,
                    "nreSessions": 1,
                    "nreLane0Bytes": 12000,
                    "nreLane1Bytes": 13000,
                },
            },
        }
        if cfg["outage_ms"]:
            raw["outage"] = {
                "requestedMs": 2500,
                "drops": 2,
                "receiverBytesAfterRestore": 20000,
                "confirmedRecoveryMs": 200,
            }
        if cfg["native_drop"]:
            origin = {"attempts": 2, "httpAccepts": 1, "peak": 1, "rejected": 0}
            raw["fault"] = {
                "segment": "client",
                "protocol": "tcp",
                "cutFlow": "c1",
                "preexistingPayloadFlows": ["c1", "c2"],
                "survivor": {"flow": "c2", "uniqueBytesAfterCut": 20000},
                "originAtCut": origin,
                "originAtRecovery": dict(origin),
                "confirmedPlaybackProgressMs": 100,
            }
        binding = {
            **self.binding,
            "nativeBuild": self.build,
            "nativeBuildDigest": digest(self.build),
            "appAotSHA256": "a" * 64,
            "coreSHA256": "c" * 64,
        }
        m = {
            "nodeSHA256": binding["nodeSHA256"],
            "harnessSHA256": binding["harnessSHA256"],
            "mediaSHA256": sha(self.media[long]),
            "mediaBytes": self.media[long].stat().st_size,
            "driverSHA256": {
                f: sha(HERE / f) for f in ("segmented.py", "sample_link.py", "sample_transfer.py")
            },
            **cfg,
            "arguments": {
                **cfg,
                "client_command": [
                    "test",
                    "--window-seconds",
                    str(cfg["windowSeconds"]),
                    "--seek-ms",
                    str(cfg["seekMs"]),
                ],
            },
        }
        return export_native_row(group, 2, profile, "Linux", raw, m, binding, self.work, self.args)

    def accept(self, rows):
        path = self.work / "receipt.json"
        write(path, {"format": "nre-native-samples/2", "samples": rows})
        with mock.patch("build_native_fixture.expected_inputs", return_value=self.inputs):
            return import_native_receipt(path, self.expected, self.media, "Linux", self.args)

    def test_profile_media_and_fault_bindings(self):
        rows = [self.row(n) for n, _ in self.args.views]
        self.assertEqual(len(self.accept(rows)), 3)
        for section, key, value in (
            ("experiment", "netem_seed", 732),
            ("experiment", "outage_ms", 0),
            ("experiment", "windowSeconds", 2),
            ("bindings", "mediaSHA256", sha(self.media[False])),
        ):
            changed = deepcopy(rows[1])
            changed[section][key] = value
            with self.assertRaises(ValueError):
                self.accept([changed])
        broken = deepcopy(rows[0])
        broken["bindings"]["nativeBuild"]["exitCode"] = 1
        with self.assertRaises(ValueError):
            self.accept([broken])

    def test_existing_binary_needs_contemporaneous_build_manifest(self):
        with mock.patch("build_native_fixture.inputs", return_value=self.inputs):
            with self.assertRaisesRegex(ValueError, "contemporaneous"):
                validated_build(self.work, self.repo, "r" * 40, "linux", False)
            stamp = self.work / "native-build.json"
            log = self.work / "fixture-flutter-build.log"
            log.write_text("build completed")
            write(stamp, {**self.build, "buildLogSHA256": sha(log)})
            with mock.patch(
                "build_native_fixture.outputs",
                return_value={**self.build["outputs"], "coreSHA256": "0" * 64},
            ):
                with self.assertRaisesRegex(ValueError, "differs"):
                    validated_build(self.work, self.repo, "r" * 40, "linux", False)

    def test_missing_pixels_or_replaced_lane_fails(self):
        for key in ("visibleFirstFrameMs", "visibleFirstFrame"):
            r = self.row("loss1")
            r["raw"]["client"].pop(key)
            r["rawDigest"] = digest(r["raw"])
            r["sampleDigest"] = digest(
                {
                    k: r[k]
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
            with self.assertRaises(ValueError):
                self.accept([r])
        r = self.row("ultra800-lane")
        r["raw"]["fault"]["survivor"]["flow"] = "new-stream"
        r["rawDigest"] = digest(r["raw"])
        r["sampleDigest"] = digest(
            {
                k: r[k]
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
        with self.assertRaises(ValueError):
            self.accept([r])
