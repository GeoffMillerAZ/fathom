package view

import (
	"context"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// typeScriptValues reads one file and returns the values of the declaration f.
func typeScriptValues(t *testing.T, r *lang.Reader, path, src string) [2]string {
	t.Helper()
	res, err := r.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range readTypeScriptTokens(path, []byte(src), res).Symbols {
		if s.Name == "f" {
			return [2]string{s.SignatureFingerprint, s.BodyFingerprint}
		}
	}
	t.Fatalf("%s: no f in %q", path, src)
	return [2]string{}
}

func TestTypeScriptFingerprintNeverEqualAcrossTokenChange(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, c := range [][3]string{
		{"a.ts", "function f() { return `a ${x} b` }", "function f() { return `a ${x}  b` }"},
		{"a.ts", "function f() { return a / b /g }", "function f() { return a / c /g }"},
		{"a.ts", "function f() { return /a b/.test(x) }", "function f() { return /a  b/.test(x) }"},
		{"a.ts", "function f(a: A<B<C>>) {}", "function f(a: A<B<D>>) {}"},
		{"a.ts", "function f() { return a >> b }", "function f() { return a >>> b }"},
		{"a.ts", "function f() { let a = b\n++c }", "function f() { let a = b++\nc }"},
		{"a.ts", "function f() { return a }", "function f() { return\na }"},
		{"a.ts", "function f() { return 'x y' }", "function f() { return 'x  y' }"},
		{"a.ts", "@a(1)\nclass f {}", "@a(2)\nclass f {}"},
		{"a.ts", "interface f { a: string }", "interface f { a?: string }"},
		{"a.tsx", "const f = () => <p> a </p>", "const f = () => <p>a</p>"},
		{"a.tsx", "const f = () => <p>{a} {b}</p>", "const f = () => <p>{a}{b}</p>"},
		// Words a repair blanks before the parse (LP2-241) are still tokens.
		{"a.ts", "interface f<T> { a: T }", "interface f<in T> { a: T }"},
		{"a.ts", "type f = { a: import('x').A };", "type f = { a: import('x').A[] };"},
	} {
		before, after := typeScriptValues(t, r, c[0], c[1]), typeScriptValues(t, r, c[0], c[2])
		if before[0] == "" || after[0] == "" {
			// A decorator is context, and a value withheld is not a claim.
			t.Errorf("%q: no value", c[1])
		} else if before == after && c[1][0] != '@' {
			t.Errorf("%q and %q have equal values", c[1], c[2])
		}
	}
	// Comments and layout are not tokens.
	if a, b := typeScriptValues(t, r, "a.ts", "function f(a: number) { return a }"),
		typeScriptValues(t, r, "a.ts", "function f(\n  a: number, // n\n) /* c */ {\n  return a /* d */ }"); a[1] != b[1] {
		t.Error("a comment changed a body value")
	}
	// A syntax error gives no value.
	if got := typeScriptValues(t, r, "a.ts", "function f() {}\nconst = ;"); got != [2]string{} {
		t.Errorf("value from a file with a syntax error: %q", got)
	}
}
