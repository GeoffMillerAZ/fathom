package compose

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// depsUnknownCodes reads every UnknownCode constant from the deps package
// source, so a code added there without a class here fails this package.
func depsUnknownCodes(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "../../lang/deps/types.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var codes []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			id, ok := vs.Type.(*ast.Ident)
			if !ok || id.Name != "UnknownCode" {
				continue
			}
			for _, v := range vs.Values {
				codes = append(codes, strings.Trim(v.(*ast.BasicLit).Value, `"`))
			}
		}
	}
	return codes
}

func TestGraphStopCodeTableIsClosed(t *testing.T) {
	codes := depsUnknownCodes(t)
	if len(codes) != 12 {
		t.Fatalf("deps declares %d unknown codes, the table was written for 12: %v", len(codes), codes)
	}
	want := slices.Concat(codes, graphViewStopCodes)
	seen := map[string]bool{}
	for _, row := range graphStopCodes {
		if seen[row.Code] {
			t.Errorf("code %q classed twice", row.Code)
		}
		seen[row.Code] = true
		if row.Class != classMay && row.Class != classCannot {
			t.Errorf("code %q: class %q", row.Code, row.Class)
		}
		if strings.TrimSpace(row.Reason) == "" {
			t.Errorf("code %q has no reason", row.Code)
		}
		if !slices.Contains(want, row.Code) {
			t.Errorf("code %q is classed but neither a deps unknown code nor a view-level code", row.Code)
		}
	}
	for _, code := range want {
		if !seen[code] {
			t.Errorf("code %q is unclassed", code)
		}
	}
	// Only order-unmodelled and outside-tree are classed cannot: the directory stop is class may,
	// and so is every code that hides an arc a reverse answer could need.
	var cannot []string
	for _, row := range graphStopCodes {
		if row.Class == classCannot {
			cannot = append(cannot, row.Code)
		}
	}
	slices.Sort(cannot)
	if !slices.Equal(cannot, []string{"order-unmodelled", "outside-tree"}) {
		t.Errorf("cannot class = %v, want [order-unmodelled outside-tree]", cannot)
	}
	// outside-tree (produced by the Python reader since LX-62) is a proved
	// absence of tracked source (LX-64's evidence contract): LX-40d classes it
	// cannot and records the decision.
	if row := graphStopClass["outside-tree"]; row.Class != classCannot || !strings.Contains(row.Reason, "LX-40d") {
		t.Errorf("outside-tree row = %+v, want class cannot with the LX-40d decision recorded", row)
	}
	// An unclassed code is treated as one that may name a tree file.
	if !stopInward("some-future-code") {
		t.Error("unclassed code must be inward")
	}
	if !stopInward("directory-dependency") || !stopInward("external-unpinned") || !stopInward("dynamic-import") || !stopInward(depgraph.StopNotRead) {
		t.Error("inward class of known codes")
	}
}

func TestGraphAdapterNodeIDsInjective(t *testing.T) {
	// Raw names that would collide without a node-kind prefix.
	inventory := []string{"x:eco:name", "d:lib/", "s:a.yml#job", "a.yml", "lib/f.go", "lib"}
	tree := Tree{Inventory: inventory, Deps: []deps.FileDeps{{
		Path: "lib/f.go", Edges: []deps.Edge{
			{Kind: deps.KindImport, To: "lib", Resolution: deps.ResolvedDirectory, Line: 1},
			{Kind: deps.KindImport, To: "eco:name", Resolution: deps.ResolvedExternal, Line: 2},
			{Kind: deps.KindImport, To: "x:eco:name", Resolution: deps.ResolvedFile, Line: 3},
		},
	}}}
	b := BuildGraph(tree, Kinds{Deps: true}, lang.CapabilityMatrix{})
	ids := map[string]bool{}
	for _, n := range b.g.Nodes {
		if ids[n.ID] {
			t.Fatalf("duplicate node ID %q", n.ID)
		}
		ids[n.ID] = true
	}
	for _, id := range []string{"f:x:eco:name", "f:d:lib/", "f:s:a.yml#job", "d:lib/", "x:eco:name", "f:lib"} {
		if !ids[id] {
			t.Errorf("missing node %q in %v", id, ids)
		}
	}
	if b.info["x:eco:name"].Kind != "external" || b.info["f:x:eco:name"].Kind != "file" || b.info["d:lib/"].Kind != "directory" {
		t.Errorf("node kinds: %+v", b.info)
	}
}

func TestGraphAdapterDirectoryIsUnexpanded(t *testing.T) {
	tree := Tree{
		Inventory: []string{"lib/README", "lib/lib.go", "lib/lib_test.go", "lib/sub/x.go", "main.go", "other/o.go"},
		Deps: []deps.FileDeps{{Path: "main.go", Edges: []deps.Edge{
			{Kind: deps.KindImport, To: "lib", Resolution: deps.ResolvedDirectory, Line: 3},
		}}},
	}
	b := BuildGraph(tree, Kinds{Deps: true}, lang.CapabilityMatrix{})
	if !hasArc(b.g, "f:main.go", "d:lib/", "deps") {
		t.Fatal("no arc from the importer to the directory")
	}
	for _, a := range b.g.Arcs {
		if a.From == "d:lib/" {
			t.Errorf("a directory has an outgoing arc: %+v", a)
		}
	}
	n, _ := nodeByID(b.g, "d:lib/")
	if len(n.Stops) != 1 || n.Stops[0].Code != "directory-dependency" || n.Stops[0].Outward {
		t.Errorf("directory stops: %+v", n.Stops)
	}
}

func TestGraphAdapterUnknownsBecomeClassedStops(t *testing.T) {
	tree := Tree{
		Inventory: []string{"a.ts"},
		Deps: []deps.FileDeps{{Path: "a.ts", Unknowns: []deps.Unknown{
			{Code: deps.UnknownDynamicImport, Line: 4}, {Code: deps.UnknownExternalUnpinned, Line: 2},
		}}},
	}
	b := BuildGraph(tree, Kinds{Deps: true}, lang.CapabilityMatrix{})
	n, _ := nodeByID(b.g, "f:a.ts")
	want := []depgraph.Stop{{Code: "dynamic-import", Line: 4}, {Code: "external-unpinned", Line: 2}}
	slices.SortFunc(n.Stops, func(a, b depgraph.Stop) int { return strings.Compare(a.Code, b.Code) })
	if !slices.Equal(n.Stops, want) {
		t.Errorf("stops %+v, want %+v", n.Stops, want)
	}
}

func TestGraphAdapterNotReadStops(t *testing.T) {
	tree := Tree{
		Inventory: []string{"a.go", "b.go"},
		Skipped: []view.TreeSkip{
			{Path: "b.go", Reason: "byte-limit"},
			{Path: ".git", Reason: "vcs-metadata", Subtree: true},
			{Path: "gone", Reason: "unreadable", Subtree: true},
		},
	}
	b := BuildGraph(tree, Kinds{Deps: true}, lang.CapabilityMatrix{})
	n, _ := nodeByID(b.g, "f:b.go")
	if len(n.Stops) != 1 || n.Stops[0].Code != depgraph.StopNotRead || n.Stops[0].Outward {
		t.Fatalf("skipped file: %+v", n.Stops)
	}
	if b.reasons[stopKey("f:b.go", depgraph.StopNotRead, 0)] != "byte-limit" {
		t.Errorf("reason %v", b.reasons)
	}
	if a, _ := nodeByID(b.g, "f:a.go"); len(a.Stops) != 0 {
		t.Errorf("read file has stops %+v", a.Stops)
	}
	// An unreadable subtree is unknown territory: a node stands for it. Version control metadata is not.
	if _, ok := nodeByID(b.g, "d:gone/"); !ok {
		t.Error("unreadable subtree has no node")
	}
	if _, ok := nodeByID(b.g, "d:.git/"); ok {
		t.Error("vcs metadata must not stop anything")
	}
}

func TestGraphAdapterOrderNeedsGHA(t *testing.T) {
	res := lang.Result{Dialect: "github-actions", References: []lang.Reference{
		{From: "test", To: "build", ToKey: "build", Edge: "needs", Line: 9},
		{From: "test", To: "ghost", ToKey: "", Edge: "needs", Line: 10},
		{From: "test", To: "x", ToKey: "x", Edge: "uses_action", Line: 11}, // not an order edge
	}}
	tree := Tree{
		Inventory: []string{"ci.yml"},
		Results:   []view.FileResult{{Path: "ci.yml", Result: res}},
	}
	b := BuildGraph(tree, Kinds{Order: true}, lang.CapabilityMatrix{})
	if !hasArc(b.g, "s:ci.yml#test", "s:ci.yml#build", "order") {
		t.Fatalf("no order arc: %+v", b.g.Arcs)
	}
	if !hasArc(b.g, "f:ci.yml", "s:ci.yml#test", "contains") || !hasArc(b.g, "f:ci.yml", "s:ci.yml#build", "contains") {
		t.Errorf("no containment arcs: %+v", b.g.Arcs)
	}
	for _, a := range b.g.Arcs {
		if a.Line == 11 {
			t.Errorf("non-order edge became an arc: %+v", a)
		}
	}
	n, _ := nodeByID(b.g, "s:ci.yml#test")
	var codes []string
	for _, s := range n.Stops {
		codes = append(codes, s.Code)
		if s.Outward {
			t.Errorf("stop %+v must be inward", s)
		}
	}
	if !slices.Contains(codes, "order-unresolved") {
		t.Errorf("no order-unresolved stop: %v", codes)
	}
	if b.info["s:ci.yml#test"].Kind != "symbol" || b.info["s:ci.yml#test"].Key != "test" || b.info["s:ci.yml#test"].Path != "ci.yml" {
		t.Errorf("symbol info %+v", b.info["s:ci.yml#test"])
	}
}

func TestGraphAdapterLinksProjectToFiles(t *testing.T) {
	b := newGraph()
	b.addFile("a.yml")
	b.addFile("b.yml")
	b.addLinks([]view.Link{
		{Family: "docker-compose", Edge: "includes", From: view.LinkEnd{Path: "a.yml", Key: "svc"}, To: &view.LinkEnd{Path: "b.yml", Key: "other"}, Line: 7, Status: "linked"},
		{Family: "docker-compose", Edge: "includes", From: view.LinkEnd{Path: "a.yml"}, Line: 9, Status: "unknown", Reason: "no-target"},
	})
	if !hasArc(b.graph(), "f:a.yml", "f:b.yml", "links") {
		t.Fatalf("no links arc: %+v", b.graph().Arcs)
	}
	n, _ := nodeByID(b.graph(), "f:a.yml")
	if len(n.Stops) != 1 || n.Stops[0].Code != "link-unknown" || n.Stops[0].Line != 9 || n.Stops[0].Outward {
		t.Errorf("stops %+v", n.Stops)
	}
	if b.reasons[stopKey("f:a.yml", "link-unknown", 9)] != "no-target" {
		t.Errorf("reasons %v", b.reasons)
	}
	if b.details[depgraph.Arc{From: "f:a.yml", To: "f:b.yml", Kind: "links", Line: 7}] != "docker-compose/includes" {
		t.Errorf("details %v", b.details)
	}
}

func TestGraphAdapterHTMLInPageLinksDoNotStop(t *testing.T) {
	b := newGraph()
	b.addLinks([]view.Link{
		{Family: "html", Edge: "labels", From: view.LinkEnd{Path: "a.html"}, Line: 1, Status: "missing"},
		{Family: "html", Edge: "anchor", From: view.LinkEnd{Path: "a.html"}, To: &view.LinkEnd{Path: "a.html"}, Line: 2, Status: "linked"},
		{Family: "html", Edge: "asset", From: view.LinkEnd{Path: "a.html"}, Line: 3, Status: "unknown", Reason: "root-relative"},
	})
	n, _ := nodeByID(b.graph(), "f:a.html")
	if len(n.Stops) != 1 || n.Stops[0].Line != 3 || len(b.graph().Arcs) != 0 {
		t.Errorf("stops %+v arcs %+v", n.Stops, b.graph().Arcs)
	}
}

func TestGraphAdapterCapabilityStops(t *testing.T) {
	matrix := lang.CapabilityMatrix{Dialects: []lang.DialectCapabilities{
		{ID: "github-actions", Capabilities: []lang.FactCapability{{Name: "links", State: "partial"}, {Name: "unresolved", State: "unmeasured"}}},
		{ID: "kubernetes", Capabilities: []lang.FactCapability{{Name: "links", State: "proven"}}},
		{ID: "go", Capabilities: []lang.FactCapability{{Name: "links", State: "not-applicable"}}},
		{ID: "terraform", Capabilities: []lang.FactCapability{{Name: "links", State: "unmeasured"}}},
	}}
	results := []view.FileResult{
		{Path: "ci.yml", Result: lang.Result{Dialect: "github-actions"}},
		{Path: "k.yml", Result: lang.Result{Dialect: "kubernetes"}},
		{Path: "m.go", Result: lang.Result{Dialect: "go"}},
		{Path: "m.tf", Result: lang.Result{Dialect: "terraform"}},
		{Path: "bad.yml", Err: "unreadable"},
	}
	tree := Tree{Inventory: []string{"bad.yml", "ci.yml", "k.yml", "m.go", "m.tf"}, Results: results}
	codesOf := func(b *Graph, id string) []string {
		n, _ := nodeByID(b.g, id)
		var out []string
		for _, s := range n.Stops {
			if s.Outward {
				t.Errorf("%s: capability stop must be inward: %+v", id, s)
			}
			out = append(out, s.Code)
		}
		return out
	}
	links := BuildGraph(tree, Kinds{Links: true}, matrix)
	for id, want := range map[string][]string{
		"f:ci.yml": {"capability-partial"}, "f:k.yml": nil, "f:m.go": nil, "f:m.tf": {"capability-unmeasured"},
	} {
		if got := codesOf(links, id); !slices.Equal(got, want) {
			t.Errorf("links %s: %v, want %v", id, got, want)
		}
	}
	order := BuildGraph(tree, Kinds{Order: true}, matrix)
	for id, want := range map[string][]string{
		"f:ci.yml": {"capability-unmeasured"}, "f:k.yml": nil, "f:m.tf": nil, // only dialects with an order table
	} {
		if got := codesOf(order, id); !slices.Equal(got, want) {
			t.Errorf("order %s: %v, want %v", id, got, want)
		}
	}
	// deps alone consults no capability fact: the dependency reader's own admission speaks.
	only := BuildGraph(tree, Kinds{Deps: true}, matrix)
	if got := codesOf(only, "f:ci.yml"); len(got) != 0 {
		t.Errorf("deps kind added capability stops %v", got)
	}
}

// lang0 is an empty capability matrix: every dialect reads unmeasured.
func lang0() lang.CapabilityMatrix { return lang.CapabilityMatrix{} }

// K12: external-unpinned is classed may. The JavaScript package resolver now
// proves package absence before it asserts an external spec (LX-61), so a
// same-tree workspace package gets a typed refusal instead. This test feeds
// synthetic edges: whatever stop an arc-less importer carries, the class may
// keeps it a stopper on a reverse walk, because the stop is the only signal
// that the importer exists.
func TestGraphAdapterExternalUnpinnedStopsReverseWalk(t *testing.T) {
	tree := Tree{
		Inventory: []string{"app.js", "packages/pkg/index.js"},
		Deps: []deps.FileDeps{
			{Path: "app.js", Unknowns: []deps.Unknown{{Code: deps.UnknownExternalUnpinned, Line: 1}}},
			{Path: "packages/pkg/index.js"},
		},
	}
	b := BuildGraph(tree, Kinds{Deps: true}, lang.CapabilityMatrix{})
	r, err := depgraph.Closure(b.g, []string{"f:packages/pkg/index.js"}, depgraph.WalkOptions{Reverse: true})
	if err != nil {
		t.Fatal(err)
	}
	if r.Complete || len(r.Stoppers) != 1 || r.Stoppers[0].ID != "f:app.js" {
		t.Fatalf("an unpinned external import must stop a reverse walk: %+v", r)
	}
}

// K16: the closed-set test reads the adapter source, so a new literal stop code
// that has no table row fails here without a hand-kept list.
func TestGraphStopCodeTableCoversEveryLiteralInAdapterSource(t *testing.T) {
	fset := token.NewFileSet()
	var found []string
	for _, name := range []string{"graph.go", "go_packages.go", "tree.go"} {
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.CallExpr:
				if sel, ok := x.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "stop" && len(x.Args) > 1 {
					if lit, ok := x.Args[1].(*ast.BasicLit); ok {
						found = append(found, strings.Trim(lit.Value, `"`))
					}
				}
			case *ast.AssignStmt:
				if len(x.Lhs) == 1 && len(x.Rhs) == 1 {
					if id, ok := x.Lhs[0].(*ast.Ident); ok && id.Name == "code" {
						if lit, ok := x.Rhs[0].(*ast.BasicLit); ok && lit.Value != `""` {
							found = append(found, strings.Trim(lit.Value, `"`))
						}
					}
				}
			case *ast.CompositeLit:
				if sel, ok := x.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Stop" {
					for _, el := range x.Elts {
						if kv, ok := el.(*ast.KeyValueExpr); ok {
							if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Code" {
								if lit, ok := kv.Value.(*ast.BasicLit); ok {
									found = append(found, strings.Trim(lit.Value, `"`))
								}
							}
						}
					}
				}
			}
			return true
		})
	}
	if len(found) < 6 {
		t.Fatalf("the scan found only %v: it no longer sees the stop sites", found)
	}
	for _, code := range found {
		if _, ok := graphStopClass[code]; !ok {
			t.Errorf("stop code %q is minted in the adapter source with no table row", code)
		}
	}
}

// K18: the stop code is a closed set, so each graph schema lists it. A code
// added to the table without the schema fails here.
func TestGraphSchemasListEveryStopCode(t *testing.T) {
	var want []string
	for _, row := range graphStopCodes {
		want = append(want, row.Code)
	}
	slices.Sort(want)
	for _, name := range []string{"closure", "cycles", "paths"} {
		raw, err := os.ReadFile(filepath.Join(cliData, "..", "schemas", name+".schema.json"))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Defs map[string]struct {
				Properties map[string]struct {
					Enum []string `json:"enum"`
				} `json:"properties"`
			} `json:"$defs"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, d := range doc.Defs {
			if p, ok := d.Properties["code"]; ok {
				got = p.Enum
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s schema stop code enum = %v, want %v", name, got, want)
		}
	}
}

func TestCSSClassLinkStops(t *testing.T) {
	tree := Tree{Results: []view.FileResult{
		{Path: "a.css", Src: []byte(".used {} .idle {}")},
		{Path: "a.html", Src: []byte("<link rel=stylesheet href=a.css><p class='used gone'>")},
		{Path: "b.js", Src: []byte("e.className = name")},
	}}
	g := BuildGraph(tree, Kinds{Links: true}, lang.CapabilityMatrix{})
	for id, want := range map[string]bool{"f:a.css": true, "f:a.html": false, "f:b.js": true} {
		n, _ := nodeByID(g.g, id)
		got := slices.ContainsFunc(n.Stops, func(s depgraph.Stop) bool { return s.Code == "link-unknown" })
		if got != want {
			t.Errorf("%s: link-unknown %v, want %v (%v)", id, got, want, n.Stops)
		}
	}
}
