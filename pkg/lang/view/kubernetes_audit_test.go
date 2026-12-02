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
		input = append(input, view.FileResult{Path: path, Result: res})
	}
	return view.Links(input)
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
