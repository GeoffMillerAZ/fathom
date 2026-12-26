package extractor

import (
	"strings"
	"testing"
)

// The layout marks of a dialect that reads line breaks: a comment changes no
// value, and a line break or two operators pulled apart do.
func TestTokenFingerprintLayoutMarks(t *testing.T) {
	e, err := NewTSExtractor("kotlin")
	if err != nil {
		t.Fatal(err)
	}
	read := func(body string) NodeFingerprint {
		nodes, out, _, err := e.ExtractDoor("", "a.kt", []byte("fun f() {\n"+body+"\n}\n"), DoorWant{Fingerprints: true})
		if err != nil || len(nodes) != 1 || len(out.Fingerprints) != 1 {
			t.Fatalf("%q: %d nodes, %v", body, len(nodes), err)
		}
		return out.Fingerprints[0]
	}
	for _, tc := range []struct {
		before, after string
		equal         bool
	}{
		{"g(a - b)", "g(a   -   b)", true},
		{"g(a) // one", "g(a) // two", true},
		{"g(a /* one */)", "g(a /* two */)", true},
		{"a\n-b", "a - b", false},
		{"g(-!a)", "g(- !a)", false},
	} {
		a, b := read(tc.before), read(tc.after)
		if !strings.HasPrefix(a.Body, "v1:sha256:") || !strings.HasPrefix(b.Body, "v1:sha256:") {
			t.Fatalf("%q to %q: no value: %q %q", tc.before, tc.after, a.Withheld, b.Withheld)
		}
		if got := a.Body == b.Body; got != tc.equal {
			t.Errorf("%q to %q: equal %v", tc.before, tc.after, got)
		}
	}
}

// A byte in no leaf and no comment is read only where it is a known hidden
// word. Any other one withholds.
func TestTokenFingerprintHiddenBytes(t *testing.T) {
	f := &tokenFile{dialect: kotlinTokenDialect}
	for text, want := range map[string]bool{
		" /* a /* b */ c */ ": true, " constructor ": true, ";": true,
		" x ": false, "/* open": false, "/* a */ x": false,
	} {
		var out []goToken
		if got := f.between(&out, text); got != want {
			t.Errorf("%q: read %v", text, got)
		}
	}
}

func TestTokenFingerprintPHPSpace(t *testing.T) {
	f := &tokenFile{dialect: phpTokenDialect}
	// U+00A0 is a byte of a PHP name, so it is never dropped as space.
	for text, want := range map[string]bool{" \t\r\n": true, "\u00a0": false, "\f": false, "x": false} {
		var out []goToken
		if got := f.between(&out, text); got != want {
			t.Errorf("%q: read %v", text, got)
		}
	}
}
