package depgraph

import (
	"errors"
	"slices"
)

// The arc kinds the walk reads: a file contains its declarations, and a build
// context copies files.
const (
	arcContains     = "contains"
	arcBuildContext = "build-context"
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
// A build context copies the bytes of its files, not the services a copied
// file declares. So a "build-context" arc into a file followed by a "contains"
// arc from that file ends at the contained node, unless that node is a seed
// (reverse) or the walk also reached the file some other way. In a reverse walk
// such a file, reached only through contains arcs from nodes that are not
// seeds, keeps its incoming build-context arcs unfollowed. Skipped arcs are
// not in Arcs.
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
// seeds. A file whose incoming build-context arcs were skipped (below) is the
// exception: a hidden arc from it could make them count, so it is a stopper.
// With Depth > 0 one more exception holds: an inside node at depth 2 or more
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
	seeds = sortedUnique(seeds)
	w, err := newClosureWalk(g, seeds, o)
	if err != nil {
		return Reach{}, 0, err
	}
	r, visits := w.walk(seeds, false)
	return r, visits, nil
}

// WalkStoppers visits the stoppers of Closure(g, []string{target}, o) for
// each distinct target, in ID order. It validates the graph and options
// before the first visit and shares a single index. The visitor may keep
// or change its slices. Provisional.
func WalkStoppers(g Digraph, targets []string, o WalkOptions, visit func(target string, stoppers []Stopper)) error {
	if visit == nil {
		return errors.New("depgraph: nil stopper visitor")
	}
	targets = sortedUnique(targets)
	if len(targets) > 0 && targets[0] == "" {
		return errors.New("depgraph: empty node ID")
	}
	// Index only the graph. Adding every absent target as an unread node
	// would make it an inward stopper for every other reverse walk.
	w, err := newClosureWalk(g, nil, o)
	if err != nil {
		return err
	}
	for _, id := range targets {
		r, _ := w.walk([]string{id}, true)
		visit(id, r.Stoppers)
	}
	return nil
}

// A closureWalk owns the validated index and reusable traversal arrays.
// Results never reference the arrays, so each visit can retain its stops.
type closureWalk struct {
	ix                   *index
	o                    WalkOptions
	depth                []int
	seed                 []bool
	state, done, pending []uint8
}

func newClosureWalk(g Digraph, extra []string, o WalkOptions) (*closureWalk, error) {
	if o.Depth < 0 {
		return nil, errors.New("depgraph: negative depth")
	}
	kinds, err := validateKinds(o.Kinds)
	if err != nil {
		return nil, err
	}
	ix, err := buildIndex(g, extra, kinds)
	if err != nil {
		return nil, err
	}
	n := len(ix.ids)
	return &closureWalk{
		ix: ix, o: o, depth: make([]int, n), seed: make([]bool, n),
		state: make([]uint8, n), done: make([]uint8, n), pending: make([]uint8, n),
	}, nil
}

// walk applies the same traversal and stopper rules to both projections.
// The batch needs neither the reached nodes nor sorted witness arcs.
func (w *closureWalk) walk(seeds []string, stopsOnly bool) (Reach, int) {
	ix, o := w.ix, w.o
	r := Reach{Nodes: []Reached{}, Arcs: []Arc{}, Stoppers: []Stopper{}}
	visits := 0
	n := len(ix.ids)
	depth, seed := w.depth, w.seed
	// state is how much of a node the walk may cross, done the state it was
	// last expanded in, pending the state it takes at the next level.
	state, done, pending := w.state, w.done, w.pending
	clear(seed)
	clear(state)
	clear(done)
	clear(pending)
	for i := range depth {
		depth[i] = -1
	}
	var frontier []int
	for _, s := range seeds {
		i, ok := ix.pos[s]
		if !ok {
			// Only a single-target batch walk can lack its seed. It is
			// isolated. In reverse every graph node remains unreached.
			if !o.Reverse {
				r.Stoppers = append(r.Stoppers, Stopper{ID: s, Stops: []Stop{{Code: StopNotRead}}})
			}
			continue
		}
		depth[i], state[i], seed[i] = 0, stateFull, true
		frontier = append(frontier, i)
	}
	neighbor := func(a ixArc) int { return a.to }
	adj := ix.out
	if o.Reverse {
		neighbor = func(a ixArc) int { return a.from }
		adj = ix.in
	}
	// opens says an unreached node lies behind an arc that state q of v follows
	// and the present one does not.
	opens := func(v int, q uint8) bool {
		for _, a := range adj[v] {
			if followsFileBytes(o.Reverse, q, a.kind) && !followsFileBytes(o.Reverse, state[v], a.kind) && depth[neighbor(a)] < 0 {
				return true
			}
		}
		return !o.Reverse && ix.hasStops[v] && state[v] == stateLeaf && q > stateLeaf
	}
	cut := false
	var followed []ixArc
	for level := 0; len(frontier) > 0; level++ {
		var next []int
		for _, u := range frontier {
			was, now := done[u], state[u]
			done[u] = now
			atBound := o.Depth > 0 && level == o.Depth
			// In a forward walk a stop on a node at the bound may also hide
			// arcs beyond it.
			if atBound && !o.Reverse && ix.hasStops[u] && now > stateLeaf {
				cut = true
			}
			for _, a := range adj[u] {
				if !followsFileBytes(o.Reverse, now, a.kind) {
					continue
				}
				v := neighbor(a)
				grant := grantedState(o.Reverse, a, now, seed)
				first := !followsFileBytes(o.Reverse, was, a.kind)
				if !first && grant == grantedState(o.Reverse, a, was, seed) {
					continue
				}
				visits++
				if atBound {
					// Every node at depth <= Depth is labelled by now, so an arc
					// to an unlabelled node is a real cut.
					if depth[v] < 0 || grant > state[v] && opens(v, grant) {
						cut = true
					}
					continue
				}
				if first && !stopsOnly {
					followed = append(followed, a)
				}
				if grant > max(state[v], pending[v]) {
					if pending[v] == 0 {
						next = append(next, v)
					}
					pending[v] = grant
				}
				if depth[v] < 0 {
					depth[v] = level + 1
				}
			}
		}
		for _, v := range next {
			state[v], pending[v] = pending[v], 0
		}
		frontier = next
	}
	if !stopsOnly {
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
			// A hidden arc from a file whose build-context arcs were skipped
			// could make its bytes affected.
			skipped := state[i] == stateCopy && slices.ContainsFunc(ix.in[i], func(a ixArc) bool {
				return !followsFileBytes(true, stateCopy, a.kind)
			})
			if inside && !skipped && !(o.Depth > 0 && depth[i] >= 2 && pull[i] > 0) {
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
	return r, visits
}

// The states of a reached node, weakest first. A forward walk uses all three:
// a leaf is a node a copied file declares, and a copy is a file reached by a
// build-context arc. A reverse walk uses stateCopy for a file reached only
// through what it declares.
const (
	stateLeaf uint8 = iota + 1
	stateCopy
	stateFull
)

// followsFileBytes says whether a walk crosses an arc of this kind from a node
// in this state. State 0 is unreached and crosses nothing. A forward leaf is a
// declaration inside copied bytes, so nothing follows it. A reverse walk does
// not take the build-context arcs into a file whose own bytes are not affected.
func followsFileBytes(reverse bool, state uint8, kind string) bool {
	if reverse {
		return state == stateFull || state == stateCopy && kind != arcBuildContext
	}
	return state > stateLeaf
}

// grantedState is the state an arc gives the node it leads to, crossed from a
// node in state from.
func grantedState(reverse bool, a ixArc, from uint8, seed []bool) uint8 {
	switch {
	case reverse && a.kind == arcContains && !seed[a.to]:
		return stateCopy
	case !reverse && a.kind == arcBuildContext:
		return stateCopy
	case !reverse && a.kind == arcContains && from == stateCopy && !seed[a.to]:
		return stateLeaf
	}
	return stateFull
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
