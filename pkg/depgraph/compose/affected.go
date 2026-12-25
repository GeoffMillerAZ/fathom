package compose

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// AffectedFile is one file a change may reach. Role is the role
// view.ClassifyFiles gave it, view.RoleTest for a test file. An empty Role has
// its reason in RoleUnknown. Provisional.
type AffectedFile struct {
	Path        string `json:"path"`
	Role        string `json:"role"`
	RoleUnknown string `json:"role_unknown"`
	// Reached is set on a widened file that a chain of read arcs, image-name
	// arcs aside, joins to a changed file. False means no such arc was read, not
	// that the file cannot be reached.
	Reached bool `json:"reached,omitempty"`
}

// Affected is what a set of changed files reaches. The superset is Core and
// Widened together, and no file is in both. Lists are sorted. Provisional.
type Affected struct {
	Changed []string `json:"changed"`
	// Core is the changed files and what reaches them through files read whole.
	Core []AffectedFile `json:"core"`
	// Widened is what else reaches a changed file or a stopper.
	Widened []AffectedFile `json:"widened"`
	// Stoppers are the nodes that may hide an arc to a changed file. The stops of
	// a symbol are listed under its file.
	Stoppers []StopperOut `json:"stoppers"`
	// UnvouchedKinds are the followed kinds, or feeders, for which a file outside
	// the superset has no vouched coverage record.
	UnvouchedKinds []string `json:"unvouched_kinds"`
	// UnfollowedKinds are the deps kinds that were not followed and by which a file
	// outside the superset names a superset file or a directory above one. It is
	// every deps kind when the deps feeder was not selected, since none was read.
	UnfollowedKinds []string `json:"unfollowed_kinds"`
	// UnreadFeeders are the feeders that were not selected. No arc of theirs was
	// read, so the answer says nothing about them.
	UnreadFeeders []string `json:"unread_feeders"`
}

// ComputeAffected answers what changing the files reaches, over the arcs of b.
// Each changed entry is a path or a file's node id, as Seed takes it.
//
// Core follows an arc only when its source has no stop classed may. An
// image-name arc is a candidate and never extends Core. The superset adds every
// node with a stop classed may, and all that reaches one, so a hidden arc of a
// followed kind that carries a stop cannot leave a file out. It also adds the
// pytest files at or below the folder of each conftest.py it holds, since pytest
// loads that file for them without an import.
//
// A changed file that is not in the tree, such as a deleted one, may have left
// no trace in the files that used it. It is then a stopper, and the superset is
// every file. Provisional.
func ComputeAffected(b *Graph, changed []string, roles []view.FileRole) (Affected, error) {
	if b.roots != nil {
		return Affected{}, InputError{errors.New("affected reads one root")}
	}
	seeds := map[string]bool{}
	gone := map[string]bool{}
	for _, arg := range changed {
		id, err := b.Seed(arg)
		if err != nil {
			return Affected{}, err
		}
		if b.info[id].Kind != "file" {
			return Affected{}, InputError{fmt.Errorf("%q is not a file", arg)}
		}
		seeds[id] = true
		if _, ok := b.nodes[id]; !ok {
			gone[id] = true
		}
	}
	out := Affected{Changed: slices.AppendSeq([]string{}, maps.Keys(seeds))}
	slices.Sort(out.Changed)

	// A changed file changes its symbols, and an arc can name one of them.
	start := slices.Clone(out.Changed)
	for _, id := range out.Changed {
		for _, symbol := range b.symbolsOf[b.info[id].Path] {
			seeds[symbol] = true
			start = append(start, symbol)
		}
	}

	stops := map[string][]depgraph.Stop{}
	for _, n := range b.g.Nodes {
		stops[n.ID] = n.Stops
	}
	for _, a := range b.g.Arcs {
		for _, id := range []string{a.From, a.To} {
			if _, ok := stops[id]; !ok {
				stops[id] = []depgraph.Stop{{Code: depgraph.StopNotRead}}
			}
		}
	}
	for id := range gone {
		stops[id] = []depgraph.Stop{{Code: depgraph.StopNotRead}}
	}
	may := map[string]bool{}
	var stoppers []depgraph.Stopper
	wide := slices.Clone(start)
	for _, id := range slices.Sorted(maps.Keys(stops)) {
		s := depgraph.Stopper{ID: id, Stops: stops[id]}
		may[id] = b.stopperClass(s) == classMay
		if len(gone) > 0 || may[id] {
			wide = append(wide, id)
		}
		// What a changed file hides is its own dependencies.
		if !may[id] || seeds[id] && !gone[id] {
			continue
		}
		stoppers = append(stoppers, s)
	}
	out.Stoppers = b.fileStoppers(stoppers)

	exact := depgraph.Digraph{Nodes: b.g.Nodes}
	for _, a := range b.g.Arcs {
		if !may[a.From] && a.Kind != arcImageName {
			exact.Arcs = append(exact.Arcs, a)
		}
	}
	core, err := b.reachingFiles(exact, start)
	if err != nil {
		return Affected{}, err
	}
	superset, err := b.reachingFiles(b.g, wide)
	if err != nil {
		return Affected{}, err
	}

	b.addConftestTests(superset, roles)

	reached, err := b.markReached(start, gone)
	if err != nil {
		return Affected{}, err
	}

	byPath := make(map[string]view.FileRole, len(roles))
	for _, r := range roles {
		byPath[r.Path] = r
	}
	out.Core, out.Widened = []AffectedFile{}, []AffectedFile{}
	for _, p := range slices.Sorted(maps.Keys(superset)) {
		role, ok := byPath[p]
		file := AffectedFile{Path: p, Role: role.Role, RoleUnknown: role.Unknown}
		if !ok {
			file.RoleUnknown = "the file was not classified"
		}
		if core[p] {
			out.Core = append(out.Core, file)
		} else {
			file.Reached = reached[p]
			out.Widened = append(out.Widened, file)
		}
	}

	unvouched, unfollowed := map[string]bool{}, map[string]bool{}
	for p := range b.files {
		if superset[p] {
			continue
		}
		for _, kind := range b.unvouchedKinds("f:" + p) {
			unvouched[kind] = true
		}
	}
	named := map[string]bool{} // the superset files and the directories above them
	for p := range superset {
		for ; !named[p]; p = path.Dir(p) {
			named[p] = true
		}
	}
	for _, e := range b.unfollowed {
		if !superset[e.from] && named[e.to] {
			unfollowed[e.kind] = true
		}
	}
	if !b.kinds.Deps {
		for _, kind := range depsKindNames {
			unfollowed[kind] = true
		}
	}
	out.UnvouchedKinds = orEmpty(slices.Sorted(maps.Keys(unvouched)))
	out.UnfollowedKinds = orEmpty(slices.Sorted(maps.Keys(unfollowed)))
	every := Kinds{Deps: true, Links: true, Order: true, BuildContext: true, ImageName: true}
	selected := b.kinds.Names()
	out.UnreadFeeders = slices.DeleteFunc(every.Names(), func(name string) bool { return slices.Contains(selected, name) })
	slices.Sort(out.UnreadFeeders)
	return out, nil
}

// addConftestTests adds to files the pytest files that load a conftest.py of
// files. A file is one by pytest's default names or by its test role.
func (b *Graph) addConftestTests(files map[string]bool, roles []view.FileRole) {
	var folders []string
	for p := range files {
		if path.Base(p) == "conftest.py" {
			folders = append(folders, path.Dir(p))
		}
	}
	if len(folders) == 0 {
		return
	}
	tests := map[string]bool{}
	for _, r := range roles {
		tests[r.Path] = r.Role == view.RoleTest
	}
	for p := range b.files {
		name := path.Base(p)
		if !strings.HasSuffix(name, ".py") || !tests[p] && !strings.HasPrefix(name, "test_") && !strings.HasSuffix(name, "_test.py") {
			continue
		}
		if slices.ContainsFunc(folders, func(d string) bool { return d == "." || strings.HasPrefix(p, d+"/") }) {
			files[p] = true
		}
	}
}

// markReached is the files that a chain of read arcs joins to a changed file.
// An image-name arc rests on an equal name, so it is not one. A changed file
// that is not in the tree starts no chain.
func (b *Graph) markReached(start []string, gone map[string]bool) (map[string]bool, error) {
	read := depgraph.Digraph{Nodes: b.g.Nodes}
	for _, a := range b.g.Arcs {
		if a.Kind != arcImageName {
			read.Arcs = append(read.Arcs, a)
		}
	}
	return b.reachingFiles(read, slices.DeleteFunc(slices.Clone(start), func(id string) bool { return gone[id] }))
}

// unfollowedEdge is a read edge of a kind the graph does not follow.
type unfollowedEdge struct{ from, to, kind string }

// fileStoppers describes stoppers with each symbol folded into its file, so no
// symbol key is printed. The result is sorted by id.
func (b *Graph) fileStoppers(ss []depgraph.Stopper) []StopperOut {
	byID := map[string]StopperOut{}
	for _, s := range b.StoppersOut(ss) {
		at := b.readUnit(s.ID).ID
		s.Stops = append(byID[at].Stops, s.Stops...)
		s.ID = at
		byID[at] = s
	}
	out := make([]StopperOut, 0, len(byID))
	for _, id := range slices.Sorted(maps.Keys(byID)) {
		s := byID[id]
		slices.SortFunc(s.Stops, func(x, y StopOut) int {
			return cmp.Or(cmp.Compare(x.Code, y.Code), cmp.Compare(x.Line, y.Line), cmp.Compare(x.Reason, y.Reason))
		})
		s.Stops = slices.Compact(s.Stops)
		out = append(out, s)
	}
	return out
}

// reachingFiles is the paths of the files that reach a seed in g, the seeds'
// own included. A symbol counts under its file.
func (b *Graph) reachingFiles(g depgraph.Digraph, seeds []string) (map[string]bool, error) {
	reach, err := depgraph.Closure(g, seeds, depgraph.WalkOptions{Reverse: true})
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for _, n := range reach.Nodes {
		if at := b.readUnit(n.ID); at.Kind == "file" {
			files[at.Path] = true
		}
	}
	return files, nil
}

// unvouchedKinds lists the followed deps kinds a file has no vouched coverage
// record for, and the other feeders, which have no record.
func (b *Graph) unvouchedKinds(id string) []string {
	var gaps []string
	for _, kind := range b.kinds.FollowedDepsKinds() {
		if b.coverage[coverageKey{id, kind}].State != coverage.Vouched {
			gaps = append(gaps, kind)
		}
	}
	for _, feeder := range b.kinds.Names() {
		if feeder != "deps" {
			gaps = append(gaps, feeder)
		}
	}
	return gaps
}
