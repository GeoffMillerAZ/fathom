package lang

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// probeErrorCount is the count instrument's reading of src (T92): the reader's
// own tsErrorCount on the tree the reader builds, through ProbeParse.
func probeErrorCount(t *testing.T, dialect, path string, src []byte) int {
	t.Helper()
	target, err := extractor.ProbeTargetFor(dialect, path)
	if err != nil {
		t.Fatal(err)
	}
	p, err := tsengine.NewParser(context.Background(), target.Blob, target.EntryPoint)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	res, err := extractor.ProbeParse(p, target, src)
	if err != nil {
		t.Fatal(err)
	}
	res.Tree.Close()
	return res.WrittenErrors
}

// LX-53b N-D2: at the withholding line the reader keeps the count of the
// tree-sitter door's report for a withheld dialect, and no position. A proven
// dialect keeps its list, and a withheld dialect no tree-sitter door reads
// keeps nothing.
func TestWithheldDialectKeepsTreeSitterDoorCount(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, tc := range []struct {
		path, src, probe  string
		flagged, withheld bool
	}{
		{"bad.ts", "export const broken: = ;\n", "typescript", true, true},
		{"many.ts", strings.Repeat("export const broken: = ;\n", 60), "typescript", true, true},
		{"clean.ts", "export const ok = 1;\n", "typescript", false, true},
		{"bad.tsx", "export const A = () => <div>{</div>;\n", "typescript", true, true},
		{"Dockerfile", "FROM alpine\nRUN [\"unterminated\n", "dockerfile", true, true},
		{"clean/Dockerfile", "FROM alpine\nRUN true\n", "dockerfile", false, true},
		{"bad.js", "const x = ;\n", "javascript", true, false},
		{"clean.js", "const x = 1;\n", "javascript", false, false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			src := []byte(tc.src)
			want := probeErrorCount(t, tc.probe, tc.path, src)
			if (want > 0) != tc.flagged {
				t.Fatalf("fixture: the count instrument reads %d", want)
			}
			res, err := r.Extract(context.Background(), File{Path: tc.path, Src: src})
			if err != nil {
				t.Fatal(err)
			}
			if res.Incomplete || res.SyntaxErrorCount != want {
				t.Fatalf("SyntaxErrorCount %d (incomplete %v), the count instrument %d", res.SyntaxErrorCount, res.Incomplete, want)
			}
			switch {
			case tc.withheld && res.SyntaxErrors != nil:
				t.Fatalf("a withheld dialect lists positions: %+v", res.SyntaxErrors)
			case !tc.withheld && (res.SyntaxErrors == nil || len(res.SyntaxErrors) != min(want, 50)):
				t.Fatalf("a proven dialect lost its positions: %+v", res.SyntaxErrors)
			}
		})
	}
	// CMake and templ are withheld and read by no tree-sitter door: no count.
	for path, src := range map[string]string{
		"CMakeLists.txt": "add_executable(tool main.c\n",
		"page.templ":     "templ Page( {\n",
	} {
		res, err := r.Extract(context.Background(), File{Path: path, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		if !r.capabilities.syntaxWithheld(res.Dialect) || res.SyntaxErrorCount != 0 || res.SyntaxErrors != nil {
			t.Fatalf("%s (%s): count %d, positions %v", path, res.Dialect, res.SyntaxErrorCount, res.SyntaxErrors)
		}
	}
}

// LX-53b N-D2 (F166-R4): the withheld dialects the tree-sitter door reads are
// the ones whose count the reader keeps. The list changes only by a ruling.
// TestSyntaxWithheldDialectsArePinned pins the withheld set itself.
func TestSyntaxWithheldTreeSitterDialectsArePinned(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var got []string
	for _, d := range r.Dialects() {
		if r.capabilities.syntaxWithheld(d.ID) && d.Engine == "tags" {
			got = append(got, d.ID)
		}
	}
	slices.Sort(got)
	if want := []string{"dockerfile", "kotlin", "typescript"}; !slices.Equal(got, want) {
		t.Fatalf("withheld dialects the tree-sitter door reads = %v, want %v", got, want)
	}
}
