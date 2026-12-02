package depgraph

import "testing"

var inwardStop = []Stop{{Code: "dynamic-import", Line: 1}}

// LU-D3 forward: a reached unknown prevents complete wherever it sits,
// including on the depth frontier and at a path endpoint. The distance and
// the path stay.
func TestForwardFrontierUnknownPreventsComplete(t *testing.T) {
	g := Digraph{
		Nodes: []Node{{ID: "a"}, {ID: "b", Stops: inwardStop}},
		Arcs:  []Arc{arc("a", "b", "deps", 1)},
	}
	r, err := Closure(g, []string{"a"}, WalkOptions{Depth: 1})
	if err != nil {
		t.Fatal(err)
	}
	if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "b" {
		t.Fatalf("reached frontier unknown must stop: %+v", r)
	}
	if len(r.Nodes) != 2 || r.Nodes[1].ID != "b" || r.Nodes[1].Depth != 1 || len(r.Arcs) != 1 || !r.DepthCut {
		t.Fatalf("distance, arcs and depth_cut stay: %+v", r)
	}
}

func TestPathEndpointUnknownPreventsComplete(t *testing.T) {
	g := Digraph{
		Nodes: []Node{{ID: "a"}, {ID: "b", Stops: inwardStop}},
		Arcs:  []Arc{arc("a", "b", "deps", 1)},
	}
	p, err := ShortestPath(g, "a", "b", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !p.Found || len(p.Arcs) != 1 {
		t.Fatalf("path stays: %+v", p)
	}
	if p.Complete || len(p.Stoppers) != 1 || p.Stoppers[0].ID != "b" {
		t.Fatalf("endpoint unknown must stop: %+v", p)
	}
	// A node at the path length that is not the target cannot shorten it.
	h := Digraph{
		Nodes: []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "t"}, {ID: "side", Stops: inwardStop}},
		Arcs:  []Arc{arc("a", "b", "deps", 1), arc("b", "t", "deps", 1), arc("a", "side", "deps", 1), arc("a", "c", "deps", 1), arc("c", "d2", "deps", 1)},
	}
	// side is at distance 1 < 2 and may hide a shorter route: it stops.
	p, _ = ShortestPath(h, "a", "t", nil)
	if p.Complete || len(p.Stoppers) != 1 || p.Stoppers[0].ID != "side" {
		t.Fatalf("closer unknown stops: %+v", p)
	}
	// d2 is at distance 2, the path length, and is not the target: no stop.
	k := Digraph{
		Nodes: []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "t"}, {ID: "d2", Stops: inwardStop}},
		Arcs:  []Arc{arc("a", "b", "deps", 1), arc("b", "t", "deps", 1), arc("a", "c", "deps", 1), arc("c", "d2", "deps", 1)},
	}
	if p, _ = ShortestPath(k, "a", "t", nil); !p.Complete {
		t.Fatalf("a non-target node at the path length cannot shorten it: %+v", p)
	}
	// from == to with an unknown on the node.
	if p, _ = ShortestPath(g, "b", "b", nil); !p.Found || p.Complete {
		t.Fatalf("self path through an unknown node: %+v", p)
	}
}

// LU-D3 reverse with a depth bound: X -> B -> A -> S, depth 2 from S, an
// inward unknown on B (depth 2). A hidden B -> S puts B at depth 1 and X at
// depth 2, so the bounded set is not known.
func TestBoundedReverseInsideUnknownCanChangeMembership(t *testing.T) {
	g := Digraph{
		Nodes: []Node{{ID: "S"}, {ID: "A"}, {ID: "B", Stops: inwardStop}, {ID: "X"}},
		Arcs:  []Arc{arc("X", "B", "deps", 1), arc("B", "A", "deps", 1), arc("A", "S", "deps", 1)},
	}
	r, err := Closure(g, []string{"S"}, WalkOptions{Reverse: true, Depth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "B" {
		t.Fatalf("inside unknown that could pull X in must stop: %+v", r)
	}
	if len(r.Nodes) != 3 {
		t.Fatalf("members stay S, A, B: %+v", r.Nodes)
	}
	// Unbounded reverse keeps F17's rule: an unknown inside the set is its own
	// dependency list and never a hidden dependent.
	if r, _ = Closure(g, []string{"S"}, WalkOptions{Reverse: true}); !r.Complete {
		t.Fatalf("unbounded reverse ignores inside unknowns: %+v", r)
	}
	// An unknown that cannot name a tree node never stops.
	out := Digraph{Nodes: []Node{{ID: "S"}, {ID: "A"}, {ID: "B", Stops: []Stop{{Code: "external-unpinned", Line: 1, Outward: true}}}, {ID: "X"}}, Arcs: g.Arcs}
	if r, _ = Closure(out, []string{"S"}, WalkOptions{Reverse: true, Depth: 2}); !r.Complete {
		t.Fatalf("outward stop: %+v", r)
	}
	// At depth 1 the unknown cannot shorten anything.
	g1 := Digraph{
		Nodes: []Node{{ID: "S"}, {ID: "B", Stops: inwardStop}, {ID: "X"}},
		Arcs:  []Arc{arc("X", "B", "deps", 1), arc("B", "S", "deps", 1)},
	}
	if r, _ = Closure(g1, []string{"S"}, WalkOptions{Reverse: true, Depth: 2}); !r.Complete {
		t.Fatalf("a depth-1 unknown cannot shorten: %+v", r)
	}
	// Nothing outside the bound could come in: complete.
	g2 := Digraph{
		Nodes: []Node{{ID: "S"}, {ID: "A"}, {ID: "B", Stops: inwardStop}},
		Arcs:  []Arc{arc("B", "A", "deps", 1), arc("A", "S", "deps", 1)},
	}
	if r, _ = Closure(g2, []string{"S"}, WalkOptions{Reverse: true, Depth: 2}); !r.Complete {
		t.Fatalf("no unreached node within reach of B: %+v", r)
	}
	// An unknown on a node beyond the bound is an outside unknown as before.
	g3 := Digraph{
		Nodes: []Node{{ID: "S"}, {ID: "A"}, {ID: "B"}, {ID: "X", Stops: inwardStop}},
		Arcs:  []Arc{arc("X", "B", "deps", 1), arc("B", "A", "deps", 1), arc("A", "S", "deps", 1)},
	}
	if r, _ = Closure(g3, []string{"S"}, WalkOptions{Reverse: true, Depth: 2}); r.Complete || r.Stoppers[0].ID != "X" {
		t.Fatalf("outside unknown: %+v", r)
	}
}
