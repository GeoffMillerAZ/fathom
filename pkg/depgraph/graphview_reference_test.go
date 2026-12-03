package depgraph

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"sort"
	"testing"
)

// The reference below is deliberately naive: dense distance matrices from
// Floyd-Warshall and exhaustive path enumeration. It shares no code with the
// engine beyond the exported types. It checks reachability, depths, SCC
// membership and lexicographic choice independently. The completeness rules
// (stoppers, depth cut) are restated here in the same form as the engine, so
// they are pinned by the fixed tests in graphview_fix_test.go and the
// property tests, not by this comparison alone.

const refInf = 1 << 20

type genOpts struct {
	stopProb float64 // chance a node carries stops
	unread   bool    // allow unread nodes (absent from Nodes) and absent seeds
}

var kindPool = []string{"k0", "k1", "k2"}

func genGraph(rng *rand.Rand, o genOpts) (Digraph, []string) {
	n := rng.IntN(25)
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("n%02d", i)
	}
	// Mixed lengths and odd characters, so order meets prefixes ("n0" < "n00").
	if n >= 5 {
		extras := []string{"n", "n0", "n00:x", "n#1", `n\2`}
		ids = append(ids, extras[:rng.IntN(len(extras)+1)]...)
		n = len(ids)
	}
	var g Digraph
	for _, id := range ids {
		if o.unread && rng.IntN(12) == 0 {
			continue // declared nowhere: an unread node
		}
		node := Node{ID: id}
		if rng.Float64() < o.stopProb {
			for s := 0; s <= rng.IntN(2); s++ {
				node.Stops = append(node.Stops, Stop{Code: []string{"a", "b", "c"}[rng.IntN(3)], Line: rng.IntN(4), Outward: rng.IntN(2) == 0})
			}
		}
		g.Nodes = append(g.Nodes, node)
	}
	targets := append([]string(nil), ids...)
	if o.unread {
		targets = append(targets, "u0", "u1")
	}
	density := rng.Float64() * 0.4
	for _, from := range ids {
		for _, to := range targets {
			if rng.Float64() >= density {
				continue
			}
			for c := 0; c <= rng.IntN(2); c++ {
				g.Arcs = append(g.Arcs, Arc{From: from, To: to, Kind: kindPool[rng.IntN(3)], Line: rng.IntN(6)})
			}
		}
	}
	var seeds []string
	if n > 0 {
		for s := 0; s < rng.IntN(4); s++ {
			seeds = append(seeds, ids[rng.IntN(n)])
		}
	}
	if o.unread && rng.IntN(8) == 0 {
		seeds = append(seeds, "zz")
	}
	rng.Shuffle(len(g.Nodes), func(i, j int) { g.Nodes[i], g.Nodes[j] = g.Nodes[j], g.Nodes[i] })
	rng.Shuffle(len(g.Arcs), func(i, j int) { g.Arcs[i], g.Arcs[j] = g.Arcs[j], g.Arcs[i] })
	return g, seeds
}

type refGraph struct {
	ids     []string
	pos     map[string]int
	stops   [][]Stop
	arcs    []Arc // kind-filtered, deduplicated, sorted
	adj     [][]bool
	dist    [][]int
	selfArc map[int]bool
}

func refStops(in []Stop) []Stop {
	seen := map[Stop]bool{}
	var out []Stop
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Code != out[j].Code {
			return out[i].Code < out[j].Code
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Outward && !out[j].Outward
	})
	return out
}

// refInward is the inward subset of a stop list (order kept).
func refInward(in []Stop) []Stop {
	var out []Stop
	for _, s := range in {
		if !s.Outward {
			out = append(out, s)
		}
	}
	return out
}

// refCache memoizes buildRef per (graph, extras, kinds) within one test goroutine.
var refCache = map[string]*refGraph{}

func buildRef(g Digraph, extra []string, kinds []string) *refGraph {
	// Extras already in the graph add nothing to the universe: drop them so
	// builds are shared.
	present := map[string]bool{}
	for _, n := range g.Nodes {
		present[n.ID] = true
	}
	for _, a := range g.Arcs {
		present[a.From], present[a.To] = true, true
	}
	var fresh []string
	for _, e := range extra {
		if !present[e] {
			fresh = append(fresh, e)
		}
	}
	sort.Strings(fresh)
	extra = fresh
	key := fmt.Sprintf("%p|%v|%v", &g.Nodes, extra, kinds)
	if len(g.Nodes) > 0 {
		key = fmt.Sprintf("%p|%v|%v", &g.Nodes[0], extra, kinds)
	}
	if len(g.Arcs) > 0 {
		key += fmt.Sprintf("|%p", &g.Arcs[0])
	}
	if r, ok := refCache[key]; ok {
		return r
	}
	r := buildRefUncached(g, extra, kinds)
	refCache[key] = r
	return r
}

func buildRefUncached(g Digraph, extra []string, kinds []string) *refGraph {
	r := &refGraph{pos: map[string]int{}, selfArc: map[int]bool{}}
	set := map[string]bool{}
	for _, n := range g.Nodes {
		set[n.ID] = true
	}
	all := map[string]bool{}
	for id := range set {
		all[id] = true
	}
	for _, e := range extra {
		all[e] = true
	}
	for _, a := range g.Arcs {
		all[a.From], all[a.To] = true, true
	}
	for id := range all {
		r.ids = append(r.ids, id)
	}
	sort.Strings(r.ids)
	n := len(r.ids)
	r.stops = make([][]Stop, n)
	declared := map[string][]Stop{}
	for _, nd := range g.Nodes {
		declared[nd.ID] = nd.Stops
	}
	for i, id := range r.ids {
		r.pos[id] = i
		if set[id] {
			r.stops[i] = refStops(declared[id])
		} else {
			r.stops[i] = []Stop{{Code: StopNotRead}}
		}
	}
	ok := func(k string) bool {
		if len(kinds) == 0 {
			return true
		}
		for _, x := range kinds {
			if x == k {
				return true
			}
		}
		return false
	}
	seen := map[Arc]bool{}
	for _, a := range g.Arcs {
		if ok(a.Kind) && !seen[a] {
			seen[a] = true
			r.arcs = append(r.arcs, a)
		}
	}
	sort.Slice(r.arcs, func(i, j int) bool {
		x, y := r.arcs[i], r.arcs[j]
		if x.From != y.From {
			return x.From < y.From
		}
		if x.To != y.To {
			return x.To < y.To
		}
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		return x.Line < y.Line
	})
	r.adj = make([][]bool, n)
	r.dist = make([][]int, n)
	for i := range r.adj {
		r.adj[i] = make([]bool, n)
		r.dist[i] = make([]int, n)
		for j := range r.dist[i] {
			r.dist[i][j] = refInf
		}
		r.dist[i][i] = 0
	}
	for _, a := range r.arcs {
		f, t := r.pos[a.From], r.pos[a.To]
		r.adj[f][t] = true
		if f == t {
			r.selfArc[f] = true
		}
		if f != t {
			r.dist[f][t] = 1
		}
	}
	for k := 0; k < n; k++ {
		rowK := r.dist[k]
		for i := 0; i < n; i++ {
			rowI := r.dist[i]
			dik := rowI[k]
			if dik >= refInf {
				continue
			}
			for j := 0; j < n; j++ {
				if dik+rowK[j] < rowI[j] {
					rowI[j] = dik + rowK[j]
				}
			}
		}
	}
	return r
}

func (r *refGraph) stopper(i int) Stopper { return Stopper{ID: r.ids[i], Stops: r.stops[i]} }

func refClosure(g Digraph, seeds []string, o WalkOptions) Reach {
	r := buildRef(g, seeds, o.Kinds)
	n := len(r.ids)
	depth := make([]int, n)
	for v := 0; v < n; v++ {
		depth[v] = refInf
		for _, s := range seeds {
			si := r.pos[s]
			d := r.dist[si][v]
			if o.Reverse {
				d = r.dist[v][si]
			}
			if d < depth[v] {
				depth[v] = d
			}
		}
		if depth[v] >= refInf || (o.Depth > 0 && depth[v] > o.Depth) {
			depth[v] = -1
		}
	}
	var out Reach
	for v := 0; v < n; v++ {
		if depth[v] >= 0 {
			out.Nodes = append(out.Nodes, Reached{ID: r.ids[v], Depth: depth[v]})
		}
	}
	for _, a := range r.arcs {
		end, other := r.pos[a.From], r.pos[a.To]
		if o.Reverse {
			end, other = other, end
		}
		if depth[end] >= 0 && (o.Depth == 0 || depth[end] < o.Depth) {
			out.Arcs = append(out.Arcs, a)
		}
		if o.Depth > 0 && depth[end] == o.Depth && depth[other] < 0 {
			out.DepthCut = true // an arc leaves the bounded set
		}
	}
	for v := 0; v < n; v++ {
		listed := r.stops[v]
		if o.Reverse {
			listed = refInward(listed) // reverse reasoning: only stops that may name a tree node
		}
		if len(listed) == 0 {
			continue
		}
		in := depth[v] >= 0
		if o.Depth > 0 && depth[v] == o.Depth && !o.Reverse {
			out.DepthCut = true // stops at the bound may hide arcs beyond it
		}
		if len(seeds) == 0 {
			continue
		}
		if o.Reverse && in && o.Depth > 0 && depth[v] >= 2 && refPullsIn(r, depth, v, o.Depth-1) {
			out.Stoppers = append(out.Stoppers, Stopper{ID: r.ids[v], Stops: listed})
			continue // a hidden arc to a seed could bring an unreached node inside the bound
		}
		if o.Reverse == in {
			continue // forward wants inside, reverse wants outside
		}
		out.Stoppers = append(out.Stoppers, Stopper{ID: r.ids[v], Stops: listed})
	}
	out.Complete = len(out.Stoppers) == 0
	return refNormReach(out)
}

// refPullsIn says some node outside the bounded set reaches v in at most
// steps arcs, from the distance matrix.
func refPullsIn(r *refGraph, depth []int, v, steps int) bool {
	for u := range r.ids {
		if depth[u] < 0 && r.dist[u][v] <= steps {
			return true
		}
	}
	return false
}

func refNormReach(r Reach) Reach {
	if r.Nodes == nil {
		r.Nodes = []Reached{}
	}
	if r.Arcs == nil {
		r.Arcs = []Arc{}
	}
	if r.Stoppers == nil {
		r.Stoppers = []Stopper{}
	}
	return r
}

func refSCC(g Digraph, kinds []string) SCCs {
	r := buildRef(g, nil, kinds)
	n := len(r.ids)
	done := make([]bool, n)
	var out SCCs
	for i := 0; i < n; i++ {
		if done[i] {
			continue
		}
		var members []int
		for j := 0; j < n; j++ {
			if r.dist[i][j] < refInf && r.dist[j][i] < refInf {
				members = append(members, j)
				done[j] = true
			}
		}
		if len(members) < 2 && !r.selfArc[i] {
			continue
		}
		in := map[int]bool{}
		c := Component{Nodes: []string{}, Arcs: []Arc{}}
		for _, m := range members {
			in[m] = true
			c.Nodes = append(c.Nodes, r.ids[m])
		}
		for _, a := range r.arcs {
			if in[r.pos[a.From]] && in[r.pos[a.To]] {
				c.Arcs = append(c.Arcs, a)
			}
		}
		out.Components = append(out.Components, c)
	}
	sort.Slice(out.Components, func(i, j int) bool { return out.Components[i].Nodes[0] < out.Components[j].Nodes[0] })
	for v := 0; v < n; v++ {
		if in := refInward(r.stops[v]); len(in) > 0 {
			out.Stoppers = append(out.Stoppers, Stopper{ID: r.ids[v], Stops: in})
		}
	}
	out.Complete = len(out.Stoppers) == 0
	if out.Components == nil {
		out.Components = []Component{}
	}
	if out.Stoppers == nil {
		out.Stoppers = []Stopper{}
	}
	return out
}

func refPath(g Digraph, from, to string, kinds []string) Path {
	r := buildRef(g, []string{from, to}, kinds)
	a, b := r.pos[from], r.pos[to]
	n := len(r.ids)
	p := Path{Arcs: []Arc{}, Stoppers: []Stopper{}}
	d := r.dist[a][b]
	limit := d
	if d >= refInf {
		limit = refInf // every reachable node counts
	} else {
		p.Found = true
		var best []int
		var walk func(cur int, trail []int)
		walk = func(cur int, trail []int) {
			step := len(trail) - 1
			if step == d {
				if cur == b && (best == nil || lexLess(r.ids, trail, best)) {
					best = append([]int(nil), trail...)
				}
				return
			}
			for nx := 0; nx < n; nx++ {
				if r.adj[cur][nx] && nx != cur && r.dist[a][nx] == step+1 && r.dist[nx][b] == d-step-1 {
					walk(nx, append(trail, nx))
				}
			}
		}
		walk(a, []int{a})
		for i := 0; i+1 < len(best); i++ {
			for _, arc := range r.arcs { // sorted: first match is min (kind, line)
				if r.pos[arc.From] == best[i] && r.pos[arc.To] == best[i+1] {
					p.Arcs = append(p.Arcs, arc)
					break
				}
			}
		}
	}
	for v := 0; v < n; v++ {
		if r.dist[a][v] < refInf && (r.dist[a][v] < limit || (v == b && p.Found)) && len(r.stops[v]) > 0 {
			p.Stoppers = append(p.Stoppers, r.stopper(v))
		}
	}
	p.Complete = len(p.Stoppers) == 0
	return p
}

func lexLess(ids []string, a, b []int) bool {
	for i := range a {
		if a[i] != b[i] {
			return ids[a[i]] < ids[b[i]]
		}
	}
	return false
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// refDedup is a map-based dedup, independent of the engine's sortedUnique.
func refDedup(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func graphJSON(g Digraph) string { b, _ := json.Marshal(g); return string(b) }

func TestGraphViewsAgreeWithNaiveReference(t *testing.T) {
	const graphs = 10000
	kindSets := func(rng *rand.Rand) [][]string {
		return [][]string{nil, {kindPool[rng.IntN(3)]}}
	}
	for i := 0; i < graphs; i++ {
		clear(refCache)
		rng := rand.New(rand.NewPCG(0x4C580040, uint64(i)))
		g, seeds := genGraph(rng, genOpts{stopProb: 0.2, unread: true})
		ctx := func() string { return fmt.Sprintf("graph %d: %s seeds=%v", i, graphJSON(g), seeds) }
		for _, kinds := range kindSets(rng) {
			for _, rev := range []bool{false, true} {
				depths := []int{0, 1, 2}
				if rev {
					// Depth 3 and 4 let the F59-R2 distance pass run more than
					// one level (FIX 3, K362).
					depths = append(depths, 3, 4)
				}
				for _, depth := range depths {
					o := WalkOptions{Reverse: rev, Depth: depth, Kinds: kinds}
					got, err := Closure(g, seeds, o)
					if err != nil {
						t.Fatalf("%s: %v", ctx(), err)
					}
					if want := refClosure(g, refDedup(seeds), o); !reflect.DeepEqual(got, want) {
						t.Fatalf("%s opts=%+v\n got %s\nwant %s", ctx(), o, mustJSON(t, got), mustJSON(t, want))
					}
				}
			}
			scc, err := StronglyConnected(g, kinds)
			if err != nil {
				t.Fatal(err)
			}
			if want := refSCC(g, kinds); !reflect.DeepEqual(scc, want) {
				t.Fatalf("%s scc kinds=%v\n got %s\nwant %s", ctx(), kinds, mustJSON(t, scc), mustJSON(t, want))
			}
			for q := 0; q < 3; q++ {
				from, to := fmt.Sprintf("n%02d", rng.IntN(25)), fmt.Sprintf("n%02d", rng.IntN(25))
				got, err := ShortestPath(g, from, to, kinds)
				if err != nil {
					t.Fatal(err)
				}
				if want := refPath(g, from, to, kinds); !reflect.DeepEqual(got, want) {
					t.Fatalf("%s path %s->%s kinds=%v\n got %s\nwant %s", ctx(), from, to, kinds, mustJSON(t, got), mustJSON(t, want))
				}
			}
		}
	}
}

func shuffled(rng *rand.Rand, g Digraph) Digraph {
	out := Digraph{Nodes: append([]Node(nil), g.Nodes...), Arcs: append([]Arc(nil), g.Arcs...)}
	rng.Shuffle(len(out.Nodes), func(i, j int) { out.Nodes[i], out.Nodes[j] = out.Nodes[j], out.Nodes[i] })
	rng.Shuffle(len(out.Arcs), func(i, j int) { out.Arcs[i], out.Arcs[j] = out.Arcs[j], out.Arcs[i] })
	return out
}

func TestGraphViewsInputOrderInvariant(t *testing.T) {
	for i := 0; i < 300; i++ {
		rng := rand.New(rand.NewPCG(7, uint64(i)))
		g, seeds := genGraph(rng, genOpts{stopProb: 0.2, unread: true})
		h := shuffled(rng, g)
		hs := append([]string(nil), seeds...)
		rng.Shuffle(len(hs), func(a, b int) { hs[a], hs[b] = hs[b], hs[a] })
		for _, rev := range []bool{false, true} {
			o := WalkOptions{Reverse: rev, Depth: i % 3}
			a, _ := Closure(g, seeds, o)
			b, _ := Closure(h, hs, o)
			if mustJSON(t, a) != mustJSON(t, b) {
				t.Fatalf("closure order-dependent on graph %d", i)
			}
		}
		a, _ := StronglyConnected(g, nil)
		b, _ := StronglyConnected(h, nil)
		if mustJSON(t, a) != mustJSON(t, b) {
			t.Fatalf("scc order-dependent on graph %d", i)
		}
		pa, _ := ShortestPath(g, "n00", "n03", nil)
		pb, _ := ShortestPath(h, "n00", "n03", nil)
		if mustJSON(t, pa) != mustJSON(t, pb) {
			t.Fatalf("path order-dependent on graph %d", i)
		}
	}
}

// TestClosureThroughUnknownNeverComplete: a stop on any reached node that is
// makes a forward closure incomplete, on the depth frontier too (LU-D3), and
// the node is listed with its codes.
func TestClosureThroughUnknownNeverComplete(t *testing.T) {
	mutated := 0
	for i := 0; i < 2000; i++ {
		rng := rand.New(rand.NewPCG(11, uint64(i)))
		g, seeds := genGraph(rng, genOpts{stopProb: 0.25, unread: true})
		o := WalkOptions{Depth: rng.IntN(3)}
		r, err := Closure(g, seeds, o)
		if err != nil {
			t.Fatal(err)
		}
		listed := map[string]Stopper{}
		for _, s := range r.Stoppers {
			listed[s.ID] = s
		}
		declared := map[string][]Stop{}
		for _, n := range g.Nodes {
			declared[n.ID] = n.Stops
		}
		for _, n := range r.Nodes {
			stops, ok := declared[n.ID]
			if !ok {
				stops = []Stop{{Code: StopNotRead}}
			}
			if len(stops) > 0 {
				if r.Complete {
					t.Fatalf("graph %d: complete through stopped node %s", i, n.ID)
				}
				if _, ok := listed[n.ID]; !ok {
					t.Fatalf("graph %d: stopped node %s not listed", i, n.ID)
				}
			}
		}
	}
	// Mutation: stop-free graphs, then one stop on a reached node.
	for i := 0; i < 2000; i++ {
		rng := rand.New(rand.NewPCG(13, uint64(i)))
		g, seeds := genGraph(rng, genOpts{})
		if len(seeds) == 0 {
			continue
		}
		o := WalkOptions{Depth: rng.IntN(3)}
		r, _ := Closure(g, seeds, o)
		if !r.Complete {
			t.Fatalf("graph %d: stop-free graph incomplete", i)
		}
		var cands []string
		for _, n := range r.Nodes {
			cands = append(cands, n.ID)
		}
		if len(cands) == 0 {
			continue
		}
		pick := cands[rng.IntN(len(cands))]
		m := Digraph{Arcs: g.Arcs}
		for _, n := range g.Nodes {
			if n.ID == pick {
				n.Stops = []Stop{{Code: "x", Line: 1}}
			}
			m.Nodes = append(m.Nodes, n)
		}
		r2, _ := Closure(m, seeds, o)
		if r2.Complete {
			t.Fatalf("graph %d: mutation at %s stayed complete", i, pick)
		}
		mutated++
	}
	if mutated < 500 {
		t.Fatalf("only %d mutations exercised", mutated)
	}
}

// TestReverseClosureStopsOnOutsideUnknown: for impact sets, an unknown in an
// unrelated node, or an unread node, makes the answer incomplete. A stop
// inside the set does not.
func TestReverseClosureStopsOnOutsideUnknown(t *testing.T) {
	base := Digraph{
		Nodes: []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "outside"}},
		Arcs:  []Arc{{From: "b", To: "a", Kind: "deps"}, {From: "c", To: "b", Kind: "deps"}},
	}
	r, _ := Closure(base, []string{"a"}, WalkOptions{Reverse: true})
	if !r.Complete || len(r.Nodes) != 3 {
		t.Fatalf("clean graph: %+v", r)
	}
	inside := base
	inside.Nodes = []Node{{ID: "a"}, {ID: "b", Stops: []Stop{{Code: "dynamic-import", Line: 2}}}, {ID: "c"}, {ID: "outside"}}
	if r, _ = Closure(inside, []string{"a"}, WalkOptions{Reverse: true}); !r.Complete {
		t.Fatalf("stop inside the set must not matter in reverse: %+v", r)
	}
	out := base
	out.Nodes = []Node{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "outside", Stops: []Stop{{Code: "dynamic-import", Line: 5}}}}
	r, _ = Closure(out, []string{"a"}, WalkOptions{Reverse: true})
	if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "outside" {
		t.Fatalf("outside stop: %+v", r)
	}
	unread := base
	unread.Arcs = append(append([]Arc(nil), base.Arcs...), Arc{From: "outside", To: "ghost", Kind: "deps"})
	r, _ = Closure(unread, []string{"a"}, WalkOptions{Reverse: true})
	if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "ghost" || r.Stoppers[0].Stops[0].Code != StopNotRead {
		t.Fatalf("unread node: %+v", r)
	}
	// Property: reverse completeness equals "no stopped or unread node outside the set".
	for i := 0; i < 1000; i++ {
		rng := rand.New(rand.NewPCG(17, uint64(i)))
		g, seeds := genGraph(rng, genOpts{stopProb: 0.1, unread: true})
		r, _ := Closure(g, seeds, WalkOptions{Reverse: true})
		in := map[string]bool{}
		for _, n := range r.Nodes {
			in[n.ID] = true
		}
		want := true
		declared := map[string][]Stop{}
		for _, n := range g.Nodes {
			declared[n.ID] = n.Stops
		}
		ends := map[string]bool{}
		for _, a := range g.Arcs {
			ends[a.From], ends[a.To] = true, true
		}
		for _, n := range g.Nodes {
			ends[n.ID] = true
		}
		for id := range ends {
			stops, ok := declared[id]
			if (!ok || len(refInward(stops)) > 0) && !in[id] {
				want = false
			}
		}
		if len(seeds) == 0 {
			want = true
		}
		if r.Complete != want {
			t.Fatalf("graph %d: Complete=%v want %v", i, r.Complete, want)
		}
	}
}

func genGraphFixed(i int) (Digraph, []string) {
	return genGraph(newRng(99, uint64(i)), genOpts{stopProb: 0.2, unread: true})
}

func newRng(a, b uint64) *rand.Rand { return rand.New(rand.NewPCG(a, b)) }
