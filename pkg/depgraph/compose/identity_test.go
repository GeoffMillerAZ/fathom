package compose

import (
	"errors"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func buildOrder(inventory []string, results ...view.FileResult) *Graph {
	return BuildGraph(Tree{Inventory: inventory, Results: results}, Kinds{Order: true}, lang.CapabilityMatrix{})
}

// K291: a dialect with no order row whose reader resolved a same-file
// reference (a Dockerfile stage that copies from another) may hide an order
// arc, so its symbols are inward stoppers: a reverse order closure of the
// referenced symbol is not complete.
func TestUnmodelledResolvedReferenceStopsReverse(t *testing.T) {
	res := lang.Result{Dialect: "dockerfile",
		Symbols:    []lang.Symbol{{Key: "Dockerfile.Build", Name: "Build"}, {Key: "Dockerfile.final", Name: "final"}},
		References: []lang.Reference{{From: "Dockerfile.final", ToKey: "Dockerfile.Build", Edge: "docker.copy_from", Line: 3}}}
	b := BuildGraph(Tree{Inventory: []string{"Dockerfile"}, Results: []view.FileResult{{Path: "Dockerfile", Result: res}}}, Kinds{Order: true}, lang.CapabilityMatrix{})
	id, err := b.Seed("Dockerfile#Dockerfile.Build")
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
	b := BuildGraph(Tree{Inventory: []string{"m.x"}, Results: []view.FileResult{{Path: "m.x", Result: res}}}, Kinds{Order: true}, lang.CapabilityMatrix{})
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
		b := BuildGraph(Tree{Inventory: []string{"Dockerfile"}, Results: []view.FileResult{{Path: "Dockerfile", Result: res}}}, Kinds{Order: true}, lang.CapabilityMatrix{})
		id, err := b.Seed("Dockerfile#Dockerfile.Build")
		if err != nil {
			t.Fatal(name, err)
		}
		if r, _ := depgraph.Closure(b.g, []string{id}, depgraph.WalkOptions{Reverse: true}); r.Complete {
			t.Errorf("%s: reverse closure must not claim complete over an unmodelled non-call reference: %+v", name, r)
		}
	}
	calls := lang.Result{Dialect: "dockerfile", Symbols: syms,
		Unresolved: []lang.Unresolved{{From: "Dockerfile.final", Edge: "call", Raw: "f", Reason: "no-target", Line: 3}}}
	b := BuildGraph(Tree{Inventory: []string{"Dockerfile"}, Results: []view.FileResult{{Path: "Dockerfile", Result: calls}}}, Kinds{Order: true}, lang.CapabilityMatrix{})
	id, err := b.Seed("Dockerfile#Dockerfile.Build")
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := depgraph.Closure(b.g, []string{id}, depgraph.WalkOptions{Reverse: true}); !r.Complete {
		t.Errorf("calls only: reverse closure should keep the cannot class: %+v", r)
	}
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
	b := newGraph()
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
	_, err := b.Seed(arg)
	var usage InputError
	if err == nil || !errors.As(err, &usage) || !strings.Contains(err.Error(), `symbol "ci.more.yml#ci.X" of file "`+p1+`"`) || !strings.Contains(err.Error(), `symbol "ci.X" of file "`+p2+`"`) {
		t.Fatalf("ambiguous spelling %q: %v", arg, err)
	}
	// With only one candidate the same spelling is accepted.
	only := buildOrder([]string{p1, p2},
		view.FileResult{Path: p1, Result: workflowResult("ci.other")},
		view.FileResult{Path: p2, Result: workflowResult("ci.X")})
	if id, err := only.Seed(arg); err != nil || id != only.symRef(p2, "ci.X") {
		t.Errorf("unambiguous spelling: %q %v", id, err)
	}
	// A file named like a symbol spelling is also a candidate.
	both := buildOrder([]string{"a.yml", "a.yml#k"}, view.FileResult{Path: "a.yml", Result: workflowResult("k")})
	if _, err := both.Seed("a.yml#k"); err == nil || !strings.Contains(err.Error(), `file "a.yml#k"`) || !strings.Contains(err.Error(), `symbol "k" of file "a.yml"`) {
		t.Errorf("file and symbol spelling: %v", err)
	}
}

func workflowResult(keys ...string) lang.Result {
	res := lang.Result{Dialect: "github-actions"}
	for _, k := range keys {
		res.Symbols = append(res.Symbols, lang.Symbol{Key: k, Name: k})
	}
	return res
}
