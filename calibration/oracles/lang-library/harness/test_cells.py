"""Cross-check the smaller cell-next inventory against the public matrix."""

import copy
import unittest

from cells import audit_raw, band_input, open_cells


class CellJoinTest(unittest.TestCase):
    def setUp(self):
        self.bands = {
            "bands": [{"id": "A", "dialects": ["app", "other", "refused", "absent"]}],
            "profiles": [{"name": "full", "facts": ["span"], "untracked": ["roles"]}],
        }
        self.matrix = {
            "facts": ["span"],
            "dialects": [
                {
                    "id": "app",
                    "readable": True,
                    "capabilities": [{"name": "span", "state": "partial"}],
                },
                {
                    "id": "other",
                    "readable": True,
                    "capabilities": [{"name": "span", "state": "proven"}],
                },
                {
                    "id": "refused",
                    "readable": False,
                    "capabilities": [{"name": "span", "state": "unmeasured"}],
                },
                {
                    "id": "new",
                    "readable": True,
                    "capabilities": [{"name": "span", "state": "unmeasured"}],
                },
            ],
        }
        self.raw = {"facts": ["span"], "dialects": {"app": [{"name": "span", "state": "partial"}]}}
        self.lines = [
            "unknown\tA\t*\troles\tthe matrix does not track this fact",
            "unknown\tA\tabsent\t*\tno capability row in the matrix",
            "unknown\tA\trefused\t*\tno capability row in the matrix",
            "replay\tA\tapp\tspan\tpartial\tnon-executable\tother",
        ]

    def test_only_banded_readable_rows_feed_grader(self):
        projected = band_input(self.matrix, self.bands)
        self.assertEqual(sorted(projected["dialects"]), ["app", "other"])
        self.assertEqual(projected["facts"], ["span"])
        self.assertEqual(audit_raw(self.raw, self.matrix)["implicit_readers"], ["new", "other"])

    def test_disagreement_cannot_be_overridden_by_expansion(self):
        for name, state in [("app", "unmeasured"), ("gone", "partial")]:
            raw = copy.deepcopy(self.raw)
            raw["dialects"][name] = [{"name": "span", "state": state}]
            with self.assertRaises(ValueError):
                audit_raw(raw, self.matrix)

    def test_legacy_start_rung_is_not_a_route(self):
        jobs, gaps = open_cells(self.lines, self.matrix, self.bands)
        self.assertEqual(jobs, {"fact/app/span": {"class": "replay", "exemplars": ["other"]}})
        self.assertEqual(sorted(gaps), ["A/*/roles", "A/absent/*", "A/refused/*"])

    def test_loss_and_false_exemplars_refused(self):
        for lines in (
            self.lines[:-1],
            self.lines[1:],
            self.lines + [self.lines[-1]],
            self.lines + ["not a cell"],
            self.lines[:-1] + [self.lines[-1].replace("other", "refused")],
            self.lines[:-1] + [self.lines[-1].replace("partial", "unmeasured")],
            self.lines[:-1] + [self.lines[-1].replace("replay", "reader")],
        ):
            with self.assertRaises(ValueError):
                open_cells(lines, self.matrix, self.bands)

    def test_replay_rejects_empty_candidates_even_if_output_digest_matches(self):
        from cells import replay_candidates

        jobs, gaps = open_cells(self.lines, self.matrix, self.bands)
        replay_candidates({"candidates": jobs, "gaps": gaps}, self.matrix, self.bands)
        for changed in (
            {"candidates": {}, "gaps": gaps},
            {"candidates": jobs, "gaps": {}},
            {"candidates": {"fact/app/span": {"class": "reader", "exemplars": []}}, "gaps": gaps},
        ):
            with self.assertRaises(ValueError):
                replay_candidates(changed, self.matrix, self.bands)
