"""A queue export describes remaining work. It never upgrades an input grade."""

import unittest
from copy import deepcopy

from backlog import account


class BacklogTest(unittest.TestCase):
    def setUp(self):
        self.rows = [
            dict(key="fact/demo/span", band="A", state="partial"),
            dict(key="fact/demo/read", band="A", state="proven"),
            dict(key="fact/demo/unit", band="A", state="ceiling"),
            dict(key="fact/other/span", band=None, state="unknown"),
            dict(key="fact/other/unit", band=None, state="inapplicable"),
            dict(key="view/demo/at", delivery="shipped", state="partial", needs=["span", "read"]),
            dict(key="view/demo/outline", delivery="shipped", state="partial", needs=["read"]),
            dict(key="view/demo/later", delivery="planned", state="blocked", needs=["span"]),
            dict(key="cohort/demo/*", state="unknown"),
            dict(key="cohort/other/4", state="unknown"),
            dict(
                key="level/other/L2",
                state="blocked",
                target=True,
                registered=True,
                plan="LB-Q-other",
            ),
            dict(
                key="level/demo/L1",
                state="unknown",
                target=True,
                registered=False,
                plan="LB-Q-demo",
            ),
            dict(key="level/b/L2", state="unknown", target=False, registered=True, plan="LB-Q-b"),
            dict(key="join/demo/kind", state="unknown"),
            dict(key="surface/*/brief", state="unknown"),
            dict(key="plan/example/LP-2", state="blocked"),
            dict(key="coverage/tap/parser", state="unknown", target=True, plan="SM-1"),
        ]
        self.jobs = {"fact/demo/span": {"class": "replay"}}

    def test_partitions_every_axis_without_promotion(self):
        saved = deepcopy(self.rows)
        result = account(self.rows, self.jobs, {})
        self.assertEqual(result, account(list(reversed(self.rows)), self.jobs, {}))
        self.assertEqual(saved, self.rows)
        by_name = {r["key"]: r for r in result}
        self.assertEqual(len(by_name), len(self.rows))
        self.assertEqual(len(result), len(by_name))
        for r in saved:
            self.assertEqual(by_name[r["key"]]["state"], r["state"])
        self.assertEqual(by_name["fact/demo/span"]["rank"], 1)
        self.assertEqual(by_name["fact/other/span"]["next"], "assign band")
        self.assertEqual(by_name["view/demo/at"]["related"], ["fact/demo/span"])
        self.assertEqual(by_name["view/demo/outline"]["next"], "measure view")
        self.assertEqual(by_name["level/demo/L1"]["next"], "check registration")
        self.assertEqual(by_name["level/b/L2"]["next"], "confirm target")
        self.assertEqual(by_name["coverage/tap/parser"]["plan"], "SM-1")
        self.assertEqual(by_name["cohort/demo/*"]["next"], "identify version scheme")
        self.assertEqual(by_name["cohort/other/4"]["next"], "test enrolled constructs")
        self.assertEqual(by_name["join/demo/kind"]["next"], "reconcile inventories")
        self.assertEqual(by_name["surface/*/brief"]["next"], "check applicability")
        for r in saved:
            if r["state"] in ("proven", "inapplicable", "ceiling", "blocked"):
                self.assertNotIn("rank", by_name[r["key"]])
        self.assertEqual(by_name["plan/example/LP-2"]["next"], "inspect block")

    def test_unknown_axis_dependency_and_duplicate_refuse_the_batch(self):
        for extra in [
            self.rows[0],
            dict(key="new/d/x", state="unknown"),
            dict(key="view/demo/b", state="unknown", delivery="shipped", needs=["missing"]),
        ]:
            with self.assertRaises(ValueError):
                account(self.rows + [extra], self.jobs, {})
        with self.assertRaises(ValueError):
            account(self.rows, {}, {})

    def test_unresolved_choices_do_not_create_hard_edges(self):
        view = dict(
            key="view/demo/search",
            state="partial",
            delivery="shipped",
            needs=["span", "unit"],
            any_of=[["unit", "span"]],
        )
        item = next(
            v for v in account(self.rows + [view], self.jobs, {}) if v["key"] == view["key"]
        )
        self.assertEqual(item["next"], "check view prerequisites")
        self.assertEqual(item["related"], ["fact/demo/span", "fact/demo/unit"])
        self.assertNotIn("rank", item)

    def test_snapshot_binds_work_to_current_measured_candidates(self):
        import json

        from snapshot import artifacts

        cells = {"candidates": self.jobs, "gaps": {}}
        data = artifacts(self.rows, {"readings": {}}, cells)
        self.assertEqual(set(data), {"matrix.jsonl", "audit.json", "cells.json", "backlog.jsonl"})
        backlog = [json.loads(record) for record in data["backlog.jsonl"].splitlines()]
        self.assertEqual(backlog, account(self.rows, self.jobs, {}))
        self.assertEqual(json.loads(data["cells.json"]), cells)
        with self.assertRaises(ValueError):
            artifacts(self.rows, {}, {"candidates": {}, "gaps": {}})
