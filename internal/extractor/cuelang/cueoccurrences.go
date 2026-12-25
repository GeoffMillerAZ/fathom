package cuelang

import (
	"cmp"
	"slices"
	"strings"

	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/parser"
	"cuelang.org/go/cue/token"

	"github.com/geoffmilleraz/fathom/internal/langlink"
)

// Occurrences finds the identifiers spelled name in one CUE file, except the
// package clause and import names. It matches spelling and binds nothing. A
// file the parser refuses or rejects gives no spans, only the reason.
func Occurrences(path string, src []byte, name string) (out langlink.Occurrences, reason string) {
	const unreadable = "unreadable"
	defer func() {
		if recover() != nil {
			out, reason = langlink.Occurrences{}, unreadable
		}
	}()
	f, refused, err := parseCUE(path, src, parser.ParseComments)
	if refused != "" || err != nil || f == nil {
		return out, unreadable
	}
	// A definition cannot be read by a string, so only other names can be computed.
	computable := !strings.HasPrefix(name, "#")
	skipped := map[*ast.Ident]bool{}
	span := func(n ast.Node) [2]int { return [2]int{n.Pos().Offset(), n.End().Offset()} }
	ast.Walk(f, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Package:
			skipped[n.Name] = true
		case *ast.ImportSpec:
			skipped[n.Name] = true
		case *ast.Ident:
			if n.Name != name || skipped[n] {
				break
			}
			start := n.Pos().Offset()
			end := start + len(name)
			if !n.Pos().IsValid() || end > len(src) || string(src[start:end]) != name {
				reason = unreadable
				break
			}
			out.Names = append(out.Names, [2]int{start, end})
		case *ast.IndexExpr:
			if computable && !isLiteral(n.Index) {
				out.Computed = append(out.Computed, span(n))
			}
		case *ast.Field:
			label := n.Label
			if alias, ok := label.(*ast.Alias); ok {
				label, _ = alias.Expr.(ast.Label)
			}
			switch l := label.(type) {
			case *ast.ParenExpr:
				if computable && !isLiteral(l) {
					out.Computed = append(out.Computed, span(l))
				}
			case *ast.Interpolation:
				if computable {
					out.Computed = append(out.Computed, span(l))
				}
			}
		case *ast.BasicLit:
			if n.Kind == token.STRING {
				text := n.Value
				if value, err := literal.Unquote(text); err == nil {
					text = value
				}
				out.Strings = append(out.Strings, text)
			}
		case *ast.Comment:
			out.Comments = append(out.Comments, n.Text)
		}
		return true
	}, nil)
	if reason != "" {
		return langlink.Occurrences{}, reason
	}
	byStart := func(a, b [2]int) int { return cmp.Or(a[0]-b[0], a[1]-b[1]) }
	for _, spans := range []*[][2]int{&out.Names, &out.Computed} {
		slices.SortFunc(*spans, byStart)
		*spans = slices.Compact(*spans)
	}
	return out, ""
}

// isLiteral reports whether x is a written literal, in parentheses or not.
func isLiteral(x ast.Expr) bool {
	for {
		paren, ok := x.(*ast.ParenExpr)
		if !ok {
			break
		}
		x = paren.X
	}
	_, ok := x.(*ast.BasicLit)
	return ok
}
