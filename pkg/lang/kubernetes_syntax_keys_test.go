package lang_test

import (
	"context"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The verdicts are those of the apimachinery v0.37.0 YAML decoder, which
// refuses a mapping or a sequence used as a key.
func TestKubernetesSyntaxRefusesCollectionKeys(t *testing.T) {
	rd, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	const head = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: a\n"
	for _, tc := range []struct {
		name, src string
		line      int
	}{
		{"braces as a value", head + "data:\n  k: {{v}}\n", 6},
		{"sequence key", head + "data:\n  ? [a, b]\n  : c\n", 6},
		{"alias of a mapping as key", head + "x: &m {y: z}\ndata: {*m : c}\n", 6},
		{"second document", head + "---\n" + head + "data:\n  k: {{v}}\n", 11},
		{"quoted braces", head + "data:\n  k: \"{{v}}\"\n", 0},
		{"explicit scalar key", head + "data:\n  ? k\n  : c\n", 0},
		{"merge key", head + "x: &m {y: z}\ndata:\n  <<: *m\n", 0},
	} {
		res, err := rd.Extract(context.Background(), lang.File{Path: "a.yaml", Src: []byte(tc.src)})
		if err != nil {
			t.Fatal(err)
		}
		got := 0
		if len(res.SyntaxErrors) > 0 {
			got = res.SyntaxErrors[0].Line
		}
		if res.Dialect != "kubernetes" || res.SyntaxErrors == nil || got != tc.line || (tc.line != 0) != (res.SyntaxErrorCount > 0) {
			t.Errorf("%s: %s %d errors at line %d, want line %d", tc.name, res.Dialect, res.SyntaxErrorCount, got, tc.line)
		}
	}
}
