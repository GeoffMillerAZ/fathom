package compose

import (
	"cmp"
	"errors"
	"path"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// The changes of a graph delta row.
const (
	GraphAdded   = "added"
	GraphRemoved = "removed"
	// GraphUnknown is a row one graph holds and the other does not, where the
	// other tree was not read well enough to say it is not there.
	GraphUnknown = "unknown"
)

// The sides of a graph delta row.
const (
	SideOld = "old"
	SideNew = "new"
)

// GraphDelta is the difference of two graphs. Removing the rows of side old
// from the old graph and adding the rows of side new gives the new graph,
// whatever their change says. Provisional.
type GraphDelta struct {
	Nodes []NodeChange `json:"nodes"`
	Arcs  []ArcChange  `json:"arcs"`
	// Coverage holds one record of tree scope for each followed deps kind and
	// for links and order, the meet of both trees.
	Coverage []coverage.Record `json:"coverage"`
}

// NodeChange is a node only one graph holds. Side names that graph. Reasons is
// set for the change unknown and says what the other side left unread.
type NodeChange struct {
	ID      string          `json:"id"`
	Change  string          `json:"change"`
	Side    string          `json:"side"`
	Reasons []coverage.Code `json:"reasons,omitempty"`
}

// ArcChange is an arc only one graph holds. An arc is its ends, kind and
// detail. Line is its first line on Side and not part of what it is, so an arc
// that moved to another line is no change.
type ArcChange struct {
	ArcOut
	Change  string          `json:"change"`
	Side    string          `json:"side"`
	Reasons []coverage.Code `json:"reasons,omitempty"`
}

// DiffGraphs compares two graphs of one root each, built with the same options.
//
// A row reads added or removed only when the side without it proves it absent.
// A file is absent when no unread directory or entry could hold it. An arc is
// absent when one of its files is, or when the file it leaves is vouched for
// the arc's kind. The links and order kinds and symbols have no coverage
// record, so with the file still there they read unknown. An external or a
// directory node is absent only when the whole tree is vouched, because any
// file could name it. A folder its own side could not read is always unknown.
// A rename is a removal and an addition. Provisional.
func DiffGraphs(before, after *Graph) (GraphDelta, error) {
	if before.roots != nil || after.roots != nil {
		return GraphDelta{}, InputError{errors.New("a graph delta takes graphs of one root each")}
	}
	families := before.families()
	if !slices.Equal(families, after.families()) {
		return GraphDelta{}, InputError{errors.New("a graph delta takes two graphs of the same kinds")}
	}
	out := GraphDelta{Nodes: []NodeChange{}, Arcs: []ArcChange{}, Coverage: []coverage.Record{}}
	sides := [2]*graphSide{newGraphSide(before, families), newGraphSide(after, families)}
	for i, name := range []string{SideOld, SideNew} {
		has, other := sides[i], sides[1-i]
		decide := func(reasons []coverage.Code) (string, []coverage.Code) {
			if len(reasons) > 0 {
				slices.Sort(reasons)
				return GraphUnknown, slices.Compact(reasons)
			}
			return []string{GraphRemoved, GraphAdded}[i], nil
		}
		for id := range has.b.nodes {
			if _, ok := other.b.nodes[id]; !ok {
				info := has.b.info[id]
				gaps := other.nodeGaps(id, info)
				if info.Kind == "directory" {
					// An unread folder is a node on its own side only, so the
					// other side having none says nothing.
					gaps = append(gaps, has.unread(id)...)
				}
				change, reasons := decide(gaps)
				out.Nodes = append(out.Nodes, NodeChange{id, change, name, reasons})
			}
		}
		for key, line := range has.arcs {
			if _, ok := other.arcs[key]; !ok {
				change, reasons := decide(other.arcGaps(key, has.b.info[key.From], has.b.info[key.To]))
				key.Line = line
				out.Arcs = append(out.Arcs, ArcChange{key, change, name, reasons})
			}
		}
	}
	slices.SortFunc(out.Nodes, func(x, y NodeChange) int { return cmp.Compare(x.ID, y.ID) })
	slices.SortFunc(out.Arcs, func(x, y ArcChange) int {
		return cmp.Or(cmp.Compare(x.From, y.From), cmp.Compare(x.To, y.To), cmp.Compare(x.Kind, y.Kind), cmp.Compare(x.Detail, y.Detail))
	})
	for i := range families {
		out.Coverage = append(out.Coverage, coverage.MeetCoverage(sides[0].tree[i], sides[1].tree[i]))
	}
	return out, nil
}

// families is what the graph follows, sorted: the deps kinds, links and order.
func (b *Graph) families() []string {
	out := b.kinds.FollowedDepsKinds()
	for _, feeder := range b.kinds.Names() {
		if feeder != "deps" {
			out = append(out, feeder)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// graphSide is one graph of a delta.
type graphSide struct {
	b *Graph
	// arcs maps an arc with no line to its first line.
	arcs map[ArcOut]int
	// detail is the least detail of the arcs between two nodes. A graph keeps
	// one detail for the arcs of one line, the least.
	detail map[depgraph.Arc]string
	tree   []coverage.Record // one for each family
}

func newGraphSide(b *Graph, families []string) *graphSide {
	s := &graphSide{b: b, arcs: map[ArcOut]int{}, detail: map[depgraph.Arc]string{}}
	for a := range b.arcs {
		key := ArcOut{From: a.From, To: a.To, Kind: a.Kind, Detail: b.details[a]}
		if line, ok := s.arcs[key]; !ok || a.Line < line {
			s.arcs[key] = a.Line
		}
		a.Line = 0
		if least, ok := s.detail[a]; !ok || key.Detail < least {
			s.detail[a] = key.Detail
		}
	}
	for _, family := range families {
		tree := coverage.Record{Scope: coverage.ScopeTree, Family: coverage.Family(family), State: coverage.Vouched}
		if family == "links" || family == "order" {
			tree.State, tree.Grounds = coverage.Unvouched, []coverage.Code{coverage.CodeUnmeasuredReader}
		}
		for id := range b.nodes {
			switch b.info[id].Kind {
			case "file":
				tree = coverage.MeetCoverage(tree, s.fileRecord(id, family))
			case "directory":
				if reasons := s.unread(id); len(reasons) > 0 {
					tree = coverage.MeetCoverage(tree, coverage.Record{Scope: coverage.ScopeTree, Family: tree.Family, Grounds: reasons})
				}
			}
		}
		s.tree = append(s.tree, coverage.MeetCoverage(tree, tree))
	}
	return s
}

// unread gives the reasons a node of the graph was not read, or nothing.
func (s *graphSide) unread(id string) []coverage.Code {
	var out []coverage.Code
	for _, stop := range s.b.nodes[id] {
		if stop.Code == depgraph.StopNotRead {
			out = append(out, coverage.Code(s.b.reason(id, stop)))
		}
	}
	return out
}

// fileRecord is the coverage of a file for one family. A file with no record
// is not vouched, and its grounds say why.
func (s *graphSide) fileRecord(id, family string) coverage.Record {
	r, ok := s.b.coverage[coverageKey{id, family}]
	if !ok {
		r = coverage.Record{Scope: coverage.ScopeFile, Family: coverage.Family(family), Grounds: s.unread(id)}
		if len(r.Grounds) == 0 {
			r.Grounds = []coverage.Code{coverage.CodeUnmeasuredReader}
		}
	}
	return r
}

// pathGaps says why a path the graph has no file for may still be in the tree:
// the reasons of the unread entries at and above it.
func (s *graphSide) pathGaps(p string) []coverage.Code {
	var out []coverage.Code
	for {
		out = append(out, s.unread(NodeID{Kind: nodeFile, Path: p}.String())...)
		out = append(out, s.unread(NodeID{Kind: nodeDir, Path: p}.String())...)
		if p == "." {
			return out
		}
		p = path.Dir(p)
	}
}

// fileGone reports that the tree has no such file.
func (s *graphSide) fileGone(p string) bool {
	_, ok := s.b.nodes[NodeID{Kind: nodeFile, Path: p}.String()]
	return !ok && len(s.pathGaps(p)) == 0
}

// nodeGaps says why a node the graph does not hold may be in the tree. Nothing
// means it is not.
func (s *graphSide) nodeGaps(id string, info graphNodeInfo) []coverage.Code {
	switch info.Kind {
	case "file":
		return s.pathGaps(info.Path)
	case "symbol":
		if s.fileGone(info.Path) {
			return nil
		}
		if gaps := s.pathGaps(info.Path); len(gaps) > 0 {
			return gaps
		}
		return []coverage.Code{coverage.CodeUnmeasuredReader}
	}
	var out []coverage.Code
	for _, tree := range s.tree {
		out = append(out, recordGaps(tree, info.Kind)...)
	}
	return out
}

// arcGaps says why an arc the graph does not hold may be in the tree. Nothing
// means it is not.
func (s *graphSide) arcGaps(arc ArcOut, from, to graphNodeInfo) []coverage.Code {
	for _, end := range []graphNodeInfo{from, to} {
		if (end.Kind == "file" || end.Kind == "symbol") && s.fileGone(end.Path) {
			return nil
		}
	}
	if from.Kind == "file" || from.Kind == "symbol" {
		if gaps := s.pathGaps(from.Path); len(gaps) > 0 {
			return gaps
		}
	}
	if arc.Kind != "deps" || from.Kind != "file" {
		return []coverage.Code{coverage.CodeUnmeasuredReader}
	}
	// A lesser detail on the same line hides this one.
	if least, ok := s.detail[depgraph.Arc{From: arc.From, To: arc.To, Kind: arc.Kind}]; ok && least < arc.Detail {
		return []coverage.Code{coverage.CodeKindNotComplete}
	}
	return recordGaps(s.fileRecord(arc.From, arc.Detail), to.Kind)
}

// recordGaps gives the grounds that may hide a target of a node kind. A ground
// that cannot hide a tree file still hides an external: the missing arc of
// outside-tree names one.
func recordGaps(r coverage.Record, target string) []coverage.Code {
	if r.State == coverage.Vouched && (target != "external" || len(r.Grounds) == 0) {
		return nil
	}
	if len(r.Grounds) == 0 {
		return []coverage.Code{coverage.CodeIncomplete}
	}
	return slices.Clone(r.Grounds)
}
