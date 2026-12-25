package view_test

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func classLinks(tree map[string]string, unread ...string) []view.Link {
	var files []view.FileResult
	for _, name := range slices.Sorted(maps.Keys(tree)) {
		files = append(files, view.FileResult{Path: name, Src: []byte(tree[name])})
	}
	for _, name := range unread {
		files = append(files, view.FileResult{Path: name, Err: "unreadable"})
	}
	return slices.DeleteFunc(view.TreeLinksWith(files, "css-class"), func(l view.Link) bool { return l.Family != "css-class" })
}

func classRows(tree map[string]string, unread ...string) []string {
	var rows []string
	for _, l := range classLinks(tree, unread...) {
		row := fmt.Sprintf("%s %s %s %s", l.From.Path, l.Edge, l.From.Key, l.Status)
		if l.To != nil {
			row += " " + l.To.Path + "#" + l.To.Key
		}
		if l.Reason != "" {
			row += " " + l.Reason
		}
		rows = append(rows, row)
	}
	slices.Sort(rows)
	return rows
}

func TestCSSClassLinks(t *testing.T) {
	var app, far, page, script strings.Builder
	var want []string
	add := func(format string, args ...any) { want = append(want, fmt.Sprintf(format, args...)) }
	page.WriteString("<link rel=stylesheet href=app.css>\n<script src=app.js></script>\n")
	for i := range 30 {
		fmt.Fprintf(&app, ".u%d { x: y }\n", i)
		fmt.Fprintf(&page, "<p class=\"u%d u%d\"></p>\n", i, i)
		add("index.html uses u%d linked app.css#u%d", i, i)
	}
	for i := range 10 {
		fmt.Fprintf(&far, "div:not(.f%d) > a { x: y }\n", i)
		fmt.Fprintf(&script, "el.classList.add('f%d');\n", i)
		add("app.js uses f%d candidate far.css#f%d", i, i)
	}
	app.WriteString(".card { & .nest:is(.is-a, .is-b) { color: red } }\n" +
		"@media (min-width: 1.5em) { .in-media.compound[data-x=\".no\"] { b: url(.no2) } }\n" +
		"@import url(\"more.css\"); .w\\:x::after { content: \".no3\" } /* .no4 */\n" +
		".applied { x: y } .host { @apply applied; }\n")
	page.WriteString("<p class=\"card nest is-a is-b in-media compound w:x host m1\"></p>\n")
	for _, name := range []string{"card", "nest", "is-a", "is-b", "in-media", "compound", "w:x", "host"} {
		add("index.html uses %s linked app.css#%s", name, name)
	}
	add("app.css uses applied linked app.css#applied")
	add("index.html uses m1 linked more.css#m1")
	script.WriteString("x.classList.remove('r1'); x.classList.toggle('r2', flag); x.classList.contains('r3');\n" +
		"x.className = 'r4 r5'; x.setAttribute('class', \"r6\"); x.closest('.r7 > a[href$=\".no\"]');\n" +
		"document.querySelectorAll(`#id .r8, .r9`); x.innerHTML = '<i class=\"r10\"></i>';\n")
	for i := 1; i <= 10; i++ {
		add("app.js uses r%d unmatched", i)
	}
	// Six built names, each limited by a prefix or a suffix.
	script.WriteString("x.classList.add('pre-' + a);\nx.classList.add(a + '-suf');\nx.className = `t-${a} plain`;\n" +
		"x.setAttribute('class', 'in-' + a + '-out');\nx.querySelector('.q-' + a);\nx.innerHTML = '<i class=\"h-' + a + '\">';\n" +
		"x.querySelector('#' + a);\n")
	add("app.js uses  unknown computed-name")
	add("app.js uses plain unmatched")
	built := []string{"pre-a", "a-suf", "t-a", "in-a-out", "q-a", "h-a"}
	for _, name := range built {
		fmt.Fprintf(&app, ".%s {}\n", name)
		add("app.css declares %s unknown computed-name", name)
	}
	unused := []string{"z0", "z1", "z2", "z3", "z4", "z5", "z6", "z7"}
	for _, name := range unused {
		fmt.Fprintf(&app, ".%s {}\n", name)
		add("app.css declares %s unmatched", name)
	}
	tree := map[string]string{
		"app.css": app.String(), "far.css": far.String(), "more.css": ".m1 {}",
		"index.html": page.String(), "app.js": script.String(),
	}
	slices.Sort(want)
	got := classRows(tree)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	uses, selectors := 0, map[string]bool{}
	for _, l := range classLinks(tree) {
		if l.Edge == "uses" {
			uses++
		} else {
			selectors[l.From.Key] = true
		}
		if l.To != nil {
			selectors[l.To.Key] = true
		}
	}
	if uses < 60 || len(selectors) < 30 {
		t.Fatalf("seeded %d uses and %d selectors", uses, len(selectors))
	}

	// Without the files that build names, each gap stops unmatched.
	base := map[string]string{"a.css": ".used {} .idle {}", "a.html": `<p class="used gone">`}
	linked := "a.html uses used candidate a.css#used"
	for _, c := range []struct {
		name  string
		extra map[string]string
		want  []string
	}{
		{"plain", nil, []string{"a.css declares idle unmatched", linked, "a.html uses gone unmatched"}},
		{"tailwind directive", map[string]string{"t.css": "@tailwind utilities;"},
			[]string{"a.css declares idle unmatched", linked, "a.html uses gone unknown utility-or-unknown"}},
		{"tailwind import", map[string]string{"t.css": `@import "tailwindcss";`},
			[]string{"a.css declares idle unmatched", linked, "a.html uses gone unknown utility-or-unknown"}},
		{"tailwind config", map[string]string{"tailwind.config.js": "module.exports = require('x')"},
			[]string{"a.css declares idle unmatched", linked, "a.html uses gone unknown utility-or-unknown"}},
		{"computed", map[string]string{"b.js": "e.className = name"},
			[]string{"a.css declares idle unknown computed-name", linked, "a.html uses gone unmatched", "b.js uses  unknown computed-name"}},
		{"aliased list", map[string]string{"b.js": "const c = e.classList; c.add(n)"},
			[]string{"a.css declares idle unknown computed-name", linked, "a.html uses gone unmatched", "b.js uses  unknown computed-name"}},
		{"no semicolons", map[string]string{"b.js": "e.className = 'used'\ne.id = 'z'\ne.className += ' used'\nf()\ne[\"className\"] = 'used'\nconst {className} = props\ng(a, className, b)"},
			[]string{"a.css declares idle unmatched", linked, "a.html uses gone unmatched", "b.js uses used candidate a.css#used"}},
		{"continued line", map[string]string{"b.js": "e.className = 'used '\n  + name"},
			[]string{"a.css declares idle unknown computed-name", linked, "a.html uses gone unmatched", "b.js uses used candidate a.css#used", "b.js uses  unknown computed-name"}},
		{"bracket write", map[string]string{"b.js": "e[\"className\"] = k"},
			[]string{"a.css declares idle unknown computed-name", linked, "a.html uses gone unmatched", "b.js uses  unknown computed-name"}},
		{"shorthand", map[string]string{"b.js": "Object.assign(e, {id, className})"},
			[]string{"a.css declares idle unknown computed-name", linked, "a.html uses gone unmatched", "b.js uses  unknown computed-name"}},
		{"quoted key", map[string]string{"b.js": "Object.assign(e, {\"className\": k})"},
			[]string{"a.css declares idle unknown computed-name", linked, "a.html uses gone unmatched", "b.js uses  unknown computed-name"}},
		{"logical assignment", map[string]string{"b.js": "e.className ||= k"},
			[]string{"a.css declares idle unknown computed-name", linked, "a.html uses gone unmatched", "b.js uses  unknown computed-name"}},
		{"remote script", map[string]string{"b.html": `<script src="https://example.com/x.js"></script>`},
			[]string{"a.css declares idle unknown external-script", linked, "a.html uses gone unmatched"}},
		{"bare import", map[string]string{"b.html": `<script type=module>import x from "lib"</script>`},
			[]string{"a.css declares idle unknown external-script", linked, "a.html uses gone unmatched"}},
		{"component", map[string]string{"b.tsx": ""},
			[]string{"a.css declares idle unknown unread-style-source", linked, "a.html uses gone unknown unread-style-source"}},
		{"templ", map[string]string{"b.templ": ""},
			[]string{"a.css declares idle unknown unread-style-source", linked, "a.html uses gone unknown unread-style-source"}},
		{"go template", map[string]string{"b.tmpl": ""},
			[]string{"a.css declares idle unknown unread-style-source", linked, "a.html uses gone unknown unread-style-source"}},
		{"remote sheet", map[string]string{"b.html": `<link rel=stylesheet href="//example.com/x.css">`},
			[]string{"a.css declares idle unmatched", linked, "a.html uses gone unknown outside-sheet"}},
	} {
		tree := maps.Clone(base)
		maps.Copy(tree, c.extra)
		slices.Sort(c.want)
		if got := classRows(tree); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	want = []string{"a.css declares idle unknown unreadable", linked, "a.html uses gone unknown unreadable", "b.css uses  unknown unreadable"}
	slices.Sort(want)
	if got := classRows(base, "b.css"); !reflect.DeepEqual(got, want) {
		t.Errorf("unread: %q", got)
	}
	for _, l := range view.Links([]view.FileResult{{Path: "a.css", Src: []byte(".a{}")}}) {
		t.Errorf("opt-in family ran by default: %+v", l)
	}
}
