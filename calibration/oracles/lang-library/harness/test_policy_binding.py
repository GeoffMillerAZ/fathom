"""Mixups between observed modes, test controls and host policy must hold the route."""

import unittest

from binding import intersect


class BindingTest(unittest.TestCase):
    def setUp(self):
        self.id = "a" * 64
        self.official = {"gpt-6.1-terra": ("medium", "high")}
        self.identities = dict(profile="b" * 64, policy=self.id, agent_hooks="c" * 64)
        self.row = dict(
            host="codex",
            source="cli-cache",
            model="gpt-6.1-terra",
            effort="medium",
            tier="standard",
        )
        self.control = dict(self.row, source="control", role="critic", tier="deep", effort="high")

    def bound(self, *rows, names=None, sources=None):
        return intersect(
            dict(evidence="policy only", sources=sources or self.identities, rows=rows),
            self.identities,
            self.official if names is None else names,
        )

    def test_no_credit_from_a_cache_only_row_or_synthetic_control(self):
        self.assertEqual(self.bound(self.control), ())
        self.assertEqual(self.bound(self.row, names={}), ())
        self.assertEqual(self.bound(self.row, names={"gpt-6.1-terra": ("high",)}), ())
        self.assertEqual(self.bound(dict(self.row, tier=None)), ())
        rows = self.bound(self.control, self.row)
        self.assertEqual(len(rows), 1)
        self.assertEqual((rows[0].role, rows[0].tier), ("worker", "standard"))

    def test_pins_duplicate_and_profile_drift(self):
        for identity in self.identities:
            with self.assertRaises(ValueError):
                self.bound(self.row, sources={**self.identities, identity: "d" * 64})
        with self.assertRaises(ValueError):
            self.bound(self.row, dict(self.row, tier=None))
        with self.assertRaises(ValueError):
            self.bound(dict(self.row, role="critic"))
