from contextlib import redirect_stdout
from io import StringIO
import json
from pathlib import Path
from types import SimpleNamespace
import tempfile
import unittest
from unittest.mock import patch

import later_population as old
import proving_census as proof
from receipt_counts import published_check_state


MEMORY = "module-memory-limit"


def fixture(count=100):
    origins = []
    for i in range(count):
        origins.append(dict(project="authored", origin="a" * 40, path=f"{i}.py",
                            **old.encoded_source(f"x_{i} = 1\n".encode())))
    return origins, list(old.population_cases(origins, proof.PROVING_SEED, "all"))


def outcome(observed=True, stop=None, skipped=""):
    result = dict(observed=observed, skipped=skipped)
    if stop is not None:
        result["stop_class"] = stop
    return result


def stage(cases, stop_file=None, *, override=None, missing_grade=None):
    index = proof.applicable_indexes(cases)
    rows = [dict(index=i, graded=i != missing_grade,
                 door=outcome(False, MEMORY) if old.file_identity(cases[i]) == stop_file else outcome())
            for i in index]
    if override is not None:
        i, value = override
        next(r for r in rows if r["index"] == i)["door"] = value
    return rows


class ProvingCensus(unittest.TestCase):
    def test_pin_seeds_are_fixed(self):
        for mode, name in [("later", "fathom LX-3u later population F263"),
                           ("rehearsal", "fathom LX-3u rehearsal seed F270")]:
            seed = int(old.digest(name.encode())[:16], 16)
            self.assertEqual(proof.seed_for(mode), seed)
            with self.assertRaises(ValueError):
                proof.frame(mode, proof.SCOPE, old.LATER_SEED, "all")
            proof.frame(mode, proof.SCOPE, seed, "all")

    def test_closed_scope(self):
        for name in ("vendor", "node_modules", "_vendor", "vendored", "externals", "_distutils"):
            self.assertFalse(proof.in_scope(f"src/{name}/f.py"))
            self.assertTrue(proof.in_scope(f"src/{name}_kept/f.py"))
        self.assertFalse(proof.in_scope("src/test.pyi"))

    def test_clean_first_seals_empty_without_retry(self):
        scope, cases = fixture()
        with tempfile.TemporaryDirectory() as folder:
            invoke = lambda *_: (stage(cases), [], [])
            with patch.object(proof, "read_stage", side_effect=invoke) as read:
                decision, _, _ = proof.stock_stages(Path(folder) / "stock", scope, cases, "a" * 64, [], None, None)
                read.assert_called_once()
            self.assertEqual(decision["set_apart"], [])
            self.assertEqual(len(decision["stages"]), 1)

    def test_both_complete_memory_stages_and_exact_one_percent(self):
        scope, cases = fixture()
        family = old.file_identity(cases[0])
        first = stage(cases, family)
        second = stage(cases, family)
        result = proof.classify(scope, cases, [first, second])
        self.assertEqual(result["scoped_originals"], 100)
        self.assertEqual(len(result["set_apart"]), 1)
        self.assertEqual(result["case_slots"], len(cases))
        self.assertEqual(result["set_apart"][0]["cases"],
                         sum(old.file_identity(c) == family for c in cases))
        with self.assertRaisesRegex(ValueError, "whole retry"):
            proof.classify(scope, cases, [first])
        smaller, smaller_cases = fixture(99)
        limited = stage(smaller_cases, old.file_identity(smaller_cases[0]))
        with self.assertRaisesRegex(ValueError, "1 percent"):
            proof.classify(smaller, smaller_cases, [limited, limited])

    def test_retry_rejects_missing_and_other_door_outcomes(self):
        scope, cases = fixture()
        family = old.file_identity(cases[0])
        memory = stage(cases, family)
        for reply in (None, outcome(False, "unclassified"), outcome(False, "parse-deadline"),
                      outcome(False, MEMORY, "other"), outcome()):
            other = stage(cases, family, override=(0, reply))
            with self.subTest(reply=reply), self.assertRaisesRegex(ValueError, "unobserved"):
                proof.classify(scope, cases, [other, memory])
        proof.classify(scope, cases, [memory, memory])

    def test_native_fault_retry_must_have_grade(self):
        scope, cases = fixture()
        missing = stage(cases, missing_grade=0)
        with self.assertRaisesRegex(ValueError, "native grade"):
            proof.classify(scope, cases, [missing, missing])
        self.assertEqual(proof.classify(scope, cases, [missing, stage(cases)])["set_apart"], [])

    def test_projection_is_complete_and_bound(self):
        scope, cases = fixture()
        rows = stage(cases)
        envelope = proof.projection(cases, rows, "a" * 64, 1)
        proof.validate_projection(cases, envelope, "a" * 64, 1)
        with self.assertRaises(ValueError):
            proof.validate_projection(cases, envelope, "b" * 64, 1)
        with self.assertRaises(ValueError):
            proof.validate_projection(cases, {**envelope, "outcomes": rows[:-1]}, "a" * 64, 1)

    def test_unobserved_wire_requires_a_closed_stop_class(self):
        row = dict(dialect="python", observed=False, count=0, native=None, incomplete=True,
                   skipped="", positions=[])
        case = [dict(path="fixture.py")]
        with self.assertRaisesRegex(ValueError, "stop_class"):
            proof.observations(json.dumps([row]).encode(), case)
        self.assertEqual(proof.observations(json.dumps([{**row, "stop_class": MEMORY}]).encode(),
                                            case)[0]["stop_class"], MEMORY)


    def test_full_retry_uses_identical_ordered_door_requests(self):
        scope, cases = fixture()
        path = cases[0]["path"]
        requests = []

        def door(_, request, **options):
            requests.append(request)
            rows = []
            for case in json.loads(request):
                stopped = case["Path"] == path
                row = dict(dialect="python", observed=not stopped, count=0, native=None,
                           incomplete=stopped, skipped="", positions=[])
                if stopped:
                    row["stop_class"] = MEMORY
                rows.append(row)
            return old.json_bytes(rows)

        with tempfile.TemporaryDirectory() as folder, patch.object(old, "invoke", side_effect=door), \
                patch.object(old, "native_grades", side_effect=lambda _, group, **kw: [{"accepted": True}] * len(group)):
            directory = Path(folder) / "proof-stock-3"
            decision, _, _ = proof.stock_stages(directory, scope, cases, "a" * 64, [], None, None)
            self.assertEqual(len(decision["stages"]), 2)
            self.assertGreater(len(requests), 2)
            self.assertEqual(requests[:len(requests) // 2], requests[len(requests) // 2:])
            with self.assertRaises(FileExistsError):
                proof.stock_stages(directory, scope, cases, "a" * 64, [], None, None)

    def test_no_projection_cap_and_truncated_twin_stops(self):
        _, cases = fixture(900)
        rows = stage(cases)
        for row in rows:
            row["door"] = None
        receipt = proof.projection(cases, rows, "a" * 64, 1)
        self.assertGreater(receipt["rows_written"], 2000)
        self.assertEqual(proof.validate_projection(cases, receipt, "a" * 64, 1), rows)
        truncated = {**receipt, "rows": receipt["rows"][:2000], "rows_written": 2000}
        with self.assertRaisesRegex(ValueError, "incomplete"):
            proof.validate_projection(cases, truncated, "a" * 64, 1)

    def test_cut_flows_to_counter_and_tree_stays_in_full_scope(self):
        scope, cases = fixture()
        key = old.file_identity(cases[0])
        stopped = stage(cases, key)
        disposition = proof.classify(scope, cases, [stopped, stopped])
        source = {"cases": proof.kept_cases(cases, disposition), "scope": scope}
        trees = [{"clean": True, "subscripted_type": True} for _ in scope]
        stock = {"scope_trees": trees, "rows": [], "disposition_sha256": "b" * 64}
        for case in source["cases"]:
            if "unavailable" not in case:
                stock["rows"].append(dict(mutation=case["mutation"], door={"observed": True, "count": 1, "native": True}))
        self.assertEqual(len(proof.counter_view(source, stock, disposition)[0]["scope"]), 99)
        self.assertEqual(proof.reporting(stock, source, disposition, [])["tree_compared"], 1)
        self.assertEqual(len(stock["scope_trees"]), 100)
        forms = {form: list(floor) for form, floor in proof.FORM_FLOORS.items()}
        self.assertEqual(proof.exercise(stock, source, forms, "e" * 64, [1, 99], 3, 1,
                                        "a" * 64, "b" * 64)["decision"], "pass")
        forms["F1"] = [0, 5]
        self.assertEqual(proof.exercise(stock, source, forms, "e" * 64, [1, 99], 3, 1,
                                        "a" * 64, "b" * 64)["decision"], "extend")
        last = proof.exercise(stock, source, forms, "e" * 64, [1, 99], 5, 2, "a" * 64, "b" * 64)
        self.assertEqual(last["decision"], "pass")
        self.assertEqual(last["coverage"], "scoped")
        self.assertEqual(last["not_exercised"], ["F1"])

    def test_missing_first_reply_finishes_projection_and_stops_without_reading(self):
        scope, cases = fixture()
        memory = stage(cases, old.file_identity(cases[0]))
        missing = stage(cases, old.file_identity(cases[0]), override=(0, None))
        with tempfile.TemporaryDirectory() as folder, patch.object(proof, "read_stage",
                side_effect=[(missing, [], []), (memory, [], [])]):
            directory = Path(folder) / "stock"
            with self.assertRaisesRegex(ValueError, "unobserved"):
                proof.stock_stages(directory, scope, cases, "a" * 64, [], None, None)
            receipt = json.loads((directory / "stop.json").read_bytes())
            self.assertEqual(len(receipt["stages"]), 2)
            self.assertFalse((directory / "disposition.json").exists())
            with self.assertRaises(FileExistsError):
                proof.stock_stages(directory, scope, cases, "a" * 64, [], None, None)

    def test_seed_scope_and_ordered_reserve_via_preregistration_and_prefix(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            pins = [{"directory": f"authored{i}", "sha": str(i) * 40,
                     "url": f"https://example.invalid/{i}"} for i in range(1, 8)]
            ini, tail = pins[:3], pins[3:]
            pin_path, tail_path = root / "pins.json", root / "reserve.json"
            hashes = {name: old.digest((old.HERE / name).read_bytes())
                      for name in (*old.SCRIPTS, "proving_census.py")}
            prereg = dict(schema_version=1, census_policy=proof.POLICY, originals="all", mode="rehearsal",
                          run_directory=str(root.resolve()), seed=proof.REHEARSAL_SEED, scope=proof.SCOPE,
                          exercise=list(old.EXERCISE_FLOORS), pins_sha256=old.emit(pin_path, ini),
                          reserve_sha256=old.emit(tail_path, tail), counter_files=proof.COUNTER_FILES,
                          controls_sha256="a" * 64, tree_host_sha256="b" * 64, diagnostics_sha256=None,
                          door_diff_sha256={role: "c" * 64 for role in old.DOORS}, selection=None,
                          planned_counts=dict(accepted_originals=200, rejected_mutants=500),
                          scripts=hashes, native=dict(version=old.NATIVE_VERSION, exe_sha256="e" * 64,
                                                     grader_sha256="f" * 64),
                          node=dict(version="v26.12.0", exe_sha256="a" * 64))
            prereg.update({role: dict(commit="a" * 40, exe_sha256="d" * 64, raw_sha256=proof.RAW_BLOBS[role])
                           for role in old.DOORS})
            pre_path = root / "prereg.json"
            pre_sha = old.emit(pre_path, prereg)
            loaded = old.load_prereg(pre_path, pre_sha)
            self.assertEqual(old.admitted_projects(loaded, pin_path, tail_path), (ini, tail))
            self.assertEqual(old.project_prefix(root, loaded, pre_sha, ini, tail, 3, None, None), ini)
            with self.assertRaisesRegex(ValueError, "wrong project count"):
                old.project_prefix(root, loaded, pre_sha, ini, tail, 6, None, None)
            with self.assertRaisesRegex(ValueError, "earlier exercise"):
                old.project_prefix(root, loaded, pre_sha, ini, tail, 3, "c" * 64, None)

            scope, cases = fixture()
            source = dict(cases=cases, scope=scope)
            stock = dict(projects=ini, scope_trees=[{"clean": False}] * len(scope), rows=[],
                         disposition_sha256="b" * 64)
            forms = {form: list(floors) for form, floors in proof.FORM_FLOORS.items()}
            prior = proof.exercise(stock, source, forms, "d" * 64, loaded["exercise"], 3, 4, pre_sha, "e" * 64)
            directory = root / "stock-3"
            directory.mkdir()
            e_sha = old.emit(directory / "exercise.json", prior)
            with patch.object(old, "read_stock", return_value=(stock, source)), \
                    patch.object(proof, "read_disposition", return_value={}), \
                    patch.object(proof, "read_counter", return_value=(forms, "d" * 64)):
                self.assertEqual(old.project_prefix(root, loaded, pre_sha, ini, tail, 4, "e" * 64, e_sha), pins[:4])
                with self.assertRaisesRegex(ValueError, "filed stock exercise differs"):
                    old.project_prefix(root, loaded, pre_sha, ini, tail, 4, "f" * 64, e_sha)

    def test_stock_receipt_rederives_disposition_from_filed_projections(self):
        scope, cases = fixture()
        args = SimpleNamespace(projects=3)
        family = old.file_identity(cases[0])
        with tempfile.TemporaryDirectory() as folder:
            args.run = root = Path(folder)
            args.repos, args.controls = root, root
            outcomes = stage(cases, family)
            raw = [dict(dialect="python", observed=row["door"]["observed"], count=0,
                        native=None, incomplete=not row["door"]["observed"], skipped="", positions=[])
                   for row in outcomes]
            native = [{"accepted": True}] * len(outcomes)
            trees = [dict(clean=True, sha256=row["sha256"], subscripted_type=False) for row in scope]
            prereg = dict(seed=proof.PROVING_SEED, originals="all", census_policy=proof.POLICY, mode="later",
                          stock=dict(raw_sha256=proof.RAW_BLOBS["stock"]))
            artifacts = {name: root for name in ("native", "stock_exe", "stock_blob", "node")}
            with patch.object(old, "population", return_value=(scope, cases)), \
                 patch.object(old, "run_control_diagnostics", return_value={}), \
                 patch.object(old, "loss_classes", return_value={}), \
                 patch.object(old, "mark_loss_repairs", return_value={}), \
                 patch.object(old, "trees", return_value=trees), \
                 patch.object(proof, "read_stage", return_value=(outcomes, native, raw)):
                seal = old.stock_read(args, prereg, "a" * 64, [], artifacts)
            stock, source = old.read_stock(root, 3, "a" * 64, seal, proving_prereg=prereg)
            self.assertEqual(stock["census"]["files"], 1)
            self.assertEqual(len(source["scope"]), 100)
            self.assertTrue(all(old.file_identity(case) != family for case in source["cases"]))
            with self.assertRaisesRegex(ValueError, "another census policy"):
                old.read_stock(root, 3, "a" * 64, seal)
            projection = root / "proof-stock-3" / "projection-1.json"
            projection.write_bytes(projection.read_bytes() + b" ")
            with self.assertRaisesRegex(ValueError, "digest differs"):
                old.read_stock(root, 3, "a" * 64, seal, proving_prereg=prereg)

    def test_count_receipts_preserve_tree_failure_and_clean_twin(self):
        scope, _ = fixture(201)
        apart = scope[-1]
        excluded = [dict(project=apart["project"], origin=apart["origin"], source_path=apart["path"],
                         sha256=apart["sha256"], bytes=old.projection_source_size(apart), cases=1,
                         unobserved_cases=1, observed_cases_removed=0, unavailable_cases=0)]
        stock_rows, patched_rows = [], []
        for path in scope[:-1]:
            row = dict(project=path["project"], origin=path["origin"], source_path=path["path"],
                       path=path["path"], sha256=path["sha256"], dialect="python", mutation="original",
                       door=dict(dialect="python", observed=True, native=True, count=0))
            stock_rows.append(row)
            patched_rows.append(row)
        for i in range(510):
            native = i >= 500
            mutant = {**stock_rows[i % 200], "mutation": f"authored-{i}",
                      "door": dict(dialect="python", observed=True, native=native, count=1)}
            stock_rows.append(mutant)
            patched_rows.append({**mutant, "door": {**mutant["door"], "count": 0}} if native else mutant)
        disposition = dict(scoped_originals=len(scope), case_slots=len(stock_rows) + 1, set_apart=excluded)
        source = dict(scope=scope, cases=stock_rows)
        trees = [dict(sha256=path["sha256"], tree_sha256="f" * 64, clean=True, subscripted_type=True)
                 for path in scope]
        pins = [{"directory": name} for name in ("authored", "authored2", "authored3")]
        stock = dict(rows=stock_rows, scope_trees=trees, native_controls={}, projects=pins,
                     sources_sha256="c" * 64, disposition_sha256="d" * 64, census=proof.summary(disposition))
        scenarios = [(None, "full"), (None, "scoped"), (0, "scoped"), (len(scope) - 1, "scoped")]
        for missed, coverage in scenarios:
            forms = {form: list(floors) for form, floors in proof.FORM_FLOORS.items()}
            if coverage == "scoped":
                forms["F1"][0] = 0
            with self.subTest(missed=missed, coverage=coverage), tempfile.TemporaryDirectory() as folder:
                run = Path(folder).resolve()
                prereg = dict(census_policy=proof.POLICY, mode="later", seed=proof.PROVING_SEED,
                              originals="all", exercise=list(old.EXERCISE_FLOORS), run_directory=str(run))
                pre_sha, stock_sha, counter_sha = "a" * 64, "b" * 64, "e" * 64
                directory = run / "stock-3"
                directory.mkdir()
                exercise = proof.exercise(stock, source, forms, counter_sha, prereg["exercise"], 3, 0,
                                          pre_sha, stock_sha)
                self.assertEqual(exercise["decision"], "pass")
                exercise_sha = old.emit(directory / "exercise.json", exercise)
                patched_trees = [dict(tree) for tree in trees]
                if missed is not None:
                    patched_trees[missed]["tree_sha256"] = "0" * 64
                ledger = dict(mode="later", preregistration_sha256=pre_sha, stock_sha256=stock_sha,
                              sources_sha256=stock["sources_sha256"], exercise_sha256=exercise_sha,
                              rows=patched_rows, scope_trees=patched_trees, withheld=dict(files=1, cases=1))
                ledger_sha = old.emit(run / "patched-ledger.json", ledger)
                filed = run / "filed.json"
                old.emit(filed, dict(preregistration_sha256=pre_sha, patched_ledger_sha256=ledger_sha))
                args = SimpleNamespace(phase="count", prereg_sha=pre_sha, prereg=None, diagnostics=None,
                                       withheld=None, pins=None, reserve=None, run=run, projects=3,
                                       previous_stock_sha=None, previous_exercise_sha=None, stock_sha=stock_sha,
                                       exercise_sha=exercise_sha, filed=filed)
                with (patch.object(old, "parse_args", return_value=args),
                      patch.object(old, "load_prereg", return_value=prereg),
                      patch.object(old, "admitted_projects", return_value=(pins, [])),
                      patch.object(old, "read_stock", return_value=(stock, source)),
                      patch.object(proof, "read_disposition", return_value=disposition),
                      patch.object(proof, "read_counter", return_value=(forms, counter_sha)),
                      patch.object(old, "loss_classes", return_value={}), redirect_stdout(StringIO())):
                    if missed is None and coverage == "scoped":
                        # Exercise the attestation in count on its own. The active-prefix
                        # check has a separate control below.
                        with patch.object(old, "project_prefix", return_value=pins):
                            for edits in ({"coverage": "full"}, {"coverage": None}, {"not_exercised": None}):
                                forged = dict(exercise)
                                for key, value in edits.items():
                                    if value is None:
                                        del forged[key]
                                    else:
                                        forged[key] = value
                                raw = old.json_bytes(forged)
                                (directory / "exercise.json").write_bytes(raw)
                                args.exercise_sha = old.digest(raw)
                                with self.assertRaisesRegex(ValueError, "filed stock exercise differs"):
                                    old.main()
                                self.assertFalse((run / "grade.json").exists())
                        (directory / "exercise.json").write_bytes(old.json_bytes(exercise))
                        args.exercise_sha = exercise_sha
                    old.main()
                report = json.loads((run / "grade.json").read_bytes())
                expected_misses = [] if missed is None else [
                    {key: scope[missed][key] for key in ("project", "path", "sha256")}
                ]
                self.assertEqual(report["passed"], missed is None)
                self.assertEqual(report["coverage"], coverage)
                self.assertEqual(report["not_exercised"], ["F1"] if coverage == "scoped" else [])
                if missed is None:
                    self.assertEqual(report["verdict"], coverage)
                    self.assertEqual(published_check_state("python", report["counts"]), "partial")
                else:
                    self.assertNotIn("verdict", report)
                self.assertEqual(report["tree_misses"], expected_misses)
                self.assertEqual(report["census"]["tree_compared"], 1)
                self.assertEqual(report["census"]["tree_misses"], int(missed == len(scope) - 1))
                compact = json.loads((run / "count-receipt.json").read_bytes())
                self.assertEqual(set(compact), {"schema_version", "aggregate_sha256", "dialects", "population", "withheld"})
                self.assertEqual(compact["withheld"], {"files": 1, "cases": 1})
                self.assertEqual(compact["aggregate_sha256"], old.digest((run / "cases.json").read_bytes()))
                self.assertEqual(compact["population"]["patched_ledger_sha256"], ledger_sha)

    def test_stable_mixed_family_is_excluded_with_observed_and_unavailable_cases(self):
        scope, cases = fixture()
        key = old.file_identity(cases[0])
        family = [i for i, row in enumerate(cases) if old.file_identity(row) == key]
        mutant = next(i for i in family if cases[i]["mutation"] != "original" and "unavailable" not in cases[i])
        unavailable = sum("unavailable" in cases[i] for i in family)
        for stopped in (0, mutant):
            with self.subTest(stopped=cases[stopped]["mutation"]):
                first = stage(cases, override=(stopped, outcome(False, MEMORY)), missing_grade=stopped)
                retry = stage(cases, override=(stopped, outcome(False, MEMORY)))
                disposition = proof.classify(scope, cases, [first, retry])
                self.assertEqual(len(disposition["set_apart"]), 1)
                self.assertEqual(len(proof.kept_cases(cases, disposition)), len(cases) - len(family))
                counts = proof.summary(disposition)
                self.assertEqual(counts["files"], 1)
                self.assertEqual(counts["unobserved_cases"], 1)
                self.assertEqual(counts["observed_cases_removed"], len(family) - unavailable - 1)
                self.assertEqual(counts["unavailable_cases"], unavailable)
                self.assertEqual(counts["cases"], len(family))

    def test_mixed_family_requires_only_memory_and_identical_door_summaries(self):
        scope, cases = fixture()
        key = old.file_identity(cases[0])
        mutant = next(i for i in proof.applicable_indexes(cases)
                      if i != 0 and old.file_identity(cases[i]) == key)
        eligible = stage(cases, override=(0, outcome(False, MEMORY)))
        for name, door in (("other class", outcome(False, "parse-deadline")),
                           ("skipped memory", outcome(False, MEMORY, "read-deadline")),
                           ("missing reply", None)):
            with self.subTest(name=name):
                first = [dict(row, door=door) if row["index"] == mutant else row for row in eligible]
                with self.assertRaisesRegex(ValueError, "unobserved"):
                    proof.classify(scope, cases, [first, first])
                self.assertEqual(len(proof.classify(scope, cases, [eligible, eligible])["set_apart"]), 1)

        with self.subTest(name="changed summary"):
            retry = [dict(row, door=outcome(False, MEMORY)) if row["index"] == mutant else row for row in eligible]
            with self.assertRaisesRegex(ValueError, "unobserved"):
                proof.classify(scope, cases, [eligible, retry])
            self.assertEqual(len(proof.classify(scope, cases, [retry, retry])["set_apart"]), 1)

    def test_mixed_family_leaves_patched_requests_and_counter_but_stays_in_trees(self):
        scope, cases = fixture()
        key = old.file_identity(cases[0])
        mutant = next(i for i in proof.applicable_indexes(cases)
                      if i != 0 and old.file_identity(cases[i]) == key)
        tree_rows = [dict(clean=True, sha256=row["sha256"], subscripted_type=False) for row in scope]
        prereg = dict(seed=proof.PROVING_SEED, originals="all", census_policy=proof.POLICY, mode="later",
                      stock=dict(raw_sha256=proof.RAW_BLOBS["stock"]),
                      patched=dict(raw_sha256=proof.RAW_BLOBS["patched"]))
        clean = dict(dialect="python", observed=True, count=0, native=None, incomplete=False,
                     skipped="", positions=[])

        for should_exclude in (True, False):
            with self.subTest(should_exclude=should_exclude), tempfile.TemporaryDirectory() as folder:
                run = Path(folder)
                args = SimpleNamespace(run=run, repos=run, controls=run, projects=3,
                                       previous_fault=None, exercise_sha="b" * 64)
                stopped = (mutant, outcome(False, MEMORY)) if should_exclude else None
                outcomes = stage(cases, override=stopped)
                raw = [dict(clean) if row["door"]["observed"] else
                       dict(clean, observed=False, incomplete=True, stop_class=MEMORY) for row in outcomes]
                grades = [{"accepted": True}] * len(outcomes)
                artifacts = {name: run for name in ("native", "stock_exe", "stock_blob",
                                                    "node", "patched_exe", "patched_blob")}
                with (patch.object(old, "population", return_value=(scope, cases)),
                      patch.object(old, "run_control_diagnostics", return_value={}),
                      patch.object(old, "loss_classes", return_value={}),
                      patch.object(old, "mark_loss_repairs", return_value={}),
                      patch.object(old, "trees", return_value=tree_rows),
                      patch.object(proof, "read_stage", return_value=(outcomes, grades, raw))):
                    args.stock_sha = old.stock_read(args, prereg, "a" * 64, [], artifacts)

                stock, source = old.read_stock(run, 3, "a" * 64, args.stock_sha, proving_prereg=prereg)
                disposition = proof.read_disposition(run, 3, prereg, "a" * 64, stock, source)
                counter_source, counter_stock = proof.counter_view(source, stock, disposition)

                submitted = []

                def patched_door(_, *, input, stdout, **options):
                    request = json.loads(input)
                    submitted.extend(row["Path"] for row in request)
                    stdout.write(old.json_bytes([clean] * len(request)))

                with (patch.object(old.subprocess, "run", side_effect=patched_door),
                      patch.object(old, "trees", return_value=tree_rows) as trees):
                    old.patched_read(args, prereg, "a" * 64, stock, source, artifacts)
                    self.assertEqual(trees.call_args.args[-1], scope)

                self.assertEqual(key[2] in submitted, not should_exclude)
                for rows in (counter_source["cases"], counter_stock["rows"], source["cases"]):
                    self.assertEqual(any(old.file_identity(row) == key for row in rows), not should_exclude)
                self.assertEqual(any(row["path"] == key[2] for row in counter_source["scope"]), not should_exclude)
                self.assertEqual(stock["census"]["files"], int(should_exclude))
                report = proof.reporting(stock, source, disposition, [])
                self.assertEqual(report["unobserved_cases"], int(should_exclude))
                self.assertEqual(report["observed_cases_removed"] > 0, should_exclude)
                self.assertEqual(report["unavailable_cases"] > 0, should_exclude)

    def test_f278_exercise_decision_table(self):
        scope, cases = fixture()
        source = dict(scope=scope, cases=cases)
        floors = list(old.EXERCISE_FLOORS)
        all_forms = tuple(sorted(proof.FORM_FLOORS))
        # Label, active pins, reserve, accepted-mutant floor met, D short, C short, decision, coverage.
        table = [
            ("all floors", 3, 2, True, (), (), "pass", "full"),
            ("D short with reserve", 3, 2, True, ("F1",), (), "extend", None),
            ("pooled short with reserve", 3, 2, False, (), (), "extend", None),
            ("C short with reserve", 4, 1, True, (), ("F2",), "extend", None),
            ("D short at five", 5, 2, True, ("F1",), (), "pass", "scoped"),
            ("D short with reserve exhausted", 4, 0, True, ("F4", "F2"), (), "pass", "scoped"),
            ("all D zero", 5, 0, True, all_forms, (), "pass", "scoped"),
            ("pooled short at five", 5, 1, False, (), (), "stop", None),
            ("C short at five", 5, 1, True, (), ("F2",), "stop", None),
            ("C short with reserve exhausted", 4, 0, True, (), ("F2",), "stop", None),
            ("D and C short at five", 5, 1, True, ("F1",), ("F2",), "stop", None),
            ("D and pooled short at five", 5, 1, False, ("F1",), (), "stop", None),
            ("D and C short with reserve exhausted", 4, 0, True, ("F1",), ("F2",), "stop", None),
        ]
        for name, active, remaining, enough_mutants, short_d, short_c, decision, coverage in table:
            with self.subTest(name=name):
                forms = {form: list(minimum) for form, minimum in proof.FORM_FLOORS.items()}
                for form in short_d:
                    forms[form][0] -= 1
                for form in short_c:
                    forms[form][1] -= 1
                diagnosed = dict(mutation="authored", door=dict(observed=True, count=1, native=True))
                stock = dict(rows=[diagnosed] * (floors[0] if enough_mutants else floors[0] - 1),
                             scope_trees=[dict(clean=True, subscripted_type=True) for _ in scope],
                             disposition_sha256="c" * 64)
                record = proof.exercise(stock, source, forms, "d" * 64, floors,
                                        active, remaining, "a" * 64, "b" * 64)
                self.assertEqual(record["decision"], decision)
                self.assertEqual(record["next_project_count"], active + 1 if decision == "extend" else None)
                if decision == "pass":
                    self.assertEqual(record["coverage"], coverage)
                    self.assertEqual(record["not_exercised"], sorted(short_d))
                else:
                    self.assertNotIn("coverage", record)
                    self.assertNotIn("not_exercised", record)

    def test_active_prefix_recomputes_scoped_exercise_and_rejects_edited_coverage(self):
        scope, cases = fixture()
        source = dict(scope=scope, cases=cases)
        forms = {form: list(minimum) for form, minimum in proof.FORM_FLOORS.items()}
        forms["F3"][0] = 0
        pins = [{"directory": name} for name in ("authored", "authored2", "authored3")]
        floors = list(old.EXERCISE_FLOORS)
        stock = dict(projects=pins, scope_trees=[dict(clean=True, subscripted_type=True) for _ in scope],
                     rows=[dict(mutation="authored", door=dict(observed=True, count=1, native=True))] * floors[0],
                     disposition_sha256="c" * 64)
        pre_sha, stock_sha, counter_sha = "a" * 64, "b" * 64, "d" * 64
        with tempfile.TemporaryDirectory() as folder:
            run = Path(folder).resolve()
            prereg = dict(census_policy=proof.POLICY, mode="later", originals="all", exercise=floors,
                          run_directory=str(run))
            directory = run / "stock-3"
            directory.mkdir()
            path = directory / "exercise.json"
            record = proof.exercise(stock, source, forms, counter_sha, floors, 3, 0, pre_sha, stock_sha)
            self.assertEqual(record["coverage"], "scoped")
            seal = old.emit(path, record)
            with (patch.object(old, "read_stock", return_value=(stock, source)),
                  patch.object(proof, "read_disposition", return_value={}),
                  patch.object(proof, "read_counter", return_value=(forms, counter_sha))):
                self.assertEqual(old.project_prefix(
                    run, prereg, pre_sha, pins, [], 3, None, None,
                    current_stock_sha=stock_sha, current_exercise_sha=seal), pins)
                forged = old.json_bytes(dict(record, coverage="full"))
                path.write_bytes(forged)
                with self.assertRaisesRegex(ValueError, "filed stock exercise differs"):
                    old.project_prefix(run, prereg, pre_sha, pins, [], 3, None, None,
                                       current_stock_sha=stock_sha, current_exercise_sha=old.digest(forged))
