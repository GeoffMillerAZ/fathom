import importlib.util
from collections import Counter
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("compare_g3", Path(__file__).with_name("compare-g3.py"))
g3 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(g3)


class IdentityTest(unittest.TestCase):
    def setUp(self):
        self.owner = {"apiVersion": "apps/v1", "kind": "Deployment", "namespace": "n", "name": "app"}
        self.node = {"Kind": "Deployment", "Namespace": "n", "APIVersion": "apps/v1",
                     "Name": "app", "Line": 1, "Fields": {"apiVersion": 1, "kind": 2,
                     "metadata.name": 4, "metadata.namespace": 5}}
        key = "demo.Deployment/n/app"
        self.symbol = {"name": "Deployment/n/app", "kind": "K8sWorkload", "key": key, "line": 1}
        self.facts = [{"entity": key, "key": "k8s.object." + k, "value": v, "line": n}
                      for k, v, n in [("group", "apps", 1), ("version", "v1", 1), ("kind", "Deployment", 2),
                                      ("namespace", "n", 5), ("name", "app", 4)]]

    def test_identity_is_one_occurrence_with_its_own_written_field_lines(self):
        for facts in [self.facts, self.facts[1:], self.facts + self.facts[:1],
                      [{**self.facts[0], "value": "other"}, *self.facts[1:]],
                      [{**self.facts[0], "line": 2}, *self.facts[1:]],
                      [{**self.facts[0], "entity": "other"}, *self.facts[1:]]]:
            with self.subTest(facts=facts):
                result = {"dialect": "kubernetes", "symbols": [self.symbol], "facts": facts}
                counts = g3.identity_counts("demo.yaml", result, [self.owner], [self.node], False)
                self.assertEqual(counts["identity-exact"], int(facts == self.facts))
                self.assertEqual(counts["identity-missing"], int(facts != self.facts))
        result = {"dialect": "kubernetes", "symbols": [self.symbol, self.symbol], "facts": self.facts}
        counts = g3.identity_counts("demo.yaml", result, [self.owner], [self.node], False)
        self.assertEqual(counts["identity-exact"], 1)
        self.assertEqual(counts["identity-extra"], 1)

    def test_core_group_is_explicit_but_namespace_is_never_synthesized(self):
        owner = {"apiVersion": "v1", "kind": "Pod", "name": "app"}
        node = {**self.node, "Kind": "Pod", "Namespace": "", "APIVersion": "v1"}
        symbol = {**self.symbol, "key": "demo.Pod/app", "name": "Pod/app"}
        facts = [{**f, "entity": symbol["key"]} for f in self.facts if f["key"] != "k8s.object.namespace"]
        facts[0]["value"] = ""
        facts[2]["value"] = "Pod"
        extra = {**self.facts[3], "value": "default", "entity": symbol["key"]}
        for rows in [facts, facts[1:], facts + [extra]]:
            result = {"dialect": "kubernetes", "symbols": [symbol], "facts": rows}
            counts = g3.identity_counts("demo.yaml", result, [owner], [node], False)
            self.assertEqual(counts["identity-exact"], int(rows == facts))

    def test_identity_inventory_cannot_lose_or_double_count_an_object(self):
        complete = Counter({"identity-native": 3, "identity-exact": 1, "identity-disclosed": 1,
                            "identity-outside-dispatch": 1, "identity-native-refused": 1})
        g3.check_identities(complete, 3)
        for counts, size in [(complete, 4), (complete + Counter({"identity-missing": 1}), 3)]:
            with self.assertRaises(RuntimeError):
                g3.check_identities(counts, size)

    def test_refusal_and_other_dispatch_never_prove_a_workload(self):
        result = {"dialect": "kubernetes", "symbols": [self.symbol], "facts": self.facts}
        counts = g3.identity_counts("demo.yaml", result, [], [self.node], True)
        self.assertEqual(counts["identity-native-refused"], 1)
        self.assertEqual(counts["identity-exact"], 0)
        other = {**result, "dialect": "other"}
        counts = g3.identity_counts("demo.yaml", other, [self.owner], [self.node], False)
        self.assertEqual(counts["identity-outside-dispatch"], 1)
        self.assertEqual(counts["identity-exact"], 0)

    def test_a_templated_owner_requires_the_document_disclosure(self):
        owner = {**self.owner, "name": "app-{{id}}"}
        node = {**self.node, "Name": owner["name"]}
        for incomplete, line in [(True, 1), (False, 1), (True, 2)]:
            result = {"dialect": "kubernetes", "incomplete": incomplete, "symbols": [], "facts": [],
                      "notes": [f"incomplete: templated document at line {line}"]}
            counts = g3.identity_counts("demo.yaml", result, [owner], [node], False)
            self.assertEqual(counts["identity-disclosed"], int(incomplete and line == 1))
            self.assertEqual(counts["identity-missing"], int(not incomplete or line != 1))


class RangeTest(unittest.TestCase):
    def test_repeated_start_does_not_reuse_a_mark_or_mix_kinds(self):
        native = {"documents": [[1, 20]], "items": [[3, 10], [3, 12]], "containers": [[6, 8]]}
        symbols = [
            {"kind": "K8sWorkload", "line": 1, "end_line": 20},
            {"kind": "K8sWorkload", "line": 3, "end_line": 12},
            {"kind": "K8sWorkload", "line": 3, "end_line": 12},
            {"kind": "K8sWorkload", "line": 6, "end_line": 8},
            {"kind": "K8sContainer", "line": 6, "end_line": 8},
            {"kind": "K8sContainer", "line": 6, "end_line": 0},
        ]
        counts = g3.range_counts(symbols, native)
        self.assertEqual(counts["K8sWorkload-range-exact"], 2)
        self.assertEqual(counts["K8sWorkload-range-disagreed"], 2)
        self.assertEqual(counts["K8sContainer-range-exact"], 1)
        self.assertEqual(counts["K8sContainer-range-disagreed"], 1)

    def test_native_refusal_never_earns_range_credit(self):
        counts = g3.range_counts([{"kind": "K8sWorkload", "line": 1, "end_line": 20}], {"error": "syntax"})
        self.assertEqual(counts, Counter({"K8sWorkload-range-ungraded": 1}))

    def test_file_inventory_requires_exact_path_multiset(self):
        for rows in ([], [{"path": "b"}], [{"path": "a"}, {"path": "a"}]):
            with self.subTest(rows=rows), self.assertRaises(RuntimeError):
                g3.check_paths(["a"], rows)


if __name__ == "__main__":
    unittest.main()
