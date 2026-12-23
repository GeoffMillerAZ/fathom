package lang

import (
	"go/token"
	"strings"
)

// The values of Symbol.Visibility.
const (
	VisibilityPublic  = "public"
	VisibilityPrivate = "private"
	VisibilityUnknown = "unknown"
)

// ReadVisibility sets each symbol's Visibility and VisibilityUnknown (LP2-40).
// A Go symbol is read from its name. Any other is read from its reader's mark
// at the same index ("public", "private" or "unknown:<reason>"), and a symbol
// with no mark keeps both fields empty.
func ReadVisibility(symbols []Symbol, marks []string) {
	for i := range symbols {
		s := &symbols[i]
		switch s.Kind {
		case "GoFunc", "GoMethod", "GoType", "GoInterface", "GoConst", "GoVar", "GoField":
			s.Visibility = VisibilityPrivate
			if token.IsExported(s.Name[strings.LastIndexByte(s.Name, '.')+1:]) {
				s.Visibility = VisibilityPublic
			}
		default:
			if i < len(marks) {
				s.Visibility, s.VisibilityUnknown, _ = strings.Cut(marks[i], ":")
			}
		}
	}
}
