package depgraph

import (
	"fmt"
	"testing"
)

// FIX 3 LX-40 r3: the F59 inside-stopper test of a bounded reverse closure is
// one traversal, not one per reached stopper. The control counts arc
// examinations, so it does not depend on runner speed.

// f59Chain is n0 -> n1 -> ... -> n(N-1), every node with an inward stop, and
// one disconnected node X. The seed is the chain's end; the bound is the
// whole chain, so every chain node is reached and no unreached node reaches
// any of them.
func f59Chain(n int) (Digraph, string) {
	g := Digraph{Nodes: []Node{{ID: "X"}}}
	for i := 0; i < n; i++ {
		g.Nodes = append(g.Nodes, Node{ID: fmt.Sprintf("n%05d", i), Stops: inwardStop})
		if i > 0 {
			g.Arcs = append(g.Arcs, arc(fmt.Sprintf("n%05d", i-1), fmt.Sprintf("n%05d", i), "deps", 1))
		}
	}
	return g, fmt.Sprintf("n%05d", n-1)
}

func TestBoundedReverseStopperCheckIsOneTraversal(t *testing.T) {
	const n = 2000
	for _, connected := range []bool{false, true} {
		g, seed := f59Chain(n)
		o := WalkOptions{Reverse: true, Depth: n}
		if connected {
			// X -> n00000 puts X at distance n, one past the bound, so the
			// distance pass walks the whole chain and every inside node at
			// depth 2 or more stops (K361).
			g.Arcs = append(g.Arcs, arc("X", "n00000", "deps", 1))
			o.Depth = n - 1
		}
		r, visits, err := closure(g, []string{seed}, o)
		if err != nil {
			t.Fatal(err)
		}
		// The answer, by hand (the per-node reference is quadratic here and
		// TestBoundedReverseOnePassMatchesPerNodeRule compares it on small
		// chains). Disconnected: X reaches nothing, so the answer is the
		// unbounded one. Connected: n0000k sits at depth n-1-k and distance
		// k+1 from X, so every inside node at depth 2 or more, n00000 to
		// n(n-3), is within Depth-1 = n-2 of X and stops.
		if len(r.Nodes) != n {
			t.Fatalf("connected=%v: %d nodes reached, want %d", connected, len(r.Nodes), n)
		}
		if !connected {
			u, err := Closure(g, []string{seed}, WalkOptions{Reverse: true})
			if err != nil {
				t.Fatal(err)
			}
			if mustJSON(t, r.Stoppers) != mustJSON(t, u.Stoppers) || r.Complete != u.Complete {
				t.Fatalf("disconnected: bounded stoppers %s differ from unbounded %s", mustJSON(t, r.Stoppers), mustJSON(t, u.Stoppers))
			}
		} else {
			if len(r.Stoppers) != n-2 || r.Complete {
				t.Fatalf("connected: %d stoppers, complete %v; want %d, false", len(r.Stoppers), r.Complete, n-2)
			}
			for k, s := range r.Stoppers {
				if want := fmt.Sprintf("n%05d", k); s.ID != want {
					t.Fatalf("connected: stopper %d is %s, want %s", k, s.ID, want)
				}
			}
		}
		// Linear bound: the walk and the distance pass each examine an arc
		// at most once. The per-stopper walk examined about n*n/2.
		if limit := 2 * len(g.Arcs); visits > limit {
			t.Fatalf("connected=%v: bounded reverse closure examined %d arcs, want at most %d (2 per arc)", connected, visits, limit)
		}
		if connected && visits < len(g.Arcs)+n/2 {
			t.Fatalf("connected: %d arc examinations, the distance pass did not walk the chain", visits)
		}
	}
}

// With an unreached node feeding the chain's start, every inside node at
// distance >= 2 whose distance from that node is within Depth-1 stops, and the
// rest do not: the one-pass distances agree with the per-node rule.
func TestBoundedReverseOnePassMatchesPerNodeRule(t *testing.T) {
	for _, n := range []int{3, 4, 7, 12} {
		for depth := 2; depth <= n+1; depth++ {
			g, seed := f59Chain(n)
			g.Arcs = append(g.Arcs, arc("X", "n00000", "deps", 1))
			got, err := Closure(g, []string{seed}, WalkOptions{Reverse: true, Depth: depth})
			if err != nil {
				t.Fatal(err)
			}
			want := refClosure(g, []string{seed}, WalkOptions{Reverse: true, Depth: depth})
			if mustJSON(t, refNormReach(got)) != mustJSON(t, refNormReach(want)) {
				t.Fatalf("n=%d depth=%d:\n got %s\nwant %s", n, depth, mustJSON(t, refNormReach(got)), mustJSON(t, refNormReach(want)))
			}
		}
	}
}

// BenchmarkBoundedReverseChain is the FIX 3 scaling replay: bounded reverse
// closure over the whole chain at 1,000 to 8,000 reached nodes.
func BenchmarkBoundedReverseChain(b *testing.B) {
	for _, n := range []int{1000, 2000, 4000, 8000} {
		g, seed := f59Chain(n)
		for _, depth := range []int{0, n} {
			b.Run(fmt.Sprintf("n=%d/depth=%d", n, depth), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					if _, err := Closure(g, []string{seed}, WalkOptions{Reverse: true, Depth: depth}); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
