"""T85-R4 failing-first controls for the accepted LX-74c B8 baseline."""
import importlib.util
import json
import unittest
from pathlib import Path

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[3]
SPEC = importlib.util.spec_from_file_location("lx74d_count", HERE / "lx74d-count.py")
COUNT = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(COUNT)

REPORT = ROOT / "workspace" / "tmp" / "lx74d-n1n7-r9.json"

class LX74dB8Reconciliation(unittest.TestCase):
    @unittest.skipUnless(REPORT.exists(), "needs the pool count output workspace/tmp/lx74d-n1n7-r9.json, "
                         "which lx74d-count.py writes from the frozen development pool")
    def test_unmodified_comparison_reproduces_landed_B8(self):
        report = REPORT
        observed = json.loads(report.read_bytes())["pooled"]["base_answered"]
        self.assertEqual(observed, 50_589)

    def test_level_change_with_equal_written_heading_is_pairable(self):
        before = {"level": 1, "name": "Title", "heading": ["# Title"]}
        after = {"level": 2, "name": "Title", "heading": ["## Title"]}
        self.assertTrue(COUNT.m8(before, after))

    def test_two_generated_skips_do_not_create_symbol_residuals(self):
        old = {"name": "A", "level": 1, "heading": ["# A"], "body": []}
        new = {"name": "A", "level": 1, "heading": ["# A"], "body": []}
        skipped = {"sections": [old], "present": True, "usable": False, "skip": "generated"}
        baseline, answered, _, residuals, _ = COUNT.baseline([skipped, skipped | {"sections": [new]}])
        self.assertEqual(baseline.get("no-fingerprint:endpoints", 0), 0)
        self.assertEqual(answered, 2)
        self.assertEqual(residuals, 0)

if __name__ == "__main__":
    unittest.main()
