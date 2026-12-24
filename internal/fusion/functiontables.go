package fusion

// functiontables.go: a dispatch table in a package variable (commands,
// handlers, link readers) holds functions its initializer refers to, and
// the edges to them start at the variable. A function that uses such a
// variable gets an EdgeFuncValue edge to it, so reach, impact and test
// selection pass through the variable to what it holds (TypedEdgeEpoch 10).

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// tableKey is the GoVar symbol key of obj when it is a package variable,
// the key goextract indexes it under.
func tableKey(serviceID, repoPath string, fset *token.FileSet, obj types.Object) (string, bool) {
	v, ok := obj.(*types.Var)
	if !ok || v.Pkg() == nil || v.Parent() != v.Pkg().Scope() {
		return "", false
	}
	pos := goSourcePosition(fset, repoPath, v.Pos())
	if pos.Filename == "" {
		return "", false
	}
	qualPkg := core.QualifiedPackage(repoRelSlash(repoPath, pos.Filename), v.Pkg().Name())
	return core.SymbolKey(serviceID, qualPkg, v.Name()), true
}

// functionTableEdges adds to tables every package variable of pkgs whose
// initializer refers to a first-party function as a value, so has an edge
// out to it. A call alone (regexp.MustCompile, newThing()) is no such
// reference, and a _test.go initializer has no edges.
func functionTableEdges(
	serviceID, repoPath string,
	fset *token.FileSet,
	pkgs []*packages.Package,
	firstParty *typedFirstParty,
	allowed map[string]bool,
	tables map[string]bool,
) {
	for _, pkg := range pkgs {
		info := pkg.TypesInfo
		if info == nil {
			continue
		}
		for _, file := range pkg.Syntax {
			if strings.HasSuffix(goSourcePosition(fset, repoPath, file.Pos()).Filename, "_test.go") {
				continue
			}
			for _, decl := range file.Decls {
				gd, ok := decl.(*ast.GenDecl)
				if !ok || gd.Tok != token.VAR {
					continue
				}
				for _, spec := range gd.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok {
						continue
					}
					for i, value := range vs.Values {
						name := varInitializerName(vs, i)
						if name == "" || !refersToFunction(info, fset, repoPath, value, firstParty, allowed) {
							continue
						}
						for _, id := range vs.Names {
							if id.Name != name {
								continue
							}
							if key, ok := tableKey(serviceID, repoPath, fset, info.Defs[id]); ok {
								tables[key] = true
							}
						}
					}
				}
			}
		}
	}
}

// refersToFunction reports whether root holds a first-party function or
// method as a value: the references resolveFileEdges records as
// EdgeFuncValue.
func refersToFunction(info *types.Info, fset *token.FileSet, repoPath string, root ast.Expr, firstParty *typedFirstParty, allowed map[string]bool) bool {
	found := false
	skip := map[ast.Expr]bool{}
	ast.Inspect(root, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.CallExpr:
			skip[ast.Unparen(node.Fun)] = true
			return !found
		case *ast.SelectorExpr:
			skip[node.Sel] = true
		case *ast.Ident:
		default:
			return !found
		}
		e := n.(ast.Expr)
		if skip[e] {
			return !found
		}
		target := classifyCall(info, e)
		if target.kind != targetDirect && target.kind != targetIfaceDispatch {
			return !found
		}
		if fn := target.fn; fn.Pkg() != nil && firstParty.has(fn.Pkg().Path()) {
			pos := goSourcePosition(fset, repoPath, fn.Pos())
			if allowed == nil || allowed[repoRelSlash(repoPath, pos.Filename)] {
				found = true
			}
		}
		return !found
	})
	return found
}

// usedTables is the sorted keys of the tables pkg uses. Which variables
// hold functions is decided by their own package's files, so the list
// salts pkg's fingerprint: an unchanged reader is resolved again when a
// variable it uses gains or loses its functions.
func usedTables(serviceID, repoPath string, fset *token.FileSet, pkg *packages.Package, tables map[string]bool) []string {
	if pkg.TypesInfo == nil {
		return nil
	}
	var used []string
	for _, obj := range pkg.TypesInfo.Uses {
		if key, ok := tableKey(serviceID, repoPath, fset, obj); ok && tables[key] {
			used = append(used, key)
		}
	}
	slices.Sort(used)
	return slices.Compact(used)
}

// tableReadEdges is one edge from callerKey to each table body uses. An
// assignment to the variable itself is not a use.
func tableReadEdges(
	serviceID, repoPath string,
	fset *token.FileSet,
	info *types.Info,
	body ast.Node,
	callerKey, fromFile string,
	tables map[string]bool,
) []core.Edge {
	var edges []core.Edge
	written := map[ast.Expr]bool{}
	seen := map[string]bool{}
	write := func(e ast.Expr) {
		switch target := ast.Unparen(e).(type) {
		case *ast.Ident:
			written[target] = true
		case *ast.SelectorExpr:
			written[target.Sel] = true
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range node.Lhs {
				write(lhs)
			}
		case *ast.RangeStmt:
			if node.Tok == token.ASSIGN {
				write(node.Key)
				write(node.Value)
			}
		case *ast.Ident:
			if written[node] {
				return true
			}
			key, ok := tableKey(serviceID, repoPath, fset, info.Uses[node])
			if ok && tables[key] && !seen[key] {
				seen[key] = true
				edges = append(edges, core.Edge{
					FromService: serviceID, FromFile: fromFile,
					FromSymbol: callerKey, ToSymbol: key, Kind: core.EdgeFuncValue,
				})
			}
		}
		return true
	})
	return edges
}
