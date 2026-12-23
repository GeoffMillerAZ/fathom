package lang_test

import (
	"context"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// javac accepts a type annotation before "..." (JLS 8.4.1); the pinned
// grammar does not.
func TestJavaAnnotatedVarargsParses(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(params string) (lang.Result, lang.Symbol) {
		src := "class C {\n  static int f(" + params + ") { return 1; }\n}\n"
		res, err := reader.Extract(context.Background(), lang.File{Path: "C.java", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range res.Symbols {
			if s.Name == "C.f" {
				return res, s
			}
		}
		return res, lang.Symbol{}
	}
	seen := map[string]string{}
	for _, params := range []string{
		"Object @Nullable ... a",
		"Object @p.q.Nullable ... a",
		"java.util.List<String> @A @B ... a",
		"int[] @A\n ... a",
		"Object ... a",
	} {
		res, f := read(params)
		if res.SyntaxErrorCount != 0 {
			t.Errorf("%q: want a clean parse: %+v", params, res.SyntaxErrors)
		}
		if f.SignatureFingerprint == "" || f.BodyFingerprint == "" {
			t.Errorf("%q: want fingerprints: %+v", params, f)
		}
		if other, ok := seen[f.SignatureFingerprint]; ok {
			t.Errorf("%q and %q share a signature value", params, other)
		}
		seen[f.SignatureFingerprint] = params
	}
	// javac rejects these, so they stay syntax errors.
	for _, params := range []string{"@Nullable ... a", "final @Nullable ... a", "Object a, @Nullable ... b", "Object @ ... a"} {
		if res, _ := read(params); res.SyntaxErrorCount == 0 {
			t.Errorf("%q: want a syntax error", params)
		}
	}
}
