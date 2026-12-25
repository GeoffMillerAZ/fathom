package view

import (
	"fmt"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func javaDelta(t *testing.T, before, after string) DeltaDoc {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) lang.Result {
		got, err := reader.Extract(t.Context(), lang.File{Path: "p/C.java", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	return Delta("p/C.java", read(before), read(after), Sources{Before: []byte(before), After: []byte(after)})
}

func TestJavaDeltaPairsOverloadsBySignature(t *testing.T) {
	const head = "package p;\nimport java.util.List;\nabstract class C {\n"
	const intF, strF = "  void f(int a) { one(); }\n", "  void f(String s) { two(); }\n"
	for _, tc := range []struct {
		name, before, after string
		want, residuals     []string
	}{
		{"overload added before", intF, "  void f(long a) {}\n" + intF,
			[]string{"added C.f 1", "changed C 1"}, nil},
		{"reorder", intF + strF, strF + intF, []string{"changed C 1"}, nil},
		{"one body", intF + strF, intF + "  void f(String s) { three(); }\n",
			[]string{"changed C 1", "changed C.f 2"}, nil},
		{"delete a method", intF + strF + "  abstract void g();\n", strF + "  abstract void g();\n",
			[]string{"changed C 1", "removed C.f 2"}, nil},
		{"one signature left", intF + strF, strF + "  void f(long a) { one(); }\n",
			[]string{"changed C 1", "changed C.f 2"}, nil},
		{"two signatures left", intF + strF, "  void f(long a) {}\n  void f(char c) {}\n",
			[]string{"changed C 1"}, []string{"unknown-occurrence 2 2"}},
		{"shared fields", "  int a, b;\n" + intF, "  int a, b;\n" + intF, nil, []string{"no-fingerprint 2 2"}},
		{"repeated signature", "  Object x = new Object() { public void r() { one(); } };\n  Object y = new Object() { public void r() { two(); } };\n",
			"  Object y = new Object() { public void r() { two(); } };\n",
			[]string{"changed C 1", "removed r 2", "removed x 1"}, nil},
	} {
		doc := javaDelta(t, head+tc.before+"}\n", head+tc.after+"}\n")
		var got, residuals []string
		for _, e := range doc.Entries {
			got = append(got, fmt.Sprintf("%s %s %d", e.Kind, e.Identity.Name, e.Identity.Occurrence))
			for _, s := range []*lang.Symbol{e.Before, e.After} {
				if s != nil && s.Signature != "" {
					t.Errorf("%s: entry carries signature text", tc.name)
				}
			}
		}
		for _, r := range doc.Residuals {
			if r.Record == "symbol" {
				residuals = append(residuals, fmt.Sprintf("%s %d %d", r.Reason, r.Before, r.After))
			}
		}
		slices.Sort(got)
		slices.Sort(tc.want)
		if !slices.Equal(got, tc.want) || !slices.Equal(residuals, tc.residuals) {
			t.Errorf("%s: entries %q residuals %q", tc.name, got, residuals)
		}
	}
}

func TestJavaDeltaRefusesASyntaxError(t *testing.T) {
	doc := javaDelta(t, "class C { void f() {} }\n", "class C { void f( {} }\n")
	if len(doc.Entries) != 0 || !slices.ContainsFunc(doc.Residuals, func(r DeltaDocResidual) bool { return r.Reason == "partial-input" }) {
		t.Fatalf("entries %+v residuals %+v", doc.Entries, doc.Residuals)
	}
}
