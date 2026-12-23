//go:build ignore

// oracle grades the env call table against go/types. It loads every package and test package of
// one subject with go/packages, takes each use of os.Getenv, os.LookupEnv and os.Environ as a
// native site, and compares them with view.ReadCallKeys over the same tree. Only files the type
// checker loaded are judged. Run it from the module root:
//
//	CGO_ENABLED=0 go run ./calibration/oracles/lang-library/lp2-54a/oracle.go SUBJECT_DIR
package main

import (
	"context"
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

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type key struct {
	path, row  string
	start, end int
}

type native struct {
	literal bool
	value   string
}

var rowOf = map[string]string{"Getenv": "go-os-getenv", "LookupEnv": "go-os-lookupenv", "Environ": "go-os-environ"}

func main() {
	root, err := filepath.Abs(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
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
	typed, sites, typeErrors := map[string]bool{}, map[key]native{}, 0
	for _, pkg := range pkgs {
		typeErrors += len(pkg.Errors)
		for _, file := range pkg.Syntax {
			name := pkg.Fset.Position(file.Pos()).Filename
			rel, err := filepath.Rel(root, name)
			if err != nil || strings.HasPrefix(rel, "..") {
				continue
			}
			rel = filepath.ToSlash(rel)
			typed[rel] = true
			collect(pkg.Fset, pkg.TypesInfo, file, rel, sites)
		}
	}
	got, err := view.ReadCallKeys(context.Background(), os.DirFS(root), "env", view.TreeOptions{})
	if err != nil {
		log.Fatal(err)
	}
	report := map[string]int{"typed_files": len(typed), "type_errors": typeErrors, "native": len(sites), "files_read": got.FilesRead}
	for _, skip := range got.Skipped {
		if skip.Reason != view.SkipUnmeasuredDialect {
			report["skipped_"+skip.Reason]++
		}
	}
	for _, site := range sites {
		if !site.literal {
			report["native_not_literal"]++
		}
	}
	var wrong []string
	found := map[key]bool{}
	for _, s := range got.Sites {
		if !typed[s.Path] {
			report["sites_outside_typed_files"]++
			continue
		}
		at := key{s.Path, s.Row, s.Range.StartByte, s.Range.EndByte}
		want, ok := sites[at]
		report["engine"]++
		report["engine_"+s.Class]++
		if !ok {
			wrong = append(wrong, "extra "+s.Path+":"+strconv.FormatUint(s.Range.Line, 10))
			continue
		}
		found[at] = true
		report["matched"]++
		if s.Class == view.CallKeyLiteral && (!want.literal || want.value != s.Key) {
			report["false_literal"]++
			wrong = append(wrong, "false-literal "+s.Path+":"+strconv.FormatUint(s.Range.Line, 10))
		}
	}
	for at := range sites {
		if !found[at] {
			wrong = append(wrong, "missed "+at.path+" "+at.row+" byte "+strconv.Itoa(at.start))
		}
	}
	slices.Sort(wrong)
	if err := json.NewEncoder(os.Stdout).Encode(struct {
		Counts map[string]int `json:"counts"`
		Wrong  []string       `json:"wrong"`
	}{report, wrong}); err != nil {
		log.Fatal(err)
	}
}

func collect(set *token.FileSet, info *types.Info, file *ast.File, path string, out map[key]native) {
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
		if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "os" || fn.Signature().Recv() != nil || rowOf[fn.Name()] == "" {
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
		var site native
		if call, ok := stack[i-1].(*ast.CallExpr); ok && call.Fun == expr {
			node = call
			if len(call.Args) == 1 {
				if lit, ok := ast.Unparen(call.Args[0]).(*ast.BasicLit); ok && lit.Kind == token.STRING {
					value, err := strconv.Unquote(lit.Value)
					site = native{err == nil, value}
				}
			}
		}
		out[key{path, rowOf[fn.Name()], set.Position(node.Pos()).Offset, set.Position(node.End()).Offset}] = site
		return true
	})
}
