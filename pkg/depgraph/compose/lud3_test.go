package compose

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// F1: a trusted Go import of the toolchain (GOD-2a ResolvedRuntime) is a known
// dependency. It stays in the graph as a terminal node with its import arc.
func TestGraphKeepsGoRuntimeImportAsTerminalNode(t *testing.T) {
	tree := Tree{Inventory: []string{"main.go"}, Deps: []deps.FileDeps{{
		Path: "main.go", Trusted: true, Edges: []deps.Edge{
			{Kind: deps.KindImport, To: "go:net/http", Resolution: deps.ResolvedRuntime, Line: 3},
		},
	}}}
	b := BuildGraph(tree, Kinds{Deps: true}, lang.CapabilityMatrix{})
	if _, ok := nodeByID(b.g, "x:go:net/http"); !ok || !hasArc(b.g, "f:main.go", "x:go:net/http", "deps") {
		t.Fatalf("runtime target dropped: nodes %+v arcs %+v", b.g.Nodes, b.g.Arcs)
	}
	if n, _ := nodeByID(b.g, "x:go:net/http"); len(n.Stops) != 0 {
		t.Errorf("a runtime package is terminal and known: %+v", n)
	}
}

func orderTree(symbols ...string) Tree {
	res := lang.Result{Dialect: "github-actions", References: []lang.Reference{
		{From: "test", To: "build", ToKey: "build", Edge: "needs", Line: 9},
	}}
	for _, k := range symbols {
		res.Symbols = append(res.Symbols, lang.Symbol{Key: k, Name: k})
	}
	return Tree{
		Inventory: []string{"ci.yml"},
		Results:   []view.FileResult{{Path: "ci.yml", Result: res}},
	}
}

// F5: containment is built once from the read symbols, isolated ones included,
// and naming an endpoint never changes the graph.
func TestGraphOrderContainmentIncludesIsolatedSymbols(t *testing.T) {
	b := BuildGraph(orderTree("build", "test", "iso"), Kinds{Order: true}, lang.CapabilityMatrix{})
	if !hasArc(b.g, "f:ci.yml", "s:ci.yml#iso", "contains") {
		t.Fatalf("isolated job has no containment arc: %+v", b.g.Arcs)
	}
	reach, _ := depgraph.Closure(b.g, []string{"f:ci.yml"}, depgraph.WalkOptions{})
	ids := make([]string, 0, len(reach.Nodes))
	for _, n := range reach.Nodes {
		ids = append(ids, n.ID)
	}
	if !slices.Contains(ids, "s:ci.yml#iso") {
		t.Errorf("file closure omits the isolated job: %v", ids)
	}
}

func TestGraphSeedLookupDoesNotChangeTheGraph(t *testing.T) {
	for _, key := range []string{"iso", "test", "build"} {
		b := BuildGraph(orderTree("build", "test", "iso"), Kinds{Order: true}, lang.CapabilityMatrix{})
		before := depgraph.Digraph{Nodes: slices.Clone(b.g.Nodes), Arcs: slices.Clone(b.g.Arcs)}
		id, err := b.Seed("ci.yml#" + key)
		if err != nil || id != "s:ci.yml#"+key {
			t.Fatalf("%s: %q %v", key, id, err)
		}
		if !reflect.DeepEqual(before, b.g) {
			t.Errorf("%s: the lookup changed the graph:\nbefore %+v\nafter  %+v", key, before, b.g)
		}
	}
	// A symbol of a dialect with no modelled order edge is a node with its
	// containment arc and its stop before the lookup, and the lookup adds
	// nothing.
	res := lang.Result{Dialect: "go", Symbols: []lang.Symbol{{Key: "main.main", Name: "main"}}}
	b := BuildGraph(Tree{Inventory: []string{"m.go"}, Results: []view.FileResult{{Path: "m.go", Result: res}}}, Kinds{Order: true}, lang.CapabilityMatrix{})
	before := depgraph.Digraph{Nodes: slices.Clone(b.g.Nodes), Arcs: slices.Clone(b.g.Arcs)}
	id, err := b.Seed("m.go#main.main")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, b.g) {
		t.Errorf("unmodelled lookup changed the graph: %+v", b.g)
	}
	if n, ok := nodeByID(b.g, id); !ok || !slices.ContainsFunc(n.Stops, func(s depgraph.Stop) bool { return s.Code == "order-unmodelled" }) {
		t.Errorf("order-unmodelled stop missing: %+v", n)
	}
	if !hasArc(b.g, "f:m.go", id, "contains") {
		t.Error("an unmodelled symbol is contained by its file")
	}
}

func TestGraphSeedRefusesDuplicateSymbolKey(t *testing.T) {
	b := BuildGraph(orderTree("build", "test", "dup", "dup"), Kinds{Order: true}, lang.CapabilityMatrix{})
	_, err := b.Seed("ci.yml#dup")
	var usage InputError
	if err == nil || !errors.As(err, &usage) || !strings.Contains(err.Error(), "ci.yml#dup") {
		t.Fatalf("a duplicate key must be refused as an exact endpoint: %v", err)
	}
	if _, err := b.Seed("ci.yml#test"); err != nil {
		t.Errorf("a unique key stays usable: %v", err)
	}
}
