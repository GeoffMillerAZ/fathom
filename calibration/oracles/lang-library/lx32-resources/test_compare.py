"""Negative controls for the frozen resource census instrument."""
from collections import Counter
import copy
from subprocess import CompletedProcess
import unittest

import compare


class ResourceCensusTests(unittest.TestCase):
    def test_all_refusals_cannot_pass(self):
        subjects = [
            {"pin": pin, "counts": {"files": files, "native_rejected_refused": files}}
            for pin, (files, _, _) in compare.subject_populations.items()
        ]
        with self.assertRaisesRegex(RuntimeError, "fixed resource census population"):
            compare.check_population(Counter(files=527, native_rejected_refused=527), subjects, {})

    def test_authored_occurrence_cannot_be_reused(self):
        source, _ = compare.authored_occurrences(b"apiVersion: v1\nkind: Pod\nmetadata: {name: pod}\n")
        self.assertIsNotNone(compare.take_occurrence(source, (1, 1)))
        self.assertIsNone(compare.take_occurrence(source, (1, 1)))

    def test_partial_results_still_check_value_withholding(self):
        location = {
            "file": "secret.yaml", "start_line": 7, "start_col": 3, "end_line": 7, "end_col": 25,
        }
        bare = {
            "path": "secret.yaml", "error": "",
            "result": {
                "evidence": {"read": [], "unread": ["secret.yaml"], "unknowns": []},
                "resources": [{"attrs": [{"path": "data.config", "span": location}]}],
            },
        }
        values = copy.deepcopy(bare)
        values["result"]["resources"][0]["attrs"][0]["value"] = "payload-canary"
        with self.assertRaisesRegex(ValueError, "withheld payload value"):
            compare.check_outputs("secret.yaml", bare, values)

    def test_refusal_requires_no_reader_for_the_same_input(self):
        suffix = ("it is not Terraform or OpenTofu (.tf, .tofu, .tf.json), "
                  "CloudFormation (a YAML or JSON template) or Pulumi.yaml")
        file = "outside.yaml"
        bare = {"path": file, "error": f"iac: no reader for {file}: {suffix}", "result": None}
        compare.check_outputs(file, bare, copy.deepcopy(bare))
        for error in ("read-deadline: read passed its deadline",
                      f"iac: no reader for replaced.yaml: {suffix}",
                      f"iac: no reader for {file}: unclassified operational failure"):
            row = {**bare, "error": error}
            with self.subTest(error=error), self.assertRaisesRegex(ValueError, "documented no-reader"):
                compare.check_outputs(file, row, copy.deepcopy(row))

    def test_native_refusal_needs_pinned_outcome(self):
        file = "1/databases/cassandra/image/files/cassandra.yaml"
        for status, stdout, stderr in ((-9, b"", b""), (1, b"", b"binary failed"),
                                       (0, b"{}", b""), (1, b"{}", b"")):
            run = CompletedProcess([], status, stdout, stderr)
            with self.subTest(status=status, stdout=stdout), self.assertRaisesRegex(ValueError, "unexpected native outcome"):
                compare.native_refusal(file, run)
        self.assertFalse(compare.native_refusal("0/accepted.yaml", CompletedProcess([], 0, b"{}", b"")))
        with self.assertRaisesRegex(ValueError, "unexpected native outcome"):
            compare.native_refusal("0/accepted.yaml", CompletedProcess([], -9, b"", b""))

    def test_typed_drop_requires_exact_source_span(self):
        source = b"apiVersion: v1\nkind: Pod\nmetadata: {name: 'pod-{{cell}}'}\n"
        _, dropped = compare.authored_occurrences(source)
        result = {"dropped": [{"name": "document[1]"}], "evidence": {"unknowns": []}}
        with self.assertRaisesRegex(ValueError, "lacks authored span"):
            compare.check_drops("pod.yaml", result, dropped)
        result["dropped"] = []
        with self.assertRaisesRegex(ValueError, "typed drop coverage"):
            compare.check_drops("pod.yaml", result, dropped)


if __name__ == "__main__":
    unittest.main()
