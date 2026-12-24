package change

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The Go test operators. Provisional.
const (
	MutantAddSkip       = "add-skip"
	MutantDropAssertion = "drop-assertion"
)

// noFailure replaces the callee of a failure call. It takes every plain
// argument list of the testing failure methods, so the arguments stay used.
const noFailure = "func(...interface{}) {}"

// goTestTemplate is what a Go mutant is expected to change.
const goTestTemplate = "go.test"

const (
	refusedSkips    = "test-already-skips"
	refusedUnnamed  = "unnamed-testing-parameter"
	refusedSpread   = "spread-call"
	refusedShadowed = "shadowed-receiver"
	refusedLibrary  = "assertion-library"
	refusedNotOwn   = "not-the-tests-testing-t"
)

const (
	unknownDotLibrary = "dot-imported-assertions"
	unknownHelper     = "imported-helper-not-read"
)

// assertionLibraries are the import paths whose calls assert. A path that ends
// in assert or require is one too.
var assertionLibraries = map[string]string{
	"github.com/frankban/quicktest": "quicktest",
	"github.com/go-quicktest/qt":    "qt",
	"github.com/matryer/is":         "is",
	"github.com/onsi/gomega":        "gomega",
	"gopkg.in/check.v1":             "check",
}

// notAssertions are the methods an assertion value shares with testing.T.
var notAssertions = map[string]bool{
	"Run": true, "Parallel": true, "Helper": true, "Cleanup": true, "Log": true, "Logf": true,
	"Name": true, "Setenv": true, "TempDir": true, "Skip": true, "Skipf": true, "SkipNow": true,
}

var failureCalls = map[string]bool{
	"Error": true, "Errorf": true, "Fatal": true, "Fatalf": true, "Fail": true, "FailNow": true,
}

// listGoTestMutants lists a skip for each top-level test and each function
// literal in one that takes a *testing.T, and a dropped call for each failure
// call in a test. Every edit is applied to a copy, and one that
// view.ReadTestConservation does not report as its class is refused.
func listGoTestMutants(ctx context.Context, path string, src []byte) (Mutants, error) {
	out := Mutants{Mutants: []Mutant{}, Unknown: []string{}}
	tests, ok := view.ReadGoTests(path, src)
	// The second parse is for the declarations ReadGoTests does not export.
	f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.SkipObjectResolution)
	if !ok || err != nil {
		out.Unknown = append(out.Unknown, view.TestsUnparsed)
		return out, nil
	}
	for _, decl := range f.Decls {
		fn, isFunc := decl.(*ast.FuncDecl)
		if !isFunc {
			continue
		}
		switch {
		case fn.Recv == nil && strings.HasPrefix(fn.Name.Name, "Fuzz"):
			out.Unknown = append(out.Unknown, "fuzz-target-not-listed")
		case fn.Recv != nil && strings.HasPrefix(fn.Name.Name, "Test"):
			out.Unknown = append(out.Unknown, "suite-method-not-listed")
		}
	}
	g := goSites{src: src, testing: testingName(f), unknown: out.Unknown}
	g.imports(f)
	for _, test := range tests.Tests {
		g.test(test)
	}
	slices.Sort(g.unknown)
	out.Unknown = slices.Compact(g.unknown)
	for _, m := range g.out {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		if m.Edit != nil && !conserved(path, src, m) {
			m = Mutant{Operator: m.Operator, Line: m.Line, Refused: refusedRereadAs}
		}
		out.Mutants = append(out.Mutants, m)
	}
	sortMutants(out.Mutants)
	return out, nil
}

// conserved says whether test conservation reports the edit as its class.
func conserved(path string, src []byte, m Mutant) bool {
	edited := slices.Concat(src[:m.Edit.Start], []byte(m.Edit.Replacement), src[m.Edit.End:])
	got := view.ReadTestConservation([]view.TestSource{{Path: path, Old: src, New: edited}})
	if len(got.Unknown)+len(got.Removed)+len(got.Renamed) != 0 {
		return false
	}
	if m.Operator == MutantAddSkip {
		return len(got.Skipped) == 1 && len(got.Weakened) == 0
	}
	return len(got.Skipped) == 0 && len(got.Weakened) == 1 && got.Weakened[0].Before-got.Weakened[0].After == 1
}

// testingName is the name f gives package testing, "." for a dot import.
func testingName(f *ast.File) string {
	for _, spec := range f.Imports {
		if path, err := strconv.Unquote(spec.Path.Value); err == nil && path == "testing" {
			if spec.Name != nil {
				return spec.Name.Name
			}
			return "testing"
		}
	}
	return ""
}

type goSites struct {
	src     []byte
	testing string
	out     []Mutant
	unknown []string
	// libraries are the names f gives assertion packages, others the names it
	// gives packages outside the standard library that are not one of them.
	libraries, others map[string]bool
}

func (g *goSites) imports(f *ast.File) {
	g.libraries, g.others = map[string]bool{}, map[string]bool{}
	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			continue
		}
		parts := strings.Split(path, "/")
		last := parts[len(parts)-1]
		name, library := assertionLibraries[path]
		if !library && (last == "assert" || last == "require") {
			name, library = last, true
		}
		if !library {
			name = last
		}
		if spec.Name != nil {
			name = spec.Name.Name
		}
		switch {
		case name == "_":
		case library && name == ".":
			g.unknown = append(g.unknown, unknownDotLibrary)
		case library:
			g.libraries[name] = true
		case strings.Contains(parts[0], "."):
			g.others[name] = true
		}
	}
}

// isT says whether a parameter type is *testing.T.
func (g *goSites) isT(expr ast.Expr) bool {
	star, ok := expr.(*ast.StarExpr)
	if !ok {
		return false
	}
	if ident, ok := star.X.(*ast.Ident); ok {
		return g.testing == "." && ident.Name == "T"
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "T" {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == g.testing
}

// offset of a position in a one-file token.FileSet, which counts from 1.
func offset(pos token.Pos) int { return int(pos) - 1 }

func (g *goSites) line(at int) int { return 1 + strings.Count(string(g.src[:at]), "\n") }

func (g *goSites) edit(operator string, start, end int, replacement, class string) {
	g.out = append(g.out, Mutant{
		Operator: operator, Line: g.line(start), Direction: "weakened",
		Expect: []MutantChange{{goTestTemplate, class}},
		Edit:   &MutantEdit{Start: start, End: end, Replacement: replacement},
	})
}

func (g *goSites) refuse(operator string, at int, reason string) {
	g.out = append(g.out, Mutant{Operator: operator, Line: g.line(at), Refused: reason})
}

// skips adds the add-skip site of a function that takes a *testing.T.
func (g *goSites) skips(test view.GoTest, kind *ast.FuncType, body *ast.BlockStmt) {
	for _, field := range kind.Params.List {
		if !g.isT(field.Type) {
			continue
		}
		at := offset(body.Lbrace)
		switch {
		case len(field.Names) == 0 || field.Names[0].Name == "_":
			g.refuse(MutantAddSkip, at, refusedUnnamed)
		case test.Skips:
			g.refuse(MutantAddSkip, at, refusedSkips)
		default:
			g.edit(MutantAddSkip, at+1, at+1, field.Names[0].Name+".Skip();", "skipped")
		}
		return
	}
}

func (g *goSites) test(test view.GoTest) {
	fn := test.Decl
	g.skips(test, fn.Type, fn.Body)
	// own and names are the *testing.T parameters of the test and of the
	// literals in it. helpers are the assertion packages and their values.
	own, names := map[*ast.Object]bool{}, map[string]bool{}
	helpers := maps.Clone(g.libraries)
	params := func(kind *ast.FuncType) {
		for _, field := range kind.Params.List {
			if typed, ok := ofPackage(field.Type); ok && g.libraries[typed] {
				for _, name := range field.Names {
					helpers[name.Name] = true
				}
			}
			if !g.isT(field.Type) {
				continue
			}
			for _, name := range field.Names {
				if name.Obj != nil {
					own[name.Obj], names[name.Name] = true, true
				}
			}
		}
	}
	params(fn.Type)
	// A statement's call has no result in use, which a testing method never has.
	bare := map[*ast.CallExpr]bool{}
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.FuncLit:
			params(node.Type)
			g.skips(test, node.Type, node.Body)
		case *ast.ExprStmt:
			if call, ok := node.X.(*ast.CallExpr); ok {
				bare[call] = true
			}
		case *ast.DeferStmt:
			bare[node.Call] = true
		case *ast.GoStmt:
			bare[node.Call] = true
		case *ast.AssignStmt:
			madeHelper(node.Lhs, node.Rhs, helpers)
		case *ast.ValueSpec:
			lhs := make([]ast.Expr, len(node.Names))
			for i, name := range node.Names {
				lhs[i] = name
			}
			madeHelper(lhs, node.Values, helpers)
		case *ast.CallExpr:
			g.passed(node, own)
			sel, ok := node.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			x, _ := sel.X.(*ast.Ident)
			start := offset(sel.Pos())
			switch {
			case helpers[root(sel.X)] && !notAssertions[sel.Sel.Name] && !strings.HasPrefix(sel.Sel.Name, "New"):
				g.refuse(MutantDropAssertion, start, refusedLibrary)
			case !bare[node] || !failureCalls[sel.Sel.Name]:
			case x != nil && x.Obj != nil && own[x.Obj]:
				if node.Ellipsis.IsValid() {
					g.refuse(MutantDropAssertion, start, refusedSpread)
				} else {
					g.edit(MutantDropAssertion, start, offset(sel.End()), noFailure, "weakened")
				}
			case x != nil && names[x.Name]:
				g.refuse(MutantDropAssertion, start, refusedShadowed)
			default:
				g.refuse(MutantDropAssertion, start, refusedNotOwn)
			}
		}
		return true
	})
}

// passed records a call that hands the test to a package whose calls are not
// known, which may assert.
func (g *goSites) passed(call *ast.CallExpr, own map[*ast.Object]bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Obj != nil || !g.others[pkg.Name] {
		return
	}
	for _, arg := range call.Args {
		if ident, ok := arg.(*ast.Ident); ok && own[ident.Obj] {
			g.unknown = append(g.unknown, unknownHelper)
		}
	}
}

// root is the name a selector chain starts at, as assert in assert.New(t).
func root(expr ast.Expr) string {
	for {
		switch node := expr.(type) {
		case *ast.Ident:
			return node.Name
		case *ast.CallExpr:
			expr = node.Fun
		case *ast.SelectorExpr:
			expr = node.X
		default:
			return ""
		}
	}
}

// ofPackage is the package a parameter type such as *qt.C is named in.
func ofPackage(expr ast.Expr) (string, bool) {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return "", false
	}
	return pkg.Name, true
}

// madeHelper records a name bound to an assertion helper, as in
// a := assert.New(t).
func madeHelper(lhs, rhs []ast.Expr, helpers map[string]bool) {
	if len(lhs) != 1 || len(rhs) != 1 {
		return
	}
	name, named := lhs[0].(*ast.Ident)
	call, called := rhs[0].(*ast.CallExpr)
	if !named || !called {
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !strings.HasPrefix(sel.Sel.Name, "New") {
		return
	}
	if pkg, ok := sel.X.(*ast.Ident); ok && helpers[pkg.Name] {
		helpers[name.Name] = true
	}
}
