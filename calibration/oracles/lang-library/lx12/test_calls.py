"""Mutation controls for the LX-12 comparison of recorded code calls."""

import copy
import unittest

from calls import assess, ground


class FileKeyTest(unittest.TestCase):
    def setUp(self):
        self.symbols = [{"key": "x.k", "name": "k"}, {"key": "x.k", "name": "k"},
                        {"key": "f", "name": "f"}]
        self.ref = {"edge": "call", "to": "k", "to_key": "", "from": "f",
                    "strategy": "", "line": 4, "lines": [4, 4]}
        self.before = {"symbols": self.symbols, "references": [self.ref]}
        self.after = copy.deepcopy(self.before)
        self.after["references"][0]["to_key_reason"] = "ambiguous-file-match"
        self.rows = [{"row": "reference", "i": 0, "from_i": 2, "to_i": None,
                      **self.after["references"][0]}]
        self.rows.extend({"row": "site", "i": i, "reference_i": 0, "line": 4} for i in range(2))

    def test_positions_not_distinct_spellings(self):
        self.assertEqual(ground(self.symbols, self.ref), ("ambiguous-file-match", None))
        self.assertEqual(ground(self.symbols, {**self.ref, "to": "f"}), ("", 2))
        self.assertEqual(ground(self.symbols, {**self.ref, "to": "absent"}), ("no-file-match", None))
        self.assertEqual(ground(self.symbols, {**self.ref, "to": "x.k"}), ("ambiguous-file-match", None))
        self.assertEqual(ground(self.symbols, {**self.ref, "edge": "include"}), ("", None))

    def test_lost_duplicated_or_changed_sites_fail(self):
        counts = assess(self.before, self.after, self.rows)
        self.assertEqual(counts["ambiguous-file-match"], 2)
        for rows in (self.rows[:-1], self.rows + [self.rows[-1]], self.rows[1:]):
            with self.assertRaises(ValueError):
                assess(self.before, self.after, rows)
        for index, change in [(0, {"to_key_reason": "no-file-match"}), (0, {"to_i": 1}),
                              (0, {"from_i": 0}), (2, {"line": None}), (2, {"reference_i": 1})]:
            rows = copy.deepcopy(self.rows)
            rows[index].update(change)
            with self.assertRaises(ValueError):
                assess(self.before, self.after, rows)

    def test_mask_only_the_added_field(self):
        for change in ({"to_key_reason": ""}, {"to_key_reason": "no-file-match"},
                       {"line": 9}, {"to": "altered"}, {"lines": [4]}):
            result = copy.deepcopy(self.after)
            result["references"][0].update(change)
            with self.assertRaises(ValueError):
                assess(self.before, result, self.rows)


if __name__ == "__main__":
    unittest.main()
