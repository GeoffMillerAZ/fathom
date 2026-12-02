import importlib.util
from collections import Counter
import json
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location("compare_graph", Path(__file__).with_name("compare-graph.py"))
graph = importlib.util.module_from_spec(spec)
spec.loader.exec_module(graph)


class PublicLinkAuditTest(unittest.TestCase):
    def test_fanout_counts_each_native_agreeing_endpoint(self):
        origin = {"path": "service.yaml", "key": "service.Service/default/web"}
        links = [
            {"edge": "selects", "status": "linked", "from": origin, "line": 4,
             "to": {"path": f"pod{i}.yaml", "key": f"pod{i}.Pod/default/web{i}"}}
            for i in range(3)
        ]
        key = (origin["path"], origin["key"], "selects", 4)
        expected = {key: Counter({((f"pod{i}.yaml", f"pod{i}.Pod/default/web{i}"), ""): 1 for i in range(2)})}
        response = json.dumps({"links": links}).encode()
        counts = graph.score_link_rows(response, enumerate(links), expected, {key}, {(1, "pod2.yaml")}, 1)
        self.assertEqual(counts["emitted"], 3)
        self.assertEqual(counts["public_resolved"], 2)
        self.assertEqual(counts["public_ungraded"], 1)
        with self.assertRaisesRegex(RuntimeError, "every emitted link site"):
            graph.score_link_rows(response, enumerate(links[1:]), expected, {key}, {(1, "pod2.yaml")}, 1)

    def test_omitted_unknown_family_fails(self):
        links = [
            {"edge": "selects", "status": "linked"},
            {"edge": "selects", "status": "linked"},
            {"edge": "role-ref", "status": "unknown", "reason": "needs-render"},
            {"edge": "role-ref", "status": "unknown", "reason": "target-not-in-tree"},
        ]
        ledger = {
            0: ("resolved", ""),
            1: ("ungraded", "native-refused-target"),
            2: ("unknown", "needs-render"),
            3: ("unknown", "target-not-in-tree"),
        }
        counts = graph.audit_link_rows(links, ledger)
        self.assertEqual(counts["emitted"], 4)
        self.assertEqual(counts["public_resolved"], 1)
        self.assertEqual(counts["public_ungraded:native-refused-target"], 1)
        self.assertEqual(counts["public_unknown:role-ref:needs-render"], 1)
        self.assertEqual(counts["public_unknown:role-ref:target-not-in-tree"], 1)
        with self.assertRaisesRegex(RuntimeError, "every emitted link site"):
            graph.audit_link_rows(links, {0: ledger[0], 1: ledger[1]})


if __name__ == "__main__":
    unittest.main()
