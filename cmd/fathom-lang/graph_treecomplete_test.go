package main

import (
	"context"
	"encoding/json"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-40d commit 2 (F28-R3, F33-R2): tree_complete is true when every stopper
// of the answer is classed cannot in the checked-in table (graph_codes.go), so
// the arcs the readers could not see name no tree node. complete keeps its
// meaning. Each stopper carries its class.

// outside-tree is a proved absence of tracked source (LX-64's evidence
// contract): the table classes it cannot (F40-R4), so it does not stop tree
// completeness. The scalar direction of a stop is not the class: the scalar
// answers keep commit 1's meaning (F28-R3, F33-R2), so an outside-tree stop
// still counts inward for a reverse walk's and a cycle search's complete.
func TestGraphStopTableClassesOutsideTreeCannot(t *testing.T) {
	if row, ok := graphStopClass["outside-tree"]; !ok || row.Class != classCannot {
		t.Fatalf("outside-tree row %+v, want class cannot", row)
	}
	if !stopInward("outside-tree") {
		t.Fatal("an outside-tree stop must keep commit 1's scalar direction: inward")
	}
}

// The scalar direction of every stop code, frozen as commit 1 (5b8216413) gave
// it: only order-unmodelled is outward, every other code (an unclassed one too)
// counts inward. Scalar reverse and cycle answers equal commit 1's because the
// adapter feeds depgraph these bits and nothing else changed there.
func TestGraphStopScalarDirectionIsCommitOnes(t *testing.T) {
	commitOneOutward := map[string]bool{"order-unmodelled": true}
	for _, row := range graphStopCodes {
		if got, want := stopInward(row.Code), !commitOneOutward[row.Code]; got != want {
			t.Errorf("code %q: scalar inward %v, want commit 1's %v", row.Code, got, want)
		}
	}
	if !stopInward("some-future-code") {
		t.Error("an unclassed code must count inward")
	}
}

// pythonOutsideTree is a measured Python read whose only unknowns are
// outside-tree: the reader proved every unresolved name absent from the tree.
func pythonTree() graphTree {
	return graphTree{
		Inventory: []string{"pkg/a.py", "pkg/b.py", "pkg/c.py", "pkg/d.py"},
		Deps: []deps.FileDeps{
			{Path: "pkg/a.py", Dialect: "python", Measured: true, Edges: []deps.Edge{
				{Kind: deps.KindImport, To: "pkg/b.py", Resolution: deps.ResolvedFile, Line: 1},
			}, Unknowns: []deps.Unknown{{Code: deps.UnknownOutsideTree, Raw: "os", Line: 2}}},
			{Path: "pkg/b.py", Dialect: "python", Measured: true, Edges: []deps.Edge{},
				Unknowns: []deps.Unknown{{Code: deps.UnknownOutsideTree, Raw: "json", Line: 1}}},
			{Path: "pkg/c.py", Dialect: "python", Measured: true, Edges: []deps.Edge{
				{Kind: deps.KindImport, To: "pkg/b.py", Resolution: deps.ResolvedFile, Line: 1},
			}, Unknowns: []deps.Unknown{{Code: deps.UnknownDynamicImport, Line: 2}}},
			{Path: "pkg/d.py", Dialect: "python", Measured: true, Complete: true, Edges: []deps.Edge{
				{Kind: deps.KindImport, To: "pkg/c.py", Resolution: deps.ResolvedFile, Line: 1},
			}, Unknowns: []deps.Unknown{}},
		},
	}
}

func TestTreeCompleteForwardAndReverse(t *testing.T) {
	b := buildGraph(pythonTree(), graphKinds{Deps: true}, lang.CapabilityMatrix{})
	// A measured read whose unknowns are all outside-tree needs no
	// unmeasured-reader stop: those unknowns are why it is incomplete. Its one
	// stop keeps commit 1's scalar direction (inward).
	if got := b.nodes["f:pkg/b.py"]; len(got) != 1 || got[0].Code != "outside-tree" || got[0].Outward {
		t.Fatalf("b.py stops %v, want its one outside-tree stop, inward", got)
	}
	for _, c := range []struct {
		seed           string
		reverse        bool
		complete, tree bool
		classes        []string
	}{
		// a -> b, both stopped only by outside-tree.
		{"f:pkg/a.py", false, false, true, []string{"cannot", "cannot"}},
		// d -> c -> b; c carries dynamic-import (may).
		{"f:pkg/d.py", false, false, false, []string{"cannot", "may"}},
		// What depends on b: a, c, d. Every node outside the set is gone, so
		// nothing stops.
		{"f:pkg/b.py", true, true, true, []string{}},
		// What depends on a: nothing. b (outside-tree, inward for the scalar
		// answer) and c (dynamic-import, may) are outside the set.
		{"f:pkg/a.py", true, false, false, []string{"cannot", "may"}},
		// What depends on c: d. a and b, outside the set, carry only
		// outside-tree: the scalar answer stops as in commit 1, the tree
		// answer does not.
		{"f:pkg/c.py", true, false, true, []string{"cannot", "cannot"}},
	} {
		r, err := depgraph.Closure(b.g, []string{c.seed}, depgraph.WalkOptions{Reverse: c.reverse})
		if err != nil {
			t.Fatal(err)
		}
		var classes []string
		for _, s := range b.stoppersOut(r.Stoppers) {
			classes = append(classes, s.Class)
		}
		if classes == nil {
			classes = []string{}
		}
		if r.Complete != c.complete || b.treeComplete(r.Stoppers) != c.tree || !slices.Equal(classes, c.classes) {
			t.Errorf("%s reverse=%v: complete %v tree %v classes %v, want %v %v %v",
				c.seed, c.reverse, r.Complete, b.treeComplete(r.Stoppers), classes, c.complete, c.tree, c.classes)
		}
	}
}

// F59-R5 through the adapter, with tree_complete (F59-R6: every bounded
// reverse view inherits R2 to R4): X -> B -> A -> S, bound two from S. A may
// stop on B (distance two, X reaches it in one arc) stops both complete and
// tree_complete. An outside-tree stop on B stops complete with B as the
// stopper, as in commit 1, but not tree_complete (class cannot). A may stop
// on A (distance one) stops neither.
func TestTreeCompleteBoundedReverseF59(t *testing.T) {
	tree := func(stopB, stopA deps.UnknownCode) graphTree {
		fd := func(p, to string, u deps.UnknownCode) deps.FileDeps {
			f := deps.FileDeps{Path: p, Dialect: "python", Measured: true, Complete: u == "", Edges: []deps.Edge{}, Unknowns: []deps.Unknown{}}
			if to != "" {
				f.Edges = append(f.Edges, deps.Edge{Kind: deps.KindImport, To: to, Resolution: deps.ResolvedFile, Line: 1})
			}
			if u != "" {
				f.Unknowns = append(f.Unknowns, deps.Unknown{Code: u, Line: 2})
			}
			return f
		}
		return graphTree{Inventory: []string{"a.py", "b.py", "s.py", "x.py"}, Deps: []deps.FileDeps{
			fd("a.py", "s.py", stopA), fd("b.py", "a.py", stopB), fd("s.py", "", ""), fd("x.py", "b.py", ""),
		}}
	}
	for _, c := range []struct {
		name           string
		stopB, stopA   deps.UnknownCode
		complete, tree bool
		stopper        string
	}{
		{"may on B", deps.UnknownDynamicImport, "", false, false, "f:b.py"},
		{"outside-tree on B", deps.UnknownOutsideTree, "", false, true, "f:b.py"},
		{"may on A at distance one", "", deps.UnknownDynamicImport, true, true, ""},
	} {
		b := buildGraph(tree(c.stopB, c.stopA), graphKinds{Deps: true}, lang.CapabilityMatrix{})
		r, err := depgraph.Closure(b.g, []string{"f:s.py"}, depgraph.WalkOptions{Reverse: true, Depth: 2})
		if err != nil {
			t.Fatal(err)
		}
		if r.Complete != c.complete || b.treeComplete(r.Stoppers) != c.tree {
			t.Errorf("%s: complete %v tree %v, want %v %v (%+v)", c.name, r.Complete, b.treeComplete(r.Stoppers), c.complete, c.tree, r.Stoppers)
		}
		if c.stopper != "" && (len(r.Stoppers) != 1 || r.Stoppers[0].ID != c.stopper) {
			t.Errorf("%s: stoppers %+v, want %s", c.name, r.Stoppers, c.stopper)
		}
	}
}

// On seeded random graphs, the split of LX-40d r2. Scalar: each view's
// complete and stoppers equal those of the same graph with the stop directions
// frozen as commit 1 gave them (only order-unmodelled outward), so the class
// table never moves a scalar answer. Tree: tree_complete is true exactly when
// every stop of every stopper has a code classed cannot, and complete implies
// it, in every view. A reverse closure and a cycle search can now read
// complete false and tree_complete true (an outside-tree stopper alone); the
// test fails unless that case occurs.
func TestTreeCompleteInvariantsOnRandomGraphs(t *testing.T) {
	codes := make([]string, 0, len(graphStopCodes))
	for _, row := range graphStopCodes {
		codes = append(codes, row.Code)
	}
	commitOneOutward := map[string]bool{"order-unmodelled": true}
	type scalar struct {
		complete bool
		stoppers string
	}
	key := func(complete bool, ss []depgraph.Stopper) scalar {
		var b strings.Builder
		for _, s := range ss {
			b.WriteString(s.ID + "=")
			for _, st := range s.Stops {
				b.WriteString(st.Code + ":" + strconv.Itoa(st.Line) + ":" + strconv.FormatBool(st.Outward) + ",")
			}
			b.WriteString(";")
		}
		return scalar{complete, b.String()}
	}
	split := 0
	for i := range 2000 {
		rng := rand.New(rand.NewPCG(0x4C58040D, uint64(i)))
		n := 2 + rng.IntN(7)
		id := func(k int) string { return "f:" + string(rune('a'+k)) }
		var g, g1 depgraph.Digraph
		for k := range n {
			node := depgraph.Node{ID: id(k)}
			node1 := depgraph.Node{ID: id(k)}
			for range rng.IntN(3) {
				if rng.IntN(2) == 0 {
					code := codes[rng.IntN(len(codes))]
					node.Stops = append(node.Stops, depgraph.Stop{Code: code, Line: k, Outward: !stopInward(code)})
					node1.Stops = append(node1.Stops, depgraph.Stop{Code: code, Line: k, Outward: commitOneOutward[code]})
				}
			}
			if rng.IntN(8) > 0 { // sometimes a node stays unread
				g.Nodes = append(g.Nodes, node)
				g1.Nodes = append(g1.Nodes, node1)
			}
		}
		for range rng.IntN(2 * n) {
			a := depgraph.Arc{From: id(rng.IntN(n)), To: id(rng.IntN(n)), Kind: "deps", Line: 1}
			g.Arcs = append(g.Arcs, a)
			g1.Arcs = append(g1.Arcs, a)
		}
		seed := []string{id(rng.IntN(n))}
		for _, depth := range []int{0, 1, 2, 3} {
			for _, rev := range []bool{false, true} {
				opts := depgraph.WalkOptions{Reverse: rev, Depth: depth}
				r, err := depgraph.Closure(g, seed, opts)
				if err != nil {
					t.Fatal(err)
				}
				r1, err := depgraph.Closure(g1, seed, opts)
				if err != nil {
					t.Fatal(err)
				}
				if key(r.Complete, r.Stoppers) != key(r1.Complete, r1.Stoppers) {
					t.Fatalf("graph %d depth %d reverse %v: scalar answer %+v, commit 1's %+v", i, depth, rev, key(r.Complete, r.Stoppers), key(r1.Complete, r1.Stoppers))
				}
				tc := tableOnly.treeComplete(r.Stoppers)
				if r.Complete && !tc {
					t.Fatalf("graph %d depth %d reverse %v: complete without tree_complete", i, depth, rev)
				}
				if tc != allCannot(r.Stoppers) {
					t.Fatalf("graph %d depth %d reverse %v: tree_complete %v disagrees with the classes", i, depth, rev, tc)
				}
				if rev && tc && !r.Complete {
					split++
				}
			}
		}
		s, err := depgraph.StronglyConnected(g, nil)
		if err != nil {
			t.Fatal(err)
		}
		s1, err := depgraph.StronglyConnected(g1, nil)
		if err != nil {
			t.Fatal(err)
		}
		if key(s.Complete, s.Stoppers) != key(s1.Complete, s1.Stoppers) {
			t.Fatalf("graph %d: cycles scalar answer differs from commit 1's", i)
		}
		if tc := tableOnly.treeComplete(s.Stoppers); (s.Complete && !tc) || tc != allCannot(s.Stoppers) {
			t.Fatalf("graph %d: cycles tree_complete %v complete %v", i, tc, s.Complete)
		}
		if tableOnly.treeComplete(s.Stoppers) && !s.Complete {
			split++
		}
		to := id(rng.IntN(n))
		p, err := depgraph.ShortestPath(g, seed[0], to, nil)
		if err != nil {
			t.Fatal(err)
		}
		p1, err := depgraph.ShortestPath(g1, seed[0], to, nil)
		if err != nil {
			t.Fatal(err)
		}
		if key(p.Complete, p.Stoppers) != key(p1.Complete, p1.Stoppers) {
			t.Fatalf("graph %d: paths scalar answer differs from commit 1's", i)
		}
		if tc := tableOnly.treeComplete(p.Stoppers); (p.Complete && !tc) || tc != allCannot(p.Stoppers) {
			t.Fatalf("graph %d: paths tree_complete %v complete %v", i, tc, p.Complete)
		}
	}
	if split == 0 {
		t.Fatal("no reverse or cycle answer read complete false and tree_complete true")
	}
}

// tableOnly reads classes from the table alone: a graphBuild that read no
// dependency, so no file is refused or explained for the tree (K401).
var tableOnly = &graphBuild{}

// tableClassMay is the table's class of one code, written out apart from the
// adapter: an unclassed code is may.
func tableClassMay(code string) bool {
	row, ok := graphStopClass[code]
	return !ok || row.Class != classCannot
}

// allCannot is the table's reading of a stopper list, written out apart from
// treeComplete: every stop of every stopper has a code classed cannot.
func allCannot(ss []depgraph.Stopper) bool {
	for _, s := range ss {
		for _, st := range s.Stops {
			if row, ok := graphStopClass[st.Code]; !ok || row.Class != classCannot {
				return false
			}
		}
	}
	return true
}

// The verbs print tree_complete beside complete, each stopper's class, and the
// DOT picture a tree_complete comment line after deps_kinds.
func TestGraphVerbsReportTreeComplete(t *testing.T) {
	type doc struct {
		Complete     bool `json:"complete"`
		TreeComplete bool `json:"tree_complete"`
		Stoppers     []struct {
			ID    string `json:"id"`
			Class string `json:"class"`
		} `json:"stoppers"`
	}
	for _, c := range []struct {
		args           []string
		complete, tree bool
	}{
		{[]string{"closure", "-root", tsconfigRoot, "-deps-kinds", "import", "src/a.ts"}, true, true},
		{[]string{"closure", "-root", tsconfigRoot, "-reverse", "src/b.ts"}, false, false},
		{[]string{"cycles", "-root", tsconfigRoot}, false, false},
		{[]string{"paths", "-root", tsconfigRoot, "-deps-kinds", "import", "src/a.ts", "src/b.ts"}, true, true},
	} {
		out, errw, code := runGraph(t, c.args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", c.args, code, errw)
		}
		var d doc
		if err := json.Unmarshal([]byte(out), &d); err != nil {
			t.Fatal(err)
		}
		if d.Complete != c.complete || d.TreeComplete != c.tree {
			t.Errorf("%v: complete %v tree_complete %v, want %v %v", c.args, d.Complete, d.TreeComplete, c.complete, c.tree)
		}
		for _, s := range d.Stoppers {
			if s.Class != "may" {
				t.Errorf("%v: stopper %s class %q, want may", c.args, s.ID, s.Class)
			}
		}
	}
	out, _, _ := runGraph(t, "closure", "-root", tsconfigRoot, "-format", "dot", "-deps-kinds", "import", "src/a.ts")
	if !strings.HasPrefix(out, "// deps_kinds=import\n// tree_complete=true\n// complete=true") {
		t.Errorf("DOT header: %q", strings.SplitN(out, "\n", 4))
	}
	if err := checkDOT(out); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// K405 and the Q2 differential, through the CLI over the outside-tree fixture
// (b.py imports a.py; each imports only names the Python reader proved outside
// the tree). The scalar answer of every verb is the one commit 1 (complete_kinds
// certification alone) gives: complete and each stopper's stops, inward flags
// included, are pinned from that commit's binary. In particular a reverse
// closure and a cycle search still stop on an outside-tree stop (F28-R3 and
// F33-R2 keep the scalar answers apart from F31-R4). The F40-R4 table class
// (outside-tree cannot) reaches only tree_complete and each stopper's class:
// every answer here reads tree_complete true and every stopper cannot. The
// goldens graph-closure-outsidetree.json, .dot and graph-paths-outsidetree.json
// pin the forward bytes.
func TestGraphVerbsOutsideTreeScalarEqualsCommitOne(t *testing.T) {
	type doc struct {
		Complete     bool  `json:"complete"`
		TreeComplete *bool `json:"tree_complete"`
		Stoppers     []struct {
			ID    string `json:"id"`
			Class string `json:"class"`
			Stops []struct {
				Code   string `json:"code"`
				Line   int    `json:"line"`
				Inward bool   `json:"inward"`
			} `json:"stops"`
		} `json:"stoppers"`
	}
	// Each stopper is written id=code:line:inward, stops in output order.
	a, b := "f:a.py=outside-tree:1:true", "f:b.py=outside-tree:2:true"
	for _, c := range []struct {
		args     []string
		complete bool     // commit 1
		stoppers []string // commit 1
	}{
		{[]string{"closure", "-root", outsideTreeRoot, "b.py"}, false, []string{a, b}},
		{[]string{"closure", "-root", outsideTreeRoot, "a.py"}, false, []string{a}},
		{[]string{"closure", "-root", outsideTreeRoot, "-reverse", "a.py"}, true, nil},
		{[]string{"closure", "-root", outsideTreeRoot, "-reverse", "b.py"}, false, []string{a}},
		{[]string{"closure", "-root", outsideTreeRoot, "-reverse", "-depth", "1", "b.py"}, false, []string{a}},
		{[]string{"cycles", "-root", outsideTreeRoot}, false, []string{a, b}},
		{[]string{"paths", "-root", outsideTreeRoot, "b.py", "a.py"}, false, []string{a, b}},
		{[]string{"paths", "-root", outsideTreeRoot, "a.py", "b.py"}, false, []string{a}},
	} {
		out, errw, code := runGraph(t, c.args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", c.args, code, errw)
		}
		var d doc
		if err := json.Unmarshal([]byte(out), &d); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, s := range d.Stoppers {
			var stops []string
			for _, st := range s.Stops {
				stops = append(stops, st.Code+":"+strconv.Itoa(st.Line)+":"+strconv.FormatBool(st.Inward))
			}
			got = append(got, s.ID+"="+strings.Join(stops, ","))
			if s.Class != classCannot {
				t.Errorf("%v: stopper %s class %q, want cannot (F40-R4)", c.args, s.ID, s.Class)
			}
		}
		if d.Complete != c.complete || !slices.Equal(got, c.stoppers) {
			t.Errorf("%v: complete %v stoppers %v, want commit 1's %v %v", c.args, d.Complete, got, c.complete, c.stoppers)
		}
		if d.TreeComplete == nil || !*d.TreeComplete {
			t.Errorf("%v: tree_complete %v, want true (every stopper cannot)", c.args, d.TreeComplete)
		}
	}
	out, _, _ := runGraph(t, "closure", "-root", outsideTreeRoot, "-format", "dot", "b.py")
	if !strings.Contains(out, "// tree_complete=true\n// complete=false") {
		t.Errorf("DOT header: %q", strings.SplitN(out, "\n", 4))
	}
}

// K401: an incomplete read with complete_kinds and no unknowns belongs
// to a kind-scoped dialect. LX-73g Go reads carrying complete_kinds have
// membership unknowns classed may. Under the load arcs and under every kind,
// a fixture is refused for the tree exactly when the scalar rule adds
// unmeasured-reader, and no read is marked explained (F75-R2).
func TestDepsKindScopedDialectPinnedByReader(t *testing.T) {
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	scoped := map[string]bool{}
	outside := 0
	markedGo := 0
	for _, root := range []string{jsonRequireRoot, tsconfigRoot, graphRoot, outsideTreeRoot, filepath.Join("testdata", "graph-pyinit"), filepath.Join("testdata", "graph-go-kind-complete")} {
		repo := os.DirFS(root)
		var inputs []deps.Input
		if err := fs.WalkDir(repo, ".", func(p string, e fs.DirEntry, err error) error {
			if err == nil && e.Type().IsRegular() {
				inputs = append(inputs, deps.Input{Path: p})
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		files, _ := reader.ReadFiles(context.Background(), repo, inputs)
		for _, kinds := range []graphKinds{{Deps: true}, {Deps: true, DepsKinds: depsKindNames}, {Deps: true, DepsKinds: []string{"embed", "import"}}} {
			b := newGraphBuild()
			b.kinds = kinds
			b.addDeps(files)
			for _, fd := range files {
				id := "f:" + fd.Path
				_, reason := commitOneDepsStops(fd, kinds.followedDepsKinds())
				if fd.Dialect == "go" && len(fd.CompleteKinds) != 0 && len(fd.Unknowns) > 0 {
					certified := slices.Equal(kinds.DepsKinds, []string{"embed", "import"})
					if hasStop := len(b.nodes[id]) != 0; hasStop == certified {
						t.Errorf("%s/%s: marked Go stop=%v, covered by the import and embed scope=%v", root, fd.Path, hasStop, certified)
					}
				}
				_, explained := b.treeExplained[stopKey(id, "unmeasured-reader", 0)]
				if b.treeRefused[id] != (reason != "") || explained {
					t.Errorf("%s/%s followed %v: tree refused %v explained %v, commit 1's unmeasured-reader stop %v: %+v",
						root, fd.Path, kinds.followedDepsKinds(), b.treeRefused[id], explained, reason != "", fd)
				}
			}
		}
		for _, fd := range files {
			if slices.ContainsFunc(fd.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownOutsideTree }) {
				outside++
			}
			if fd.Complete || fd.CompleteKinds == nil {
				continue
			}
			if len(fd.Unknowns) > 0 {
				if fd.Dialect != "go" || slices.ContainsFunc(fd.Unknowns, func(u deps.Unknown) bool { return !stopClassMay(string(u.Code)) }) {
					t.Errorf("%s/%s: invalid kind-complete evidence with unknowns: %+v", root, fd.Path, fd)
				}
				markedGo++
				continue
			}
			scoped[fd.Dialect] = true
			if !depsKindScopedDialect(fd.Dialect) {
				t.Errorf("%s/%s: dialect %q reads complete false with complete_kinds %v, but depsKindScopedDialect does not name it",
					root, fd.Path, fd.Dialect, fd.CompleteKinds)
			}
		}
	}
	if !scoped["json"] {
		t.Fatalf("the fixtures produced no kind-scoped JSON read: %v", scoped)
	}
	if markedGo == 0 {
		t.Fatal("the fixtures produced no kind-complete Go read with unknowns")
	}
	if outside == 0 {
		t.Fatal("the fixtures produced no outside-tree read")
	}
}

func TestGoScopedCompletenessMembershipStopsAreMay(t *testing.T) {
	for _, code := range []deps.UnknownCode{
		deps.UnknownUnsupportedConstruct, deps.UnknownParseError,
		deps.UnknownMissingConfig, deps.UnknownReadLimit,
	} {
		if !stopClassMay(string(code)) || !stopInward(string(code)) {
			t.Errorf("Go membership stop %q must count inward and be classed may", code)
		}
	}
}

// K405: soundness, not the definition. On seeded random graphs, add hidden
// arcs the readers did not see, as the class table allows them: a node with a
// stop classed may (or an unread node) may hide an arc to any tree node, a
// node whose stops are all classed cannot hides arcs only to nodes outside the
// tree. The graph carries the scalar directions (commit 1's), as the adapter
// builds it. When
// the visible answer reads tree_complete, its tree nodes equal the tree nodes
// of the same walk over the true graph (visible plus hidden), forward and
// reverse, bounded and unbounded (a reported depth is only an upper bound, so
// depths are not compared); a found path's length is the true shortest.
func TestTreeCompleteIsSoundOnRandomHiddenArcs(t *testing.T) {
	codes := make([]string, 0, len(graphStopCodes))
	for _, row := range graphStopCodes {
		codes = append(codes, row.Code)
	}
	treeNodes := func(r depgraph.Reach) []string {
		var out []string
		for _, n := range r.Nodes {
			if strings.HasPrefix(n.ID, "f:") {
				out = append(out, n.ID)
			}
		}
		return out
	}
	checked := 0
	for i := range 3000 {
		rng := rand.New(rand.NewPCG(0x4C58405, uint64(i)))
		n := 2 + rng.IntN(7)
		id := func(k int) string { return "f:" + string(rune('a'+k)) }
		var g depgraph.Digraph
		inGraph := map[string]bool{}
		inward := map[string]bool{}
		for k := range n {
			node := depgraph.Node{ID: id(k)}
			for range rng.IntN(3) {
				if rng.IntN(2) == 0 {
					code := codes[rng.IntN(len(codes))]
					node.Stops = append(node.Stops, depgraph.Stop{Code: code, Outward: !stopInward(code)})
					inward[node.ID] = inward[node.ID] || tableClassMay(code)
				}
			}
			if rng.IntN(8) > 0 {
				g.Nodes = append(g.Nodes, node)
				inGraph[node.ID] = true
			}
		}
		for range rng.IntN(2 * n) {
			a := depgraph.Arc{From: id(rng.IntN(n)), To: id(rng.IntN(n)), Kind: "deps", Line: 1}
			g.Arcs = append(g.Arcs, a)
			for _, e := range []string{a.From, a.To} {
				if !slices.ContainsFunc(g.Nodes, func(nd depgraph.Node) bool { return nd.ID == e }) {
					inward[e] = true // unread: implicit not-read
				}
				inGraph[e] = true
			}
		}
		truth := depgraph.Digraph{Nodes: slices.Clone(g.Nodes), Arcs: slices.Clone(g.Arcs)}
		for k := range n {
			from := id(k)
			if !inGraph[from] {
				continue
			}
			hasStop := inward[from] || slices.ContainsFunc(g.Nodes, func(nd depgraph.Node) bool { return nd.ID == from && len(nd.Stops) > 0 })
			if !hasStop {
				continue
			}
			for range rng.IntN(3) {
				to := "x:" + string(rune('a'+rng.IntN(3)))
				if inward[from] {
					to = id(rng.IntN(n))
				}
				truth.Arcs = append(truth.Arcs, depgraph.Arc{From: from, To: to, Kind: "deps", Line: 2})
			}
		}
		seed := []string{id(rng.IntN(n))}
		for _, depth := range []int{0, 1, 2, 3} {
			for _, rev := range []bool{false, true} {
				opts := depgraph.WalkOptions{Reverse: rev, Depth: depth}
				r, err := depgraph.Closure(g, seed, opts)
				if err != nil {
					t.Fatal(err)
				}
				if !tableOnly.treeComplete(r.Stoppers) {
					continue
				}
				checked++
				tr, err := depgraph.Closure(truth, seed, opts)
				if err != nil {
					t.Fatal(err)
				}
				if got, want := treeNodes(r), treeNodes(tr); !slices.Equal(got, want) {
					t.Fatalf("graph %d depth %d reverse %v: tree_complete but tree nodes %v, true %v", i, depth, rev, got, want)
				}
			}
		}
		to := id(rng.IntN(n))
		p, err := depgraph.ShortestPath(g, seed[0], to, nil)
		if err != nil {
			t.Fatal(err)
		}
		if tableOnly.treeComplete(p.Stoppers) {
			tp, err := depgraph.ShortestPath(truth, seed[0], to, nil)
			if err != nil {
				t.Fatal(err)
			}
			if p.Found != tp.Found || len(p.Arcs) != len(tp.Arcs) {
				t.Fatalf("graph %d: tree_complete path found %v len %d, true found %v len %d", i, p.Found, len(p.Arcs), tp.Found, len(tp.Arcs))
			}
		}
	}
	if checked < 1000 {
		t.Fatalf("only %d tree-complete answers were checked", checked)
	}
}

// K422: LX-56 gives a Python file implied import arcs to its own package
// initializers. The graph follows them as ordinary import arcs, so a parent
// initializer's inward stop reaches every member's forward closure: the member
// reads neither complete nor tree complete although its own only stop is the
// cannot-classed outside-tree. The reverse closure of the initializer holds the
// package's members and is complete.
func TestGraphFollowsImpliedInitializerArcs(t *testing.T) {
	root := filepath.Join("testdata", "graph-pyinit")
	type doc struct {
		Nodes []struct {
			ID string `json:"id"`
		} `json:"nodes"`
		Arcs []struct {
			From   string `json:"from"`
			To     string `json:"to"`
			Detail string `json:"detail"`
		} `json:"arcs"`
		Complete     bool `json:"complete"`
		TreeComplete bool `json:"tree_complete"`
		Stoppers     []struct {
			ID    string `json:"id"`
			Class string `json:"class"`
		} `json:"stoppers"`
	}
	read := func(args ...string) doc {
		t.Helper()
		out, errw, code := runGraph(t, args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, errw)
		}
		var d doc
		if err := json.Unmarshal([]byte(out), &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	ids := func(d doc) []string {
		var s []string
		for _, n := range d.Nodes {
			s = append(s, n.ID)
		}
		return s
	}
	all := []string{"f:pkg/__init__.py", "f:pkg/sub/__init__.py", "f:pkg/sub/leaf.py"}
	fwd := read("closure", "-root", root, "pkg/sub/leaf.py")
	if got := ids(fwd); !slices.Equal(got, all) {
		t.Fatalf("forward closure nodes %v, want %v", got, all)
	}
	arcs := map[string]bool{}
	for _, a := range fwd.Arcs {
		arcs[a.From+" -> "+a.To+" "+a.Detail] = true
	}
	for _, want := range []string{"f:pkg/sub/leaf.py -> f:pkg/__init__.py import", "f:pkg/sub/leaf.py -> f:pkg/sub/__init__.py import",
		"f:pkg/sub/__init__.py -> f:pkg/__init__.py import"} {
		if !arcs[want] {
			t.Errorf("forward closure lacks the implied arc %s: %v", want, arcs)
		}
	}
	if fwd.Complete || fwd.TreeComplete {
		t.Errorf("forward closure: complete %v tree_complete %v, want false false (the parent initializer's dynamic import may name a tree file)",
			fwd.Complete, fwd.TreeComplete)
	}
	classes := map[string]string{}
	for _, s := range fwd.Stoppers {
		classes[s.ID] = s.Class
	}
	if classes["f:pkg/__init__.py"] != classMay || classes["f:pkg/sub/leaf.py"] != classCannot {
		t.Errorf("forward stoppers %v, want pkg/__init__.py may and pkg/sub/leaf.py cannot", classes)
	}
	rev := read("closure", "-root", root, "-reverse", "pkg/__init__.py")
	if got := ids(rev); !slices.Equal(got, all) || !rev.Complete || !rev.TreeComplete {
		t.Errorf("reverse closure: nodes %v complete %v tree_complete %v, want %v true true", got, rev.Complete, rev.TreeComplete, all)
	}
}
