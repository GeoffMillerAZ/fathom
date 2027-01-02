import unittest

from priority import calibration, prioritize


class TestPriority(unittest.TestCase):
    def setUp(self):
        self.rows = [
            dict(key="fact/app/unit", state="partial", band="A"),
            dict(key="fact/app/span", state="unknown", band="A"),
            dict(key="fact/app/read", state="proven", band="A"),
            dict(key="view/app/at", state="unknown", needs=["span", "read"], delivery="shipped"),
            dict(key="view/app/later", state="blocked", needs=["span"], delivery="planned"),
            dict(key="fact/service/unit", state="unknown", band="B"),
            dict(key="fact/other/read", state="blocked", band="C"),
            dict(key="fact/other/span", state="ceiling", band="C"),
            dict(key="fact/new/span", state="unknown", band=None),
        ]
        self.work = {
            k: {"class": "reader", "exemplars": []}
            for k in ("fact/app/unit", "fact/app/span", "fact/service/unit")
        }

    def test_no_promotion_or_cost_guess(self):
        rows = prioritize(self.rows, self.work, {})
        self.assertEqual(
            [r["key"] for r in rows], ["fact/app/unit", "fact/app/span", "fact/service/unit"]
        )
        self.assertEqual(rows[1]["views_waiting_on_this_fact"], 1)
        self.assertEqual(rows[0]["other_open_dialects"], 1)
        self.assertIsNone(rows[0]["median_seconds"])
        self.assertEqual(rows, prioritize(list(reversed(self.rows)), self.work, {}))

    def test_only_matching_measurements_and_stable_keys(self):
        costs = {"reader/unit": [11, 10, 27], "reader/span": [3], "review/span": [500]}
        rows = prioritize(self.rows, self.work, costs)
        self.assertEqual(rows[0]["median_seconds"], 11)
        self.assertIsNone(rows[1]["median_seconds"])
        for key in [
            "fact/other/read",
            "fact/new/span",
            "fact/app/read",
            "fact/other/span",
            "bad/key",
        ]:
            with self.assertRaises(ValueError):
                prioritize(
                    self.rows, {**self.work, key: {"class": "reader", "exemplars": []}}, costs
                )
        with self.assertRaises(ValueError):
            prioritize(self.rows, self.work, {"reader/unit": [1, -1, 3]})

    def test_strata_cannot_be_filled_with_replays_or_other_bands(self):
        ranked = prioritize(self.rows, self.work, {})
        with self.assertRaises(ValueError):
            calibration(ranked)
        cases = []
        for kind in ["reader", "resolver", "replay"]:
            for band in ["C", "A", "B"]:
                for i in range(6):
                    cases.append(dict(key=f"fact/{band}{i}/{kind}", band=band, kind=kind))
        selected = calibration(cases)
        self.assertEqual(len({r["key"] for r in selected}), 10)
        for kind, n in [("replay", 5), ("reader", 4), ("resolver", 1)]:
            self.assertEqual(sum(r["kind"] == kind for r in selected), n)
        self.assertEqual({r["band"] for r in selected}, {"A", "B"})
