"""F255 controls on properties of an authored population."""
from contextlib import ExitStack
import io
import json
from pathlib import Path
import subprocess
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import later_population as lp
import prepare
from receipt_counts import compact_receipt, verify_compact_receipt
from test_census import pins


SEED = lp.REHEARSAL_SEED
ARTIFACTS = dict(native="native", stock_exe="stock", patched_exe="patched", node="node",
                 stock_blob="stock-blob", patched_blob="patched-blob")
UNOBSERVED = dict(dialect="python", incomplete=True, skipped="", count=0, positions=[], observed=False)
DIGEST = "1" * 64


def cohort(count=300):
    return [dict(project="authored", origin="2" * 40, path=f"sample-{i}.py",
                 **lp.encoded_source(f"value = 1\n# fixture {i}\n".encode()))
            for i in range(count)]


def cases_for(scope):
    return list(lp.population_cases(scope, SEED, "all"))


def originals(cases):
    return [case for case in cases if case["mutation"] == "original"]


def source_fixture(run):
    oracle = dict(version=lp.NATIVE_VERSION, exe_sha256=DIGEST, grader_sha256=DIGEST)
    door = dict(commit="2" * 40, exe_sha256=DIGEST, raw_sha256=DIGEST)
    return dict(schema_version=1, mode="rehearsal", scope=lp.SCOPE, seed=SEED, originals="all",
                exercise=[10, 100], run_directory=str(run.resolve()), pins_sha256=DIGEST,
                reserve_sha256=DIGEST, controls_sha256=DIGEST, diagnostics_sha256=None,
                tree_host_sha256=DIGEST, door_diff_sha256=DIGEST, selection=None,
                planned_counts={"accepted_originals": 200, "rejected_mutants": 500}, native=oracle,
                node={"version": "v26.12.0", "exe_sha256": DIGEST}, stock=door,
                patched={**door, "raw_sha256": "3" * 64},
                scripts={name: lp.digest((lp.HERE / name).read_bytes()) for name in lp.SCRIPTS})


class WithheldTests(unittest.TestCase):
    def setUp(self):
        self.scope = cohort()
        self.cases = cases_for(self.scope)
        self.originals = originals(self.cases)
        self.target = self.originals[256]
        self.target_cases = [case for case in self.cases if case["path"] == self.target["path"]]
        self.assertTrue(any("unavailable" in case for case in self.target_cases))
        self.projects = pins(3)

    def test_preregistration_and_prepare_seal_the_nonempty_list(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            path = root / "prereg.json"
            listing = root / "list.json"
            seal = lp.emit(listing, [self.target["sha256"]])
            prereg = {**source_fixture(root), "withheld_sha256": seal}
            pre_sha = lp.emit(path, prereg)
            read = lp.load_prereg(path, pre_sha, withheld_path=listing)
            self.assertEqual(read["withheld"], [self.target["sha256"]])
            for bad in (None, root / "wrong.json"):
                if bad:
                    lp.emit(bad, [])
                with self.assertRaisesRegex(ValueError, "withheld|digest differs"):
                    lp.load_prereg(path, pre_sha, withheld_path=bad)

            for i, bad in enumerate(([], ["x"], [DIGEST, DIGEST], None)):
                listing = root / f"bad-{i}.json"
                manifest = root / f"prereg-{i}.json"
                pre_sha_bad = lp.emit(manifest, {**prereg, "withheld_sha256": lp.emit(listing, bad)})
                with self.assertRaisesRegex(ValueError, "withheld"):
                    lp.load_prereg(manifest, pre_sha_bad, withheld_path=listing)

            with patch.object(lp, "admitted_projects", return_value=(self.projects, [])):
                with patch.object(lp, "census_clone") as clone:
                    args = ["--run", str(root), "--repos", str(root), "--projects", "3",
                            "--prereg", str(path), "--prereg-sha", pre_sha,
                            "--pins", str(root), "--reserve", str(root)]
                    with self.assertRaisesRegex(ValueError, "withheld"):
                        prepare.later(args)
                    clone.assert_not_called()
                    prepare.later(args + ["--withheld", str(root / "list.json")])
                    self.assertEqual(clone.call_count, 3)

    def test_list_outside_census_is_refused(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            listing = root / "list.json"
            seal = lp.emit(listing, [self.target["sha256"]])
            for mode in ("later", "rehearsal", "extension-rehearsal"):
                with self.subTest(mode=mode):
                    prereg = {**source_fixture(root), "mode": mode, "originals": 256,
                              "seed": lp.LATER_SEED if mode == "later" else SEED, "withheld_sha256": seal}
                    path = root / mode
                    with self.assertRaisesRegex(ValueError, "withheld.*census"):
                        lp.load_prereg(path, lp.emit(path, prereg), withheld_path=listing)
            plain = root / "plain.json"
            with self.assertRaisesRegex(ValueError, "withheld.*prereg"):
                lp.load_prereg(plain, lp.emit(plain, source_fixture(root)), withheld_path=listing)

    def test_list_admission_is_closed(self):
        changed = self.scope + [dict(self.scope[0], path="duplicate.py", sha256=self.target["sha256"],
                                    source=self.target["source"])]
        rejected = [
            (self.cases, ["f" * 64], "no scoped original"),
            (cases_for(changed), [self.target["sha256"]], "more than one scoped original"),
            (self.cases, [self.originals[255]["sha256"]], "first 256"),
            (self.cases, [row["sha256"] for row in self.originals[256:260]], "1 percent"),
        ]
        for cases, digests, message in rejected:
            with self.subTest(message=message), self.assertRaisesRegex(ValueError, message):
                lp.withheld_originals(cases, digests)
        selected = [row["sha256"] for row in self.originals[256:259]]
        self.assertEqual(list(lp.withheld_originals(self.cases, selected).values()), selected)

    def stock(self, run, *, withheld=True, native_refusal=None, offlist_refusal=False,
              change=None, all_observed=False):
        prereg = source_fixture(run)
        if withheld:
            prereg["withheld"] = [self.target["sha256"]]
        args = SimpleNamespace(run=run, projects=3, controls=None, repos=None)
        applicable = [case for case in self.cases if "unavailable" not in case]
        real_fault = next(case for case in applicable if case["path"] != self.target["path"])
        rows = []
        changed = False
        for case in applicable:
            target = case["path"] == self.target["path"]
            row = {**UNOBSERVED, "observed": True, "incomplete": False}
            if (target and not all_observed) or (offlist_refusal and case is real_fault):
                row = dict(UNOBSERVED)
                if target and change is not None and not changed and case["mutation"] != "original":
                    row.update(change)
                    changed = True
            elif case["mutation"] != "original":
                row.update(count=1, positions=[{"line": 1, "column": 1, "end_line": 1, "kind": "error"}])
            rows.append(row)
        grades = [{"accepted": True} for case in applicable]
        if native_refusal is not None:
            failed = self.target if native_refusal == "listed" else real_fault
            grades[applicable.index(failed)] = {"accepted": None, "problem": "unsafe/private.py"}
        tree_rows = [dict(sha256=source["sha256"], clean=True, subscripted_type=True,
                          tree_sha256=source["sha256"]) for source in self.scope]
        with ExitStack() as mocks:
            mocks.enter_context(patch.object(lp, "population", return_value=(self.scope, self.cases)))
            mocks.enter_context(patch.object(lp, "run_control_diagnostics", return_value={}))
            mocks.enter_context(patch.object(lp, "loss_classes", return_value={}))
            native = mocks.enter_context(patch.object(lp, "native_grades", return_value=grades))
            door = mocks.enter_context(patch.object(lp, "stock_observations", return_value=rows))
            tree = mocks.enter_context(patch.object(lp, "trees", return_value=tree_rows))
            seal = lp.stock_read(args, prereg, DIGEST, self.projects, ARTIFACTS)
            native.assert_called_once_with("native", applicable, census=True)
            door.assert_called_once_with("stock", applicable, census=True)
            tree.assert_called_once_with("node", "stock-blob", DIGEST, self.scope)
        return seal

    def test_withholding_keeps_tree_scope_and_removes_every_case(self):
        with tempfile.TemporaryDirectory() as folder:
            run = Path(folder)
            seal = self.stock(run)
            stock, sources = lp.read_stock(run, 3, DIGEST, seal, census_seed=SEED,
                                           withheld_digests=[self.target["sha256"]])
            self.assertEqual(stock["withheld"], [{"sha256": self.target["sha256"],
                                                  "cases": len(self.target_cases)}])
            self.assertEqual(len(sources["scope"]), len(self.scope))
            self.assertEqual(len(stock["scope_trees"]), len(self.scope))
            self.assertEqual(len(stock["rows"]), len(self.cases) - len(self.target_cases))
            self.assertFalse(any(case["path"] == self.target["path"] for case in sources["cases"]))
            self.assertEqual(lp.exercise_counts(stock)[1], len(self.scope) - 1)
            with self.assertRaisesRegex(ValueError, "withheld"):
                lp.read_stock(run, 3, DIGEST, seal, census_seed=SEED)
            mutated = {**stock, "withheld": [{"sha256": self.target["sha256"], "cases": 1}]}
            path = run / "stock-3/reading.json"
            path.unlink()
            with self.assertRaisesRegex(ValueError, "withheld"):
                lp.read_stock(run, 3, DIGEST, lp.emit(path, mutated), census_seed=SEED,
                              withheld_digests=[self.target["sha256"]])

    def test_each_changed_field_of_a_listed_mutant_refuses(self):
        for field, value in (("dialect", "other"), ("incomplete", False), ("skipped", "busy"),
                             ("count", 1), ("positions", [None]), ("observed", True)):
            with self.subTest(field=field), tempfile.TemporaryDirectory() as folder:
                run = Path(folder)
                with self.assertRaisesRegex(ValueError, "withheld.*stock row"):
                    self.stock(run, change={field: value})
                self.assertEqual(list(run.iterdir()), [])

    def test_offlist_refusals_write_private_projection_outside_staging(self):
        for native, reason in ((True, "missing native grade"), (False, "door did not observe")):
            with self.subTest(reason=reason), tempfile.TemporaryDirectory() as folder:
                run = Path(folder)
                for _ in range(2):
                    with self.assertRaisesRegex(ValueError, reason):
                        self.stock(run, native_refusal="offlist" if native else None, offlist_refusal=not native)
                saved = sorted(run.glob("refused-stock-*.json"))
                self.assertEqual(len(saved), 2)
                self.assertEqual(set(run.iterdir()), set(saved))
                self.assertTrue(all(path.stat().st_mode & 0o777 == 0o600 for path in saved))
                first, second = [path.read_bytes() for path in saved]
                self.assertEqual(first, second)
                record = lp.parsed(first)
                self.assertEqual(record["reason"], reason)
                self.assertEqual((record["ruling"], record["refused"], record["rows_written"]), ("F254", 1, 1))
                row, = record["rows"]
                case = self.originals[0]
                self.assertEqual({k: row[k] for k in ("index", "file_rank", "sha256", "bytes", "kind", "original_index")},
                                 dict(index=0, file_rank=0, sha256=case["sha256"], bytes=len(lp.data_bytes(case)),
                                      kind="original", original_index=0))
                if native:
                    self.assertEqual((row["accepted_type"], row["problem"]), ("NoneType", "other"))
                else:
                    self.assertEqual({key: row[key] for key in UNOBSERVED}, {**UNOBSERVED, "positions": 0})
                for value in (case["path"], case["project"], "unsafe/private.py"):
                    self.assertNotIn(value.encode(), first)

    def test_listing_does_not_excuse_an_ungraded_original(self):
        with tempfile.TemporaryDirectory() as folder:
            run = Path(folder)
            with self.assertRaisesRegex(ValueError, "missing native grade"):
                self.stock(run, native_refusal="listed")
            path, = run.glob("refused-stock-*.json")
            row, = lp.parsed(path.read_bytes())["rows"]
            applicable = [case for case in self.cases if "unavailable" not in case]
            self.assertEqual((row["file_rank"], row["index"], row["original_index"]),
                             (256, applicable.index(self.target), applicable.index(self.target)))
            self.assertEqual(row["sha256"], self.target["sha256"])
            self.assertEqual(set(run.iterdir()), {path})

    def test_projection_tokens_fit_the_frozen_bound(self):
        self.assertEqual(lp.projection_token("A" * 48), "A" * 48)
        self.assertEqual(lp.projection_token("A" * 49), "other")
        self.assertEqual(lp.projection_token("unbounded/path.py"), "other")
        self.assertIsNone(lp.projection_token(None))
        self.assertIs(lp.projection_token(False), False)

    def test_no_list_stock_bytes_match_the_authored_land232_golden(self):
        with tempfile.TemporaryDirectory() as folder:
            run = Path(folder)
            seal = self.stock(run, withheld=False, all_observed=True)
            manifest = run / "stock-3"
            self.assertEqual(seal, "411bbeba218836aa18a6237bd1a0fe4622f932d6047fae989030ec2633d7c41d")
            self.assertEqual(lp.digest((manifest / "sources.json").read_bytes()), "894791ee2c117760e4b38aabfea0326d606e5a6a24aa77e966b5591aafa54a81")
            self.assertEqual(set(p.name for p in manifest.iterdir()), {"sources.json", "reading.json", "diagnostics.json"})
            self.assertEqual(set(p.name for p in run.iterdir()), {"stock-3"})

    def test_patched_door_and_count_use_the_reduced_cases_but_grade_the_withheld_tree(self):
        with tempfile.TemporaryDirectory() as folder:
            run = Path(folder).resolve()
            stock_sha = self.stock(run)
            prereg = source_fixture(run)
            prereg["withheld"] = [self.target["sha256"]]
            stock, sources = lp.read_stock(run, 3, DIGEST, stock_sha, census_seed=SEED,
                                           withheld_digests=prereg["withheld"])
            decision = lp.exercise(stock, prereg["exercise"], 3, 0, DIGEST, stock_sha)
            self.assertEqual(decision["decision"], "pass")
            exercise_sha = lp.emit(run / "stock-3/exercise.json", decision)
            args = SimpleNamespace(phase="count", run=run, projects=3, prereg=None, prereg_sha=DIGEST,
                                   diagnostics=None, withheld=None, stock_sha=stock_sha,
                                   previous_fault=None, previous_stock_sha=None, previous_exercise_sha=None,
                                   exercise_sha=exercise_sha, pins=None, reserve=None, filed=run / "filed.json")
            patched_trees = [dict(row, tree_sha256="f" * 64) if row["sha256"] == self.target["sha256"] else row
                             for row in stock["scope_trees"]]
            requested = []

            def observe(command, *, input, stdout, **kwargs):
                cases = json.loads(input)
                requested.extend(case["Path"] for case in cases)
                stdout.write(lp.json_bytes([
                    dict(UNOBSERVED, observed=True, incomplete=False, native=None) for case in cases
                ]))

            with patch.object(subprocess, "run", side_effect=observe), patch.object(lp, "trees",
                                                                                   return_value=patched_trees) as tree:
                ledger_sha = lp.patched_read(args, prereg, DIGEST, stock, sources, ARTIFACTS)
            self.assertEqual(requested, [case["path"] for case in sources["cases"] if "unavailable" not in case])
            self.assertNotIn(self.target["path"], requested)
            tree.assert_called_once_with("node", "patched-blob", prereg["patched"]["raw_sha256"], self.scope)

            lp.emit(args.filed, {"preregistration_sha256": DIGEST, "patched_ledger_sha256": ledger_sha})
            with (
                patch.object(lp, "parse_args", return_value=args),
                patch.object(lp, "load_prereg", return_value=prereg),
                patch.object(lp, "admitted_projects", return_value=(self.projects, [])),
                patch("sys.stdout", io.StringIO()),
            ):
                lp.main()
            report = lp.parsed((run / "grade.json").read_bytes())
            receipt = lp.parsed((run / "count-receipt.json").read_bytes())
            expected = {"files": 1, "cases": len(self.target_cases)}
            self.assertEqual(report["withheld"], expected)
            self.assertEqual(receipt["withheld"], expected)
            self.assertEqual(report["counts"]["cases"], len(self.cases) - len(self.target_cases))
            self.assertEqual([row["path"] for row in report["tree_misses"]], [self.target["path"]])
            self.assertFalse(report["passed"])
            ledger = lp.parsed((run / "patched-ledger.json").read_bytes())
            with self.assertRaisesRegex(ValueError, "withheld population"):
                lp.grade_later(stock, {**ledger, "withheld": {"files": 1, "cases": 999}}, sources)

    def test_compact_receipt_carries_only_the_withheld_totals(self):
        binding = dict(mode="later", preregistration_sha256=DIGEST, stock_sha256=DIGEST,
                       sources_sha256=DIGEST, exercise_sha256=DIGEST, patched_ledger_sha256=DIGEST)
        cases = {"python": [{"mutation": "original", "door": {"dialect": "python", "observed": True,
                                                               "count": 0, "native": True}}]}
        withheld = {"files": 1, "cases": len(self.target_cases)}
        legacy = lp.parsed(compact_receipt(cases, DIGEST, binding))
        receipt = compact_receipt(cases, DIGEST, binding, withheld=withheld)
        self.assertEqual(lp.parsed(receipt), {**legacy, "withheld": withheld})
        reading = f"Count receipt SHA-256 `{lp.digest(receipt)}`\nPatched ledger SHA-256 `{DIGEST}`"
        verify_compact_receipt(reading, receipt, cases, DIGEST, binding, withheld=withheld)
        for bad in (None, {"files": True, "cases": 1}, {"files": 2, "cases": 1}):
            with self.subTest(bad=bad), self.assertRaisesRegex(ValueError, "receipt|withheld"):
                verify_compact_receipt(reading, receipt, cases, DIGEST, binding, withheld=bad)


if __name__ == "__main__":
    unittest.main()
