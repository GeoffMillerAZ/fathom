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

// briefRows runs args with and without -brief and returns both outputs' rows
// by their row name, after the exit code, stderr line, rerun and schema match.
func briefRows(t *testing.T, args ...string) (full, brief map[string][]string, out string) {
	t.Helper()
	long, errw, code := runGraph(t, args...)
	shortArgs := append([]string{args[0], "-brief"}, args[1:]...)
	short, shortErr, shortCode := runGraph(t, shortArgs...)
	if shortCode != code || shortErr != errw {
		t.Fatalf("%v: exit %d %q, with -brief %d %q", args, code, errw, shortCode, shortErr)
	}
	if again, _, _ := runGraph(t, shortArgs...); again != short {
		t.Errorf("%v: a rerun differs", args)
	}
	if err := validateRows(validator(t, args[0]), short); err != nil {
		t.Errorf("%v: %v", args, err)
	}
	split := func(s string) map[string][]string {
		rows := map[string][]string{}
		for _, line := range strings.Split(strings.TrimSuffix(s, "\n"), "\n") {
			var r struct {
				Row string `json:"row"`
			}
			if err := json.Unmarshal([]byte(line), &r); err != nil {
				t.Fatal(err)
			}
			rows[r.Row] = append(rows[r.Row], line)
		}
		return rows
	}
	return split(long), split(short), short
}

// reasonCounts counts the entries of a full list by reason.
func reasonCounts(list any) map[string]int {
	counts := map[string]int{}
	entries, _ := list.([]any)
	for _, e := range entries {
		counts[e.(map[string]any)["reason"].(string)]++
	}
	return counts
}

func briefCounts(t *testing.T, list any) map[string]int {
	t.Helper()
	counts := map[string]int{}
	entries, _ := list.([]any)
	for _, e := range entries {
		g := e.(map[string]any)
		counts[g["reason"].(string)] += int(g["count"].(float64))
		paths := g["first_paths"].([]any)
		if len(paths) == 0 || len(paths) > 5 {
			t.Errorf("first paths %v", paths)
		}
	}
	return counts
}

func object(t *testing.T, line string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestBriefTreeSkipsCounts(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module m\n\ngo 1.22\n")
	write("a.go", "package m\n\nfunc Target() int { return 1 }\n")
	for i := range 30 {
		write(fmt.Sprintf("c%02d.go", i), fmt.Sprintf("package m\n\nfunc Caller%02d() int { return Target() }\n", i))
	}
	for i := range 2000 {
		name := fmt.Sprintf("unread%04d.go", i)
		write(name, "package m\n")
		if err := os.Chmod(filepath.Join(root, name), 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.ReadFile(filepath.Join(root, "unread0000.go")); err == nil {
		t.Skip("this user reads a file with no read permission")
	}
	bound := []string{"-root", root}
	under := func(out string) {
		t.Helper()
		if len(out) >= 16<<10 {
			t.Errorf("brief answer is %d bytes", len(out))
		}
	}

	for _, c := range []struct {
		verb, row string
		arg       string
	}{{"occurrences", "file", "Target"}, {"find", "symbol", "Target"}} {
		full, brief, out := briefRows(t, append(append([]string{c.verb}, bound...), c.arg)...)
		under(out)
		if len(full[c.row]) == 0 || !slices.Equal(full[c.row], brief[c.row]) {
			t.Errorf("%s rows differ: %v / %v", c.verb, full[c.row], brief[c.row])
		}
		whole, short := object(t, full["summary"][0]), object(t, brief["summary"][0])
		want, got := reasonCounts(whole["skipped"]), briefCounts(t, short["skipped_counts"])
		if want["unreadable"] != 2000 || !reflect.DeepEqual(want, got) || short["skipped"] != nil ||
			short["brief"] != true || short["files_read"] != whole["files_read"] {
			t.Errorf("%s summary %v, want counts %v", c.verb, short, want)
		}
	}

	full, brief, out := briefRows(t, append(append([]string{"pack"}, bound...), "-budget", "400", "-at", "a.go:3")...)
	under(out)
	if !slices.Equal(full["span"], brief["span"]) {
		t.Errorf("spans differ: %v / %v", full["span"], brief["span"])
	}
	steps, referrers := map[string]int{}, []string{}
	for _, line := range full["omitted"] {
		step := object(t, line)["step"].(string)
		steps[step]++
		if step == "referrer" && len(referrers) < 20 {
			referrers = append(referrers, line)
		}
	}
	if steps["referrer"] <= 20 || !slices.Equal(brief["omitted"], referrers) {
		t.Errorf("omitted rows %v of %v", brief["omitted"], steps)
	}
	got := map[string]int{}
	for _, line := range brief["omitted_counts"] {
		g := object(t, line)
		got[g["step"].(string)] = int(g["count"].(float64))
	}
	if !reflect.DeepEqual(steps, got) {
		t.Errorf("omitted counts %v, want %v", got, steps)
	}
	for _, kind := range []string{"unread", "stop", "unheld"} {
		want, got := map[string]int{}, map[string]int{}
		for _, line := range full[kind] {
			want[object(t, line)["reason"].(string)]++
		}
		for _, line := range brief[kind+"_counts"] {
			g := object(t, line)
			got[g["reason"].(string)] = int(g["count"].(float64))
		}
		if len(brief[kind]) != 0 || !reflect.DeepEqual(want, got) {
			t.Errorf("%s counts %v, want %v", kind, got, want)
		}
	}
	if len(full["unread"]) < 2000 {
		t.Errorf("%d unread rows", len(full["unread"]))
	}
	whole, short := object(t, full["summary"][0]), object(t, brief["summary"][0])
	if delete(short, "brief"); !reflect.DeepEqual(whole, short) {
		t.Errorf("pack summary %v, want %v", short, whole)
	}

	write("doc.md", "[gone](missing.md) [here](a.go)\n")
	for _, extra := range [][]string{nil, {"-broken"}, {"-broken", "-base", root}} {
		args := append(append([]string{"links"}, bound...), extra...)
		long, errw, code := runGraph(t, args...)
		out, shortErr, shortCode := runGraph(t, append(args, "-brief")...)
		if shortCode != code || shortErr != errw {
			t.Fatalf("%v: exit %d %q, with -brief %d %q", args, code, errw, shortCode, shortErr)
		}
		under(out)
		if err := validator(t, "links-brief")([]byte(out)); err != nil {
			t.Errorf("%v: %v", args, err)
		}
		whole, short := object(t, long), object(t, out)
		sameKeys(t, whole, short, "links", "files_read", "undecided", "markdown_images")
		sides := func(list any, count func(map[string]any) int) map[string]int {
			m := map[string]int{}
			for _, e := range list.([]any) {
				g := e.(map[string]any)
				side, _ := g["side"].(string)
				m[side+" "+g["reason"].(string)] += count(g)
			}
			return m
		}
		want := sides(whole["skipped"], func(map[string]any) int { return 1 })
		got := sides(short["skipped_counts"], func(g map[string]any) int { return int(g["count"].(float64)) })
		if len(want) == 0 || !reflect.DeepEqual(want, got) || short["skipped"] != nil || short["brief"] != true {
			t.Errorf("%v: skips %v, want %v", args, got, want)
		}
	}
	if _, _, code := runGraph(t, "links", "-root", root, "-broken", "-sarif", "-brief"); code != 2 {
		t.Errorf("links -brief -sarif exit %d", code)
	}
}
