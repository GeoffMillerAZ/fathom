package deps

// LX-67 round 3, item 7: every reach target ends in exactly one outcome of a
// closed list, and a target proven outside the tree names a rule of a closed
// list. The test reads the constants from the source, so a new outcome or
// rule fails it until this list and the reading name it.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var wantNeedsOutcomes = []needsOutcome{"kept", "followed", "outside", "stopper"}

var wantNeedsOutsideRules = []string{
	"standard library",
	"module outside the tree",
	"no package in the module",
	"search path outside the tree",
	"absolute or above the root",
}

// needsSourceConsts lists the constants of needs.go whose declared type is
// typ, or whose name starts with prefix.
func needsSourceConsts(t *testing.T, typ, prefix string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), "needs.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.CONST {
			continue
		}
		for _, spec := range g.Specs {
			v := spec.(*ast.ValueSpec)
			id, _ := v.Type.(*ast.Ident)
			for _, name := range v.Names {
				if (typ != "" && id != nil && id.Name == typ) || (prefix != "" && id == nil && strings.HasPrefix(name.Name, prefix)) {
					out = append(out, name.Name)
				}
			}
		}
	}
	return out
}

func TestNeedsOutcomesAreAClosedList(t *testing.T) {
	if !slices.Equal(needsOutcomes, wantNeedsOutcomes) {
		t.Errorf("outcomes %v, want %v", needsOutcomes, wantNeedsOutcomes)
	}
	if got := needsSourceConsts(t, "needsOutcome", ""); len(got) != len(wantNeedsOutcomes) {
		t.Errorf("needs.go declares outcomes %v, want exactly %d", got, len(wantNeedsOutcomes))
	}
	if !slices.Equal(needsOutsideRules, wantNeedsOutsideRules) {
		t.Errorf("outside rules %v, want %v", needsOutsideRules, wantNeedsOutsideRules)
	}
	if got := needsSourceConsts(t, "", "needsOutside"); len(got) != len(wantNeedsOutsideRules) {
		t.Errorf("needs.go declares outside rules %v, want exactly %d", got, len(wantNeedsOutsideRules))
	}
}

// Every target of a fixture with each reach kind ends in one outcome from the
// list, a rule exactly when it is outside, and none is dropped.
func TestNeedsEveryTargetEndsInOneOutcome(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n\ntool example.com/m/lib/gen\n\ntool example.org/remote\n\n" +
			"require example.org/local v0.0.0\n\nreplace example.org/local => ./local\n",
		"local/go.mod":   "module example.org/local\n\ngo 1.24\n",
		"local/pkg/p.go": "package p\n",
		"sub/go.mod":     "module example.com/m/sub\n\ngo 1.24\n",
		"sub/x/x.go":     "package x\n",
		"cmd/app/main.go": "package main\n\nimport (\n\t_ \"fmt\"\n\t_ \"example.org/remote/pkg\"\n\t_ \"example.com/m/lib/a\"\n" +
			"\t_ \"example.com/m/mid\"\n\t_ \"example.com/m/nothing\"\n\t_ \"example.com/m/sub/x\"\n\t_ \"example.org/local/pkg\"\n\t_ \"embed\"\n\t_ \"unsafe\"\n)\n\n" +
			"//go:embed data.txt\nvar data string\n\n//go:linkname f example.com/m/lib/b.f\nfunc f()\n\nfunc main() {}\n",
		"cmd/app/data.txt": "x\n",
		"mid/mid.go":       "package mid\n\n// #cgo CFLAGS: -I${SRCDIR} -I/usr/include -DX=1 -isystem x\n// #include <stdio.h>\nimport \"C\"\n",
		"lib/a/a.go":       "package a\n\nimport \"C\"\n\nimport _ \"embed\"\n\n//go:embed a.txt\nvar data string\n",
		"lib/a/a.txt":      "a\n",
		"lib/a/a.c":        "#include \"a.h\"\n#include \"missing.h\"\n#include \"../b/b.h\"\n#include \"/abs.h\"\n",
		"lib/a/a.h":        "int a;\n",
		"lib/b/b.go":       "package b\n\nfunc f() {}\n",
		"lib/b/b.h":        "int b;\n",
		"lib/gen/main.go":  "package main\n\nfunc main() {}\n",
	}
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, trace, err := needsRead(t.Context(), os.DirFS(root), NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, d := range trace {
		if !slices.Contains(needsOutcomes, d.Outcome) {
			t.Errorf("%v: outcome %q is not in the closed list", d, d.Outcome)
		}
		if (d.Outcome == needsOutsideTarget) != (d.Rule != "") || (d.Rule != "" && !slices.Contains(needsOutsideRules, d.Rule)) {
			t.Errorf("%v: rule %q does not fit outcome %q", d, d.Rule, d.Outcome)
		}
		key := d.From.Kind + " " + d.From.File + " " + d.Target
		if _, dup := got[key]; dup {
			t.Errorf("%s decided twice", key)
		}
		got[key] = string(d.Outcome) + " " + d.Rule
	}
	want := map[string]string{
		"tool line go.mod example.com/m/lib/gen":                                     "kept ",
		"tool line go.mod example.org/remote":                                        "outside module outside the tree",
		"import cmd/app/main.go fmt":                                                 "outside standard library",
		"import cmd/app/main.go embed":                                               "outside standard library",
		"import cmd/app/main.go unsafe":                                              "outside standard library",
		"import cmd/app/main.go example.org/remote/pkg":                              "outside module outside the tree",
		"import cmd/app/main.go example.com/m/lib/a":                                 "kept ",
		"import cmd/app/main.go example.com/m/mid":                                   "followed ",
		"import cmd/app/main.go example.com/m/nothing":                               "outside no package in the module",
		"import cmd/app/main.go example.com/m/sub/x":                                 "outside module outside the tree",
		"import cmd/app/main.go example.org/local/pkg":                               "followed ",
		"embed cmd/app/main.go cmd/app/data.txt":                                     "followed ",
		"linkname cmd/app/main.go example.com/m/lib/b":                               "kept ",
		"import mid/mid.go C":                                                        "outside standard library",
		"search directory mid/mid.go -I${SRCDIR}":                                    "followed ",
		"search directory mid/mid.go -I/usr/include":                                 "outside absolute or above the root",
		"native mid/mid.go #cgo CFLAGS: -I${SRCDIR} -I/usr/include -DX=1 -isystem x": "stopper ",
		"include mid/mid.go x":                                                       "outside search path outside the tree",
		"include mid/mid.go stdio.h":                                                 "outside search path outside the tree",
		"import lib/a/a.go C":                                                        "outside standard library",
		"import lib/a/a.go embed":                                                    "outside standard library",
		"embed lib/a/a.go lib/a/a.txt":                                               "kept ",
		"include lib/a/a.c a.h":                                                      "kept ",
		"include lib/a/a.c missing.h":                                                "outside search path outside the tree",
		"include lib/a/a.c ../b/b.h":                                                 "stopper ",
		"include lib/a/a.c /abs.h":                                                   "outside absolute or above the root",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: got %q, want %q", k, got[k], v)
		}
	}
	for k, v := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("unexpected decision %s: %s", k, v)
		}
	}
}
