#!/usr/bin/env python3
"""Fixtures of the LX-3c sizing arithmetic: the output and verdict readings and the raw overlay."""

import json
from pathlib import Path
import sys
import tempfile
import unittest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import sizing  # noqa: E402


def side(sha="s", incomplete=False, result="r"):
    return dict(syntax_sha256=sha, incomplete=incomplete, result_sha256=result)


def rec(ident, path, probe=(), public=None, raw=None):
    return dict(id=ident, path=path, public=public or side(), raw=raw or side(), probe=list(probe))


def step(count, truth, k1=None, k2=False, gate="query", report_err=False, dialect="typescript",
         entry="tree_sitter_typescript", truth_err=False):
    return dict(Path="p", Dialect=dialect, EntryPoint=entry, Gate=gate, Count=count, Positions=min(count, 50),
                ReportErr=report_err, TSErrorCount=truth, TSErrorErr=truth_err,
                K1Present=k1 is not None, K1Flag=bool(k1), K1Err=False, K2Flag=k2, K2Err=False)


class OutputReading(unittest.TestCase):
    def test_identical(self):
        base = {"a": rec("a", "x.ts"), "b": rec("b", "y.ts")}
        out = sizing.output_reading(base, json.loads(json.dumps(base)))
        self.assertEqual(out["syntax_differences"], {"public": 0, "raw": 0})
        self.assertEqual(out["incomplete_differences"], {"public": 0, "raw": 0})
        self.assertEqual(out["reads"], 2)

    def test_differences_by_side_and_path(self):
        base = {"b": rec("b", "b.ts"), "a": rec("a", "a.ts")}
        proto = {"b": rec("b", "b.ts", raw=side(sha="t")),
                 "a": rec("a", "a.ts", public=side(sha="t"), raw=side(sha="t", incomplete=True))}
        out = sizing.output_reading(base, proto)
        self.assertEqual(out["syntax_differences"], {"public": 1, "raw": 2})
        self.assertEqual(out["syntax_first"]["raw"], ["a", "b"])  # sorted by path
        self.assertEqual(out["incomplete_differences"], {"public": 0, "raw": 1})

    def test_first_ten(self):
        base = {f"{i:02d}": rec(f"{i:02d}", f"{i:02d}.ts") for i in range(12)}
        proto = {k: rec(k, v["path"], raw=side(sha="t")) for k, v in base.items()}
        out = sizing.output_reading(base, proto)
        self.assertEqual(out["syntax_differences"]["raw"], 12)
        self.assertEqual(out["syntax_first"]["raw"], [f"{i:02d}" for i in range(10)])

    def test_refuses_other_inputs(self):
        with self.assertRaises(ValueError):
            sizing.output_reading({"a": rec("a", "a")}, {"b": rec("b", "b")})


class VerdictReading(unittest.TestCase):
    def test_gate_directions(self):
        proto = {
            "clean": rec("clean", "1.ts", [step(0, 0, k1=False, k2=False, gate="skip")]),
            "err": rec("err", "2.ts", [step(3, 3, k1=True, k2=True)]),
            "hidden": rec("hidden", "3.tsx", [step(0, 0, k1=True, k2=True, entry="tree_sitter_tsx")]),
            "unsafe": rec("unsafe", "4.ts", [step(0, 2, k1=False, k2=False, gate="skip")]),
        }
        group = lambda ident: "pool-" + ident
        out = sizing.verdict_reading(proto, "K2", group)
        self.assertEqual(out["syntax_steps"], 4)
        self.assertEqual(out["a_disagreements"], 1)  # the skipped file whose query would capture
        self.assertEqual(out["b1_flag_clean_count_positive"], 1)
        self.assertEqual(out["b2_flag_set_count_zero"], 1)
        self.assertEqual(out["b2_by_pool"], {"pool-hidden": 1})
        self.assertEqual(out["b2_by_dialect"], {"tsx": 1})
        self.assertEqual(out["gates"], {"query": 2, "skip": 2})

    def test_k1_absent_and_cross_check(self):
        proto = {
            "py": rec("py", "a.py", [step(0, 0, k1=None, k2=True, dialect="python", entry="tree_sitter_python")]),
            "js": rec("js", "b.js", [step(1, 1, k1=True, k2=False, dialect="javascript", entry="tree_sitter_javascript")]),
        }
        out = sizing.verdict_reading(proto, "K1")
        self.assertEqual(out["flag_absent"], 1)
        self.assertEqual(out["k1_k2_differences"], 1)
        self.assertEqual(out["b2_flag_set_count_zero"], 0)

    def test_failed_runs_and_probe_errors_are_apart(self):
        proto = {
            "f": rec("f", "f.ts", [step(0, 4, report_err=True)]),
            "e": rec("e", "e.ts", [step(0, 0, truth_err=True)]),
        }
        out = sizing.verdict_reading(proto, None)
        self.assertEqual(out["failed_syntax_runs"], 1)
        self.assertEqual(out["probe_errors"], 1)
        self.assertEqual(out["a_disagreements"], 0)
        self.assertNotIn("b1_flag_clean_count_positive", out)

    def test_k3_reads_a_alone(self):
        proto = {"x": rec("x", "x.c", [step(2, 3, gate="joined", dialect="c", entry="tree_sitter_c")])}
        out = sizing.verdict_reading(proto, None)
        self.assertEqual(out["a_disagreements"], 0)  # both not clean: the answer agrees
        proto = {"x": rec("x", "x.c", [step(0, 3, gate="joined", dialect="c", entry="tree_sitter_c")])}
        self.assertEqual(sizing.verdict_reading(proto, None)["a_disagreements"], 1)

    def test_hidden_missing_by_native(self):
        proto = {
            "a": rec("a", "a.ts", [step(0, 0, k2=True)]),
            "b": rec("b", "b.ts", [step(0, 0, k2=True)]),
            "c": rec("c", "c.ts", [step(0, 0, k2=True)]),
            "d": rec("d", "d.ts", [step(2, 2, k2=True)]),
        }
        native = {"a": True, "b": False, "c": None, "d": False}
        out = sizing.verdict_reading(proto, "K2", None, native.__getitem__)
        self.assertEqual(out["flag_set_count_zero_by_dialect_native"],
                         {"typescript/accepted": 1, "typescript/rejected": 1, "typescript/ungraded": 1})


class RawOverlay(unittest.TestCase):
    def test_switch(self):
        text = "package lang\n\n" + sizing.MARKER + "\treturn true\n}\n"
        out = sizing.raw_capabilities(text)
        self.assertIn(sizing.MARKER + "\tif lx3cRaw {\n\t\treturn false\n\t}\n\treturn true\n", out)
        self.assertIn("func LX3CSetRaw(raw bool) { lx3cRaw = raw }", out)

    def test_refuses_another_hook(self):
        with self.assertRaises(ValueError):
            sizing.raw_capabilities("package lang\n")


class ReadRun(unittest.TestCase):
    def test_header_and_duplicates(self):
        with tempfile.TemporaryDirectory() as d:
            p = Path(d) / "run.jsonl"
            p.write_text(json.dumps(dict(header=True)) + "\n" + json.dumps(rec("a", "a")) + "\n")
            header, records = sizing.read_run(p)
            self.assertTrue(header["header"])
            self.assertEqual(list(records), ["a"])
            p.write_text(json.dumps(dict(header=True)) + "\n" + (json.dumps(rec("a", "a")) + "\n") * 2)
            with self.assertRaises(ValueError):
                sizing.read_run(p)
            p.write_text(json.dumps(rec("a", "a")) + "\n")
            with self.assertRaises(ValueError):
                sizing.read_run(p)


if __name__ == "__main__":
    unittest.main()
