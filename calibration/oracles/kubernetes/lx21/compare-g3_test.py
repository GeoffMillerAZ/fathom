import importlib.util
from collections import Counter
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("compare_g3", Path(__file__).with_name("compare-g3.py"))
g3 = importlib.util.module_from_spec(spec)
spec.loader.exec_module(g3)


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
