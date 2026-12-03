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

// goDeltaScopes witnesses the exact node boundaries and F46 exclusions. The
// AST is used for admission only. LX-54 supplies all compared token values.
func goDeltaScopes(src []byte) map[deltaSpan]deltaScope {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil
	}
	positions := fset.File(file.Pos())
	scopes := make(map[deltaSpan]deltaScope)
	fileContext := goDeltaFileContext(file)
	put := func(node ast.Node, hasBody bool, reason string, docs ...*ast.CommentGroup) {
		switch {
		case fileContext:
			reason = "file-context"
		case goDeltaDirective(docs...):
			reason = "attached-directive"
		}
		scopes[deltaSpan{positions.Offset(node.Pos()), positions.Offset(node.End())}] = deltaScope{hasBody, reason}
	}
	for _, decl := range file.Decls {
		switch node := decl.(type) {
		case *ast.FuncDecl:
			put(node, node.Body != nil, "", node.Doc)
		case *ast.GenDecl:
			reason := ""
			if node.Tok == token.CONST && node.Lparen.IsValid() && goDeltaConstContext(node) {
				reason = "const-group-context"
			}
			for _, spec := range node.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					put(s, true, reason, node.Doc, s.Doc, s.Comment)
				case *ast.ValueSpec:
					put(s, len(s.Values) > 0, reason, node.Doc, s.Doc, s.Comment)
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
