"""LX-12 controls for literal CloudFormation source misses."""

from collections import Counter
from pathlib import Path
import tempfile
import unittest

from cfnlint.decode import decode

from unbound import compare, missing_sites


class UnboundTest(unittest.TestCase):
    def test_compare_is_an_occurrence_multiset(self):
        site = {"from": "u.App", "edge": "ref", "line": 3, "reason": "not-declared-in-source", "raw": ""}
        expected = Counter({("App", "ref", 3): 2})
        result = {"symbols": [{"name": "App", "key": "u.App", "kind": "CFNResource"}],
                  "unresolved": [site, site]}
        self.assertEqual(compare(expected, result), (2, 0, 0))
        extra = {**site, "edge": "unrelated"}
        self.assertEqual(compare(expected, {**result, "unresolved": [site, site, extra]}), (2, 0, 1))
        for rows in ([site], [site] * 3, [site, {**site, "line": 0}], [site, {**site, "from": "u.Other"}],
                     [site, {**site, "reason": "remote"}], [site, {**site, "raw": "undisclosed"}]):
            self.assertNotEqual(compare(expected, {**result, "unresolved": rows}), (2, 0, 0))

    def test_inferred_short_form_strings_use_the_tag_mark(self):
        source = """Resources:
  Job:
    Type: AWS::S3::Bucket
    Properties:
      Name:
        !Ref Missing
      Arn: !GetAtt Other.Arn
      Choice:
        Fn::If:
          - Missing
          - good
          - bad
      Another:
        Ref: Missing
"""
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp) / "sample.yaml"
            path.write_text(source)
            template, errors = decode(str(path))
            self.assertFalse(errors)
            self.assertEqual(missing_sites(template, Counter()),
                             Counter({("Job", "ref", 6): 1, ("Job", "getatt", 7): 1,
                                      ("Job", "condition", 10): 1, ("Job", "ref", 14): 1}))

    def test_plain_yaml_names_are_not_implicitly_typed_as_in_go(self):
        source = """Resources:
  Job:
    Type: AWS::S3::Bucket
    Properties:
      Numbers: [{Ref: 012}, {Ref: 0b10}, {Ref: 0xAB}, {Ref: 9999999999999999999999999}, {Fn::GetAtt: true}]
      Names: [{Ref: 009}, {Ref: 1e3}, {Ref: 0o10}, {Ref: 0B01}, {Ref: 0X0}]
"""
        with tempfile.TemporaryDirectory() as temp:
            path = Path(temp) / "sample.yaml"
            path.write_text(source)
            template, errors = decode(str(path))
            self.assertFalse(errors)
            self.assertEqual(missing_sites(template, Counter()), Counter({("Job", "ref", 6): 5}))

    def test_no_credit_for_unknown_location(self):
        result = {"symbols": [{"name": "App", "key": "u.App", "kind": "CFNResource"}],
                  "unresolved": [{"from": "u.App", "edge": "ref", "line": 0,
                                  "reason": "not-declared-in-source", "raw": ""}]}
        self.assertEqual(compare(Counter({("App", "ref", 0): 1}), result), (0, 1, 1))

    def test_each_relation_uses_its_own_namespace(self):
        template = {"Resources": {"Job": {"Type": "AWS::S3::Bucket", "DependsOn": ["Flag", "Flag"],
                    "Properties": [{"Ref": "Flag"}, {"Ref": "Param"}, {"Ref": "AWS::Region"},
                                   {"Fn::GetAtt": ["Param", "Arn"]}, {"Fn::If": ["Flag", 0, 1]}]}},
                    "Conditions": {"Flag": {}}, "Parameters": {"Param": {}}}
        counts = Counter()
        expected = missing_sites(template, counts)
        # No marks in plain dicts: the comparison must refuse line zero.
        self.assertEqual(expected, Counter({("Job", "depends_on", 0): 2,
                                            ("Job", "getatt", 0): 1, ("Job", "ref", 0): 1}))
        self.assertEqual(counts["pseudo"], 1)
        self.assertEqual(counts["bound"], 2)


if __name__ == "__main__":
    unittest.main()
