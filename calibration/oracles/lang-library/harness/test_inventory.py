"""python3 -B -m unittest discover -s calibration/oracles/lang-library/harness"""

import copy
import unittest

from inventory import project


class InventoryTest(unittest.TestCase):
    def setUp(self):
        fact = {"name": "unit", "state": "partial", "reason": "lexical only"}
        entry = {
            "kind": "tool",
            "id": "example",
            "registered": True,
            "cells": [
                {
                    "capability": "L1",
                    "target": True,
                    "state": "proven-good",
                    "reading": "fixture.json",
                }
            ],
        }
        self.args = dict(
            queue=[
                {
                    "id": "example",
                    "kind": "tooling",
                    "target_level": "L1",
                    "plan_row": "LB-Q-example",
                }
            ],
            bands={
                "bands": [{"id": "A", "dialects": ["example"], "first_target": "review"}],
                "profiles": [{"name": "review", "facts": ["unit"]}],
            },
            support={"schema": "fathom.support/v1", "commit": "a" * 40, "entries": [entry]},
            dialects={
                "schema": "dialects",
                "schema_version": 1,
                "dialects": [
                    {"id": "example", "kind": "tooling", "capabilities": [copy.copy(fact)]}
                ],
            },
            capabilities={
                "schema": "capabilities",
                "schema_version": 1,
                "facts": ["unit"],
                "views": [{"name": "rollup", "delivery": "shipped", "needs": ["unit"]}],
                "verbs_without_view": [{"name": "roles", "reason": "no mapping"}],
                "dialects": [
                    {
                        "id": "example",
                        "readable": True,
                        "capabilities": [fact],
                        "views": [{"name": "rollup", "state": "partial", "runnable": True}],
                    }
                ],
            },
        )

    def rows(self):
        return {row["key"]: row for row in project(**self.args)}

    def test_no_inheritance_or_false_product(self):
        rows = self.rows()
        self.assertEqual(rows["level/example/L1"]["reported"], "proven-good")
        self.assertEqual(rows["fact/example/unit"]["state"], "partial")
        self.assertEqual(rows["cohort/example/*"]["state"], "unknown")
        self.assertEqual(rows["surface/*/roles"]["state"], "unknown")
        self.assertEqual(len(rows), 5)
        self.assertFalse(any(row.get("verified") for row in rows.values()))

    def test_absent_reader_is_not_a_dialect(self):
        self.args["dialects"]["dialects"] = []
        self.args["capabilities"]["dialects"][0]["readable"] = False
        self.args["capabilities"]["dialects"][0]["views"][0]["runnable"] = False
        rows = self.rows()
        self.assertEqual(rows["fact/example/unit"]["state"], "blocked")
        self.assertEqual(rows["view/example/rollup"]["state"], "blocked")
        self.assertNotIn("cohort/example/*", rows)

    def test_refusal_and_ceiling_are_not_successes(self):
        self.args["support"]["entries"][0]["cells"][0]["state"] = "refused"
        for key in ("dialects", "capabilities"):
            self.args[key]["dialects"][0]["capabilities"][0]["state"] = "ceiling"
        rows = self.rows()
        self.assertEqual(rows["level/example/L1"]["state"], "blocked")
        self.assertEqual(rows["fact/example/unit"]["state"], "ceiling")

    def test_omissions_duplicates_and_drift_stop_projection(self):
        for mutation in (
            lambda d: d["capabilities"]["dialects"][0]["views"].clear(),
            lambda d: d["dialects"]["dialects"][0]["capabilities"][0].update(state="proven"),
            lambda d: d["support"]["entries"].clear(),
            lambda d: d["queue"].append(d["queue"][0]),
            lambda d: d["bands"]["bands"][0]["dialects"].append("example"),
            lambda d: d["capabilities"]["views"][0].update(delivery="future?"),
            lambda d: d["support"]["entries"][0]["cells"][0].update(state="green"),
            lambda d: d["capabilities"]["dialects"][0].update(readable=False),
            lambda d: d["support"]["entries"][0]["cells"][0].pop("reading"),
        ):
            args = copy.deepcopy(self.args)
            mutation(args)
            with self.assertRaises(ValueError):
                project(**args)

    def test_input_order_cannot_change_work(self):
        self.args["bands"]["bands"][0]["dialects"].append("other")
        a = project(**self.args)
        self.args["bands"]["bands"][0]["dialects"].reverse()
        self.assertEqual(a, project(**self.args))
        self.assertIn("join/other/band", self.rows())

    def test_cannot_omit_lower_levels_or_claim_an_empty_fact(self):
        self.args["queue"][0]["target_level"] = "L2"
        self.args["support"]["entries"][0]["cells"][0]["capability"] = "L2"
        with self.assertRaises(ValueError):
            self.rows()
        self.args["support"]["entries"][0]["cells"].append(
            {"capability": "L1", "target": True, "state": "declared"}
        )
        for key in ("dialects", "capabilities"):
            self.args[key]["dialects"][0]["capabilities"][0].update(state="proven")
        with self.assertRaises(ValueError):
            self.rows()

    def test_exposes_missing_support_axis(self):
        self.args["capabilities"]["dialects"][0].update(id="reader")
        self.args["dialects"]["dialects"][0].update(id="reader")
        self.assertIn("join/reader/matrix", self.rows())
        self.assertIn("join/example/support+band", self.rows())

    def test_preserves_suspended_view_reason(self):
        self.args["capabilities"]["views"][0]["delivery"] = "planned"
        view = self.args["capabilities"]["dialects"][0]["views"][0]
        view.update(runnable=False)
        result = self.rows()["view/example/rollup"]
        self.assertEqual(result["state"], "blocked")
        self.assertEqual(result["delivery"], "planned")
        self.assertEqual(result["reported"], "partial")

    def test_non_dialect_surfaces_must_be_unique(self):
        self.args["capabilities"]["verbs_without_view"][0]["name"] = "rollup"
        with self.assertRaises(ValueError):
            self.rows()

    def test_tolerated_level_is_not_a_target(self):
        cells = self.args["support"]["entries"][0]["cells"]
        cells.append({"capability": "L2", "state": "tolerated"})
        self.assertFalse(self.rows()["level/example/L2"]["target"])
        self.args["queue"][0]["target_level"] = "L2"
        with self.assertRaises(ValueError):
            self.rows()

    def test_additional_support_axes_never_overwrite_the_level(self):
        entries = self.args["support"]["entries"]
        entries.append(
            {
                "id": "example",
                "kind": "ecosystem",
                "registered": False,
                "cells": [{"capability": "docs", "state": "declared", "plan_row": "SM-18"}],
            }
        )
        self.assertEqual(self.rows()["ecosystem/example/docs"]["plan"], "SM-18")
        self.assertEqual(self.rows()["level/example/L1"]["reported"], "proven-good")
        entries.append(entries[-1])
        with self.assertRaises(ValueError):
            self.rows()

    def test_require_valid_view_dependencies_and_fact_receipts(self):
        self.args["capabilities"]["views"][0]["needs"].append("missing")
        with self.assertRaises(ValueError):
            self.rows()
        self.args["capabilities"]["views"][0]["needs"].pop()
        for key in ("dialects", "capabilities"):
            self.args[key]["dialects"][0]["capabilities"][0].update(state="proven", evidence=[{}])
        with self.assertRaises(ValueError):
            self.rows()

    def test_view_cannot_promote_its_inputs_or_run_without_delivery(self):
        for change in (dict(state="proven"), dict(runnable=False)):
            args = copy.deepcopy(self.args)
            args["capabilities"]["dialects"][0]["views"][0].update(**change)
            with self.assertRaises(ValueError):
                project(**args)
        view = self.args["capabilities"]["views"][0]
        view.update(needs=[], any_of=[["unit"]])
        self.args["capabilities"]["dialects"][0]["views"][0].update(state="proven")
        with self.assertRaises(ValueError):
            self.rows()

    def test_conflicting_kinds_do_not_erase_the_reader(self):
        self.args["dialects"]["dialects"][0].update(kind="language")
        rows = self.rows()
        self.assertIn("fact/example/unit", rows)
        self.assertEqual(
            rows["join/example/kind"]["evidence"], {"support": "tool", "reader": "language"}
        )

    def test_level_grades_are_illegal_on_fact_view_and_version_axes(self):
        for grade in ("proven-good", "proven-excellent", "declared", "tolerated"):
            for axis in ("fact", "view", "cohort"):
                args = copy.deepcopy(self.args)
                if axis == "view":
                    args["capabilities"]["dialects"][0]["views"][0].update(state=grade)
                elif axis == "fact":
                    for key in ("dialects", "capabilities"):
                        args[key]["dialects"][0]["capabilities"][0].update(state=grade)
                else:
                    args["dialects"]["dialects"][0]["cohorts"] = [
                        dict(id="sample-1", state=grade, reading="test.md")
                    ]
                with self.subTest(axis=axis, grade=grade):
                    with self.assertRaises(ValueError):
                        project(**args)
