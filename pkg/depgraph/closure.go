package depgraph

import (
	"errors"
	"slices"
)

// WalkOptions configures Closure. Depth 0 is unbounded. Empty Kinds follows
// every arc kind.
type WalkOptions struct {
	Reverse bool     `json:"reverse"`
	Depth   int      `json:"depth"`
	Kinds   []string `json:"kinds,omitempty"`
}

// Reached is a node in a closure and its distance from the nearest seed.
type Reached struct {
	ID    string `json:"id"`
	Depth int    `json:"depth"`
}

// Stopper is a node whose missing arcs could change a closure's answer.
type Stopper struct {
	ID    string `json:"id"`
	Stops []Stop `json:"stops"`
}

// Reach is a closure answer. Nodes are sorted by ID, Arcs by (From, To,
// Kind, Line), Stoppers by ID. The node set is a lower bound unless Complete.
type Reach struct {
	Nodes    []Reached `json:"nodes"`
	Arcs     []Arc     `json:"arcs"`
	Complete bool      `json:"complete"`
	DepthCut bool      `json:"depth_cut"`
	Stoppers []Stopper `json:"stoppers"`
}

// Closure walks g from seeds, breadth first, and says whether the answer is
// complete.
//
// Forward: Nodes are the seeds and everything reachable along arcs. Stoppers
// are reached nodes that have stops (an unread node, absent from g.Nodes, has
// the implicit stop StopNotRead). A reached node at depth Depth is a stopper
// like any other (LU-D3): it is part of the answer, and what it hides may be
// something the caller wants to know. The distance and the arcs stay. DepthCut
// says there may be more beyond Depth: some node at depth Depth has an arc to
// an unreached node, or (forward) has stops.
//
// Stops are not per kind. A stop on a node applies whatever Kinds selects, and
// Kinds filters every arc kind alike, "contains" included: a caller that wants
// containment arcs always followed must add that kind itself, and a caller
// that wants kind-specific stops builds one Digraph per kind selection.
//
// Reverse: Nodes are the seeds and everything that reaches them. Stoppers are
// every node OUTSIDE the reached set that has a stop that is not Outward, plus every unread
// node (an arc endpoint absent from g.Nodes, implicitly not Outward) outside the
// set. An undiscovered arc from any such node could point into the set, so it
// could be a dependent. Outward stops cannot name a tree node, so
// they never stop a reverse walk, and a reverse stopper lists only its stops
// that are not Outward.
// Stops on nodes INSIDE the reached set do not matter in an unbounded reverse
// walk: their unknown arcs are their own dependencies, not dependents of the
// seeds. With Depth > 0 one exception holds: an inside node at depth 2 or more
// with a stop that is not Outward is a stopper when some unreached node
// reaches it in at most Depth-1 arcs, because a hidden arc from it to a seed
// would put that node inside the bound.
//
// Complete means no stoppers. Seeds absent from g are reached unread nodes.
// An empty seed set has no dependents or dependencies: it is always Complete.
// Result slices are never nil, so JSON carries [] not null.
// Errors: empty ID, duplicate node ID, negative Depth, empty kind.
func Closure(g Digraph, seeds []string, o WalkOptions) (Reach, error) {
	r, _, err := closure(g, seeds, o)
	return r, err
}

// closure is Closure that also counts the arcs it examined, for the linear
// bound control.
func closure(g Digraph, seeds []string, o WalkOptions) (Reach, int, error) {
	if o.Depth < 0 {
		return Reach{}, 0, errors.New("depgraph: negative depth")
	}
	kinds, err := validateKinds(o.Kinds)
	if err != nil {
		return Reach{}, 0, err
	}
	seeds = sortedUnique(seeds)
	ix, err := buildIndex(g, seeds, kinds)
	if err != nil {
		return Reach{}, 0, err
	}
	visits := 0
	n := len(ix.ids)
	depth := make([]int, n)
	for i := range depth {
		depth[i] = -1
	}
	var frontier []int
	for _, s := range seeds {
		i := ix.pos[s]
		depth[i] = 0
		frontier = append(frontier, i)
	}
	neighbor := func(a ixArc) int { return a.to }
	adj := ix.out
	if o.Reverse {
		neighbor = func(a ixArc) int { return a.from }
		adj = ix.in
	}
	cut := false
	var followed []ixArc
	for level := 0; len(frontier) > 0; level++ {
		var next []int
		for _, u := range frontier {
			if o.Depth > 0 && level == o.Depth {
				// Every node at depth <= Depth is labelled by now, so an arc
				// to an unlabelled node is a real cut. In a forward walk a
				// stop on the node may also hide arcs beyond the bound.
				if !o.Reverse && ix.hasStops[u] {
					cut = true
				}
				for _, a := range adj[u] {
					visits++
					if depth[neighbor(a)] < 0 {
						cut = true
					}
				}
				continue
			}
			for _, a := range adj[u] {
				visits++
				followed = append(followed, a)
				v := neighbor(a)
				if depth[v] < 0 {
					depth[v] = level + 1
					next = append(next, v)
				}
			}
		}
		frontier = next
	}
	r := Reach{Nodes: []Reached{}, Arcs: []Arc{}, Stoppers: []Stopper{}}
	r.DepthCut = cut
	for i := 0; i < n; i++ {
		if depth[i] >= 0 {
			r.Nodes = append(r.Nodes, Reached{ID: ix.ids[i], Depth: depth[i]})
		}
	}
	slices.SortFunc(followed, arcCmp)
	for _, a := range followed {
		r.Arcs = append(r.Arcs, ix.arc(a))
	}
	// pull[i] is the shortest selected-arc distance from an unreached node to
	// i, computed once for the whole walk and only up to Depth-1 (-1 beyond).
	var pull []int
	if o.Reverse && o.Depth > 1 && len(seeds) > 0 {
		pull = ix.distanceFromUnreached(depth, o.Depth-1, &visits)
	}
	for i := 0; i < n && len(seeds) > 0; i++ { // no seeds: nothing to depend on anything
		inside := depth[i] >= 0
		if o.Reverse {
			if len(ix.inward[i]) == 0 {
				continue
			}
			if inside && !(o.Depth > 0 && depth[i] >= 2 && pull[i] > 0) {
				continue
			}
			r.Stoppers = append(r.Stoppers, ix.stopperInward(i))
			continue
		} else {
			if !ix.hasStops[i] {
				continue
			}
			if !inside {
				continue
			}
		}
		r.Stoppers = append(r.Stoppers, ix.stopper(i))
	}
	r.Complete = len(r.Stoppers) == 0
	return r, visits, nil
}

// distanceFromUnreached returns, for every node, the length of the shortest
// path along selected arcs from some node outside the bounded set (depth -1)
// to it, when that length is between 1 and steps, and -1 otherwise (0 for an
// unreached node itself). An inside node i with a positive distance is one an
// unreached node reaches in at most steps arcs, so a hidden arc from i to a
// seed would bring that node inside the depth bound (F59-R2). One forward
// multi-source breadth-first pass, bounded at steps, examines each arc at most
// once, where a walk per stopper repeated it for every stopper (FIX 3).
func (ix *index) distanceFromUnreached(depth []int, steps int, visits *int) []int {
	dist := make([]int, len(ix.ids))
	var frontier []int
	for i := range dist {
		dist[i] = -1
		if depth[i] < 0 {
			dist[i] = 0
			frontier = append(frontier, i)
		}
	}
	for level := 0; level < steps && len(frontier) > 0; level++ {
		var next []int
		for _, u := range frontier {
			for _, a := range ix.out[u] {
				*visits++
				if dist[a.to] < 0 {
					dist[a.to] = level + 1
					next = append(next, a.to)
				}
			}
		}
		frontier = next
	}
	return dist
}
