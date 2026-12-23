package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// The verbs disclose the unmodelled symbol of the test above.
func TestGraphOrderContainsUnmodelledSymbolCLI(t *testing.T) {
	dir := writeTree(t, map[string]string{"m.go": "package main\n\nfunc main() {}\n"})
	out, errw, code := runGraph(t, "paths", "-root", dir, "-kinds", "order", "m.go", "m.go#main.main")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	d := decodeGraph(t, out)
	if !d.Found || d.Complete || !slices.Contains(d.stopCodes("s:m.go#main.main~7dcced62a801"), "order-unmodelled") {
		t.Errorf("paths over order: %+v", d)
	}
	out, _, _ = runGraph(t, "closure", "-root", dir, "-kinds", "order", "m.go")
	if d := decodeGraph(t, out); d.Complete || !slices.Contains(d.nodeIDs(), "s:m.go#main.main~7dcced62a801") {
		t.Errorf("forward closure of the file reads past the symbol: %+v", d)
	}
}

// F2 end to end on two independent workflows, one ordinary job each and no
// links between the files. The reader keys a job as the file stem plus the job
// name, so the first file's job "more.yml#ci.yml#ci.more.X" has key
// "ci.more.yml#ci.yml#ci.more.X" and the second file's job "X" has key
// "ci.yml#ci.more.X". Joined with #, both pairs spell the same string. Nothing
// orders the first file before the second file's job, and the spelling that
// names both exits 2.
func TestGraphDistinctWorkflowsCLI(t *testing.T) {
	const p1, p2 = ".github/workflows/ci.yml", ".github/workflows/ci.yml#ci.more.yml"
	const k1, k2 = "ci.more.yml#ci.yml#ci.more.X", "ci.yml#ci.more.X"
	job := func(id string) string {
		return "name: ci\non: push\njobs:\n  \"" + id + "\":\n    runs-on: x\n    steps:\n      - run: a\n"
	}
	dir := writeTree(t, map[string]string{p1: job("more.yml#ci.yml#ci.more.X"), p2: job("X")})
	esc := strings.NewReplacer("%", "%25", "#", "%23").Replace
	id1, id2 := "s:"+esc(p1)+"#"+esc(k1), "s:"+esc(p2)+"#"+esc(k2)
	if id1 == id2 {
		t.Fatalf("the two pairs share the ID %q", id1)
	}
	closure := func(file string) []string {
		out, errw, code := runGraph(t, "closure", "-root", dir, "-kinds", "order", file)
		if code != 0 {
			t.Fatalf("exit %d: %s", code, errw)
		}
		return decodeGraph(t, out).nodeIDs()
	}
	first, second := closure(p1), closure(p2)
	if !slices.Contains(first, id1) || slices.Contains(first, id2) {
		t.Errorf("first file closure %v: want %q and not %q", first, id1, id2)
	}
	if !slices.Contains(second, id2) || slices.Contains(second, id1) {
		t.Errorf("second file closure %v: want %q and not %q", second, id2, id1)
	}
	_, errw, code := runGraph(t, "paths", "-root", dir, "-kinds", "order", p1, p2+"#"+k2)
	if code != 2 || !strings.Contains(errw, "ambiguous") || !strings.Contains(errw, `symbol "`+k2+`" of file "`+p2+`"`) || !strings.Contains(errw, `symbol "`+k1+`" of file "`+p1+`"`) {
		t.Errorf("ambiguous endpoint: exit %d: %s", code, errw)
	}
	out, errw, code := runGraph(t, "paths", "-root", dir, "-kinds", "order", p1, p2)
	if d := decodeGraph(t, out); code != 0 || d.Found {
		t.Errorf("no order between the files: exit %d %s found=%v", code, errw, d.Found)
	}
}

// R4: the depth field says what it is, in the usage, the schemas, their docs
// copies and the schema goldens.
func TestGraphDepthDocSaysKnownPathUpperBound(t *testing.T) {
	const phrase = "known path, an upper bound on the true distance"
	norm := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	texts := map[string]string{"closure usage": closureUsage}
	for _, n := range []string{"closure", "cycles", "paths"} {
		for label, p := range map[string]string{
			n + " schema": "schemas/" + n + ".schema.json",
			n + " docs":   "../../docs/schema/fathom-lang/" + n + ".schema.json",
			n + " golden": "testdata/golden/schema-" + n + ".json",
		} {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			texts[label] = string(b)
		}
	}
	for name, text := range texts {
		if !strings.Contains(norm(text), phrase) {
			t.Errorf("%s lacks %q", name, phrase)
		}
	}
}
