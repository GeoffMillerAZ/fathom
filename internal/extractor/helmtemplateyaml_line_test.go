package extractor_test

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// B27: a dropped multi-line action keeps its newlines, so the workload and
// its containers (which carry the document line) keep their source lines.
func TestHelmTemplateYAMLMultiLineActionKeepsLines(t *testing.T) {
	src := "{{- /*\nShared labels.\n*/ -}}\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n" +
		"spec:\n  template:\n    spec:\n      containers:\n        - name: app\n          image: nginx:1.27\n"
	nodes, err := extractor.NewHelmTemplateYAMLExtractor().Extract("svc", "chart/templates/deployment.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := map[core.SourceKind]int{core.KindK8sWorkload: 4, core.KindK8sContainer: 4}
	seen := 0
	for _, n := range nodes {
		if line, ok := want[n.Kind]; ok {
			seen++
			if n.Line != line {
				t.Errorf("%s %s: line %d, want %d", n.Kind, n.Name, n.Line, line)
			}
		}
	}
	if seen != len(want) {
		t.Fatalf("nodes = %+v", nodes)
	}
}
