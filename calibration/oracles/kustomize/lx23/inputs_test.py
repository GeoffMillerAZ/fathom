from collections import Counter
import unittest

from inputs import actual_row, expected_rows


class InputAgreementTest(unittest.TestCase):
    def test_moving_tag_cannot_pass_as_digest(self):
        expected = expected_rows(
            [{"Field": "images", "Image": {"name": "app", "newTag": "latest"}, "Line": 2}],
            {"app": "untagged", "image:latest": "tag"}, "kustomization.yaml",
        )
        row = {"kind": "image", "pin_class": "tag", "reference": "", "source": {
            "path": "kustomization.yaml", "fact": "kustomize.images", "line": 2, "entity": "kustomization.app"}}
        self.assertEqual(expected, Counter([actual_row(row)]))
        for change in ({"pin_class": "digest"}, {"reference": "app:latest"},
                       {"source": dict(row["source"], line=3)}, {"source": dict(row["source"], entity="other")}):
            self.assertNotEqual(expected, Counter([actual_row(row | change)]))
        self.assertNotEqual(expected, Counter([actual_row(row)] * 2))
