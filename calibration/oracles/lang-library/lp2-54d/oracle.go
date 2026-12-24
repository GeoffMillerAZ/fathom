//go:build ignore

// oracle is the native record of the Go rows of a caller table, from go/types. It loads every
// package and test package of one subject with go/packages and takes each use of a table function
// as a native site. A call without the key argument is classed omitted. Prints the typed files and
// the sites as JSON. Run it from the module root:
//
//	CGO_ENABLED=0 go run ./calibration/oracles/lang-library/lp2-54d/oracle.go TABLES.json SUBJECT_DIR
package main

import (
	"encoding/json"
	"go/ast"
	"go/token"
	"go/types"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

type row struct {
	ID      string `json:"id"`
	Dialect string `json:"dialect"`
	Module  string `json:"module"`
	Member  string `json:"member"`
	KeyArg  int    `json:"key_arg"`
}

type site struct {
	Path  string `json:"path"`
	Row   string `json:"row"`
	Start int    `json:"start"`
	End   int    `json:"end"`
	Class string `json:"class"`
	Key   string `json:"key,omitempty"`
}

func main() {
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	var rows []row
	if err := json.Unmarshal(data, &rows); err != nil {
		log.Fatal(err)
	}
	callees := map[string]row{}
	for _, r := range rows {
		if r.Dialect == "go" {
			callees[r.Module+"."+r.Member] = r
		}
	}
	root, err := filepath.Abs(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		log.Fatal(err)
	}
	pkgs, err := packages.Load(&packages.Config{
		Dir: root, Tests: true, Env: append(os.Environ(), "GOWORK=off"),
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports |
			packages.NeedDeps | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
	}, "./...")
	if err != nil {
		log.Fatal(err)
	}
	typed, sites := map[string]bool{}, map[string]site{}
	for _, pkg := range pkgs {
		// A file of a package with an error may hold uses the checker did not resolve.
		if len(pkg.Errors) > 0 {
			log.Printf("package with errors left out: %d errors", len(pkg.Errors))
			continue
		}
		for _, file := range pkg.Syntax {
			rel, err := filepath.Rel(root, pkg.Fset.Position(file.Pos()).Filename)
			if err != nil || strings.HasPrefix(rel, "..") {
				continue
			}
			rel = filepath.ToSlash(rel)
			typed[rel] = true
			collect(pkg.Fset, pkg.TypesInfo, file, rel, callees, sites)
		}
	}
	out := slices.SortedFunc(maps.Values(sites), func(a, b site) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return a.Start - b.Start
	})
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Files []string `json:"files"`
		Sites []site   `json:"sites"`
	}{slices.Sorted(maps.Keys(typed)), out}); err != nil {
		log.Fatal(err)
	}
}

func collect(set *token.FileSet, info *types.Info, file *ast.File, path string, callees map[string]row, out map[string]site) {
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		fn, ok := info.Uses[id].(*types.Func)
		if !ok || fn.Pkg() == nil || fn.Signature().Recv() != nil {
			return true
		}
		r, ok := callees[fn.Pkg().Path()+"."+fn.Name()]
		if !ok {
			return true
		}
		i, expr := len(stack)-1, ast.Expr(id)
		if sel, ok := stack[i-1].(*ast.SelectorExpr); ok && sel.Sel == id {
			expr, i = sel, i-1
		}
		for {
			paren, ok := stack[i-1].(*ast.ParenExpr)
			if !ok {
				break
			}
			expr, i = paren, i-1
		}
		var node ast.Node = expr
		s := site{Path: path, Row: r.ID, Class: "computed"}
		if call, ok := stack[i-1].(*ast.CallExpr); ok && call.Fun == expr {
			node = call
			switch {
			case call.Ellipsis.IsValid() && r.KeyArg >= len(call.Args)-1:
			case r.KeyArg >= len(call.Args):
				s.Class = "omitted"
			default:
				if lit, ok := ast.Unparen(call.Args[r.KeyArg]).(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if value, err := strconv.Unquote(lit.Value); err == nil {
						s.Class, s.Key = "literal", value
					}
				}
			}
		}
		s.Start, s.End = set.Position(node.Pos()).Offset, set.Position(node.End()).Offset
		out[path+" "+strconv.Itoa(s.Start)] = s
		return true
	})
}
