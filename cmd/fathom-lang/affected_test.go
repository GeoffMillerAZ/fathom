package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
)

var _ = registerVerbTest(verbTest{
	Name:   "affected",
	Recipe: "affected",
	Cases: map[string]recipeCase{"affected": {0, "affected", "json", func(t *testing.T, out, _ string) {
		var d affectedReport
		cookbookDecode(t, "affected", out, &d)
		if got := affectedNames(d.Core); !slices.Equal(got, []string{"web/index.ts", "web/lib.ts"}) || len(d.Stoppers) == 0 || len(d.Widened) == 0 {
			t.Errorf("affected recipe: %s", out)
		}
	}}},
	Schemas: map[string][]verbShape{"affected": {
		{"AffectedFile", jsonTags(compose.AffectedFile{})},
		{"Stopper", jsonTags(compose.StopperOut{})},
		{"GoPackage", jsonTags(compose.AffectedGoPackage{})},
	}},
	Goldens: []verbGolden{
		{"affected", []string{"affected", "-root", graphRoot, "lib/lib.go"}},
		{"affected", []string{"affected", "-root", graphRoot, "-kinds", "deps,links,order", "ts/util.ts"}},
	},
})

func affectedNames(files []compose.AffectedFile) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func TestAffectedGolden(t *testing.T) {
	out, errw, code := runGraph(t, "affected", "-root", graphRoot, "lib/lib.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	checkGolden(t, "graph-affected.json", []byte(out))
	if again, _, _ := runGraph(t, "affected", "-root", graphRoot, "lib/lib.go", "lib/lib.go"); again != out {
		t.Error("a rerun with the path named twice differs")
	}
}

func TestAffectedMarksTests(t *testing.T) {
	out, _, _ := runGraph(t, "affected", "-root", graphRoot, "lib/lib.go")
	var d affectedReport
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(d.Core, compose.AffectedFile{Path: "lib/lib_test.go", Role: "test"}) || !slices.Contains(d.Core, compose.AffectedFile{Path: "main.go", Role: "source"}) {
		t.Errorf("core %+v", d.Core)
	}
}

// ts/index.ts imports ts/util.ts. Without the deps feeder nothing reads that
// import, so the answer says so.
func TestAffectedNamesUnselectedFeeders(t *testing.T) {
	for kinds, unread := range map[string][]string{
		"links": {"build-context", "deps", "image-name", "order"},
		"order": {"build-context", "deps", "image-name", "links"},
		"deps":  {"build-context", "image-name", "links", "order"},
	} {
		out, errw, code := runGraph(t, "affected", "-root", graphRoot, "-kinds", kinds, "ts/util.ts")
		var d affectedReport
		if err := json.Unmarshal([]byte(out), &d); err != nil || code != 0 {
			t.Fatalf("%s: exit %d %v: %s", kinds, code, err, errw)
		}
		unfollowed := compose.DepsKindNames()
		if kinds == "deps" {
			unfollowed = []string{"config-ref"} // the Go files name go.mod, which is in the superset
		}
		if !slices.Equal(d.UnreadFeeders, unread) || !slices.Equal(d.UnfollowedKinds, unfollowed) {
			t.Errorf("%s: unread %v unfollowed %v, want %v %v", kinds, d.UnreadFeeders, d.UnfollowedKinds, unread, unfollowed)
		}
	}
}

func TestAffectedUsage(t *testing.T) {
	if _, _, code := runGraph(t, "affected", "-root", graphRoot); code != 2 {
		t.Errorf("no PATH: exit %d, want 2", code)
	}
	if out, _, code := runGraph(t, "affected", "-h"); code != 0 || out != affectedUsage {
		t.Errorf("-h: exit %d, %q", code, out)
	}
	if _, _, code := runGraph(t, "affected", "-root", graphRoot, "-kinds", "order", "main.go#main"); code != 2 {
		t.Errorf("a symbol: exit %d, want 2", code)
	}
	out, errw, code := runGraph(t, "affected", "-root", graphRoot, "gone.ts")
	var d affectedReport
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err)
	}
	if code != 1 || !strings.Contains(errw, "gone.ts was not read") || len(d.Widened) != 10 {
		t.Errorf("a deleted PATH: exit %d, %d widened, %s", code, len(d.Widened), errw)
	}
}

// A changed file that only a directory pattern names reaches the importer of
// its package.
func TestAffectedEmbedDirectory(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":            "module example.com/embed\n",
		"lib/lib.go":        "package lib\n\nimport _ \"embed\"\n\n//go:embed assets\nvar data string\n",
		"lib/assets/a.tmpl": "a\n",
		"main.go":           "package main\n\nimport _ \"example.com/embed/lib\"\n\nfunc main() {}\n",
	} {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, errw, _ := runGraph(t, "affected", "-root", root, "lib/assets/a.tmpl")
	var d affectedReport
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err, errw)
	}
	for _, name := range []string{"lib/lib.go", "main.go"} {
		if !slices.Contains(affectedNames(d.Core), name) {
			t.Errorf("core lacks %s: %+v", name, d.Core)
		}
	}
}

func TestAffectedGoConfig(t *testing.T) {
	out, errw, code := runGraph(t, "affected", "-root", graphRoot, "-go-config", "linux/amd64/cgo0", "lib/lib.go")
	var d affectedReport
	if err := json.Unmarshal([]byte(out), &d); err != nil || code != 0 {
		t.Fatalf("exit %d %v: %s", code, err, errw)
	}
	if d.GoConfig != "linux/amd64/cgo0" || d.OutsideBuild == nil || len(d.OutsideBuild) != 0 || len(d.GoPackages) == 0 {
		t.Errorf("answer: %s", out)
	}
	for _, args := range [][]string{
		{"-go-config", "plan9/386/cgo0", "lib/lib.go"},
		{"-go-config", "linux/amd64/cgo0", "ts/util.ts"},
		{"-go-config", "linux/amd64/cgo0", "-kinds", "deps", "lib/lib.go"},
	} {
		if _, _, code := runGraph(t, append([]string{"affected", "-root", graphRoot}, args...)...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}
