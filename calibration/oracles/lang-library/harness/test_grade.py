import json
import subprocess
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from grade import capture, verdict
from journal import Journal
from toolset import pin


class GradeTest(unittest.TestCase):
    def test_only_complete_controlled_outcomes(self):
        for rc, answer, expected in [
            (0, b"pass code/span: 2 tests\n", "passed"),
            (1, b"miss code/span\n  assertion: 1, example input\n", "missed"),
            (2, b"unknown code/span\n  the cell state is partial\n", "unmeasured"),
            (2, b"unknown code/span\n  no evidence entry for this cell\n", "unmeasured"),
        ]:
            self.assertEqual(verdict("fact/code/span", rc, answer), expected)

    def test_failure_is_never_an_empty_pass_or_coverage_gap(self):
        for rc, answer in [
            (0, b"pass code/span: 0 tests\n"),
            (0, b"pass other/span: 3 tests\n"),
            (0, b"pass code/span: 3 tests\nFAIL\n"),
            (0, b"pass code/span: 3 tests"),
            (1, b"miss code/span\n"),
            (1, b"pass code/span: 2 tests\n"),
            (2, b"unknown code/span\n  the evidence file is not readable\n"),
            (2, b"unknown code/span\n  the cell state is partial\n  test never ran\n"),
            (2, b"unknown code/span\n  the cell state is proven\n"),
            (2, b"unknown code/span\n  go test did not finish in pkg/x\n"),
            (-15, b""),
            (0, b""),
            (0, b"\xff"),
        ]:
            with self.assertRaises(ValueError):
                verdict("fact/code/span", rc, answer)


class CaptureTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.rev = "1" * 40
        self.mount = patch("grade.checkout", create=True)
        self.tree = self.mount.start().return_value.__enter__.return_value
        self.addCleanup(self.mount.stop)
        self.tree.path = self.root / "separate"
        self.tree.path.mkdir()
        bench, kit = self.root / "bench", self.root / "kit"
        for name in [bench, kit]:
            name.write_bytes(name.name.encode())
            name.chmod(0o700)
        self.tools = pin(self.root, bench, kit)
        self.db = Journal(self.root / "db", self.rev, "2" * 64, 2)
        self.addCleanup(self.db.close)
        keys = ["fact/typescript/span", "fact/go/unresolved"]
        self.db.load(keys, 0)
        self.plan = {
            "id": "test",
            "parts": [
                dict(id="grade-" + str(i), items=[k], limit={"minutes": 1})
                for i, k in enumerate(keys)
            ],
        }
        self.block = b"unknown typescript/span\n  the cell state is not known\n"
        self.unknown = b"unknown go/unresolved\n  the cell state is unmeasured\n"

    def run_capture(self, *logs):
        outcomes = [subprocess.CompletedProcess([], 2, x, b"") for x in logs]
        with (
            patch("grade.clean_head", return_value=self.rev),
            patch("runner.execute", side_effect=outcomes) as call,
        ):
            data = capture(self.db, self.plan, self.root, self.tools, self.rev)
            self.assertEqual(call.call_count, len(logs))
            for invocation in call.call_args_list:
                argv, cwd = invocation.args[:2]
                self.assertEqual(cwd, self.tree.path)
                self.assertEqual(argv[argv.index("-root") + 1], self.tree.path)
            return list(map(json.loads, data.splitlines()))

    def test_missing_state_blocks_only_one_and_survives_restart(self):
        reported = self.run_capture(self.block, self.unknown)
        self.assertEqual([p["end"] for p in reported], ["failed", "found"])
        self.assertEqual(reported[0]["by"], "error")
        self.assertNotIn("answers", reported[0])
        self.assertEqual(self.db.counts(), dict(blocked=1, needs_work=1))
        self.assertEqual(reported, self.run_capture())
        evidence = next(p for p in self.root.glob("*.log") if p.read_bytes() == self.block)
        evidence.write_bytes(self.unknown)
        with self.assertRaises(ValueError):
            self.run_capture()

    def test_mutation_before_receipt_invalidates_the_worker(self):
        self.tree.check.side_effect = [None, ValueError("checkout mutated")]
        with self.assertRaisesRegex(ValueError, "checkout mutated"):
            self.run_capture(self.block)
        self.assertFalse(list(self.root.glob("*.json")))
        self.assertEqual(self.db.counts(), dict(blocked=1, queued=1))

    def test_unrecognized_error_stops_and_cannot_be_reused(self):
        with self.assertRaises(ValueError):
            self.run_capture(b"unknown typescript/span\n  cannot read file\n")
        self.assertEqual(self.db.counts(), dict(blocked=1, queued=1))
        with self.assertRaises(ValueError):
            self.run_capture()

    def test_uncommitted_ticket_is_never_reused(self):
        import time

        from journal import Lease

        with patch.object(self.db, "baseline", side_effect=OSError("coordinator interrupted")):
            with self.assertRaises(OSError):
                self.run_capture(self.block)
        key = "fact/typescript/span"
        lease = Lease(**json.loads(self.db.history(key)[-1]["body"]))
        orphan = next(self.root.glob("*.json"))
        original = orphan.read_bytes()
        now = int(time.time())
        self.db.failure(lease, "unknown-effect", "lost before commit", now)
        self.db.reconcile(lease, "retry", "worker exited and no effects", now)
        result = self.run_capture(self.block, self.unknown)
        self.assertEqual(result[0]["attempt"], 2)
        self.assertEqual(orphan.read_bytes(), original)
        self.assertEqual(len(list(self.root.glob("*.json"))), 3)
        self.assertEqual(result, self.run_capture())

    def test_checker_substitution_after_capture_cannot_reuse_a_receipt(self):
        from dataclasses import replace

        self.run_capture(self.block, self.unknown)
        self.tools = replace(self.tools, binding="f" * 64)
        with self.assertRaises(ValueError):
            self.run_capture()

    def test_cannot_resume_without_receipt(self):
        self.run_capture(self.block, self.unknown)
        next(self.root.glob("*.json")).unlink()
        with self.assertRaises((ValueError, FileNotFoundError)):
            self.run_capture()


class OracleGradeTest(unittest.TestCase):
    def test_span_has_distinct_oracle_only_report(self):
        line = b"pass code/span: 1 oracle comparison\n"
        self.assertEqual(verdict("fact/code/span", 0, line), "passed")
        for key, output in [
            ("fact/code/read", line.replace(b"/span", b"/read")),
            ("fact/code/span", line.replace(b"1 oracle", b"0 oracle")),
            ("fact/code/span", line.replace(b"1 oracle", b"2 oracle")),
            ("fact/code/span", line + b"more\n"),
            ("fact/code/span", line.replace(b"\n", b"\r\n")),
        ]:
            with self.assertRaises(ValueError):
                verdict(key, 0, output)

    def test_preflight_withdrawal_keeps_uncertain_lease_out_of_supply(self):
        from runner import Stopped

        base = CaptureTest()
        base.setUp()
        self.addCleanup(base.doCleanups)

        def withdraw(*args, **kwargs):
            import time

            base.db.cancel("fact/typescript/span", int(time.time()))
            raise Stopped("cancel during execution")

        with (
            patch("grade.clean_head", return_value=base.rev),
            patch("runner.execute", side_effect=withdraw),
        ):
            with self.assertRaises(Stopped):
                capture(base.db, base.plan, base.root, base.tools, base.rev)
        self.assertEqual(base.db.counts(), dict(cancelling=1, queued=1))
        self.assertEqual(base.db.history("fact/typescript/span")[-1]["state"], "cancelling")


class CapacityTest(unittest.TestCase):
    def test_no_checkout_before_reserving_the_only_slot(self):
        base = CaptureTest()
        base.setUp()
        self.addCleanup(base.doCleanups)
        with (
            patch("grade.checkout", side_effect=OSError("setup failed")) as open_tree,
            patch("grade.clean_head", return_value=base.rev),
        ):

            def attempt():
                capture(base.db, base.plan, base.root, base.tools, base.rev)

            with patch.object(base.db, "claim", return_value=None), self.assertRaises(ValueError):
                attempt()
            open_tree.assert_not_called()
            with self.assertRaises(OSError):
                attempt()
            self.assertEqual(base.db.counts(), dict(queued=2))
            first = base.db.history("fact/typescript/span")
            self.assertEqual([r["state"] for r in first], ["queued", "leased", "queued"])
            with self.assertRaises(OSError):
                attempt()
            self.assertEqual(base.db.counts(), dict(queued=1, blocked=1))


class MixedReportTest(unittest.TestCase):
    def test_conflict_preserves_valid_answer_and_its_evidence(self):
        from unittest.mock import Mock

        from reconcile import challenge

        tools = Mock()
        items = [
            dict(end="failed", part="first", attempt=1, by="error", error="held"),
            dict(
                end="found",
                part="second",
                attempt=1,
                answers=[dict(item="a", say="unknown", shown=[dict(type="command")])],
            ),
        ]
        observed = []

        def send(args, **kw):
            rows = [json.loads(line) for line in kw["input"].splitlines()]
            observed.append(rows)
            if rows == items:
                return subprocess.CompletedProcess(args, 0, b'{"reports":2,"failed":1}', b"")
            return subprocess.CompletedProcess(
                args, 1, b"", b"unexpected failure type or mixed evidence"
            )

        with patch("reconcile.subprocess.run", side_effect=send):
            _, bad = challenge("plan", tools, items)
        self.assertIn("mixed", bad)
        self.assertIn(
            [items[0], dict(items[1], end="failed", by="error", error="conflict")], observed
        )
