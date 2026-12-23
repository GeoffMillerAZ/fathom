package compose

import (
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestDepsKindsClosedSetMatchesDepsPackage(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "../../lang/deps/types.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			if id, ok := vs.Type.(*ast.Ident); ok && id.Name == "Kind" {
				for _, v := range vs.Values {
					kinds = append(kinds, strings.Trim(v.(*ast.BasicLit).Value, `"`))
				}
			}
		}
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, allDepsKinds) || !slices.Equal(depsKindNames, allDepsKinds) {
		t.Fatalf("deps.Kind %v, depsKindNames %v, want %v", kinds, depsKindNames, allDepsKinds)
	}
}

func TestGraphAdapterDirectoryStopFollowsEdgeKind(t *testing.T) {
	tree := Tree{
		Inventory: []string{"ctx/a", "main.go"},
		Deps: []deps.FileDeps{{Path: "main.go", Edges: []deps.Edge{
			{Kind: deps.KindBuildInput, To: "ctx", Resolution: deps.ResolvedDirectory, Line: 1},
		}}},
	}
	imp := BuildGraph(tree, Kinds{Deps: true, DepsKinds: []string{"import"}}, lang.CapabilityMatrix{})
	if _, ok := nodeByID(imp.g, "d:ctx/"); ok {
		t.Error("an import-only graph expanded a build-input directory")
	}
	bi := BuildGraph(tree, Kinds{Deps: true, DepsKinds: []string{"build-input"}}, lang.CapabilityMatrix{})
	if !hasArc(bi.g, "f:main.go", "d:ctx/", "deps") || hasArc(bi.g, "d:ctx/", "f:ctx/a", "deps") {
		t.Error("a build-input graph must end at the directory")
	}
}

// One edge of each kind, resolved to a file, a directory and an external: only
// the followed kinds leave an arc, and an unfollowed directory is not declared, and a followed one is never expanded.
func TestGraphAdapterEachKindFollowedOnlyWhenSelected(t *testing.T) {
	for _, kind := range allDepsKinds {
		k := deps.Kind(kind)
		tree := Tree{
			Inventory: []string{"ctx/a", "main.go", "t.go"},
			Deps: []deps.FileDeps{{Path: "main.go", Edges: []deps.Edge{
				{Kind: k, To: "t.go", Resolution: deps.ResolvedFile, Line: 1},
				{Kind: k, To: "ctx", Resolution: deps.ResolvedDirectory, Line: 2},
				{Kind: k, To: "ext.example/x", Resolution: deps.ResolvedExternal, Line: 3},
			}}},
		}
		for _, sel := range allDepsKinds {
			g := BuildGraph(tree, Kinds{Deps: true, DepsKinds: []string{sel}}, lang.CapabilityMatrix{}).g
			want := sel == kind
			if got := hasArc(g, "f:main.go", "f:t.go", "deps"); got != want {
				t.Errorf("edge %s, filter %s: file arc %v, want %v", kind, sel, got, want)
			}
			if got := hasArc(g, "f:main.go", "d:ctx/", "deps"); got != want {
				t.Errorf("edge %s, filter %s: directory arc %v, want %v", kind, sel, got, want)
			}
			if hasArc(g, "d:ctx/", "f:ctx/a", "deps") {
				t.Errorf("edge %s, filter %s: a directory must not expand", kind, sel)
			}
		}
		g := BuildGraph(tree, Kinds{Deps: true, DepsKinds: []string{"embed", "import"}}, lang.CapabilityMatrix{}).g
		want := kind == "embed" || kind == "import"
		if got := hasArc(g, "f:main.go", "f:t.go", "deps"); got != want {
			t.Errorf("edge %s, filter embed,import: arc %v, want %v", kind, got, want)
		}
	}
}

// The default (nil DepsKinds) reaches build-input, embed and import arcs and
// drops config-ref, include and exec arcs, not only echoes the list.
func TestGraphAdapterDefaultFollowsLoadArcsOnly(t *testing.T) {
	for _, kind := range allDepsKinds {
		tree := Tree{
			Inventory: []string{"main.go", "t.go"},
			Deps: []deps.FileDeps{{Path: "main.go", Edges: []deps.Edge{
				{Kind: deps.Kind(kind), To: "t.go", Resolution: deps.ResolvedFile, Line: 1},
			}}},
		}
		g := BuildGraph(tree, Kinds{Deps: true}, lang.CapabilityMatrix{}).g
		want := slices.Contains(defaultLoadKinds, kind)
		if got := hasArc(g, "f:main.go", "f:t.go", "deps"); got != want {
			t.Errorf("default, edge %s: arc %v, want %v", kind, got, want)
		}
		none := BuildGraph(tree, Kinds{Deps: true, DepsKinds: []string{"import"}}, lang.CapabilityMatrix{}).g
		if got := hasArc(none, "f:main.go", "f:t.go", "deps"); got != (kind == "import") {
			t.Errorf("import-only, edge %s: arc %v", kind, got)
		}
	}
}
