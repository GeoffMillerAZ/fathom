import importlib.util
from collections import Counter
import json
from pathlib import Path
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("compare_graph", Path(__file__).with_name("compare-graph.py"))
graph = importlib.util.module_from_spec(spec)
spec.loader.exec_module(graph)


spec = importlib.util.spec_from_file_location("native", Path(__file__).with_name("native-g3.py"))
native = importlib.util.module_from_spec(spec)
spec.loader.exec_module(native)


class NamedTargetTest(unittest.TestCase):
    def test_ingress_only_names_core_service_backends(self):
        backend = {"service": {"name": "shop"}}
        obj = {"apiVersion": "networking.k8s.io/v1", "kind": "Ingress", "spec": {
            "defaultBackend": backend, "rules": [{"http": {"paths": [
                {"backend": {"resource": {"name": "asset"}}}, {"backend": backend}]}}]}}
        sites = list(native.legacy_declarations(obj))
        self.assertEqual(sites, [
            ("ingress-backend", ["spec", "defaultBackend", "service", "name"], {"name": "shop"}),
            ("ingress-backend", ["spec", "rules", 0, "http", "paths", 1, "backend", "service", "name"],
             {"name": "shop"})])
        self.assertFalse(list(native.legacy_declarations({**obj, "apiVersion": "other.example/v1"})))
        site = {"owner": {"namespace": "n"}, "edge": sites[0][0], "target": sites[0][2]}
        svc = {"kind": "Service", "apiVersion": "v1", "name": "shop", "namespace": "n"}
        objects = [{"owner": {**svc, "namespace": "other"}, "file": "other.yaml"},
                   {"owner": svc, "file": "match.yaml"}]
        self.assertEqual(graph.object_targets(site, objects)[0], [("match.yaml", "match.Service/n/shop")])

    def test_target_port_needs_a_selected_pod_declaring_the_name(self):
        spec = {"selector": {"app": "shop"}, "ports": [{"targetPort": 80}, {"targetPort": "web"}]}
        service = {"apiVersion": "v1", "kind": "Service", "spec": spec}
        sites = [s for s in native.legacy_declarations(service) if s[0] == "target-port"]
        self.assertEqual(sites, [("target-port", ["spec", "ports", 1, "targetPort"],
                                  {"name": "web", "matchLabels": {"app": "shop"}})])
        site = {"edge": sites[0][0], "owner": {"namespace": "n"}, "target": sites[0][2]}
        objects = []
        for name, ns, app, port in (("a", "n", "shop", "web"), ("b", "n", "shop", "metrics"),
                                     ("c", "other", "shop", "web"), ("d", "n", "other", "web")):
            pod = {"apiVersion": "v1", "kind": "Pod",
                   "metadata": {"name": name, "namespace": ns, "labels": {"app": app}},
                   "spec": {"containers": [{"ports": [{"name": port}]}]}}
            objects.append(native.graph_object(1, Path(name + ".yaml"), 1, pod))
        def match(binary, selector, candidates):
            self.assertEqual(selector, {"matchLabels": {"app": "shop"}})
            return [o for o in candidates if o["labels"] == selector["matchLabels"]], ""
        with patch.object(graph, "labels_match", match):
            self.assertEqual(graph.selector_targets(site, objects, None, None)[0], [("a.yaml", "a.Pod/n/a")])
            self.assertFalse(graph.selector_targets(site, objects[1:], None, None)[0])

    def test_unplaced_service_account_cannot_prove_absence(self):
        site = {"edge": "subject-serviceaccount", "owner": {},
                "target": {"kind": "ServiceAccount", "namespace": "default", "name": "reader"}}
        account = {"apiVersion": "v1", "kind": "ServiceAccount", "name": "reader"}
        self.assertEqual(graph.object_targets(site, [{"owner": account}]), ([], "needs-render"))
        self.assertEqual(graph.object_targets(site, [{"owner": {**account, "namespace": "other"}}]),
                         ([], "target-not-in-tree"))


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

    def test_candidate_never_consumes_a_native_endpoint(self):
        candidate = {"edge": "selects", "status": "candidate", "strategy": "applied-together",
                     "from": {"path": "app.yaml", "key": "app.Service/web"}, "line": 4,
                     "to": {"path": "app.yaml", "key": "app.Pod/web"}}
        linked = {**candidate, "status": "linked", "strategy": "label-selector"}
        key, target = graph.normalized_row(linked)
        expected = {key: Counter({target: 1})}
        self.assertNotEqual(graph.normalized_row(candidate), (key, target))
        for rows in ([candidate], [candidate, linked], [linked, candidate]):
            counts = graph.score_link_rows(json.dumps({"links": rows}), enumerate(rows), expected, set(), set(), 1)
            self.assertEqual(counts["public_candidate:selects:applied-together"], 1)
            self.assertEqual(counts["public_candidate"], 1)
            self.assertEqual(counts["public_resolved"], len(rows) - 1)
            self.assertEqual(counts["public_disagreed"], 0)
            self.assertEqual(counts["emitted"], len(rows))

    def test_candidate_requires_its_strategy_target_and_own_disposition(self):
        row = {"edge": "target-port", "status": "candidate", "strategy": "port-name",
               "to": {"path": "pod.yaml", "key": "pod.Pod/web"}}
        for changes in ({"strategy": ""}, {"to": None}, {"to": {}}, {"reason": "unreadable"}):
            with self.subTest(changes=changes), self.assertRaises(RuntimeError):
                graph.audit_link_rows([{**row, **changes}], {0: ("candidate", "port-name")})
        for slot in (("resolved", ""), ("unknown", "port-name"), ("candidate", "applied-together")):
            with self.subTest(slot=slot), self.assertRaises(RuntimeError):
                graph.audit_link_rows([row], {0: slot})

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
