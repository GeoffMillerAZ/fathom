package view

import (
	"go/ast"
	"go/token"
	"slices"
)

const (
	httpModule = "net/http"
	muxType    = "ServeMux"
	// maxBindSteps bounds the declarations one receiver is followed through. Broken code can declare
	// a name by itself.
	maxBindSteps = 16
)

// goHTTPNames is how one file writes the names of net/http.
type goHTTPNames struct {
	imports map[string]string
	dots    []string
}

// writes reports whether expr is the net/http name, through the file's imports.
func (names goHTTPNames) writes(expr ast.Expr, name string) bool {
	switch expr := ast.Unparen(expr).(type) {
	case *ast.SelectorExpr:
		x, ok := expr.X.(*ast.Ident)
		return ok && x.Obj == nil && names.imports[x.Name] == httpModule && expr.Sel.Name == name //nolint:staticcheck // file-local scope resolution is all this needs
	case *ast.Ident:
		return expr.Obj == nil && expr.Name == name && slices.Contains(names.dots, httpModule) //nolint:staticcheck // as above
	}
	return false
}

// bindMuxReceiver reports whether the file proves that a receiver is an http.ServeMux or a pointer
// to one. False means not proven: the receiver may still be a mux that another file declares.
func bindMuxReceiver(names goHTTPNames, receiver ast.Expr) bool {
	written := names.typeOf(receiver, maxBindSteps)
	return written != nil && names.writes(written, muxType)
}

// typeOf gives the type the file writes for a value, without its pointer. It is nil when the file
// writes none: a function result, a range variable, an element or a name of another file.
func (names goHTTPNames) typeOf(value ast.Expr, steps int) ast.Expr {
	if steps == 0 {
		return nil
	}
	steps--
	switch value := ast.Unparen(value).(type) {
	case *ast.Ident:
		if value.Obj == nil { //nolint:staticcheck // as above
			return nil
		}
		switch decl := value.Obj.Decl.(type) { //nolint:staticcheck // as above
		case *ast.Field:
			return withoutPointer(decl.Type)
		case *ast.ValueSpec:
			if decl.Type != nil {
				return withoutPointer(decl.Type)
			}
			at := slices.IndexFunc(decl.Names, func(name *ast.Ident) bool { return name.Name == value.Name })
			if at >= 0 && len(decl.Names) == len(decl.Values) {
				return names.typeOf(decl.Values[at], steps)
			}
		case *ast.AssignStmt:
			at := slices.IndexFunc(decl.Lhs, func(left ast.Expr) bool {
				name, ok := left.(*ast.Ident)
				return ok && name.Name == value.Name
			})
			if at >= 0 && len(decl.Lhs) == len(decl.Rhs) {
				return names.typeOf(decl.Rhs[at], steps)
			}
		}
	case *ast.CallExpr:
		if names.writes(value.Fun, "NewServeMux") {
			if sel, ok := ast.Unparen(value.Fun).(*ast.SelectorExpr); ok {
				return &ast.SelectorExpr{X: sel.X, Sel: ast.NewIdent(muxType)}
			}
			return ast.NewIdent(muxType)
		}
	case *ast.CompositeLit:
		return value.Type
	case *ast.StarExpr:
		return names.typeOf(value.X, steps)
	case *ast.UnaryExpr:
		if value.Op == token.AND {
			return names.typeOf(value.X, steps)
		}
	case *ast.SelectorExpr:
		return fieldType(names.typeOf(value.X, steps), value.Sel.Name)
	}
	return nil
}

// fieldType gives the written type of a field that a struct of this file declares itself. A field
// promoted from an embedded one is not looked for.
func fieldType(owner ast.Expr, name string) ast.Expr {
	if id, ok := owner.(*ast.Ident); ok && id.Obj != nil { //nolint:staticcheck // as above
		if spec, ok := id.Obj.Decl.(*ast.TypeSpec); ok { //nolint:staticcheck // as above
			owner = spec.Type
		}
	}
	body, ok := owner.(*ast.StructType)
	if !ok {
		return nil
	}
	for _, field := range body.Fields.List {
		written := withoutPointer(field.Type)
		if slices.ContainsFunc(field.Names, func(id *ast.Ident) bool { return id.Name == name }) ||
			len(field.Names) == 0 && embeddedName(written) == name {
			return written
		}
	}
	return nil
}

func embeddedName(written ast.Expr) string {
	switch written := written.(type) {
	case *ast.Ident:
		return written.Name
	case *ast.SelectorExpr:
		return written.Sel.Name
	}
	return ""
}

func withoutPointer(written ast.Expr) ast.Expr {
	written = ast.Unparen(written)
	if star, ok := written.(*ast.StarExpr); ok {
		return ast.Unparen(star.X)
	}
	return written
}
