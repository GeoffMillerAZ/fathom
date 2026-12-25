package view_test

import (
	"bytes"
	"context"
	htmltemplate "html/template"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"golang.org/x/net/html"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	_ "github.com/geoffmilleraz/fathom/pkg/lang/templ" // registers the .templ reader
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
	"github.com/geoffmilleraz/fathom/pkg/lang/view/testdata/templsite"
)

// rendered collects the classes and var() names of a rendered page.
func rendered(t *testing.T, page string, classes, vars map[string]bool) {
	t.Helper()
	z := html.NewTokenizer(strings.NewReader(page))
	for z.Next() != html.ErrorToken {
		for _, a := range z.Token().Attr {
			if a.Key == "class" {
				for _, c := range strings.Fields(a.Val) {
					classes[c] = true
				}
			}
		}
	}
	for _, m := range regexp.MustCompile(`var\((--[\w-]+)`).FindAllStringSubmatch(page, -1) {
		vars[m[1]] = true
	}
}

// sheetFor declares each class and custom property, and one unused class.
func sheetFor(classes, vars map[string]bool) string {
	b := strings.Builder{}
	for c := range classes {
		b.WriteString("." + strings.ReplaceAll(c, "&", `\&`) + "{}\n")
	}
	for v := range vars {
		b.WriteString(":root{" + v + ":1}\n")
	}
	return b.String() + ".unused{}\n"
}

// used is the class and property names that the links of file use, and the
// names that no file uses.
func used(files []view.FileResult, file string) (classes, vars, unmatched map[string]bool) {
	classes, vars, unmatched = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, l := range view.TreeLinksWith(files, "css-class") {
		switch {
		case l.Family == "css-class" && l.Edge == "declares" && l.Status == "unmatched":
			unmatched[l.From.Key] = true
		case l.From.Path != file || l.To == nil:
		case l.Family == "css-class":
			classes[l.To.Key] = true
		case l.Family == "css-var":
			vars[l.To.Key] = true
		}
	}
	return classes, vars, unmatched
}

// cssVarGaps is the css-var links that are unknown or missing.
func cssVarGaps(files []view.FileResult) []string {
	var rows []string
	for _, l := range view.TreeLinks(files) {
		if l.Family == "css-var" && (l.Status == "unknown" || l.Status == "missing") {
			rows = append(rows, l.From.Path+" "+l.Status+" "+l.Reason)
		}
	}
	slices.Sort(rows)
	return rows
}

func source(name, src string) view.FileResult {
	return view.FileResult{Path: name, Src: []byte(src)}
}

func nameList(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func sameNames(t *testing.T, what string, got, want map[string]bool) {
	t.Helper()
	if !slices.Equal(nameList(got), nameList(want)) {
		t.Errorf("%s: got %q, want %q", what, nameList(got), nameList(want))
	}
}

const goPage = `{{define "row"}}<li class="row0 row1">x</li>{{end -}}
<style>a { color: var(--g0) }</style>
<p class="g0 g1 g2"></p><p class="g3 g4"></p><p class='g5'></p><p class=g6></p>
<p class="g7 {{if .On}}on0 on1{{else}}off0{{end}} g8"></p>
<p class="{{if .On}}on2{{end}}"></p>
<p {{if .On}}class="attr0"{{else}}class="attr1"{{end}}></p>
<p class="{{with .Name}}with0{{else}}with1{{end}}"></p>
<ul>{{range .Items}}<li class="range0">x</li>{{else}}<li class="range1">x</li>{{end}}</ul>
{{$v := 1}}<p class="{{$v = 2}}g9 {{/* note */}}g10"></p>
<div style="margin: var(--g1)"></div>
<div style="padding: var(--g2); --d: 1"></div>
<style>a { b: var(--g3) } {{if .On}} b { c: var(--g4) } {{end}}</style>
{{template "row"}}{{block "tail" .}}<i class="tail0"></i>{{end}}
<script>document.body.classList.add("js1")</script>
`

func TestTemplMarkupLinks(t *testing.T) {
	templSrc, err := os.ReadFile("testdata/templsite/site.templ")
	if err != nil {
		t.Fatal(err)
	}
	t.Run("templ against its rendered pages", func(t *testing.T) {
		classes, vars := map[string]bool{}, map[string]bool{}
		for _, on := range []bool{true, false} {
			for _, extra := range []string{"x", "y", ""} {
				var page bytes.Buffer
				if err := templsite.Page(on, extra, templ.Attributes{"class": "spread0"}).Render(context.Background(), &page); err != nil {
					t.Fatal(err)
				}
				rendered(t, page.String(), classes, vars)
			}
		}
		gotClasses, gotVars, unmatched := used([]view.FileResult{
			source("all.css", sheetFor(classes, vars)), source("site.templ", string(templSrc))}, "site.templ")
		// The rest are built at run time: a spread, a prefix and a css component.
		static := map[string]bool{}
		for c := range classes {
			if c != "spread0" && !strings.HasPrefix(c, "pre-") && !strings.HasPrefix(c, "tone_") {
				static[c] = true
			}
		}
		if len(static) < 40 {
			t.Fatalf("%d static class sites", len(static))
		}
		sameNames(t, "classes", gotClasses, static)
		sameNames(t, "properties", gotVars, vars)
		sameNames(t, "unmatched", unmatched, nil)
	})

	t.Run("go template against its rendered pages", func(t *testing.T) {
		page := htmltemplate.Must(htmltemplate.New("").Parse(goPage))
		classes, vars := map[string]bool{}, map[string]bool{}
		for _, data := range []map[string]any{{"On": true, "Name": "n", "Items": []int{1}}, {"On": false}} {
			var out bytes.Buffer
			if err := page.Execute(&out, data); err != nil {
				t.Fatal(err)
			}
			rendered(t, out.String(), classes, vars)
		}
		if len(classes) < 20 {
			t.Fatalf("%d class sites", len(classes))
		}
		for _, name := range []string{"page.gohtml", "page.gotmpl", "page.tmpl", "page.html"} {
			file := source(name, goPage)
			if name == "page.html" {
				file.Result.Dialect = "go-template"
			}
			gotClasses, gotVars, unmatched := used([]view.FileResult{source("all.css", sheetFor(classes, vars)), file}, name)
			sameNames(t, name+" classes", gotClasses, classes)
			sameNames(t, name+" properties", gotVars, vars)
			sameNames(t, name+" unmatched", unmatched, map[string]bool{"unused": true})
		}
	})

	t.Run("built names", func(t *testing.T) {
		sheet := ".pre-a{}\n.a-suf{}\n.glued-on{}\n.unused{}\n:root{--p:1}\n.z{a:var(--none)}\n"
		templ := func(body string) string {
			return "package x\n\ntempl a(s string, m templ.Attributes) {\n" + body + "\n}\n"
		}
		all := []string{"a-suf", "glued-on", "pre-a", "unused", "z"}
		// The css-var rows that are not a link to a definition.
		var (
			none     = []string{"s.css missing property-not-defined"}
			computed = []string{"s.css unknown computed-property"}
			stopped  = []string{"s.css unknown unread-style-source"}
		)
		built := func(file string) []string { return []string{file + " unknown computed-name", computed[0]} }
		for _, c := range []struct {
			name, src string
			unmatched []string
			vars      []string
		}{
			{"a.templ", templ("<p></p>"), all, none},
			{"a.templ", templ("<p class={ s }></p>"), nil, none},
			{"a.templ", templ("<p { m... }></p>"), nil, built("a.templ")},
			{"a.templ", templ("<p { s }=\"v\"></p>"), nil, built("a.templ")},
			{"a.templ", templ("<p style={ s }></p>"), all, built("a.templ")},
			{"a.templ", templ("@templ.Raw(s)"), nil, built("a.templ")},
			{"a.templ", templ("{ children... }"), all, none},
			{"a.templ", "package x\n\ncss c(s string) {\n\tcolor: { s };\n}\n", all, built("a.templ")},
			{"a.templ", templ("<p class=\"unused\">"), nil, stopped},
			{"a.gohtml", `<p class="pre-{{.}}"></p>`, []string{"a-suf", "glued-on", "unused", "z"}, none},
			{"a.gohtml", `<p class="{{.}}-suf"></p>`, []string{"glued-on", "pre-a", "unused", "z"}, none},
			{"a.gohtml", `<p class="glued-{{if .}}on{{else}}off{{end}}"></p>`, []string{"a-suf", "pre-a", "unused", "z"}, none},
			{"a.gohtml", `<p class="{{.}}"></p>`, nil, none},
			{"a.gohtml", `<p {{.}}></p>`, nil, built("a.gohtml")},
			{"a.gohtml", `<p style="{{.}}"></p>`, all, built("a.gohtml")},
			{"a.gohtml", `<p style="color: var(--{{.}})"></p>`, all, built("a.gohtml")},
			{"a.gohtml", `<style>.{{.}} {}</style>`, nil, []string{"s.css unknown template-action"}},
			{"a.gohtml", `{{template "other" .}}`, all, none},
			{"a.gohtml", `{{if}}`, nil, stopped},
			{"a.templ", "package x\n\ncss c() {\n\tcolor: { brandVar() };\n}\n", all, built("a.templ")},
		} {
			files := []view.FileResult{source(c.name, c.src), source("s.css", sheet)}
			_, _, unmatched := used(files, c.name)
			if got := nameList(unmatched); !slices.Equal(got, c.unmatched) {
				t.Errorf("%q: unmatched %q, want %q", c.src, got, c.unmatched)
			}
			if got := cssVarGaps(files); !slices.Equal(got, c.vars) {
				t.Errorf("%q: css-var %q, want %q", c.src, got, c.vars)
			}
		}
	})

	t.Run("lines", func(t *testing.T) {
		var got []int
		files := []view.FileResult{source("a.gohtml", "{{if .}}\n<p>\n{{end}}\n<p class=\"a\"></p>"),
			source("b.templ", "package x\n\ntempl a() {\n\t<p\n\t\tclass=\"a\"></p>\n\t<style>\n\t\t.b { c: var(--q) }\n\t</style>\n}\n"),
			source("s.css", ".a{}\n:root{--q:1}"), {Path: "u.templ", Result: lang.Result{}, Err: "unreadable"}}
		for _, l := range view.TreeLinksWith(files, "css-class") {
			if l.Edge == "uses" && l.To != nil {
				got = append(got, l.Line)
			}
		}
		if !slices.Equal(got, []int{4, 4, 7}) {
			t.Errorf("lines %v", got)
		}
	})
}
