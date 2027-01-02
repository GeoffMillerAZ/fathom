import json
import sqlite3
import tempfile
import unittest
from pathlib import Path

from snapshot import (
    binary_revision,
    load_bound,
    read_input,
    receipt,
    store_revision,
    tracked_evidence,
)


class SnapshotTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        self.rev = "a" * 40
        self.out = self.root / "wave"
        self.out.mkdir()

    def test_duplicate_fields_and_nonfinite_answers_rejected(self):
        for data in (b'{"a": 2, "a": 1}', b'{"a":{"b":1,"b":2}}', b'{"a": NaN}'):
            with self.assertRaises(ValueError):
                read_input(data)

    def test_stale_or_mixed_source_cannot_replay(self):
        inputs = {
            "support.json": {"commit": self.rev},
            "dialects.json": {},
            "capabilities.json": {},
        }
        for k, v in inputs.items():
            (self.out / k).write_text(json.dumps(v))
        manifest = receipt(self.rev, self.out, sorted(inputs))
        self.assertEqual(load_bound(self.out, self.rev, manifest, inputs.keys()), inputs)
        with self.assertRaises(ValueError):
            load_bound(self.out, "b" * 40, manifest, inputs.keys())
        with self.assertRaises(ValueError):
            load_bound(self.out, self.rev, manifest, ["support.json", "dialects.json"])
        (self.out / "dialects.json").write_text('{"schema":"edited"}')
        with self.assertRaises(ValueError):
            load_bound(self.out, self.rev, manifest, inputs.keys())
        (self.out / "support.json").write_text(json.dumps({"commit": "b" * 40}))
        with self.assertRaises(ValueError):
            load_bound(
                self.out, self.rev, receipt(self.rev, self.out, sorted(inputs)), inputs.keys()
            )

    def test_binary_must_be_built_from_selected_clean_head(self):
        def info(path="cmd/fathom", rev=self.rev, dirty="false"):
            return f"bin: go1.27\n\tpath\tgithub.com/geoffmilleraz/fathom/{path}\n\tbuild\tvcs.revision={rev}\n\tbuild\tvcs.modified={dirty}\n"

        binary_revision(info(), "fathom", self.rev)
        for bad in (
            info(dirty="true"),
            info(rev="b" * 40),
            info(path="cmd/other"),
            "",
            info() + info(),
        ):
            with self.assertRaises(ValueError):
                binary_revision(bad, "fathom", self.rev)

    def test_gate_store_must_be_for_this_tree_at_this_commit_and_finished(self):
        db = self.root / "snapshot.sqlite"
        conn = sqlite3.connect(db)
        self.addCleanup(conn.close)
        conn.executescript(
            "CREATE TABLE service_meta(service_id, path, indexed_commit, indexed_at);"
            "CREATE TABLE ingest_state(service_id, state);"
        )
        conn.execute(
            "INSERT INTO service_meta VALUES('fathom', ?, ?, 12)", (str(self.root), self.rev)
        )
        conn.commit()
        self.assertEqual(store_revision(db, self.root, self.rev), 12)
        for path, rev in ((self.root, "b" * 40), (self.out, self.rev)):
            with self.assertRaises(ValueError):
                store_revision(db, path, rev)
        conn.execute("INSERT INTO ingest_state VALUES('fathom', 'in_progress')")
        conn.commit()
        with self.assertRaises(ValueError):
            store_revision(db, self.root, self.rev)

    def test_readings_must_be_committed_files_inside_the_tree(self):
        (self.root / "sample").write_text("test")
        (self.root / "link").symlink_to("sample")

        def check(path):
            return tracked_evidence(
                self.root, [{"state": "proven", "evidence": {"reading": path}}], {"sample", "link"}
            )

        self.assertEqual(list(check("sample")), ["sample"])
        for name in ("../outside", "missing", "link", "/sample", "./sample", "wave/../sample"):
            with self.assertRaises(ValueError):
                check(name)

    def test_exact_plan_frontier_retains_blocking_rows_without_claiming_them(self):
        from snapshot import plan_rows

        path = "docs/plans/example.md"
        status = [
            {
                "plan": path,
                "total": 4,
                "proven": 1,
                "claimed_unproven": 0,
                "open": 2,
                "deferred_with_trigger": 1,
                "skipped_other": 0,
            }
        ]
        tasks = [
            {"plan": path, "id": "X-1", "state": "open", "eligible": True, "leased": True},
            {"plan": path, "id": "X-2", "state": "in-progress", "eligible": False},
        ]
        rows = plan_rows([path], status, tasks)
        self.assertEqual([row["state"] for row in rows], ["blocked", "blocked"])
        self.assertEqual(rows[0]["key"], "plan/example/X-1")
        for rollup, items in (
            ([], tasks),
            (status * 2, tasks),
            (status, tasks[:1]),
            (status, [tasks[0], tasks[0]]),
            ([{**status[0], "measured_stale": 1}], tasks),
            ([{**status[0], "not_measured": "timeout"}], tasks),
            (status, [tasks[0], {**tasks[1], "state": "claimed-failing"}]),
        ):
            with self.assertRaises(ValueError):
                plan_rows([path], rollup, items)

    def test_plan_operator_decision_and_unknown_are_not_ready(self):
        from snapshot import plan_rows

        path = "docs/plans/example.md"
        status = [
            {
                "plan": path,
                "total": 2,
                "proven": 0,
                "claimed_unproven": 1,
                "open": 1,
                "deferred_with_trigger": 0,
                "skipped_other": 0,
            }
        ]
        tasks = [
            {"plan": path, "id": "X-1", "state": "claimed-unknown", "eligible": True},
            {"plan": path, "id": "X-2", "state": "open", "eligible": True, "replan": ["Y"]},
        ]
        self.assertEqual(
            [r["state"] for r in plan_rows([path], status, tasks)], ["blocked", "blocked"]
        )

    def test_current_replay_checks_head_before_opening_snapshot(self):
        from unittest.mock import patch

        from capture import check_snapshot

        with patch("capture.clean_head", return_value="b" * 40):
            with self.assertRaises(ValueError):
                check_snapshot(self.root, self.out, self.rev)

    def test_bound_reading_in_nested_view(self):
        (self.root / "receipt.md").write_text("measured")
        view = dict(evidence={"evidence": {"reading": "receipt.md", "cap": "partial"}})
        self.assertIn("receipt.md", tracked_evidence(self.root, [view], {"receipt.md"}))
