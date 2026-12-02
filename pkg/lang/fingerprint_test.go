package lang_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// TestGoFingerprintsThroughTheDoor: LX-54's exact core reaches lang.Symbol
// for Go, with the node range over the raw bytes and a stated reason where a
// value is withheld.
func TestGoFingerprintsThroughTheDoor(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	src := "package p\n\n//line gen.go:500\nfunc F() int { return 1 }\n\ntype S struct{ A int }\n\nvar X, Y = 1, 2\n"
	res, err := r.Extract(context.Background(), lang.File{Path: "p.go", Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]lang.Symbol{}
	for _, s := range res.Symbols {
		by[s.Key] = s
	}
	f := by["p.F"]
	if !strings.HasPrefix(f.BodyFingerprint, "v1:sha256:") || !strings.HasPrefix(f.SignatureFingerprint, "v1:sha256:") {
		t.Fatalf("F: %+v", f)
	}
	if f.Node == nil || f.Node.Line != 4 || f.Node.StartByte != strings.Index(src, "func F") || f.Node.EndByte != strings.Index(src, "\n\ntype") {
		t.Fatalf("F node %+v, want raw line 4 over the func's bytes", f.Node)
	}
	if uint64(f.Line) != f.Node.Line {
		t.Fatalf("F line %d, node line %d: both are physical", f.Line, f.Node.Line)
	}
	for key, why := range map[string]string{"S.S.A": "field", "p.X": "shared-spec", "p.Y": "shared-spec"} {
		s := by[key]
		if s.BodyFingerprint != "" || s.SignatureFingerprint != "" || s.Node != nil || s.FingerprintWithheld != why {
			t.Errorf("%s: %+v, want withheld %q", key, s, why)
		}
	}
	if by["p.S"].BodyFingerprint == "" {
		t.Errorf("S has no body value")
	}
}

// TestFingerprintFieldsOmittedWhenEmpty: the added fields are additive and
// absent from a symbol that carries none (every non-Go dialect in this bundle).
func TestFingerprintFieldsOmittedWhenEmpty(t *testing.T) {
	b, err := json.Marshal(lang.Symbol{Key: "k"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"body_fingerprint", "signature_fingerprint", "node", "fingerprint_withheld"} {
		if strings.Contains(string(b), tag) {
			t.Errorf("%s present on an empty symbol: %s", tag, b)
		}
	}
}
