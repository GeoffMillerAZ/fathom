package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

func pathsTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestPathsReach(t *testing.T) {
	schema, errw, code := runGraph(t, "schema", "paths")
	if code != 0 {
		t.Fatal(errw)
	}
	check := schemaChecker(t, "paths", []byte(schema))
	web := pathsTree(t, map[string]string{
		"a.ts": "import './b';\n", "b.ts": "export {};\n", "c.ts": "export {};\n",
	})
	unmeasured := pathsTree(t, map[string]string{
		"a.ts": "import './b';\n", "b.ts": "export {};\n", "c.ts": "export {};\n", "README.md": "# read me\n",
	})
	hidden := pathsTree(t, map[string]string{
		"a.ts": "import './b';\n", "b.ts": "import('./' + process.argv[2]);\n", "c.ts": "export {};\n",
	})
	goTree := pathsTree(t, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.22\n",
		"app/main.go": "package main\n\nimport _ \"example.com/m/lib\"\n\nfunc main() {}\n",
		"lib/lib.go":  "package lib\n",
	})
	for _, c := range []struct {
		name, answer  string
		found         bool
		walk, blocked int
		code          int
		args          []string
	}{
		{"witness", "yes", true, 1, 0, 0, []string{"-root", web, "-deps-kinds", "import", "a.ts", "b.ts"}},
		{"vouched no", "no", false, 0, 0, 0, []string{"-root", web, "-deps-kinds", "import", "a.ts", "c.ts"}},
		{"default kinds are not vouched", "unknown", false, 0, 2, 0, []string{"-root", web, "a.ts", "c.ts"}},
		{"unread README", "unknown", false, 0, 1, 0, []string{"-root", unmeasured, "-deps-kinds", "import", "a.ts", "c.ts"}},
		{"hidden arc", "unknown", false, 0, 1, 0, []string{"-root", hidden, "-deps-kinds", "import", "a.ts", "c.ts"}},
		{"package to package", "yes", false, 2, 0, 0, []string{"-root", goTree, "d:app/", "d:lib/"}},
		{"file through a package", "yes", false, 2, 0, 0, []string{"-root", goTree, "app/main.go", "lib/lib.go"}},
		{"package not in the tree", "unknown", false, 0, 2, 1, []string{"-root", goTree, "-deps-kinds", "import", "d:lib/", "d:gone/"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, errw, code := runGraph(t, append([]string{"paths"}, c.args...)...)
			if code != c.code {
				t.Fatalf("exit %d, want %d: %s", code, c.code, errw)
			}
			if err := check([]byte(out)); err != nil {
				t.Error(err)
			}
			var got struct {
				From, To string
				Found    bool
				Reach    compose.ReachWitness
			}
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatal(err)
			}
			if got.Reach.Answer != c.answer || got.Found != c.found || len(got.Reach.Witness) != c.walk || len(got.Reach.Stoppers) != c.blocked {
				t.Errorf("found %v reach %+v", got.Found, got.Reach)
			}
			at := got.From
			for _, a := range got.Reach.Witness {
				if a.From != at {
					t.Errorf("arc %+v does not continue from %s", a, at)
				}
				at = a.To
			}
			if c.answer == "yes" && at != got.To {
				t.Errorf("witness ends at %s, want %s", at, got.To)
			}
			if again, _, _ := runGraph(t, append([]string{"paths"}, c.args...)...); again != out {
				t.Error("a second run differs")
			}
		})
	}
}

// A README also carries unsupported-construct. Two fully read files
// isolate the coverage check: only import is vouched, even with no stops.
func TestPathsCoverageOnly(t *testing.T) {
	root := pathsTree(t, map[string]string{"a.ts": "export {};\n", "b.ts": "export {};\n"})
	for _, kinds := range []string{"import", "import,embed"} {
		out, stderr, code := runGraph(t, "paths", "-root", root, "-deps-kinds", kinds, "a.ts", "b.ts")
		var doc pathsReport
		if err := json.Unmarshal([]byte(out), &doc); err != nil || code != 0 || !doc.Complete || len(doc.Stoppers) != 0 {
			t.Fatalf("%s: expected a complete graph, exit %d: %v %s %s", kinds, code, err, stderr, out)
		}
		if kinds == "import" {
			if doc.Reach.Answer != "no" || len(doc.Reach.Stoppers) != 0 {
				t.Errorf("vouched imports: %+v", doc.Reach)
			}
			continue
		}
		if doc.Reach.Answer != "unknown" || len(doc.Reach.Stoppers) != 1 {
			t.Fatalf("unvouched embed: %+v", doc.Reach)
		}
		stop := doc.Reach.Stoppers[0]
		if stop.ID != "f:a.ts" || len(stop.Stops) != 1 || stop.Stops[0].Code != "unmeasured-reader" ||
			stop.Stops[0].Reason != "coverage is not vouched for embed" {
			t.Errorf("expected only the embed coverage gap: %+v", stop)
		}
	}
}
