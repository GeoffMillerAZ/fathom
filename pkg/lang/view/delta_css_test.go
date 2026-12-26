package view

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// cssDelta is each entry as "change name" and each symbol residual as its
// reason and counts.
func cssDelta(t *testing.T, before, after string) []string {
	t.Helper()
	return cssDeltaOf(t, before, after, true)
}

// cssDeltaBare gives Delta the two results and no source text.
func cssDeltaBare(t *testing.T, before, after string) []string {
	t.Helper()
	return cssDeltaOf(t, before, after, false)
}

func cssDeltaOf(t *testing.T, before, after string, sourced bool) []string {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) lang.Result {
		if src == "" {
			return lang.Result{}
		}
		got, err := reader.Extract(t.Context(), lang.File{Path: "d/a.css", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	var sources []Sources
	if sourced {
		sources = []Sources{{Before: []byte(before), After: []byte(after)}}
	}
	doc := Delta("d/a.css", read(before), read(after), sources...)
	var out []string
	for _, e := range doc.Entries {
		out = append(out, strings.TrimSpace(string(e.Kind)+" "+e.Identity.Name))
	}
	for _, r := range doc.Residuals {
		if r.Record == "symbol" {
			out = append(out, r.Reason)
		}
	}
	slices.Sort(out)
	return out
}

func TestCSSDelta(t *testing.T) {
	const base = ":root{--gap:1px}\n.a{color:red}\n.b{x:y}\n"
	for _, c := range []struct {
		name, before, after string
		want                []string
	}{
		{"layout and comments", base, "/* n */\n:root {\n  --gap: 1px;\n}\n.b { x: y; }\n.a { color: red }\n", nil},
		{"added removed changed", base, ":root{--gap:2px}\n.a{color:red}\n.c{x:y}\n",
			[]string{"added .c", "changed --gap", "changed :root", "removed .b"}},
		{"into a media query", ".a{x:y}", "@media print{.a{x:y}}", []string{"changed .a"}},
		{"written twice", ".a{x:y}\n.a{z:w}", ".a{x:y}\n.a{z:w}", nil},
		{"themes", ".d{--c:1}\n.l{--c:2}", ".d{--c:1}\n.l{--c:2}", nil},
		{"unread rule", ".a{x:y // n\n}\n.b{x:y}", ".a{x:y // n\n}\n.b{x:z}", []string{"changed .b", "no-fingerprint"}},
		{"unclosed comment", ".a{x:y}", "/* open\n.a{x:y}", []string{"partial-input"}},
		{"no sources", "", "", []string{"missing-source"}},
		{"new file", "", ".a{x:y}", []string{"added .a"}},
	} {
		got := cssDelta(t, c.before, c.after)
		if c.name == "no sources" {
			got = cssDeltaBare(t, ".a{x:y}", ".b{x:y}")
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	for _, unread := range []string{".a{x:\"y}\n", ".a{x:y}\n/* open"} {
		for _, got := range cssDelta(t, ".a{x:y}\n.b{x:y}", unread) {
			if strings.HasPrefix(got, "removed") {
				t.Errorf("%q: %s", unread, got)
			}
		}
	}
}

func cssDocument(t *testing.T, reader *lang.Reader, before, after string) DeltaDoc {
	t.Helper()
	read := func(src string) lang.Result {
		got, err := reader.Extract(t.Context(), lang.File{Path: "d/a.css", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	return Delta("d/a.css", read(before), read(after), Sources{Before: []byte(before), After: []byte(after)})
}

func TestCSSDeltaComparesRepeatedSelectors(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	// testdata/css_delta/replay.json holds hand-written pairs and the names
	// postcss 8.5.35 reads as changed (calibration/oracles/lang-library/lp2-247).
	raw, err := os.ReadFile("../testdata/css_delta/replay.json")
	if err != nil {
		t.Fatal(err)
	}
	var replay []struct {
		Before, After string
		Changed       []string
	}
	if err := json.Unmarshal(raw, &replay); err != nil || len(replay) == 0 {
		t.Fatal(len(replay), err)
	}
	for i, p := range replay {
		doc := cssDocument(t, reader, p.Before, p.After)
		var listed []string
		for _, e := range doc.Entries {
			listed = append(listed, e.Identity.Kind+" "+e.Identity.Name)
		}
		unknown := slices.ContainsFunc(doc.Residuals, func(r DeltaDocResidual) bool { return r.Record == "symbol" })
		for _, name := range listed {
			if !slices.Contains(p.Changed, name) {
				t.Errorf("replay %d: %q listed, postcss reads no change", i, name)
			}
		}
		for _, name := range p.Changed {
			if !slices.Contains(listed, name) && !unknown {
				t.Errorf("replay %d: %q changed, absent without an unknown", i, name)
			}
		}
	}
	for _, c := range []struct {
		name, before, after string
		want                []string
	}{
		{"same list", ".a{x:y}\n.a{z:w}", "/* n */ .a { x: y }\n.a { z: w }", nil},
		{"one of two changed", ".a{x:y}\n.a{z:w}", ".a{x:y}\n.a{z:v}", []string{"changed .a 2/2"}},
		{"reordered", ".a{x:y}\n.a{z:w}", ".a{z:w}\n.a{x:y}", []string{"changed .a 2/2"}},
		{"one more", ".a{x:y}", ".a{x:y}\n.a{z:w}", []string{"changed .a 1/2"}},
		{"both gone", ".a{x:y}\n.a{z:w}\n.b{}", ".b{}", []string{"removed .a 2/0"}},
		{"both new", ".b{}", ".b{}\n.a{x:y}\n.a{z:w}", []string{"added .a 0/2"}},
		{"themes", ".d{--c:1}\n.l{--c:2}", ".d{--c:1}\n.l{--c:2}", nil},
		{"one unread", ".a{x:y // n\n}\n.a{z:w}", ".a{x:y // n\n}\n.a{z:v}", []string{"unknown-occurrence"}},
		{"decimal keyframe", "@keyframes k{0%{a:b}6.5%{a:c}}\n.b{c:d}", "@keyframes k{0%{a:b}6.5%{a:d}}\n.b{c:e}",
			[]string{"changed .b", "changed k"}},
		{"bad declaration", ".a{*display:inline;x:y}\n.b{c:d}", ".a{*display:inline;x:z}\n.b{c:e}",
			[]string{"changed .b", "no-fingerprint"}},
		{"bad and layout", ".a{x:y;*zoom:1}\n.b{c:d}", "/* n */\n.a { x: y; *zoom: 1 }\n.b { c: d }",
			[]string{"no-fingerprint"}},
		{"keyframes", "@keyframes k{from{a:b}}", "@keyframes k{from{a:c}}", []string{"changed k"}},
		{"keyframes layout", "@keyframes k{from{a:b}}", "@keyframes k { /* n */ from { a: b } }", nil},
		{"keyframes twice", "@-webkit-keyframes k{from{a:b}}\n@keyframes k{from{a:b}}",
			"@-webkit-keyframes k{from{a:b}}\n@keyframes k{from{a:c}}", []string{"changed k 2/2"}},
		{"theme", "@theme{--a:1;--b:2}", "@theme{--a:1;--b:3}", []string{"changed --b"}},
		{"theme kind", "@theme{--a:1}", "@theme inline{--a:1}", []string{"changed --a"}},
		{"theme reset", "@theme{--color-*: initial;--a:1}", "@theme{--color-*: initial;--a:2}",
			[]string{"changed --a", "namespace-reset"}},
		{"bad prelude", "*html .a{x:y}\n.b{c:d}", "*html .a{x:y}\n.b{c:e}", []string{"partial-input"}},
	} {
		doc := cssDocument(t, reader, c.before, c.after)
		var got []string
		for _, e := range doc.Entries {
			s := string(e.Kind) + " " + e.Identity.Name
			if e.Rules != nil {
				s += fmt.Sprintf(" %d/%d", e.Rules.Before, e.Rules.After)
			}
			got = append(got, s)
		}
		for _, r := range doc.Residuals {
			if r.Record == "symbol" {
				got = append(got, r.Reason)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
