package integrity

// normalize.go — CV-8 (ADR-044 §1.3): NormalizedBodyHash, a rename-
// insensitive hash of a Go function's body.
//
// view.GoBodyHash holds the normalization: identifiers are numbered by
// first appearance and literals are kept.

import (
	"go/ast"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// NormalizedBodyHash parses src as one Go source file, locates the
// top-level (non-method) function literally named fn, and returns the hex
// SHA-256 digest of its body under view.GoBodyHash's
// normalization. ok is false when fn is not found as a top-level func
// with a body, or src fails to parse — never a fabricated hash for
// something that was not actually there.
func NormalizedBodyHash(src []byte, fn string) (hash string, ok bool) {
	tests, _, parsed := scanGoFile("<src>", src)
	if !parsed {
		return "", false
	}
	for _, t := range tests {
		if t.Name == fn {
			return normalizedBodyHashOfDecl(src, t.Decl), true
		}
	}
	// fn need not start with "Test" to be hashable in principle, but
	// scanGoFile only collects Test* funcs (every caller of
	// NormalizedBodyHash in this package hashes a guarded test, always
	// Test*-prefixed) — a non-Test* fn is reported not-found rather than
	// silently re-parsing with a laxer filter, keeping one scan path for
	// the whole package.
	return "", false
}

// normalizedBodyHashOfDecl hashes fn's body within src, reusing a
// *ast.FuncDecl the caller already parsed.
func normalizedBodyHashOfDecl(src []byte, fn *ast.FuncDecl) string {
	return view.GoBodyHash(src, fn)
}
