package depgraph

import (
	"reflect"
	"slices"
	"testing"
)

func TestWalkStoppersSeparateClosures(t *testing.T) {
	// "unread" is in the graph even when its only arc is filtered.
	// Missing targets must not become each other's reverse stoppers.
	g := Digraph{
		Nodes: []Node{
			{ID: "a", Stops: []Stop{{Code: "unknown", Line: 2}, {Code: "outside-tree", Outward: true}}},
			{ID: "b"}, {ID: "c", Stops: []Stop{{Code: "partial"}}}, {ID: "d"},
		},
		Arcs: []Arc{
			{From: "a", To: "b", Kind: "build-context"},
			{From: "b", To: "c", Kind: "contains"},
			{From: "c", To: "d", Kind: "import"},
			{From: "d", To: "unread", Kind: "import"},
		},
	}
	targets := []string{"missing2", "c", "a", "b", "missing1", "d", "unread", "a"}
	for _, reverse := range []bool{false, true} {
		for depth := range 5 {
			for _, kinds := range [][]string{nil, {"contains", "build-context"}, {"import"}} {
				o := WalkOptions{Reverse: reverse, Depth: depth, Kinds: kinds}
				var seen []string
				err := WalkStoppers(g, targets, o, func(target string, stops []Stopper) {
					seen = append(seen, target)
					want, err := Closure(g, []string{target}, o)
					if err != nil || !reflect.DeepEqual(stops, want.Stoppers) {
						t.Fatalf("%+v %s: got %+v want %+v (%v)", o, target, stops, want.Stoppers, err)
					}
					// The next target must still see the original stops.
					if len(stops) != 0 {
						stops[0].Stops[0].Code = "changed"
					}
				})
				if err != nil || !slices.Equal(seen, []string{"a", "b", "c", "d", "missing1", "missing2", "unread"}) {
					t.Fatalf("targets %q, err %v", seen, err)
				}
			}
		}
	}
	if targets[0] != "missing2" || targets[7] != "a" {
		t.Fatal("mutated input")
	}
}

func TestWalkStoppersValidatesBeforeVisit(t *testing.T) {
	for _, tc := range []struct {
		g   Digraph
		ids []string
		o   WalkOptions
	}{
		{Digraph{}, []string{"a", ""}, WalkOptions{}},
		{Digraph{Nodes: []Node{{ID: "a"}, {ID: "a"}}}, []string{"a"}, WalkOptions{}},
		{Digraph{}, []string{"a"}, WalkOptions{Depth: -1}},
		{Digraph{}, []string{"a"}, WalkOptions{Kinds: []string{""}}},
	} {
		if err := WalkStoppers(tc.g, tc.ids, tc.o, func(string, []Stopper) { t.Fatal("partial visit") }); err == nil {
			t.Errorf("accepted %+v", tc)
		}
	}
}
