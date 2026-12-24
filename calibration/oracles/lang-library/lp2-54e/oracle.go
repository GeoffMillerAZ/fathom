//go:build ignore

// oracle grades the routes call table against go/types. It loads the packages and test packages of
// one subject that write the name Handle or HandleFunc, for linux and for darwin. Each use of
// http.Handle, http.HandleFunc and the two ServeMux methods is a native registration. A use of the
// same names on any other type is another callee. It compares both with view.ReadCallKeys over the
// same tree. Only files the type checker loaded are judged. Run it from the module root:
//
//	CGO_ENABLED=0 go run ./calibration/oracles/lang-library/lp2-54e/oracle.go SUBJECT_DIR
package main

import (
	"context"
	"encoding/json"
	"go/ast"
	"go/token"
	"go/types"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/tools/go/packages"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type key struct {
	path       string
	start, end int
}

type use struct {
	// row is the table row of a net/http callee and empty for any other callee.
	row string
	// receiver is the type of another callee.
	receiver string
	called   bool
	literal  bool
	value    string
	line     int
}

var (
	written = regexp.MustCompile(`\bHandle(Func)?\b`)
	rowOf   = map[string]string{
		"net/http.Handle": "go-http-handle", "net/http.HandleFunc": "go-http-handlefunc",
		"(*net/http.ServeMux).Handle":     "go-http-servemux-handle",
		"(*net/http.ServeMux).HandleFunc": "go-http-servemux-handlefunc",
	}
)

func main() {
	root, err := filepath.Abs(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		log.Fatal(err)
	}
	patterns := packageDirs(root)
	var mu sync.Mutex
	var wait sync.WaitGroup
	typed, uses, typeErrors := map[string]bool{}, map[key]use{}, 0
	for _, system := range []string{"linux", "darwin"} {
		wait.Go(func() {
			pkgs, err := packages.Load(&packages.Config{
				Dir: root, Tests: true, Env: append(os.Environ(), "GOWORK=off", "CGO_ENABLED=0", "GOOS="+system),
				Mode: packages.NeedName | packages.NeedFiles | packages.NeedCompiledGoFiles | packages.NeedImports |
					packages.NeedDeps | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo,
			}, patterns...)
			if err != nil {
				log.Fatal(err)
			}
			mu.Lock()
			defer mu.Unlock()
			for _, pkg := range pkgs {
				typeErrors += len(pkg.Errors)
				for _, one := range pkg.Errors {
					log.Println(system, one)
				}
				for _, file := range pkg.Syntax {
					rel, err := filepath.Rel(root, pkg.Fset.Position(file.Pos()).Filename)
					if err != nil || strings.HasPrefix(rel, "..") {
						continue
					}
					typed[filepath.ToSlash(rel)] = true
					collect(pkg.Fset, pkg.TypesInfo, file, filepath.ToSlash(rel), uses)
				}
			}
		})
	}
	got, err := view.ReadCallKeys(context.Background(), os.DirFS(root), "routes", view.TreeOptions{})
	if err != nil {
		log.Fatal(err)
	}
	wait.Wait()

	counts := map[string]int{"typed_files": len(typed), "type_errors": typeErrors, "files_read": got.FilesRead}
	others := map[string]int{}
	for _, one := range uses {
		if one.row != "" {
			counts["native"]++
			if !one.called {
				counts["native_not_called"]++
			} else if !one.literal {
				counts["native_not_literal"]++
			}
		} else if one.called {
			counts["other_calls"]++
			others[one.receiver]++
		} else {
			counts["other_not_called"]++
		}
	}
	for _, skip := range got.Skipped {
		if skip.Reason != view.SkipUnmeasuredDialect {
			counts["skipped_"+skip.Reason]++
		}
	}
	var wrong, unresolved []string
	found := map[key]bool{}
	for _, s := range got.Sites {
		if !typed[s.Path] {
			counts["sites_outside_typed_files"]++
			continue
		}
		at := key{s.Path, s.Range.StartByte, s.Range.EndByte}
		place := s.Path + ":" + strconv.FormatUint(uint64(s.Range.Line), 10)
		want, ok := uses[at]
		found[at] = true
		counts["class_"+s.Class]++
		switch {
		case s.Class == view.CallKeyUnresolved:
			switch {
			case !ok:
				counts["unresolved_on_no_use"]++
				wrong = append(wrong, "no-use "+place)
			case want.row != "":
				counts["unresolved_native"]++
				unresolved = append(unresolved, place)
			default:
				counts["unresolved_other"]++
			}
		case !ok || want.row == "":
			counts["reported"]++
			counts["false_route"]++
			wrong = append(wrong, "false-route "+place)
		default:
			counts["reported"]++
			method, _, hasMethod := strings.Cut(want.value, " ")
			if !hasMethod {
				method = ""
			}
			literal := s.Class == view.CallKeyLiteral
			if s.Row != want.row || (literal || s.Class == view.CallKeyWithheld) != want.literal ||
				literal && (s.Key != want.value || s.Method != method) {
				counts["wrong_answer"]++
				wrong = append(wrong, "wrong-answer "+place)
				continue
			}
			counts["matched"]++
		}
	}
	for at, one := range uses {
		if !found[at] && one.row != "" {
			counts["silent_native"]++
			wrong = append(wrong, "silent "+at.path+":"+strconv.Itoa(one.line))
		}
	}
	slices.Sort(wrong)
	slices.Sort(unresolved)
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", " ")
	if err := encoder.Encode(struct {
		Counts     map[string]int `json:"counts"`
		Others     map[string]int `json:"other_calls_by_type"`
		Wrong      []string       `json:"wrong"`
		Unresolved []string       `json:"unresolved_native"`
	}{counts, others, wrong, unresolved}); err != nil {
		log.Fatal(err)
	}
}

// packageDirs names each directory with a Go file that writes one of the two names.
func packageDirs(root string) []string {
	seen := map[string]bool{}
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && (entry.Name() == ".git" || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if !entry.Type().IsRegular() || filepath.Ext(name) != ".go" {
			return nil
		}
		source, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if written.Match(source) {
			rel, err := filepath.Rel(root, filepath.Dir(name))
			if err != nil {
				return err
			}
			seen["./"+filepath.ToSlash(rel)] = true
		}
		return nil
	})
	if err != nil {
		log.Fatal(err)
	}
	var out []string
	for dir := range seen {
		out = append(out, dir)
	}
	slices.Sort(out)
	return out
}

func collect(set *token.FileSet, info *types.Info, file *ast.File, path string, out map[key]use) {
	var stack []ast.Node
	ast.Inspect(file, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		id, ok := n.(*ast.Ident)
		if !ok || id.Name != "Handle" && id.Name != "HandleFunc" {
			return true
		}
		object := info.Uses[id]
		if object == nil {
			return true
		}
		if _, isType := object.(*types.TypeName); isType {
			return true
		}
		i, expr := len(stack)-1, ast.Expr(id)
		one := use{receiver: "no receiver", line: set.Position(id.Pos()).Line}
		if sel, ok := stack[i-1].(*ast.SelectorExpr); ok && sel.Sel == id {
			expr, i = sel, i-1
			if picked := info.Selections[sel]; picked != nil {
				one.receiver = types.TypeString(picked.Recv(), nil)
			}
		}
		if fn, ok := object.(*types.Func); ok {
			one.row = rowOf[fn.FullName()]
		}
		for {
			paren, ok := stack[i-1].(*ast.ParenExpr)
			if !ok {
				break
			}
			expr, i = paren, i-1
		}
		var node ast.Node = expr
		if call, ok := stack[i-1].(*ast.CallExpr); ok && call.Fun == expr {
			node, one.called = call, true
			if len(call.Args) > 0 {
				if lit, ok := ast.Unparen(call.Args[0]).(*ast.BasicLit); ok && lit.Kind == token.STRING {
					value, err := strconv.Unquote(lit.Value)
					one.literal, one.value = err == nil, value
				}
			}
		}
		out[key{path, set.Position(node.Pos()).Offset, set.Position(node.End()).Offset}] = one
		return true
	})
}
