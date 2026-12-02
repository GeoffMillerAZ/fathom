package main

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func workflowResult(keys ...string) lang.Result {
	res := lang.Result{Dialect: "github-actions"}
	for _, k := range keys {
		res.Symbols = append(res.Symbols, lang.Symbol{Key: k, Name: k})
	}
	return res
}

func buildOrder(inventory []string, results ...view.FileResult) *graphBuild {
	return buildGraph(graphTree{Inventory: inventory, Results: results}, graphKinds{Order: true}, lang.CapabilityMatrix{})
}

// F1: a file contains the symbols its reader emitted, whatever the dialect. A
// symbol of a dialect with no order model is reachable from its file and
// carries order-unmodelled, so a path to it is found and not complete.
func TestGraphOrderContainsUnmodelledSymbol(t *testing.T) {
	b := buildOrder([]string{"m.go"}, view.FileResult{Path: "m.go", Result: lang.Result{Dialect: "go", Symbols: []lang.Symbol{{Key: "main.main", Name: "main"}}}})
	p, err := depgraph.ShortestPath(b.g, "f:m.go", "s:m.go#main.main", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Found || p.Complete || len(p.Stoppers) != 1 || p.Stoppers[0].ID != "s:m.go#main.main" {
		t.Errorf("file to unmodelled symbol: %+v", p)
	}

	dir := writeTree(t, map[string]string{"m.go": "package main\n\nfunc main() {}\n"})
	out, errw, code := runGraph(t, "paths", "-root", dir, "-kinds", "order", "m.go", "m.go#main.main")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	d := decodeGraph(t, out)
	if !d.Found || d.Complete || !slices.Contains(d.stopCodes("s:m.go#main.main"), "order-unmodelled") {
		t.Errorf("paths over order: %+v", d)
	}
	out, _, _ = runGraph(t, "closure", "-root", dir, "-kinds", "order", "m.go")
	if d := decodeGraph(t, out); d.Complete || !slices.Contains(d.nodeIDs(), "s:m.go#main.main") {
		t.Errorf("forward closure of the file reads past the symbol: %+v", d)
	}
}

// F2: a symbol node ID is injective over (path, key). # and % in either
// component are escaped, so the first # of an ID is the separator.
func TestGraphSymbolIDsInjective(t *testing.T) {
	pairs := [][2]string{
		{".github/workflows/ci#prod.yml", "deploy"},
		{".github/workflows/ci", "prod.yml#deploy"},
		{"a%23b", "k"},
		{"a#b", "k"},
		{"a", "%23b#k"},
		{"a", "#b%k"},
		{"a%", "23b#k"},
		{"a", "k"},
	}
	b := newGraphBuild()
	seen := map[string][2]string{}
	for _, pr := range pairs {
		id := b.symRef(pr[0], pr[1])
		if prev, dup := seen[id]; dup {
			t.Errorf("%q and %q share the ID %q", prev, pr, id)
		}
		seen[id] = pr
		if got := b.info[id]; got.Path != pr[0] || got.Key != pr[1] || got.Kind != "symbol" {
			t.Errorf("%q: info %+v", pr, got)
		}
		if n := strings.Count(id[len("s:"):], "#"); n != 1 {
			t.Errorf("%q: ID %q has %d separators", pr, id, n)
		}
	}
}

// F2: the two tuples that aliased keep their own metadata and arcs, and a real
// path containing # is a file whose own symbols are not the other file's.
func TestGraphDistinctWorkflowNodes(t *testing.T) {
	const p1, p2 = ".github/workflows/ci.yml", ".github/workflows/ci.yml#ci.more.yml"
	b := buildOrder([]string{p1, p2},
		view.FileResult{Path: p1, Result: workflowResult("ci.more.yml#ci.X")},
		view.FileResult{Path: p2, Result: workflowResult("ci.X")})
	id1, id2 := b.symRef(p1, "ci.more.yml#ci.X"), b.symRef(p2, "ci.X")
	if id1 == id2 {
		t.Fatalf("aliased: %q", id1)
	}
	if !hasArc(b.g, "f:"+p1, id1, "contains") || !hasArc(b.g, "f:"+p2, id2, "contains") {
		t.Errorf("own containment arcs missing: %+v", b.g.Arcs)
	}
	if hasArc(b.g, "f:"+p1, id2, "contains") || hasArc(b.g, "f:"+p2, id1, "contains") {
		t.Errorf("a containment arc crosses files: %+v", b.g.Arcs)
	}
	if got := b.info[id1]; got.Path != p1 || got.Key != "ci.more.yml#ci.X" {
		t.Errorf("first node info %+v", got)
	}
	if got := b.info[id2]; got.Path != p2 || got.Key != "ci.X" {
		t.Errorf("second node info %+v", got)
	}
	if p, _ := depgraph.ShortestPath(b.g, "f:"+p1, id2, nil); p.Found {
		t.Errorf("order-only path from the first file to the second file's symbol: %+v", p)
	}
	if p, _ := depgraph.ShortestPath(b.g, "f:"+p1, id1, nil); !p.Found {
		t.Errorf("own symbol: %+v", p)
	}

	// The spelling names both (path, key) pairs: refused, naming both.
	arg := p2 + "#ci.X"
	_, err := b.seed(arg)
	var usage usageError
	if err == nil || !errors.As(err, &usage) || !strings.Contains(err.Error(), `symbol "ci.more.yml#ci.X" of file "`+p1+`"`) || !strings.Contains(err.Error(), `symbol "ci.X" of file "`+p2+`"`) {
		t.Fatalf("ambiguous spelling %q: %v", arg, err)
	}
	// With only one candidate the same spelling is accepted.
	only := buildOrder([]string{p1, p2},
		view.FileResult{Path: p1, Result: workflowResult("ci.other")},
		view.FileResult{Path: p2, Result: workflowResult("ci.X")})
	if id, err := only.seed(arg); err != nil || id != only.symRef(p2, "ci.X") {
		t.Errorf("unambiguous spelling: %q %v", id, err)
	}
	// A file named like a symbol spelling is also a candidate.
	both := buildOrder([]string{"a.yml", "a.yml#k"}, view.FileResult{Path: "a.yml", Result: workflowResult("k")})
	if _, err := both.seed("a.yml#k"); err == nil || !strings.Contains(err.Error(), `file "a.yml#k"`) || !strings.Contains(err.Error(), `symbol "k" of file "a.yml"`) {
		t.Errorf("file and symbol spelling: %v", err)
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
	ids := newGraphBuild()
	id1, id2 := ids.symRef(p1, k1), ids.symRef(p2, k2)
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

// K291: a dialect with no order row whose reader resolved a same-file
// reference (a Dockerfile stage that copies from another) may hide an order
// arc, so its symbols are inward stoppers: a reverse order closure of the
// referenced symbol is not complete.
func TestUnmodelledResolvedReferenceStopsReverse(t *testing.T) {
	res := lang.Result{Dialect: "dockerfile",
		Symbols:    []lang.Symbol{{Key: "Dockerfile.Build", Name: "Build"}, {Key: "Dockerfile.final", Name: "final"}},
		References: []lang.Reference{{From: "Dockerfile.final", ToKey: "Dockerfile.Build", Edge: "docker.copy_from", Line: 3}}}
	b := buildGraph(graphTree{Inventory: []string{"Dockerfile"}, Results: []view.FileResult{{Path: "Dockerfile", Result: res}}}, graphKinds{Order: true}, lang.CapabilityMatrix{})
	id, err := b.seed("Dockerfile#Dockerfile.Build")
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := depgraph.Closure(b.g, []string{id}, depgraph.WalkOptions{Reverse: true}); r.Complete {
		t.Errorf("reverse closure must not claim complete over an unmodelled resolved reference: %+v", r)
	}
}

// K295: a file whose dialect is empty gets no order-unmodelled stop.
func TestEmptyDialectSymbolsGetNoUnmodelledStop(t *testing.T) {
	res := lang.Result{Symbols: []lang.Symbol{{Key: "x", Name: "x"}}}
	b := buildGraph(graphTree{Inventory: []string{"m.x"}, Results: []view.FileResult{{Path: "m.x", Result: res}}}, graphKinds{Order: true}, lang.CapabilityMatrix{})
	if n, ok := nodeByID(b.g, "s:m.x#x"); ok && len(n.Stops) != 0 {
		t.Errorf("empty dialect stop: %+v", n)
	}
}

// K291 closure over everything the reader emits: an unmodelled dialect whose
// reader names a non-call reference it could not resolve (an Unresolved entry,
// or a Reference without a target) shows an ordering relation the graph cannot
// see, so its symbols stop a reverse closure exactly as a resolved one does. A
// file whose reader emits only calls keeps the cannot class.
func TestUnmodelledUnresolvedReferenceStopsReverse(t *testing.T) {
	syms := []lang.Symbol{{Key: "Dockerfile.Build", Name: "Build"}, {Key: "Dockerfile.final", Name: "final"}}
	for name, res := range map[string]lang.Result{
		"unresolved": {Dialect: "dockerfile", Symbols: syms,
			Unresolved: []lang.Unresolved{{From: "Dockerfile.final", Edge: "docker.copy_from", Raw: "stage", Reason: "no-target", Line: 3}}},
		"targetless": {Dialect: "dockerfile", Symbols: syms,
			References: []lang.Reference{{From: "Dockerfile.final", Edge: "docker.copy_from", Line: 3}}},
	} {
		b := buildGraph(graphTree{Inventory: []string{"Dockerfile"}, Results: []view.FileResult{{Path: "Dockerfile", Result: res}}}, graphKinds{Order: true}, lang.CapabilityMatrix{})
		id, err := b.seed("Dockerfile#Dockerfile.Build")
		if err != nil {
			t.Fatal(name, err)
		}
		if r, _ := depgraph.Closure(b.g, []string{id}, depgraph.WalkOptions{Reverse: true}); r.Complete {
			t.Errorf("%s: reverse closure must not claim complete over an unmodelled non-call reference: %+v", name, r)
		}
	}
	calls := lang.Result{Dialect: "dockerfile", Symbols: syms,
		Unresolved: []lang.Unresolved{{From: "Dockerfile.final", Edge: "call", Raw: "f", Reason: "no-target", Line: 3}}}
	b := buildGraph(graphTree{Inventory: []string{"Dockerfile"}, Results: []view.FileResult{{Path: "Dockerfile", Result: calls}}}, graphKinds{Order: true}, lang.CapabilityMatrix{})
	id, err := b.seed("Dockerfile#Dockerfile.Build")
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := depgraph.Closure(b.g, []string{id}, depgraph.WalkOptions{Reverse: true}); !r.Complete {
		t.Errorf("calls only: reverse closure should keep the cannot class: %+v", r)
	}
}
