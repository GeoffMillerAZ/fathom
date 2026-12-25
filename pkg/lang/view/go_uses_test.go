package view

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

var goUsesSeed = map[string]string{
	"go.mod": "module example.test/m\n\ngo 1.22\n",
	"lib/a.go": `package lib

type T struct{ Run int }

func (T) Make() {}

type I interface{ Make() }

const Max = 3

var Count = Max

func Make() T { return T{} }

func Run() {
	Make()
	Run := 1
	_ = Run
	_ = T{Run: Run}
Make:
	for {
		break Make
	}
}
`,
	"lib/b.go": `package lib

type E struct{ T }

func other(T) {
	var t T
	t.Make()
	Run()
	_ = Count
	Make := func() {}
	Make()
}

var keys = map[int]string{Max: "Make"}
`,
	"lib/x_test.go": "package lib_test\n\nimport \"example.test/m/lib\"\n\nvar _ = lib.Make\n",
	"app/main.go": `package main

import (
	l "example.test/m/lib"
)

func main() {
	_ = l.Make()
	var t l.T
	t.Make()
	l.Run()
	_ = l.Count + l.Max
}

func shadow(l struct{ Make func() }) { l.Make() }
`,
	"other/o.go":   "package other\n\nimport \"example.test/m/lib\"\n\nvar _ = lib.E{T: lib.Make()}\n",
	"dot/d.go":     "package dot\n\nimport . \"example.test/m/lib\"\n\nvar _ = Make\n",
	"twice/t.go":   "package twice\n\nimport (\n\t\"example.test/m/lib\"\n\tq \"example.test/m/lib\"\n)\n\nvar _, _ = lib.Make, q.Make\n",
	"same/same.go": "package lib\n\nfunc Make() {}\n\nvar _ = Make\n",
}

func goUsesMap(files map[string]string) fstest.MapFS {
	out := fstest.MapFS{}
	for name, text := range files {
		out[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return out
}

type seedImporter struct {
	set   *token.FileSet
	files map[string]string
	info  *types.Info
	done  map[string]*types.Package
	fail  func(error)
}

func (s *seedImporter) Import(importPath string) (*types.Package, error) {
	if p := s.done[importPath]; p != nil {
		return p, nil
	}
	dir := strings.TrimPrefix(importPath, "example.test/m/")
	return s.check(importPath, dir, func(name string) bool { return !strings.HasSuffix(name, "_test.go") }), nil
}

func (s *seedImporter) check(importPath, dir string, keep func(string) bool) *types.Package {
	var parsed []*ast.File
	for name, text := range s.files {
		if path.Dir(name) == dir && strings.HasSuffix(name, ".go") && keep(name) {
			file, err := parser.ParseFile(s.set, name, text, 0)
			if err != nil {
				s.fail(err)
			}
			parsed = append(parsed, file)
		}
	}
	config := types.Config{Importer: s, Error: s.fail}
	p, _ := config.Check(importPath, s.set, parsed, s.info)
	s.done[importPath] = p
	return p
}

func TestGoUsesMatchGoTypes(t *testing.T) {
	set := token.NewFileSet()
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	imp := &seedImporter{set: set, files: goUsesSeed, info: info, done: map[string]*types.Package{}, fail: func(err error) { t.Fatal(err) }}
	lib, _ := imp.Import("example.test/m/lib")
	imp.check("example.test/m/lib_test", "lib", func(name string) bool { return strings.HasSuffix(name, "_test.go") })
	for _, dir := range []string{"app", "other", "dot", "twice"} {
		imp.check("example.test/m/"+dir, dir, func(string) bool { return true })
	}
	place := func(file string, offset int) string { return file + ":" + strconv.Itoa(offset) }
	for _, name := range []string{"T", "I", "Max", "Count", "Make", "Run", "E", "other", "keys"} {
		object := lib.Scope().Lookup(name)
		var want []string
		for _, ids := range []map[*ast.Ident]types.Object{info.Uses, info.Defs} {
			for id, got := range ids {
				if got == object {
					at := set.Position(id.Pos())
					want = append(want, place(at.Filename, at.Offset))
				}
			}
		}
		file := "lib/a.go"
		if name == "E" || name == "other" || name == "keys" {
			file = "lib/b.go"
		}
		report, err := ReadGoUses(context.Background(), goUsesMap(goUsesSeed), file, name, TreeOptions{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var got, unknown []string
		for _, f := range report.Files {
			for _, r := range f.Ranges {
				got = append(got, place(f.Path, int(r.StartByte)))
			}
			for _, u := range f.Unknown {
				unknown = append(unknown, place(f.Path, int(u.Range.StartByte)))
			}
		}
		for _, at := range got {
			if !slices.Contains(want, at) {
				t.Errorf("%s: extra %s", name, at)
			}
		}
		for _, at := range want {
			if !slices.Contains(got, at) && !slices.Contains(unknown, at) {
				t.Errorf("%s: missed %s", name, at)
			}
		}
		if wantUnknown := map[string]int{"Make": 1, "Max": 1, "T": 0}; name == "Make" || name == "Max" || name == "T" {
			if len(unknown) != wantUnknown[name] {
				t.Errorf("%s: unknown %v", name, unknown)
			}
		}
	}
}

func TestGoUsesUnknownAndRefusals(t *testing.T) {
	reasons := func(files map[string]string) (out []string) {
		report, err := ReadGoUses(context.Background(), goUsesMap(files), "p/a.go", "p.F", TreeOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range report.Files {
			for _, u := range f.Unknown {
				out = append(out, f.Path+" "+u.Reason)
			}
		}
		return out
	}
	source := "package p\n\nfunc F() {}\n"
	got := reasons(map[string]string{"p/a.go": source, "q/b.go": "package q\n\nimport \"x/p\"\n\nvar _ = p.F\n", "r/c.go": "package r\n\nfunc { F\n"})
	if want := []string{"q/b.go no-module-path", "r/c.go syntax-error"}; !slices.Equal(got, want) {
		t.Errorf("unknown %v, want %v", got, want)
	}
	got = reasons(map[string]string{"p/a.go": source, "q/b.go": "package q\n\nimport . \"x/p\"\n\nvar _ = F\n"})
	if want := []string{"q/b.go no-module-path"}; !slices.Equal(got, want) {
		t.Errorf("dot import without a module path: %v, want %v", got, want)
	}
	// A second module with the same path imports its own copy.
	got = reasons(map[string]string{"go.mod": "module m\n", "p/a.go": source, "copy/go.mod": "module m\n",
		"copy/q/b.go": "package q\n\nimport . \"m/p\"\n\nvar _ = F\n"})
	if len(got) != 0 {
		t.Errorf("duplicate module: %v", got)
	}
	files := map[string]string{"p/a.go": "package p\n\ntype T struct{ F int }\n\nfunc (T) M() {}\n\nfunc init() {}\n"}
	for _, name := range []string{"F", "M", "T.M", "init", "_", "q.T", "Gone"} {
		if _, err := ReadGoUses(context.Background(), goUsesMap(files), "p/a.go", name, TreeOptions{}); err == nil || err.Error() != "not-package-level" {
			t.Errorf("%s: %v", name, err)
		}
	}
}
