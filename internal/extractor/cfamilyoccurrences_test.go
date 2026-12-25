package extractor

import (
	"slices"
	"testing"
)

func TestScanCFamilyLexical(t *testing.T) {
	src := []byte("#include <a/b.h>\n/* c */ int x = 0x1p+y; // d\nchar *s = R\"q(e)q\";\n")
	got, reason := ScanCFamilyLexical(t.Context(), src)
	if reason != "" {
		t.Fatal(reason)
	}
	texts := func(spans [][2]int) (out []string) {
		for _, s := range spans {
			out = append(out, string(src[s[0]:s[1]]))
		}
		return out
	}
	for _, c := range []struct{ got, want []string }{
		{texts(got.Names), []string{"include", "int", "x", "char", "s"}},
		{texts(got.Comments), []string{"/* c */", "// d"}},
		{texts(got.Strings), []string{`R"q(e)q"`}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
}
