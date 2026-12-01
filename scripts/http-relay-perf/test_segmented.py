import io
import tempfile
import time
import unittest
from pathlib import Path

from sample_link import SequenceBytes
from sample_transfer import Origin, byte_range, file_digest, generate_media, read_chunks
from segmented import has_parallel_download


class SegmentedTests(unittest.TestCase):
    def test_partial_file_or_wrong_content_is_a_failure(self):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder)/"sample"
            generate_media(path, 65537)
            digest = file_digest(path)
            for payload in (path.read_bytes()[:-1], bytes(65537), path.read_bytes()+b"extra"):
                result = {"complete": False}
                with self.assertRaises(ValueError):
                    read_chunks(io.BytesIO(payload).read, 65537, digest, time.monotonic(), result)
                self.assertFalse(result["complete"])
                self.assertEqual(result["verifiedBytes"], 0)

    def test_second_origin_read_is_rejected_and_close_releases_lease(self):
        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder)/"sample"
            generate_media(path, 65537)
            origin = Origin(path)
            with origin.lease() as allowed:
                self.assertTrue(allowed)
                with origin.lease() as second:
                    self.assertFalse(second)
            with origin.lease() as replacement:
                self.assertTrue(replacement)
            self.assertEqual((origin.data["peak"], origin.data["attemptedPeak"], origin.data["active"]), (1, 2, 0))
            self.assertEqual(byte_range("bytes=65536-", 65537), (65536, 65537, 206))
            self.assertEqual(byte_range("bytes=-5", 65537), (65532, 65537, 206))
            with self.assertRaises(ValueError):
                byte_range("bytes=65537-", 65537)

    def test_sequence_coverage_handles_holes_retransmission_and_wrap(self):
        seq = SequenceBytes()
        seq.add(0xfffffff0, 16)
        seq.add(16, 32)
        seq.add(0xfffffff8, 24)
        seq.add(0, 5)
        self.assertEqual(seq.total(), 64)

    def test_sequential_transfers_or_short_handshake_do_not_prove_overlap(self):
        a = {"firstNs": 10, "lastNs": 50, "wirePayloadBytes": 20000, "distinctTCPSequenceBytes": 18000}
        b = {**a, "firstNs": 49, "lastNs": 100}
        link = {"directions": {"tcp 10.77.0.3:9443 -> 10.77.0.2:18000": a,
                               "tcp 10.77.0.3:9443 -> 10.77.0.2:18001": b}}
        self.assertTrue(has_parallel_download(link, "relay-b", 9443))
        b["firstNs"] = 60
        self.assertFalse(has_parallel_download(link, "relay-b", 9443))
        b.update(firstNs=15, distinctTCPSequenceBytes=7000)
        self.assertFalse(has_parallel_download(link, "relay-b", 9443))


if __name__ == "__main__":
    unittest.main()
