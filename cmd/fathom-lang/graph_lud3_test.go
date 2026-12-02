package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// F1: a trusted Go import of the toolchain (GOD-2a ResolvedRuntime) is a known
// dependency. It stays in the graph as a terminal node with its import arc.
func TestGraphKeepsGoRuntimeImportAsTerminalNode(t *testing.T) {
	tree := graphTree{Inventory: []string{"main.go"}, Deps: []deps.FileDeps{{
		Path: "main.go", Trusted: true, Edges: []deps.Edge{
			{Kind: deps.KindImport, To: "go:net/http", Resolution: deps.ResolvedRuntime, Line: 3},
		},
	}}}
	b := buildGraph(tree, graphKinds{Deps: true}, lang.CapabilityMatrix{})
	if _, ok := nodeByID(b.g, "x:go:net/http"); !ok || !hasArc(b.g, "f:main.go", "x:go:net/http", "deps") {
		t.Fatalf("runtime target dropped: nodes %+v arcs %+v", b.g.Nodes, b.g.Arcs)
	}
	if n, _ := nodeByID(b.g, "x:go:net/http"); len(n.Stops) != 0 {
		t.Errorf("a runtime package is terminal and known: %+v", n)
	}
}

func TestClosureShowsGoRuntimeImportInJSONAndDOT(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"go.mod":  "module example.org/control\n\ngo 1.22\n",
		"main.go": "package main\n\nimport \"net/http\"\n\nvar _ = http.StatusOK\n",
	})
	out, errw, code := runGraph(t, "closure", "-root", dir, "-trust-unmeasured", "go", "main.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	d := decodeGraph(t, out)
	if !slices.Contains(d.nodeIDs(), "x:go:net/http") {
		t.Fatalf("runtime node missing from JSON: %v", d.nodeIDs())
	}
	found := false
	for _, a := range d.Arcs {
		found = found || (a.From == "f:main.go" && a.To == "x:go:net/http" && a.Detail == "import")
	}
	if !found {
		t.Errorf("runtime import arc missing: %+v", d.Arcs)
	}
	dot, errw, code := runGraph(t, "closure", "-root", dir, "-trust-unmeasured", "go", "-format", "dot", "main.go")
	if code != 0 || !strings.Contains(dot, `"x:go:net/http"`) || !strings.Contains(dot, `"f:main.go" -> "x:go:net/http"`) {
		t.Errorf("DOT lacks the runtime node or arc (exit %d %s):\n%s", code, errw, dot)
	}
}

// errAfter is a context whose Err turns to deadline-exceeded after n calls, so
// a test cancels exactly between two passes over a tree.
type errAfter struct {
	context.Context
	left int
}

func (c *errAfter) Err() error {
	if c.left <= 0 {
		return context.DeadlineExceeded
	}
	c.left--
	return nil
}

func (c *errAfter) Deadline() (time.Time, bool) { return time.Time{}, false }

// F3: a cancellation after the tree inventory must disclose every inventoried
// file as unread. It must never read complete with no stopper.
func TestGraphTimeoutBetweenInventoryAndReadsDisclosesUnreadSeed(t *testing.T) {
	dir := writeTree(t, map[string]string{"a.go": "package a\n", "b.go": "package b\n"})
	repo, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	// Count the Err calls one inventory makes.
	counter := &errAfter{Context: context.Background(), left: 1 << 30}
	if paths, _ := inventoryLinks(counter, repo.FS(), 1000); len(paths) != 2 {
		t.Fatalf("inventory %v", paths)
	}
	used := 1<<30 - counter.left
	kinds := graphKinds{Links: true}
	ctx := &errAfter{Context: context.Background(), left: used}
	tree, err := readGraphTree(ctx, repo, kinds, defaultTreeLimits(), 1<<30, nil)
	if err != nil {
		t.Fatal(err)
	}
	if tree.FilesRead != 0 {
		t.Fatalf("files_read %d, want 0", tree.FilesRead)
	}
	b := buildGraph(tree, kinds, lang.CapabilityMatrix{})
	reach, err := depgraph.Closure(b.g, []string{"f:a.go"}, depgraph.WalkOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if reach.Complete {
		t.Fatalf("an unread seed read complete: %+v skipped %+v", reach, tree.Skipped)
	}
	if len(reach.Stoppers) != 1 || reach.Stoppers[0].ID != "f:a.go" || reach.Stoppers[0].Stops[0].Code != depgraph.StopNotRead {
		t.Errorf("seed must carry not-read: %+v", reach.Stoppers)
	}
	if err := graphExit(b, tree.Skipped, "f:a.go"); err == nil {
		t.Error("an unread seed must exit non-zero")
	}
	// The JSON answer says the same: not complete, nothing read.
	var out bytes.Buffer
	if err := writeJSON(&out, newClosureReport(b, tree, kinds, []string{"f:a.go"}, false, 0, reach)); err != nil {
		t.Fatal(err)
	}
	if d := decodeGraph(t, out.String()); d.Complete || d.FilesRead != 0 {
		t.Errorf("JSON answer: complete %v files_read %d, want false and 0:\n%s", d.Complete, d.FilesRead, out.String())
	}
}

// F4: LU-D3 on reached frontier and target files.
func TestClosureDepthFrontierUnknownPreventsCompleteCLI(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"entry.ts": "import { m } from \"./index\";\n",
		"index.ts": "const m = await import(name);\nexport { m };\n",
	})
	out, errw, code := runGraph(t, "closure", "-root", dir, "-depth", "1", "entry.ts")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	d := decodeGraph(t, out)
	if d.Complete || !slices.Contains(d.stopCodes("f:index.ts"), "dynamic-import") {
		t.Fatalf("a reached unknown at the depth frontier must stop: %+v", d)
	}
	if !slices.Equal(d.nodeIDs(), []string{"f:entry.ts", "f:index.ts"}) || len(d.Arcs) != 1 {
		t.Errorf("nodes and arcs stay: %v %+v", d.nodeIDs(), d.Arcs)
	}
}

func TestClosureDepthFrontierDirectoryPreventsCompleteCLI(t *testing.T) {
	out, errw, code := runGraph(t, "closure", "-root", graphRoot, "-depth", "1", "-trust-unmeasured", "go", "main.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	d := decodeGraph(t, out)
	if d.Complete || !slices.Contains(d.stopCodes("d:lib/"), "directory-dependency") {
		t.Errorf("a reached directory at depth 1 must stop: %+v", d)
	}
	if !slices.Contains(d.nodeIDs(), "d:lib/") {
		t.Errorf("the directory stays reached: %v", d.nodeIDs())
	}
}

func TestPathsEndpointUnknownPreventsCompleteCLI(t *testing.T) {
	dir := writeTree(t, map[string]string{
		"entry.ts": "import { m } from \"./index\";\n",
		"index.ts": "const m = await import(name);\nexport { m };\n",
	})
	out, errw, code := runGraph(t, "paths", "-root", dir, "entry.ts", "index.ts")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	p := decodeGraph(t, out)
	if !p.Found || len(p.Arcs) != 1 {
		t.Fatalf("the path stays: %+v", p)
	}
	if p.Complete || !slices.Contains(p.stopCodes("f:index.ts"), "dynamic-import") {
		t.Errorf("an unknown at the endpoint must stop: %+v", p)
	}
}

func orderTree(symbols ...string) graphTree {
	res := lang.Result{Dialect: "github-actions", References: []lang.Reference{
		{From: "test", To: "build", ToKey: "build", Edge: "needs", Line: 9},
	}}
	for _, k := range symbols {
		res.Symbols = append(res.Symbols, lang.Symbol{Key: k, Name: k})
	}
	return graphTree{
		Inventory: []string{"ci.yml"},
		Results:   []view.FileResult{{Path: "ci.yml", Result: res}},
	}
}

// F5: containment is built once from the read symbols, isolated ones included,
// and naming an endpoint never changes the graph.
func TestGraphOrderContainmentIncludesIsolatedSymbols(t *testing.T) {
	b := buildGraph(orderTree("build", "test", "iso"), graphKinds{Order: true}, lang.CapabilityMatrix{})
	if !hasArc(b.g, "f:ci.yml", "s:ci.yml#iso", "contains") {
		t.Fatalf("isolated job has no containment arc: %+v", b.g.Arcs)
	}
	reach, _ := depgraph.Closure(b.g, []string{"f:ci.yml"}, depgraph.WalkOptions{})
	ids := make([]string, 0, len(reach.Nodes))
	for _, n := range reach.Nodes {
		ids = append(ids, n.ID)
	}
	if !slices.Contains(ids, "s:ci.yml#iso") {
		t.Errorf("file closure omits the isolated job: %v", ids)
	}
}

func TestGraphSeedLookupDoesNotChangeTheGraph(t *testing.T) {
	for _, key := range []string{"iso", "test", "build"} {
		b := buildGraph(orderTree("build", "test", "iso"), graphKinds{Order: true}, lang.CapabilityMatrix{})
		before := depgraph.Digraph{Nodes: slices.Clone(b.g.Nodes), Arcs: slices.Clone(b.g.Arcs)}
		id, err := b.seed("ci.yml#" + key)
		if err != nil || id != "s:ci.yml#"+key {
			t.Fatalf("%s: %q %v", key, id, err)
		}
		if !reflect.DeepEqual(before, b.g) {
			t.Errorf("%s: the lookup changed the graph:\nbefore %+v\nafter  %+v", key, before, b.g)
		}
	}
	// A symbol of a dialect with no modelled order edge is a node with its
	// containment arc and its stop before the lookup, and the lookup adds
	// nothing.
	res := lang.Result{Dialect: "go", Symbols: []lang.Symbol{{Key: "main.main", Name: "main"}}}
	b := buildGraph(graphTree{Inventory: []string{"m.go"}, Results: []view.FileResult{{Path: "m.go", Result: res}}}, graphKinds{Order: true}, lang.CapabilityMatrix{})
	before := depgraph.Digraph{Nodes: slices.Clone(b.g.Nodes), Arcs: slices.Clone(b.g.Arcs)}
	id, err := b.seed("m.go#main.main")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, b.g) {
		t.Errorf("unmodelled lookup changed the graph: %+v", b.g)
	}
	if n, ok := nodeByID(b.g, id); !ok || !slices.ContainsFunc(n.Stops, func(s depgraph.Stop) bool { return s.Code == "order-unmodelled" }) {
		t.Errorf("order-unmodelled stop missing: %+v", n)
	}
	if !hasArc(b.g, "f:m.go", id, "contains") {
		t.Error("an unmodelled symbol is contained by its file")
	}
}

func TestGraphSeedRefusesDuplicateSymbolKey(t *testing.T) {
	b := buildGraph(orderTree("build", "test", "dup", "dup"), graphKinds{Order: true}, lang.CapabilityMatrix{})
	_, err := b.seed("ci.yml#dup")
	var usage usageError
	if err == nil || !errors.As(err, &usage) || !strings.Contains(err.Error(), "ci.yml#dup") {
		t.Fatalf("a duplicate key must be refused as an exact endpoint: %v", err)
	}
	if _, err := b.seed("ci.yml#test"); err != nil {
		t.Errorf("a unique key stays usable: %v", err)
	}
}

func TestPathsDuplicateKeyAndIsolatedJobCLI(t *testing.T) {
	dir := writeTree(t, map[string]string{".github/workflows/ci.yml": "name: ci\non: push\njobs:\n  build:\n    runs-on: x\n    steps:\n      - run: a\n  iso:\n    runs-on: x\n    steps:\n      - run: b\n"})
	file := ".github/workflows/ci.yml"
	out, errw, code := runGraph(t, "paths", "-root", dir, "-kinds", "order", file, file+"#ci.iso")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if p := decodeGraph(t, out); !p.Found || len(p.Arcs) != 1 {
		t.Errorf("file to isolated job: %+v", p)
	}
	out, errw, code = runGraph(t, "closure", "-root", dir, "-kinds", "order", file)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if d := decodeGraph(t, out); !slices.Contains(d.nodeIDs(), "s:"+file+"#ci.iso") {
		t.Errorf("file closure omits the isolated job: %v", d.nodeIDs())
	}
}

// K211: symbols of a dialect with no order model are contained nodes with an
// order-unmodelled stop of class cannot, so a reverse closure and cycles do not
// count them as stoppers, while a forward walk that reaches one is incomplete.
func TestUnmodelledSymbolsAreNotStoppersInReverseOrCycles(t *testing.T) {
	for _, args := range [][]string{
		{"cycles", "-root", graphRoot, "-kinds", "order"},
		{"closure", "-root", graphRoot, "-kinds", "order", "-reverse", "main.go"},
	} {
		out, _, _ := runGraph(t, args...)
		d := decodeGraph(t, out)
		for _, s := range d.Stoppers {
			for _, c := range d.stopCodes(s.ID) {
				if c == "order-unmodelled" {
					t.Errorf("%v: symbol %s is a stopper", args, s.ID)
				}
			}
		}
	}
	res := lang.Result{Dialect: "go", Symbols: []lang.Symbol{{Key: "main.main", Name: "main"}}}
	b := buildGraph(graphTree{Inventory: []string{"m.go"}, Results: []view.FileResult{{Path: "m.go", Result: res}}}, graphKinds{Order: true}, lang.CapabilityMatrix{})
	n, ok := nodeByID(b.g, "s:m.go#main.main")
	if !ok || len(n.Stops) != 1 || !n.Stops[0].Outward {
		t.Fatalf("an unmodelled symbol is a node with a non-inward stop: %+v", n)
	}
	if r, _ := depgraph.Closure(b.g, []string{"s:m.go#main.main"}, depgraph.WalkOptions{Reverse: true}); !r.Complete {
		t.Errorf("reverse closure counts the unmodelled symbol: %+v", r)
	}
	if r, _ := depgraph.Closure(b.g, []string{"f:m.go"}, depgraph.WalkOptions{}); r.Complete || len(r.Stoppers) != 1 {
		t.Errorf("forward closure of the file reaches the stopped symbol: %+v", r)
	}
	if scc, _ := depgraph.StronglyConnected(b.g, nil); !scc.Complete {
		t.Errorf("cycles counts the unmodelled symbol: %+v", scc)
	}
}

// K216: a duplicate symbol key is refused as an exact endpoint at the CLI with
// exit 2, for both closure and paths.
func TestGraphDuplicateKeyEndpointExitsTwoCLI(t *testing.T) {
	dir := writeTree(t, map[string]string{"a.py": "def f():\n    pass\n\n\ndef f():\n    pass\n"})
	for _, args := range [][]string{
		{"closure", "-root", dir, "-kinds", "order", "a.py#a.f"},
		{"paths", "-root", dir, "-kinds", "order", "a.py", "a.py#a.f"},
	} {
		_, errw, code := runGraph(t, args...)
		if code != 2 || !strings.Contains(errw, "a.py#a.f") || !strings.Contains(errw, "names 2 symbols") {
			t.Errorf("%v: exit %d, want 2 naming the endpoint and \"names 2 symbols\": %s", args[0], code, errw)
		}
	}
}
