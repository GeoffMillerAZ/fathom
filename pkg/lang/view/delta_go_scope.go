package view

import (
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
)

type deltaSpan struct{ start, end int }

type deltaScope struct {
	hasBody bool
	reason  string
}

type deltaRepeat struct {
	owner, name   string
	line, endLine int
}

type deltaScopes struct {
	spans   map[deltaSpan]deltaScope
	repeats map[deltaRepeat]deltaSpan
}

// goDeltaScopes witnesses native node boundaries, including implicit repeat
// spans that have context but no public body or signature range.
func goDeltaScopes(src []byte) deltaScopes {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return deltaScopes{}
	}
	positions := fset.File(file.Pos())
	scopes := deltaScopes{spans: make(map[deltaSpan]deltaScope), repeats: make(map[deltaRepeat]deltaSpan)}
	spanOf := func(node ast.Node) deltaSpan {
		return deltaSpan{positions.Offset(node.Pos()), positions.Offset(node.End())}
	}
	fileContext := goDeltaFileContext(file)
	put := func(node ast.Node, hasBody bool, reason string, docs ...*ast.CommentGroup) {
		switch {
		case fileContext:
			reason = "file-context"
		case goDeltaDirective(docs...):
			reason = "attached-directive"
		}
		scopes.spans[spanOf(node)] = deltaScope{hasBody, reason}
	}
	for _, decl := range file.Decls {
		switch node := decl.(type) {
		case *ast.FuncDecl:
			put(node, node.Body != nil, "", node.Doc)
		case *ast.GenDecl:
			reason := ""
			groupedConst := node.Tok == token.CONST && node.Lparen.IsValid()
			if groupedConst && goDeltaConstContext(node) {
				reason = "const-group-context"
			}
			var effective *ast.ValueSpec
			for _, spec := range node.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					put(s, true, reason, node.Doc, s.Doc, s.Comment)
				case *ast.ValueSpec:
					put(s, len(s.Values) > 0, reason, node.Doc, s.Doc, s.Comment)
					if !groupedConst {
						continue
					}
					if len(s.Values) != 0 {
						effective = s
						continue
					}
					if len(s.Names) != 1 || effective == nil || len(effective.Values) != 1 {
						continue
					}
					name := s.Names[0]
					key := deltaRepeat{file.Name.Name, name.Name,
						positions.PositionFor(name.Pos(), false).Line, positions.PositionFor(s.End(), false).Line}
					if _, exists := scopes.repeats[key]; exists {
						// Repeats on the same physical line need a unique witness.
						scopes.repeats[key] = deltaSpan{start: -1}
					} else {
						scopes.repeats[key] = spanOf(s)
					}
				}
			}
		}
	}
	return scopes
}

func goDeltaFileContext(file *ast.File) bool {
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		if goDeltaDirective(group) {
			return true
		}
	}
	for _, imp := range file.Imports {
		if name, err := strconv.Unquote(imp.Path.Value); err == nil && name == "C" {
			return true
		}
	}
	return false
}

func goDeltaDirective(groups ...*ast.CommentGroup) bool {
	for _, group := range groups {
		if group == nil {
			continue
		}
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "//go:") || strings.HasPrefix(c.Text, "//line ") ||
				strings.HasPrefix(c.Text, "/*line ") || constraint.IsPlusBuild(c.Text) {
				return true
			}
		}
	}
	return false
}

func goDeltaConstContext(group *ast.GenDecl) bool {
	for _, spec := range group.Specs {
		value := spec.(*ast.ValueSpec)
		if len(value.Values) == 0 {
			return true
		}
		found := false
		for _, expression := range value.Values {
			ast.Inspect(expression, func(n ast.Node) bool {
				if ident, ok := n.(*ast.Ident); ok && ident.Name == "iota" {
					found = true
				}
				return !found
			})
			if found {
				return true
			}
		}
	}
	return false
}
