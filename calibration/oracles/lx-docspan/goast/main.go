// Command goast prints the doc comment span go/ast gives each declaration of
// one Go file: the LX-6 truth for the Go dialect. It is a bench instrument, a
// module of its own (not part of the product build), and it shares no code
// with pkg/lang.
//
//	go run . FILE.go
//
// The output is one JSON document, sorted by line then name:
//
//	{"tool":"go/ast","version":"go1.x","decls":[{"kind","name","line","doc_line","doc_end_line"}]}
//
// kind is func, method, type, field, const or var. name is the identifier and
// never a qualified name. line is the line the library's Go extractor gives
// the symbol (the func keyword, the type name, the const or var name, the
// field name), so a reading can join the two without a guess. doc_line and
// doc_end_line are 0 when go/ast reports no Doc.
//
// The doc is go/ast's Doc: a FuncDecl's Doc, a TypeSpec's own Doc, or the
// GenDecl's Doc when the declaration has a single spec and no parentheses; a
// ValueSpec's Doc goes to every name it declares; a Field's Doc, never its
// Comment. Positions are physical lines: doc_end_line is found in the source
// bytes, because go/ast's End() undercounts a CRLF block comment.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"runtime"
	"sort"
)

type decl struct {
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Line       int    `json:"line"`
	DocLine    int    `json:"doc_line"`
	DocEndLine int    `json:"doc_end_line"`
}

type out struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Decls   []decl `json:"decls"`
}

// physicalEndLine is the line of src holding the last byte of the comment group. CommentGroup.End() is not it:
// go/scanner strips every \r from the text of a /* comment, so End() falls short by one byte per CRLF line the
// comment spans. A // comment ends on its own line, a /* comment at the first */ after its opener.
//
// The line of the last byte comes from a table of newline offsets built once from the bytes (not from the token
// file the library uses), so a file with many documented declarations is read in linear time.
func physicalEndLine(fset *token.FileSet, src []byte, nl []int, doc *ast.CommentGroup) int {
	last := doc.List[len(doc.List)-1]
	end := fset.File(last.Pos()).Offset(last.Pos())
	if len(last.Text) >= 2 && last.Text[:2] == "/*" {
		end += 2 + bytes.Index(src[end+2:], []byte("*/")) + 1
	}
	return 1 + sort.SearchInts(nl, end) // the newlines before offset end
}

// newlines is the sorted offset of every \n in src.
func newlines(src []byte) []int {
	var nl []int
	for i, c := range src {
		if c == '\n' {
			nl = append(nl, i)
		}
	}
	return nl
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: goast FILE.go")
		os.Exit(2)
	}
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, os.Args[1], src, parser.ParseComments)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	nl, hasCR := newlines(src), bytes.Contains(src, []byte{'\r'})
	o := out{Tool: "go/ast", Version: runtime.Version(), Decls: []decl{}}
	line := func(p token.Pos) int { return fset.PositionFor(p, false).Line }
	add := func(kind, name string, at token.Pos, doc *ast.CommentGroup) {
		d := decl{Kind: kind, Name: name, Line: line(at)}
		if doc != nil {
			d.DocLine, d.DocEndLine = line(doc.Pos()), physicalEndLine(fset, src, nl, doc)
			// The byte scan must agree with go/ast wherever go/ast is right: on source with no \r, End() is exact.
			if !hasCR && line(doc.End()) != d.DocEndLine {
				fmt.Fprintf(os.Stderr, "%s: go/ast ends the doc at line %d, the byte scan at %d\n", name, line(doc.End()), d.DocEndLine)
				os.Exit(1)
			}
		}
		o.Decls = append(o.Decls, d)
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			kind := "func"
			if d.Recv != nil {
				kind = "method"
			}
			add(kind, d.Name.Name, d.Pos(), d.Doc)
		case *ast.GenDecl:
			for _, s := range d.Specs {
				doc := specDoc(d, s)
				switch s := s.(type) {
				case *ast.TypeSpec:
					add("type", s.Name.Name, s.Pos(), doc)
					if st, ok := s.Type.(*ast.StructType); ok && st.Fields != nil && !s.Assign.IsValid() {
						for _, fld := range st.Fields.List {
							if len(fld.Names) == 0 {
								add("field", embedded(fld.Type), fld.Type.Pos(), fld.Doc)
							}
							for _, id := range fld.Names {
								add("field", id.Name, id.Pos(), fld.Doc)
							}
						}
					}
				case *ast.ValueSpec:
					kind := "var"
					if d.Tok == token.CONST {
						kind = "const"
					}
					for _, id := range s.Names {
						add(kind, id.Name, id.Pos(), doc)
					}
				}
			}
		}
	}
	sort.SliceStable(o.Decls, func(i, j int) bool {
		a, b := o.Decls[i], o.Decls[j]
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Name < b.Name
	})
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.Encode(o)
}

// specDoc is the doc of one spec as go/ast reports it: the spec's own Doc, or,
// for the single spec of a declaration written without parentheses, the
// declaration's Doc.
func specDoc(g *ast.GenDecl, s ast.Spec) *ast.CommentGroup {
	var own *ast.CommentGroup
	switch s := s.(type) {
	case *ast.TypeSpec:
		own = s.Doc
	case *ast.ValueSpec:
		own = s.Doc
	}
	if own != nil {
		return own
	}
	if !g.Lparen.IsValid() && len(g.Specs) == 1 {
		return g.Doc
	}
	return nil
}

func embedded(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return embedded(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.IndexExpr:
		return embedded(t.X)
	case *ast.IndexListExpr:
		return embedded(t.X)
	case *ast.ParenExpr:
		return embedded(t.X)
	}
	return ""
}
