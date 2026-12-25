//go:build ignore

// oracle writes the native record of one subject's Go crypto calls. It loads every package and test
// package with go/packages and takes each use of a callee of the crypto table that go/types resolves
// to the standard library. The sites go to standard output, sorted, in the shape grade.py reads. The
// files the type checker loaded go to FILES. Run it from the module root:
//
//	CGO_ENABLED=0 go run ./calibration/oracles/lang-library/lp2-54f/oracle.go SUBJECT_DIR FILES
package main

import (
	"cmp"
	"encoding/json"
	"go/ast"
	"go/token"
	"go/types"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/packages"
)

type row struct {
	ID        string `json:"id"`
	Dialect   string `json:"dialect"`
	Module    string `json:"module"`
	Member    string `json:"member"`
	Form      string `json:"form"`
	Algorithm string `json:"algorithm"`
	KeyArg    int    `json:"key_arg"`
}

type site struct {
	Path      string `json:"path"`
	Row       string `json:"row"`
	Start     int    `json:"start"`
	End       int    `json:"end"`
	Class     string `json:"class"`
	Algorithm string `json:"algorithm,omitempty"`
	KeySize   int    `json:"key_size,omitempty"`
}

func main() {
	root, err := filepath.Abs(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		log.Fatal(err)
	}
	data, err := os.ReadFile("pkg/lang/view/calltables/crypto.json")
	if err != nil {
		log.Fatal(err)
	}
	var table struct{ Rows []row }
	if err := json.Unmarshal(data, &table); err != nil {
		log.Fatal(err)
	}
	rows := map[string]row{}
	for _, r := range table.Rows {
		if r.Dialect == "go" {
			rows[r.Module+"."+r.Member] = r
		}
	}
	// A subject may hold several modules.
	var modules []string
	if err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.Name() == "go.mod" {
			modules = append(modules, filepath.Dir(path))
		}
		return err
	}); err != nil {
		log.Fatal(err)
	}
	typed, sites, typeErrors := map[string]bool{}, map[string]site{}, 0
	for _, module := range modules {
		pkgs, err := packages.Load(&packages.Config{
			Dir: module, Tests: true, Env: append(os.Environ(), "GOWORK=off"),
			Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports |
				packages.NeedDeps | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
		}, "./...")
		if err != nil {
			log.Fatal(err)
		}
		for _, pkg := range pkgs {
			typeErrors += len(pkg.Errors)
			for _, file := range pkg.Syntax {
				rel, err := filepath.Rel(root, pkg.Fset.Position(file.Pos()).Filename)
				if err != nil || strings.HasPrefix(rel, "..") {
					continue
				}
				rel = filepath.ToSlash(rel)
				typed[rel] = true
				collect(pkg.Fset, pkg.TypesInfo, file, rel, rows, sites)
			}
		}
	}
	out := []site{}
	for _, s := range sites {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b site) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), a.Start-b.Start)
	})
	var files []string
	for name := range typed {
		files = append(files, name)
	}
	slices.Sort(files)
	if err := os.WriteFile(os.Args[2], []byte(strings.Join(files, "\n")+"\n"), 0o600); err != nil {
		log.Fatal(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		log.Fatal(err)
	}
	log.Println("typed_files", len(files), "type_errors", typeErrors)
}

func collect(set *token.FileSet, info *types.Info, file *ast.File, path string, rows map[string]row, out map[string]site) {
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
		r, ok := rows[fn.Pkg().Path()+"."+fn.Name()]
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
		s := site{Path: path, Row: r.ID, Class: "literal", Algorithm: r.Algorithm}
		call, called := stack[i-1].(*ast.CallExpr)
		called = called && call.Fun == expr
		if called {
			node = call
		}
		if r.Form == "size" {
			s.Class = "computed"
			if called && r.KeyArg < len(call.Args) {
				if lit, ok := ast.Unparen(call.Args[r.KeyArg]).(*ast.BasicLit); ok {
					s.Class = "withheld"
					if n, err := strconv.ParseInt(lit.Value, 0, 64); err == nil && lit.Kind == token.INT && n > 0 && n <= 65536 {
						s.Class, s.KeySize = "literal", int(n)
					}
				}
			}
		}
		s.Start, s.End = set.Position(node.Pos()).Offset, set.Position(node.End()).Offset
		out[path+":"+strconv.Itoa(s.Start)] = s
		return true
	})
}
