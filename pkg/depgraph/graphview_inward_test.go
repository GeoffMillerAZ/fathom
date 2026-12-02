package depgraph

import (
	"encoding/json"
	"testing"
)

func inwardGraph(outside, inside []Stop) Digraph {
	return Digraph{
		Nodes: []Node{{ID: "a"}, {ID: "b", Stops: inside}, {ID: "x", Stops: outside}},
		Arcs:  []Arc{{From: "b", To: "a", Kind: "deps"}},
	}
}

func TestReverseClosureIgnoresNonInwardStops(t *testing.T) {
	cannot := []Stop{{Code: "external-unpinned", Line: 3, Outward: true}}
	may := []Stop{{Code: "dynamic-import", Line: 3}}
	r, _ := Closure(inwardGraph(cannot, nil), []string{"a"}, WalkOptions{Reverse: true})
	if !r.Complete || len(r.Stoppers) != 0 {
		t.Fatalf("non-inward stop outside the set must not stop a reverse walk: %+v", r)
	}
	r, _ = Closure(inwardGraph(may, nil), []string{"a"}, WalkOptions{Reverse: true})
	if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "x" {
		t.Fatalf("inward stop outside the set must stop: %+v", r)
	}
	mixed := []Stop{{Code: "external-unpinned", Line: 1, Outward: true}, {Code: "dynamic-import", Line: 2}}
	r, _ = Closure(inwardGraph(mixed, nil), []string{"a"}, WalkOptions{Reverse: true})
	if len(r.Stoppers) != 1 || len(r.Stoppers[0].Stops) != 1 || r.Stoppers[0].Stops[0].Code != "dynamic-import" {
		t.Fatalf("reverse stopper lists only the inward stops: %+v", r.Stoppers)
	}
}

func TestForwardClosureKeepsEveryStop(t *testing.T) {
	g := Digraph{
		Nodes: []Node{{ID: "a", Stops: []Stop{{Code: "external-unpinned", Line: 1, Outward: true}}}},
	}
	r, _ := Closure(g, []string{"a"}, WalkOptions{})
	if r.Complete || len(r.Stoppers) != 1 {
		t.Fatalf("forward walk stops on a non-inward stop: %+v", r)
	}
}

func TestUnreadNodeIsInward(t *testing.T) {
	g := Digraph{Nodes: []Node{{ID: "a"}}, Arcs: []Arc{{From: "ghost", To: "a", Kind: "deps"}, {From: "other", To: "ghost2", Kind: "deps"}}}
	r, _ := Closure(g, []string{"a"}, WalkOptions{Reverse: true})
	// ghost reaches a, so it is inside; other and ghost2 are unread and outside.
	if r.Complete || len(r.Stoppers) != 2 {
		t.Fatalf("unread outside nodes stop a reverse walk: %+v", r)
	}
	for _, s := range r.Stoppers {
		if len(s.Stops) != 1 || s.Stops[0].Outward || s.Stops[0].Code != StopNotRead {
			t.Fatalf("implicit not-read stop is inward: %+v", s)
		}
	}
}

func TestStronglyConnectedIgnoresNonInwardStops(t *testing.T) {
	g := Digraph{
		Nodes: []Node{{ID: "a", Stops: []Stop{{Code: "external-unpinned", Line: 1, Outward: true}}}, {ID: "b"}},
		Arcs:  []Arc{{From: "a", To: "b", Kind: "deps"}, {From: "b", To: "a", Kind: "deps"}},
	}
	s, _ := StronglyConnected(g, nil)
	if !s.Complete || len(s.Components) != 1 {
		t.Fatalf("non-inward stop cannot close a cycle: %+v", s)
	}
	g.Nodes[0].Stops[0].Outward = false
	s, _ = StronglyConnected(g, nil)
	if s.Complete || len(s.Stoppers) != 1 {
		t.Fatalf("inward stop may close a cycle: %+v", s)
	}
}

func TestStopInwardJSON(t *testing.T) {
	b, _ := json.Marshal(Stop{Code: "c", Line: 2, Outward: true})
	if string(b) != `{"code":"c","line":2,"outward":true}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(Stop{Code: "c"})
	if string(b) != `{"code":"c","line":0}` {
		t.Fatal(string(b))
	}
}

// K15: the zero value of a stop is the sound one. A producer that writes
// Stop{Code: ...} without a class stops reverse walks and cycle searches.
func TestZeroValueStopStopsReverseWalk(t *testing.T) {
	r, _ := Closure(inwardGraph([]Stop{{Code: "unclassed"}}, nil), []string{"a"}, WalkOptions{Reverse: true})
	if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "x" {
		t.Fatalf("zero-value stop must stop a reverse walk: %+v", r)
	}
}
