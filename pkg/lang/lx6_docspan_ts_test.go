package lang_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// lx6Fixtures is the fixture of each LX-6 Phase 2 dialect, with the labels the prereg froze beside it
// (docs/bench/readings/library-excellence/lx-6-docspan-preregistration.md).
var lx6Fixtures = []struct{ dialect, path string }{
	{"c", "testdata/lx6/c/shapes.c"},
	{"cpp", "testdata/lx6/cpp/shapes.cpp"},
	{"csharp", "testdata/lx6/csharp/Shapes.cs"},
	{"java", "testdata/lx6/java/Shapes.java"},
	{"javascript", "testdata/lx6/javascript/shapes.js"},
	{"python", "testdata/lx6/python/shapes.py"},
	{"rust", "testdata/lx6/rust/shapes.rs"},
	{"typescript", "testdata/lx6/typescript/shapes.ts"},
}

// TestLX6DocSpanFixtures (LX-6 Phase 2, PR step 9): the reader gives every committed fixture label exactly, in
// all eight tree-sitter dialects: every symbol has a label, every label a symbol, and each span equals its label.
// A miss is a shortfall and any other difference a wrong binding; the bar is zero of both. No dialect is skipped.
func TestLX6DocSpanFixtures(t *testing.T) {
	r := newReader(t)
	for _, fx := range lx6Fixtures {
		t.Run(fx.dialect, func(t *testing.T) {
			src, err := os.ReadFile(fx.path)
			if err != nil {
				t.Fatal(err)
			}
			labels := readDocLabels(t, fx.path+".docspan.json")
			res := extract(t, r, filepath.Base(fx.path), string(src))
			if res.Dialect != fx.dialect || res.Incomplete || res.Skipped != "" {
				t.Fatalf("read as %q, incomplete %v, skipped %q: %v", res.Dialect, res.Incomplete, res.Skipped, res.Notes)
			}
			want := map[string]docLabel{}
			for _, l := range labels {
				if !strings.HasPrefix(l.Truth, "native:") && !strings.HasPrefix(l.Truth, "hand-labelled") {
					t.Errorf("label %s@%d: truth %q is neither native nor hand-labelled", l.Key, l.Line, l.Truth)
				}
				k := fmt.Sprintf("%s@%d", l.Key, l.Line)
				if _, dup := want[k]; dup {
					t.Fatalf("duplicate label %s", k)
				}
				want[k] = l
			}
			var matched, bound, missed, wrong int
			for _, s := range res.Symbols {
				k := fmt.Sprintf("%s@%d", s.Key, s.Line)
				l, ok := want[k]
				if !ok {
					t.Errorf("symbol %s (%s) has no label", k, s.Kind)
					continue
				}
				delete(want, k)
				switch {
				case s.DocLine == l.DocLine && s.DocEndLine == l.DocEndLine:
					matched++
					if l.DocLine > 0 {
						bound++
					}
				case s.DocLine == 0 && s.DocEndLine == 0:
					missed++
					t.Errorf("shortfall %s (%s, %s): read no doc span, label %d-%d", k, s.Kind, l.Shape, l.DocLine, l.DocEndLine)
				default:
					wrong++
					t.Errorf("wrong binding %s (%s, %s): doc span %d-%d, label %d-%d", k, s.Kind, l.Shape, s.DocLine, s.DocEndLine, l.DocLine, l.DocEndLine)
				}
			}
			for k := range want {
				t.Errorf("label %s has no symbol", k)
			}
			t.Logf("%s: symbols=%d matched=%d bound=%d shortfall=%d wrong=%d", fx.dialect, len(res.Symbols), matched, bound, missed, wrong)
			if bound == 0 {
				t.Errorf("no symbol bound a doc: the fixture does not exercise the binder")
			}
		})
	}
}

// TestLX6DocSpansNeverBindKinds (PR step 3): the kinds whose rule never binds read 0 even under a doc-form
// block: python variables, fields and type aliases, and the module symbol the engine mints for javascript,
// typescript and cpp. The minted module starts at byte 0, so the rule itself finds nothing above it: the binder
// has no module skip outside python (K494).
func TestLX6DocSpansNeverBindKinds(t *testing.T) {
	r := newReader(t)
	for _, tc := range []struct {
		path, src string
		kinds     []string
	}{
		{"m.py", "\"\"\"Module doc.\"\"\"\n\n#: doc\nX = 1\n\"\"\"X attribute docstring.\"\"\"\n\n# doc\ntype Pair = tuple[int, int]\n\"\"\"Pair attribute docstring.\"\"\"\n\n\nclass C:\n    \"\"\"C doc.\"\"\"\n\n    #: doc\n    y = 2\n    \"\"\"y attribute docstring.\"\"\"\n\n    def __init__(self):\n        \"\"\"Init doc.\"\"\"\n        self.z = 3\n        \"\"\"z attribute docstring.\"\"\"\n",
			[]string{"PythonVar", "PythonField", "PythonTypeAlias"}},
		{"m.js", "/** File doc. */\nconst a = 1;\n", []string{"JSModule"}},
		{"m.ts", "/** File doc. */\nexport const a = 1;\n", []string{"JSModule"}},
		{"m.cpp", "// File doc.\nint f() { return 0; }\n", []string{"CppModule"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			res := extract(t, r, tc.path, tc.src)
			seen := map[string]bool{}
			bound := 0
			for _, s := range res.Symbols {
				if s.DocLine != 0 {
					bound++
				}
				for _, k := range tc.kinds {
					if s.Kind != k {
						continue
					}
					seen[k] = true
					if s.DocLine != 0 || s.DocEndLine != 0 {
						t.Errorf("%s (%s) reads doc span %d-%d, want 0", s.Key, s.Kind, s.DocLine, s.DocEndLine)
					}
				}
			}
			if bound == 0 {
				t.Errorf("control: no symbol bound a doc in %s: %+v", tc.path, res.Symbols)
			}
			for _, k := range tc.kinds {
				if !seen[k] {
					t.Errorf("no %s symbol in %s: %+v", k, tc.path, res.Symbols)
				}
			}
		})
	}
}

// TestLX6DocSpansZeroWhenIncompleteTS (PR step 4): a tree-sitter read that is not whole binds no doc span: an
// injected range read with its host (html script, a Vue component), a skipped file, and a read past its limit.
func TestLX6DocSpansZeroWhenIncompleteTS(t *testing.T) {
	r := newReader(t)
	const js = "/** f is documented. */\nfunction f() { return 0; }\n"
	if res := extract(t, r, "a.js", js); len(res.Symbols) < 1 || !hasDoc(res, "f", 1, 1) {
		t.Fatalf("control: the documented function reads %+v", res.Symbols)
	}
	for _, tc := range []struct{ path, src string }{
		{"p.html", "<html>\n<body>\n<script>\n" + js + "</script>\n</body>\n</html>\n"},
		{"c.vue", "<script>\n" + js + "export default {}\n</script>\n<template><div/></template>\n"},
	} {
		res := extract(t, r, tc.path, tc.src)
		if len(res.Symbols) == 0 {
			t.Errorf("%s: no symbols", tc.path)
		}
		for _, s := range res.Symbols {
			if s.DocLine != 0 || s.DocEndLine != 0 {
				t.Errorf("%s: %s reads doc span %d-%d from an injected range", tc.path, s.Key, s.DocLine, s.DocEndLine)
			}
		}
	}
	small := newReader(t, lang.WithLimits(lang.Limits{MaxFileBytes: 8}))
	if res := extract(t, small, "a.js", js); res.Skipped == "" || len(res.Symbols) != 0 {
		t.Errorf("a file over the limit must read skipped with no doc span: %+v", res)
	}
}

func hasDoc(res lang.Result, name string, line, end int) bool {
	for _, s := range res.Symbols {
		if s.Name == name && s.DocLine == line && s.DocEndLine == end {
			return true
		}
	}
	return false
}
