package extractor

import (
	"strings"
	"testing"
)

func rustFingerprints(t *testing.T, src string) map[string]NodeFingerprint {
	t.Helper()
	e, err := NewTSExtractor("rust")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	nodes, out, why, err := e.ExtractDoor("s", "a.rs", []byte(src), DoorWant{Fingerprints: true})
	if err != nil || why != "" {
		t.Fatal(err, why)
	}
	got := map[string]NodeFingerprint{}
	for i, n := range nodes {
		got[n.Name] = out.Fingerprints[i]
	}
	return got
}

// Each pair's verdict is rustc's: equal tokens or not.
func TestRustFingerprintLayoutAndMeaning(t *testing.T) {
	const base = `struct S { a: u8 }
impl S {
    /// Doc.
    #[inline]
    pub fn f(&self, x: u8) -> bool { x >= self.a && x != 0 }
}
`
	want := rustFingerprints(t, base)
	for _, tc := range []struct {
		name, src                string
		body, signature, context bool // true: the value changed
	}{
		{name: "layout and comments", src: "struct S{a:u8,}\nimpl S{\n/// Doc.\n#[inline]\n// why\npub fn f(&self,\n x:u8,\n)->bool{x>=self.a&&/* c /* nested */ */x!=0}}\n"},
		{name: "split operator", src: "struct S { a: u8 }\nimpl S {\n/// Doc.\n#[inline]\npub fn f(&self, x: u8) -> bool { x >= self.a & &x != 0 } }\n", body: true},
		{name: "changed literal", src: "struct S { a: u8 }\nimpl S {\n/// Doc.\n#[inline]\npub fn f(&self, x: u8) -> bool { x >= self.a && x != 1 } }\n", body: true},
		{name: "changed type", src: "struct S { a: u8 }\nimpl S {\n/// Doc.\n#[inline]\npub fn f(&self, x: u16) -> bool { x >= self.a && x != 0 } }\n", signature: true},
		{name: "changed attribute", src: "struct S { a: u8 }\nimpl S {\n/// Doc.\n#[cold]\npub fn f(&self, x: u8) -> bool { x >= self.a && x != 0 } }\n", context: true},
		{name: "changed doc comment", src: "struct S { a: u8 }\nimpl S {\n/// Other.\n#[inline]\npub fn f(&self, x: u8) -> bool { x >= self.a && x != 0 } }\n", context: true},
		{name: "changed impl header", src: "struct S { a: u8 }\nimpl Drop for S {\n/// Doc.\n#[inline]\npub fn f(&self, x: u8) -> bool { x >= self.a && x != 0 } }\n", context: true},
		{name: "inner attribute", src: "#![cfg(unix)]\n" + base, context: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := want["S.f"], rustFingerprints(t, tc.src)["S.f"]
			if a.Body == "" || a.Signature == "" || a.Context == "" || a.Node == nil {
				t.Fatalf("base: %+v", a)
			}
			if got := [3]bool{a.Body != b.Body, a.Signature != b.Signature, a.Context != b.Context}; got != [3]bool{tc.body, tc.signature, tc.context} {
				t.Fatalf("changed body/signature/context = %v", got)
			}
		})
	}
}

func TestRustFingerprintGenericParameterList(t *testing.T) {
	sig := func(src string) string {
		v := rustFingerprints(t, src)["f"].Signature
		if v == "" {
			t.Fatal("no signature: " + src)
		}
		return v
	}
	if sig("fn f<T: Into<u8>>(a: T, b: u8,) {}\n") != sig("fn f<T: Into<u8>>(a: T, b: u8) {}\n") {
		t.Error("a parameter list's trailing comma is layout")
	}
}

// A trailing comma is layout except where it makes a one-element tuple or a
// macro can see it. String bytes are never layout.
func TestRustFingerprintKeepsMeaningfulCommasAndLiterals(t *testing.T) {
	body := func(expr string) string {
		v := rustFingerprints(t, "fn f() { let _ = "+expr+"; }\n")["f"].Body
		if v == "" {
			t.Fatal("no body: " + expr)
		}
		return v
	}
	for _, tc := range []struct {
		a, b  string
		equal bool
	}{
		{"(a,)", "(a)", false},
		{"g((a,))", "g((a))", false},
		{"return_(a, b,)", "return_(a, b)", true},
		{"[a, b,]", "[a, b]", true},
		{"S { a, }", "S { a }", true},
		{"(|x: u8| x,)", "(|x: u8| x)", false},
		{"m!(a,)", "m!(a)", false},
		{"m![[a,]]", "m![[a]]", false},
		{`"a  b"`, `"a b"`, false},
		{`r#"a // b"#`, `r#"a // c"#`, false},
		{"'a'", "'b'", false},
		{"x..=y", "x.. =y", false},
		{"1.0e+3", "1.0e-3", false},
	} {
		if got := body(tc.a) == body(tc.b); got != tc.equal {
			t.Errorf("%s vs %s: equal=%v", tc.a, tc.b, got)
		}
	}
}

func TestRustFingerprintWithholds(t *testing.T) {
	got := rustFingerprints(t, "struct S { a: u8 }\nenum E { V }\ntrait T { fn g(&self); }\nstruct U;\n")
	for _, name := range []string{"S.a", "E.V"} {
		if got[name].Withheld != WithheldField || got[name].Body != "" {
			t.Errorf("%s: %+v", name, got[name])
		}
	}
	for _, name := range []string{"T.g", "U"} {
		if got[name].Body != "" || got[name].Signature == "" {
			t.Errorf("%s has no body: %+v", name, got[name])
		}
	}
	broken := rustFingerprints(t, "fn f() {}\nfn g( {\n")
	if len(broken) == 0 {
		t.Fatal("no symbols to withhold")
	}
	for name, fp := range broken {
		if fp.Body != "" || fp.Signature != "" || fp.Withheld != WithheldNoExactNode {
			t.Errorf("syntax error: %s: %+v", name, fp)
		}
	}
}

// A block inside a header or a statement does not cut what governs a nested
// item out of its context, and inner docs and attributes are part of it.
func TestRustFingerprintContextKeepsTheWholeHeader(t *testing.T) {
	context := func(src string) string {
		v := rustFingerprints(t, src)["f"].Context
		if v == "" {
			t.Fatal("no context: " + src)
		}
		return v
	}
	for _, src := range []string{
		"#[cfg(A)] fn o() -> m!{u8} { fn f() {} }",
		"#[cfg(A)] impl Tr for m!{u8} { fn f() {} }",
		"impl Tr for m!{A} { fn f() {} }",
		"fn o() { #[cfg(A)] let _ = if x { 1 } else { fn f() {} 0 }; }",
		"fn o() { #[cfg(A)] let _ = T { a: 1 }.map(|y| { fn f() {} }); }",
		"mod m { //! A\n fn f() {} }",
		"#!/**/[cfg(A)]\nfn f() {}",
	} {
		if context(src) == context(strings.Replace(src, "A", "B", 1)) {
			t.Errorf("equal context: %s", src)
		}
	}
	// A sibling item before is no part of it.
	if context("fn a() { 1 }\nfn f() {}") != context("fn a() { 2 }\nfn f() {}") {
		t.Error("a sibling's body reached the context")
	}
}
