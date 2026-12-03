package view_test

import (
	"context"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// k8sMixedNamespacePolicy is a Namespace prod with a Pod web, a Pod web in
// staging whose Namespace is not in the tree, and a policy whose peer selects
// pods app=web in namespaces matching namespaceLabels.
func k8sMixedNamespacePolicy(namespaceLabels string) string {
	return `---
apiVersion: v1
kind: Namespace
metadata: {name: prod, labels: {env: prod}}
---
apiVersion: v1
kind: Pod
metadata: {name: web, namespace: prod, labels: {app: web}}
---
apiVersion: v1
kind: Pod
metadata: {name: web, namespace: staging, labels: {app: web}}
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: allow-web, namespace: default}
spec:
  podSelector: {}
  ingress:
  - from:
    - podSelector: {matchLabels: {app: web}}
      namespaceSelector: {matchLabels: {` + namespaceLabels + `}}
`
}

// #353 item 1: a selected pod in a namespace with no Namespace object in the
// tree does not drop a link already found. A selector on the automatic name
// label alone is settled by the namespace name.
func TestKubernetesPeerSelectorKeepsLinkBesideNamespaceNotInTree(t *testing.T) {
	for _, labels := range []string{"kubernetes.io/metadata.name: prod", "env: prod"} {
		links := k8sReadLinks(t, map[string]string{"policy-pods.yaml": k8sMixedNamespacePolicy(labels)})
		row := k8sEdgeRow(t, links, "network-policy-ingress-pod-selector")
		if row.Status != "linked" || row.Reason != "" || row.To == nil ||
			!strings.HasSuffix(row.To.Key, "Pod/prod/web") {
			t.Fatalf("%s: link beside a pod whose Namespace is not in the tree: %+v to=%+v", labels, row, row.To)
		}
	}
}

// #353 item 2: a document dropped as templated keeps its literal kind and
// name, so only a reference that could name it reads unreadable.
func TestKubernetesDroppedDocumentNarrowsUnreadable(t *testing.T) {
	dropped := `apiVersion: v1
kind: ConfigMap
metadata:
  name: other-config
  namespace: ${NAMESPACE}
data: {a: b}
`
	links := k8sReadLinks(t, map[string]string{"deploy/api.yaml": k8sConfigMapConsumer("prod"), "deploy/config.yaml": dropped})
	row := k8sEdgeRow(t, links, "config_map_ref")
	if row.Status != "unknown" || row.Reason != "target-not-in-tree" || row.To != nil {
		t.Fatalf("reference no dropped document could name: %+v", row)
	}
	dropped = strings.Replace(dropped, "kind: ConfigMap", "kind: Secret", 1)
	dropped = strings.Replace(dropped, "other-config", "app-config", 1)
	links = k8sReadLinks(t, map[string]string{"deploy/api.yaml": k8sConfigMapConsumer("prod"), "deploy/config.yaml": dropped})
	row = k8sEdgeRow(t, links, "config_map_ref")
	if row.Status != "unknown" || row.Reason != "target-not-in-tree" || row.To != nil {
		t.Fatalf("reference beside a dropped document of another kind: %+v", row)
	}
	dropped = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: {{ .Values.name }}\n"
	links = k8sReadLinks(t, map[string]string{"deploy/api.yaml": k8sConfigMapConsumer("prod"), "deploy/config.yaml": dropped})
	row = k8sEdgeRow(t, links, "config_map_ref")
	if row.Status != "unknown" || row.Reason != "unreadable" || row.To != nil {
		t.Fatalf("reference beside a dropped document with an unrendered name: %+v", row)
	}
}

// #353 item 2: a YAML file whose read failed before any dialect answered may
// hold the target.
func TestKubernetesReferenceBesideFailedYAMLIsUnreadable(t *testing.T) {
	rd, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	res, err := rd.Extract(context.Background(), lang.File{Path: "deploy/api.yaml", Src: []byte(k8sConfigMapConsumer("prod"))})
	if err != nil {
		t.Fatal(err)
	}
	for _, failed := range []view.FileResult{
		{Path: "deploy/config.yaml", Result: lang.Result{Incomplete: true, Notes: []string{"read-deadline"}}},
		{Path: "deploy/config.yaml", Err: "read failed"},
		{Path: "deploy/config.yaml", Result: lang.Result{Skipped: lang.SkipOversize}},
	} {
		links := view.Links([]view.FileResult{{Path: "deploy/api.yaml", Result: res}, failed})
		row := k8sEdgeRow(t, links, "config_map_ref")
		if row.Status != "unknown" || row.Reason != "unreadable" || row.To != nil {
			t.Fatalf("reference beside a failed YAML file %+v: %+v", failed, row)
		}
	}
}

// #353 item 3: an object with no metadata.namespace lands in the namespace of
// the apply context, which an offline read does not know, so a Service
// selector over it needs a render as a NetworkPolicy selector does.
func TestKubernetesServiceSelectorWithoutNamespaceNeedsRender(t *testing.T) {
	service := func(namespace string) string {
		return "apiVersion: v1\nkind: Service\nmetadata: {name: web" + namespace + "}\nspec:\n  selector: {app: web}\n"
	}
	pod := func(namespace string) string {
		return "apiVersion: v1\nkind: Pod\nmetadata: {name: web" + namespace + ", labels: {app: web}}\n"
	}
	for name, files := range map[string]map[string]string{
		"service without a namespace": {"svc.yaml": service(""), "pod.yaml": pod(", namespace: default")},
		"pod without a namespace":     {"svc.yaml": service(", namespace: default"), "pod.yaml": pod("")},
		"neither with a namespace":    {"svc.yaml": service(""), "pod.yaml": pod("")},
	} {
		row := k8sEdgeRow(t, k8sReadLinks(t, files), "selects")
		if row.Status != "unknown" || row.Reason != "needs-render" || row.To != nil {
			t.Errorf("%s: %+v to=%+v", name, row, row.To)
		}
	}
}

// An unkeyed document can keep a literal kind even though its name is unknown.
func TestKubernetesUnkeyedDocumentNarrowsUnreadable(t *testing.T) {
	for _, tc := range []struct {
		name    string
		dropped string
		want    string
	}{
		{"other kind", "apiVersion: v1\nkind: Secret\nmetadata: {generateName: generated-}\n", "target-not-in-tree"},
		{"same kind", "apiVersion: v1\nkind: ConfigMap\nmetadata: {generateName: generated-}\n", "unreadable"},
		{"list item kind", "apiVersion: v1\nkind: List\nitems:\n- apiVersion: v1\n  kind: ConfigMap\n  metadata: {generateName: generated-}\n", "unreadable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			links := k8sReadLinks(t, map[string]string{
				"deploy/api.yaml":    k8sConfigMapConsumer("prod"),
				"deploy/config.yaml": tc.dropped,
			})
			row := k8sEdgeRow(t, links, "config_map_ref")
			if row.Status != "unknown" || row.Reason != tc.want || row.To != nil {
				t.Fatalf("want unresolved %q, got %+v", tc.want, row)
			}
		})
	}
}
