package view

import (
	"fmt"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestKotlinDeltaNamesChangedDeclarations(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) lang.Result {
		got, err := reader.Extract(t.Context(), lang.File{Path: "p/C.kt", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	const head = "package p\n\nimport a.B\n\nabstract class C {\n"
	const intF, strF = "    fun f(a: Int = 1) { one() }\n", "    fun f(s: String) { two() }\n"
	for _, tc := range []struct {
		name, before, after string
		want, residuals     []string
	}{
		{"reorder", intF + strF, strF + intF, []string{"changed C 1"}, nil},
		{"one body", intF + strF, intF + "    fun f(s: String) { three() }\n",
			[]string{"changed C 1", "changed C.f 2"}, nil},
		{"delete", intF + strF, strF, []string{"changed C 1", "removed C.f 2"}, nil},
		{"syntax error", intF, "    fun = = (\n", nil, []string{"partial-input"}},
	} {
		before, after := head+tc.before+"}\n", head+tc.after+"}\n"
		doc := Delta("p/C.kt", read(before), read(after), Sources{Before: []byte(before), After: []byte(after)})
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
				residuals = append(residuals, r.Reason)
			}
		}
		slices.Sort(got)
		slices.Sort(tc.want)
		if !slices.Equal(got, tc.want) || !slices.Equal(residuals, tc.residuals) {
			t.Errorf("%s: entries %q residuals %q", tc.name, got, residuals)
		}
	}
}
