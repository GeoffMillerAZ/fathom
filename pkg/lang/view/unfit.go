package view

import "github.com/geoffmilleraz/fathom/pkg/lang"

// unfitHonoured is the closed set of dialects whose unfit count the view
// honours (LX-53b N-D3): TypeScript, with its TSX variant, and JavaScript. In
// these dialects the grammar can fail to fit valid text, and a declaration
// whose name falls inside the part it could not fit is lost while the read
// stays complete. Only the view reads this table. A dialect joins by a ruling
// after its own count (LX-53g).
var unfitHonoured = map[string]bool{"typescript": true, "javascript": true}

// UnfitSyntax reports whether r is a read of an honoured dialect (TypeScript,
// TSX or JavaScript) whose grammar could not fit part of the file:
// SyntaxErrorCount above zero. The reader may have missed declarations in such
// a file, so the view states no innermost symbol and no absence for any of its
// lines. It refuses nothing: the read is not incomplete, and what it holds was
// read. A Result decoded from JSON written before the count existed, or built
// by hand without it, reads false.
func UnfitSyntax(r lang.Result) bool {
	return r.SyntaxErrorCount > 0 && unfitHonoured[r.Dialect]
}
