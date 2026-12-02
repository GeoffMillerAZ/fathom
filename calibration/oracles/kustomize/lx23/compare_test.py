from pathlib import Path
import subprocess
import tempfile
import unittest

from compare import exact_records, read_pinned_pair


class ExactRecordsTest(unittest.TestCase):
    def test_same_count_mutations_change_exact_records(self):
        truth = {
            "ScalarResourceSpans": [
                {"Field": "resources", "Index": 0, "Name": "../base", "Line": 5},
                {"Field": "resources", "Index": 1, "Name": "https://example.invalid/remote", "Line": 6},
            ],
            "Transforms": {"namePrefix": "preview-"},
            "PatchSelectors": [{"Prefix": "kustomize.patches.0.target", "Fields": {"name": "demo"}}],
        }
        result = {
            "facts": [
                {"key": "kustomize.resources.0.path", "value": "../base", "line": 5},
                {"key": "kustomize.transform.namePrefix", "value": "preview-", "line": 9},
                {"key": "kustomize.patches.0.target.name", "value": "demo", "line": 11},
            ],
            "unresolved": [{"edge": "kustomize.resources.1", "line": 6, "reason": "remote"}],
        }
        for kind, expected, actual in exact_records(truth, result):
            self.assertEqual(expected, actual, kind)

        result["facts"][0]["key"] = "kustomize.components.0.path"
        result["facts"][1]["value"] = "production-"
        result["facts"][2]["value"] = "other"
        result["unresolved"][0]["line"] = 7
        for kind, expected, actual in exact_records(truth, result):
            self.assertEqual(expected.total(), actual.total(), kind)
            self.assertNotEqual(expected, actual, kind)

    def test_duplicate_path_is_extra(self):
        truth = {
            "ScalarResourceSpans": [
                {"Field": "resources", "Index": 0, "Name": "../base", "Line": 5},
            ],
            "Transforms": {},
            "PatchSelectors": [],
        }
        path = {"key": "kustomize.resources.0.path", "value": "../base", "line": 5}
        result = {"facts": [path, path], "unresolved": []}
        kind, expected, actual = next(row for row in exact_records(truth, result) if row[0] == "path-record")
        self.assertEqual(kind, "path-record")
        self.assertEqual((actual - expected).total(), 1)

    def test_changed_working_bytes_rejected_before_running_either_tool(self):
        with tempfile.TemporaryDirectory(prefix="lx23-blob-test-") as directory:
            checkout = Path(directory)
            subprocess.run(["git", "init", "-q", checkout], check=True)
            resource = checkout / "kustomization.yaml"
            resource.write_text("resources: [original.yaml]\n")
            blob = subprocess.check_output(
                ["git", "-C", checkout, "hash-object", "-w", resource], text=True
            ).strip()
            resource.write_text("resources: [changed.yaml]\n")
            tool = checkout / "unexpected-command"
            with self.assertRaisesRegex(RuntimeError, "input bytes differ from pinned subject"):
                read_pinned_pair(checkout, checkout, [(resource.name, blob)], tool, tool)


if __name__ == "__main__":
    unittest.main()
