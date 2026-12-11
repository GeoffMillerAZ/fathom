import importlib.util
import unittest
from pathlib import Path


SCRIPT = Path(__file__).with_name("stage-r7.py")
SPEC = importlib.util.spec_from_file_location("stage_r7", SCRIPT)
stage_r7 = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(stage_r7)


class StageR7Test(unittest.TestCase):
    def test_disjoint_unbound_emitted_spans_remain_other_and_deduplicate(self):
        capture = {"start": 10, "end": 30, "row": 2, "type": "function_declaration"}
        p4 = {"records": [
            {"classification": "absent", "readerOutcome": "complete", "pool": "p1", "path": "a.ts", "name": "f", "capturedNode": capture},
            {"classification": "absent", "readerOutcome": "complete", "pool": "p2", "path": "a.ts", "name": "f", "capturedNode": capture},
        ]}
        symbols = [{"name": "f", "kind": "JSHook", "line": 3, "node": {"start_byte": 35, "end_byte": 40}}]
        replay = {"reports": [
            {"label": "p1", "rows": [{"path": "a.ts", "sourceSHA256": "a", "readerRootSymbols": symbols}]},
            {"label": "p2", "rows": [{"path": "a.ts", "sourceSHA256": "a", "readerRootSymbols": symbols}]},
        ]}

        result = stage_r7.classify(p4, replay)

        self.assertEqual(len(result), 1)
        self.assertEqual(result[0]["stage"], "other")
        self.assertIn("withheld", result[0]["stage_evidence"])
        self.assertEqual(result[0]["pool_memberships"], ["p1", "p2"])

    def test_reversed_native_range_is_rejected(self):
        p4 = {"records": [{"classification": "absent", "readerOutcome": "complete", "pool": "p", "path": "a.ts", "name": "f", "capturedNode": {"start": 30, "end": 10}}]}
        replay = {"reports": [{"label": "p", "rows": [{"path": "a.ts", "sourceSHA256": "unbound", "readerRootSymbols": [{"name": "f", "kind": "JSHook", "node": {"start_byte": 40, "end_byte": 50}}]}]}]}

        with self.assertRaisesRegex(ValueError, "invalid native byte range"):
            stage_r7.classify(p4, replay)

    def test_intersecting_emitted_span_is_not_stage_five(self):
        capture = {"start": 10, "end": 30, "row": 2, "type": "function_declaration"}
        p4 = {"records": [{
            "classification": "absent", "readerOutcome": "complete", "pool": "p",
            "path": "a.ts", "name": "f", "capturedNode": capture,
            "overlappingReaderSymbols": [],
        }]}
        replay = {"reports": [{"label": "p", "rows": [{
            "path": "a.ts", "sourceSHA256": "a",
            "readerRootSymbols": [{"name": "f", "kind": "JSHook", "line": 3,
                                   "node": {"start_byte": 15, "end_byte": 20}}],
        }]}]}

        result = stage_r7.classify(p4, replay)

        self.assertEqual(result[0]["stage"], "other")

    def test_missing_emitted_span_is_other(self):
        p4 = {"records": [{"classification": "absent", "readerOutcome": "complete", "pool": "p", "path": "a.ts", "name": "f", "capturedNode": {"start": 10, "end": 30}}]}
        replay = {"reports": [{"label": "p", "rows": [{"path": "a.ts", "sourceSHA256": "a", "readerRootSymbols": [{"name": "f", "kind": "JSHook", "line": 3}]}]}]}

        result = stage_r7.classify(p4, replay)

        self.assertEqual(result[0]["stage"], "other")
        self.assertIn("no comparable byte span", result[0]["stage_evidence"])

    def test_line_only_reader_symbols_do_not_prove_stage_five(self):
        capture = {"start": 10, "end": 30, "row": 2, "type": "function_declaration"}
        p4 = {"records": [
            {"classification": "absent", "readerOutcome": "complete", "pool": "p1", "path": "a.ts", "name": "f", "capturedNode": capture, "overlappingReaderSymbols": []},
            {"classification": "absent", "readerOutcome": "complete", "pool": "p2", "path": "a.ts", "name": "f", "capturedNode": capture, "overlappingReaderSymbols": []},
        ]}
        replay = {"reports": [{"label": "p1", "rows": [{"path": "a.ts", "sourceSHA256": "a", "readerRootSymbols": [{"name": "f", "kind": "JSHook", "line": 3}]}]},
                              {"label": "p2", "rows": [{"path": "a.ts", "sourceSHA256": "a", "readerRootSymbols": [{"name": "f", "kind": "JSHook", "line": 3}]}]}]}

        result = stage_r7.classify(p4, replay)

        self.assertEqual(len(result), 1)
        self.assertEqual(result[0]["stage"], "other")
        self.assertEqual(result[0]["pool_memberships"], ["p1", "p2"])

    def test_unexplained_absence_returns_as_other(self):
        p4 = {"records": [{"classification": "absent", "readerOutcome": "complete", "pool": "p", "path": "a.ts", "name": "f", "capturedNode": {"start": 1, "end": 2}, "overlappingReaderSymbols": []}]}
        replay = {"reports": [{"label": "p", "rows": [{"path": "a.ts", "sourceSHA256": "a", "readerRootSymbols": []}]}]}

        self.assertEqual(stage_r7.classify(p4, replay)[0]["stage"], "other")


if __name__ == "__main__":
    unittest.main()
