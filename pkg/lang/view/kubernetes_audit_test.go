package view_test

import (
	"context"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// k8sReadLinks reads each manifest with the real reader and joins the results.
func k8sReadLinks(t *testing.T, files map[string]string) []view.Link {
	t.Helper()
	return view.Links(k8sReadFiles(t, files))
}

func k8sReadFiles(t *testing.T, files map[string]string) []view.FileResult {
	t.Helper()
	rd, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	var input []view.FileResult
	for path, src := range files {
		res, err := rd.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		file := view.FileResult{Path: path, Result: res}
		if view.NeedsSource(path) {
			file.Src = []byte(src)
		}
		input = append(input, file)
	}
	return input
}

// k8sEdgeRow returns the only row for edge.
func k8sEdgeRow(t *testing.T, links []view.Link, edge string) view.Link {
	t.Helper()
	var rows []view.Link
	for _, link := range links {
		if link.Edge == edge {
			rows = append(rows, link)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("%s rows = %+v", edge, rows)
	}
	return rows[0]
}

// A3: the API server labels every Namespace kubernetes.io/metadata.name=<name>,
// so a namespaceSelector on that label selects a Namespace in the tree.
func TestKubernetesNamespaceSelectorMatchesAutomaticNameLabel(t *testing.T) {
	links := k8sReadLinks(t, map[string]string{"ns-and-policy.yaml": `---
apiVersion: v1
kind: Namespace
metadata: {name: prod}
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: allow-prod, namespace: default}
spec:
  podSelector: {}
  ingress:
  - from:
    - namespaceSelector:
        matchLabels: {kubernetes.io/metadata.name: prod}
`})
	row := k8sEdgeRow(t, links, "network-policy-ingress-namespace-selector")
	if row.Status != "linked" || row.Reason != "" || row.To == nil ||
		row.To.Path != "ns-and-policy.yaml" || !strings.HasSuffix(row.To.Key, "Namespace/prod") {
		t.Fatalf("namespace selector on the automatic name label: %+v to=%+v", row, row.To)
	}
}

// A4: a peer namespaceSelector on the automatic name label selects the pods in
// that namespace when its Namespace object is in the tree.
func TestKubernetesPeerNamespaceSelectorMatchesAutomaticNameLabel(t *testing.T) {
	links := k8sReadLinks(t, map[string]string{"policy-pods.yaml": `---
apiVersion: v1
kind: Namespace
metadata: {name: prod}
---
apiVersion: v1
kind: Pod
metadata: {name: web, namespace: prod, labels: {app: web}}
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: allow-web, namespace: default}
spec:
  podSelector: {}
  ingress:
  - from:
    - podSelector: {matchLabels: {app: web}}
      namespaceSelector: {matchLabels: {kubernetes.io/metadata.name: prod}}
`})
	row := k8sEdgeRow(t, links, "network-policy-ingress-pod-selector")
	if row.Status != "linked" || row.Reason != "" || row.To == nil ||
		row.To.Path != "policy-pods.yaml" || !strings.HasSuffix(row.To.Key, "Pod/prod/web") {
		t.Fatalf("pod in a namespace selected by the automatic name label: %+v to=%+v", row, row.To)
	}
}

func k8sConfigMapConsumer(namespace string) string {
	return `apiVersion: apps/v1
kind: Deployment
metadata:
  name: api
  namespace: ` + namespace + `
spec:
  selector: {matchLabels: {app: api}}
  template:
    metadata: {labels: {app: api}}
    spec:
      containers:
      - name: api
        image: api:1
        envFrom:
        - configMapRef: {name: app-config}
`
}

// A19: a reference whose target may sit in a kubernetes document the reader
// dropped (here an unrendered namespace) is unreadable, not absent.
func TestKubernetesReferenceUnmatchedBesideIncompleteFileIsUnreadable(t *testing.T) {
	links := k8sReadLinks(t, map[string]string{
		"deploy/api.yaml": k8sConfigMapConsumer("prod"),
		"deploy/config.yaml": `apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
  namespace: ${NAMESPACE}
data: {a: b}
`,
	})
	row := k8sEdgeRow(t, links, "config_map_ref")
	if row.Status != "unknown" || row.Reason != "unreadable" || row.To != nil {
		t.Fatalf("reference beside an incomplete kubernetes file: %+v", row)
	}
}

// A20: a candidate with no namespace lands in the apply context's namespace,
// so the join cannot say it is absent from the tree.
func TestKubernetesCandidateWithoutNamespaceNeedsRender(t *testing.T) {
	links := k8sReadLinks(t, map[string]string{
		"deploy/api.yaml": k8sConfigMapConsumer("default"),
		"svc/config.yaml": `apiVersion: v1
kind: ConfigMap
metadata:
  name: app-config
data: {a: b}
`,
	})
	row := k8sEdgeRow(t, links, "config_map_ref")
	if row.Status != "unknown" || row.Reason != "needs-render" || row.To != nil {
		t.Fatalf("reference to a candidate without a namespace: %+v", row)
	}
	links = k8sReadLinks(t, map[string]string{
		"policy.yaml": `apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: web, namespace: default}
spec:
  podSelector: {matchLabels: {app: web}}
`,
		"pod.yaml": `apiVersion: v1
kind: Pod
metadata: {name: web, labels: {app: web}}
`,
	})
	row = k8sEdgeRow(t, links, "network-policy-pod-selector")
	if row.Status != "unknown" || row.Reason != "needs-render" || row.To != nil {
		t.Fatalf("policy selector over a pod without a namespace: %+v", row)
	}
}
