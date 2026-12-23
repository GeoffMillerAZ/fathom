package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func diffTree(t *testing.T, files map[string]string, kinds Kinds) Tree {
	t.Helper()
	repo, err := os.OpenRoot(writeTree(t, files))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	tree, err := ReadTree(context.Background(), repo, ReadOptions{Kinds: kinds, Limits: defaultLimits(), Reader: reader})
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func depsGraph(tree Tree, kinds Kinds) *Graph {
	return BuildGraph(tree, kinds, lang.CapabilityMatrix{})
}

func mustDiff(t *testing.T, before, after *Graph) GraphDelta {
	t.Helper()
	d, err := DiffGraphs(before, after)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// graphSets reads the nodes and arcs from the frozen graph, not from the maps
// the diff reads.
func graphSets(b *Graph) (nodes map[string]bool, arcs map[ArcOut]bool) {
	nodes, arcs = map[string]bool{}, map[ArcOut]bool{}
	for _, n := range b.g.Nodes {
		nodes[n.ID] = true
	}
	for _, a := range b.ArcsOut(b.g.Arcs) {
		a.Line = 0
		arcs[a] = true
	}
	return nodes, arcs
}

// checkApply applies the diff of two graphs to the first and wants the second.
func checkApply(t *testing.T, before, after *Graph) GraphDelta {
	t.Helper()
	d := mustDiff(t, before, after)
	nodes, arcs := graphSets(before)
	for _, n := range d.Nodes {
		if nodes[n.ID] != (n.Side == SideOld) {
			t.Errorf("node row does not apply: %+v", n)
		}
		if nodes[n.ID] = true; n.Side == SideOld {
			delete(nodes, n.ID)
		}
	}
	for _, a := range d.Arcs {
		key := a.ArcOut
		key.Line = 0
		if arcs[key] != (a.Side == SideOld) {
			t.Errorf("arc row does not apply: %+v", a)
		}
		if arcs[key] = true; a.Side == SideOld {
			delete(arcs, key)
		}
	}
	wantNodes, wantArcs := graphSets(after)
	if !reflect.DeepEqual(nodes, wantNodes) || !reflect.DeepEqual(arcs, wantArcs) {
		t.Errorf("applied graph differs: %v %v, want %v %v", nodes, arcs, wantNodes, wantArcs)
	}
	return d
}

// seededFiles is a random tree of Go, Python and JavaScript files.
func seededFiles(rng *rand.Rand) map[string]string {
	files := map[string]string{"go.mod": "module example.com/m\n\ngo 1.24\n"}
	for i := range 5 {
		if rng.IntN(4) > 0 {
			src := fmt.Sprintf("package p%d\n%s", i, strings.Repeat("\n", rng.IntN(3)))
			for j := range 5 {
				if j != i && rng.IntN(3) == 0 {
					src += fmt.Sprintf("import _ \"example.com/m/p%d\"\n", j)
				}
			}
			files[fmt.Sprintf("p%d/a.go", i)] = src
		}
		if rng.IntN(4) > 0 {
			src := ""
			for j := range 5 {
				if j != i && rng.IntN(3) == 0 {
					src += fmt.Sprintf("require('./m%d.js')\n", j)
				}
			}
			if rng.IntN(5) == 0 {
				src += "require(process.argv[2])\n"
			}
			files[fmt.Sprintf("web/m%d.js", i)] = src
		}
		if rng.IntN(4) > 0 {
			files[fmt.Sprintf("app/n%d.py", i)] = fmt.Sprintf("import os\nfrom app import n%d\n", rng.IntN(5))
		}
	}
	return files
}

func TestDiffGraphsAppliesOnSeededPairs(t *testing.T) {
	kinds := Kinds{Deps: true}
	rows := map[string]int{}
	for seed := range uint64(25) {
		rng := rand.New(rand.NewPCG(seed, 30))
		before := depsGraph(diffTree(t, seededFiles(rng), kinds), kinds)
		after := depsGraph(diffTree(t, seededFiles(rng), kinds), kinds)
		d := checkApply(t, before, after)
		for _, a := range d.Arcs {
			rows[a.Change]++
		}
		one, _ := json.Marshal(d)
		if two, _ := json.Marshal(mustDiff(t, before, after)); string(one) != string(two) {
			t.Fatal("the delta is not the same on a second run")
		}
		if self := mustDiff(t, before, before); len(self.Nodes)+len(self.Arcs) != 0 {
			t.Fatalf("seed %d: a graph differs from itself: %+v", seed, self)
		}
	}
	for _, change := range []string{GraphAdded, GraphRemoved, GraphUnknown} {
		if rows[change] == 0 {
			t.Errorf("no seeded pair has an arc that reads %s: %v", change, rows)
		}
	}
}

// degrade hides files and one folder of a tree, as a limit or a failed read
// would.
func degrade(tree Tree, rng *rand.Rand) Tree {
	out := tree
	out.Deps, out.Inventory, out.Skipped = nil, nil, slices.Clone(tree.Skipped)
	folder := []string{"app", "web", "p1", "none"}[rng.IntN(4)]
	if folder != "none" {
		out.Skipped = append(out.Skipped, view.TreeSkip{Path: folder, Reason: "unreadable", Subtree: true})
	}
	for _, p := range tree.Inventory {
		if path.Dir(p) != folder {
			out.Inventory = append(out.Inventory, p)
		}
	}
	for _, fd := range tree.Deps {
		switch {
		case path.Dir(fd.Path) == folder:
		case rng.IntN(4) == 0:
			out.Skipped = append(out.Skipped, view.TreeSkip{Path: fd.Path, Reason: "byte-limit"})
		default:
			out.Deps = append(out.Deps, fd)
		}
	}
	return out
}

// TestDiffGraphsUnreadIsNotRemoved hides part of the new tree. No row may say
// that something the whole new tree holds was removed, nor added when the sides
// are swapped.
func TestDiffGraphsUnreadIsNotRemoved(t *testing.T) {
	unknown := 0
	for _, kinds := range []Kinds{{Deps: true}, {Deps: true, DepsKinds: []string{"import"}}} {
		for seed := range uint64(25) {
			rng := rand.New(rand.NewPCG(seed, 31))
			before := depsGraph(diffTree(t, seededFiles(rng), kinds), kinds)
			whole := diffTree(t, seededFiles(rng), kinds)
			nodes, arcs := graphSets(depsGraph(whole, kinds))
			partly := depsGraph(degrade(whole, rng), kinds)
			for _, pair := range [2]struct {
				d       GraphDelta
				decided string
			}{{checkApply(t, before, partly), GraphRemoved}, {checkApply(t, partly, before), GraphAdded}} {
				for _, n := range pair.d.Nodes {
					if n.Change == pair.decided && nodes[n.ID] {
						t.Errorf("seed %d: %+v is in the whole tree", seed, n)
					}
				}
				for _, a := range pair.d.Arcs {
					key := a.ArcOut
					key.Line = 0
					if a.Change == pair.decided && arcs[key] {
						t.Errorf("seed %d: %+v is in the whole tree", seed, a)
					}
					if a.Change == GraphUnknown {
						unknown++
					}
					if (a.Change == GraphUnknown) != (len(a.Reasons) > 0) {
						t.Errorf("seed %d: reasons do not match the change: %+v", seed, a)
					}
				}
			}
		}
	}
	if unknown == 0 {
		t.Error("no arc reads unknown")
	}

	// The folder node stands only because its side could not read the folder.
	// The other tree is vouched, holds the folder and has no node for it.
	kinds := Kinds{Deps: true, DepsKinds: []string{"import"}}
	tree := diffTree(t, map[string]string{"app/a.js": "", "b.js": ""}, kinds)
	whole := depsGraph(tree, kinds)
	tree.Inventory = []string{"b.js"}
	tree.Deps = slices.DeleteFunc(slices.Clone(tree.Deps), func(fd deps.FileDeps) bool { return fd.Path != "b.js" })
	tree.Skipped = []view.TreeSkip{{Path: "app", Reason: "unreadable", Subtree: true}}
	partly := depsGraph(tree, kinds)
	if d := mustDiff(t, whole, whole); d.Coverage[0].State != coverage.Vouched {
		t.Fatalf("the whole tree is not vouched: %+v", d.Coverage)
	}
	for _, d := range []GraphDelta{checkApply(t, partly, whole), checkApply(t, whole, partly)} {
		at := slices.IndexFunc(d.Nodes, func(n NodeChange) bool { return n.ID == "d:app/" })
		if at < 0 || d.Nodes[at].Change != GraphUnknown || !slices.Equal(d.Nodes[at].Reasons, []coverage.Code{"unreadable"}) {
			t.Errorf("an unread folder is decided: %+v", d.Nodes)
		}
	}
}

func TestDiffGraphsCoverageIsTheMeet(t *testing.T) {
	kinds := Kinds{Deps: true, DepsKinds: []string{"import"}}
	graph := func(files map[string]string) *Graph { return depsGraph(diffTree(t, files, kinds), kinds) }
	whole := graph(map[string]string{"a.js": "require('./b.js')\n", "b.js": ""})
	moved := graph(map[string]string{"a.js": "\n\nrequire('./b.js')\n", "b.js": ""})
	other := graph(map[string]string{"a.js": "", "b.js": ""})
	open := graph(map[string]string{"a.js": "require(process.argv[2])\n", "b.js": ""})
	state := func(x, y *Graph) coverage.State {
		d := mustDiff(t, x, y)
		if len(d.Coverage) != 1 || d.Coverage[0].Family != "import" || d.Coverage[0].Scope != coverage.ScopeTree {
			t.Fatalf("coverage: %+v", d.Coverage)
		}
		return d.Coverage[0].State
	}
	if got := state(whole, other); got != coverage.Vouched {
		t.Errorf("both sides vouched reads %s", got)
	}
	for _, pair := range [][2]*Graph{{whole, open}, {open, whole}, {open, open}} {
		if got := state(pair[0], pair[1]); got == coverage.Vouched {
			t.Error("reads vouched with an unread side")
		}
	}
	if d := mustDiff(t, whole, moved); len(d.Nodes)+len(d.Arcs) != 0 {
		t.Errorf("a moved line is a change: %+v", d)
	}
	if d := mustDiff(t, whole, other); len(d.Arcs) != 1 || d.Arcs[0].Change != GraphRemoved || d.Arcs[0].Line != 1 {
		t.Errorf("arcs: %+v", d.Arcs)
	}
	d := mustDiff(t, whole, open)
	if len(d.Arcs) != 1 || d.Arcs[0].Change != GraphUnknown || !slices.Contains(d.Arcs[0].Reasons, coverage.CodeDynamicImport) {
		t.Errorf("arcs: %+v", d.Arcs)
	}
}

func TestDiffGraphsWithoutCoverageRecords(t *testing.T) {
	kinds := Kinds{Order: true}
	graph := func(jobs ...string) *Graph {
		fr := view.FileResult{Path: "ci.yml", Result: lang.Result{Dialect: "github-actions"}}
		for i, job := range jobs {
			fr.Result.Symbols = append(fr.Result.Symbols, lang.Symbol{Key: job, Line: i + 1, EndLine: i + 1})
		}
		return depsGraph(Tree{Inventory: []string{"ci.yml"}, Results: []view.FileResult{fr}}, kinds)
	}
	d := checkApply(t, graph("a", "b"), graph("a"))
	if len(d.Nodes) != 1 || d.Nodes[0].Change != GraphUnknown || len(d.Arcs) != 1 || d.Arcs[0].Change != GraphUnknown {
		t.Errorf("a symbol has no record, so it is unknown: %+v", d)
	}
	d = checkApply(t, graph("a"), depsGraph(Tree{}, kinds))
	for _, n := range d.Nodes {
		if n.Change != GraphRemoved {
			t.Errorf("the file is gone: %+v", n)
		}
	}
	if d.Coverage[0].State != coverage.Unvouched {
		t.Errorf("coverage: %+v", d.Coverage)
	}
	if _, err := DiffGraphs(graph("a"), depsGraph(Tree{}, Kinds{Deps: true})); err == nil {
		t.Error("two graphs of other kinds compare")
	}
}

// An outside-tree ground hides no tree file but names something outside, so it
// may hide an external and not a file.
func TestDiffGraphsOutsideTreeHidesAnExternal(t *testing.T) {
	kinds := Kinds{Deps: true, DepsKinds: []string{"import"}}
	graph := func(fd deps.FileDeps) *Graph {
		fd.Path, fd.Dialect, fd.Measured = "a.py", "python", true
		return depsGraph(Tree{Inventory: []string{"a.py", "b.py"}, Deps: []deps.FileDeps{fd, {Path: "b.py", Dialect: "python", Measured: true, Complete: true}}}, kinds)
	}
	before := graph(deps.FileDeps{Complete: true, Edges: []deps.Edge{
		{To: "b.py", Kind: deps.KindImport, Resolution: deps.ResolvedFile, Line: 1},
		{To: "lib", Kind: deps.KindImport, Resolution: deps.ResolvedExternal, Line: 2},
	}})
	changes := func(d GraphDelta) string {
		out := ""
		for _, a := range d.Arcs {
			out += a.To + " " + a.Change + ","
		}
		for _, n := range d.Nodes {
			out += n.ID + " " + n.Change + ","
		}
		return out
	}
	after := graph(deps.FileDeps{Unknowns: []deps.Unknown{{Code: deps.UnknownOutsideTree, Line: 2}}})
	if got, want := changes(checkApply(t, before, after)), "f:b.py removed,x:lib unknown,x:lib unknown,"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got, want := changes(checkApply(t, before, graph(deps.FileDeps{Complete: true, CompleteKinds: []deps.Kind{deps.KindImport}}))), "f:b.py removed,x:lib removed,x:lib removed,"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
