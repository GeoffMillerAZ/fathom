import unittest
from dataclasses import replace

import test_eligibility
from route import Allowance
from snapshot import canonical, digest
from transport import gemini_response, prepare, record


class PacketTest(unittest.TestCase):
    def setUp(self):
        c = test_eligibility.QualificationTest()
        c.setUp()
        self.req = c.req
        self.limits = replace(c.limit, api_cents=4)
        self.offer = c.decide().offer
        self.body = "Return the number in the fixture 37."
        self.pin = digest(self.body.encode())

    def propose(
        self,
        provider="codex",
        adapter="native",
        billing="subscription",
        model="gpt-6.1-terra",
        effort="medium",
        **changes,
    ):
        d = replace(self.req.deployment, provider=provider, adapter=adapter, billing=billing)
        api = billing == "api"
        opts = dict(
            deployment=d,
            observed_billing=billing,
            model=model,
            effort=effort,
            max_cents=3 if api else 0,
            quota_left=None if api else 34,
            allowance=Allowance(model, "group", 20, 20, False, 99, 102)
            if adapter == "agy-job"
            else None,
        )
        opts.update(changes)
        o = replace(self.offer, **opts)
        return prepare(replace(self.req, deployment=d), self.limits, [o], (), self.body, self.pin)

    def test_no_credentials_and_no_provider_or_billing_substitution(self):
        native = self.propose()
        self.assertEqual(native.settings["reasoning_effort"], "medium")
        self.assertEqual(native.settings["fork_turns"], "none")
        self.assertFalse(native.executed)
        for p, a, b, m, e in [
            ("codex", "codexcli", "subscription", "gpt-6.1-terra", "medium"),
            ("claude", "claudecli", "subscription", "claude-sonnet-5-6", "high"),
            ("openai", "openai", "api", "gpt-6.1-terra", "medium"),
            ("anthropic", "anthropic", "api", "claude-sonnet-5-6", "high"),
        ]:
            plan = self.propose(p, a, b, m, e)
            self.assertEqual(plan.transport, a)
            self.assertEqual(plan.settings, dict(Model=m, Effort=e, Prompt=self.body))
            self.assertNotEqual(native.identity, plan.identity)
            self.assertIs(plan.executed, False)
            with self.assertRaises(ValueError):
                self.propose(p, a, "api" if b == "subscription" else "subscription", m, e)
        for flag in (
            dict(available=False),
            dict(seen=102),
            dict(expires=100),
            dict(model="auto"),
            dict(max_cents=2),
        ):
            with self.assertRaises(ValueError):
                self.propose(**flag)
        with self.assertRaises(ValueError):
            prepare(self.req, self.limits, [self.offer], (), self.body + " changed", self.pin)

    def test_gemini_explicit_route_and_no_false_success(self):
        model = "gemini-3.8-flash-high"
        agy = self.propose("gemini", "agy-job", "subscription", model, "fixed")
        cli = self.propose("gemini", "gemini", "subscription", model, "fixed")
        api = self.propose("google", "google", "api", model, "fixed")
        self.assertEqual(agy.settings["argv"][:4], ["agy-job", "--model", model, "--"])
        self.assertEqual(cli.settings["argv"][:3], ["gemini", "--model", model])
        self.assertEqual(api.settings["path"], "/v1beta/models/" + model + ":generateContent")
        self.assertNotIn("argv", api.settings)
        good = dict(response="37", denied_actions=[])
        self.assertEqual(gemini_response(agy, 0, canonical(good)), "37")
        for code, body in [
            (75, good),
            (0, dict(good, response=" ")),
            (0, dict(good, denied_actions=["write"])),
            (0, dict(response="37")),
            (0, dict(good, error={"status": 429})),
        ]:
            with self.assertRaises(ValueError):
                gemini_response(agy, code, canonical(body))
        packet = dict(
            modelVersion=model,
            usageMetadata=dict(totalTokenCount=9),
            candidates=[dict(finishReason="STOP", content=dict(parts=[dict(text="37")]))],
        )
        self.assertEqual(gemini_response(api, 200, canonical(packet)), "37")
        for delta in [
            dict(modelVersion="other"),
            dict(usageMetadata={}),
            dict(candidates=[]),
            dict(error="limit"),
        ]:
            with self.assertRaises(ValueError):
                gemini_response(api, 200, canonical(dict(packet, **delta)))
        self.assertNotEqual(cli.identity, agy.identity)

    def test_missing_actual_identity_or_missing_usage_holds_cost(self):
        packet = self.propose()
        details = dict(
            ticket=packet.ticket,
            deployment=self.offer.deployment,
            model=self.offer.model,
            effort=self.offer.effort,
            billing="subscription",
            job_id=self.req.job_id,
            snapshot=self.req.snapshot,
            usage_tokens=23,
            charged_cents=0,
        )
        obs = record(packet, packet.identity, "accepted", **details)
        self.assertEqual(obs.signal, "accepted")
        self.assertEqual(obs.cents, 0)
        self.assertEqual(
            record(packet, packet.identity, "transient", **details).signal, "transient"
        )
        for bad in (
            dict(effort=""),
            dict(usage_tokens=0),
            dict(model=""),
            dict(charged_cents=None),
            dict(billing="api"),
        ):
            self.assertEqual(
                record(packet, packet.identity, "accepted", **{**details, **bad}).signal,
                "unknown-effect",
            )
        self.assertEqual(record(packet, "f" * 64, "accepted", **details).signal, "unknown-effect")
        packet.settings["model"] = "other"
        self.assertEqual(
            record(packet, packet.identity, "accepted", **details).signal, "unknown-effect"
        )

    def test_prior_receipt_cannot_settle_a_transient_retry(self):
        p = self.propose()
        meta = dict(
            deployment=p.offer.deployment,
            model=p.offer.model,
            effort=p.offer.effort,
            billing="subscription",
            job_id=p.offer.job_id,
            snapshot=p.offer.snapshot,
            usage_tokens=12,
            charged_cents=0,
        )
        meta["ticket"] = p.ticket
        attempt = record(p, p.identity, "transient", **meta)
        second = prepare(self.req, self.limits, [p.offer], (attempt,), self.body, self.pin)
        self.assertEqual(second.settings, p.settings)
        self.assertNotEqual(second.identity, p.identity)
        self.assertEqual(record(second, p.identity, "accepted", **meta).signal, "unknown-effect")
        self.assertEqual(
            record(second, second.identity, "accepted", **meta).signal, "unknown-effect"
        )
        meta["ticket"] = second.ticket
        self.assertEqual(record(second, second.identity, "accepted", **meta).signal, "accepted")
        self.assertEqual(attempt.ticket, p.ticket)
        self.assertEqual(attempt.usage_tokens, 12)
