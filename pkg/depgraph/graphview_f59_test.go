package depgraph

import "testing"

// F59 R5: bounded reverse closure, X -> B -> A -> S, depth bound 2 from S. X is
// outside the bound (distance 3). B is inside at distance 2.
func f59Graph(stops []Stop, onA bool) Digraph {
	a := Node{ID: "A"}
	b := Node{ID: "B", Stops: stops}
	if onA {
		a, b = Node{ID: "A", Stops: stops}, Node{ID: "B"}
	}
	return Digraph{
		Nodes: []Node{{ID: "S"}, a, b, {ID: "X"}},
		Arcs:  []Arc{arc("X", "B", "deps", 1), arc("B", "A", "deps", 1), arc("A", "S", "deps", 1)},
	}
}

func TestBoundedReverseMayStopOnInsideNodeNamesStopper(t *testing.T) {
	r, err := Closure(f59Graph(inwardStop, false), []string{"S"}, WalkOptions{Reverse: true, Depth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "B" {
		t.Fatalf("an unreached X reaches B in D-1 = 1 arc: B stops the answer: %+v", r)
	}
	var depth = -1
	for _, n := range r.Nodes {
		if n.ID == "B" {
			depth = n.Depth
		}
		if n.ID == "X" {
			t.Errorf("X is beyond the bound: %+v", r.Nodes)
		}
	}
	if depth != 2 {
		t.Errorf("the answer names the stopper's known distance 2, got %d", depth)
	}
}

func TestBoundedReverseCannotStopOnInsideNodeIsComplete(t *testing.T) {
	cannot := []Stop{{Code: "external-unpinned", Line: 1, Outward: true}}
	r, _ := Closure(f59Graph(cannot, false), []string{"S"}, WalkOptions{Reverse: true, Depth: 2})
	if !r.Complete || len(r.Stoppers) != 0 {
		t.Fatalf("a stop that cannot name a tree node never stops reverse: %+v", r)
	}
}

func TestUnboundedReverseReachesXWithF17Only(t *testing.T) {
	r, _ := Closure(f59Graph(inwardStop, false), []string{"S"}, WalkOptions{Reverse: true})
	reachedX := false
	for _, n := range r.Nodes {
		reachedX = reachedX || n.ID == "X"
	}
	if !reachedX || !r.Complete {
		t.Fatalf("unbounded reverse reaches X and ignores an inside stop (F17-R5): %+v", r)
	}
}

func TestBoundedReverseMayStopAtDistanceOneDoesNotStop(t *testing.T) {
	r, _ := Closure(f59Graph(inwardStop, true), []string{"S"}, WalkOptions{Reverse: true, Depth: 2})
	if !r.Complete || len(r.Stoppers) != 0 {
		t.Fatalf("a node at distance one never stops under R2: a hidden arc cannot shorten it: %+v", r)
	}
}

// F59 R6, forward: a reached node at distance exactly D with a may stop hides
// arcs that point only outside the bound, so membership cannot change. The
// code still lists it as a stopper and reports DepthCut (LU-D3, FIX 1 F4): the
// reached unknown is part of the answer. R6 is about membership, and holds:
// the nodes stay a, b.
func TestForwardStopAtDepthLimitKeepsMembershipAndStaysIncomplete(t *testing.T) {
	g := Digraph{
		Nodes: []Node{{ID: "a"}, {ID: "b", Stops: inwardStop}},
		Arcs:  []Arc{arc("a", "b", "deps", 1)},
	}
	r, _ := Closure(g, []string{"a"}, WalkOptions{Depth: 1})
	if len(r.Nodes) != 2 || r.Nodes[0].ID != "a" || r.Nodes[1].ID != "b" {
		t.Fatalf("membership is exact: %+v", r.Nodes)
	}
	if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "b" || !r.DepthCut {
		t.Fatalf("the depth-limit stopper is kept: %+v", r)
	}
}
