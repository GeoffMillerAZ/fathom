package view

import "testing"

// LX-6 r3 K166: a DocChunk's signature is its heading level (h1..h6), never a comment, so the skeleton keeps it whatever it
// holds; a code dialect's signature with a comment marker is still withheld, and Go's never is.
func TestSignatureHasCommentExemptsDocChunk(t *testing.T) {
	for _, c := range []struct {
		dialect, kind, sig string
		want               bool
	}{
		{"markdown", "DocChunk", "h2", false},
		{"markdown", "DocChunk", "h2 -- #", false},
		{"python", "DocChunk", "# x", true},
		{"python", "Function", "def f(a,  # note", true},
		{"typescript", "Function", "f(a, /* x */ b)", true},
		{"rust", "Function", "fn f() -- x", true},
		{"go", "Func", "func F(a int)", false},
		{"python", "Function", "def g(a, b=1):", false},
	} {
		if got := signatureHasComment(c.dialect, c.kind, c.sig); got != c.want {
			t.Errorf("%s %s %q: got %v want %v", c.dialect, c.kind, c.sig, got, c.want)
		}
	}
}
