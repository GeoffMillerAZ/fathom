"""Census controls on authored cohorts and local Git object stores."""
from copy import deepcopy
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

import later_population as lp
import prepare


def pins(count):
    return [{"directory": f"project-{i}", "url": f"https://example.invalid/{i}", "sha": f"{i:040x}"}
            for i in range(count)]


def scope(count):
    return [{"project": "authored", "origin": "1" * 40, "path": f"file-{i}.py",
             **lp.encoded_source(b"" if i % 3 == 0 else b"alpha = 'value'\n")}
            for i in range(count)]


def reply(rows, *, observed=True):
    return lp.json_bytes([
        dict(dialect="python", observed=observed, native=None, count=0, incomplete=False,
             skipped="", positions=[], fixture_digest=lp.digest(lp.json_bytes(row)))
        for row in rows
    ])


class CensusTests(unittest.TestCase):
    def test_originals_discriminator(self):
        for mode in ("later", "rehearsal"):
            lp.validate_originals(mode, "all")
            lp.validate_originals(mode, 256)
        lp.validate_originals("extension-rehearsal", 256)
        for mode, originals in (("extension-rehearsal", "all"), ("unknown", 256), ("later", 257)):
            with self.subTest(mode=mode, originals=originals), self.assertRaises(ValueError):
                lp.validate_originals(mode, originals)

    def test_census_preregistration_refuses_wrong_scope_seed_and_floors(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder).resolve()
            seal = "1" * 64
            tool = dict(version=lp.NATIVE_VERSION, exe_sha256=seal, grader_sha256=seal)
            door = dict(commit="1" * 40, exe_sha256=seal, raw_sha256=seal)
            prereg = dict(schema_version=1, mode="rehearsal", scope=lp.SCOPE, seed=lp.REHEARSAL_SEED,
                          originals="all", exercise=[10, 100], run_directory=str(root),
                          pins_sha256=seal, reserve_sha256=seal, controls_sha256=seal,
                          diagnostics_sha256=None, tree_host_sha256=seal, door_diff_sha256=seal,
                          scripts={name: lp.digest((lp.HERE / name).read_bytes()) for name in lp.SCRIPTS},
                          selection=None, planned_counts={"accepted_originals": 200, "rejected_mutants": 500},
                          native=tool, node={"version": "v26.12.0", "exe_sha256": seal},
                          stock=door, patched={**door, "raw_sha256": "2" * 64})
            good = root / "prereg.json"
            self.assertEqual(lp.load_prereg(good, lp.emit(good, prereg)), prereg)
            for key, bad, message in (("scope", "wider", "scope"), ("seed", lp.LATER_SEED, "seed"),
                                      ("exercise", [9, 100], "minimums")):
                with self.subTest(field=key):
                    path = root / key
                    bad_seal = lp.emit(path, {**prereg, key: bad})
                    with self.assertRaisesRegex(ValueError, message):
                        lp.load_prereg(path, bad_seal)

    def test_fixed_pool_refusals_and_short_stop(self):
        for mode, count in (("later", 4), ("rehearsal", 3)):
            prereg = dict(mode=mode, originals="all", pins_sha256="pins", reserve_sha256="reserve")
            with patch.object(lp, "load_project_list", side_effect=[pins(count), []]):
                self.assertEqual(lp.admitted_projects(prereg, None, None), (pins(count), []))
            for initial, reserve in ((pins(count - 1), []), (pins(count), pins(1))):
                with patch.object(lp, "load_project_list", side_effect=[initial, reserve]):
                    with self.assertRaisesRegex(ValueError, "pins|reserve"):
                        lp.admitted_projects(prereg, None, None)
            with tempfile.TemporaryDirectory() as folder:
                run = Path(folder)
                prereg["run_directory"] = str(run.resolve())
                self.assertEqual(lp.project_prefix(run, prereg, "pre", pins(count), [], count, None, None),
                                 pins(count))
                with self.assertRaisesRegex(ValueError, "prefix"):
                    lp.project_prefix(run, prereg, "pre", pins(count), [], count, "old", None)
                with self.assertRaisesRegex(ValueError, "project count"):
                    lp.project_prefix(run, prereg, "pre", pins(count), [], count - 1, None, None)
            stock = dict(rows=[], scope_trees=[])
            decision = lp.exercise(stock, (10, 100), count, 0, "pre", "stock")
            self.assertEqual((decision["decision"], decision["next_project_count"]), ("stop", None))

    def test_ordered_census_sources_refuse_changed_scope_and_cases(self):
        sources = scope(257)
        cases = list(lp.population_cases(sources, lp.REHEARSAL_SEED, "all"))
        lp.verify_census_sources({"scope": sources, "cases": cases}, lp.REHEARSAL_SEED)
        for changed in (cases[1:], [cases[0], *cases], cases + [None], [cases[1], cases[0], *cases[2:]],
                        [{**cases[0], "source": "bad"}, *cases[1:]]):
            with self.subTest(count=len(changed)), self.assertRaisesRegex(ValueError, "census"):
                lp.verify_census_sources({"scope": sources, "cases": changed}, lp.REHEARSAL_SEED)
        with self.assertRaisesRegex(ValueError, "duplicate"):
            lp.verify_census_sources({"scope": sources + [sources[0]], "cases": cases}, lp.REHEARSAL_SEED)

    def test_batched_stock_rows_equal_single_request_across_unavailable_sites(self):
        cases = list(lp.population_cases(scope(110), lp.REHEARSAL_SEED, "all"))
        applicable = [case for case in cases if "unavailable" not in case]
        self.assertGreater(len(applicable), 96)
        self.assertGreater(len(cases), len(applicable))
        sizes = []

        def invoke(command, data, timeout):
            self.assertEqual((command, timeout), (["stock"], 2400))
            rows = json.loads(data)
            sizes.append(len(rows))
            return reply(rows)

        with patch.object(lp, "invoke", side_effect=invoke):
            old = lp.stock_observations("stock", applicable, census=False)
            self.assertEqual(sizes, [len(applicable)])
            sizes.clear()
            census = lp.stock_observations("stock", applicable, census=True)
        self.assertEqual(census, old)
        self.assertEqual(sum(sizes), len(applicable))
        self.assertLessEqual(max(sizes), 96)

    def test_truncated_batches_name_the_ungraded_cases(self):
        cases = list(lp.population_cases(scope(3), lp.REHEARSAL_SEED, "all"))
        applicable = [case for case in cases if "unavailable" not in case]
        with patch.object(lp, "invoke", return_value=b"[]"):
            with self.assertRaisesRegex(ValueError, "incomplete native reply for authored:"):
                lp.native_grades("native", applicable, census=True)
            with self.assertRaisesRegex(ValueError, "unusable door reply for authored:"):
                lp.stock_observations("stock", applicable, census=True)

    def test_unusable_native_rows_name_only_the_case_and_preserve_legacy_errors(self):
        cases = [{"mutation": "original", **source} for source in scope(2)]
        for row, legacy in (
            ({}, "invalid native diagnostic reply"),
            ({"accepted": False, "error": {}}, "invalid native diagnostic fields"),
        ):
            with (
                self.subTest(row=row),
                patch.object(lp, "invoke", return_value=lp.json_bytes([{"accepted": True}, row])),
            ):
                with self.assertRaisesRegex(ValueError, f"^{legacy}$"):
                    lp.native_grades("native", cases)
                with self.assertRaisesRegex(ValueError, f"authored:file-1[.]py:original: {legacy}$") as error:
                    lp.native_grades("native", cases, census=True)
                self.assertNotIn("file-0.py", str(error.exception))

    def test_door_dispatch_failures_name_the_requested_cases_and_preserve_legacy_errors(self):
        cases = [{"mutation": "original", **source} for source in scope(2)]
        for failure in (
            FileNotFoundError("fixture door missing"),
            subprocess.CalledProcessError(1, ["stock"]),
            subprocess.TimeoutExpired(["stock"], 2400),
        ):
            with self.subTest(failure=type(failure).__name__), patch.object(lp, "invoke", side_effect=failure):
                with self.assertRaises(type(failure)) as legacy:
                    lp.stock_observations("stock", cases, census=False)
                self.assertIs(legacy.exception, failure)
                with self.assertRaisesRegex(ValueError, "authored:file-0[.]py:original, authored:file-1[.]py:original"):
                    lp.stock_observations("stock", cases, census=True)

    def test_stock_fault_leaves_no_record_and_retries_the_whole_stage(self):
        sources = scope(30)
        cases = list(lp.population_cases(sources, lp.REHEARSAL_SEED, "all"))
        artifacts = dict(native="native", stock_exe="stock", node="node", stock_blob="blob")
        prereg = dict(mode="rehearsal", originals="all", seed=lp.REHEARSAL_SEED,
                      stock={"raw_sha256": "stock"})
        scopes = [{"sha256": source["sha256"], "clean": True} for source in sources]
        for fault, message in (("native", "native grade: authored:"),
                               ("stock", "observe: authored:"), ("batch", "door reply for authored:")):
            with self.subTest(fault=fault), tempfile.TemporaryDirectory() as folder:
                args = SimpleNamespace(run=Path(folder), projects=3, controls=None, repos=None)
                request_sizes = []

                def native(exe, rows, *, census):
                    self.assertTrue(census)
                    if fault == "native":
                        return [{"accepted": None} for _ in rows]
                    return [{"accepted": True} for _ in rows]

                def invoke(command, data, timeout):
                    rows = json.loads(data)
                    request_sizes.append(len(rows))
                    if fault == "batch" and len(request_sizes) == 2:
                        raise subprocess.TimeoutExpired(command, timeout)
                    return reply(rows, observed=fault != "stock")

                with (
                    patch.object(lp, "population", return_value=(sources, cases)),
                    patch.object(lp, "run_control_diagnostics", return_value={}),
                    patch.object(lp, "loss_classes", return_value={}),
                    patch.object(lp, "native_grades", side_effect=native),
                    patch.object(lp, "invoke", side_effect=invoke),
                    patch.object(lp, "trees", return_value=scopes),
                ):
                    with self.assertRaisesRegex(ValueError, message):
                        lp.stock_read(args, prereg, "pre", pins(3), artifacts)
                    filings = list(Path(folder).iterdir())
                    self.assertEqual(filings, list(Path(folder).glob("refused-stock-*.json")))
                    self.assertEqual(len(filings), 0 if fault == "batch" else 1)
                    fault = None
                    request_sizes.clear()
                    digest = lp.stock_read(args, prereg, "pre", pins(3), artifacts)
                    stock, read = lp.read_stock(args.run, 3, "pre", digest, census_seed=lp.REHEARSAL_SEED)
                self.assertEqual(len(stock["rows"]), len(cases))
                self.assertEqual(read["cases"], cases)
                self.assertEqual(sum(request_sizes), sum("unavailable" not in case for case in cases))

    def test_pinned_offline_clone_never_starts_a_fetch_for_a_missing_blob(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            clone = root / "project"

            def git(*args):
                command = ["git", "-c", "core.hooksPath=/dev/null", "-C", clone, *args]
                return subprocess.check_output(command, stderr=subprocess.PIPE).decode().strip()

            clone.mkdir()
            git("init", "-q")
            (clone / "scope.py").write_text("alpha = 1\n")
            git("add", "scope.py")
            git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "fixture")
            sha = git("rev-parse", "HEAD")
            git("update-ref", "refs/heads/corpus", sha)
            blob = git("rev-parse", "HEAD:scope.py")
            origin = (root / "missing-remote").as_uri()
            git("remote", "add", "origin", origin)
            git("config", "remote.origin.promisor", "true")
            (clone / ".git/objects" / blob[:2] / blob[2:]).unlink()
            pin = {"directory": "project", "url": origin, "sha": sha}
            trace = root / "git-trace.jsonl"
            with patch.dict(os.environ, {"GIT_TRACE2_EVENT": str(trace)}):
                for name in ("GIT_NO_LAZY_FETCH", "GIT_ALLOW_PROTOCOL"):
                    os.environ.pop(name, None)
                with self.assertRaises(subprocess.CalledProcessError) as refused:
                    lp.population(root, [pin], lp.REHEARSAL_SEED, 1, originals="all")
                self.assertIn("cat-file", refused.exception.cmd)
            events = [json.loads(line) for line in trace.read_text().splitlines()]
            self.assertTrue(any(event["event"] == "start" for event in events))
            self.assertFalse(any(event["event"] == "child_start" for event in events))
            with self.assertRaisesRegex(ValueError, "pin"):
                lp.census_clone(root, {**pin, "sha": "0" * 40})
            with self.assertRaisesRegex(ValueError, "clone"):
                lp.census_clone(root, {**pin, "directory": "missing"})

    def test_census_prepare_never_uses_the_fetching_preparation(self):
        with tempfile.TemporaryDirectory() as folder:
            run = Path(folder).resolve()
            prereg = dict(mode="rehearsal", originals="all", run_directory=str(run))
            repos = run / "repos"
            args = ["--repos", str(repos), "--run", str(run), "--projects", "3", "--prereg-sha", "pre"]
            for name in ("prereg", "pins", "reserve"):
                args.extend(("--" + name, str(run / name)))
            with (
                patch.object(lp, "load_prereg", return_value=prereg),
                patch.object(lp, "admitted_projects", return_value=(pins(3), [])),
                patch.object(prepare, "subject", side_effect=AssertionError("fetch was attempted")),
                patch.object(lp, "census_clone", wraps=lp.census_clone) as check_clone,
            ):
                with self.assertRaisesRegex(ValueError, "clone"):
                    prepare.later(args)
                check_clone.assert_called_once_with(repos, pins(3)[0])
            self.assertFalse(repos.exists())

    def test_phase_refusals_keep_patch_and_count_unspent(self):
        projects = pins(3)
        prereg = dict(mode="rehearsal", originals="all", seed=lp.REHEARSAL_SEED, exercise=[10, 100])
        with tempfile.TemporaryDirectory() as folder:
            run = Path(folder).resolve()
            prereg["run_directory"] = str(run)
            args = SimpleNamespace(
                phase="patched", run=run, prereg=None, prereg_sha="1" * 64, diagnostics=None, withheld=None,
                pins=None, reserve=None, projects=3, previous_stock_sha=None, previous_exercise_sha=None,
                stock_sha="2" * 64, exercise_sha="3" * 64, filed=run / "filed.json",
            )
            path = run / "stock-3"
            path.mkdir()
            sources = scope(100)
            cases = list(lp.population_cases(sources, lp.REHEARSAL_SEED, "all"))
            stock_rows = [lp.attach_grade(case, dict(dialect="python", observed=True, count=1),
                                          {"accepted": True}) for case in cases]
            scopes = [dict(sha256=row["sha256"], clean=True, subscripted_type=True) for row in sources]
            sources_sha = lp.emit(path / "sources.json", {"cases": cases, "scope": sources})
            diagnostics_sha = lp.emit(path / "diagnostics.json", {})
            stock = dict(preregistration_sha256=args.prereg_sha, projects=projects, sources_sha256=sources_sha,
                         rows=stock_rows, scope_trees=scopes, diagnostics_sha256=diagnostics_sha,
                         native_controls={})
            with (
                patch.object(lp, "parse_args", return_value=args),
                patch.object(lp, "load_prereg", return_value=prereg),
                patch.object(lp, "admitted_projects", return_value=(projects, [])),
                patch.object(lp, "patched_read") as patched,
                patch.object(lp, "grade_later") as count,
            ):
                reading = path / "reading.json"
                with self.assertRaises(FileNotFoundError):
                    lp.main()
                args.stock_sha = lp.emit(reading, {**stock, "preregistration_sha256": "4" * 64})
                with self.assertRaisesRegex(ValueError, "another preregistration"):
                    lp.main()
                reading.unlink()
                args.stock_sha = lp.emit(reading, {**stock, "projects": pins(4)})
                with self.assertRaisesRegex(ValueError, "wrong stock project population"):
                    lp.main()
                reading.unlink()
                args.stock_sha = lp.emit(reading, {**stock, "scope_trees": [{**row, "clean": False} for row in scopes]})
                for args.phase in ("patched", "count"):
                    with self.assertRaisesRegex(ValueError, "short stock exercise"):
                        lp.main()
                reading.unlink()
                args.stock_sha = lp.emit(reading, stock)
                args.phase = "patched"
                exercise_path = path / "exercise.json"
                with self.assertRaises(FileNotFoundError):
                    lp.main()
                exercise = lp.exercise(stock, prereg["exercise"], 3, 0, args.prereg_sha, args.stock_sha)
                self.assertEqual(exercise["decision"], "pass")
                args.exercise_sha = lp.emit(exercise_path, {**exercise, "stock_sha256": "5" * 64})
                with self.assertRaisesRegex(ValueError, "stock exercise differs"):
                    lp.main()
                exercise_path.unlink()
                args.exercise_sha = lp.emit(exercise_path, exercise)
                args.phase = "count"
                with self.assertRaisesRegex(ValueError, "digest has not been filed"):
                    lp.main()
                ledger = dict(mode=prereg["mode"], preregistration_sha256=args.prereg_sha,
                              stock_sha256=args.stock_sha, sources_sha256=sources_sha,
                              exercise_sha256="6" * 64)
                ledger_path = run / "patched-ledger.json"
                ledger_sha = lp.digest(lp.json_bytes(ledger))
                lp.emit(args.filed, dict(preregistration_sha256=args.prereg_sha, patched_ledger_sha256=ledger_sha))
                with self.assertRaises(FileNotFoundError):
                    lp.main()
                lp.emit(ledger_path, ledger)
                with self.assertRaisesRegex(ValueError, "does not bind the admitted exercise"):
                    lp.main()
                patched.assert_not_called()
                count.assert_not_called()

    def test_sealed_prefix_command_checks_cases_and_stock_rows(self):
        sources = scope(257)
        draw = list(lp.population_cases(sources, lp.REHEARSAL_SEED, 256))
        census = list(lp.population_cases(sources, lp.REHEARSAL_SEED, "all"))
        self.assertGreater(len(draw), 96)
        self.assertTrue(any("unavailable" in case for case in draw))

        def seal(root, name, cases, rows):
            sources_path, stock_path = root / f"{name}-sources.json", root / f"{name}-stock.json"
            sources_sha = lp.emit(sources_path, {"scope": sources, "cases": cases})
            stock_sha = lp.emit(stock_path, {"rows": rows, "sources_sha256": sources_sha})
            return [str(sources_path), str(stock_path), stock_sha]

        def read_rows(cases, census):
            applicable = [case for case in cases if "unavailable" not in case]
            with patch.object(lp, "invoke", side_effect=lambda _, data, timeout: reply(json.loads(data))):
                raw = iter(lp.stock_observations("stock", applicable, census=census))
            return [lp.attach_grade(case, next(raw) if "unavailable" not in case else None, {"accepted": True})
                    for case in cases]

        draw_rows = read_rows(draw, False)
        rows = read_rows(census, True)
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            earlier = seal(root, "draw", draw, draw_rows)
            later = seal(root, "census", census, rows)
            command = [sys.executable, "-B", lp.__file__, "compare-prefix"]
            passed = subprocess.run(command + earlier + later, check=True, capture_output=True)
            self.assertEqual(json.loads(passed.stdout)["originals"], 256)
            changed_case, changed_stock = deepcopy(census), deepcopy(rows)
            changed_case[0]["source"] = "changed"
            changed_stock[0]["door"]["count"] += 1
            for key, cases, stock in (("cases", changed_case, rows), ("rows", census, changed_stock)):
                changed = seal(root, key, cases, stock)
                refusal = subprocess.run(command + earlier + changed, capture_output=True, text=True)
                self.assertNotEqual(refusal.returncode, 0)
                self.assertIn("first 256", refusal.stderr)
            refusal = subprocess.run(command + earlier + later[:-1] + ["0" * 64],
                                     capture_output=True, text=True)
            self.assertNotEqual(refusal.returncode, 0)
            self.assertIn("digest differs", refusal.stderr)


if __name__ == "__main__":
    unittest.main()
