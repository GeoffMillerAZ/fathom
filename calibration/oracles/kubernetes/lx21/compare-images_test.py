"""Negative controls for public inventory agreement, separate from image facts."""

from collections import Counter
import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("images", Path(__file__).with_name("compare-images.py"))
images = importlib.util.module_from_spec(spec)
spec.loader.exec_module(images)


class InventoryTest(unittest.TestCase):
    def setUp(self):
        self.path = "dir/worker.yaml"
        self.source = dict(path=self.path, entity="worker.Pod/test", fact="image.pin_class", line=9)
        self.entry = dict(kind="image", reference="demo:latest", pin_class="tag", value_class="literal",
                          repository="demo", source=self.source)
        self.report = dict(schema="inventory", schema_version=1, files_read=1, skipped=[], inputs=[self.entry])
        self.product = [{"path": self.path, "result": {"dialect": "kubernetes", "skipped": False}}]
        self.want = {self.path: Counter({("worker.Pod/test", "image.pin_class", 9, "demo:latest",
                                         "", "demo", "tag", "literal"): 1})}

    def grade(self, **overrides):
        args = dict(files=[self.path], product=self.product, report=self.report, expected=self.want,
                    refused=set(), ungraded=set())
        return images.grade_inventory(**{**args, **overrides})[0]

    def test_equality_includes_multiplicity_location_and_pin(self):
        self.assertEqual(self.grade()["inputs-matched-files"], 1)
        for edit in ({"pin_class": "digest"}, {"value_class": "expression"}, {"reference": "demo"},
                     {"registry": "foreign"}, {"repository": "other"}, {"kind": "package"},
                     *({"source": {**self.source, k: v}} for k, v in
                       [("line", 8), ("entity", "worker.Pod/other"), ("fact", "image.tag")])):
            with self.subTest(edit=edit):
                report = {**self.report, "inputs": [{**self.entry, **edit}]}
                self.assertEqual(self.grade(report=report)["inputs-matched-files"], 0)
        for rows in ([], [self.entry] * 2):
            self.assertEqual(self.grade(report={**self.report, "inputs": rows})["inputs-matched-files"], 0)
        self.assertEqual(self.grade(expected={})["inputs-extra"], 1)

    def test_no_credit_for_absent_proof(self):
        self.product[0]["result"]["dialect"] = "yaml"
        self.assertEqual(self.grade(refused={self.path})["inputs-native-rejected"], 1)
        self.assertEqual(self.grade()["inputs-outside-dispatch"], 1)
        self.product[0]["result"]["dialect"] = "kubernetes"
        self.assertEqual(self.grade(ungraded={self.path})["inputs-matched-files"], 0)
        report = {**self.report, "skipped": [{"path": self.path, "reason": "deadline"}]}
        self.assertEqual(self.grade(report=report)["inputs-matched-files"], 0)
        self.product[0]["result"]["skipped"] = True
        self.assertEqual(self.grade()["inputs-matched-files"], 0)

    def test_missing_and_unselected_files_fail_closed(self):
        for edit in ({"product": []}, {"product": self.product * 2}, {"report": {**self.report, "files_read": 0}},
                     {"report": {**self.report, "schema": "other"}}):
            with self.assertRaises(ValueError):
                self.grade(**edit)
        self.source["path"] = "elsewhere.yaml"
        with self.assertRaises(ValueError):
            self.grade()


if __name__ == "__main__":
    unittest.main()
