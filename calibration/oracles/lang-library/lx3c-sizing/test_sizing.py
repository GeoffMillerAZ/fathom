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

    def test_b1_reads_the_gate_and_splits_are_counted(self):
        # F170-R2 defines (b1) on the gate's decision. Two planted splits: a skip with the flag set
        # over a tree with errors (the gate dropped a finding the flag did not), and a query with
        # the flag clean. Each is a gate/flag split; only the first is a (b1).
        proto = {
            "skip-set": rec("skip-set", "1.ts", [step(0, 2, k1=True, k2=True, gate="skip")]),
            "query-clean": rec("query-clean", "2.ts", [step(0, 0, k1=False, k2=False, gate="query")]),
            "agree": rec("agree", "3.ts", [step(1, 1, k1=True, k2=True, gate="query")]),
        }
        for flag in ("K1", "K2"):
            out = sizing.verdict_reading(proto, flag)
            self.assertEqual(out["b1_flag_clean_count_positive"], 1, flag)
            self.assertEqual(out["b1_basis"], "gate")
            self.assertEqual(out["b1_first"], ["skip-set tsErrorCount=2"])
            self.assertEqual(out["gate_flag_splits"], 2)
            self.assertEqual([x.split(" ")[0] for x in out["gate_flag_splits_first"]], ["skip-set", "query-clean"])

    def test_k1_absent_runs_the_query(self):
        # A blob without the export has no flag: its step must run the query, or it is a split.
        proto = {
            "py": rec("py", "a.py", [step(0, 0, k1=None, k2=False, gate="query", dialect="python")]),
            "py-skip": rec("py-skip", "b.py", [step(0, 0, k1=None, k2=False, gate="skip", dialect="python")]),
        }
        out = sizing.verdict_reading(proto, "K1")
        self.assertEqual(out["flag_absent"], 2)
        self.assertEqual(out["gate_flag_splits"], 1)

    def test_probe_tree_has_no_gate(self):
        # The hook-only tree always queries: its (b1) is the K2 flag's direction, and no split is read.
        proto = {"u": rec("u", "u.ts", [step(2, 2, k2=False, gate="query")])}
        out = sizing.verdict_reading(proto, "K2", gated=False)
        self.assertEqual(out["b1_basis"], "flag")
        self.assertEqual(out["b1_flag_clean_count_positive"], 1)
        self.assertNotIn("gate_flag_splits", out)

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

    def test_joined_steps_measure_no_failed_run(self):
        # K3 has no separate syntax run: ReportErr is nil by construction, so a count of 0 would not be a
        # measurement. A joined-run failure is a tags-query fault, read through Incomplete and results.
        proto = {"x": rec("x", "x.ts", [step(0, 0, gate="joined")]), "y": rec("y", "y.ts", [step(1, 1, gate="joined")])}
        out = sizing.verdict_reading(proto, None)
        self.assertIsNone(out["failed_syntax_runs"])
        self.assertEqual(out["joined_steps"], 2)
        self.assertIn("tags-query fault", out["joined_failure_reads_through"])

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


class PoolInputs(unittest.TestCase):
    def write(self, d, pools):
        p = Path(d) / "pools" / "pool.json"
        p.parent.mkdir(parents=True)
        p.write_text(json.dumps({"pools": pools}))
        return p

    def member(self, path, data):
        import hashlib
        return dict(path=path, dialect="dockerfile", sha256=hashlib.sha256(data).hexdigest())

    def test_subject_root(self):
        with tempfile.TemporaryDirectory() as d:
            (Path(d) / "subjects" / "s").mkdir(parents=True)
            (Path(d) / "subjects" / "s" / "a.ts").write_bytes(b"x")
            p = self.write(d, [dict(pool="P", subject="s", perFile=[self.member("a.ts", b"x")])])
            got = list(sizing.pool_inputs(p, Path(d) / "subjects"))
            self.assertEqual([(g["id"], g["source"]) for g in got], [("P\ta.ts", b"x")])

    def test_own_root_relative_to_the_pool_file(self):
        # A pool that is not one subject at its pin (N-C4) gives its own root, as cost.py reads it.
        with tempfile.TemporaryDirectory() as d:
            (Path(d) / "pools" / "n-c4").mkdir(parents=True)
            (Path(d) / "subjects" / "s").mkdir(parents=True)
            (Path(d) / "subjects" / "s" / "Dockerfile").write_bytes(b"wrong")
            p = Path(d) / "pools" / "pool.json"
            (Path(d) / "pools" / "n-c4" / "Dockerfile").write_bytes(b"FROM x\n")
            p.write_text(json.dumps({"pools": [dict(pool="N-C4/dockerfile", subject="s", root="n-c4",
                                                    perFile=[self.member("Dockerfile", b"FROM x\n")])]}))
            got = list(sizing.pool_inputs(p, Path(d) / "subjects"))
            self.assertEqual([(g["id"], g["source"]) for g in got], [("N-C4/dockerfile\tDockerfile", b"FROM x\n")])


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


class DriverOutsideTheModule(unittest.TestCase):
    """The driver only compiles with the run's overlay, so it must not be a .go file the module builds."""

    def test_no_go_file_in_the_instrument_directory(self):
        self.assertEqual(sorted(p.name for p in sizing.HERE.glob("*.go")), [])

    def test_driver_is_the_text_copy(self):
        self.assertEqual(sizing.DRIVER.name, "main.go.txt")
        self.assertTrue(sizing.DRIVER.is_file())


if __name__ == "__main__":
    unittest.main()
