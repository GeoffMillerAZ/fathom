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
	bfs := func(start int, adj [][]ixArc, next func(ixArc) int) []int {
		d := make([]int, n)
		for i := range d {
			d[i] = -1
		}
		d[start] = 0
		q := []int{start}
		for len(q) > 0 {
			u := q[0]
			q = q[1:]
			for _, e := range adj[u] {
				v := next(e)
				if d[v] < 0 {
					d[v] = d[u] + 1
					q = append(q, v)
				}
			}
		}
		return d
	}
	distA := bfs(a, ix.out, func(e ixArc) int { return e.to })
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
	distB := bfs(b, ix.in, func(e ixArc) int { return e.from })
	d := distA[b]
	cur := a
	for cur != b {
		for _, e := range ix.out[cur] { // sorted by (to, kind, line)
			if distB[e.to] == distB[cur]-1 {
				p.Arcs = append(p.Arcs, ix.arc(e))
				cur = e.to
				break
			}
		}
	}
	p.Found = true
	collect(func(i int) bool { return distA[i] < d || i == b })
	return p, nil
}
