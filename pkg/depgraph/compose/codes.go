package compose

import (
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
)

// Stop classes. A stop says a node's outgoing arcs may be missing. The class
// says where those missing arcs may point.
//
//   - may: a missing arc may name a file, directory or symbol of the tree. A
//     reverse walk (what depends on the seeds) and a cycle search must stop on
//     it, because such an arc could enter the answer.
//   - cannot: a missing arc cannot name a tree node. A reverse walk and a cycle
//     search ignore it, unless scalarHeldInward holds its code. A forward walk
//     still stops on it (LU-D3): the closure read through that node is no
//     longer the whole closure.
//
// A code with no clear argument is classed may. external-unpinned is may, not
// cannot, until every emitter proves the package absent from the tree (see the
// reason in the table).
//
// Two readings of one table (F28-R3, F33-R2, F40-R4). The class gives
// tree_complete and each stopper's class: an answer is tree_complete when
// every stop of every stopper has a code classed cannot, save addDeps's tree
// reading of a dependency read (K401, Graph.stopperClass). The scalar
// answers (complete, the stoppers and each stop's inward flag) read the
// direction stopInward gives, which is the class except for scalarHeldInward,
// so they keep the meaning they had before the class of outside-tree was
// decided.
const (
	classMay    = "may"
	classCannot = "cannot"
)

type stopCodeClass struct {
	Code   string
	Class  string
	Reason string
}

// View-level stop codes. The adapter mints these. TestGraphStopCodeTableIsClosed
// fails if one is added here without a row below.
var graphViewStopCodes = []string{
	depgraph.StopNotRead, "directory-dependency", "link-unknown", "order-unresolved", "order-unmodelled",
	"capability-unmeasured", "capability-partial",
}

// graphStopCodes classes every deps.UnknownCode and every view-level stop code,
// once, with the argument for the class. TestGraphStopCodeTableIsClosed reads
// the UnknownCode constants from pkg/lang/deps/types.go, so a new unknown code
// fails the test until it has a row.
var graphStopCodes = []stopCodeClass{
	{"dynamic-import", classMay, "the specifier is computed at run time and may name any tree file"},
	{"computed-path", classMay, "the path is computed and may name any tree file"},
	{"unresolved-alias", classMay, "an alias or module name the reader could not map may be a tree file"},
	{"missing-config", classMay, "a missing configuration file hides how names map to tree files"},
	{"unbounded-glob", classMay, "a pattern with no bound may match tree files"},
	{"unsupported-construct", classMay, "an unread construct may name a tree file"},
	{"parse-error", classMay, "the parts of the file that failed to parse may name tree files"},
	{"unmeasured-reader", classMay, "no admitted reader reads this file, or its dependency read is incomplete with no unknown that says why and its complete_kinds misses a followed kind (LX-58, F31-R4), so a construct in it may name a tree file"},
	{"external-unpinned", classMay, "an external package spec that needs the proof that the package is absent from the tree: the TypeScript and JavaScript resolvers run that proof (LX-61, a same-tree workspace package reads as unresolved-alias), but other emitters do not all prove it yet, so the stop may be the only trace of an importer; TestGraphStopTableExternalUnpinnedWorkspaceControl pins the JavaScript refusal"},
	{"outside-tree", classCannot, "the reader proved that no tracked file supplies the name (LX-64's evidence contract: a proved absence of tracked source, decided by a build or a lockfile; the Python reader produces it since LX-62), so the missing arc names a node outside the tree (LX-40d)"},
	{"config-extends-unread", classMay, "a parent of the configuration was not read, so what a name of the file maps to is not known"},
	{"read-limit", classMay, "the file was not read in full, so the rest of it may name tree files"},
	{depgraph.StopNotRead, classMay, "a tree file that was skipped or never read may hold any edge"},
	{"directory-dependency", classMay, "the graph ends at a directory a dependency names and does not expand it: the directory hides the arcs to its files going forward, and going backward it may name any file under it"},
	{"link-unknown", classMay, "a link whose target the joiner could not decide may name a tree file"},
	{"order-unmodelled", classCannot, "the dialect of this symbol declares no order edge this graph models and its reader emitted no reference other than a call, resolved or not (such a reference is carried as order-unresolved instead), so the reader shows no order arc that could enter a reverse answer or close a cycle through it (a dialect with an order edge never carries this stop); a forward walk or path that reaches the symbol is not the whole answer, because what it orders is not read"},
	{"order-unresolved", classMay, "an order reference without a target in its file may name a tree symbol"},
	{"capability-unmeasured", classMay, "the capability matrix has not measured this fact for the dialect, so links or order edges may be missing"},
	{"capability-partial", classMay, "the capability matrix measured this fact only in part for the dialect, so links or order edges may be missing"},
}

var graphStopClass = func() map[string]stopCodeClass {
	m := make(map[string]stopCodeClass, len(graphStopCodes))
	for _, row := range graphStopCodes {
		m[row.Code] = row
	}
	return m
}()

// scalarHeldInward lists the codes classed cannot whose stops still count
// inward for the scalar answers. outside-tree was classed may when those
// answers were defined, and F28-R3 and F33-R2 keep them, so its cannot class
// (F40-R4) reaches tree_complete and the stopper class only: a reverse walk
// and a cycle search still stop on it. TestGraphStopScalarDirectionIsCommitOnes
// pins every code's scalar direction.
var scalarHeldInward = map[string]bool{"outside-tree": true}

// stopInward reports whether a stop with this code counts inward for the
// scalar answers (depgraph's Outward is its negation): its code is classed may
// or held inward. An unclassed code counts inward: that is the sound default.
func stopInward(code string) bool {
	return stopClassMay(code) || scalarHeldInward[code]
}

// stopClassMay reports whether the table classes a code may: a stop with it may
// hide an arc to a tree node. An unclassed code is may.
func stopClassMay(code string) bool {
	row, ok := graphStopClass[code]
	return !ok || row.Class == classMay
}

// stopperClass is a stopper's class: may when one of its stops has a code
// the table classes may, cannot otherwise. It does not read the scalar
// direction. A dependency read's tree reading overrides the stops (K401,
// F75-R2): a file addDeps refused for the tree is may whatever its stops, and
// a stop only explained reads added (their unmeasured-reader stop, line 0)
// does not count (K471: keyed by stop, so another add of it counts). A
// Graph with no dependency read is the table alone.
func (b *Graph) stopperClass(s depgraph.Stopper) string {
	if b.treeRefused[s.ID] {
		return classMay
	}
	if slices.ContainsFunc(s.Stops, func(st depgraph.Stop) bool {
		return stopClassMay(st.Code) && !b.treeExplained[stopKey(s.ID, st.Code, st.Line)]
	}) {
		return classMay
	}
	return classCannot
}

// TreeComplete reports whether every stopper is classed cannot: the arcs the
// readers could not see name no node of the tree.
func (b *Graph) TreeComplete(ss []depgraph.Stopper) bool {
	return !slices.ContainsFunc(ss, func(s depgraph.Stopper) bool { return b.stopperClass(s) == classMay })
}
