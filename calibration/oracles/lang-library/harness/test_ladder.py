"""Simulate ladder transitions with offline host observations and held-out evidence.

Every identifier, score and charge in these trials is a fixture. No command
is run. The two hosts deliberately use different model and effort pairs.
"""

import unittest
from dataclasses import replace

from eligibility import Host, MeasuredMode, PolicyRow, Quality
from route import Deployment, Limits, Request
from snapshot import digest
from transport import propose_packet, record


class LadderTest(unittest.TestCase):
    def exercise(self, provider, adapter, billing, rows):
        d = Deployment("fixture", provider, adapter, billing, "fixture", "fixture-build")
        policy = digest(b"fixture-policy")
        paid = billing == "api"
        limits = Limits(30, 60, "deep", "xhigh", 4, 5, 4 if paid else 0)
        r = Request(d, "discovery", "locate", "case", "e" * 40, policy, "worker")
        h = Host(
            d,
            policy,
            20,
            50,
            billing,
            True,
            True,
            True,
            False,
            False,
            None if paid else 42,
            tuple(MeasuredMode(m, e, e, billing, ("read",), 1 if paid else 0) for _, m, e in rows),
            tuple(PolicyRow("worker", m, e, t, True) for t, m, e in rows),
        )
        q = tuple(
            Quality(
                d,
                policy,
                r.profile,
                r.job,
                r.role,
                m,
                e,
                19,
                55,
                6,
                6,
                2,
                2,
                0,
                rank + 1,
                digest(m.encode()),
                True,
            )
            for rank, (_, m, e) in enumerate(rows)
        )
        payload = "Read one numbered line of the public example."

        def pick(history=(), *, req=r, host=h, quality=q, bound=limits):
            return propose_packet(
                req, bound, host, quality, history, payload, digest(payload.encode())
            )

        def result(packet, signal):
            mode = packet.offer
            return record(
                packet,
                packet.identity,
                signal,
                ticket=packet.ticket,
                deployment=d,
                model=mode.model,
                effort=mode.effort,
                billing=billing,
                job_id=r.job_id,
                snapshot=r.snapshot,
                usage_tokens=9,
                charged_cents=int(paid),
            )

        history = []
        for pos, signal in zip(
            (0, 0, 1, 2), ("transient", "transient", "failed-gate", "accepted"), strict=True
        ):
            choice = pick(tuple(history))
            self.assertEqual(
                (choice.offer.tier, choice.offer.model, choice.offer.effort), rows[pos]
            )
            self.assertFalse(choice.executed)
            self.assertTrue(choice.intact())
            self.assertNotIn(choice.ticket, [a.ticket for a in history])
            history.append(result(choice, signal))
        self.assertEqual(sum(r.usage_tokens for r in history), 36)
        self.assertEqual(sum(r.cents for r in history), 4 * int(paid))
        with self.assertRaises(ValueError):
            pick(history)
        first = pick()
        for stop in ("quota", "cancelled", "offline", "denied"):
            with self.assertRaises(ValueError):
                pick((result(first, stop),))
        for promote in ("ambiguous", "disagree", "failed-gate"):
            event = result(first, promote)
            self.assertEqual(pick((event,)).offer.tier, "standard")
            with self.assertRaises(ValueError):
                pick((event,), bound=replace(limits, max_tier="fast"))
        self.assertEqual(pick(req=replace(r, override=rows[2][1:])).offer.tier, "deep")
        with self.assertRaises(ValueError):
            pick(req=replace(r, override=rows[2][1:]), bound=replace(limits, max_effort="medium"))
        with self.assertRaises(ValueError):
            pick(quality=q + tuple(replace(c, seen=29, regressions=1) for c in q))
        with self.assertRaises(ValueError):
            pick(host=replace(h, conflicting_auth=True))
        with self.assertRaises(ValueError):
            pick(host=replace(h, authorized=False))
        if paid:
            with self.assertRaises(ValueError):
                pick((result(first, "transient"),), bound=replace(limits, api_cents=1))

    def test_packet_ladders(self):
        codex = (
            ("fast", "gpt-6-luna", "low"),
            ("standard", "gpt-6.1-terra", "medium"),
            ("deep", "gpt-6.3-astra", "xhigh"),
        )
        claude = (
            ("fast", "claude-haiku-5-5", "low"),
            ("standard", "claude-sonnet-5-6", "medium"),
            ("deep", "claude-fixture-5-6", "high"),
        )
        for route in (
            ("codex", "native", "subscription", codex),
            ("codex", "codexcli", "subscription", codex),
            ("claude", "claudecli", "subscription", claude),
            ("openai", "openai", "api", codex),
            ("anthropic", "anthropic", "api", claude),
        ):
            with self.subTest(provider=route[1]):
                self.exercise(*route)
