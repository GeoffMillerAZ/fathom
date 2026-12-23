package lang_test

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Sources javac reads differently never share all three values.
func TestJavaFingerprintsTellApart(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for name, tc := range map[string]struct{ symbol, a, b string }{
		"type-bound": {"C.m",
			"class C<T extends X> { void m(T t) { t.f(); } }",
			"class C<T extends Y> { void m(T t) { t.f(); } }"},
		"superclass": {"C.m",
			"class C extends X { void m() { f(); } }",
			"class C extends Y { void m() { f(); } }"},
		"interfaces": {"C.m",
			"class C implements X { void m() { f(); } }",
			"class C implements Y { void m() { f(); } }"},
		"record-component": {"C.m",
			"record C(X x) { void m() { x.f(); } }",
			"record C(Y x) { void m() { x.f(); } }"},
		"method-parameter": {"L.f",
			"class C { void g(X x) { class L { void f() { x.f(); } } } }",
			"class C { void g(Y x) { class L { void f() { x.f(); } } } }"},
		"compact-annotation": {"C.L.f",
			"record C(int x) { @X C { class L { void f() {} } } }",
			"record C(int x) { @Y C { class L { void f() {} } } }"},
		"anonymous-type": {"f",
			"class C { void g() { Object o = new A() { public void f() {} }; } }",
			"class C { void g() { Object o = new B<String>(1) { public void f() {} }; } }"},
		"anonymous-field": {"f",
			"class C { Object a = new A() { void f() {} }; }",
			"class C { static Object b = new A() { void f() {} }; }"},
		"enum-constant": {"E.f",
			"enum E { A { void f() {} }, B; }",
			"enum E { A, B { void f() {} }; }"},
		"initializer": {"C.L.f",
			"class C { static { class L { void f() {} } } }",
			"class C { { class L { void f() {} } } }"},
		"deprecated-mid-line": {"C.f",
			"class C { /** @deprecated */ void f() {} }",
			"class C { /** see @deprecated */ void f() {} }"},
		"deprecated-longer-tag": {"C.f",
			"class C { /** @deprecated */ void f() {} }",
			"class C { /** @deprecatedx */ void f() {} }"},
		"deprecated-escaped": {"C.f",
			"class C { /** @\\u0064eprecated */ void f() {} }",
			"class C { /** plain */ void f() {} }"},
		"deprecated-markdown": {"C.f",
			"class C {\n  /// @deprecated\n  void f() {}\n}\n",
			"class C {\n  /// plain\n  void f() {}\n}\n"},
		"annotated-dimension": {"x",
			"class C { int x @A(k=1) [] = {1}; }",
			"class C { int x @A(k=2) [] = {1}; }"},
	} {
		read := func(src string) lang.Symbol {
			s, ok := pythonFingerprintSymbols(t, reader, "C.java", src)[tc.symbol]
			if !ok || s.SignatureFingerprint == "" {
				t.Errorf("%s: %s has no value in %q: %+v", name, tc.symbol, src, s)
			}
			return s
		}
		a, b := read(tc.a), read(tc.b)
		if a.BodyFingerprint == b.BodyFingerprint && a.SignatureFingerprint == b.SignatureFingerprint &&
			a.ContextFingerprint == b.ContextFingerprint {
			t.Errorf("%s: all three values are equal", name)
		}
		if name == "annotated-dimension" && a.SignatureFingerprint == b.SignatureFingerprint {
			t.Errorf("%s: the annotation argument is not in the signature", name)
		}
	}
}
