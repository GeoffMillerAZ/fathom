import json
import unittest
from dataclasses import replace
from subprocess import CompletedProcess
from unittest.mock import Mock, patch

import test_eligibility
from independence import Review, Session, assess, candidate
from snapshot import canonical, digest
from transport import prepare


class ReviewTest(unittest.TestCase):
    def setUp(self):
        c = test_eligibility.QualificationTest()
        c.setUp()
        self.author = c.decide().offer
        self.critic = replace(
            self.author,
            job="review",
            role="critic",
            tier="deep",
            capabilities=("read", "review"),
            model="gpt-6.3-astra",
            effort="xhigh",
        )
        self.request = replace(c.req, job="review", role="critic")
        self.limits = c.limit
        self.producer = Session(self.author, "a" * 64, ())
        self.judge = Session(self.critic, "c" * 64, ())
        self.catalog = canonical(
            {
                "models": {
                    self.author.model: dict(
                        id=self.author.model,
                        family="first",
                        lineage=[],
                        cost_tier=2,
                        deprecated=False,
                    ),
                    self.critic.model: dict(
                        id=self.critic.model,
                        family="second",
                        lineage=[],
                        cost_tier=3,
                        deprecated=False,
                    ),
                }
            }
        )
        self.tools = Mock(kit="/private/bin/checksplit", binding="d" * 64)

    def run_case(self, producer=None, judge=None, raw=None, pin=None, reasons=()):
        def check(args, **kw):
            self.assertEqual(args, [self.tools.kit, "-independence"])
            self.assertEqual(kw["env"], {})
            self.wire = json.loads(kw["input"])
            return CompletedProcess(args, 0, canonical(dict(reasons=list(reasons))), b"")

        with patch("independence.subprocess.run", side_effect=check):
            return assess(
                self.tools,
                raw or self.catalog,
                pin or digest(self.catalog),
                producer or self.producer,
                judge or self.judge,
                self.limits.now,
            )

    def test_review_is_separate_from_proof(self):
        self.assertEqual(self.run_case().action, "independent")
        self.assertEqual(self.tools.check.call_count, 2)
        self.assertEqual(self.wire["producer"], self.author.model)
        self.assertEqual(self.wire["judge"], self.critic.model)
        self.assertIs(self.wire["same_session"], False)
        self.assertIs(self.wire["shared_history"], False)
        r = self.run_case(reasons=("shared_family",))
        self.assertEqual(r.action, "advisory")
        self.assertEqual(r.reasons, ("shared_family",))
        self.assertFalse(hasattr(r, "accepted"))

    def test_unknown_history_and_stale_or_foreign_offer_never_advance(self):
        for j in (
            replace(self.judge, history=None),
            replace(self.judge, session=""),
            replace(self.judge, history=("c" * 64,)),
            replace(self.judge, history=("x",)),
        ):
            with self.assertRaises(ValueError):
                self.run_case(judge=j)
        for delta in [
            dict(role="worker"),
            dict(job_id="other"),
            dict(snapshot="x"),
            dict(expires=100),
            dict(job="feature"),
            dict(granted=False),
            dict(tier="standard"),
        ]:
            with self.subTest(delta=delta), self.assertRaises(ValueError):
                self.run_case(judge=replace(self.judge, offer=replace(self.critic, **delta)))

    def test_overlap_and_aliases_are_never_independent_even_if_checker_misses_them(self):
        for j in (
            replace(self.judge, session=self.producer.session),
            replace(self.judge, history=(self.producer.session,)),
        ):
            self.assertEqual(self.run_case(judge=j).action, "advisory")
        both = ("1" * 64,)
        self.assertEqual(
            self.run_case(
                replace(self.producer, history=both), replace(self.judge, history=both)
            ).action,
            "advisory",
        )
        self.assertIs(self.wire["shared_history"], True)
        for raw in [
            b'{"models":{}, "models":{}}',
            self.catalog.replace(b'"family":', b'"Family":"other","family":'),
            self.catalog.replace(b'"first"', b'"First "'),
            self.catalog.replace(b'"lineage": []', b'"lineage": null'),
        ]:
            with self.assertRaises(ValueError):
                self.run_case(raw=raw, pin=digest(raw))
        with self.assertRaises(ValueError):
            self.run_case(pin="8" * 64)

    def test_hold_if_all_eligible_reviews_share_lineage_or_override_is_unavailable(self):
        s = self.judge
        better = replace(s, offer=replace(self.critic, preference=1, model="gpt-6.2-sol"))

        catalog = json.loads(self.catalog)
        catalog["models"][better.offer.model] = dict(
            catalog["models"][s.offer.model], id=better.offer.model, family="first"
        )
        raw = canonical(catalog)

        def check(args, **kw):
            shared = json.loads(kw["input"])["judge"] == better.offer.model
            return CompletedProcess(
                args, 0, canonical(dict(reasons=["shared_family"] if shared else [])), b""
            )

        def pick(req, *sessions):
            review = Review(self.tools, raw, digest(raw), self.producer, sessions)
            with patch("independence.subprocess.run", side_effect=check):
                return candidate(req, self.limits, [x.offer for x in sessions], (), review)

        self.assertEqual(pick(self.request, better, s).offer, self.critic)
        self.assertEqual(pick(self.request, better).action, "hold")
        self.assertEqual(
            pick(replace(self.request, override=(better.offer.model, "xhigh")), better, s).action,
            "hold",
        )
        # Superseding refusal must shadow an older independent route.
        denied = replace(s, offer=replace(s.offer, granted=False, seen=99))
        self.assertEqual(pick(self.request, s, denied).action, "hold")

    def test_an_advice_callback_cannot_lend_a_result_to_another_reviewer(self):
        alternate = replace(self.critic, model="gpt-6.2-sol")
        receipt = self.run_case()
        self.assertEqual(receipt.action, "independent")
        with self.assertRaises(ValueError):
            candidate(self.request, self.limits, [alternate], (), lambda _: receipt)

    def test_exact_sessions_and_receipt_accompany_proposal(self):
        review = Review(
            self.tools, self.catalog, digest(self.catalog), self.producer, (self.judge,)
        )

        def packet(r):
            with patch(
                "independence.subprocess.run",
                return_value=CompletedProcess([], 0, canonical(dict(reasons=[])), b""),
            ):
                return prepare(
                    self.request,
                    self.limits,
                    [self.critic],
                    (),
                    "fixture",
                    digest(b"fixture"),
                    review=r,
                )

        p = packet(review)
        self.assertEqual(p.assessment, self.run_case().receipt)
        self.assertTrue(p.intact())
        self.assertFalse(replace(p, assessment="0" * 64).intact())
        self.assertNotEqual(
            p.assessment,
            packet(replace(review, producer=replace(self.producer, session="f" * 64))).assessment,
        )
        for r in [
            replace(review, reviewers=()),
            replace(review, reviewers=(self.judge, self.judge)),
            replace(review, producer=replace(self.producer, session=self.judge.session)),
            replace(
                review,
                reviewers=(replace(self.judge, offer=replace(self.critic, job_id="foreign")),),
            ),
        ]:
            with self.assertRaises(ValueError):
                packet(r)
