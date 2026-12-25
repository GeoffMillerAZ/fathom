package view

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The C# views are closed: the LP2-184 reading missed two marks. This pins
// that, and the reader values a view would compare.
func TestCSharpDeltaNamesChangedMembers(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) lang.Result {
		got, err := reader.Extract(t.Context(), lang.File{Path: "p/C.cs", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	values := func(src string) string {
		var out []string
		for _, s := range read(src).Symbols {
			if s.Kind != "CSharpNamespace" {
				out = append(out, s.Name+" "+s.SignatureFingerprint+" "+s.BodyFingerprint+" "+s.FingerprintWithheld)
			}
		}
		return strings.Join(out, "\n")
	}
	const head = "namespace P;\n"
	// The closers in a base list, a field and a parameter.
	written := func(closer string) string {
		open := strings.Repeat("List<", strings.Count(closer, ">")-1)
		typ := "Dictionary<K, " + open + "V" + closer
		return head + "class C : B<" + typ + "> {\n  " + typ + " x;\n  void F(" + typ + " a) {}\n}\n"
	}
	// The grammar reads this initializer's closer as a shift before "{". A
	// split closer hashes as the spaced one, which cannot be a shift.
	misread := func(typ string) string {
		return head + "class C {\n  void M() { s.Get(n, _ => new " + typ + "\n  { U = 1, }); }\n}\n"
	}
	for _, tc := range []struct{ name, one, other string }{
		{"written >>", written(">>"), written("> >")},
		{"written >>>", written(">>>"), written("> > >")},
		{"misread >>", misread("Dictionary<K, Func<S, V>>"), misread("Dictionary<K, Func<S, V> >")},
		{"misread >>>", misread("Dictionary<K, List<List<V>>>"), misread("Dictionary<K, List<List<V> > >")},
	} {
		if one, other := values(tc.one), values(tc.other); one != other || !strings.Contains(one, "v1:sha256:") {
			t.Errorf("%s: values\n%s\nwant\n%s", tc.name, one, other)
		}
	}

	// A C# 14 extension block leaves the whole file unvalued and is no method.
	for _, block := range []string{"extension(string s)", "extension<T>(T s) where T : class",
		"extension(string s) // note\n  ", "extension(string s) /* c */", "extension /* a */ <T> // b\n  (T s) /* { */",
		"extension<T>(T s) // c\n  where T : class /* ; } */"} {
		got := read("static class E {\n  static void F() {}\n  " + block + " {\n    public int N => 1;\n  }\n}\n")
		var names []string
		for _, s := range got.Symbols {
			names = append(names, s.Name)
			if strings.HasSuffix(s.Name, "extension") {
				t.Errorf("%s: listed as %s %s", block, s.Kind, s.Name)
			}
			if s.SignatureFingerprint != "" || s.BodyFingerprint != "" || s.ContextFingerprint != "" ||
				s.FingerprintWithheld != "extension-block" {
				t.Errorf("%s: %s has a value or reason %q", block, s.Name, s.FingerprintWithheld)
			}
		}
		if !slices.Contains(names, "E") {
			t.Errorf("%s: symbols %q", block, names)
		}
	}

	// A region line that ends in a slash is one line: the attribute after it is
	// the member's, and the class holds its tokens.
	region := func(line string) string {
		var out []string
		for _, s := range read(head + "class C {\n" + line + "    [Test]\n    void F() {}\n}\n").Symbols {
			if s.Kind != "CSharpNamespace" {
				out = append(out, fmt.Sprint(s.Name, s.SignatureFingerprint, s.BodyFingerprint, s.ContextFingerprint, s.Line))
			}
		}
		return strings.Join(out, "\n")
	}
	for _, text := range []string{"operator /", "operator */", "a ///", "a \\"} {
		got, want := region("#region "+text+"\n"), region("\n")
		if got != want || !strings.Contains(got, "v1:sha256:") {
			t.Errorf("region %q: values\n%s\nwant\n%s", text, got, want)
		}
	}

	// The two namespace forms of one name are one context.
	contexts := func(src string) string {
		var out []string
		for _, s := range read(src).Symbols {
			if s.Kind != "CSharpNamespace" {
				out = append(out, s.Name+" "+s.ContextFingerprint)
			}
		}
		return strings.Join(out, "\n")
	}
	const members = "class C { void F() {} class D {} }\n"
	for _, using := range []string{"", "using B;\n"} {
		file := contexts("using A;\nnamespace P.Q;\n" + using + members)
		block := contexts("using A;\nnamespace P.Q {\n" + using + members + "}\n")
		other := contexts("using A;\nnamespace P.R;\n" + using + members)
		if file != block || file == other || !strings.Contains(file, "v1:sha256:") {
			t.Errorf("namespace forms, using %q: file\n%s\nblock\n%s\nother\n%s", using, file, block, other)
		}
	}

	before, after := head+"class C { void F() {} }\n", head+"class C { void G() {} }\n"
	doc := Delta("p/C.cs", read(before), read(after), Sources{Before: []byte(before), After: []byte(after)})
	if len(doc.Entries) != 0 || len(doc.Residuals) == 0 {
		t.Errorf("closed view: entries %d residuals %+v", len(doc.Entries), doc.Residuals)
	}
}
