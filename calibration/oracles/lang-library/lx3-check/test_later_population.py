"""Test the operator instrument with authored sources and closed evidence."""
import json
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest


class PythonDiagnosticTests(unittest.TestCase):
    def test_diagnostics_preserve_native_error_identity_and_positions(self):
        with tempfile.TemporaryDirectory() as folder:
            good = Path(folder) / "good.py"
            bad = Path(folder) / "bad.py"
            good.write_bytes(b"value: list[str] == []\n")
            bad.write_bytes(b"def f(a=1, b):\n    pass\n")
            native = Path(__file__).with_name("native-python.py")
            command = [sys.executable, str(native)]
            got = subprocess.check_output([*command, "python-diagnostics", good, bad])
            grade, error = json.loads(got)
            self.assertEqual(grade, {"accepted": True})
            self.assertEqual(error, {
                "accepted": False,
                "error": {
                    "class": "SyntaxError", "message": "parameter without a default follows parameter with a default",
                    "lineno": 1, "offset": 12, "end_lineno": 1, "end_offset": 13,
                },
            })
            boolean = json.loads(subprocess.check_output([*command, "python", good, bad]))
            self.assertEqual(boolean, [True, False])


class InstrumentBoundaryTests(unittest.TestCase):
    def test_frozen_doors_pass_the_name_check(self):
        from later_population import git, verify_doors

        repository = Path(__file__).resolve().parents[4]
        if git(repository, "rev-parse", "--is-shallow-repository").strip() == b"true":
            self.skipTest("the frozen door name check requires a full clone")

        prereg = {
            "stock": {"commit": "c154e0d31680a651539924f1c3196f8b8a8261b7"},
            "patched": {"commit": "2e6d6ae5cfa2327a7d9cbc18ce199e40b3e11b8b"},
            "door_diff_sha256": "",
        }
        # An empty digest stops at the next check, before either reader runs.
        with self.assertRaisesRegex(ValueError, "^door source diff differs$"):
            verify_doors(prereg, repository, {})

    def test_seal_refuses_altered_bytes_before_deserialization(self):
        from hashlib import sha256
        from later_population import read_sealed_json

        with tempfile.TemporaryDirectory() as folder:
            path = Path(folder) / "input.json"
            data = b'{"generation":1}\n'
            path.write_bytes(data)
            digest = sha256(data).hexdigest()
            self.assertEqual(read_sealed_json(path, digest), {"generation": 1})
            path.write_bytes(b'{"generation":2}\n')
            with self.assertRaisesRegex(ValueError, "digest"):
                read_sealed_json(path, digest)

    def test_reserve_only_extends_one_pin_and_stops_on_short_supply(self):
        from later_population import exercise_decision

        self.assertEqual(exercise_decision((10, 100), (10, 100), 3, 2), "pass")
        self.assertEqual(exercise_decision((9, 100), (10, 100), 3, 2), "extend")
        self.assertEqual(exercise_decision((10, 99), (10, 100), 4, 1), "extend")
        self.assertEqual(exercise_decision((9, 100), (10, 100), 5, 1), "stop")
        self.assertEqual(exercise_decision((9, 100), (10, 100), 4, 0), "stop")

    def test_only_the_two_independent_control_errors_excuse_a_loss(self):
        from later_population import loss_classes

        def error(message):
            return {"class": "SyntaxError", "message": message, "lineno": 1, "offset": 10,
                    "end_lineno": 1, "end_offset": 11}

        controls = {"R-a-star": error("a starred operand is invalid here"),
                    "X-default-order": error("parameter without a default follows parameter with a default")}
        lookup = loss_classes(controls)
        self.assertEqual(lookup[("SyntaxError", controls["R-a-star"]["message"])], "R-a-star")
        self.assertNotIn(("ValueError", controls["R-a-star"]["message"]), lookup)
        for message in ("invalid syntax", controls["R-a-star"]["message"]):
            with self.assertRaisesRegex(ValueError, "control diagnostic"):
                loss_classes({**controls, "X-default-order": error(message)})
        with self.assertRaisesRegex(ValueError, "control diagnostic"):
            loss_classes({"R-a-star": controls["R-a-star"]})

    def test_patched_letters_spend_run_even_after_partial_write(self):
        from later_population import assert_patch_unspent

        with tempfile.TemporaryDirectory() as folder:
            run = Path(folder)
            assert_patch_unspent(run)
            raw = run / "patched-batches"
            raw.mkdir()
            (raw / "0000.json").write_bytes(b'')
            assert_patch_unspent(run)
            (raw / "0000.json").write_bytes(b'[{"dialect":"python","count":0}')
            with self.assertRaisesRegex(ValueError, "already"):
                assert_patch_unspent(run)

    def test_grade_requires_the_externally_filed_patch_digest(self):
        from later_population import emit, verify_filed_ledger

        with tempfile.TemporaryDirectory() as folder:
            run = Path(folder)
            filed = run / "filed.json"
            ledger = run / "patched-ledger.json"
            pre = "1" * 64
            value = {"preregistration_sha256": pre}
            seal = emit(ledger, value)
            with self.assertRaisesRegex(ValueError, "has not been filed"):
                verify_filed_ledger(run, filed, pre)
            emit(filed, {"preregistration_sha256": pre, "patched_ledger_sha256": seal})
            self.assertEqual(verify_filed_ledger(run, filed, pre), (value, seal))
            with self.assertRaisesRegex(ValueError, "wrong population"):
                verify_filed_ledger(run, filed, "2" * 64)
            ledger.write_bytes(b'{}\n')
            with self.assertRaisesRegex(ValueError, "digest"):
                verify_filed_ledger(run, filed, pre)

    def test_v2_compact_receipt_binds_the_later_ledgers(self):
        from receipt_counts import compact_receipt, verify_compact_receipt
        from later_population import digest

        cases = {"python": [{"mutation": "omit", "unavailable": "no site"}]}
        aggregate = "a" * 64
        population = dict(zip(("preregistration_sha256", "stock_sha256", "sources_sha256",
                               "exercise_sha256", "patched_ledger_sha256"), (c * 64 for c in "12345")))
        population["mode"] = "later"
        receipt = compact_receipt(cases, aggregate, population)
        self.assertEqual(json.loads(receipt)["schema_version"], 2)
        reading = "\n".join([f"Count receipt SHA-256 `{digest(receipt)}`",
                             f"Patched ledger SHA-256 `{population['patched_ledger_sha256']}`"])
        verify_compact_receipt(reading, receipt, cases, aggregate, population)
        with self.assertRaisesRegex(ValueError, "population|different"):
            verify_compact_receipt(reading, receipt, cases, aggregate)
        with self.assertRaisesRegex(ValueError, "Python"):
            compact_receipt({"go": cases["python"]}, aggregate, population)
        rehearsal = {**population, "mode": "rehearsal"}
        with self.assertRaisesRegex(ValueError, "cannot be published"):
            verify_compact_receipt(reading, receipt, cases, aggregate, rehearsal)


    def test_mismatched_source_and_oracle_artifacts_fail_closed(self):
        import base64
        from later_population import data_bytes, digest, ensure_digest

        original, replaced = b"value = 1\n", b"value = 2\n"
        row = {"sha256": digest(original), "source": base64.b64encode(original).decode()}
        self.assertEqual(data_bytes(row), original)
        row["source"] = base64.b64encode(replaced).decode()
        with self.assertRaisesRegex(ValueError, "source digest"):
            data_bytes(row)
        with tempfile.TemporaryDirectory() as folder:
            artifact = Path(folder) / "tool"
            artifact.write_bytes(replaced)
            for role in ("native executable", "patched grammar blob"):
                with self.subTest(role=role), self.assertRaisesRegex(ValueError, role):
                    ensure_digest(artifact, digest(original), role)

    def test_wrong_pin_is_refused_before_inventory(self):
        from later_population import tracked_python
        from unittest.mock import patch

        pin = {"directory": "example", "sha": "b" * 40, "url": "https://example.org/python"}
        with patch("later_population.git", return_value=b"a" * 40) as git:
            with self.assertRaisesRegex(ValueError, "wrong checkout pin"):
                tracked_python(Path("/unread"), pin)
            git.assert_called_once_with(Path("/unread"), "rev-parse", "refs/heads/corpus")

    def test_short_stock_cannot_use_forged_exercise_or_another_directory(self):
        from later_population import emit, exercise, project_prefix

        with tempfile.TemporaryDirectory() as folder:
            run = Path(folder).resolve()
            prereg = {"run_directory": str(run), "exercise": [10, 100]}
            initial = [{"directory": "first"}]
            reserve = [{"directory": "second"}, {"directory": "third"}]
            pre = "1" * 64
            one = run / "stock-1"
            one.mkdir()
            sources_sha = emit(one / "sources.json", {"cases": [], "scope": []})
            control_sha = emit(one / "diagnostics.json", {})
            stock = {"preregistration_sha256": pre, "sources_sha256": sources_sha,
                     "projects": initial, "rows": [], "scope_trees": [],
                     "native_controls": {}, "diagnostics_sha256": control_sha}
            stock_sha = emit(one / "reading.json", stock)
            decision = exercise(stock, prereg["exercise"], 1, 2, pre, stock_sha)
            exercise_sha = emit(one / "exercise.json", decision)
            self.assertEqual(decision["decision"], "extend")
            self.assertEqual(project_prefix(run, prereg, pre, initial, reserve, 2, stock_sha, exercise_sha),
                             [*initial, reserve[0]])
            with self.assertRaisesRegex(ValueError, "run directory"):
                project_prefix(run / "other", prereg, pre, initial, reserve, 2, stock_sha, exercise_sha)
            (one / "exercise.json").unlink()
            forged = emit(one / "exercise.json", {**decision, "decision": "pass"})
            with self.assertRaisesRegex(ValueError, "next project"):
                project_prefix(run, prereg, pre, initial, reserve, 2, stock_sha, forged)


class FrozenPythonDrawTests(unittest.TestCase):
    def test_frozen_draw_bytes(self):
        import hashlib
        import os
        from unittest.mock import patch

        import replay

        frozen = os.getenv("LX3_FROZEN_RECEIPT")
        clones = os.getenv("LX3_FROZEN_CLONES")
        replay_dir = os.getenv("LX3_FROZEN_INPUTS")
        if not (frozen and clones and replay_dir):
            self.skipTest("set LX3_FROZEN_RECEIPT, LX3_FROZEN_CLONES and LX3_FROZEN_INPUTS to the spent archive")
        data = Path(frozen).read_bytes()
        self.assertEqual(hashlib.sha256(data).hexdigest(),
                         "be2352749729c0db723fb0b4fbab8a87b4a10828c799e37e0c999468d55317ac")

        def projection(row):
            return {key: row[key] for key in ("origin", "source_path", "path", "mutation", "sha256", "unavailable")
                    if key in row}

        expected = [projection(row) for row in json.loads(data) if row["dialect"] == "python"]
        repo = Path(__file__).resolve().parents[4]
        with (tempfile.TemporaryDirectory() as directory,
              patch.dict(os.environ, {"GIT_NO_LAZY_FETCH": "1"}),
              patch.object(replay, "prefetch")):
            entries = list(replay.entries(repo, Path(clones), "python", 256, Path(directory)))
        self.assertEqual(len(entries), 257)
        observed = []
        applicable = 0
        for origin, authored, path, _, source, _ in entries:
            for mutation, content, applies in replay.variants(source, f"python/{origin}/{authored}", 2):
                row = dict(origin=origin, source_path=authored, path=path, mutation=mutation)
                if applies:
                    row["sha256"] = hashlib.sha256(content).hexdigest()
                    old = Path(replay_dir) / f"python-{applicable:04d}-{Path(path).name}"
                    self.assertTrue(old.read_bytes() == content, f"frozen applicable case {applicable}")
                    applicable += 1
                else:
                    row["unavailable"] = "no site for this mutation"
                observed.append(row)
        fixed = {(row[0], row[1]) for row in entries[:5]}
        in_draw = lambda row: (row["origin"], row["source_path"]) not in fixed
        drew = list(filter(in_draw, observed))
        want = list(filter(in_draw, expected))
        self.assertEqual(len(drew), len(want))
        self.assertEqual(len([row for row in drew if row["mutation"] == "original"]), 252)
        for i, (actual, old) in enumerate(zip(drew, want, strict=True)):
            self.assertEqual(actual, old, f"frozen drawn case {i}")
        print(f"Frozen draw: 252 originals, {len(drew)} cases, "
              f"{sum('sha256' in row for row in drew)} applicable byte matches.")
