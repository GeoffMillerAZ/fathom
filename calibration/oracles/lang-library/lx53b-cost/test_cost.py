#!/usr/bin/env python3
"""Fixtures for the ratio and governing arithmetic of cost.py and for its plan checks."""

import unittest

import cost

BASE = "b" * 40
HEAD = "h" * 40


def pool(name, cpu, files=10, size=1000, **faults):
    p = {"pool": name, "files": files, "bytes": size, "cpu_ns": cpu, "errors": 0,
         "dialect_mismatch": 0, "skipped": {}}
    p.update(faults)
    return p


def run(commit, order, pools):
    return {"tree_commit": commit, "order": order, "result": {"pools": pools}}


def six(base_cpu, head_cpu):
    """Six runs over pools p and q; *_cpu maps order to (p, q) CPU."""
    runs = []
    for order in "ABC":
        runs.append(run(BASE, order, [pool("p", base_cpu[order][0]), pool("q", base_cpu[order][1])]))
        runs.append(run(HEAD, order, [pool("p", head_cpu[order][0]), pool("q", head_cpu[order][1])]))
    return runs


class Ratios(unittest.TestCase):
    def test_highest_order_governs(self):
        rep = cost.ratios(six({"A": (100, 200), "B": (100, 200), "C": (100, 200)},
                              {"A": (105, 210), "B": (108, 190), "C": (102, 220)}), BASE, HEAD, 1.10)
        p, q = rep["pools"]
        self.assertEqual(p["pool"], "p")
        self.assertAlmostEqual(p["ratios"]["A"], 1.05)
        self.assertAlmostEqual(p["ratios"]["B"], 1.08)
        self.assertAlmostEqual(p["ratios"]["C"], 1.02)
        self.assertAlmostEqual(p["governing"], 1.08)
        self.assertEqual(p["governing_order"], "B")
        self.assertAlmostEqual(q["governing"], 1.10)
        self.assertEqual(q["governing_order"], "C")
        self.assertFalse(p["over_line"])
        self.assertFalse(q["over_line"], "the line is 'more than 10%': exactly 1.10 does not fire")
        self.assertFalse(rep["trigger"])

    def test_one_order_over_the_line_fires(self):
        rep = cost.ratios(six({"A": (100, 100), "B": (100, 100), "C": (100, 100)},
                              {"A": (100, 100), "B": (100, 100), "C": (100, 111)}), BASE, HEAD, 1.10)
        self.assertTrue(rep["pools"][1]["over_line"])
        self.assertTrue(rep["trigger"])

    def test_head_over_base_not_the_reverse(self):
        rep = cost.ratios(six({"A": (200, 100), "B": (200, 100), "C": (200, 100)},
                              {"A": (100, 100), "B": (100, 100), "C": (100, 100)}), BASE, HEAD, 1.10)
        self.assertAlmostEqual(rep["pools"][0]["governing"], 0.5)

    def test_ratios_pair_runs_of_the_same_order(self):
        runs = six({"A": (100, 100), "B": (50, 100), "C": (100, 100)},
                   {"A": (100, 100), "B": (55, 100), "C": (100, 100)})
        rep = cost.ratios(list(reversed(runs)), BASE, HEAD, 1.10)
        self.assertAlmostEqual(rep["pools"][0]["ratios"]["B"], 1.10)

    def test_a_missing_side_is_refused(self):
        runs = six({o: (1, 1) for o in "ABC"}, {o: (1, 1) for o in "ABC"})
        with self.assertRaisesRegex(ValueError, "lacks"):
            cost.ratios(runs[:-1], BASE, HEAD, 1.10)

    def test_a_duplicate_run_is_refused(self):
        runs = six({o: (1, 1) for o in "ABC"}, {o: (1, 1) for o in "ABC"})
        with self.assertRaisesRegex(ValueError, "two"):
            cost.ratios(runs + [runs[0]], BASE, HEAD, 1.10)

    def test_a_foreign_commit_is_refused(self):
        runs = six({o: (1, 1) for o in "ABC"}, {o: (1, 1) for o in "ABC"})
        runs[0]["tree_commit"] = "c" * 40
        with self.assertRaisesRegex(ValueError, "neither"):
            cost.ratios(runs, BASE, HEAD, 1.10)

    def test_a_run_with_a_fault_is_refused(self):
        for fault in ({"errors": 1}, {"dialect_mismatch": 1}, {"skipped": {"read-deadline": 1}}, {"cpu_ns": 0}):
            runs = six({o: (1, 1) for o in "ABC"}, {o: (1, 1) for o in "ABC"})
            runs[3]["result"]["pools"][0].update(fault)
            with self.assertRaises(ValueError, msg=str(fault)):
                cost.ratios(runs, BASE, HEAD, 1.10)

    def test_sides_reading_different_files_are_refused(self):
        runs = six({o: (1, 1) for o in "ABC"}, {o: (1, 1) for o in "ABC"})
        runs[1]["result"]["pools"][0]["files"] = 11
        with self.assertRaisesRegex(ValueError, "different files"):
            cost.ratios(runs, BASE, HEAD, 1.10)

    def test_a_different_pool_set_is_refused(self):
        runs = six({o: (1, 1) for o in "ABC"}, {o: (1, 1) for o in "ABC"})
        runs[5]["result"]["pools"].pop()
        with self.assertRaisesRegex(ValueError, "pool set"):
            cost.ratios(runs, BASE, HEAD, 1.10)


def pools_doc():
    return {
        "p": {"pool": "p", "subject": "s", "perFile": [{"path": "a.ts", "dialect": "typescript", "sha256": "0"}]},
        "q": {"pool": "q", "subject": "t", "perFile": [{"path": "b.js", "dialect": "javascript", "sha256": "1"}]},
    }


def orders_doc(order=("q", "p")):
    return {"orders": {"A": list(order)},
            "warmup": [{"dialect": "typescript", "subject": "s", "path": "w.ts", "sha256": "2"},
                       {"dialect": "javascript", "subject": "t", "path": "w.js", "sha256": "3"}]}


class Plan(unittest.TestCase):
    def test_plan_keeps_the_order(self):
        plan = cost.make_plan(pools_doc(), orders_doc(), "A", "/subjects")
        self.assertEqual([p["pool"] for p in plan["pools"]], ["q", "p"])
        self.assertEqual(len(plan["warmup"]), 2)

    def test_tsx_files_are_checked_against_the_typescript_dialect(self):
        pools = pools_doc()
        pools["p"]["perFile"][0].update(path="a.tsx", dialect="tsx")
        doc = orders_doc()
        doc["warmup"].append({"dialect": "tsx", "subject": "s", "path": "w.tsx", "sha256": "4"})
        plan = cost.make_plan(pools, doc, "A", "/subjects")
        self.assertEqual(plan["pools"][1]["files"][0]["dialect"], "typescript")
        self.assertEqual([w["dialect"] for w in plan["warmup"]], ["typescript", "javascript", "typescript"])

    def test_an_order_that_drops_or_repeats_a_pool_is_refused(self):
        for order in (("p",), ("p", "p"), ("p", "q", "r")):
            with self.assertRaises(ValueError, msg=str(order)):
                cost.make_plan(pools_doc(), orders_doc(order), "A", "/subjects")

    def test_a_dialect_without_a_warmup_file_is_refused(self):
        doc = orders_doc()
        doc["warmup"].pop()
        with self.assertRaisesRegex(ValueError, "warm-up"):
            cost.make_plan(pools_doc(), doc, "A", "/subjects")

    def test_a_warmup_file_in_a_pool_is_refused(self):
        doc = orders_doc()
        doc["warmup"][0]["path"] = "a.ts"
        with self.assertRaisesRegex(ValueError, "in a pool"):
            cost.make_plan(pools_doc(), doc, "A", "/subjects")


if __name__ == "__main__":
    unittest.main()
