package view

import (
	"fmt"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestResolveUnknownKeyNamesCandidates(t *testing.T) {
	r := lang.Result{Dialect: "python"}
	for i := range 12 {
		r.Symbols = append(r.Symbols, lang.Symbol{Key: fmt.Sprintf("m.C%02d.f", 11-i), Name: "f", Line: i + 1, EndLine: i + 1})
	}
	r.Symbols = append(r.Symbols, lang.Symbol{Key: "m.xf", Name: "xf", Line: 20, EndLine: 20})
	for _, c := range []struct {
		key  string
		want []string
	}{
		{"f", []string{"m.py#m.C00.f", "m.py#m.C01.f", "m.py#m.C02.f", "m.py#m.C03.f", "m.py#m.C04.f", "m.py#m.C05.f", "m.py#m.C06.f", "m.py#m.C07.f", "m.py#m.C08.f", "m.py#m.C09.f"}},
		{"absent", []string{}},
	} {
		got, err := ResolveAddress("m.py#"+c.key, "", r)
		if err != nil {
			t.Fatal(err)
		}
		addresses := []string{}
		for _, s := range got.Candidates {
			addresses = append(addresses, s.Address)
		}
		if got.Status != ResolveNotFound || got.Reason != "no-such-key" || !slices.Equal(addresses, c.want) {
			t.Errorf("%s: %s %s %v", c.key, got.Status, got.Reason, addresses)
		}
	}
}
