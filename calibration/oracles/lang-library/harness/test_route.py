import unittest
from dataclasses import replace
from itertools import permutations

from route import Attempt, Deployment, Limits, Offer, Request, decide, settle


class RouteTest(unittest.TestCase):
    def setUp(self):
        self.route = Deployment("mac1", "codex", "native", "subscription", "account-1", "0.180.0")
        self.limits = Limits(
            now=100,
            deadline=160,
            max_tier="deep",
            max_effort="xhigh",
            attempts=3,
            reserve_percent=5,
            api_cents=0,
        )
        self.request = Request(
            self.route, "feature", "implementation", "w1", "snapshot", "policy", "worker"
        )
        self.base = Offer(
            self.route,
            "gpt-6.1-terra",
            "medium",
            "standard",
            "worker",
            "implementation",
            "snapshot",
            "policy",
            "w1",
            ("edit", "test"),
            90,
            120,
            True,
            True,
            True,
            "subscription",
            0,
            60,
            "scoped-policy-proof",
            "independent-advice",
            1,
            "feature",
        )
        self.deep = replace(
            self.base, tier="deep", model="gpt-6.2-sol", effort="high", preference=2
        )

    def propose(self, offers=None, req=None, limits=None, history=()):
        return decide(
            req or self.request,
            limits or self.limits,
            (self.base, self.deep) if offers is None else tuple(offers),
            history,
        )

    def test_deterministic_work_always_runs_without_a_provider(self):
        self.assertEqual(self.propose([], replace(self.request, job="replay")).action, "local")
        self.assertEqual(self.propose([]).action, "hold")
        for offers in permutations((self.base, self.deep)):
            result = self.propose(offers)
            self.assertEqual(result.offer, self.base)
            self.assertEqual(result.action, "propose")
            self.assertFalse(result.executed)

    def test_exact_work_and_host_qualifications(self):
        changed = [
            replace(self.base, **{field: value})
            for field, value in [
                ("host_policy", ""),
                ("quality", ""),
                ("model", "terra"),
                ("expires", 100),
                ("seen", 101),
                ("granted", False),
                ("available", False),
                ("isolated", False),
                ("capabilities", ("edit",)),
                ("role", "critic"),
                ("profile", "unrelated"),
                ("snapshot", "other"),
                ("policy", "old"),
                ("job_id", "w2"),
                ("observed_billing", "api"),
                ("quota_left", 5),
                ("quota_left", None),
                ("max_cents", 1),
                ("effort", "max"),
                ("tier", "frontier"),
                ("preference", -1),
            ]
        ]
        for name in ("machine", "version", "account", "provider", "adapter", "billing"):
            changed.append(replace(self.base, deployment=replace(self.route, **{name: "other"})))
        for off in changed:
            with self.subTest(off=off):
                self.assertEqual(self.propose([off]).action, "hold")

    def test_latest_denial_tie_and_failed_override_cannot_downgrade(self):
        for age in (90, 91):
            bad = replace(self.base, seen=age, available=False)
            for pair in permutations((self.base, bad)):
                self.assertEqual(self.propose(pair).action, "hold")
        req = replace(self.request, override=(self.deep.model, self.deep.effort))
        self.assertEqual(self.propose(req=req).offer, self.deep)
        self.assertEqual(self.propose([self.base], req).action, "hold")
        self.assertEqual(
            self.propose(req=req, limits=replace(self.limits, max_effort="medium")).action, "hold"
        )

    def test_recovery_is_bound_to_attempt_history(self):
        def previous(signal):
            return Attempt(self.base, signal, 0)

        for signal in ("disagree", "ambiguous", "failed-gate"):
            self.assertEqual(self.propose(history=(previous(signal),)).offer, self.deep)
        self.assertEqual(self.propose(history=(previous("transient"),)).offer, self.base)
        self.assertEqual(self.propose(history=(previous("transient"),) * 2).offer, self.deep)
        for signal, action in [
            ("access", "hold"),
            ("quota", "hold"),
            ("unknown-effect", "reconcile"),
            ("cancelled", "stop"),
            ("accepted", "stop"),
            ("unrecognized", "hold"),
        ]:
            self.assertEqual(self.propose(history=(previous(signal),)).action, action)
        self.assertEqual(self.propose(history=(previous("transient"),) * 3).action, "stop")
        self.assertEqual(self.propose(limits=replace(self.limits, now=160)).action, "stop")
        self.assertEqual(self.propose(history=(Attempt(self.deep, "disagree", 0),)).action, "hold")

    def test_api_no_fallback_and_cost_reservations(self):
        dest = replace(self.route, provider="openai", adapter="openai", billing="api")
        req = replace(self.request, deployment=dest)
        off = replace(
            self.base, deployment=dest, observed_billing="api", max_cents=8, quota_left=None
        )
        self.assertEqual(self.propose([off], req).action, "hold")
        limits = replace(self.limits, api_cents=12)
        self.assertEqual(self.propose([off], req, limits).action, "propose")
        self.assertEqual(self.propose([off], self.request, limits).action, "hold")
        for cost in (5, None, -1):
            self.assertNotEqual(
                self.propose([off], req, limits, (Attempt(off, "transient", cost),)).action,
                "propose",
            )

    def test_receipt_must_attest_the_served_model_effort_billing_and_bound_task(self):
        fields = dict(
            model=self.base.model,
            effort="medium",
            billing="subscription",
            job_id="w1",
            snapshot="snapshot",
            deployment=self.route,
            usage_tokens=5,
            charged_cents=0,
        )
        self.assertEqual(settle(self.base, **fields), "measured")
        for field, v in (
            ("model", "other"),
            ("effort", "low"),
            ("billing", "api"),
            ("job_id", "w2"),
            ("snapshot", "changed"),
            ("deployment", replace(self.route, account="other")),
            ("usage_tokens", None),
            ("usage_tokens", 0),
            ("charged_cents", 1),
        ):
            self.assertEqual(settle(self.base, **{**fields, field: v}), "reconcile")

    def test_claude_and_gemini_do_not_inherit_codex_efforts(self):
        for provider, adapter, name, effort in (
            ("claude", "claudecli", "claude-sonnet-5-6", "medium"),
            ("gemini", "agy-job", "gemini-3.5-pro", "fixed"),
            ("gemini", "gemini", "gemini-3.5-pro", "fixed"),
        ):
            dest = replace(self.route, provider=provider, adapter=adapter)
            req = replace(self.request, deployment=dest)
            off = replace(self.base, deployment=dest, model=name, effort=effort)
            if adapter == "agy-job":
                from route import Allowance

                off = replace(off, allowance=Allowance(name, "group", 60, 20, False, 90, 120))
            self.assertEqual(self.propose([off], req).action, "propose")
            for bad in ("persistent", "ultracode", "ultra", "auto"):
                self.assertEqual(self.propose([replace(off, effort=bad)], req).action, "hold")
            if adapter == "agy-job":
                self.assertEqual(self.propose([replace(off, quota_left=5)], req).action, "hold")

    def test_antigravity_needs_both_group_windows_and_no_credits(self):
        dest = replace(self.route, provider="gemini", adapter="agy-job")
        req = replace(self.request, deployment=dest)
        offer = replace(self.base, deployment=dest, model="gemini-3.8-flash-high", effort="fixed")
        self.assertEqual(self.propose([offer], req).action, "hold")
        from route import Allowance

        bounds = Allowance(offer.model, "group-a", 6, 11, False, 99, 104)
        good = replace(offer, allowance=bounds)
        self.assertEqual(self.propose([good], req).action, "propose")
        for delta in (
            dict(weekly=5),
            dict(weekly=101),
            dict(five_hour=10),
            dict(five_hour=None),
            dict(credits=True),
            dict(credits=None),
            dict(seen=101),
            dict(expires=100),
            dict(group=""),
            dict(model="gemini-4-argon"),
        ):
            self.assertEqual(
                self.propose([replace(good, allowance=replace(bounds, **delta))], req).action,
                "hold",
            )
        self.assertEqual(
            self.propose([good], req, replace(self.limits, reserve_percent=6)).action, "hold"
        )
