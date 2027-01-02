"""Policy, authentication, technical mode and quality are separate observations."""

import unittest
from dataclasses import replace
from itertools import permutations

from eligibility import Host, MeasuredMode, PolicyRow, Quality, assemble, propose
from route import Deployment, Limits, Request


class QualificationTest(unittest.TestCase):
    def setUp(self):
        self.dest = Deployment("host", "codex", "native", "subscription", "local", "build1")
        self.req = Request(self.dest, "feature", "change", "job42", "f" * 40, "a" * 64, "worker")
        self.limit = Limits(100, 120, "deep", "xhigh", 3, 5, 0)
        self.mode = MeasuredMode(
            "gpt-6.1-terra", "medium", "medium", "subscription", ("read", "edit", "test")
        )
        self.row = PolicyRow("worker", self.mode.model, "medium", "standard", True)
        self.host = Host(
            self.dest,
            "a" * 64,
            97,
            115,
            "subscription",
            True,
            True,
            True,
            False,
            False,
            24,
            (self.mode,),
            (self.row,),
        )
        self.quality = Quality(
            self.dest,
            "a" * 64,
            "change",
            "feature",
            "worker",
            self.mode.model,
            "medium",
            84,
            115,
            7,
            7,
            2,
            2,
            0,
            3,
            "e" * 64,
            True,
        )

    def decide(self, h=None, q=None, r=None, limit=None):
        return propose(r or self.req, limit or self.limit, h or self.host, (q or self.quality,))

    def test_every_authority_is_required_and_binds_to_the_same_subject(self):
        self.assertEqual(self.decide().action, "propose")
        for k, v in [
            ("signed_in", False),
            ("authorized", False),
            ("isolated", False),
            ("fallback", True),
            ("conflicting_auth", True),
            ("seen", 101),
            ("expires", 100),
            ("observed_billing", "api"),
            ("policy", "b" * 64),
            ("deployment", replace(self.dest, machine="other")),
            ("quota", 0),
            ("modes", ()),
            ("rules", ()),
            ("modes", (self.mode, self.mode)),
            ("rules", (self.row, self.row)),
        ]:
            with self.subTest(k=k):
                self.assertEqual(self.decide(h=replace(self.host, **{k: v})).action, "hold")
        for k, v in [
            ("role", "critic"),
            ("tier", "fast"),
            ("model", "gpt-5.6-luna"),
            ("effort", "low"),
            ("allowed", False),
        ]:
            with self.subTest(k=k):
                self.assertEqual(
                    self.decide(h=replace(self.host, rules=(replace(self.row, **{k: v}),))).action,
                    "hold",
                )

    def test_receipt_is_per_route_heldout_and_current(self):
        for k, v in [
            ("independent", False),
            ("heldout", 0),
            ("heldout_passed", 1),
            ("passed", 6),
            ("regressions", 1),
            ("report", ""),
            ("trials", 0),
            ("trials", True),
            ("job", "diagnosis"),
            ("profile", "other"),
            ("role", "critic"),
            ("policy", "b" * 64),
            ("seen", 101),
            ("expires", 99),
            ("deployment", replace(self.dest, account="other")),
            ("effort", "low"),
            ("cost", -1),
        ]:
            with self.subTest(k=k):
                self.assertEqual(self.decide(q=replace(self.quality, **{k: v})).action, "hold")
        for newer in (84, 95):
            for qs in permutations(
                (self.quality, replace(self.quality, seen=newer, independent=False))
            ):
                self.assertEqual(propose(self.req, self.limit, self.host, qs).action, "hold")

    def test_capped_effort_or_billing_conflict_blocks_use(self):
        for k, v in [
            ("served_effort", "low"),
            ("served_effort", ""),
            ("billing", "api"),
            ("model", "auto"),
            ("capabilities", ("read",)),
            ("max_cents", 4),
        ]:
            with self.subTest(k=k):
                self.assertEqual(
                    self.decide(h=replace(self.host, modes=(replace(self.mode, **{k: v}),))).action,
                    "hold",
                )

    def test_a_policy_matrix_alone_is_not_a_provider_or_a_grant(self):
        for q, host in [((), self.host), ((self.quality,), replace(self.host, modes=()))]:
            self.assertEqual(assemble(self.req, self.limit, host, q), ())
            self.assertEqual(propose(self.req, self.limit, host, q).action, "hold")


class ScopeTests(unittest.TestCase):
    def test_quality_for_feature_cannot_be_replayed_for_mechanical(self):
        from route import Attempt, decide

        case = QualificationTest()
        case.setUp()
        offer = case.decide().offer
        foreign = replace(case.req, job="mechanical")
        self.assertEqual(decide(foreign, case.limit, [offer]).action, "hold")
        old = Attempt(offer, "transient", 0)
        self.assertEqual(decide(foreign, case.limit, [], (old,)).action, "reconcile")
