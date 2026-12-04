package main

import "github.com/geoffmilleraz/fathom/pkg/depgraph"

// Stop classes. A stop says a node's outgoing arcs may be missing. The class
// says where those missing arcs may point.
//
//   - may: a missing arc may name a file, directory or symbol of the tree. A
//     reverse walk (what depends on the seeds) and a cycle search must stop on
//     it, because such an arc could enter the answer.
//   - cannot: a missing arc cannot name a tree node. A reverse walk and a cycle
//     search ignore it. A forward walk still stops on it (LU-D3): the closure
//     read through that node is no longer the whole closure.
//
// A code with no clear argument is classed may. external-unpinned is may, not
// cannot, until every emitter proves the package absent from the tree (see the
// reason in the table). outside-tree is may until LX-40d decides its class.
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
	{"outside-tree", classMay, "class decided in LX-40d under its proof contract (F40, F45): the reader proved no tracked file supplies the name (the Python reader produces it since LX-62); until LX-40d decides it, it stays a stopper both ways"},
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

// stopInward reports whether a stop with this code may hide an arc to a tree
// node. An unclassed code does: that is the sound default.
func stopInward(code string) bool {
	row, ok := graphStopClass[code]
	return !ok || row.Class == classMay
}
