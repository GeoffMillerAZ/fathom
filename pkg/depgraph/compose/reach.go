package compose

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// The answers of FindReachWitness.
const (
	ReachYes     = "yes"
	ReachNo      = "no"
	ReachUnknown = "unknown"
)

// ReachWitness says whether one node reaches another along the followed kinds.
// Provisional.
type ReachWitness struct {
	Answer string `json:"answer"`
	// Witness is the shortest path in the arcs read, for the answer yes.
	Witness []ArcOut `json:"witness"`
	// Stoppers are what keeps the answer unknown from being no.
	Stoppers []StopperOut `json:"stoppers"`
}

// coverageKey names the coverage record of one file node and one deps kind.
type coverageKey struct{ id, family string }

// FindReachWitness answers whether from reaches to. Both are node ids, as
// SeedTarget gives them.
//
// The answer is yes when the arcs read hold a path. It is no only when nothing
// outside the set that reaches the target may hide an arc into it: every file
// there has a vouched coverage record for each followed kind, and no node there
// has a stop classed may. Otherwise it is unknown and Stoppers lists those
// nodes. An unread endpoint, or a package endpoint whose files are not proven,
// is a stopper too.
//
// The links and order kinds have no coverage record, and a multi-root graph has
// none, so neither answers no. Provisional.
func FindReachWitness(b *Graph, from, to string) (ReachWitness, error) {
	out := ReachWitness{Answer: ReachYes, Witness: []ArcOut{}, Stoppers: []StopperOut{}}
	p, err := depgraph.ShortestPath(b.g, from, to, nil)
	if err != nil {
		return ReachWitness{}, err
	}
	if p.Found {
		out.Witness = b.ArcsOut(p.Arcs)
		return out, nil
	}
	reach, err := depgraph.Closure(b.g, []string{to}, depgraph.WalkOptions{Reverse: true})
	if err != nil {
		return ReachWitness{}, err
	}
	inside := make(map[string]bool, len(reach.Nodes))
	for _, n := range reach.Nodes {
		inside[n.ID] = true
	}
	// An arc endpoint that was never read is a closure stopper and not a node.
	outside := map[string]depgraph.Stopper{}
	for _, n := range b.g.Nodes {
		if !inside[n.ID] {
			outside[n.ID] = depgraph.Stopper{ID: n.ID}
		}
	}
	for _, s := range reach.Stoppers {
		outside[s.ID] = s
	}
	for _, id := range []string{from, to} {
		if _, ok := b.nodes[id]; !ok {
			outside[id] = depgraph.Stopper{ID: id, Stops: []depgraph.Stop{{Code: depgraph.StopNotRead}}}
		} else if inside[id] && (b.Unread(id) || b.info[id].Kind == "directory") {
			outside[id] = depgraph.Stopper{ID: id, Stops: b.nodes[id]}
		}
	}
	for id, s := range outside {
		gap := ""
		if !inside[id] {
			gap = b.coverageGap(id)
		}
		if gap == "" && b.stopperClass(s) != classMay {
			continue
		}
		o := b.StoppersOut([]depgraph.Stopper{s})[0]
		o.Class = classMay
		at := slices.IndexFunc(o.Stops, func(st StopOut) bool { return st.Code == string(coverage.CodeUnmeasuredReader) && st.Line == 0 })
		switch {
		case gap == "":
		case at >= 0:
			o.Stops[at].Reason = cmp.Or(o.Stops[at].Reason, gap)
		default:
			o.Stops = append(o.Stops, StopOut{Code: string(coverage.CodeUnmeasuredReader), Reason: gap, Inward: true})
			slices.SortFunc(o.Stops, func(x, y StopOut) int { return cmp.Or(cmp.Compare(x.Code, y.Code), cmp.Compare(x.Line, y.Line)) })
		}
		out.Stoppers = append(out.Stoppers, o)
	}
	slices.SortFunc(out.Stoppers, func(x, y StopperOut) int { return cmp.Compare(x.ID, y.ID) })
	out.Answer = ReachNo
	if len(out.Stoppers) > 0 {
		out.Answer = ReachUnknown
	}
	return out, nil
}

// coverageGap says which followed kinds a file or symbol node is not vouched
// for, or nothing. Directories and externals state no arcs of their own.
func (b *Graph) coverageGap(id string) string {
	if kind := b.info[id].Kind; kind == "directory" || kind == "external" {
		return ""
	}
	gaps := b.unvouchedKinds(id)
	if b.roots != nil {
		gaps = append(gaps, "multi-root")
	}
	if len(gaps) == 0 {
		return ""
	}
	return "coverage is not vouched for " + strings.Join(gaps, ", ")
}

// addCoverage records a file's coverage of the followed kinds. A second read of
// the path never raises it.
func (b *Graph) addCoverage(id string, fd deps.FileDeps, follows func(deps.Kind) bool) {
	for _, r := range deps.ProjectFileCoverage(fd) {
		if !follows(deps.Kind(r.Family)) {
			continue
		}
		key := coverageKey{id, string(r.Family)}
		if old, ok := b.coverage[key]; ok {
			r = coverage.MeetCoverage(old, r)
		}
		b.coverage[key] = r
	}
}

// PackageTargets lists the directories that args name by node id (d:DIR/), for
// LoadOptions.GoPackages. Provisional.
func PackageTargets(args []string) []string {
	var dirs []string
	for _, arg := range args {
		if n, err := ParseNodeID(arg); err == nil && n.Kind == nodeDir {
			dirs = append(dirs, n.Path)
		}
	}
	return dirs
}

// SeedTarget is Seed with directory (d:DIR/) and external (x:TARGET) ids. The
// directory of a Go package stands for the package: an import names it, and its
// arcs go to its files. Provisional.
func (b *Graph) SeedTarget(arg string) (string, error) {
	if n, err := ParseNodeID(arg); err == nil && b.roots == nil {
		switch n.Kind {
		case nodeDir:
			return b.dirRef(n.Path), nil
		case nodeExternal:
			// An x: prefix is legal in a literal file name too.
			_, external := b.nodes[arg]
			literal, err := b.Seed(arg)
			if err == nil && b.files[b.info[literal].Path] {
				if external {
					return "", InputError{fmt.Errorf("%q is ambiguous: it names both a file target and an external node", arg)}
				}
				return literal, nil
			}
			if external {
				return arg, nil
			}
			if err != nil {
				return "", err
			}
			return "", InputError{fmt.Errorf("external node %q is absent from this graph", arg)}
		}
	}
	return b.Seed(arg)
}

// addPackageTargets declares each named directory that holds a file. It stops
// there until addGoPackageMembers proves the members.
func (b *Graph) addPackageTargets(tree Tree) {
	for _, dir := range tree.packages {
		if slices.ContainsFunc(tree.Inventory, func(p string) bool { return path.Dir(p) == dir }) {
			b.dirNode(dir)
		}
	}
}

// expandPackageTargets adds the members of each named Go package that no edge
// names. The importer rule of goPackageExpansionsFromView decides the others.
func expandPackageTargets(ctx context.Context, fsys fs.FS, tree Tree, kinds Kinds) {
	follows := kinds.depsKindFilter()
	for _, dir := range tree.packages {
		if slices.ContainsFunc(tree.Deps, func(f deps.FileDeps) bool {
			return slices.ContainsFunc(f.Edges, func(e deps.Edge) bool {
				return e.Resolution == deps.ResolvedDirectory && follows(e.Kind) && path.Clean(e.To) == dir
			})
		}) {
			continue
		}
		listing := deps.GoDirectoryMembers(ctx, fsys, dir)
		if ctx.Err() == nil && listing.Listed && listing.Package != "" && listing.Package != "documentation" &&
			len(listing.Conditional) == 0 && len(listing.Excluded) == 0 {
			tree.GoPackageMembers[dir] = listing.Members
		}
	}
}
