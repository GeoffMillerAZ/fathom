package view_test

import (
	goast "go/ast"
	goparser "go/parser"
	"go/token"
	"maps"
	"strings"
	"testing"

	cueast "cuelang.org/go/cue/ast"
	cueparser "cuelang.org/go/cue/parser"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	langcue "github.com/geoffmilleraz/fathom/pkg/lang/cue"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const (
	siblingGo = "package p\n\nconst a, b = 1, 2\n\nvar x, y = 1, 2\n\ntype A struct{ X, Y int }\n\n" +
		"type (B struct{ Z int }; C int)\n\ntype D int; func (D) M() {}\n\ntype E struct {\n\tF, G int\n}\n"
	siblingCUE = "package p\n\na: 1, b: {c: 2, d: 3}\n#D: {e: int}, f: \"x\"\ng: h: i: 1\n"
)

// outlineParents maps each node's name to its parent's name, "" for the top level. A module is named "<module>".
func outlineParents(t *testing.T, name, src string) map[string]string {
	t.Helper()
	rd, err := lang.New(langcue.Option())
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	d := view.Outline(name, resolveRead(t, rd, name, []byte(src)), view.OutlineOptions{})
	got := map[string]string{}
	var walk func([]view.OutlineNode, string)
	walk = func(ns []view.OutlineNode, parent string) {
		for _, n := range ns {
			id := n.Name
			if n.Kind == "module" || strings.HasSuffix(n.Key, ".<module>") {
				id = "<module>"
			}
			got[id] = parent
			walk(n.Children, id)
		}
	}
	walk(d.Nodes, "")
	return got
}

func goParents(t *testing.T) map[string]string {
	t.Helper()
	f, err := goparser.ParseFile(token.NewFileSet(), "a.go", siblingGo, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *goast.FuncDecl:
			want[d.Recv.List[0].Type.(*goast.Ident).Name+"."+d.Name.Name] = ""
		case *goast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *goast.ValueSpec:
					for _, n := range s.Names {
						want[n.Name] = ""
					}
				case *goast.TypeSpec:
					want[s.Name.Name] = ""
					if st, ok := s.Type.(*goast.StructType); ok {
						for _, field := range st.Fields.List {
							for _, n := range field.Names {
								want[s.Name.Name+"."+n.Name] = s.Name.Name
							}
						}
					}
				}
			}
		}
	}
	return want
}

func cueParents(t *testing.T) map[string]string {
	t.Helper()
	f, err := cueparser.ParseFile("a.cue", siblingCUE)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	var walk func(decls []cueast.Decl, parent string)
	walk = func(decls []cueast.Decl, parent string) {
		for _, decl := range decls {
			field, ok := decl.(*cueast.Field)
			if !ok {
				continue
			}
			name, _, err := cueast.LabelName(field.Label)
			if err != nil {
				t.Fatal(err)
			}
			if parent != "" {
				name = parent + "." + name
			}
			want[name] = parent
			if s, ok := field.Value.(*cueast.StructLit); ok {
				walk(s.Elts, name)
			}
		}
	}
	walk(f.Decls, "")
	return want
}

func TestOutlineSiblingsOnOneLine(t *testing.T) {
	cueWant := cueParents(t)
	cueWant["package/p"] = "" // the package clause
	for _, c := range []struct {
		file, src string
		want      map[string]string
	}{
		{"a.go", siblingGo, goParents(t)},
		{"a.cue", siblingCUE, cueWant},
		{"a.css", ":host, :root {\n  --c: red;\n}\n", map[string]string{"<module>": "", ":host": "<module>", ":root": "<module>", "--c": ":root"}},
		{"a.css", ".z, .y {}", map[string]string{"<module>": "", ".z": "<module>", ".y": "<module>"}},
		{"a.html", "<span id=\"c\"></span><span id=\"d\"></span>\n<i></i>\n", map[string]string{"<module>": "", "c": "<module>", "d": "<module>"}},
		{"a.sql", "CREATE TABLE users (id int, name text);\n", map[string]string{"users": "", "id": "", "name": ""}},
	} {
		if got := outlineParents(t, c.file, c.src); !maps.Equal(got, c.want) {
			t.Errorf("%s %q\nwant %v\n got %v", c.file, c.src, c.want, got)
		}
	}
}
