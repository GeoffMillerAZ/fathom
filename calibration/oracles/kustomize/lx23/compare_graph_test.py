from collections import Counter
import json
import unittest

from compare_graph import audit_link_sites, reconcile_link_sites


class LinkSiteAuditTest(unittest.TestCase):
    def test_scoring_omissions_fail_against_original_wire_response(self):
        links = [
            {"status": "linked", "edge": "resource", "strategy": "repo-path",
             "from": {"path": "kustomization.yaml"}, "to": {"path": "base.yaml"}},
            {"status": "unknown", "edge": "generator", "reason": "needs-render"},
            {"status": "unknown", "edge": "generator", "reason": "needs-render"},
            {"status": "unknown", "edge": "patch-target", "reason": "remote"},
        ]
        response = json.dumps({"links": links}).encode()
        native_roots = {"kustomization.yaml"}
        expected = Counter({("kustomization.yaml", "base.yaml"): 1})
        counts, missing, ungraded, disagreed = reconcile_link_sites(
            response, enumerate(links), native_roots, expected)
        self.assertEqual(counts["emitted"], 4)
        self.assertEqual(counts["matched"], 1)
        self.assertEqual(counts["unknown:generator:needs-render"], 2)
        self.assertFalse(missing or ungraded or disagreed)
        omissions = {
            "one row after enumeration": [(i, link) for i, link in enumerate(links) if i != 1],
            "whole edge family before enumeration": enumerate(link for link in links if link["edge"] != "generator"),
        }
        for name, score_rows in omissions.items():
            with self.subTest(name=name), self.assertRaisesRegex(RuntimeError, "every emitted link site"):
                reconcile_link_sites(response, score_rows, native_roots, expected)

    def test_unknown_reason_is_bound_to_the_emitted_row(self):
        links = [{"status": "unknown", "edge": "resource", "reason": "remote"}]
        ledger = {0: ("unknown", "resource", "unreadable")}
        with self.assertRaisesRegex(RuntimeError, "unknown link reason"):
            audit_link_sites(links, ledger)


if __name__ == "__main__":
    unittest.main()
