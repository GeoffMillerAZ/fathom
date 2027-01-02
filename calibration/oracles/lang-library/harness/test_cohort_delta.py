import copy
import unittest

from cohort_delta import cohort_delta, test_evidence
from snapshot import canonical


class CohortDeltaTest(unittest.TestCase):
    def setUp(self):
        self.entry = dict(
            id="sample-1",
            constructs=["a"],
            oracle="reference",
            state="unmeasured",
            to="1",
            **{"from": "1"},
        )
        subject = dict(
            id="sample",
            kind="language",
            matches=["*.x"],
            level="L1",
            cohorts=[self.entry],
            cohort_state="unmeasured",
        )
        self.old = dict(schema_version=1, dialects=[subject])
        self.new = copy.deepcopy(self.old)
        d = self.new["dialects"][0]
        d["cohort_state"] = "proven"
        self.path = "docs/bench/readings/language-bringup/trial.md"
        d["cohorts"][0].update(state="proven", reading=self.path)
        self.expected = {"cohort/sample/sample-1": self.path}

    def test_only_the_preregistered_delta(self):
        self.assertEqual(cohort_delta(self.old, self.new, self.expected), sorted(self.expected))
        for changed in [
            dict(id="renamed"),
            dict(constructs=[]),
            dict(oracle="different"),
            dict(to="5"),
            dict(state="partial"),
            dict(reading="other"),
        ]:
            altered = copy.deepcopy(self.new)
            altered["dialects"][0]["cohorts"][0].update(changed)
            with self.assertRaises(ValueError):
                cohort_delta(self.old, altered, self.expected)
        for key, value in [
            ("cohort_state", "unmeasured"),
            ("level", "L2"),
            ("matches", []),
            ("cohorts", [self.entry, self.entry]),
        ]:
            altered = copy.deepcopy(self.new)
            altered["dialects"][0][key] = value
            with self.assertRaises(ValueError):
                cohort_delta(self.old, altered, self.expected)
        for a, b, want in [
            (self.old, self.old, self.expected),
            (self.new, self.old, {}),
            (self.old, self.new, {}),
            (self.new, self.new, self.expected),
        ]:
            with self.assertRaises(ValueError):
                cohort_delta(a, b, want)

    def test_independent_catalog_even_if_both_commands_omit_the_same_dialect(self):
        import cohort_delta as subject

        source = {"sample": {"cohorts": [self.entry]}}
        self.assertEqual(subject.check_sources(self.old, source), 1)
        for wire, table in (
            (self.new, source),
            (self.old, {}),
            (self.old, dict(source, missing={"cohorts": [self.entry]})),
            (dict(self.old, dialects=[]), source),
            (self.old, {"sample": {"cohorts": [self.entry], "hidden": 1}}),
        ):
            with self.assertRaises(ValueError):
                subject.check_sources(wire, table)

    def test_cached_replay_or_an_orphan_subtest_cannot_claim_a_fresh_pass(self):
        def event(action, **data):
            return canonical(dict(Action=action, Package="pkg", **data))

        start, end = event("start"), event("pass")
        for kind in ("cached", "orphan"):
            name = "TestReader" if kind == "cached" else "TestReader/case"
            report = start + event("run", Test=name) + event("pass", Test=name)
            if kind == "cached":
                report += event("output", Output="ok  \tpkg\t(cached)\n")
            with self.subTest(kind=kind), self.assertRaises(ValueError):
                test_evidence(report + end, {"pkg": {name}})

    def test_exact_package_test_and_descendant(self):
        def event(action, test=None, pkg="a/b"):
            row = dict(Action=action, Package=pkg)
            if test:
                row["Test"] = test
            return canonical(row)

        required = {"a/b": {"TestRead", "TestRead/case"}}
        running = event("start") + event("run", "TestRead") + event("run", "TestRead/case")
        finished = event("pass", "TestRead/case") + event("pass", "TestRead") + event("pass")
        good = running + finished
        self.assertEqual(test_evidence(good, required), 2)
        for bad in [
            b"",
            running,
            running + event("skip", "TestRead/case") + finished,
            finished,
            running + event("fail", "TestRead/case") + finished,
            good + event("fail", pkg="other"),
            good.replace(b"TestRead/case", b"TestRead/caseX"),
            good + good,
            good.replace(b"a/b", b"b/b"),
            running + event("run", "TestRead/new") + finished,
        ]:
            with self.assertRaises(ValueError):
                test_evidence(bad, required)
