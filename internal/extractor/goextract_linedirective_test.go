package extractor_test

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// TestGoExtractor_LineDirectiveKeepsPhysicalLines pins audit item A9: a
// //line directive (as goyacc emits by default) renumbers token.Position, but
// a symbol's Line/EndLine are lines of the file at FilePath, so they must be
// the physical lines, as the call-site lines already are.
func TestGoExtractor_LineDirectiveKeepsPhysicalLines(t *testing.T) {
	src := "package p\n" + // 1
		"\n" + // 2
		"//line sql.y:10\n" + // 3
		"func A() {}\n" + // 4
		"\n" + // 5
		"func B() {}\n" + // 6
		"\n" + // 7
		"type T struct {\n" + // 8
		"\tF int\n" + // 9
		"}\n" + // 10
		"\n" + // 11
		"const C = 1\n" + // 12
		"\n" + // 13
		"var V = 2\n" // 14
	nodes, err := extractor.NewGoExtractor().Extract("svc", "p.go", []byte(src))
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	want := map[string][2]int{
		"A": {4, 4}, "B": {6, 6}, "T": {8, 10}, "T.F": {9, 9}, "C": {12, 12}, "V": {14, 14},
	}
	got := map[string][2]int{}
	for _, n := range nodes {
		got[n.Name] = [2]int{n.Line, n.EndLine}
	}
	for name, w := range want {
		if g, ok := got[name]; !ok {
			t.Errorf("symbol %s missing", name)
		} else if g != w {
			t.Errorf("symbol %s Line/EndLine = %v, want physical %v", name, g, w)
		}
	}
}
