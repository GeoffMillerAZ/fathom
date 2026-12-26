package view

import (
	"fmt"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestPHPDeltaNamesChangedDeclarations(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) lang.Result {
		got, err := reader.Extract(t.Context(), lang.File{Path: "p/C.php", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	const head = "<?php\nnamespace P;\n\nclass C\n{\n"
	const one, two = "    function f($a = 'x') { one(); }\n", "    function g() { two(); }\n"
	for _, tc := range []struct {
		name, before, after string
		want, residuals     []string
	}{
		{"reformat", one + two, "\n" + two + "    // c\n" + one, []string{"changed C 1"}, nil},
		{"one body", one + two, one + "    function g() { three(); }\n",
			[]string{"changed C 1", "changed C.g 1"}, nil},
		{"delete", one + two, two, []string{"changed C 1", "removed C.f 1"}, nil},
		{"syntax error", one, "    function = = (\n", nil, []string{"partial-input"}},
	} {
		before, after := head+tc.before+"}\n", head+tc.after+"}\n"
		doc := Delta("p/C.php", read(before), read(after), Sources{Before: []byte(before), After: []byte(after)})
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
