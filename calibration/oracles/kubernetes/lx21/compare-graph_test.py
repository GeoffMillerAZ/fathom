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
    def test_gateway_backends_keep_core_services_and_mirror_positions(self):
        spec = {"rules": [None, {
            "backendRefs": [None, {"name": "other", "group": "example.org", "kind": "Service"},
                            {"name": "shop"}, {"name": "other", "kind": "ServiceImport"},
                            {"group": "", "kind": "Service", "namespace": "n", "name": "shop"}],
            "filters": [{}, {"requestMirror": {"backendRef": {"name": "shadow"}}}]}]}
        route = {"apiVersion": "gateway.networking.k8s.io/v1", "kind": "HTTPRoute", "spec": spec}
        sites = list(native.legacy_declarations(route))
        prefix = ["spec", "rules", 1]
        self.assertCountEqual(sites, [
            ("route-backend", prefix + ["backendRefs", 2, "name"], {"name": "shop"}),
            ("route-backend", prefix + ["backendRefs", 4, "name"], {"name": "shop", "namespace": "n"}),
            ("route-backend", prefix + ["filters", 1, "requestMirror", "backendRef", "name"], {"name": "shadow"})])
        for kind in ("TCPRoute", "GRPCRoute", "UDPRoute", "TLSRoute"):
            self.assertTrue(list(native.legacy_declarations({**route, "kind": kind})))
        for version in ("v1alpha2", "v1alpha3"):
            older = {**route, "apiVersion": "gateway.networking.k8s.io/" + version}
            self.assertTrue(list(native.legacy_declarations({**older, "kind": "TLSRoute"})))
            self.assertFalse(list(native.legacy_declarations(older)))
        for variant in ({"apiVersion": "other.example/v1"}, {"kind": "UnknownRoute"}):
            self.assertFalse(list(native.legacy_declarations({**route, **variant})))

    def test_route_target_needs_a_placed_core_service(self):
        service = {"kind": "Service", "apiVersion": "v1", "name": "shop", "namespace": "n"}
        objects = [{"owner": service, "file": "shop.yaml"},
                   {"owner": {**service, "apiVersion": "other.example/v1"}, "file": "shadow.yaml"}]
        site = {"edge": "route-backend", "owner": {"namespace": "n"}, "target": {"name": "shop"}}
        self.assertEqual(graph.object_targets(site, objects)[0], [("shop.yaml", "shop.Service/n/shop")])
        self.assertEqual(graph.object_targets({**site, "owner": {}}, objects), ([], "needs-render"))
        foreign = {**site, "target": {"name": "shop", "namespace": "other"}}
        self.assertEqual(graph.object_targets(foreign, objects), ([], "needs-render"))

    def test_ingress_tls_secret_positions(self):
        obj = {"apiVersion": "networking.k8s.io/v1", "kind": "Ingress", "spec": {
            "tls": [{"hosts": ["example.org"]}, {"secretName": "cert"}]}}
        self.assertEqual(list(native.legacy_declarations(obj)), [
            ("secret_ref", ["spec", "tls", 1, "secretName"], {"name": "cert"})])
        self.assertFalse(list(native.legacy_declarations({**obj, "apiVersion": "other.example/v1"})))

    def test_pod_volume_secrets_and_deprecated_service_account(self):
        sources = ("cephfs", "iscsi", "rbd", "scaleIO")
        pod = {"serviceAccount": "sa", "volumes": [{"azureFile": {"secretName": "disk"}}] +
               [{k: {"secretRef": {"name": k}}} for k in sources]}
        obj = {"apiVersion": "v1", "kind": "Pod", "spec": pod}
        self.assertCountEqual(list(native.legacy_declarations(obj)), [
            ("service_account", ["spec", "serviceAccount"], {"name": "sa"}),
            ("secret_ref", ["spec", "volumes", 0, "azureFile", "secretName"], {"name": "disk"})] + [
            ("secret_ref", ["spec", "volumes", i, k, "secretRef", "name"], {"name": k})
            for i, k in enumerate(sources, 1)])
        self.assertFalse(list(native.legacy_declarations({**obj, "kind": "ConfigMap"})))
        self.assertFalse(list(native.legacy_declarations({**obj, "apiVersion": "other.example/v1"})))
        spec = {"serviceAccount": ""}
        deployment = {"apiVersion": "apps/v1", "kind": "Deployment", "spec": {"template": {"spec": spec}}}
        sites = list(native.legacy_declarations(deployment))
        self.assertEqual(sites, [
            ("service_account", ["spec", "template", "spec", "serviceAccount"], {"name": ""})])
        self.assertEqual(graph.object_targets({"owner": {}, "edge": sites[0][0], "target": sites[0][2]}, []),
                         ([], "unreadable"))
        spec["serviceAccountName"] = "reader"
        self.assertEqual(list(native.legacy_declarations(deployment)), [
            ("service_account", ["spec", "template", "spec", "serviceAccountName"], {"name": "reader"})])

    def test_legacy_daemonset_and_operator_accounts_stay_in_the_denominator(self):
        pod = {"volumes": [{"secret": {"secretName": "cred"}}]}
        ds = {"apiVersion": "extensions/v1beta1", "kind": "DaemonSet", "spec": {"template": {"spec": pod}}}
        self.assertEqual(list(native.legacy_declarations(ds)), [
            ("secret_ref", ["spec", "template", "spec", "volumes", 0, "secret", "secretName"], {"name": "cred"})])
        for kind in ("Alertmanager", "Prometheus"):
            operator = {"apiVersion": "monitoring.coreos.com/v1", "kind": kind,
                        "spec": {"serviceAccountName": "reader", **pod}}
            with self.subTest(kind=kind):
                self.assertEqual(list(native.legacy_declarations(operator)), [
                    ("service_account", ["spec", "serviceAccountName"], {"name": "reader"})])
                self.assertFalse(list(native.legacy_declarations({**operator, "apiVersion": "example.org/v1"})))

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


class PlacementTest(unittest.TestCase):
    def setUp(self):
        self.site = {"edge": "selects", "file": "a.yaml", "owner": {"apiVersion": "v1", "kind": "Service"},
                     "target": {"matchLabels": {"app": "web"}}}
        self.pod = {"file": "b.yaml", "owner": {"apiVersion": "v1", "kind": "Pod", "name": "p"},
                    "pod_ports": ["http"], "pod_template": False, "labels": {"app": "web"}}
        self.held = Counter({(("", ""), "needs-render"): 1})

    def project(self, objects, groups=(), site=None):
        def match(_, selector, candidates):
            return [o for o in candidates if o["labels"] == selector["matchLabels"]], ""
        with patch.object(graph, "labels_match", match):
            return graph.placement_outcomes(site or self.site, objects, None, groups)

    def test_selector_requires_same_file_or_one_plain_resource_set(self):
        group = {"a.yaml", "b.yaml"}
        self.assertEqual(self.project([self.pod]), self.held)
        self.assertEqual(self.project([self.pod], [{"a.yaml"}, {"b.yaml"}]), self.held)
        self.assertEqual(self.project([self.pod], [group]),
                         Counter({(("b.yaml", "b.Pod/p"), "candidate:applied-together"): 1}))
        peer = {**self.pod, "file": "a.yaml"}
        self.assertEqual(self.project([peer]), Counter({(("a.yaml", "a.Pod/p"), "candidate:applied-together"): 1}))
        for change in ({"labels": {"app": "other"}}, {"owner": {**peer["owner"], "namespace": "default"}}):
            self.assertEqual(self.project([{**peer, **change}]), self.held)

    def test_explicit_default_never_promotes_an_unplaced_pod(self):
        placed = {**self.pod, "owner": {**self.pod["owner"], "namespace": "default"}}
        owner = {**self.site, "owner": {**self.site["owner"], "namespace": "default"}}
        self.assertEqual(self.project([self.pod], site=owner), self.held)
        self.assertEqual(self.project([placed], site=owner), Counter({(("b.yaml", "b.Pod/default/p"), ""): 1}))
        self.assertEqual(self.project([placed], [{"a.yaml", "b.yaml"}]), self.held)

    def test_two_decodes_of_one_root_do_not_cover_a_missing_root(self):
        doc = {"apiVersion": "kustomize.config.k8s.io/v1beta1", "kind": "Kustomization", "resources": ["a.yaml"]}
        decoded = native.graph_object(1, Path("kustomization.yaml"), 1, doc)
        with self.assertRaises(RuntimeError):
            graph.resource_groups({"a.yaml", "kustomization.yaml", "other/kustomization.yaml"}, [decoded, decoded])

    def test_unplaced_account_and_secret_are_only_candidates(self):
        for edge, kind in (("service_account", "ServiceAccount"), ("secret_ref", "Secret"),
                           ("config_map_ref", "ConfigMap")):
            site = {**self.site, "edge": edge, "target": {"name": "x"}}
            obj = {"file": "a.yaml", "owner": {"apiVersion": "v1", "kind": kind, "name": "x"}}
            self.assertEqual(self.project([obj], site=site),
                             Counter({(("a.yaml", f"a.{kind}/x"), "candidate:applied-together"): 1}))
            for change in ({"kind": "Other"}, {"apiVersion": "example.org/v1"}, {"namespace": "n"}):
                self.assertEqual(self.project([{**obj, "owner": {**obj["owner"], **change}}], site=site), self.held)

    def test_unplaced_named_port_can_cross_files_with_both_conditions(self):
        site = {**self.site, "edge": "target-port", "target": {**self.site["target"], "name": "http"}}
        self.assertEqual(self.project([self.pod], site=site),
                         Counter({(("b.yaml", "b.Pod/p"), "candidate:port-name"): 1}))
        for change in ({"pod_ports": ["other"]}, {"labels": {"app": "other"}},
                       {"owner": {**self.pod["owner"], "namespace": "n"}}):
            self.assertNotEqual(self.project([{**self.pod, **change}], site=site),
                                self.project([self.pod], site=site))

    def test_resource_scope_refuses_ungraded_transforms_or_unread_sources(self):
        obj = {"apiVersion": "kustomize.config.k8s.io/v1beta1", "kind": "Kustomization",
               "resources": ["a.yaml", "b.yaml"]}
        path = Path("dir/kustomization.yaml")
        files = {"dir/a.yaml", "dir/b.yaml", str(path)}
        def project(doc):
            return graph.resource_groups(files, [native.graph_object(1, path, 1, doc)])
        self.assertEqual(project(obj), [{"dir/a.yaml", "dir/b.yaml"}])
        for change in ({"patches": [{}]}, {"commonLabels": {"x": "y"}}, {"resources": ["../outside.yaml"]},
                       {"resources": ["missing.yaml"]}, {"apiVersion": "example.org/v1"}):
            with self.subTest(change=change), self.assertRaises(RuntimeError):
                project({**obj, **change})
        with self.assertRaises(RuntimeError):
            graph.resource_groups(files, [])

    def test_missing_duplicate_promoted_or_relabelled_endpoint_loses_credit(self):
        key = ("a.yaml", "a.Service/web", "selects", 4)
        end = ("b.yaml", "b.Pod/p")
        outcome = (end, "candidate:applied-together")
        expected = {key: Counter({outcome: 1})}
        for observed in ([], [outcome, outcome], [(end, "")], [(end, "candidate:port-name")],
                         [(("b.yaml", "b.Pod/other"), outcome[1])], [outcome]):
            counts, residue = graph.compare_placement(1, expected, {key: Counter(observed)})
            self.assertEqual(counts["placement_exact_sites"], int(observed == [outcome]))
            self.assertEqual(bool(residue), observed != [outcome])
            self.assertEqual(counts["placement_linked_rows"], 0)
        counts, residue = graph.compare_placement(1, expected, {})
        self.assertEqual(counts["placement_missing_rows"], 1)
        counts, residue = graph.compare_placement(1, {}, expected)
        self.assertEqual(counts["placement_extra_rows"], 1)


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
