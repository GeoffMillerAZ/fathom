// Command lp2-63c reads Go files with go/ast. For each it prints the names of
// its public surface and a skeleton that holds only declared names.
//
// The rule: a package-level func, type, const or var is public when its name
// is exported. A method is public when its name and its receiver's type name
// are exported. A field, written T.F, is public when the field and the type are
// exported. Interface methods and the fields of nested structs are not names.
package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strings"
)

type file struct{ ID, Path, Text string }

type reading struct {
	Unread   string   `json:"unread,omitempty"`
	Public   []string `json:"public"`
	Skeleton string   `json:"skeleton"`
}

func main() {
	var files []file
	if err := json.NewDecoder(os.Stdin).Decode(&files); err != nil {
		panic(err)
	}
	out := map[string]reading{}
	for _, f := range files {
		out[f.ID] = read(f.Text)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}

// receiver is the name of a method's receiver type.
func receiver(x ast.Expr) string {
	for {
		switch t := x.(type) {
		case *ast.StarExpr:
			x = t.X
		case *ast.ParenExpr:
			x = t.X
		case *ast.IndexExpr:
			x = t.X
		case *ast.IndexListExpr:
			x = t.X
		case *ast.Ident:
			return t.Name
		default:
			return ""
		}
	}
}

// embedded is the field name of an embedded type.
func embedded(x ast.Expr) string {
	if s, ok := x.(*ast.StarExpr); ok {
		x = s.X
	}
	if s, ok := x.(*ast.SelectorExpr); ok {
		return s.Sel.Name
	}
	return receiver(x)
}

func read(text string) reading {
	parsed, err := parser.ParseFile(token.NewFileSet(), "f.go", text, parser.SkipObjectResolution|parser.AllErrors)
	if err != nil {
		return reading{Unread: "syntax-error", Public: []string{}, Skeleton: "package p\nfunc (\n"}
	}
	public := []string{}
	var out strings.Builder
	out.WriteString("package p\n")
	declare := func(parts ...string) {
		if !slices.ContainsFunc(parts, func(p string) bool { return !token.IsExported(p) }) {
			public = append(public, strings.Join(parts, "."))
		}
	}
	for _, decl := range parsed.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				declare(d.Name.Name)
				out.WriteString("func " + d.Name.Name + "() {}\n")
				continue
			}
			on := receiver(d.Recv.List[0].Type)
			declare(on, d.Name.Name)
			out.WriteString("func (" + on + ") " + d.Name.Name + "() {}\n")
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.ValueSpec:
					for _, n := range s.Names {
						declare(n.Name)
						out.WriteString(d.Tok.String() + " " + n.Name + " = 0\n")
					}
				case *ast.TypeSpec:
					name := s.Name.Name
					declare(name)
					switch t := s.Type.(type) {
					case *ast.StructType:
						out.WriteString("type " + name + " struct {\n")
						for _, field := range t.Fields.List {
							names := []string{}
							for _, n := range field.Names {
								names = append(names, n.Name)
							}
							if len(names) == 0 {
								names = []string{embedded(field.Type)}
							}
							for _, n := range names {
								declare(name, n)
								out.WriteString("\t" + n + " int\n")
							}
						}
						out.WriteString("}\n")
					case *ast.InterfaceType:
						out.WriteString("type " + name + " interface{}\n")
					default:
						out.WriteString("type " + name + " int\n")
					}
				}
			}
		}
	}
	slices.Sort(public)
	return reading{Public: slices.Compact(public), Skeleton: out.String()}
}
