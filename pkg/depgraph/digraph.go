package depgraph

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sort"
)

// This file holds the VIEW graph model: Digraph and Arc. It is distinct from
// the UNIT graph (Graph, Edge, Unit) in types.go. The unit graph describes
// buildable units and their declared dependencies for keying and rebuild
// planning. A view graph is an arbitrary directed graph over opaque node IDs
// (files, directories, symbols), with arcs labelled by kind and line, built
// for closure, cycle and path questions that must say what they could not see.

// StopNotRead is the stop code of a node whose arcs were never read. A node
// referenced by an arc or seed but absent from Digraph.Nodes carries it
// implicitly.
const StopNotRead = "not-read"

// Arc is one directed edge of a view graph. Line 0 means no position.
type Arc struct {
	From string `json:"from"`
	To   string `json:"to"`
	Kind string `json:"kind"`
	Line int    `json:"line"`
}

// Stop says why a node's outgoing arcs may be missing from the graph.
//
// By default the hidden arcs may point at a node of the tree (a file,
// directory or symbol the view could contain), so the zero value is the sound
// one. Outward says the hidden arcs cannot (for example an import of an
// external package nobody pinned). Forward walks stop on every stop. Reverse
// reasoning (what depends on the seeds, which cycles exist) stops only on the
// stops that are not Outward, because an arc to a non-tree node can neither
// enter a dependent set nor close a cycle.
type Stop struct {
	Code    string `json:"code"`
	Line    int    `json:"line"`
	Outward bool   `json:"outward,omitempty"`
}

// Node is a view graph vertex. Its arcs were read completely if and only if
// len(Stops) == 0.
type Node struct {
	ID    string `json:"id"`
	Stops []Stop `json:"stops,omitempty"`
}

// Digraph is a view graph. An arc endpoint absent from Nodes is an unread
// node: its arcs are unknown, as if it carried StopNotRead. IDs are opaque
// and must be injective: the caller owns that.
type Digraph struct {
	Nodes []Node `json:"nodes"`
	Arcs  []Arc  `json:"arcs"`
}

// ixArc is an arc over node indexes.
type ixArc struct {
	from, to int
	kind     string
	line     int
}

// index is the validated, sorted form of a Digraph. Node indexes follow ID
// order, so integer order equals string order everywhere.
type index struct {
	ids      []string
	pos      map[string]int
	stops    [][]Stop // normalized; unread nodes hold one StopNotRead
	hasStops []bool
	inward   [][]Stop  // the subset that is not Outward of stops
	out, in  [][]ixArc // kind-filtered, sorted by (to, kind, line) / (from, kind, line)
}

func validateKinds(kinds []string) (map[string]bool, error) {
	if len(kinds) == 0 {
		return nil, nil
	}
	set := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		if k == "" {
			return nil, errors.New("depgraph: empty kind")
		}
		set[k] = true
	}
	return set, nil
}

func normStops(in []Stop) []Stop {
	if len(in) == 0 {
		return nil
	}
	out := append([]Stop(nil), in...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Code != out[j].Code {
			return out[i].Code < out[j].Code
		}
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Outward && !out[j].Outward
	})
	w := 1
	for i := 1; i < len(out); i++ {
		if out[i] != out[w-1] {
			out[w] = out[i]
			w++
		}
	}
	return out[:w]
}

// buildIndex validates g and builds the index. extra IDs (seeds, endpoints)
// join the universe. Arcs are filtered by kinds (nil or empty = all).
func buildIndex(g Digraph, extra []string, kinds map[string]bool) (*index, error) {
	declared := make(map[string][]Stop, len(g.Nodes))
	for _, n := range g.Nodes {
		if n.ID == "" {
			return nil, errors.New("depgraph: empty node ID")
		}
		if _, dup := declared[n.ID]; dup {
			return nil, fmt.Errorf("depgraph: duplicate node ID %q", n.ID)
		}
		declared[n.ID] = n.Stops
	}
	universe := make(map[string]struct{}, len(declared)+len(extra))
	for id := range declared {
		universe[id] = struct{}{}
	}
	for _, id := range extra {
		if id == "" {
			return nil, errors.New("depgraph: empty node ID")
		}
		universe[id] = struct{}{}
	}
	for _, a := range g.Arcs {
		if a.From == "" || a.To == "" {
			return nil, errors.New("depgraph: arc with empty endpoint")
		}
		universe[a.From] = struct{}{}
		universe[a.To] = struct{}{}
	}
	ix := &index{pos: make(map[string]int, len(universe))}
	for id := range universe {
		ix.ids = append(ix.ids, id)
	}
	slices.Sort(ix.ids)
	n := len(ix.ids)
	ix.stops = make([][]Stop, n)
	ix.hasStops = make([]bool, n)
	ix.inward = make([][]Stop, n)
	for i, id := range ix.ids {
		ix.pos[id] = i
		if st, ok := declared[id]; ok {
			ix.stops[i] = normStops(st)
		} else {
			ix.stops[i] = []Stop{{Code: StopNotRead}}
		}
		ix.hasStops[i] = len(ix.stops[i]) > 0
		for _, st := range ix.stops[i] {
			if !st.Outward {
				ix.inward[i] = append(ix.inward[i], st)
			}
		}
	}
	arcs := make([]ixArc, 0, len(g.Arcs))
	for _, a := range g.Arcs {
		if kinds != nil && !kinds[a.Kind] {
			continue
		}
		arcs = append(arcs, ixArc{ix.pos[a.From], ix.pos[a.To], a.Kind, a.Line})
	}
	slices.SortFunc(arcs, arcCmp)
	w := 0
	for i, a := range arcs {
		if i > 0 && a == arcs[w-1] {
			continue
		}
		arcs[w] = a
		w++
	}
	arcs = arcs[:w]
	ix.out = make([][]ixArc, n)
	ix.in = make([][]ixArc, n)
	for _, a := range arcs { // arcs sorted by (from, to, kind, line)
		ix.out[a.from] = append(ix.out[a.from], a)
	}
	// in-lists sorted by (from, kind, line): arcs already ordered by from.
	for _, a := range arcs {
		ix.in[a.to] = append(ix.in[a.to], a)
	}
	return ix, nil
}

func arcCmp(a, b ixArc) int {
	if a.from != b.from {
		return cmp.Compare(a.from, b.from)
	}
	if a.to != b.to {
		return cmp.Compare(a.to, b.to)
	}
	if a.kind != b.kind {
		return cmp.Compare(a.kind, b.kind)
	}
	return cmp.Compare(a.line, b.line)
}

func (ix *index) arc(a ixArc) Arc {
	return Arc{From: ix.ids[a.from], To: ix.ids[a.to], Kind: a.kind, Line: a.line}
}

func (ix *index) stopper(i int) Stopper {
	return Stopper{ID: ix.ids[i], Stops: append([]Stop(nil), ix.stops[i]...)}
}

// stopperInward is a stopper listing only the stops that are not Outward, for reverse
// reasoning.
func (ix *index) stopperInward(i int) Stopper {
	return Stopper{ID: ix.ids[i], Stops: append([]Stop(nil), ix.inward[i]...)}
}

func sortedUnique(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	w := 0
	for i, s := range out {
		if i > 0 && s == out[w-1] {
			continue
		}
		out[w] = s
		w++
	}
	return out[:w]
}
