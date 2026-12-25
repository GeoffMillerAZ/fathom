package depgraph

import "errors"

// Path is a shortest-path answer. Arcs run from the start to the target.
type Path struct {
	Found    bool      `json:"found"`
	Complete bool      `json:"complete"`
	Arcs     []Arc     `json:"arcs"`
	Stoppers []Stopper `json:"stoppers"`
}

// ShortestPath finds the shortest path from one node to another over the
// given arc kinds (empty = all).
//
// Among shortest paths it returns the one whose node ID sequence is
// lexicographically smallest, and between parallel arcs the smallest (Kind,
// Line). from == to is Found with no arcs.
//
// A path does not cross a build-context arc into a file and then a contains arc
// out of it, unless that arc ends the path (see Closure).
//
// Found: the path is real. Complete means every node at forward distance
// below the path length from "from" has no stops, so no shorter path can hide,
// and the target has no stops either (LU-D3: a reached unknown at the endpoint
// is part of the answer). Stoppers are the nodes that break that.
// Not found: Complete means the forward closure of "from" has no stops, which
// proves no path exists. Stoppers are the reached nodes that break that.
func ShortestPath(g Digraph, from, to string, kinds []string) (Path, error) {
	if from == "" || to == "" {
		return Path{}, errors.New("depgraph: empty node ID")
	}
	ks, err := validateKinds(kinds)
	if err != nil {
		return Path{}, err
	}
	ix, err := buildIndex(g, []string{from, to}, ks)
	if err != nil {
		return Path{}, err
	}
	a, b := ix.pos[from], ix.pos[to]
	n := len(ix.ids)
	target := make([]bool, n)
	target[b] = true
	// The search runs over (node, state) pairs: state q of node v is at
	// v*states+q-1.
	const states = int(stateFull)
	at := func(v int, q uint8) int { return v*states + int(q) - 1 }
	bfs := func(starts []int, step func(u int, q uint8, visit func(int))) []int {
		d := make([]int, n*states)
		for i := range d {
			d[i] = -1
		}
		for _, s := range starts {
			d[s] = 0
		}
		for q := starts; len(q) > 0; q = q[1:] {
			c := q[0]
			step(c/states, uint8(c%states)+1, func(v int) {
				if d[v] < 0 {
					d[v] = d[c] + 1
					q = append(q, v)
				}
			})
		}
		return d
	}
	fromStates := bfs([]int{at(a, stateFull)}, func(u int, q uint8, visit func(int)) {
		for _, e := range ix.out[u] {
			if followsFileBytes(false, q, e.kind) {
				visit(at(e.to, grantedState(false, e, q, target)))
			}
		}
	})
	// distA[v] is the shortest distance from a to v in any state, -1 if none.
	distA := make([]int, n)
	for v := range distA {
		distA[v] = -1
		for _, d := range fromStates[v*states : (v+1)*states] {
			if d >= 0 && (distA[v] < 0 || d < distA[v]) {
				distA[v] = d
			}
		}
	}
	p := Path{Arcs: []Arc{}, Stoppers: []Stopper{}}
	collect := func(keep func(i int) bool) {
		for i := 0; i < n; i++ {
			if distA[i] >= 0 && ix.hasStops[i] && keep(i) {
				p.Stoppers = append(p.Stoppers, ix.stopper(i))
			}
		}
		p.Complete = len(p.Stoppers) == 0
	}
	if distA[b] < 0 {
		collect(func(int) bool { return true })
		return p, nil
	}
	distB := bfs([]int{at(b, stateLeaf), at(b, stateCopy), at(b, stateFull)}, func(v int, q uint8, visit func(int)) {
		for _, e := range ix.in[v] {
			for p := stateLeaf; p <= stateFull; p++ {
				if followsFileBytes(false, p, e.kind) && grantedState(false, e, p, target) == q {
					visit(at(e.from, p))
				}
			}
		}
	})
	d := distA[b]
	cur, q := a, stateFull
	for left := d; left > 0; left-- {
		for _, e := range ix.out[cur] { // sorted by (to, kind, line)
			if !followsFileBytes(false, q, e.kind) {
				continue
			}
			if next := grantedState(false, e, q, target); distB[at(e.to, next)] == left-1 {
				p.Arcs = append(p.Arcs, ix.arc(e))
				cur, q = e.to, next
				break
			}
		}
	}
	p.Found = true
	collect(func(i int) bool { return distA[i] < d || i == b })
	return p, nil
}
