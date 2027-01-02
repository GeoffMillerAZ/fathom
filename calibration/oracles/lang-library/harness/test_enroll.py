"""A scheduler can select work. It has no power to change a grade."""

import json
import tempfile
import unittest
from pathlib import Path

from enroll import assignment, freeze, strict_plan
from journal import Journal


class EnrollmentTest(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.out = Path(temp.name)
        self.rev = "a" * 40
        self.rows = []
        for i in range(20):
            key = f"fact/d{i}/span"
            kind = ("reader", "replay", "resolver")[i % 3]
            priority = dict(key=key, band="AB"[i % 2], kind=kind, state="unknown")
            self.rows.append(dict(key=key, state="unknown", priority=priority, rank=i + 1))
        self.rows.append(dict(key="fact/demo/unit", state="ceiling"))
        self.rows.append(dict(key="join/demo/level", state="unknown"))

    def test_new_calibration_and_batch_bind_the_snapshot(self):
        inputs = self.rev, "2" * 64, self.rows
        cal = assignment(*inputs)
        self.assertEqual(cal, assignment(self.rev, "2" * 64, self.rows[::-1]))
        context, plan, keys = cal
        self.assertEqual(len(plan["parts"]), 10)
        self.assertEqual(keys[:10], [p["items"][0] for p in plan["parts"]])
        self.assertEqual(set(keys), {r["key"] for r in self.rows[:20]})
        self.assertEqual(plan["at_once"], 1)
        small = assignment(*inputs, batch=(10, 3))
        self.assertEqual(small[2], keys)
        self.assertEqual([p["items"][0] for p in small[1]["parts"]], keys[10:13])
        self.assertEqual(
            [p["items"][0] for p in assignment(*inputs, batch=(18, 8))[1]["parts"]], keys[18:]
        )
        for alt in [
            small,
            assignment(self.rev, "3" * 64, self.rows),
            assignment("c" * 40, "2" * 64, self.rows),
        ]:
            self.assertNotEqual(context["scope"], alt[0]["scope"])
        for batch in [(20, 5), (1, 0), (0, 10000), (-1, 2), (True, 2)]:
            with self.assertRaises(ValueError):
                assignment(*inputs, batch=batch)

    def test_deficits_must_still_be_measurable_after_calibration_supply_exhausts(self):
        tail = self.rows[:3]
        with self.assertRaises(ValueError):
            assignment(self.rev, "2" * 64, tail)
        _, _, keys = assignment(self.rev, "2" * 64, tail, batch=(0, 10))
        self.assertEqual(keys, [r["key"] for r in tail])

    def test_stale_rank_and_foreign_cell_are_rejected(self):
        for edit in [
            dict(rank=2),
            dict(rank=0),
            dict(state="proven"),
            dict(key="fact/d2/read"),
            dict(priority={**self.rows[0]["priority"], "key": "fact/d6/span"}),
        ]:
            with self.assertRaises(ValueError):
                assignment(self.rev, "2" * 64, [{**self.rows[0], **edit}] + self.rows[1:])

    def test_reopening_preserves_clock_and_refuses_changed_plan(self):
        bundle = assignment(self.rev, "2" * 64, self.rows)
        run = freeze(self.out, bundle, 5)
        self.assertEqual(run, freeze(self.out, bundle, 6))
        self.assertEqual(strict_plan(run, bundle), bundle[1])
        db = Journal(run.parent / "state.sqlite", self.rev, bundle[0]["queue"], 2)
        self.addCleanup(db.close)
        self.assertEqual(db.counts(), {"queued": 20})
        self.assertEqual(len(db.history(bundle[2][0])), 1)
        alt = assignment(self.rev, "3" * 64, self.rows)
        with self.assertRaises(ValueError):
            strict_plan(run, alt)
        plan = run / "plan.json"
        changed = json.loads(plan.read_bytes())
        changed["parts"][0]["limit"]["minutes"] = 200
        plan.write_text(json.dumps(changed))
        with self.assertRaises(ValueError):
            strict_plan(run, bundle)
        with self.assertRaises(ValueError):
            freeze(self.out, bundle, 7)

    def test_overlap_does_not_grant_another_lease(self):
        first = assignment(self.rev, "2" * 64, self.rows)
        next_batch = assignment(self.rev, "2" * 64, self.rows, batch=(1, 3))
        run = freeze(self.out, first, 1)
        other = freeze(self.out, next_batch, 2)
        self.assertEqual(run.parent, other.parent)
        self.assertEqual(first[0]["queue"], next_batch[0]["queue"])
        self.assertEqual(first[1]["parts"][1], next_batch[1]["parts"][0])
        db = Journal(run.parent / "state.sqlite", self.rev, first[0]["queue"], 2)
        self.addCleanup(db.close)
        with self.assertRaises(ValueError):
            db.claim("next", 3, 60, 1, expected=next_batch[1]["parts"][0]["items"][0])
        self.assertEqual(db.counts(), {"queued": 20})
        lease = db.claim("first", 4, 60, 1, expected=first[2][0])
        self.assertIsNone(db.claim("other", 5, 60, 1))
        self.assertEqual(lease.key, first[2][0])

    def test_missing_journal_holds_existing_and_new_batches(self):
        a = assignment(self.rev, "2" * 64, self.rows)
        b = assignment(self.rev, "2" * 64, self.rows, batch=(10, 3))
        run = freeze(self.out, a, 1)
        path = run.parent / "state.sqlite"
        db = Journal(path, self.rev, a[0]["queue"], 2)
        self.assertIsNotNone(db.claim("live", 2, 300, 1))
        db.close()
        saved = path.with_suffix(".saved")
        path.rename(saved)
        for item in [a, b]:
            with self.assertRaises(ValueError):
                freeze(self.out, item, 3)
            self.assertFalse(path.exists())
            self.assertFalse((run.parent / b[1]["id"]).exists())
        path.touch()
        with self.assertRaises(ValueError):
            freeze(self.out, a, 3)
        self.assertEqual(path.stat().st_size, 0)
        saved.replace(path)
        self.assertEqual(freeze(self.out, a, 4), run)
        db = Journal(path, self.rev, a[0]["queue"], 2)
        self.addCleanup(db.close)
        self.assertIsNone(db.claim("late", 4, 300, 1))
