import unittest
from acceleration_matrix import (
    cases,
    selected,
    summarize,
    native_cases,
    required_unique,
    READ_METRICS,
)


class MatrixTests(unittest.TestCase):
    def test_plan(self):
        all_cases = selected("full")
        self.assertEqual(len({c.name for c in all_cases}), len(all_cases))
        self.assertTrue(all(c.protocol == "http" for c in all_cases if c.consumer != "plain"))
        self.assertEqual({800, 1500}, {int(p[5:].split("-")[0]) for p, on in native_cases("ultra")})
        self.assertFalse(selected("linux-native"))

    def test_wire_volumes_prove_distinct_bytes_conservatively(self):
        def wire(a, b):
            return {
                "links": {
                    "relay": {
                        "directions": {
                            f"tcp 10.77.0.3:9443 -> 10.77.0.2:{i}": {
                                "wirePayloadBytes": v,
                                "distinctTCPSequenceBytes": v,
                            }
                            for i, v in enumerate((a, b))
                        }
                    }
                }
            }

        good = required_unique(wire(65000, 40000), "relay", "10.77.0.3", 9443, 100000)
        self.assertEqual(sorted(good.values()), [35000, 60000])
        duplicate = required_unique(wire(105000, 104000), "relay", "10.77.0.3", 9443, 100000)
        self.assertEqual(sum(duplicate.values()), 0)

    def test_assessment_uses_medians_and_preserves_failures(self):
        case = cases()[0][0]
        rows = []
        for t in range(3):
            for label in ("base", "off", "on"):
                m = dict.fromkeys(READ_METRICS, 0)
                m["steadyMiBps"] = {"base": 1, "off": 2, "on": (1, 3, 4)[t]}[label]
                rows.append(
                    {
                        "case": case.name,
                        "label": label,
                        "trial": t,
                        "client": m,
                        "passed": label != "base" or t != 1,
                    }
                )
        s = summarize(rows, [case])[0]
        self.assertEqual(s["assessment"], "improved")
        self.assertTrue(s["zeroStallsInBoth"])
        self.assertTrue(s["overlappingObservedRanges"]["steadyMiBps"])
        self.assertEqual(s["groups"]["base"]["completed"], 2)
        rows[-1]["passed"] = False
        self.assertEqual(summarize(rows, [case])[0]["assessment"], "insufficient")


if __name__ == "__main__":
    unittest.main()
