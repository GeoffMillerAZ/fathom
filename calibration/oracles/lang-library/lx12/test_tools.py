"""Mutation controls for the LX-12 nested and row comparison."""

from copy import deepcopy
from unittest import TestCase, main

from tools import assess, predict


class ToolComparison(TestCase):
    def setUp(self):
        ref = dict(edge="resource", to="a.yaml", strategy="repo-path", to_key="", line=3)
        self.before = dict(dialect="kustomize", symbols=[dict(name="a.yaml", key="a.yaml")],
                           references=[ref, ref.copy()])
        self.after = deepcopy(self.before)
        self.rows = [dict(row="reference", i=i, to_i=None, **ref) for i in range(2)]
        self.rows.extend(dict(row="site", reference_i=i, i=i, line=3) for i in range(2))
        self.updated = deepcopy(self.rows)
        for record in self.updated[:2] + self.after["references"]:
            record["to_key_reason"] = "strategy-target"
        self.assertEqual(self.compare()["strategy-target"], 2)

    def compare(self):
        return assess(self.before, self.after, self.rows, self.updated)

    def test_suffix_and_exact(self):
        symbols = [dict(name="job", key="job")]
        ref = dict(to="job", strategy="")
        self.assertEqual(predict(symbols, ref), ("", 0))
        self.assertEqual(predict(symbols + symbols, ref), ("ambiguous-file-match", None))
        self.assertEqual(predict([], ref), ("no-file-match", None))

    def test_external_image_with_matching_symbol(self):
        ref = dict(edge="docker.base_image", strategy="", to="alpine")
        self.assertEqual(predict([dict(key="Dockerfile.alpine", name="alpine")], ref),
                         ("external-image", None))
        self.assertEqual(predict([], ref), ("external-image", None))

    def test_ambiguous_resource_and_output(self):
        ref = dict(edge="ref", strategy="", to="Bucket")
        name = dict(name="Bucket", key="tiny.Bucket")
        self.assertEqual(predict([{**name, "kind": "CFNResource"}, {**name, "kind": "CFNOutput"}], ref),
                         ("ambiguous-file-match", None))

    def test_ground_must_follow_strategy(self):
        self.after["references"][0]["to_key_reason"] = "no-file-match"
        self.updated[0]["to_key_reason"] = "no-file-match"
        with self.assertRaises(ValueError):
            self.compare()

    def test_omissions_and_mutations(self):
        original = self.updated
        for index, key, value in [(1, "to_i", 0), (2, "line", None), (1, "to", "other"),
                                  (1, "strategy", ""), (3, "reference_i", 0)]:
            self.updated = deepcopy(original)
            self.updated[index][key] = value
            with self.assertRaises(ValueError):
                self.compare()
        for index in range(4):
            self.updated = original[:index] + original[index + 1:]
            with self.assertRaises(ValueError):
                self.compare()


if __name__ == "__main__":
    main()
