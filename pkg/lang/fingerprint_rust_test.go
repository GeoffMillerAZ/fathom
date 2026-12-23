package lang_test

import (
	"context"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The public door carries Rust's exact-node values, and a layout edit keeps
// them while an edit rustc would see does not.
func TestRustFingerprintDoor(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	read := func(src string) lang.Symbol {
		t.Helper()
		got, err := r.Extract(context.Background(), lang.File{Path: "a.rs", Src: []byte(src)})
		if err != nil || len(got.Symbols) != 1 {
			t.Fatal(err, got.Symbols)
		}
		return got.Symbols[0]
	}
	base := read("fn f(a: u8, b: u8) -> u8 { a + b }\n")
	laid := read("fn f(\n    a: u8,\n    b: u8,\n) -> u8 {\n    // sum\n    a + b\n}\n")
	edit := read("fn f(a: u8, b: u8) -> u8 { a - b }\n")
	if base.BodyFingerprint == "" || base.SignatureFingerprint == "" || base.ContextFingerprint == "" || base.Node == nil {
		t.Fatalf("values: %+v", base)
	}
	if laid.BodyFingerprint != base.BodyFingerprint || laid.SignatureFingerprint != base.SignatureFingerprint {
		t.Fatal("layout changed a value")
	}
	if edit.BodyFingerprint == base.BodyFingerprint || edit.SignatureFingerprint != base.SignatureFingerprint {
		t.Fatal("an operator edit must change the body alone")
	}
}
