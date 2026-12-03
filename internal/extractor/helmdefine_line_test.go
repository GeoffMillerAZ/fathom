package extractor

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// B26: a parsed define reports the line of its define action, not line 1.
func TestHelmTemplateDefineLine(t *testing.T) {
	src := "{{/*\nExpand the name of the chart.\n*/}}\n" +
		"{{- define \"chart.name\" -}}\n" +
		"{{- default .Chart.Name .Values.nameOverride | trunc 63 | trimSuffix \"-\" }}\n" +
		"{{- end }}\n\n" +
		"{{ define \"chart.other\" }}{{ end }}\n"
	nodes, err := NewHelmTemplateExtractor().Extract("svc", "templates/_helpers.tpl", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"chart.name": 4, "chart.other": 8}
	if len(nodes) != len(want) {
		t.Fatalf("nodes = %+v", nodes)
	}
	for _, n := range nodes {
		if n.Tier != core.TierVerified || n.Line != want[n.Name] {
			t.Errorf("%s: line %d tier %s, want line %d verified", n.Name, n.Line, n.Tier, want[n.Name])
		}
	}
}
