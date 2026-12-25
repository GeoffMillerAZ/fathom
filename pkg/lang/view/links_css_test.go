package view_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func cssRows(tree map[string]string, unread ...string) []string {
	var files []view.FileResult
	for _, name := range slices.Sorted(maps.Keys(tree)) {
		files = append(files, view.FileResult{Path: name, Src: []byte(tree[name])})
	}
	for _, name := range unread {
		files = append(files, view.FileResult{Path: name, Err: "unreadable"})
	}
	var rows []string
	for _, l := range view.Links(files) {
		if l.Family != "css-var" {
			continue
		}
		row := fmt.Sprintf("%s:%d %s %s", l.From.Path, l.Line, l.From.Key, l.Status)
		if l.To != nil {
			row += " " + l.To.Path + "#" + l.To.Key
		}
		if l.Target != nil {
			row += " " + l.Target.Path + "#" + l.Target.Key
		}
		if l.Reason != "" {
			row += " " + l.Reason
		}
		rows = append(rows, row)
	}
	slices.Sort(rows)
	return rows
}

func TestCSSVarLinks(t *testing.T) {
	var sheet, theme, far strings.Builder
	var want []string
	sheet.WriteString("@import \"theme.css\";\n")
	line := 1
	use := func(value string, rows ...string) {
		line++
		fmt.Fprintf(&sheet, "a { color: %s }\n", value)
		for _, row := range rows {
			want = append(want, fmt.Sprintf("app.css:%d %s", line, row))
		}
	}
	for i := range 25 {
		fmt.Fprintf(&theme, ":root { --t%d: red; }\n", i)
		use(fmt.Sprintf("var(--t%d)", i), fmt.Sprintf(" linked theme.css#--t%d", i))
	}
	for i := range 10 {
		fmt.Fprintf(&far, ".x{--f%d:1px}\n", i)
		use(fmt.Sprintf("var( /* c */ --f%d )", i), fmt.Sprintf(" candidate far.css#--f%d", i))
	}
	for i := range 10 {
		use(fmt.Sprintf("var(--gone%d)", i), fmt.Sprintf("--gone%d missing app.css#--gone%d property-not-defined", i, i))
	}
	for i := range 5 {
		use(fmt.Sprintf("var(--none%d, blue)", i), fmt.Sprintf("--none%d unknown fallback", i))
	}
	use("var(--t0, var(--gone10))", " linked theme.css#--t0", "--gone10 missing app.css#--gone10 property-not-defined")
	use("var(--T0)", "--T0 missing app.css#--T0 property-not-defined")
	use(`var(--a\:b)`, `--a\:b unknown escaped-name`)
	// Comments, strings, selectors and conditions hold no use and no definition.
	use("\"var(--s)\" /* var(--c) --c: 1 */")
	sheet.WriteString(".b--sel:hover { x: y } @supports (--sup: 1) { }\n")
	line++
	use("var(--sel)", "--sel missing app.css#--sel property-not-defined")
	use("var(--sup)", "--sup missing app.css#--sup property-not-defined")
	sheet.WriteString("@property --reg { syntax: '*' }\n.c { --own: 1 }\n")
	line += 2
	use("var(--reg)", " linked app.css#--reg")
	use("var(--own)", " linked app.css#--own")
	use("var(--js)", " candidate set.js#--js")

	got := cssRows(map[string]string{
		"app.css": sheet.String(), "theme.css": theme.String(), "far.css": far.String(),
		"set.js": "// el.style.setProperty(name, 1)\nconst r = /'/; el.style.setProperty(\"--js\", 1)\n",
	})
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if len(got) < 50 {
		t.Errorf("%d uses, want at least 50", len(got))
	}

	page := map[string]string{
		"p/index.html": `<link rel="stylesheet" href="../s/a.css?v=1">
<style>
  :root { --block: 1 }
  b { x: var(--a) var(--deep) }
</style>
<p style="--attr: 1; y: var(--attr) var(--block)">
<svg><style><![CDATA[ c { --svg: 1 } ]]></style></svg>
<i style="z: var(--svg)"></i>
`,
		"s/a.css": "@import url(b.css);\n:root{--a:1}\n",
		"s/b.css": ":root{--deep:1}\n",
	}
	want = []string{
		"p/index.html:4  linked s/a.css#--a", "p/index.html:4  linked s/b.css#--deep",
		"p/index.html:6  linked p/index.html#--attr", "p/index.html:6  linked p/index.html#--block",
		"p/index.html:8  linked p/index.html#--svg",
	}
	if got := cssRows(page); !slices.Equal(got, want) {
		t.Errorf("page got\n%s", strings.Join(got, "\n"))
	}

	missing := "u.css:1 --n missing u.css#--n property-not-defined"
	for _, c := range []struct {
		name, file, src, reason string
	}{
		{"control", "ok.js", "let x", ""},
		{"computed", "a.js", "el.style.setProperty(name, 1)", "computed-property"},
		{"built", "a.ts", "el.style.setProperty(`--${k}`, 1)", "computed-property"},
		{"joined", "a.mjs", "el.style.setProperty('--' + k, 1)", "computed-property"},
		{"cssText", "a.js", "el.style.cssText = s", "computed-property"},
		{"setAttribute", "a.html", "<b onclick=\"this.setAttribute('style', s)\">", "computed-property"},
		{"scheme", "a.html", `<link rel="stylesheet" href="https://x.test/a.css">`, "outside-sheet"},
		{"slashes", "a.css", `@import "//x.test/a.css";`, "outside-sheet"},
		{"package", "a.css", `@import "tailwindcss";`, "outside-sheet"},
		{"node_modules", "a.css", `@import "node_modules/p/a.css";`, "outside-sheet"},
		{"scss", "a.scss", "", "unread-style-source"},
		{"tsx", "a.tsx", "", "unread-style-source"},
		{"pcss", "a.pcss", "", "unread-style-source"},
		{"stylus", "a.styl", "", "unread-style-source"},
		{"astro", "a.astro", "", "unread-style-source"},
		{"svg style", "a.svg", "<svg><style>:root{--n:1}</style></svg>", "unread-style-source"},
		{"svg attribute", "a.svg", `<svg style="--n:1"/>`, "unread-style-source"},
		{"go template", "a.tmpl", "<style>:root{--n:1}</style>", ""},
		{"plain svg", "a.svg", "<!-- icon --><svg><path d=\"M0\"/></svg>", ""},
		{"template", "a.html", "<style>:root{--{{ .Name }}: 1}</style>", "template-action"},
		{"escaped", "a.css", `:root{--\6e: 1}`, "escaped-name"},
	} {
		want := []string{missing}
		if c.reason != "" {
			want = []string{"u.css:1 --n unknown " + c.reason}
		}
		// LP2-121 reads a Go template, so its definition is a candidate.
		if c.name == "go template" {
			want = []string{"u.css:1  candidate a.tmpl#--n"}
		}
		if got := cssRows(map[string]string{"u.css": "a{b:var(--n)}", c.file: c.src}); !slices.Equal(got, want) {
			t.Errorf("%s: got %q want %q", c.name, got, want)
		}
	}
	got = cssRows(map[string]string{"u.css": "a{b:var(--n)}"}, "z.css")
	if want := []string{"u.css:1 --n unknown unreadable", "z.css:0  unknown unreadable"}; !slices.Equal(got, want) {
		t.Errorf("unread: got %q", got)
	}
	got = cssRows(map[string]string{"u.css": "a{b:var(--{{k}})}"})
	if want := []string{"u.css:1  unknown computed-name"}; !slices.Equal(got, want) {
		t.Errorf("computed name: got %q", got)
	}

	many := map[string]string{"u.css": "a{b:var(--n)}"}
	for i := range 9 {
		many[fmt.Sprintf("d%d.css", i)] = "a{--n:1}"
	}
	if got := cssRows(many); !slices.Equal(got, []string{"u.css:1 --n unknown too-many-definitions"}) {
		t.Errorf("cap: got %q", got)
	}
	delete(many, "d8.css")
	if got := cssRows(many); len(got) != 8 {
		t.Errorf("under cap: got %q", got)
	}
}
