#!/usr/bin/env python3
"""Fixtures for cost.py: the ratio and governing arithmetic, the ties of the runs to the
preregistration, the report, and the plan checks."""

import datetime
import json
from pathlib import Path
import tempfile
import unittest

import cost

BASE = "b" * 40
HEAD = "h" * 40
ORDERS_SHA = "o" * 64
SCHEDULE = [("base", "A"), ("head", "A"), ("base", "B"), ("head", "B"), ("head", "C"), ("base", "C")]


NAMED = {"pool": "q", "path": "g.generated.ts", "sha256": "6" * 64, "reason": "generated"}


def orders_prereg():
    return {"orders": {"A": ["p", "q"], "B": ["q", "p"], "C": ["p", "q"]},
            "schedule": [{"side": s, "order": o} for s, o in SCHEDULE],
            "duplicates": [["p", "q"]],
            "expected_skip": dict(NAMED)}


def pool(name, cpu, files=10, size=1000, **faults):
    p = {"pool": name, "files": files, "bytes": size, "cpu_ns": cpu, "errors": 0, "incomplete": 0,
         "dialect_mismatch": 0, "skipped": {}, "expected_skip": None,
         "modules_at_span": 3, "rewarm": 3, "rewarm_cpu_ns": 1}
    if name == NAMED["pool"]:
        p["skipped"] = {"generated": 1}
        p["expected_skip"] = {k: NAMED[k] for k in ("path", "sha256", "reason")}
    p.update(faults)
    return p


def run(commit, order, pools, slot):
    return {"tree_commit": commit, "order": order,
            "started_at": f"2026-12-11T0{slot}:00:00.000000Z",
            "finished_at": f"2026-12-11T0{slot}:30:00.000000Z",
            "orders_sha256": ORDERS_SHA, "plan_sha256": "plan-" + order, "driver_sha256": "d" * 64,
            "result": {"go_version": "go1.0", "gomaxprocs": 4, "num_cpu": 8, "grammars": 3, "pools": pools}}


def six(base_cpu, head_cpu):
    """The six runs in schedule order over pools p and q; *_cpu maps order to (p, q) CPU."""
    runs = []
    for slot, (side, order) in enumerate(SCHEDULE, 1):
        commit, cpu = (BASE, base_cpu) if side == "base" else (HEAD, head_cpu)
        runs.append(run(commit, order, [pool("p", cpu[order][0]), pool("q", cpu[order][1])], slot))
    return runs


def flat():
    return six({o: (100, 100) for o in "ABC"}, {o: (100, 100) for o in "ABC"})


def ratios(runs, prereg=None, orders_sha=ORDERS_SHA):
    return cost.ratios(runs, prereg or orders_prereg(), orders_sha, BASE, HEAD, 1.10)


def find(runs, side, order):
    commit = BASE if side == "base" else HEAD
    return next(r for r in runs if r["tree_commit"] == commit and r["order"] == order)


class Ratios(unittest.TestCase):
    def test_highest_order_governs(self):
        rep = ratios(six({"A": (100, 200), "B": (100, 200), "C": (100, 200)},
                         {"A": (105, 210), "B": (108, 190), "C": (102, 220)}))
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
        rep = ratios(six({o: (100, 100) for o in "ABC"},
                         {"A": (100, 100), "B": (100, 100), "C": (100, 111)}))
        self.assertTrue(rep["pools"][1]["over_line"])
        self.assertTrue(rep["trigger"])

    def test_head_over_base_not_the_reverse(self):
        rep = ratios(six({o: (200, 100) for o in "ABC"}, {o: (100, 100) for o in "ABC"}))
        self.assertAlmostEqual(rep["pools"][0]["governing"], 0.5)

    def test_ratios_pair_runs_of_the_same_order_whatever_the_input_order(self):
        runs = six({"A": (100, 100), "B": (50, 100), "C": (100, 100)},
                   {"A": (100, 100), "B": (55, 100), "C": (100, 100)})
        rep = ratios(list(reversed(runs)))
        self.assertAlmostEqual(rep["pools"][0]["ratios"]["B"], 1.10)

    def test_a_missing_side_is_refused(self):
        with self.assertRaisesRegex(ValueError, "lacks"):
            ratios(flat()[:-1])

    def test_a_duplicate_run_is_refused(self):
        runs = flat()
        with self.assertRaisesRegex(ValueError, "two"):
            ratios(runs + [runs[0]])

    def test_a_foreign_commit_is_refused(self):
        runs = flat()
        runs[0]["tree_commit"] = "c" * 40
        with self.assertRaisesRegex(ValueError, "neither"):
            ratios(runs)

    def test_a_run_with_a_fault_is_refused(self):
        for fault in ({"errors": 1}, {"dialect_mismatch": 1}, {"skipped": {"read-deadline": 1}}, {"cpu_ns": 0}):
            runs = flat()
            runs[3]["result"]["pools"][0].update(fault)
            with self.assertRaises(ValueError, msg=str(fault)):
                ratios(runs)

    def test_sides_reading_different_files_are_refused(self):
        runs = flat()
        runs[1]["result"]["pools"][0]["files"] = 11
        with self.assertRaisesRegex(ValueError, "different files"):
            ratios(runs)

    def test_a_different_pool_set_is_refused(self):
        runs = flat()
        runs[5]["result"]["pools"].pop()
        with self.assertRaisesRegex(ValueError, "pool set"):
            ratios(runs)


class Modules(unittest.TestCase):
    """K761: a span that started with fewer pooled modules than the run's grammars is refused."""

    def test_a_span_with_fewer_modules_than_grammars_is_refused(self):
        runs = flat()
        runs[2]["result"]["pools"][1]["modules_at_span"] = 2
        with self.assertRaisesRegex(ValueError, "modules"):
            ratios(runs)

    def test_a_pool_without_its_rewarm_is_refused(self):
        runs = flat()
        runs[4]["result"]["pools"][0]["rewarm"] = 0
        with self.assertRaisesRegex(ValueError, "rewarm"):
            ratios(runs)


class NamedSkip(unittest.TestCase):
    """F167-R2: the one named expected skip, and no other."""

    def test_the_named_skip_passes(self):
        rep = ratios(flat())
        self.assertEqual(rep["pools"][1]["skip"], {"path": "g.generated.ts", "sha256": "6" * 64,
                                                   "reason": "generated"})
        self.assertIsNone(rep["pools"][0]["skip"])

    def test_a_record_without_the_named_skip_is_refused(self):
        for side in ("base", "head"):
            runs = flat()
            q = find(runs, side, "B")["result"]["pools"][1]
            q["expected_skip"], q["skipped"] = None, {}
            with self.assertRaisesRegex(ValueError, "named skip", msg=side):
                ratios(runs)

    def test_a_named_skip_differing_from_the_other_side_is_refused(self):
        runs = flat()
        find(runs, "head", "C")["result"]["pools"][1]["expected_skip"]["sha256"] = "7" * 64
        with self.assertRaisesRegex(ValueError, "named skip"):
            ratios(runs)

    def test_the_named_skip_with_another_reason_is_refused(self):
        runs = flat()
        q = find(runs, "base", "A")["result"]["pools"][1]
        q["expected_skip"]["reason"], q["skipped"] = "binary", {"binary": 1}
        with self.assertRaisesRegex(ValueError, "named skip"):
            ratios(runs)

    def test_any_other_skip_is_refused(self):
        runs = flat()
        runs[0]["result"]["pools"][0]["skipped"] = {"generated": 1}
        with self.assertRaisesRegex(ValueError, "skipped"):
            ratios(runs)

    def test_a_second_skip_in_the_named_pool_is_refused(self):
        runs = flat()
        runs[0]["result"]["pools"][1]["skipped"] = {"generated": 2}
        with self.assertRaisesRegex(ValueError, "skipped"):
            ratios(runs)

    def test_without_a_named_skip_in_the_orders_file_every_skip_is_refused(self):
        prereg = orders_prereg()
        del prereg["expected_skip"]
        with self.assertRaisesRegex(ValueError, "skipped"):
            ratios(flat(), prereg)

    def test_an_incomplete_read_is_refused(self):
        runs = flat()
        runs[3]["result"]["pools"][0]["incomplete"] = 1
        with self.assertRaisesRegex(ValueError, "incomplete"):
            ratios(runs)


class Prereg(unittest.TestCase):
    """K762: the runs are tied to the preregistration."""

    def test_a_record_carries_utc_start_and_finish(self):
        t0 = datetime.datetime(2026, 12, 11, 8, 0, 0, tzinfo=datetime.timezone.utc)
        t1 = t0 + datetime.timedelta(minutes=5)
        rec = cost.make_record(commit=HEAD, order="A", orders_sha256=ORDERS_SHA, plan_sha256="p",
                               driver_sha256="d", binary_sha256="x", result={}, started=t0, finished=t1)
        self.assertEqual(rec["started_at"], "2026-12-11T08:00:00.000000Z")
        self.assertEqual(rec["finished_at"], "2026-12-11T08:05:00.000000Z")

    def test_a_record_without_timestamps_is_refused(self):
        runs = flat()
        del runs[0]["finished_at"]
        with self.assertRaisesRegex(ValueError, "finished_at"):
            ratios(runs)

    def test_an_order_outside_the_prereg_is_refused(self):
        runs = flat()
        find(runs, "head", "C")["order"] = "D"
        find(runs, "base", "C")["order"] = "D"
        with self.assertRaisesRegex(ValueError, "order"):
            ratios(runs)

    def test_an_order_of_the_prereg_without_runs_is_refused(self):
        prereg = orders_prereg()
        prereg["orders"]["D"] = ["p", "q"]
        with self.assertRaisesRegex(ValueError, "lacks"):
            ratios(flat(), prereg)

    def test_sides_with_different_plans_are_refused(self):
        runs = flat()
        find(runs, "head", "B")["plan_sha256"] = "other"
        with self.assertRaisesRegex(ValueError, "plan_sha256"):
            ratios(runs)

    def test_runs_under_different_orders_files_are_refused(self):
        runs = flat()
        runs[3]["orders_sha256"] = "x" * 64
        with self.assertRaisesRegex(ValueError, "orders_sha256"):
            ratios(runs)

    def test_runs_under_an_orders_file_other_than_the_one_given_are_refused(self):
        with self.assertRaisesRegex(ValueError, "orders_sha256"):
            ratios(flat(), orders_sha="y" * 64)

    def test_runs_of_different_drivers_are_refused(self):
        runs = flat()
        runs[5]["driver_sha256"] = "e" * 64
        with self.assertRaisesRegex(ValueError, "driver_sha256"):
            ratios(runs)

    def test_runs_under_different_go_versions_are_refused(self):
        runs = flat()
        runs[1]["result"]["go_version"] = "go2.0"
        with self.assertRaisesRegex(ValueError, "go_version"):
            ratios(runs)

    def test_runs_under_different_gomaxprocs_are_refused(self):
        runs = flat()
        runs[1]["result"]["gomaxprocs"] = 8
        with self.assertRaisesRegex(ValueError, "gomaxprocs"):
            ratios(runs)

    def test_runs_on_different_cpu_counts_are_refused(self):
        runs = flat()
        runs[1]["result"]["num_cpu"] = 10
        with self.assertRaisesRegex(ValueError, "num_cpu"):
            ratios(runs)

    def test_head_first_in_order_a_is_refused(self):
        runs = flat()
        b, h = find(runs, "base", "A"), find(runs, "head", "A")
        for k in ("started_at", "finished_at"):
            b[k], h[k] = h[k], b[k]
        with self.assertRaisesRegex(ValueError, "schedule"):
            ratios(runs)

    def test_base_first_in_order_c_is_refused(self):
        runs = flat()
        b, h = find(runs, "base", "C"), find(runs, "head", "C")
        for k in ("started_at", "finished_at"):
            b[k], h[k] = h[k], b[k]
        with self.assertRaisesRegex(ValueError, "schedule"):
            ratios(runs)

    def test_overlapping_runs_are_refused(self):
        runs = flat()
        runs[2]["finished_at"] = "2026-12-11T04:10:00.000000Z"
        with self.assertRaisesRegex(ValueError, "overlap"):
            ratios(runs)


class Report(unittest.TestCase):
    """K764: each ratio stands beside both sides' CPU, the file count and the duplicate spread."""

    def test_report_carries_cpu_files_and_duplicate_spread(self):
        rep = ratios(six({"A": (100, 200), "B": (100, 200), "C": (100, 200)},
                         {"A": (105, 210), "B": (108, 190), "C": (102, 220)}))
        p = rep["pools"][0]
        self.assertEqual(p["files"], 10)
        self.assertEqual(p["cpu_ms"]["B"], {"base": 100 / 1e6, "head": 108 / 1e6})
        self.assertEqual(p["duplicate"]["partner"], "q")
        self.assertAlmostEqual(p["duplicate"]["spread"]["A"]["base"], 0.5)
        self.assertAlmostEqual(p["duplicate"]["spread"]["B"]["head"], 108 / 190)
        self.assertAlmostEqual(rep["pools"][1]["duplicate"]["spread"]["C"]["head"], 220 / 102)


def pools_doc():
    return {
        "p": {"pool": "p", "subject": "s", "perFile": [{"path": "a.ts", "dialect": "typescript", "sha256": "0"}]},
        "q": {"pool": "q", "subject": "t", "perFile": [{"path": "b.js", "dialect": "javascript", "sha256": "1"}]},
    }


def orders_doc(order=("q", "p")):
    return {"orders": {"A": list(order)},
            "warmup": [{"dialect": "typescript", "subject": "s", "path": "w.ts", "sha256": "2"},
                       {"dialect": "javascript", "subject": "t", "path": "w.js", "sha256": "3"}]}


class PlanSkip(unittest.TestCase):
    """F167-R2: the plan carries the named skip from the orders file, checked against the pool file."""

    def doc(self, **change):
        doc = orders_doc()
        doc["expected_skip"] = dict({"pool": "p", "path": "a.ts", "sha256": "0", "reason": "generated"}, **change)
        return doc

    def test_the_plan_carries_the_named_skip(self):
        plan = cost.make_plan(pools_doc(), self.doc(), "A", "/subjects")
        self.assertEqual(plan["expected_skip"], {"pool": "p", "path": "a.ts", "sha256": "0", "reason": "generated"})

    def test_a_plan_without_a_named_skip_carries_none(self):
        self.assertIsNone(cost.make_plan(pools_doc(), orders_doc(), "A", "/subjects")["expected_skip"])

    def test_a_named_skip_outside_its_pool_is_refused(self):
        with self.assertRaisesRegex(ValueError, "named skip"):
            cost.make_plan(pools_doc(), self.doc(path="z.ts"), "A", "/subjects")

    def test_a_named_skip_whose_hash_differs_from_the_pool_file_is_refused(self):
        with self.assertRaisesRegex(ValueError, "named skip"):
            cost.make_plan(pools_doc(), self.doc(sha256="9"), "A", "/subjects")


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

    def test_a_pool_without_a_root_reads_under_its_subject(self):
        plan = cost.make_plan(pools_doc(), orders_doc(), "A", "/subjects")
        self.assertEqual(plan["pools"][0]["root"], str(Path("/subjects").resolve() / "t"))


def rooted_pool_file(tmp, root):
    """A pool file whose pool names its own root, as the N-C4 Dockerfile pool does: its files come
    from two sources and live outside the T83 subjects."""
    path = Path(tmp) / "pools" / "n-c4-pool.json"
    path.parent.mkdir()
    path.write_text(json.dumps({"pools": [{"pool": "N-C4/dockerfile", "subject": "docker-n-c4", "root": root,
                                           "perFile": [{"path": "Dockerfile", "dialect": "dockerfile",
                                                        "sha256": "5"}]}]}))
    return path


class RootedPool(unittest.TestCase):
    """A pool file may give a pool's root: a directory, read relative to the pool file. Without it the
    pool reads under SUBJECTS/subject."""

    def doc(self, warm_subject="s"):
        doc = orders_doc(("q", "N-C4/dockerfile", "p"))
        doc["warmup"].append({"dialect": "dockerfile", "subject": warm_subject, "path": "Dockerfile",
                              "sha256": "6"})
        return doc

    def test_a_relative_root_is_read_from_the_pool_file_directory(self):
        with tempfile.TemporaryDirectory() as tmp:
            pools = dict(pools_doc(), **cost.load_pools([rooted_pool_file(tmp, "n-c4")]))
            plan = cost.make_plan(pools, self.doc(), "A", "/subjects")
            rooted = plan["pools"][1]
            self.assertEqual(rooted["pool"], "N-C4/dockerfile")
            self.assertEqual(rooted["root"], str((Path(tmp) / "pools" / "n-c4").resolve()))
            self.assertEqual(rooted["files"], [{"path": "Dockerfile", "dialect": "dockerfile", "sha256": "5"}])
            self.assertEqual(plan["pools"][0]["root"], str(Path("/subjects").resolve() / "t"))

    def test_an_absolute_root_is_kept(self):
        with tempfile.TemporaryDirectory() as tmp:
            pools = cost.load_pools([rooted_pool_file(tmp, "/elsewhere/n-c4")])
            self.assertEqual(pools["N-C4/dockerfile"]["root"], str(Path("/elsewhere/n-c4").resolve()))

    def test_a_warmup_file_at_a_rooted_member_is_refused(self):
        with tempfile.TemporaryDirectory() as tmp:
            pools = dict(pools_doc(), **cost.load_pools([rooted_pool_file(tmp, "n-c4")]))
            # The warm-up's subject resolves to the rooted pool's directory under another name.
            with self.assertRaisesRegex(ValueError, "in a pool"):
                cost.make_plan(pools, self.doc(warm_subject="n-c4"), "A", str(Path(tmp) / "pools"))


if __name__ == "__main__":
    unittest.main()
