// Package compose is provisional: it composes the dependency feeders of a tree
// (dependency edges, joined links, declared order references) into the view
// graph of pkg/depgraph, and rolls file edges up to unit edges. It imports
// pkg/lang/view, so view never imports compose.
package compose

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// Kinds selects the feeders: deps (file dependency edges), links
// (joined cross-file links, projected to files) and order (declared order
// references between symbols, such as GitHub Actions needs).
//
// DepsKinds narrows the deps feeder to the listed deps.Kind wire values. Nil
// follows the load arcs (defaultDepsKinds), which is what the verbs do without
// -deps-kinds (F33-R3). Every kind is the explicit list depsKindNames.
type Kinds struct {
	Deps, Links, Order bool
	// BuildContext and ImageName are opt-in and experimental: they add the arcs
	// of AddBuildArcs.
	BuildContext, ImageName bool
	DepsKinds               []string
}

// depsKindNames is the closed set of deps.Kind wire values, sorted. A test
// compares it with the constants in pkg/lang/deps/types.go.
var depsKindNames = []string{"build-input", "config-ref", "embed", "exec", "import", "include"}

// DepsKindNames is the closed set of deps.Kind wire values, sorted.
func DepsKindNames() []string { return slices.Clone(depsKindNames) }

// defaultDepsKinds is the load arcs the verbs follow without -deps-kinds,
// sorted. config-ref, include and exec are opt-in.
var defaultDepsKinds = []string{"build-input", "embed", "import"}

// FollowedDepsKinds is the deps kinds the graph follows, sorted: none when deps
// is not selected, the load arcs when no filter was given.
func (k Kinds) FollowedDepsKinds() []string {
	switch {
	case !k.Deps:
		return []string{}
	case k.DepsKinds == nil:
		return slices.Clone(defaultDepsKinds)
	}
	return slices.Clone(k.DepsKinds)
}

// depsKindFilter reports whether a deps kind is followed. The followed set is
// computed once per filter, not per arc.
func (k Kinds) depsKindFilter() func(deps.Kind) bool {
	followed := k.FollowedDepsKinds()
	return func(kind deps.Kind) bool { return slices.Contains(followed, string(kind)) }
}

func (k Kinds) readsSources() bool { return k.Links || k.Order || k.BuildContext || k.ImageName }

// Names lists the selected feeders.
func (k Kinds) Names() []string {
	var out []string
	if k.Deps {
		out = append(out, "deps")
	}
	if k.Links {
		out = append(out, "links")
	}
	if k.Order {
		out = append(out, "order")
	}
	if k.BuildContext {
		out = append(out, "build-context")
	}
	if k.ImageName {
		out = append(out, "image-name")
	}
	return out
}

// orderEdges is the closed table of declared order references: dialect to
// the Reference edge that orders its symbols. It stays private to this
// command (no change to the pkg/lang/view API).
var orderEdges = map[string]string{
	"github-actions": "needs",
	"gitlab-ci":      "needs",
	"docker-compose": "depends_on",
	"arm-templates":  "depends_on",
	"taskfile":       "deps",
}

// Capability facts that gate a kind (LU-D8): links edges rest on the links
// fact, order edges on the unresolved fact, because an order reference with
// no target is disclosed only by a dialect whose unresolved fact is measured.
const (
	capFactLinks = "links"
	capFactOrder = "unresolved"
)

// Tree is what one tree read produced.
type Tree struct {
	configuredGo     *configuredGoFiles
	packages         []string            // LoadOptions.GoPackages
	Inventory        []string            // regular files, sorted
	GoPackageMembers map[string][]string // package directory to its proven members
	Deps             []deps.FileDeps     // when deps is selected
	Results          []view.FileResult   // when a kind reads sources
	Builds           []Build             // when build-context is selected
	Skipped          []view.TreeSkip
	FilesRead        int
	// goTaggedMembers is nil without AnyGoBuild.
	goTaggedMembers map[string]bool
	// goPartialMembers holds union paths that retain the directory stop.
	goPartialMembers map[string][]string
	// implied lists the Compose dependencies no depends_on entry writes.
	implied map[string][]impliedDep
	// taskfiles is what OrderClosure needs of each Taskfile.
	taskfiles map[string]taskfileRead
}

type graphNodeInfo struct {
	Kind, Path, Key, Name, Root string
}

// Graph accumulates a Digraph and the facts the engine does not carry:
// node descriptions, arc details and stop reasons.
type Graph struct {
	// results, implied and taskfiles are the order reading OrderClosure asks again.
	results   []view.FileResult
	implied   map[string][]impliedDep
	taskfiles map[string]taskfileRead
	// skippedFolders are the folders the tree read did not walk.
	skippedFolders map[string]bool
	g              depgraph.Digraph
	nodes          map[string][]depgraph.Stop
	arcs           map[depgraph.Arc]bool
	info           map[string]graphNodeInfo
	details        map[depgraph.Arc]string
	// builds holds, for each arc some edge marked BuildTagged, true, and false
	// once an edge that every build has draws the same arc.
	builds  map[depgraph.Arc]bool
	pins    map[depgraph.Arc]string // arcs that join two roots
	reasons map[string]string
	trusted []string
	files   map[string]bool
	// symbolsOf lists the symbol nodes of each file, symbolCap the order
	// capability stop a file's symbols inherit.
	symbolsOf map[string][]string
	symbolCap map[string]capStop
	// kinds is the selection this graph was built from. symbolKeys
	// describes the files read for order, so a symbol seed can be checked.
	kinds      Kinds
	symbolKeys map[string]map[string]int
	// wholeKeys marks the files whose symbols were all read, so a key that is
	// not among them is absent.
	wholeKeys map[string]bool
	// declared lists each file's symbols by key with their node IDs, and
	// spellings maps a file's KEY~DISAMBIGUATOR seed spellings to node IDs.
	declared  map[string]map[string][]declaredSymbol
	spellings map[string]map[string]string
	// unmodelled maps a file to the dialect of its symbols when that dialect
	// has no order model. Its symbols are nodes like any other, contained by
	// the file, and carry the order-unmodelled stop (class cannot).
	unmodelled map[string]string
	// unmodelledRef marks an unmodelled file whose reader emitted a reference
	// that is not a call, resolved or not: that reference may order symbols,
	// so its symbols carry order-unresolved (class may) instead.
	// roots holds the graphs a multi-root graph was stitched from, by name.
	roots         map[string]*Graph
	unmodelledRef map[string]bool
	// treeRefused and treeExplained are the tree reading of a dependency read
	// where it parts from the scalar stops (K401, F75-R2; see addDeps): a
	// refused file's stopper is classed may whatever its stops. treeExplained
	// is keyed by stop (stopKey), not by file (K471): it holds true while every
	// add of that stop was the unmeasured-reader stop addDeps adds for an
	// explained read, and such a stop does not count toward the class. Any
	// other add of the same stop (depgraph merges equal stops), such as a
	// second read of the path carrying that unknown, sets it false. Neither
	// changes a stop, so the scalar answers never see them.
	treeRefused   map[string]bool
	treeExplained map[string]bool
	// packages holds the package identity of each external node.
	packages map[string]packageSet
	// coverage holds the coverage records of the followed deps kinds.
	coverage map[coverageKey]coverage.Record
	// unfollowed holds the edges to a file or directory that addDeps left out
	// because their kind is not followed.
	unfollowed []unfollowedEdge
}

func newGraph() *Graph {
	return &Graph{
		nodes:   map[string][]depgraph.Stop{},
		arcs:    map[depgraph.Arc]bool{},
		info:    map[string]graphNodeInfo{},
		details: map[depgraph.Arc]string{},
		builds:  map[depgraph.Arc]bool{},
		pins:    map[depgraph.Arc]string{},
		reasons: map[string]string{},
		files:   map[string]bool{},

		symbolsOf: map[string][]string{},
		symbolCap: map[string]capStop{},

		symbolKeys: map[string]map[string]int{},
		wholeKeys:  map[string]bool{},
		declared:   map[string]map[string][]declaredSymbol{},
		spellings:  map[string]map[string]string{},
		unmodelled: map[string]string{},

		unmodelledRef: map[string]bool{},

		treeRefused:   map[string]bool{},
		treeExplained: map[string]bool{},
		packages:      map[string]packageSet{},
		coverage:      map[coverageKey]coverage.Record{},
	}
}

func stopKey(id, code string, line int) string {
	return id + "\x00" + code + "\x00" + strconv.Itoa(line)
}

// Node identity is a one-letter kind prefix plus the name, so a file named
// like another node's ID cannot collide with it. A symbol ID is "s:" and
// the symbol's address (lang.FormatSymbolAddress), so distinct symbols never
// share an ID and the first # of the ID is always the separator.
func (b *Graph) fileRef(p string) string {
	id := "f:" + p
	b.info[id] = graphNodeInfo{Kind: "file", Path: p, Name: path.Base(p)}
	return id
}

func (b *Graph) dirRef(dir string) string {
	dir = path.Clean(dir)
	id := "d:" + dir + "/"
	b.info[id] = graphNodeInfo{Kind: "directory", Path: dir, Name: path.Base(dir)}
	return id
}

// declaredSymbol is one declaration of a key and the node that stands for it.
type declaredSymbol struct {
	id        string
	line, end int
}

// symRef names the symbol of a key that the file does not declare.
func (b *Graph) symRef(p, key string) string {
	return b.addressRef(p, key, "")
}

func (b *Graph) addressRef(p, key, disambiguator string) string {
	id := "s:" + lang.FormatSymbolAddress(p, key, disambiguator)
	b.info[id] = graphNodeInfo{Kind: "symbol", Path: p, Key: key, Name: key}
	return id
}

func (b *Graph) extRef(to string) string {
	id := "x:" + to
	b.info[id] = graphNodeInfo{Kind: "external", Name: to}
	return id
}

func (b *Graph) declare(id string) {
	if _, ok := b.nodes[id]; !ok {
		b.nodes[id] = nil
	}
}

func (b *Graph) stop(id, code string, line int, reason string) {
	b.addStop(id, code, line, reason, false)
}

// addStop adds a stop. explained marks the unmeasured-reader stop addDeps adds
// for an explained read (K401): the stop's treeExplained entry is true only
// while every add of it was so marked (K471).
func (b *Graph) addStop(id, code string, line int, reason string, explained bool) {
	b.declare(id)
	st := depgraph.Stop{Code: code, Line: line, Outward: !stopInward(code)}
	key := stopKey(id, code, line)
	if only, seen := b.treeExplained[key]; explained && !seen {
		b.treeExplained[key] = !slices.Contains(b.nodes[id], st)
	} else if only && !explained {
		b.treeExplained[key] = false
	}
	b.nodes[id] = append(b.nodes[id], st)
	if reason != "" {
		if _, ok := b.reasons[stopKey(id, code, line)]; !ok {
			b.reasons[stopKey(id, code, line)] = reason
		}
	}
}

func (b *Graph) arc(from, to, kind string, line int, detail string) {
	a := depgraph.Arc{From: from, To: to, Kind: kind, Line: line}
	b.arcs[a] = true
	if old, ok := b.details[a]; !ok || detail < old {
		b.details[a] = detail
	}
}

// markBuild records whether one edge behind an arc is in only some builds. An
// arc is marked only while every edge behind it is.
func (b *Graph) markBuild(a depgraph.Arc, tagged bool) {
	if old, ok := b.builds[a]; !ok || old {
		b.builds[a] = tagged
	}
}

// addFile declares a tree file.
func (b *Graph) addFile(p string) string {
	id := b.fileRef(p)
	b.declare(id)
	b.files[p] = true
	return id
}

// addSkips turns unread tree files into not-read stops. An unreadable
// subtree or a refused inventory stands as one directory node, because every
// file in it is unknown. Version control metadata and non-regular entries are
// not tree files.
func (b *Graph) addSkips(skips []view.TreeSkip) {
	for _, s := range skips {
		if s.Reason == lang.SkipFolder {
			if b.skippedFolders == nil {
				b.skippedFolders = map[string]bool{}
			}
			b.skippedFolders[s.Path] = true
		}
		switch {
		case b.files[s.Path]:
			b.stop(b.fileRef(s.Path), depgraph.StopNotRead, 0, s.Reason)
		case s.Reason == "not-regular":
			// A symlink or other special entry may still be compiled or read by
			// a build, so it is a tree file nobody read.
			b.stop(b.fileRef(s.Path), depgraph.StopNotRead, 0, s.Reason)
		case s.Subtree && (s.Reason == "unreadable" || s.Reason == "time-limit" || s.Reason == "inventory-limit" || s.Reason == lang.SkipFolder):
			b.stop(b.dirRef(s.Path), depgraph.StopNotRead, 0, s.Reason)
		}
	}
}

// stopUnderSkipped stops every arc target in a folder the tree read did not
// walk: a reader resolved it, and nothing read it.
func (b *Graph) stopUnderSkipped() {
	if len(b.skippedFolders) == 0 {
		return
	}
	for a := range b.arcs {
		n, err := ParseNodeID(a.To)
		if err != nil {
			continue
		}
		for dir := n.Path; dir != "."; dir = path.Dir(dir) {
			if b.skippedFolders[dir] {
				b.stop(a.To, depgraph.StopNotRead, 0, lang.SkipFolder)
				break
			}
		}
	}
}

// dirNode declares a directory a dependency edge points at. The unresolved
// membership carries directory-dependency. Go package expansion can replace
// that stop with arcs to members after proving the unconditional package.
func (b *Graph) dirNode(dir string) string {
	id := b.dirRef(dir)
	if _, done := b.nodes[id]; done {
		return id
	}
	b.stop(id, "directory-dependency", 0, "the dependency names a directory: the graph ends here and does not read the files in it")
	return id
}

// depsKindScopedDialect reports whether the deps reader scopes a dialect's
// completeness by kind: it reports complete false for every read and certifies
// kinds through complete_kinds on a read without unknowns (JSON, LX-58).
// For such a dialect an incomplete read is never explained by its unknowns.
// A marked Go read reports every membership unknown alongside the
// certified kinds (LX-73g).
// TestDepsKindScopedDialectPinnedByReader pins both reader shapes.
func depsKindScopedDialect(dialect string) bool {
	return dialect == "json"
}

func (b *Graph) addDeps(files []deps.FileDeps) {
	follows := b.kinds.depsKindFilter()
	followed := b.kinds.FollowedDepsKinds()
	for _, fd := range files {
		from := b.addFile(fd.Path)
		b.addCoverage(from, fd, follows)
		if fd.Trusted {
			b.trusted = append(b.trusted, fd.Path)
		}
		// LX-58: a dependency read can be incomplete with no unknown (a JSON
		// data file). complete_kinds then names the kinds its reader
		// certified, and covers this walk only when it holds every followed
		// kind (F31-R4, docs/contracts/dependency-edges.md). For any other
		// followed kind no admitted reader read the file, so it stops inward.
		// A file already stopped inward by one of its unknowns needs nothing
		// more; an incomplete file whose unknowns all stop only outward (a
		// code classed cannot) still stops here for an uncovered kind (K381).
		// This is commit 1's scalar rule for every read (F75-R2): it reads the
		// scalar direction, so an outside-tree unknown stops the file inward
		// and no unmeasured-reader stop is added.
		var missing []string
		for _, k := range followed {
			if !slices.Contains(fd.CompleteKinds, deps.Kind(k)) {
				missing = append(missing, k)
			}
		}
		// Unknowns cannot hide an arc of a certified kind (LX-73h).
		if len(fd.CompleteKinds) == 0 || len(missing) > 0 {
			for _, u := range fd.Unknowns {
				b.stop(from, string(u.Code), u.Line, "")
			}
		}
		scalarStop := !fd.Complete && !slices.ContainsFunc(fd.Unknowns, func(u deps.Unknown) bool { return stopInward(string(u.Code)) }) && len(missing) > 0
		// The tree reading (K401) tests the class where the scalar rule tests
		// the direction. A measured or trusted read of a dialect whose complete
		// is all-kind, with every unknown classed cannot, is explained: those
		// unknowns are why it is incomplete, and each says its missing arc
		// names no tree node (LX-40d). A kind-scoped dialect is never explained
		// this way: its complete is false even with no unknown, and its reader
		// withholds complete_kinds once any unknown exists. Go membership
		// stops count inward and are classed may when a followed kind is
		// outside the certified scope. An unexplained
		// incomplete read with no unknown classed may and an uncovered kind is
		// refused for the tree (treeRefused), with or without the scalar stop:
		// an unexplained read whose only unknowns are outside-tree gets no
		// scalar stop but reads may. An explained read the scalar rule stopped
		// (every unknown classed cannot, none held inward) adds its
		// unmeasured-reader stop marked explained, and that stop does not make
		// it may unless another read of the path, or any other cause, adds the
		// same stop (treeExplained, K471).
		// On the reads the readers produce neither case arises
		// (TestDepsKindScopedDialectPinnedByReader): the refusal comes with the
		// scalar stop and no read is marked explained.
		explained := !depsKindScopedDialect(fd.Dialect) && fd.CompleteKinds == nil && len(fd.Unknowns) > 0 && (fd.Measured || fd.Trusted)
		treeStop := !fd.Complete && !explained && !slices.ContainsFunc(fd.Unknowns, func(u deps.Unknown) bool { return stopClassMay(string(u.Code)) }) && len(missing) > 0
		if treeStop {
			b.treeRefused[from] = true
		}
		if scalarStop {
			b.addStop(from, "unmeasured-reader", 0, "the dependency read is incomplete (complete false) and complete_kinds does not cover "+strings.Join(missing, ", ")+", so an edge of that kind may name a tree file", explained)
		}
		for _, e := range fd.Edges {
			// An arc of an unfollowed kind is not in this graph: its target is
			// not reached, and a directory it names is not expanded.
			if !follows(e.Kind) {
				if e.Resolution == deps.ResolvedFile || e.Resolution == deps.ResolvedDirectory {
					b.unfollowed = append(b.unfollowed, unfollowedEdge{fd.Path, path.Clean(e.To), string(e.Kind)})
				}
				continue
			}
			var to string
			switch e.Resolution {
			case deps.ResolvedFile:
				to = b.fileRef(e.To)
			case deps.ResolvedDirectory:
				to = b.dirNode(e.To)
			case deps.ResolvedExternal, deps.ResolvedRuntime:
				// A runtime target (a Go toolchain package, GOD-2a) is known and
				// terminal: it has no arcs and no stops.
				to = b.extRef(e.To)
				b.declare(to)
				if e.Resolution == deps.ResolvedExternal {
					b.addPackage(to, e.PackageURL, e.PackageWithheld)
				}
			default:
				continue // an unknown has no target: it is a stop on the file
			}
			b.arc(from, to, "deps", e.Line, string(e.Kind))
			b.markBuild(depgraph.Arc{From: from, To: to, Kind: "deps", Line: e.Line}, e.BuildTagged)
		}
	}
}

func (b *Graph) addLinks(links []view.Link) {
	for _, l := range links {
		// An anchor repeats the file link beside it, or stays in one file.
		if l.Family == "markdown" && l.Edge == "anchor" {
			continue
		}
		from := b.addFile(l.From.Path)
		// An in-page id can hide no file arc.
		if l.Family == "html" && l.Edge != "asset" {
			continue
		}
		switch {
		case l.Status == "linked" && l.To != nil:
			b.arc(from, b.fileRef(l.To.Path), "links", l.Line, l.Family+"/"+l.Edge)
		// A class that no sheet declares, or that nothing uses, hides no arc.
		case l.Family == "css-class" && (l.Status == "unmatched" || l.Reason == "utility-or-unknown"):
		case l.Status != "linked" && l.Status != "missing":
			b.stop(from, "link-unknown", l.Line, l.Reason)
		}
	}
}

func (b *Graph) symbolNode(p, key string) string {
	if key == "" {
		return b.addFile(p)
	}
	return b.addSymbol(p, b.symRef(p, key))
}

// symbolNodes returns the nodes a reference's key at line can mean: the file
// for the empty key, else the one declaration of the key, else the one whose
// lines hold line. When the line does not tell twins apart it returns them all.
func (b *Graph) symbolNodes(p, key string, line int) []string {
	syms := b.declared[p][key]
	if len(syms) == 0 {
		return []string{b.symbolNode(p, key)}
	}
	var all, holding []string
	for _, s := range syms {
		all = append(all, s.id)
		if s.line <= line && line <= s.end {
			holding = append(holding, s.id)
		}
	}
	if len(holding) == 1 {
		return holding
	}
	return all
}

// declareSymbols makes one node per declaration of the file.
func (b *Graph) declareSymbols(p string, symbols []lang.Symbol) {
	keys := map[string][]declaredSymbol{}
	spellings := map[string]string{}
	for i, d := range lang.SymbolDisambiguators(symbols) {
		sym := symbols[i]
		if sym.Key == "" {
			continue
		}
		id := b.addSymbol(p, b.addressRef(p, sym.Key, d))
		keys[sym.Key] = append(keys[sym.Key], declaredSymbol{id, sym.Line, sym.EndLine})
		if d != "" {
			spellings[sym.Key+"~"+d] = id
		}
	}
	b.declared[p], b.spellings[p] = keys, spellings
}

func (b *Graph) addSymbol(p, id string) string {
	file := b.addFile(p)
	if _, ok := b.nodes[id]; !ok {
		b.declare(id)
		b.symbolsOf[p] = append(b.symbolsOf[p], id)
		if c, ok := b.symbolCap[p]; ok {
			b.stop(id, c.code, 0, c.reason)
		}
		if dialect, ok := b.unmodelled[p]; ok {
			if b.unmodelledRef[p] {
				b.stop(id, "order-unresolved", 0, "dialect "+dialect+" names references this graph does not model as order")
			} else {
				b.stop(id, "order-unmodelled", 0, "dialect "+dialect+" declares no order edge this graph models")
			}
		}
	}
	b.arc(file, id, "contains", 0, "")
	return id
}

// addOrder builds the order graph from the symbols the files declare, before
// any endpoint is looked up: every read symbol of every dialect is contained by
// its file whether or not an order edge names it, so an isolated job is in the
// closure of its file. A symbol of a dialect with no order model carries the
// order-unmodelled stop, so a walk that reaches it reads incomplete.
func (b *Graph) addOrder(results []view.FileResult) {
	for _, fr := range results {
		edge, ok := orderEdges[fr.Result.Dialect]
		if !ok && fr.Result.Dialect != "" {
			b.unmodelled[fr.Path] = fr.Result.Dialect
			for _, ref := range fr.Result.References {
				if ref.Edge != "call" {
					b.unmodelledRef[fr.Path] = true
				}
			}
			for _, u := range fr.Result.Unresolved {
				if u.Edge != "call" {
					b.unmodelledRef[fr.Path] = true
				}
			}
		}
		b.declareSymbols(fr.Path, fr.Result.Symbols)
		if !ok {
			continue
		}
		for _, ref := range fr.Result.References {
			if ref.Edge != edge {
				continue
			}
			froms := b.symbolNodes(fr.Path, ref.From, ref.Line)
			if len(froms) > 1 {
				for _, from := range froms {
					b.stop(from, "order-unresolved", ref.Line, "ambiguous-symbol")
				}
			}
			for _, from := range froms {
				if ref.ToKey == "" {
					b.stop(from, "order-unresolved", ref.Line, "no-target")
					continue
				}
				// ToKey is set only when one symbol of the file matches.
				for _, to := range b.symbolNodes(fr.Path, ref.ToKey, 0) {
					b.arc(from, to, "order", ref.Line, edge)
				}
			}
		}
		for _, u := range fr.Result.Unresolved {
			if u.Edge == edge {
				for _, from := range b.symbolNodes(fr.Path, u.From, u.Line) {
					b.stop(from, "order-unresolved", u.Line, u.Reason)
				}
			}
		}
	}
}

func matrixState(m lang.CapabilityMatrix, dialect, fact string) string {
	for _, d := range m.Dialects {
		if d.ID != dialect {
			continue
		}
		for _, c := range d.Capabilities {
			if c.Name == fact {
				return c.State
			}
		}
	}
	return "unmeasured"
}

// capabilityStop applies LU-D8 for one file and fact: a dialect the matrix has
// not proven may hide edges of the kind. Not-applicable and proven are no stop.
// Order edges belong to symbols, so with symbols the stop also lands on every
// symbol of the file, now and when one is declared later.
func (b *Graph) capabilityStop(file, dialect, fact, state string, symbols bool) {
	code := ""
	switch state {
	case "proven", "not-applicable":
		return
	case "partial":
		code = "capability-partial"
	default:
		code = "capability-unmeasured"
	}
	reason := fmt.Sprintf("%s fact is %s for %s", fact, state, dialect)
	b.stop(b.addFile(file), code, 0, reason)
	if !symbols {
		return
	}
	b.symbolCap[file] = capStop{code, reason}
	for _, id := range b.symbolsOf[file] {
		b.stop(id, code, 0, reason)
	}
}

type capStop struct{ code, reason string }

func (b *Graph) addCapabilityStops(results []view.FileResult, kinds Kinds, m lang.CapabilityMatrix) {
	for _, fr := range results {
		d := fr.Result.Dialect
		if d == "" {
			continue
		}
		if kinds.Links || b.buildDialect(d) {
			b.capabilityStop(fr.Path, d, capFactLinks, matrixState(m, d, capFactLinks), false)
		}
		if _, ok := orderEdges[d]; ok && kinds.Order {
			b.capabilityStop(fr.Path, d, capFactOrder, matrixState(m, d, capFactOrder), true)
		}
	}
}

// finish freezes the accumulated nodes and arcs into the Digraph.
func (b *Graph) finish() {
	b.stopUnderSkipped()
	b.g = depgraph.Digraph{Nodes: make([]depgraph.Node, 0, len(b.nodes)), Arcs: make([]depgraph.Arc, 0, len(b.arcs))}
	for id, stops := range b.nodes {
		b.g.Nodes = append(b.g.Nodes, depgraph.Node{ID: id, Stops: stops})
	}
	slices.SortFunc(b.g.Nodes, func(x, y depgraph.Node) int { return cmp.Compare(x.ID, y.ID) })
	for a := range b.arcs {
		b.g.Arcs = append(b.g.Arcs, a)
	}
	slices.SortFunc(b.g.Arcs, func(x, y depgraph.Arc) int {
		return cmp.Or(cmp.Compare(x.From, y.From), cmp.Compare(x.To, y.To), cmp.Compare(x.Kind, y.Kind), cmp.Compare(x.Line, y.Line))
	})
	slices.Sort(b.trusted)
	b.trusted = slices.Compact(b.trusted)
}

func (b *Graph) graph() depgraph.Digraph {
	b.finish()
	return b.g
}

// BuildGraph composes the feeders selected by kinds into one view graph.
func BuildGraph(tree Tree, kinds Kinds, matrix lang.CapabilityMatrix) *Graph {
	b := newGraph()
	b.kinds = kinds
	for _, p := range tree.Inventory {
		b.addFile(p)
	}
	b.addSkips(tree.Skipped)
	b.addPackageTargets(tree)
	if kinds.Deps {
		b.addDeps(tree.Deps)
		b.addGoPackageMembers(tree)
	}
	if kinds.Links {
		b.addLinks(view.TreeLinksWith(tree.Results, "css-class"))
	}
	if kinds.Order {
		b.addOrder(tree.Results)
		b.results, b.implied, b.taskfiles = tree.Results, tree.implied, tree.taskfiles
		for _, fr := range tree.Results {
			keys := map[string]int{}
			for _, s := range fr.Result.Symbols {
				keys[s.Key]++
			}
			b.symbolKeys[fr.Path] = keys
			r := fr.Result
			b.wholeKeys[fr.Path] = fr.Err == "" && r.Dialect != "" && r.Skipped == "" && !r.Incomplete &&
				r.SyntaxErrorCount == 0 && b.taskfiles[fr.Path].unread == ""
		}
	}
	if kinds.readsSources() {
		b.addCapabilityStops(tree.Results, kinds, matrix)
	}
	AddBuildArcs(b, tree.Results, tree.Builds)
	return b
}

// Seed parses PATH[#KEY] into a node ID. It does not change the graph. A symbol
// of a file that was read is already a node (BuildGraph declared it, whatever
// its dialect), so a symbol with no known edge is a node with no arcs and not
// an unread one. Symbol edges exist only in the order kind, so a symbol seed
// needs it. A key the file declares more than once names no single symbol and
// is refused. A multi-root graph takes NAME:PATH[#KEY].
//
// A # may be part of a path or of a key, so a spelling can split into more than
// one (path, key) pair. Every split whose path is a read file and whose key that
// file declares is a candidate, and the whole argument is one when it is a file.
// Two candidates are refused with a usage error naming both: the spelling
// cannot say which node it means. One candidate is that node. With none, the
// rightmost split at a read file is the endpoint. A key that a file read whole
// does not hold is refused with the keys that end in it. Any other unknown key
// reads as not read.
func (b *Graph) Seed(arg string) (string, error) {
	if b.roots != nil {
		return b.seedRoot(arg)
	}
	// A node id of a file the graph read names that node. Any other id keeps
	// its path meaning, so a file whose name looks like an id still works.
	if n, err := ParseNodeID(arg); err == nil && b.files[n.Path] && (n.Kind == nodeFile || n.Kind == nodeSymbol) {
		if b.files[arg] {
			return "", InputError{fmt.Errorf("%q is ambiguous: it names a read file of that name and the node id of %q", arg, n.Path)}
		}
		switch n.Kind {
		case nodeFile:
			return b.fileRef(n.Path), nil
		case nodeSymbol:
			// The parser has already separated and decoded the path and key.
			// Parsing the encoded text as a raw path can select another file.
			return b.seedSymbol(arg, n)
		}
	}
	invalid := InputError{fmt.Errorf("invalid path %q: want a repository-relative slash path, optionally with #KEY", arg)}
	type spelling struct{ path, key string }
	var known []spelling
	if b.files[arg] {
		known = append(known, spelling{path: arg})
	}
	rightmost, found := spelling{}, false
	for i := 1; i < len(arg)-1; i++ {
		if arg[i] != '#' || !b.files[arg[:i]] {
			continue
		}
		sp := spelling{arg[:i], arg[i+1:]}
		rightmost, found = sp, true
		if b.symbolKeys[sp.path][sp.key] > 0 || b.spellings[sp.path][sp.key] != "" {
			known = append(known, sp)
		}
	}
	describe := func(sp spelling) string {
		if sp.key == "" {
			return fmt.Sprintf("file %q", sp.path)
		}
		return fmt.Sprintf("symbol %q of file %q", sp.key, sp.path)
	}
	if len(known) > 1 {
		parts := make([]string, len(known))
		for i, sp := range known {
			parts[i] = describe(sp)
		}
		return "", InputError{fmt.Errorf("%q is ambiguous: it names %s, and no PATH#KEY spelling reaches either alone", arg, strings.Join(parts, " and "))}
	}
	var p, key string
	switch {
	case len(known) == 1:
		p, key = known[0].path, known[0].key
	case found:
		p, key = rightmost.path, rightmost.key
	default:
		p, key, _ = strings.Cut(arg, "#")
		if strings.Contains(arg, "#") && key == "" {
			return "", invalid
		}
	}
	if p == "." || !fs.ValidPath(p) {
		return "", invalid
	}
	if key == "" {
		return b.fileRef(p), nil
	}
	return b.seedSymbol(arg, NodeID{Path: p, Key: key})
}

// A raw PATH#KEY may also spell a disambiguated address. A canonical
// s:ADDRESS has already distinguished an escaped tilde from a suffix.
func (b *Graph) seedSymbol(arg string, target NodeID) (string, error) {
	if !b.kinds.Order {
		return "", InputError{fmt.Errorf("%q: a symbol seed needs -kinds order, the only kind that has symbol edges", arg)}
	}
	p, key := target.Path, target.Key
	var id string
	if target.Kind == nodeSymbol {
		if target.Disambiguator != "" {
			if _, ok := b.nodes[arg]; !ok {
				return "", InputError{fmt.Errorf("no symbol at address %q in %s", arg, p)}
			}
			return arg, nil
		}
	} else {
		id = b.spellings[p][key]
	}
	n := b.symbolKeys[p][key]
	switch {
	case n > 0 && id != "":
		return "", InputError{fmt.Errorf("%q is ambiguous: it is both a key and an address of %s", arg, p)}
	case id != "":
		return id, nil
	case n > 1 && b.files[p] && !b.Unread("f:"+p):
		return "", InputError{fmt.Errorf("%q names %d symbols of %s: an exact endpoint needs a key the file declares once, or KEY~DISAMBIGUATOR", arg, n, p)}
	case n == 1 && len(b.declared[p][key]) == 1:
		return b.declared[p][key][0].id, nil
	}
	ref := b.symRef(p, key)
	// The order feeder may name a key that no symbol declares: it is a node.
	if _, named := b.nodes[ref]; n == 0 && !named && b.wholeKeys[p] && !b.Unread("f:"+p) {
		return "", InputError{noSymbol(p, key, keyCandidates(b.symbolKeys[p], key))}
	}
	return ref, nil
}

// maxKeyCandidates bounds the keys a refusal names.
const maxKeyCandidates = 10

// keyCandidates returns, sorted, the keys that are key or end in "."+key.
func keyCandidates(keys map[string]int, key string) []string {
	var out []string
	for k := range keys {
		if k == key || strings.HasSuffix(k, "."+key) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out[:min(len(out), maxKeyCandidates)]
}

func noSymbol(p, key string, candidates []string) error {
	if len(candidates) == 0 {
		return fmt.Errorf("no symbol %q in %s", key, p)
	}
	return fmt.Errorf("no symbol %q in %s: keys with that last part are %s", key, p, strings.Join(candidates, ", "))
}

// Unread says a node was never read: absent from the graph, or stopped by
// not-read.
func (b *Graph) Unread(id string) bool {
	stops, ok := b.nodes[id]
	if !ok {
		return true
	}
	for _, s := range stops {
		if s.Code == depgraph.StopNotRead {
			return true
		}
	}
	return false
}

func (b *Graph) reason(id string, s depgraph.Stop) string {
	if r, ok := b.reasons[stopKey(id, s.Code, s.Line)]; ok {
		return r
	}
	if s.Code == depgraph.StopNotRead {
		return "not-in-tree"
	}
	return ""
}

// Output shapes.

// NodeOut is one node of an answer.
type NodeOut struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	Key   string `json:"key"`
	Name  string `json:"name"`
	Depth int    `json:"depth"`
	// Root names the tree of a node in a multi-root graph.
	Root string `json:"root,omitempty"`
	// PackageURLs and PackageWithheld are set on external nodes only. See
	// AttachPackageURLs.
	PackageURLs     []string `json:"package_urls,omitempty"`
	PackageWithheld []string `json:"package_withheld,omitempty"`
}

// ArcOut is one arc of an answer.
type ArcOut struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	Line   int    `json:"line"`
	// Pin and VersionMatch are set on an arc that joins two roots only. Pin is
	// empty for an unpinned import.
	Pin          *string `json:"pin,omitempty"`
	VersionMatch string  `json:"version_match,omitempty"`
	// Candidate marks an arc that rests on an equal name only.
	Candidate bool `json:"candidate,omitempty"`
	// BuildTagged marks a Go arc that some build lacks (LoadOptions.AnyGoBuild).
	BuildTagged bool `json:"build_tagged,omitempty"`
}

// StopOut is one stop of a stopper.
type StopOut struct {
	Code   string `json:"code"`
	Line   int    `json:"line"`
	Reason string `json:"reason"`
	Inward bool   `json:"inward"`
}

// StopperOut is one node the walk could not see past.
type StopperOut struct {
	ID    string    `json:"id"`
	Class string    `json:"class"`
	Stops []StopOut `json:"stops"`
}

// ArcsOut describes arcs.
func (b *Graph) ArcsOut(arcs []depgraph.Arc) []ArcOut {
	out := make([]ArcOut, 0, len(arcs))
	for _, a := range arcs {
		o := ArcOut{From: a.From, To: a.To, Kind: a.Kind, Detail: b.details[a], Line: a.Line, Candidate: a.Kind == arcImageName, BuildTagged: b.builds[a]}
		if pin, ok := b.pins[a]; ok {
			o.Pin, o.VersionMatch = &pin, "unknown"
		}
		out = append(out, o)
	}
	return out
}

// StoppersOut describes stoppers.
func (b *Graph) StoppersOut(ss []depgraph.Stopper) []StopperOut {
	out := make([]StopperOut, 0, len(ss))
	for _, s := range ss {
		o := StopperOut{ID: s.ID, Class: b.stopperClass(s), Stops: []StopOut{}}
		for _, st := range s.Stops {
			o.Stops = append(o.Stops, StopOut{Code: st.Code, Line: st.Line, Reason: b.reason(s.ID, st), Inward: !st.Outward})
		}
		out = append(out, o)
	}
	return out
}

// Node describes one node at a depth.
func (b *Graph) Node(id string, depth int) NodeOut {
	info := b.info[id]
	n := NodeOut{ID: id, Kind: info.Kind, Path: info.Path, Key: info.Key, Name: info.Name, Depth: depth, Root: info.Root}
	b.AttachPackageURLs(&n)
	return n
}

// Reading the tree.

// Limits bounds one tree read.
type Limits struct {
	Entries, Files   int
	Bytes, FileBytes int64
}

// SourceReader reads the language results of the inventoried paths, for the
// links and order kinds. It returns the results, the skipped list extended with
// its own skips and the count of files read.
type SourceReader func(ctx context.Context, paths []string, skipped []view.TreeSkip) ([]view.FileResult, []view.TreeSkip, int)

// ReadOptions selects what one tree read produces.
type ReadOptions struct {
	Kinds  Kinds
	Limits Limits
	Reader *deps.Reader
	// Sources is required when Kinds has Links or Order.
	Sources SourceReader
	// View is what the dependency reader reads. Nil is the root itself.
	View fs.FS
	// AfterInventory runs between the inventory and the reads.
	AfterInventory func()
	// CanceledRoot lists the root as skipped, and reads nothing, when the
	// context ended after the inventory.
	CanceledRoot bool
}

// LoadOptions is ReadOptions and what a graph adds to a tree read.
type LoadOptions struct {
	ReadOptions
	ExpandGoPackages bool
	// AnyGoBuild says the Reader was built with deps.WithAnyGoBuild. A
	// package expansion then includes the members a constraint guards and
	// marks their arcs.
	AnyGoBuild bool
	// GoPackages names directories the caller asks about. ExpandGoPackages also
	// expands one that no import names, and then package main too.
	GoPackages []string
	GoConfig   *deps.GoBuildConfig
}

// InputError is a refusal of what the caller asked for, not of the tree.
type InputError struct{ Err error }

func (e InputError) Error() string { return e.Err.Error() }

// Unwrap returns the cause.
func (e InputError) Unwrap() error { return e.Err }

// Load reads the tree behind the one seam LX-4's tree reader will replace and
// builds the view graph. Options.View is set from GoConfig.
func Load(ctx context.Context, repo *os.Root, opts LoadOptions) (Tree, *Graph, error) {
	var fsys fs.FS = repo.FS()
	if opts.GoConfig != nil {
		var err error
		fsys, err = deps.WithGoBuildConfig(fsys, *opts.GoConfig)
		if err != nil {
			return Tree{}, nil, InputError{err}
		}
	}
	opts.View = fsys
	tree, err := ReadTree(ctx, repo, opts.ReadOptions)
	if err != nil {
		return Tree{}, nil, err
	}
	if opts.GoConfig != nil {
		tree.configuredGo = selectConfiguredGoFiles(ctx, fsys, &tree)
	}
	tree.packages = opts.GoPackages
	if opts.ExpandGoPackages {
		if opts.AnyGoBuild {
			tree.goTaggedMembers = map[string]bool{}
			tree.goPartialMembers = map[string][]string{}
		}
		tree.expandGoImports(ctx, repo, fsys, opts.Kinds)
		expandPackageTargets(ctx, fsys, tree, opts.Kinds)
	}
	var matrix lang.CapabilityMatrix
	if opts.Kinds.readsSources() {
		lr, err := lang.New()
		if err != nil {
			return Tree{}, nil, err
		}
		matrix = lr.CapabilityMatrix()
		lr.Close()
	}
	return tree, BuildGraph(tree, opts.Kinds, matrix), nil
}

// ReadTree is the tree source seam: inventory, then the feeders the kinds
// ask for. With deps alone it skips the supervised language read entirely.
//
// The tree is inventoried once and every feeder reads that inventory, so a
// cancellation after the inventory leaves each declared file with its own
// not-read answer instead of a tree the links pass never saw.
func ReadTree(ctx context.Context, repo *os.Root, opts ReadOptions) (Tree, error) {
	kinds, limits, fsys := opts.Kinds, opts.Limits, opts.View
	if fsys == nil {
		fsys = repo.FS()
	}
	if kinds.readsSources() && opts.Sources == nil {
		return Tree{}, InputError{errors.New("the links, order and build kinds need a source reader")}
	}
	paths, invSkipped := Inventory(ctx, repo.FS(), limits.Entries)
	tree := Tree{Inventory: paths, Skipped: invSkipped}
	if opts.AfterInventory != nil {
		opts.AfterInventory()
	}
	if opts.CanceledRoot && ctx.Err() != nil {
		if !slices.ContainsFunc(tree.Skipped, func(skip view.TreeSkip) bool { return skip.Path == "." }) {
			tree.Skipped = append(tree.Skipped, view.TreeSkip{Path: ".", Reason: treeContextReason(ctx), Subtree: true})
			slices.SortFunc(tree.Skipped, func(a, b view.TreeSkip) int { return cmp.Compare(a.Path, b.Path) })
		}
		return tree, nil
	}
	if kinds.readsSources() {
		results, skipped, filesRead := opts.Sources(ctx, paths, invSkipped)
		tree.Results, tree.Skipped, tree.FilesRead = results, skipped, filesRead
		if kinds.Order {
			tree.implied = readImplied(fsys, results)
			tree.taskfiles = readTaskfiles(fsys, results)
		}
	}
	if kinds.BuildContext {
		if opts.Reader == nil {
			return Tree{}, InputError{errors.New("the build-context kind needs a dependency reader")}
		}
		tree.Builds = append(readBuilds(ctx, fsys, tree.Results, opts.Reader), readSkaffoldBuilds(ctx, fsys, tree.Results, opts.Reader)...)
	}
	if kinds.Deps {
		files, skipped, err := readGraphDepsFromView(ctx, repo, fsys, paths, limits, opts.Reader)
		if err != nil {
			return Tree{}, err
		}
		tree.Deps = files
		tree.Skipped = append(tree.Skipped, skipped...)
		tree.FilesRead = max(tree.FilesRead, len(files))
	}
	slices.SortFunc(tree.Skipped, func(a, b view.TreeSkip) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	tree.Skipped = slices.Compact(tree.Skipped)
	if tree.Skipped == nil {
		tree.Skipped = []view.TreeSkip{}
	}
	return tree, nil
}

// validTreePath mirrors the dependency reader's tracked-path admission (LX-63):
// valid UTF-8, no control character (Cc), no empty, "." or ".." component,
// within 512 bytes. TestGraphReadPathAgreesWithDeps pins agreement with the
// reader black-box.
func validTreePath(s string) bool {
	return s != "." && len(s) <= 512 && fs.ValidPath(s) && utf8.ValidString(s) &&
		strings.IndexFunc(s, unicode.IsControl) < 0
}

func readGraphDeps(ctx context.Context, repo *os.Root, paths []string, limits Limits, reader *deps.Reader) ([]deps.FileDeps, []view.TreeSkip, error) {
	return readGraphDepsFromView(ctx, repo, repo.FS(), paths, limits, reader)
}

func readGraphDepsFromView(ctx context.Context, repo *os.Root, fsys fs.FS, paths []string, limits Limits, reader *deps.Reader) ([]deps.FileDeps, []view.TreeSkip, error) {
	var inputs []deps.Input
	var skipped []view.TreeSkip
	var spent int64
	for i, p := range paths {
		skip := func(reason string) { skipped = append(skipped, view.TreeSkip{Path: p, Reason: reason}) }
		switch {
		case ctx.Err() != nil:
			skip("time-limit")
		case i >= limits.Files:
			skip("file-limit")
		case !validTreePath(p):
			skip("invalid-path")
		default:
			info, err := repo.Stat(p)
			switch {
			case err != nil || !info.Mode().IsRegular():
				skip("unreadable")
			case spent+min(info.Size(), limits.FileBytes) > limits.Bytes:
				skip("byte-limit")
			default:
				spent += min(info.Size(), limits.FileBytes)
				inputs = append(inputs, deps.Input{Path: p})
			}
		}
	}
	if len(inputs) == 0 {
		return nil, skipped, nil
	}
	files, err := reader.ReadFiles(ctx, fsys, inputs)
	if errors.Is(err, deps.ErrInput) {
		return nil, nil, InputError{err}
	}
	// A file that failed to read carries typed unknowns. A cancellation leaves
	// an unread suffix, which is a skip.
	got := make(map[string]bool, len(files))
	for _, f := range files {
		got[f.Path] = true
	}
	for _, in := range inputs {
		if !got[in.Path] {
			skipped = append(skipped, view.TreeSkip{Path: in.Path, Reason: "time-limit"})
		}
	}
	return files, skipped, nil
}

// Digraph is the frozen graph.
func (b *Graph) Digraph() depgraph.Digraph { return b.g }

// Trusted lists the files read by a trusted unmeasured reader, sorted.
func (b *Graph) Trusted() []string { return b.trusted }
