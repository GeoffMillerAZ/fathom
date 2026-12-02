package depgraph

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// K1: a reached unknown at depth N is a stopper (LU-D3), and that does not
// depend on unrelated arcs elsewhere in the graph.
func TestClosureFrontierStopperIndependentOfOtherArcs(t *testing.T) {
	stopped := []Node{{ID: "a"}, {ID: "b"}, {ID: "c", Stops: []Stop{{Code: "s", Line: 1}}}}
	g1 := Digraph{Nodes: stopped, Arcs: []Arc{arc("a", "b", "deps", 1), arc("a", "c", "deps", 2)}}
	g2 := Digraph{Nodes: append(append([]Node(nil), stopped...), Node{ID: "x"}),
		Arcs: append(append([]Arc(nil), g1.Arcs...), arc("b", "x", "deps", 3))}
	r1, _ := Closure(g1, []string{"a"}, WalkOptions{Depth: 1})
	r2, _ := Closure(g2, []string{"a"}, WalkOptions{Depth: 1})
	for name, r := range map[string]Reach{"g1": r1, "g2": r2} {
		if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "c" {
			t.Errorf("%s: a reached frontier unknown must make the depth-1 answer incomplete: %+v", name, r)
		}
	}
	if !r1.DepthCut {
		t.Errorf("g1: stopped frontier node may hide arcs beyond N, DepthCut must be true: %+v", r1)
	}
	if !r2.DepthCut {
		t.Errorf("g2: %+v", r2)
	}
	// A clean frontier with no arcs is not a cut.
	g3 := Digraph{Nodes: nodes("a", "b"), Arcs: []Arc{arc("a", "b", "deps", 1)}}
	if r, _ := Closure(g3, []string{"a"}, WalkOptions{Depth: 1}); r.DepthCut || !r.Complete {
		t.Errorf("g3: %+v", r)
	}
}

// K2: arcs that lead back into the reached set are not a cut.
func TestClosureDepthCutIgnoresArcsIntoReachedSet(t *testing.T) {
	g := Digraph{Nodes: nodes("a", "b"), Arcs: []Arc{arc("a", "b", "deps", 1), arc("b", "a", "deps", 2)}}
	r, _ := Closure(g, []string{"a"}, WalkOptions{Depth: 1})
	if r.DepthCut || !r.Complete {
		t.Fatalf("ring: %+v", r)
	}
	g.Nodes = nodes("a", "b", "c")
	g.Arcs = append(g.Arcs, arc("b", "c", "deps", 3))
	if r, _ = Closure(g, []string{"a"}, WalkOptions{Depth: 1}); !r.DepthCut {
		t.Fatalf("real cut missed: %+v", r)
	}
	// Reverse: an in-arc from an unreached node is a cut.
	if r, _ = Closure(g, []string{"c"}, WalkOptions{Depth: 1, Reverse: true}); !r.DepthCut {
		t.Fatalf("reverse cut: %+v", r)
	}
}

// K8: nothing seeded has no dependents, in either direction.
func TestClosureEmptySeedsComplete(t *testing.T) {
	g := Digraph{Nodes: []Node{{ID: "a", Stops: []Stop{{Code: "s"}}}}, Arcs: []Arc{arc("a", "u", "deps", 1)}}
	for _, rev := range []bool{false, true} {
		r, err := Closure(g, nil, WalkOptions{Reverse: rev})
		if err != nil || !r.Complete || len(r.Stoppers) != 0 {
			t.Errorf("reverse=%t: %+v %v", rev, r, err)
		}
	}
}

// K6: empty collections marshal as [], never null.
func TestEmptySlicesMarshalAsArrays(t *testing.T) {
	g := Digraph{Nodes: nodes("a", "b"), Arcs: []Arc{arc("a", "b", "deps", 1)}}
	r, _ := Closure(g, nil, WalkOptions{})
	s, _ := StronglyConnected(g, nil)
	p, _ := ShortestPath(g, "a", "a", nil)
	q, _ := ShortestPath(g, "b", "a", nil)
	for name, v := range map[string]any{"reach": r, "scc": s, "path-self": p, "path-none": q} {
		b, _ := json.Marshal(v)
		if strings.Contains(string(b), "null") {
			t.Errorf("%s has null: %s", name, b)
		}
	}
	s2, _ := StronglyConnected(Digraph{Nodes: nodes("a"), Arcs: []Arc{arc("a", "a", "deps", 1)}}, nil)
	if b, _ := json.Marshal(s2); strings.Contains(string(b), "null") {
		t.Errorf("component: %s", b)
	}
}

// K4: labels and depth_cut survive in the picture.
func TestWriteDOTLabelsAndDepthCut(t *testing.T) {
	g := Digraph{Nodes: nodes("a", "b", "c"), Arcs: []Arc{arc("a", "b", "deps", 1), arc("b", "c", "deps", 2)}}
	r, _ := Closure(g, []string{"a"}, WalkOptions{Depth: 1})
	var buf bytes.Buffer
	if err := WriteDOTLabeled(&buf, r, map[string]string{"a": "pkg/a#k"}); err != nil {
		t.Fatal(err)
	}
	s := buf.String()
	for _, w := range []string{"// complete=true stoppers=0 depth_cut=true\n", `"a" [label="pkg/a#k", peripheries=2];`, `"b" [label="b"];`} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %q in\n%s", w, s)
		}
	}
	var plain bytes.Buffer
	_ = WriteDOT(&plain, r)
	if !strings.Contains(plain.String(), `"a" [label="a", peripheries=2];`) {
		t.Errorf("WriteDOT must keep ID labels:\n%s", plain.String())
	}
}

// K5: quoting is injective for invalid UTF-8 and control characters.
func TestDotQuoteInjective(t *testing.T) {
	if dotQuote("a\xff") == dotQuote("a\xfe") || !strings.Contains(dotQuote("a\xff"), "\xff") {
		t.Errorf("invalid bytes collapsed: %q %q", dotQuote("a\xff"), dotQuote("a\xfe"))
	}
	for in, want := range map[string]string{
		"a\rb":   `"a\x0db"`,
		"a\x00b": `"a\x00b"`,
		"a\x1bb": `"a\x1bb"`,
		"a\nb":   `"a\nb"`,
		"é":      `"é"`,
	} {
		if got := dotQuote(in); got != want {
			t.Errorf("dotQuote(%q) = %s, want %s", in, got, want)
		}
	}
	// A literal backslash-x-0-d must differ from a real CR.
	if dotQuote(`a\x0db`) == dotQuote("a\rb") {
		t.Error("escape collision")
	}
}

// K9: lex order is on the whole sequence, and neighbours off every shortest
// path never win. "0" sorts first but its route is longer.
func TestShortestPathLexMinWholeSequence(t *testing.T) {
	g := Digraph{
		Nodes: nodes("s", "t", "0", "a", "b", "y", "z", "ab"),
		Arcs: []Arc{
			arc("s", "0", "deps", 1), arc("0", "ab", "deps", 1), arc("ab", "t", "deps", 1),
			arc("s", "a", "deps", 1), arc("s", "ab", "deps", 1),
			arc("a", "y", "deps", 1), arc("a", "z", "deps", 1), arc("y", "t", "deps", 1), arc("z", "t", "deps", 1),
			arc("ab", "t", "deps", 2),
		},
	}
	p, _ := ShortestPath(g, "s", "t", nil)
	var seq []string
	for _, a := range p.Arcs {
		seq = append(seq, a.To)
	}
	// ab reaches t in 2 hops; a and "0" lie on longer routes.
	if got := strings.Join(seq, ","); got != "ab,t" {
		t.Fatalf("got %s", got)
	}
	// Equal lengths: first hops tie in length, later hop decides.
	h := Digraph{
		Nodes: nodes("s", "t", "a", "b", "c", "d"),
		Arcs: []Arc{
			arc("s", "a", "deps", 1), arc("s", "b", "deps", 1),
			arc("a", "d", "deps", 1), arc("b", "c", "deps", 1),
			arc("d", "t", "deps", 1), arc("c", "t", "deps", 1),
		},
	}
	p, _ = ShortestPath(h, "s", "t", nil)
	seq = nil
	for _, a := range p.Arcs {
		seq = append(seq, a.To)
	}
	// [a d t] < [b c t] because a < b.
	if got := strings.Join(seq, ","); got != "a,d,t" {
		t.Fatalf("got %s", got)
	}
}
