package depgraph

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func arc(from, to, kind string, line int) Arc { return Arc{From: from, To: to, Kind: kind, Line: line} }

func nodes(ids ...string) []Node {
	out := make([]Node, len(ids))
	for i, id := range ids {
		out[i] = Node{ID: id}
	}
	return out
}

// TestClosureReverseMatchesDependents ties the generalized walk to the
// original reverse BFS: same set, seeds excluded, cycles included.
func TestClosureReverseMatchesDependents(t *testing.T) {
	cases := []struct {
		spec  map[string][]string
		seeds []string
	}{
		{map[string][]string{"base-static": nil, "runtime": {"base-static"}, "api": {"runtime"}, "worker": {"runtime"}, "unrelated": nil}, []string{"base-static"}},
		{map[string][]string{"a": {"b"}, "b": {"c"}, "c": {"a"}, "d": {"a"}}, []string{"a"}},
		{map[string][]string{"base": nil, "app": {"base"}}, []string{"base", "app"}},
		{map[string][]string{"x": {"missing"}, "y": {"x"}}, []string{"missing"}},
		{map[string][]string{}, []string{"a"}},
	}
	for i, c := range cases {
		us := units(c.spec)
		var g Digraph
		for _, u := range us {
			g.Nodes = append(g.Nodes, Node{ID: u.Name})
			for _, d := range u.Deps {
				g.Arcs = append(g.Arcs, arc(u.Name, d, "deps", 0))
			}
		}
		r, err := Closure(g, c.seeds, WalkOptions{Reverse: true})
		if err != nil {
			t.Fatal(err)
		}
		seed := map[string]bool{}
		for _, s := range c.seeds {
			seed[s] = true
		}
		var got []string
		for _, n := range r.Nodes {
			if !seed[n.ID] {
				got = append(got, n.ID)
			}
		}
		if want := Dependents(us, c.seeds); !reflect.DeepEqual(got, want) {
			t.Errorf("case %d: closure %v, Dependents %v", i, got, want)
		}
	}
}

func TestClosureDepthFrontierRule(t *testing.T) {
	g := Digraph{
		Nodes: []Node{{ID: "a"}, {ID: "b", Stops: []Stop{{Code: "s", Line: 1}}}, {ID: "c", Stops: []Stop{{Code: "s", Line: 2}}}, {ID: "d"}},
		Arcs:  []Arc{arc("a", "b", "deps", 1), arc("b", "c", "deps", 2), arc("c", "d", "deps", 3)},
	}
	r, _ := Closure(g, []string{"a"}, WalkOptions{Depth: 1})
	if !r.DepthCut || r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "b" || len(r.Nodes) != 2 || len(r.Arcs) != 1 {
		t.Fatalf("depth 1: %+v", r)
	}
	r, _ = Closure(g, []string{"a"}, WalkOptions{Depth: 2})
	if !r.DepthCut || r.Complete || len(r.Stoppers) != 2 || r.Stoppers[0].ID != "b" || r.Stoppers[1].ID != "c" {
		t.Fatalf("depth 2: %+v", r)
	}
	r, _ = Closure(g, []string{"a"}, WalkOptions{})
	if len(r.Stoppers) != 2 || r.DepthCut || len(r.Nodes) != 4 {
		t.Fatalf("unbounded: %+v", r)
	}
}

func TestClosureErrors(t *testing.T) {
	ok := Digraph{Nodes: nodes("a")}
	bad := []struct {
		name string
		g    Digraph
		s    []string
		o    WalkOptions
	}{
		{"empty node", Digraph{Nodes: nodes("")}, nil, WalkOptions{}},
		{"duplicate", Digraph{Nodes: nodes("a", "a")}, nil, WalkOptions{}},
		{"negative depth", ok, nil, WalkOptions{Depth: -1}},
		{"empty kind", ok, nil, WalkOptions{Kinds: []string{""}}},
		{"empty seed", ok, []string{""}, WalkOptions{}},
		{"empty arc end", Digraph{Arcs: []Arc{arc("", "a", "k", 0)}}, nil, WalkOptions{}},
	}
	for _, c := range bad {
		if _, err := Closure(c.g, c.s, c.o); err == nil {
			t.Errorf("%s: no error", c.name)
		}
	}
	if _, err := StronglyConnected(Digraph{Nodes: nodes("a", "a")}, nil); err == nil {
		t.Error("scc duplicate: no error")
	}
	if _, err := StronglyConnected(ok, []string{""}); err == nil {
		t.Error("scc empty kind: no error")
	}
	if _, err := ShortestPath(ok, "", "a", nil); err == nil {
		t.Error("path empty id: no error")
	}
	if _, err := ShortestPath(ok, "a", "a", []string{""}); err == nil {
		t.Error("path empty kind: no error")
	}
}

// TestClosureOpaqueIDs: prefixes and separators in IDs carry no meaning.
func TestClosureOpaqueIDs(t *testing.T) {
	g := Digraph{
		Nodes: nodes("f:a:b", "f:a", "s:a#b", "d:a/"),
		Arcs:  []Arc{arc("f:a:b", "f:a", "deps", 1), arc("f:a", "s:a#b", "deps", 2)},
	}
	r, _ := Closure(g, []string{"f:a:b"}, WalkOptions{})
	if len(r.Nodes) != 3 || !r.Complete {
		t.Fatalf("%+v", r)
	}
}

func TestStronglyConnectedDeepChainNoRecursion(t *testing.T) {
	const n = 100000
	g := Digraph{Nodes: make([]Node, n)}
	for i := 0; i < n; i++ {
		g.Nodes[i] = Node{ID: fmt.Sprintf("n%06d", i)}
		if i+1 < n {
			g.Arcs = append(g.Arcs, arc(g.Nodes[i].ID, fmt.Sprintf("n%06d", i+1), "deps", 0))
		}
	}
	r, err := StronglyConnected(g, nil)
	if err != nil || len(r.Components) != 0 || !r.Complete {
		t.Fatalf("chain: %v %+v", err, r)
	}
	g.Arcs = append(g.Arcs, arc(fmt.Sprintf("n%06d", n-1), "n000000", "deps", 0))
	r, _ = StronglyConnected(g, nil)
	if len(r.Components) != 1 || len(r.Components[0].Nodes) != n || len(r.Components[0].Arcs) != n {
		t.Fatalf("ring: %d components", len(r.Components))
	}
	// A deep forward walk is iterative too.
	c, _ := Closure(g, []string{"n000000"}, WalkOptions{})
	if len(c.Nodes) != n {
		t.Fatalf("closure over ring reached %d", len(c.Nodes))
	}
}

func TestStronglyConnectedOrder(t *testing.T) {
	g := Digraph{
		Nodes: nodes("z", "y", "m", "c", "b", "a", "solo", "self"),
		Arcs: []Arc{
			arc("z", "y", "deps", 1), arc("y", "z", "deps", 2),
			arc("c", "b", "deps", 1), arc("b", "a", "deps", 1), arc("a", "c", "deps", 1),
			arc("self", "self", "deps", 9), arc("m", "solo", "deps", 1),
		},
	}
	r, _ := StronglyConnected(g, nil)
	var got [][]string
	for _, c := range r.Components {
		got = append(got, c.Nodes)
	}
	want := [][]string{{"a", "b", "c"}, {"self"}, {"y", "z"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("components %v want %v", got, want)
	}
	if len(r.Components[0].Arcs) != 3 || r.Components[0].Arcs[0] != arc("a", "c", "deps", 1) {
		t.Fatalf("arcs %+v", r.Components[0].Arcs)
	}
	// Kind filter breaks the cycle.
	g.Arcs[1].Kind = "links"
	r, _ = StronglyConnected(g, []string{"deps"})
	if len(r.Components) != 2 {
		t.Fatalf("kind filter: %+v", r.Components)
	}
	// Any stop blocks completeness.
	g.Nodes[6].Stops = []Stop{{Code: "x"}}
	r, _ = StronglyConnected(g, nil)
	if r.Complete || len(r.Stoppers) != 1 {
		t.Fatalf("stoppers %+v", r)
	}
}

func TestShortestPathLexMinTieBreak(t *testing.T) {
	g := Digraph{
		Nodes: nodes("s", "t", "a", "b", "c", "x"),
		Arcs: []Arc{
			arc("s", "c", "deps", 1), arc("s", "b", "deps", 1), arc("s", "a", "deps", 1),
			arc("a", "t", "deps", 1), arc("b", "t", "deps", 1), arc("c", "t", "deps", 1),
			arc("s", "x", "deps", 1), arc("x", "a", "deps", 1),
		},
	}
	p, _ := ShortestPath(g, "s", "t", nil)
	if !p.Found || len(p.Arcs) != 2 || p.Arcs[0].To != "a" || p.Arcs[1].From != "a" {
		t.Fatalf("%+v", p)
	}
	// Lex order is on the whole sequence: both b and c continue to d, pick via smaller first hop.
	p, _ = ShortestPath(g, "s", "s", nil)
	if !p.Found || len(p.Arcs) != 0 || !p.Complete {
		t.Fatalf("self: %+v", p)
	}
}

func TestShortestPathParallelArcKindLine(t *testing.T) {
	g := Digraph{
		Nodes: nodes("a", "b"),
		Arcs:  []Arc{arc("a", "b", "order", 1), arc("a", "b", "deps", 9), arc("a", "b", "deps", 4), arc("a", "b", "links", 0)},
	}
	p, _ := ShortestPath(g, "a", "b", nil)
	if len(p.Arcs) != 1 || p.Arcs[0] != arc("a", "b", "deps", 4) {
		t.Fatalf("%+v", p.Arcs)
	}
	p, _ = ShortestPath(g, "a", "b", []string{"order", "links"})
	if p.Arcs[0] != arc("a", "b", "links", 0) {
		t.Fatalf("%+v", p.Arcs)
	}
}

func TestShortestPathCompleteness(t *testing.T) {
	// Stop on a node that could hide a shorter path.
	g := Digraph{
		Nodes: []Node{{ID: "a"}, {ID: "h", Stops: []Stop{{Code: "dynamic-import", Line: 3}}}, {ID: "m"}, {ID: "b"}},
		Arcs:  []Arc{arc("a", "m", "deps", 1), arc("m", "b", "deps", 1), arc("a", "h", "deps", 2)},
	}
	p, _ := ShortestPath(g, "a", "b", nil)
	if !p.Found || p.Complete || len(p.Stoppers) != 1 || p.Stoppers[0].ID != "h" {
		t.Fatalf("hidden shorter path: %+v", p)
	}
	// A stop at the target is a reached unknown (LU-D3): the path stays and the answer is incomplete.
	g.Nodes[3].Stops = []Stop{{Code: "x"}}
	g.Nodes[1].Stops = nil
	if p, _ = ShortestPath(g, "a", "b", nil); !p.Found || len(p.Arcs) != 2 || p.Complete || len(p.Stoppers) != 1 || p.Stoppers[0].ID != "b" {
		t.Fatalf("target stop: %+v", p)
	}
	// Not found: complete only if the whole forward closure is clean.
	g.Nodes[3].Stops = nil
	if p, _ = ShortestPath(g, "b", "a", nil); p.Found || !p.Complete {
		t.Fatalf("proved absent: %+v", p)
	}
	g.Nodes[3].Stops = []Stop{{Code: "x"}}
	if p, _ = ShortestPath(g, "b", "a", nil); p.Found || p.Complete {
		t.Fatalf("absent but b has stops: %+v", p)
	}
	// Unknown endpoint is an unread stopper.
	if p, _ = ShortestPath(g, "a", "ghost", nil); p.Found || p.Complete {
		t.Fatalf("ghost: %+v", p)
	}
}

func TestWriteDOTGolden(t *testing.T) {
	g := Digraph{
		Nodes: []Node{{ID: "a"}, {ID: "b", Stops: []Stop{{Code: "dynamic-import", Line: 4}, {Code: "external-unpinned"}}}, {ID: "c"}},
		Arcs: []Arc{
			arc("a", "b", "deps", 3), arc("a", "b", "deps", 7), arc("a", "c", "links", 0), arc("a", "c", "deps", 1),
		},
	}
	r, _ := Closure(g, []string{"a"}, WalkOptions{})
	var buf bytes.Buffer
	if err := WriteDOT(&buf, r); err != nil {
		t.Fatal(err)
	}
	want := `// complete=false stoppers=1 depth_cut=false
digraph closure {
  "a" [label="a", peripheries=2];
  "b" [label="b", style=dashed, tooltip="dynamic-import,external-unpinned"];
  "c" [label="c"];
  "a" -> "b" [label="deps:3"];
  "a" -> "c" [label="deps:1"];
  "a" -> "c" [label="links"];
}
`
	if buf.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", buf.String(), want)
	}
}

func TestWriteDOTQuoting(t *testing.T) {
	g := Digraph{Nodes: nodes(`q"u\ote`, "new\nline"), Arcs: []Arc{arc(`q"u\ote`, "new\nline", `k"`, 1)}}
	r, _ := Closure(g, []string{`q"u\ote`}, WalkOptions{})
	var buf bytes.Buffer
	_ = WriteDOT(&buf, r)
	s := buf.String()
	for _, w := range []string{`"q\"u\\ote"`, `"new\nline"`, `label="k\":1"`} {
		if !strings.Contains(s, w) {
			t.Errorf("missing %s in\n%s", w, s)
		}
	}
	if strings.Count(s, "\n") != 6 {
		t.Errorf("raw newline leaked:\n%s", s)
	}
}

func TestGraphViewsByteEqualAcrossGOMAXPROCS(t *testing.T) {
	render := func() string {
		var out strings.Builder
		for i := 0; i < 50; i++ {
			g, seeds := genGraphFixed(i)
			r, _ := Closure(g, seeds, WalkOptions{Reverse: i%2 == 0})
			s, _ := StronglyConnected(g, nil)
			p, _ := ShortestPath(g, "n00", "n05", nil)
			b, _ := json.Marshal([]any{r, s, p})
			out.Write(b)
			_ = WriteDOT(&out, r)
		}
		return out.String()
	}
	prev := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(prev)
	a := render()
	runtime.GOMAXPROCS(4)
	if b := render(); a != b {
		t.Fatal("output differs between GOMAXPROCS 1 and 4")
	}
}
