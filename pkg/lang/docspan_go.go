package lang

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// bindGoDocs sets DocLine and DocEndLine of each Go symbol to the lines of the comment group go/ast calls its Doc:
// a func's or method's Doc, a type spec's own Doc, a value spec's Doc (shared by every name the spec declares,
// as go/ast has it), a struct field's Doc (never its trailing Comment). A declaration without parentheses
// takes the Doc of its declaration, a spec inside parentheses only its own. A directive line (//go:noinline) is
// part of a Doc, as go/ast has it. The package clause declares no symbol, so a package doc binds nothing.
//
// A doc span that cannot be decided reads 0: an incomplete or skipped read, a file go/parser refuses, a symbol
// that more than one declaration or more than one symbol claims (same kind, name and line), and a file whose
// //line directives move a declaration or its comment off the physical lines. Positions only: the comment text
// is never read into the Result.
func (res *Result) bindGoDocs(src []byte) {
	if res.Incomplete || res.Skipped != "" || len(res.Symbols) == 0 {
		return
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return
	}
	type key struct {
		kind, name string
		line       int
	}
	type span struct {
		start, end int
		n          int
		ok         bool
	}
	spans := map[key]*span{}
	// A comment group shared by several names (var a, b, c = ...) has one physical end, found once.
	ends := map[*ast.CommentGroup]int{}
	add := func(kind, name string, at token.Pos, doc *ast.CommentGroup) {
		k := key{kind, name, fset.Position(at).Line} // the line the extractor gives the symbol
		sp := spans[k]
		if sp == nil {
			sp = &span{}
			spans[k] = sp
		}
		sp.n++
		if sp.n > 1 {
			return
		}
		if doc == nil {
			return // a declaration without a doc: 0, decided
		}
		end, done := ends[doc]
		if !done {
			end = physicalEndLine(fset, src, doc)
			ends[doc] = end
		}
		start := fset.PositionFor(doc.Pos(), false).Line
		physical := fset.PositionFor(at, false).Line == k.line &&
			fset.Position(doc.Pos()).Line == start &&
			fset.Position(doc.End()).Line == fset.PositionFor(doc.End(), false).Line
		if physical && start > 0 && end >= start && end < k.line {
			sp.start, sp.end, sp.ok = start, end, true
		}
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
				doc := goSpecDoc(d, s)
				switch s := s.(type) {
				case *ast.TypeSpec:
					add("type", s.Name.Name, s.Pos(), doc)
					st, ok := s.Type.(*ast.StructType)
					if !ok || st.Fields == nil || s.Assign.IsValid() {
						continue
					}
					for _, fld := range st.Fields.List {
						if len(fld.Names) == 0 {
							if name := goEmbeddedName(fld.Type); name != "" {
								add("field", name, fld.Type.Pos(), fld.Doc)
							}
							continue
						}
						for _, id := range fld.Names {
							add("field", id.Name, id.Pos(), fld.Doc)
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
	keyOf := func(s Symbol) (key, bool) {
		var kind string
		switch s.Kind {
		case "GoFunc":
			kind = "func"
		case "GoMethod":
			kind = "method"
		case "GoType", "GoInterface":
			kind = "type"
		case "GoField":
			kind = "field"
		case "GoConst":
			kind = "const"
		case "GoVar":
			kind = "var"
		default:
			return key{}, false
		}
		name := s.Name
		if i := strings.LastIndexByte(name, '.'); i >= 0 {
			name = name[i+1:]
		}
		return key{kind, name, s.Line}, true
	}
	claims := map[key]int{}
	for _, s := range res.Symbols {
		if k, ok := keyOf(s); ok {
			claims[k]++
		}
	}
	for i, s := range res.Symbols {
		k, ok := keyOf(s)
		if !ok || claims[k] != 1 {
			continue
		}
		if sp := spans[k]; sp != nil && sp.n == 1 && sp.ok {
			res.Symbols[i].DocLine, res.Symbols[i].DocEndLine = sp.start, sp.end
		}
	}
}

// docSpanScanned is a test seam, nil in the library: it is told the number of source bytes physicalEndLine reads
// to find one comment's end, so a test can show the work is linear in the file, not in declarations times prefix.
var docSpanScanned func(n int)

// physicalEndLine is the line of src holding the last byte of the comment group. CommentGroup.End() is not it:
// go/scanner strips every \r from the text of a /* comment, so End() falls short by one byte per CRLF line the
// comment spans, and a CRLF block comment would end lines early. The end is found in the bytes: a // comment ends on
// its own line, a /* comment at the first */ after its opener. 0 when the bytes do not say.
func physicalEndLine(fset *token.FileSet, src []byte, doc *ast.CommentGroup) int {
	last := doc.List[len(doc.List)-1]
	tf := fset.File(last.Pos())
	if tf == nil {
		return 0
	}
	end := tf.Offset(last.Pos())
	if end < 0 || end >= len(src) {
		return 0
	}
	if strings.HasPrefix(last.Text, "/*") {
		i := bytes.Index(src[end+2:], []byte("*/"))
		if docSpanScanned != nil {
			docSpanScanned(max(i, 0) + 2)
		}
		if i < 0 {
			return 0
		}
		end += 2 + i + 1
	}
	return tf.PositionFor(tf.Pos(end), false).Line
}

// goSpecDoc is the Doc go/ast gives one spec: its own, or, for the single spec of a declaration written without
// parentheses, the declaration's.
func goSpecDoc(g *ast.GenDecl, s ast.Spec) *ast.CommentGroup {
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

// goEmbeddedName follows Go's field naming through pointers, package selectors and type arguments.
func goEmbeddedName(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return goEmbeddedName(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.IndexExpr:
		return goEmbeddedName(t.X)
	case *ast.IndexListExpr:
		return goEmbeddedName(t.X)
	case *ast.ParenExpr:
		return goEmbeddedName(t.X)
	}
	return ""
}
