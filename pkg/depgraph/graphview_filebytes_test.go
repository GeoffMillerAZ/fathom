package depgraph

import (
	"slices"
	"testing"
)

// web copies file f, f declares service s and s copies x. A second route
// reaches f by another kind, so f is strong only from there.
func TestClosureFileBytesStrongerLaterVisit(t *testing.T) {
	arcs := []Arc{
		{From: "web", To: "f", Kind: "build-context"},
		{From: "f", To: "s", Kind: "contains"},
		{From: "s", To: "x", Kind: "build-context"},
		{From: "f", To: "m", Kind: "deps"},
		{From: "m", To: "n", Kind: "deps"},
		{From: "n", To: "x", Kind: "deps"},
	}
	g := Digraph{Arcs: arcs}
	for _, id := range []string{"web", "f", "s", "x", "m", "n"} {
		g.Nodes = append(g.Nodes, Node{ID: id})
	}
	for _, c := range []struct {
		depth int
		cut   bool
		web   int
	}{{0, false, 4}, {4, false, 4}, {3, true, -1}, {2, true, -1}} {
		r, err := Closure(g, []string{"x"}, WalkOptions{Reverse: true, Depth: c.depth})
		if err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(r.Nodes, func(n Reached) bool { return n.ID == "web" })
		got := -1
		if at >= 0 {
			got = r.Nodes[at].Depth
		}
		if got != c.web || r.DepthCut != c.cut {
			t.Errorf("depth %d: web at %d, cut %v", c.depth, got, r.DepthCut)
		}
	}
	g.Arcs = arcs[:3]
	r, err := Closure(g, []string{"x"}, WalkOptions{Reverse: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Arcs) != 2 {
		t.Errorf("a skipped arc is listed: %v", r.Arcs)
	}
}

// An unread link on a file held only through what it declares could reach the
// changed file, and then every image copying it.
func TestClosureFileBytesSkippedArcKeepsStopper(t *testing.T) {
	g := Digraph{Arcs: []Arc{
		{From: "web", To: "f", Kind: "build-context"},
		{From: "f", To: "s", Kind: "contains"},
		{From: "s", To: "x", Kind: "build-context"},
	}, Nodes: []Node{
		{ID: "web"}, {ID: "f", Stops: []Stop{{Code: "link-unknown"}}}, {ID: "s"}, {ID: "x"},
	}}
	for _, depth := range []int{0, 2} {
		r, err := Closure(g, []string{"x"}, WalkOptions{Reverse: true, Depth: depth})
		if err != nil {
			t.Fatal(err)
		}
		if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "f" {
			t.Errorf("depth %d: complete %v, stoppers %v", depth, r.Complete, r.Stoppers)
		}
	}
	// The file's own bytes changed, so no arc into it was skipped.
	r, err := Closure(g, []string{"f"}, WalkOptions{Reverse: true})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Complete {
		t.Errorf("seed file: stoppers %v", r.Stoppers)
	}
}
