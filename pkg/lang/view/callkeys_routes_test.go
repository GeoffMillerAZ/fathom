package view_test

import (
	"context"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func readRoutes(t *testing.T, fsys fstest.MapFS) view.CallKeyResult {
	t.Helper()
	got, err := view.ReadCallKeys(context.Background(), fsys, "routes", view.TreeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// routeClasses reads one function body whose parameters are m, a mux, and h, a handler.
func routeClasses(t *testing.T, body string) []string {
	t.Helper()
	src := "package p\nimport \"net/http\"\nfunc f(m *http.ServeMux, h http.Handler) {\n" + body + "\n}\n"
	out := []string{}
	for _, s := range readRoutes(t, fstest.MapFS{"a.go": {Data: []byte(src)}}).Sites {
		out = append(out, strings.TrimSpace(s.Class+" "+s.Method+"|"+s.Key))
	}
	return out
}

func TestBindMuxReceiverLeavesWhatTheFileDoesNotProve(t *testing.T) {
	for name, src := range map[string]string{
		"field of another file":    "import \"net/http\"\nfunc f(s *server, h http.Handler) { s.mux.Handle(\"/a\", h) }",
		"variable of another file": "import \"net/http\"\nfunc f(h http.Handler) { mux.Handle(\"/a\", h) }",
		"package not imported":     "func f(h any) { http.Handle(\"/a\", h) }",
		"another router":           "import \"example.com/mux\"\nfunc f(r *mux.Router) { r.Handle(\"/a\", nil) }",
		"another mux":              "import \"example.com/http\"\nfunc f() { m := http.NewServeMux(); m.Handle(\"/a\", nil) }",
		"a defined type":           "import \"net/http\"\ntype mux http.ServeMux\nfunc f(m mux) { m.Handle(\"/a\", nil) }",
		"a method expression":      "import \"net/http\"\nfunc f(m *http.ServeMux) { (*http.ServeMux).Handle(m, \"/a\", nil) }",
		"new":                      "import \"net/http\"\nfunc f() { m := new(http.ServeMux); m.Handle(\"/a\", nil) }",
		"a cycle":                  "var a = b\nvar b = a\nfunc f() { a.Handle(\"/a\", nil) }",
		"a field cycle":            "var a = a.a\nfunc f() { a.Handle(\"/a\", nil) }",
	} {
		sites := readRoutes(t, fstest.MapFS{"a.go": {Data: []byte("package p\n" + src + "\n")}}).Sites
		if len(sites) != 1 || sites[0].Class != view.CallKeyUnresolved || sites[0].Key != "" || sites[0].Method != "" {
			t.Errorf("%s: got %+v", name, sites)
		}
	}
	// A function of a package that is proven to be another one is not a receiver.
	other := "package p\nimport \"example.com/mux\"\nfunc f() { mux.Handle(\"/a\", nil) }\n"
	if sites := readRoutes(t, fstest.MapFS{"a.go": {Data: []byte(other)}}).Sites; len(sites) != 0 {
		t.Errorf("another package: got %+v", sites)
	}
}

func TestReadCallKeysRoutePatterns(t *testing.T) {
	noisy := "q7Rk2mZp9XvT4bNc8LsW1yHd"
	for pattern, want := range map[string]string{
		"/":                               "literal |/",
		"GET /api/v1/users/{userID}/keys": "literal GET|GET /api/v1/users/{userID}/keys",
		"example.com/":                    "literal |example.com/",
		"DELETE localhost:80/a/{b...}":    "literal DELETE|DELETE localhost:80/a/{b...}",
		"/a.b/{$}":                        "literal |/a.b/{$}",
		"":                                "withheld |",
		"no-slash":                        "withheld |",
		"GET  /two/spaces":                "withheld |",
		"GET /a b":                        "withheld |",
		"/a?token=b":                      "withheld |",
		"postgres://user:word@host/db":    "withheld |",
		"/hook/" + noisy:                  "withheld |",
		"/{" + noisy + "}":                "withheld |",
		"/" + "gh" + "p_" + noisy + noisy: "withheld |",
		"/wJalr" + "XUtnFEMI/K7MDENG/bPx" + "RfiCY": "withheld |",
		// The separators cut each run into parts that are too short to judge alone.
		"/{q7Rk_2mZp_9XvT_4bNc_8LsW_1yHd}":       "withheld |",
		"/{q7Rk_2mZp_9XvT_4bNc_8LsW_1yHd...}":    "withheld |",
		"/{q7Rk2mZp}/{X9vT4bNc}/{L8sW1yHd}":      "withheld |",
		"/{q7Rk.2mZp.9XvT.4bNc.8LsW.1yHd}":       "withheld |",
		"/{q7Rk-2mZp-9XvT-4bNc-8LsW-1yHd}":       "withheld |",
		"/{organizationID}/{user_id2}/{path...}": "literal |/{organizationID}/{user_id2}/{path...}",
	} {
		got := routeClasses(t, "m.Handle("+strconv.Quote(pattern)+", h)")
		if !slices.Equal(got, []string{want}) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestReadCallKeysRoutesNamesWhatItDidNotRead(t *testing.T) {
	got := readRoutes(t, fstest.MapFS{
		"a.py": {Data: []byte("import os\n")},
		"a.ts": {Data: []byte("app.get('/a');\n")},
	})
	want := []view.TreeSkip{{Path: "a.py", Reason: view.SkipUnmeasuredDialect}, {Path: "a.ts", Reason: view.SkipUnmeasuredDialect}}
	if got.Table != "routes" || got.FilesRead != 0 || !slices.Equal(got.Skipped, want) {
		t.Fatalf("got %+v", got)
	}
	var callees []string
	for _, c := range got.LookedFor {
		callees = append(callees, c.Callee)
	}
	if want := []string{"net/http.Handle", "net/http.HandleFunc", "net/http.ServeMux.Handle", "net/http.ServeMux.HandleFunc"}; !slices.Equal(callees, want) {
		t.Fatalf("looked for %q", callees)
	}
}

// typedRoutes is the oracle: every use of Handle and HandleFunc, by its position. The value names
// the net/http callee with its literal pattern, or is empty for a callee of another type.
func typedRoutes(t *testing.T, fset *token.FileSet, imp types.Importer, path string, out map[string]string) {
	t.Helper()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	if _, err := (&types.Config{Importer: imp}).Check("fixture", fset, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	calls := map[ast.Expr]*ast.CallExpr{}
	ast.Inspect(file, func(n ast.Node) bool {
		var id *ast.Ident
		expr, _ := n.(ast.Expr)
		switch n := n.(type) {
		case *ast.CallExpr:
			calls[n.Fun] = n
		case *ast.SelectorExpr:
			id = n.Sel
		case *ast.Ident:
			// A bare name is a callee of the dot import.
			if fn, ok := info.Uses[n].(*types.Func); ok && fn.Signature().Recv() == nil && calls[n] != nil {
				id = n
			}
		}
		if id == nil || id.Name != "Handle" && id.Name != "HandleFunc" {
			return true
		}
		fn, ok := info.Uses[id].(*types.Func)
		if !ok {
			return true
		}
		node, native := ast.Node(expr), ""
		call := calls[expr]
		if call != nil {
			node = call
		}
		if fn.Pkg().Path() == "net/http" {
			native = strings.NewReplacer("(*", "", ")", "").Replace(fn.FullName())
			if call != nil {
				if lit, ok := ast.Unparen(call.Args[0]).(*ast.BasicLit); ok {
					value, err := strconv.Unquote(lit.Value)
					if err != nil {
						t.Fatal(err)
					}
					native += " " + value
				}
			}
		}
		out[routeAt(path, fset.Position(node.Pos()).Offset, fset.Position(node.End()).Offset)] = native
		return true
	})
}

func routeAt(path string, start, end int) string {
	return fmt.Sprintf("%s:%d-%d", filepath.Base(path), start, end)
}

func TestGoRoutesAgreeWithTypeChecker(t *testing.T) {
	paths, err := filepath.Glob("testdata/callkeys-routes/*.go")
	if err != nil || len(paths) != 4 {
		t.Fatal("fixtures", paths, err)
	}
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "source", nil)
	tree, native := fstest.MapFS{}, map[string]string{}
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		tree[filepath.Base(p)] = &fstest.MapFile{Data: src}
		typedRoutes(t, fset, imp, p, native)
	}
	result := readRoutes(t, tree)
	callee := map[string]string{}
	for _, c := range result.LookedFor {
		callee[c.Row] = c.Callee
	}
	routes, unproven, others := 0, 0, 0
	for _, s := range result.Sites {
		at := routeAt(s.Path, s.Range.StartByte, s.Range.EndByte)
		want, ok := native[at]
		delete(native, at)
		got := callee[s.Row]
		if s.Class == view.CallKeyLiteral {
			got += " " + s.Key
		}
		switch {
		case !ok:
			t.Errorf("%s: no such use", at)
		case s.Class == view.CallKeyUnresolved && want != "" && s.Path == "unproven.go":
			unproven++
		case s.Class == view.CallKeyUnresolved && want == "":
			others++
		case s.Class == view.CallKeyUnresolved || got != want:
			t.Errorf("%s: got %s %q, want %q", at, s.Class, got, want)
		default:
			routes++
		}
	}
	if len(native) != 0 || routes != 22 || unproven != 5 || others != 6 {
		t.Fatalf("%d routes, %d unproven, %d others, missed %v", routes, unproven, others, native)
	}
}
