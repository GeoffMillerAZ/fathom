package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// K156: the graph's per-file path skip admits exactly what the dependency
// reader admits as a tracked path (LX-63). A bracketed or quoted tracked name
// is literal data, never a whole-batch refusal.
var graphTreePathTable = []struct {
	path  string
	admit bool
}{
	{"app/[id]/page.ts", true}, {"app/(g)/{a,b}/#x/page.ts", true}, {"app/q\"x/mod.ts", true},
	{"app/two words/a.ts", true}, {"app/日本語/a.ts", true}, {"app/won't/a.ts", true},
	{`app/back\slash/a.ts`, true}, {"app/a,b/a.ts", true}, {"plain/a.ts", true},
	{"", false}, {".", false}, {"..", false}, {"a/./b", false}, {"a/../b", false}, {"/a", false},
	{"a/", false}, {"a//b", false}, {"a\x00b", false}, {"a\x01b", false}, {"a\tb", false},
	{"a\nb", false}, {"a\x7fb", false}, {"a\u0080b", false}, {"a\u0085b", false},
	{"a\u009fb", false}, {"a/\xffb", false}, {strings.Repeat("a", 513), false},
}

// Three oracles must agree on every row: the written expectation, the graph's
// admission (validTreePath, which readGraphDeps uses), and the reader itself
// (ReadFiles on that single input returns ErrInput exactly when refused).
func TestGraphReadPathAgreesWithDeps(t *testing.T) {
	root := t.TempDir()
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range graphTreePathTable {
		p := row.path
		if got := validTreePath(p); got != row.admit {
			t.Errorf("%q: validTreePath=%v, want %v", p, got, row.admit)
		}
		_, rerr := reader.ReadFiles(t.Context(), repo.FS(), []deps.Input{{Path: p}})
		if readerRefuses := errors.Is(rerr, deps.ErrInput); readerRefuses == row.admit {
			t.Errorf("%q: reader refuses=%v, want admit=%v (%v)", p, readerRefuses, row.admit, rerr)
		}
		if row.admit {
			if err := os.MkdirAll(filepath.Join(root, filepath.Dir(p)), 0o755); err == nil {
				_ = os.WriteFile(filepath.Join(root, p), []byte("export const a = 1;\n"), 0o644)
			}
		}
		_, skipped, err := readGraphDeps(t.Context(), repo, []string{p}, defaultTreeLimits(), reader)
		if err != nil {
			t.Fatalf("%q: %v", p, err)
		}
		refused := slices.ContainsFunc(skipped, func(s linkSkip) bool { return s.Reason == "invalid-path" })
		if refused == row.admit {
			t.Errorf("%q: graph refused=%v, want admit=%v (%+v)", p, refused, row.admit, skipped)
		}
	}
}

func TestGraphBracketedTrackedPathIsReadAndDisclosed(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{
		"package.json":     `{"name":"w","private":true}` + "\n",
		"app/[id]/page.ts": "import { u } from \"../../lib/util\";\nexport const p = u;\n",
		"app/q\"x/mod.ts":  "import { u } from \"../../lib/util\";\nexport const q = u;\n",
		"lib/util.ts":      "export const u = 1;\n",
		"app/main.ts":      "export const m = 1;\n",
	} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, errw, code := runGraph(t, "closure", "-root", root, "-reverse", "lib/util.ts")
	if code != 0 {
		t.Fatalf("exit %d, whole-batch refusal: %s", code, errw)
	}
	d := decodeGraph(t, out)
	for _, id := range []string{"f:app/[id]/page.ts", "f:app/q\"x/mod.ts"} {
		if !slices.Contains(d.nodeIDs(), id) {
			t.Errorf("reverse closure lacks %q: %v\n%s", id, d.nodeIDs(), out)
		}
	}
	if strings.Contains(out, "invalid-path") {
		t.Errorf("a literal tracked path was skipped as invalid:\n%s", out)
	}
	dot, errw, code := runGraph(t, "closure", "-root", root, "-reverse", "-format", "dot", "lib/util.ts")
	if code != 0 {
		t.Fatalf("dot exit %d: %s", code, errw)
	}
	if err := checkDOT(dot); err != nil {
		t.Fatalf("dot grammar: %v\n%s", err, dot)
	}
	if !strings.Contains(dot, `f:app/[id]/page.ts`) || !strings.Contains(dot, `f:app/q\"x/mod.ts`) {
		t.Errorf("DOT lacks the escaped literal ids:\n%s", dot)
	}
}

// K213, K214: the usage text and schemas state the endpoint, depth-limit and
// bounded-reverse rules, and do not promise that no shorter path hides.
func TestGraphUsageAndSchemasStateTheCompletenessRules(t *testing.T) {
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	for name, text := range map[string]string{
		"closure usage":    closureUsage,
		"closure schema":   read("schemas/closure.schema.json"),
		"closure schema 2": read("../../docs/schema/fathom-lang/closure.schema.json"),
	} {
		for _, want := range []string{"Going forward", "depth limit", "minus one arc", "upper bound"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
	for name, text := range map[string]string{
		"paths usage":    pathsUsage,
		"paths schema":   read("schemas/paths.schema.json"),
		"paths schema 2": read("../../docs/schema/fathom-lang/paths.schema.json"),
	} {
		if strings.Contains(text, "no shorter one hides") || strings.Contains(text, "at either endpoint") {
			t.Errorf("%s still promises that no shorter path hides", name)
		}
		for _, want := range []string{"nearer the start", "reachable from the start", "keeps the answer incomplete"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q", name, want)
			}
		}
	}
}
