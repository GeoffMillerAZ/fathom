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
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func readEnv(t *testing.T, fsys fstest.MapFS) view.CallKeyResult {
	t.Helper()
	got, err := view.ReadCallKeys(context.Background(), fsys, "env", view.TreeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestReadCallKeysClasses(t *testing.T) {
	// Each name is a valid variable name, so only its credential shape withholds it.
	token := "gh" + "p_" + strings.Repeat("aB3", 12)
	cloud := "AK" + "IA" + "ABCDEFGHIJKLMNOP"
	noisy := "q7Rk2mZp9XvT4bNc8LsW1yHd"
	// Letters only, so only the issued prefix withholds each. The last two are real variable names.
	letters := strings.Repeat("aBcDeFgH", 8)
	issued := []string{"hf_" + letters[:34], "sk_" + "live_" + letters[:24], "npm_" + letters[:36],
		"github_" + "pat_" + letters[:22] + "_" + letters[:59]}
	var more string
	for _, name := range append(issued, "npm_config_registry", "hf_HOME") {
		more += "os.Getenv(\"" + name + "\")\n"
	}
	src := "package p\nimport \"os\"\nfunc f(k string) {\n" +
		"os.Getenv(\"API_TOKEN\")\nos.Getenv(k)\nos.Environ()\nos.Getenv(\"not a name\")\nos.Getenv(\"\")\n" +
		"os.Getenv(\"" + token + "\")\nos.Getenv(\"" + cloud + "\")\nos.Getenv(\"X_" + noisy + "\")\n" + more + "}\n"
	got := readEnv(t, fstest.MapFS{"a.go": {Data: []byte(src)}})
	var classes []string
	for _, s := range got.Sites {
		classes = append(classes, s.Class+":"+s.Key+":"+s.Row)
	}
	want := []string{
		"literal:API_TOKEN:go-os-getenv", "computed::go-os-getenv", "whole::go-os-environ",
		"withheld::go-os-getenv", "withheld::go-os-getenv", "withheld::go-os-getenv",
		"withheld::go-os-getenv", "withheld::go-os-getenv",
		"withheld::go-os-getenv", "withheld::go-os-getenv", "withheld::go-os-getenv", "withheld::go-os-getenv",
		"literal:npm_config_registry:go-os-getenv", "literal:hf_HOME:go-os-getenv",
	}
	if !reflect.DeepEqual(classes, want) {
		t.Fatalf("got %q", classes)
	}
	if s := got.Sites[0].Range; s.Line != 4 || s.Col != 1 || s.EndCol != 23 {
		t.Fatalf("span %+v", s)
	}
}

func TestReadCallKeysBindsByImport(t *testing.T) {
	got := readEnv(t, fstest.MapFS{
		"unbound.go": {Data: []byte("package p\nfunc f() { os.Getenv(\"A\") }\n")},
		"other.go":   {Data: []byte("package p\nimport \"example.com/x/os\"\nfunc f() { os.Getenv(\"B\") }\n")},
		"alias.go":   {Data: []byte("package p\nimport goos \"os\"\nfunc f() { os.Getenv(\"C\"); x.Getenv(\"D\") }\n")},
	})
	var sites []string
	for _, s := range got.Sites {
		sites = append(sites, s.Path+":"+s.Class+":"+s.Key)
	}
	if want := []string{"alias.go:unresolved:", "unbound.go:unresolved:"}; !reflect.DeepEqual(sites, want) {
		t.Fatalf("got %q", sites)
	}
}

func TestReadCallKeysNamesWhatItDidNotRead(t *testing.T) {
	got := readEnv(t, fstest.MapFS{
		"bad.go":  {Data: []byte("package p\nfunc {")},
		"main.rb": {Data: []byte("ENV\n")},
	})
	want := []view.TreeSkip{{Path: "bad.go", Reason: "unreadable"}, {Path: "main.rb", Reason: view.SkipUnmeasuredDialect}}
	if !reflect.DeepEqual(got.Skipped, want) || got.FilesRead != 0 || got.Sites == nil {
		t.Fatalf("got %+v", got)
	}
	var callees []string
	for _, c := range got.LookedFor {
		callees = append(callees, c.Callee)
	}
	if want := []string{"os.Environ", "os.ExpandEnv", "os.Getenv", "os.LookupEnv", "syscall.Environ", "syscall.Getenv", "process.env", "process.env[]", "os.environ", "os.environ.get", "os.environ[]", "os.getenv"}; !reflect.DeepEqual(callees, want) {
		t.Fatalf("looked for %q", callees)
	}
	if _, err := view.ReadCallKeys(context.Background(), fstest.MapFS{}, "nope", view.TreeOptions{}); err == nil {
		t.Fatal("an unknown table was accepted")
	}
}

type envSite struct {
	path       string
	start, end int
	callee     string
	literal    bool
}

// typedEnvSites is the oracle: every use the type checker resolves to a table function of package os.
func typedEnvSites(t *testing.T, fset *token.FileSet, imp types.Importer, path string) []envSite {
	t.Helper()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}}
	// Each fixture is checked alone. An error is expected where it names a type of a sibling file.
	conf := types.Config{Importer: imp, Error: func(error) {}}
	sibling, err := parser.ParseFile(fset, "sibling.go", "package fixture\ntype fake struct{}\nfunc (fake) Getenv(string) string { return \"\" }\n", 0)
	if err != nil {
		t.Fatal(err)
	}
	files := []*ast.File{file}
	if filepath.Base(path) == "alias.go" {
		files = append(files, sibling)
	}
	_, _ = conf.Check("fixture", fset, files, info)
	var out []envSite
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
		if !ok || fn.Pkg() == nil || fn.Pkg().Path() != "os" || fn.Signature().Recv() != nil ||
			!slices.Contains([]string{"Getenv", "LookupEnv", "Environ"}, fn.Name()) {
			return true
		}
		i := len(stack) - 1
		var expr ast.Expr = id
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
		literal := false
		if call, ok := stack[i-1].(*ast.CallExpr); ok && call.Fun == expr {
			node = call
			if len(call.Args) == 1 {
				lit, ok := ast.Unparen(call.Args[0]).(*ast.BasicLit)
				literal = ok && lit.Kind == token.STRING
			}
		}
		out = append(out, envSite{filepath.Base(path), fset.Position(node.Pos()).Offset, fset.Position(node.End()).Offset, "os." + fn.Name(), literal})
		return true
	})
	return out
}

func TestGoCallKeysAgreeWithTypeChecker(t *testing.T) {
	paths, err := filepath.Glob("testdata/callkeys/*.go")
	if err != nil || len(paths) == 0 {
		t.Fatal("no fixtures", err)
	}
	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "source", nil)
	tree := fstest.MapFS{}
	var want []envSite
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		tree[filepath.Base(p)] = &fstest.MapFile{Data: src}
		want = append(want, typedEnvSites(t, fset, imp, p)...)
	}
	result := readEnv(t, tree)
	callee := map[string]string{}
	for _, c := range result.LookedFor {
		callee[c.Row] = c.Callee
	}
	var got []envSite
	for _, s := range result.Sites {
		got = append(got, envSite{s.Path, s.Range.StartByte, s.Range.EndByte, callee[s.Row], s.Class == view.CallKeyLiteral})
	}
	if len(want) < 15 || !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

func TestReadCallKeysReadsTheNamesOfAnExpandedTemplate(t *testing.T) {
	got := readEnv(t, fstest.MapFS{"a.go": {Data: []byte("package p\nimport (\n\"os\"\n\"syscall\"\n)\nfunc f(s string) {\n" +
		"os.ExpandEnv(\"$HOME/${CACHE}/$HOME/$1\")\nos.ExpandEnv(\"plain\")\nos.ExpandEnv(s)\n" +
		"syscall.Getenv(\"SYS\")\nsyscall.Environ()\n}\n")}})
	var seen []string
	for _, s := range got.Sites {
		seen = append(seen, fmt.Sprintf("%d %s %s %s", s.Range.Line, s.Row, s.Class, s.Key))
	}
	want := []string{
		"7 go-os-expandenv literal HOME", "7 go-os-expandenv literal CACHE", "7 go-os-expandenv withheld ",
		"9 go-os-expandenv computed ", "10 go-syscall-getenv literal SYS", "11 go-syscall-environ whole ",
	}
	if !slices.Equal(seen, want) {
		t.Fatalf("got %q", seen)
	}
}
