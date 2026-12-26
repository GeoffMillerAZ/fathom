package view

import (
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
		{"written twice", ".a{x:y}\n.a{z:w}", ".a{x:y}\n.a{z:w}", []string{"unknown-occurrence"}},
		{"themes", ".d{--c:1}\n.l{--c:2}", ".d{--c:1}\n.l{--c:2}", []string{"unknown-occurrence"}},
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
