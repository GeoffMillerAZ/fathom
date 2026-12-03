package lang_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// LX-6: the doc span fields are additive and omitted when 0.
func TestSymbolDocFieldsOmitEmpty(t *testing.T) {
	b, err := json.Marshal(lang.Symbol{Key: "k", Line: 3, EndLine: 4})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "doc_") {
		t.Errorf("a symbol without a doc span prints doc fields: %s", b)
	}
	b, _ = json.Marshal(lang.Symbol{Key: "k", Line: 3, EndLine: 4, DocLine: 1, DocEndLine: 2})
	if !strings.Contains(string(b), `"doc_line":1`) || !strings.Contains(string(b), `"doc_end_line":2`) {
		t.Errorf("a bound symbol omits its doc fields: %s", b)
	}
}

// docLabel is one record of a fixture's label file, written by the native oracle's join (calibration/oracles/lx-docspan).
type docLabel struct {
	Key        string `json:"key"`
	Line       int    `json:"line"`
	DocLine    int    `json:"doc_line"`
	DocEndLine int    `json:"doc_end_line"`
	Shape      string `json:"shape"`
	Truth      string `json:"truth"`
}

func readDocLabels(t *testing.T, path string) []docLabel {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var labels []docLabel
	if err := json.Unmarshal(b, &labels); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return labels
}

// LX-6: the Go reader binds the doc span go/ast gives each declaration, with zero wrong bindings, over every
// required Go shape. The labels are go/ast's own spans (calibration/oracles/lx-docspan/goast), committed.
func TestLX6GoDocSpans(t *testing.T) {
	const fixture = "testdata/lx6/go/shapes.go"
	src, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	labels := readDocLabels(t, fixture+".docspan.json")
	res := extract(t, newReader(t), "shapes.go", string(src))
	if res.Incomplete {
		t.Fatalf("the fixture reads incomplete: %v", res.Notes)
	}
	type id struct {
		key  string
		line int
	}
	want := map[id]docLabel{}
	shapes := map[string]bool{}
	for _, l := range labels {
		if !strings.HasPrefix(l.Truth, "native:go/ast@go") {
			t.Errorf("label %s: truth %q is not native go/ast", l.Key, l.Truth)
		}
		k := id{l.Key, l.Line}
		if _, dup := want[k]; dup {
			t.Fatalf("duplicate label %v", k)
		}
		want[k] = l
		shapes[l.Shape] = true
	}
	var wrong, missed, matched, bound int
	for _, s := range res.Symbols {
		l, ok := want[id{s.Key, s.Line}]
		if !ok {
			t.Errorf("symbol %s at %d has no label", s.Key, s.Line)
			continue
		}
		delete(want, id{s.Key, s.Line})
		switch {
		case s.DocLine == l.DocLine && s.DocEndLine == l.DocEndLine:
			matched++
			if l.DocLine > 0 {
				bound++
			}
		case s.DocLine == 0 && s.DocEndLine == 0:
			missed++
			t.Errorf("%s (%s): read no doc span, go/ast says %d-%d", s.Key, l.Shape, l.DocLine, l.DocEndLine)
		default:
			wrong++
			t.Errorf("%s (%s): doc span %d-%d, go/ast says %d-%d", s.Key, l.Shape, s.DocLine, s.DocEndLine, l.DocLine, l.DocEndLine)
		}
	}
	for k := range want {
		t.Errorf("label %v has no symbol", k)
	}
	t.Logf("symbols=%d matched=%d bound=%d missed=%d wrong=%d", len(res.Symbols), matched, bound, missed, wrong)
	if wrong != 0 {
		t.Errorf("%d wrong bindings, want 0", wrong)
	}
	// The reading's Go row is what the capability matrix cites: it must say what this test counted.
	reading, err := os.ReadFile("../../docs/bench/readings/library-excellence/lx-6-docspan-window.md")
	if err != nil {
		t.Fatal(err)
	}
	if row := fmt.Sprintf("| Go | %d | %d | 0 | 0 |", len(res.Symbols), matched); !strings.Contains(string(reading), row+"\n") {
		t.Errorf("the reading lacks the row %q", row)
	}
	for _, shape := range []string{
		"plain-block-above", "blank-line-gap", "license-header-gap-then-doc", "multi-line-block-comment",
		"trailing-comment-on-declaration-line", "trailing-comment-no-doc", "method-doc", "field-doc",
		"field-trailing-comment-not-doc", "go-directive-line", "single-spec-without-parens", "spec-doc-in-group",
		"group-doc-not-spec-doc", "var-names-share-spec-doc", "two-fields-on-adjacent-lines", "field-shared-spec-doc",
		"embedded-field-doc", "banner-of-slashes", "dangling-comment-after",
	} {
		if !shapes[shape] {
			t.Errorf("the Go fixture lacks the shape %q", shape)
		}
	}
	if bound < 15 {
		t.Errorf("only %d symbols bound a doc: the fixture does not exercise the binder", bound)
	}
}

// LX-6: a doc span that cannot be decided reads 0, never a guess: an incomplete read, a skipped file, an
// ambiguous match, and a //line directive that moves the symbol lines off the physical lines.
func TestLX6DocSpansZeroWhenIncomplete(t *testing.T) {
	const doc = "package p\n\n// F is documented.\nfunc F() {}\n"
	r := newReader(t)
	if res := extract(t, r, "p.go", doc); len(res.Symbols) != 1 || res.Symbols[0].DocLine != 3 || res.Symbols[0].DocEndLine != 3 {
		t.Fatalf("control: the documented function reads %+v", res.Symbols)
	}
	for _, tc := range []struct{ name, src string }{
		{"syntax error", doc + "func Broken( {\n"},
		{"ambiguous names on one line", "package p\n\n// M is documented.\nfunc (a A) M() {}; func (b B) M() {}\n"},
		{"line directive", "package p\n\n//line other.go:100\n// F is documented.\nfunc F() {}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := extract(t, r, "p.go", tc.src)
			for _, s := range res.Symbols {
				if s.DocLine != 0 || s.DocEndLine != 0 {
					t.Errorf("%s reads doc span %d-%d, want 0", s.Key, s.DocLine, s.DocEndLine)
				}
			}
			if tc.name == "syntax error" && !res.Incomplete {
				t.Errorf("the syntax error read is not incomplete")
			}
		})
	}
	small := newReader(t, lang.WithLimits(lang.Limits{MaxFileBytes: 8}))
	if res := extract(t, small, "p.go", doc); res.Skipped == "" || slices.ContainsFunc(res.Symbols, func(s lang.Symbol) bool { return s.DocLine != 0 }) {
		t.Errorf("a file over the limit must read skipped with no doc span: %+v", res)
	}
}

// LX-6: shapes gofmt rewrites cannot live in the fixture, so they are probed inline. Each name maps to its doc
// span (start-end, 0 for none) as go/ast gives it.
func TestLX6InlineDocShapes(t *testing.T) {
	r := newReader(t)
	for _, tc := range []struct {
		name, src string
		want      map[string][2]int
	}{
		{"two declarations on one line", "package p\n\n// doc\nvar A int; var B int\n", map[string][2]int{"A": {3, 3}, "B": {0, 0}}},
		{"comment ends on the declaration line", "package p\n\n/* c */ func C() {}\n", map[string][2]int{"C": {0, 0}}},
		{"trailing comment on the line above", "package p\n\nfunc A() {} // t\nfunc B() {}\n", map[string][2]int{"A": {0, 0}, "B": {0, 0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := extract(t, r, "p.go", tc.src)
			got := map[string][2]int{}
			for _, s := range res.Symbols {
				got[s.Name] = [2]int{s.DocLine, s.DocEndLine}
			}
			for n, w := range tc.want {
				if g, ok := got[n]; !ok || g != w {
					t.Errorf("%s: doc span %v (present %v), want %v", n, g, ok, w)
				}
			}
		})
	}
}

// LX-6: go/scanner strips \r from the text of a /* comment, so go/ast's End() undercounts a CRLF block comment by
// the lines it spans. The span is the physical one. The CRLF fixture is the LF fixture with every "\n" turned into
// "\r\n" (a byte transform, so every line number is unchanged), and the physical line of each "*/" is found by
// scanning bytes, never by go/ast: the expected end of the block doc is that line, and every label of the LF
// fixture holds for the CRLF bytes.
func TestLX6GoDocSpansCRLF(t *testing.T) {
	const fixture = "testdata/lx6/go/shapes.go"
	lf, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	crlf := bytes.ReplaceAll(lf, []byte("\n"), []byte("\r\n"))
	if bytes.Count(crlf, []byte("\r\n")) != bytes.Count(lf, []byte("\n")) || bytes.Contains(bytes.ReplaceAll(crlf, []byte("\r\n"), nil), []byte("\r")) {
		t.Fatal("the byte transform is not a clean LF to CRLF")
	}
	labels := readDocLabels(t, fixture+".docspan.json")
	res := extract(t, newReader(t), "shapes.go", string(crlf))
	if res.Incomplete {
		t.Fatalf("the CRLF fixture reads incomplete: %v", res.Notes)
	}
	want := map[string]docLabel{}
	for _, l := range labels {
		want[fmt.Sprintf("%s@%d", l.Key, l.Line)] = l
	}
	sawBlock := false
	for _, s := range res.Symbols {
		l, ok := want[fmt.Sprintf("%s@%d", s.Key, s.Line)]
		if !ok {
			t.Errorf("symbol %s at %d has no label", s.Key, s.Line)
			continue
		}
		if s.DocLine != l.DocLine || s.DocEndLine != l.DocEndLine {
			t.Errorf("%s (%s): CRLF doc span %d-%d, LF label %d-%d", s.Key, l.Shape, s.DocLine, s.DocEndLine, l.DocLine, l.DocEndLine)
		}
		if l.Shape == "multi-line-block-comment" {
			sawBlock = true
			// The line holding the "*/" that closes this block: the first one at or after the label's first
			// doc line, found by scanning the CRLF bytes (the label comes from the LF fixture, not from go/ast).
			closeLine := 0
			for i, line := range bytes.Split(crlf, []byte("\n")) {
				if i+1 >= l.DocLine && bytes.Contains(line, []byte("*/")) {
					closeLine = i + 1
					break
				}
			}
			if s.DocEndLine != closeLine {
				t.Errorf("%s: a CRLF block doc ends at line %d, the line holding */ is %d", s.Key, s.DocEndLine, closeLine)
			}
		}
	}
	if !sawBlock {
		t.Error("the fixture has no multi-line block comment")
	}
}

// LX-6 r2 K55: block shapes in CRLF source. Each source is written with LF and turned to CRLF by a byte transform
// (and one mixed), so the expected lines are the ones of the LF text, counted by eye.
func TestLX6InlineDocShapesCRLF(t *testing.T) {
	r := newReader(t)
	for _, tc := range []struct {
		name, src string
		want      map[string][2]int
	}{
		{"line comments then a multi-line block", "package p\n\n// a\n/* b\nc\nd */\nfunc A() {}\n", map[string][2]int{"A": {3, 6}}},
		{"block then a line comment", "package p\n\n/* a\nb */\n// c\nfunc A() {}\n", map[string][2]int{"A": {3, 5}}},
		{"two blocks on a line, the second spans lines", "package p\n\n/* a */ /* b\nc\n*/\nfunc A() {}\n", map[string][2]int{"A": {3, 5}}},
		{"a double-star close", "package p\n\n/**\n * a\n **/\nfunc A() {}\n", map[string][2]int{"A": {3, 5}}},
	} {
		for _, eol := range []string{"\n", "\r\n", "mixed"} {
			src := tc.src
			switch eol {
			case "\r\n":
				src = strings.ReplaceAll(src, "\n", "\r\n")
			case "mixed":
				// every second newline is CRLF
				var b strings.Builder
				n := 0
				for _, c := range src {
					if c == '\n' {
						n++
						if n%2 == 0 {
							b.WriteByte('\r')
						}
					}
					b.WriteRune(c)
				}
				src = b.String()
			}
			t.Run(tc.name+"/"+strings.ReplaceAll(strings.ReplaceAll(eol, "\r", "cr"), "\n", "lf"), func(t *testing.T) {
				res := extract(t, r, "p.go", src)
				for _, s := range res.Symbols {
					if w, ok := tc.want[s.Name]; ok && [2]int{s.DocLine, s.DocEndLine} != w {
						t.Errorf("%s: doc span %d-%d, want %v", s.Name, s.DocLine, s.DocEndLine, w)
					}
				}
			})
		}
	}
}
