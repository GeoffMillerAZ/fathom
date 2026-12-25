package extractor

import (
	"strings"
	"testing"
)

func TestSplitCSharpClosersKeepsShifts(t *testing.T) {
	for in, want := range map[string]string{
		"a >> b ;":       "a >> b ;",
		"a >> ( b ) ;":   "a >> ( b ) ;",
		"a >>> 2 ;":      "a >>> 2 ;",
		"operator >> (":  "operator >> (",
		"T >> { U":       "T > > { U",
		"T >>> ( ) ;":    "T > > > ( ) ;",
		"T >> [ 0 ] >> ": "T > > [ 0 ] >>",
	} {
		var toks []goToken
		for _, text := range strings.Fields(in) {
			toks = append(toks, goToken{text: text})
		}
		var got []string
		for _, tok := range splitCSharpClosers(toks) {
			got = append(got, tok.text)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%q: got %q", in, got)
		}
	}
}
