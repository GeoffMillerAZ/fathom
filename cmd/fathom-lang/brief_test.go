package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func briefBoth(t *testing.T, schema string, args ...string) (full, brief map[string]any, briefBytes string) {
	t.Helper()
	out, errw, code := runGraph(t, args...)
	short, shortErr, shortCode := runGraph(t, append([]string{args[0], "-brief"}, args[1:]...)...)
	if shortCode != code || shortErr != errw {
		t.Fatalf("%v: exit %d %q, with -brief %d %q", args, code, errw, shortCode, shortErr)
	}
	if again, _, _ := runGraph(t, append([]string{args[0], "-brief"}, args[1:]...)...); again != short {
		t.Errorf("%v: a rerun differs", args)
	}
	if err := validator(t, schema)([]byte(short)); err != nil {
		t.Errorf("%v: %v", args, err)
	}
	if err := json.Unmarshal([]byte(out), &full); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(short), &brief); err != nil {
		t.Fatal(err)
	}
	if brief["brief"] != true || brief["schema_version"] != float64(1) {
		t.Errorf("%v: markers %v %v", args, brief["brief"], brief["schema_version"])
	}
	return full, brief, short
}

func sameKeys(t *testing.T, full, brief map[string]any, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if !reflect.DeepEqual(full[k], brief[k]) {
			t.Errorf("%s differs: %v / %v", k, full[k], brief[k])
		}
	}
}

func stopCounts(t *testing.T, full, brief map[string]any) {
	t.Helper()
	want, got := map[string]float64{}, map[string]float64{}
	for _, s := range full["stoppers"].([]any) {
		codes := map[string]bool{}
		for _, st := range s.(map[string]any)["stops"].([]any) {
			codes[st.(map[string]any)["code"].(string)] = true
		}
		for c := range codes {
			want[c]++
		}
	}
	for _, s := range brief["stoppers"].([]any) {
		g := s.(map[string]any)
		got[g["code"].(string)] = g["files"].(float64)
		if g["first_path"] == "" || strings.HasPrefix(g["first_path"].(string), "file:") {
			t.Errorf("first position %v", g)
		}
	}
	if !reflect.DeepEqual(want, got) {
		t.Errorf("stop counts %v, want %v", got, want)
	}
}

func TestBriefGraphKeepsAnswers(t *testing.T) {
	full, brief, _ := briefBoth(t, "closure-brief", "closure", "-root", graphRoot, "-reverse", "lib/lib.go")
	sameKeys(t, full, brief, "seeds", "nodes", "arcs", "complete", "tree_complete", "skipped")
	stopCounts(t, full, brief)
	tree := brief["provenance"].(map[string]any)["trees"].([]any)[0].(map[string]any)
	whole := full["provenance"].(map[string]any)["trees"].([]any)[0].(map[string]any)
	if tree["inputs"] != nil || tree["input_count"] != float64(len(whole["inputs"].([]any))) || tree["tree_digest"] != whole["tree_digest"] {
		t.Errorf("provenance tree %v", tree)
	}
	// -brief chooses the form only, so both name one reader.
	if !reflect.DeepEqual(full["provenance"].(map[string]any)["reader_identity"], brief["provenance"].(map[string]any)["reader_identity"]) {
		t.Error("reader identity differs")
	}

	for _, args := range [][]string{
		{"affected", "-root", graphRoot, "lib/lib.go"},
		{"affected", "-root", graphRoot, "-kinds", "deps,links,order", "ts/util.ts"},
	} {
		full, brief, _ = briefBoth(t, "affected-brief", args...)
		sameKeys(t, full, brief, "changed", "core", "go_packages")
		stopCounts(t, full, brief)
		reached, unreached := []any{}, 0
		for _, f := range full["widened"].([]any) {
			if f.(map[string]any)["reached"] == true {
				reached = append(reached, f)
			} else {
				unreached++
			}
		}
		if !reflect.DeepEqual(brief["widened"], reached) || brief["widened_unreached"] != float64(unreached) {
			t.Errorf("widened %v and %v, want %v and %d", brief["widened"], brief["widened_unreached"], reached, unreached)
		}
	}
}

func TestBriefGraphCutsStoppedFiles(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("lib.js", "export const a = 1\n")
	for i := range 500 {
		write(fmt.Sprintf("s%03d.js", i), "const a = require(process.argv[2])\n")
	}
	full, brief, out := briefBoth(t, "closure-brief", "closure", "-root", root, "-reverse", "lib.js")
	stopCounts(t, full, brief)
	sameKeys(t, full, brief, "nodes", "arcs")
	if len(full["stoppers"].([]any)) != 500 {
		t.Fatalf("%d stoppers", len(full["stoppers"].([]any)))
	}
	if len(out) > 8<<10 {
		t.Errorf("brief closure is %d bytes", len(out))
	}
	full, brief, out = briefBoth(t, "affected-brief", "affected", "-root", root, "lib.js")
	stopCounts(t, full, brief)
	if len(out) > 8<<10 || brief["widened_unreached"] != float64(500) {
		t.Errorf("brief affected is %d bytes, %v unreached", len(out), brief["widened_unreached"])
	}
}

func TestBriefReviewKeepsSymbols(t *testing.T) {
	trees := [2]string{t.TempDir(), t.TempDir()}
	for i, text := range []string{
		"package a\n\nfunc Keep() int { return 1 }\n\nfunc Sig() {}\n\nfunc Gone() {}\n",
		"package a\n\nfunc Keep() int { return 2 }\n\nfunc Sig(n int) {}\n\nfunc New() { println() }\n",
	} {
		if err := os.WriteFile(filepath.Join(trees[i], "a.go"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, i := range map[string]int{"added.go": 1, "removed.go": 0} {
		if err := os.WriteFile(filepath.Join(trees[i], name), []byte("package a\n\n// "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i, text := range []string{"package a\n", "package a\n\nfunc {\n"} {
		if err := os.WriteFile(filepath.Join(trees[i], "broken.go"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	full, brief, _ := briefBoth(t, "review-brief", "review", trees[0], trees[1])
	sameKeys(t, full, brief, "header", "files", "hazards", "tests", "properties", "inputs", "syntax")
	var want, got []string
	for _, f := range full["symbols"].(map[string]any)["files"].([]any) {
		for _, e := range f.(map[string]any)["entries"].([]any) {
			e := e.(map[string]any)
			want = append(want, fmt.Sprint(f.(map[string]any)["path"], e["kind"], e["identity"].(map[string]any)["name"]))
		}
	}
	signatures := map[string]any{}
	for _, e := range brief["symbols"].(map[string]any)["entries"].([]any) {
		e := e.(map[string]any)
		got = append(got, fmt.Sprint(e["path"], e["kind"], e["name"]))
		signatures[e["name"].(string)] = e["signature_changed"]
	}
	if len(want) != 4 || !slices.Equal(got, want) {
		t.Errorf("symbols %v, want %v", got, want)
	}
	if !reflect.DeepEqual(signatures, map[string]any{"Keep": "no", "Sig": "yes", "Gone": nil, "New": nil}) {
		t.Errorf("signatures %v", signatures)
	}
	var kept []any
	var paths []string
	for _, row := range full["changed_files"].([]any) {
		if path := row.(map[string]any)["path"].(string); path != "a.go" {
			kept, paths = append(kept, row), append(paths, path)
		}
	}
	if !slices.Equal(paths, []string{"added.go", "broken.go", "removed.go"}) || !reflect.DeepEqual(brief["changed_files"], kept) {
		t.Errorf("changed rows %v, want %v", brief["changed_files"], kept)
	}
}

func TestBriefUsage(t *testing.T) {
	for _, args := range [][]string{
		{"closure", "-brief", "-rows", "-root", graphRoot, "lib/lib.go"},
		{"closure", "-brief", "-format", "dot", "-root", graphRoot, "lib/lib.go"},
		{"closure", "-brief", "-reverse", "-go-packages", "-root", graphRoot, "lib/lib.go"},
		{"affected", "-brief", "-keys", "-root", graphRoot},
		{"review", "-brief", "-sarif", graphRoot, graphRoot},
	} {
		if out, errw, code := runGraph(t, args...); code != 2 || out != "" {
			t.Errorf("%v: exit %d %q %q", args, code, out, errw)
		}
	}
}

// Members of one name are told apart by their owner or their heading path.
func TestBriefReviewKeepsIdentity(t *testing.T) {
	trees := [2]string{t.TempDir(), t.TempDir()}
	for i, n := range []string{"1", "2"} {
		for name, text := range map[string]string{
			"a.py": "class A:\n    def run(self):\n        return N\n\n\nclass B:\n    def run(self):\n        return N\n",
			"a.md": "# A\n\n## Use\n\nN\n\n# B\n\n## Use\n\nN\n",
		} {
			if err := os.WriteFile(filepath.Join(trees[i], name), []byte(strings.ReplaceAll(text, "N", n)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	full, brief, _ := briefBoth(t, "review-brief", "review", trees[0], trees[1])
	var want, got []string
	for _, f := range full["symbols"].(map[string]any)["files"].([]any) {
		for _, e := range f.(map[string]any)["entries"].([]any) {
			id := e.(map[string]any)["identity"].(map[string]any)
			want = append(want, fmt.Sprint(f.(map[string]any)["path"], id["name"], id["owner"], id["heading_path"]))
		}
	}
	for _, e := range brief["symbols"].(map[string]any)["entries"].([]any) {
		e := e.(map[string]any)
		owner := e["owner"]
		if owner == nil {
			owner = ""
		}
		got = append(got, fmt.Sprint(e["path"], e["name"], owner, e["heading_path"]))
	}
	if !slices.Equal(got, want) || len(slices.Compact(slices.Sorted(slices.Values(got)))) != len(got) {
		t.Errorf("identities %q, want %q", got, want)
	}
}

// A first position in a graph of several roots names its root.
func TestBriefClosureNamesRoot(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	for path, text := range map[string]string{
		filepath.Join(a, "lib.js"):  "export const a = 1\n",
		filepath.Join(b, "stop.js"): "const a = require(process.argv[2])\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	full, brief, out := briefBoth(t, "closure-brief", "closure", "-root", "f="+a, "-root", "two="+b, "-reverse", "f:lib.js")
	stopCounts(t, full, brief)
	stops := brief["stoppers"].([]any)
	if len(stops) == 0 {
		t.Fatalf("no stoppers: %s", out)
	}
	for _, s := range stops {
		g := s.(map[string]any)
		if g["first_root"] != "two" || g["first_path"] != "stop.js" {
			t.Errorf("first position %v", g)
		}
	}
}
