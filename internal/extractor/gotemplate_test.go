package extractor_test

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"text/template/parse"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/langroute"
)

var goTemplateValid = []string{
	`{{ define "a" }}x{{ end }}`,
	"{{define \"a\"}}\n{{end}}\n{{define \"b\"}}{{template \"a\"}}{{end}}",
	"{{- define \"a\" -}}\n x \n{{- end -}}",
	"\n\n{{ define `raw` }}x{{ end }}",
	`{{ block "content" . }}default{{ end }}`,
	"<div>\n{{ block \"side\" .Side }}\n{{ template \"item\" . }}\n{{ end }}\n</div>",
	`{{ template "header" . }}`,
	"{{ template \"a\" }}\n{{ template \"a\" }}",
	`{{ if .A }}{{ template "x" }}{{ end }}`,
	"{{ if .A }}\n{{ template \"x\" }}\n{{ else }}\n{{ template \"y\" }}\n{{ end }}",
	`{{ if .A }}a{{ else if .B }}{{ template "b" }}{{ end }}`,
	`{{ range .Items }}{{ template "row" . }}{{ else }}{{ template "none" }}{{ end }}`,
	`{{ range $i, $v := .Items }}{{ $i }}{{ end }}`,
	`{{ with .User }}{{ template "user" . }}{{ else }}anon{{ end }}`,
	`{{ define "a" }}{{ range . }}{{ with . }}{{ if . }}{{ template "deep" }}{{ end }}{{ end }}{{ end }}{{ end }}`,
	"{{ define \"page\" }}\n  {{ template \"head\" . }}\n  {{ template \"foot\" . }}\n{{ end }}",
	`{{ printf "%s" .Name | unknownFunc }}{{ define "f" }}{{ nope 1 }}{{ end }}`,
	"{{/* a comment */}}\n{{ define \"c\" }}{{ end }}",
	`{{ .Name }}`,
	`plain text only`,
	`{{ define "dir/name.html" }}x{{ end }}`,
	`{{ define "with space" }}x{{ end }}{{ template "with space" }}`,
	"{{ define \"e\" }}{{ end }}\n{{ define \"e\" }}filled{{ end }}",
	"{{ define \"e\" }}filled{{ end }}\n{{ define \"e\" }}{{ end }}",
	"{{\n  define \"multi\"\n}}\nbody\n{{ end }}",
	`{{ block "outer" . }}{{ block "inner" . }}{{ end }}{{ end }}`,
	`{{ define "a" }}{{ block "nested" . }}n{{ end }}{{ end }}`,
	`{{ range .A }}{{ if .B }}{{ break }}{{ end }}{{ continue }}{{ end }}`,
	`{{ $x := 1 }}{{ $x = 2 }}{{ define "v" }}{{ $y := . }}{{ $y }}{{ end }}`,
	"<script>var a = {{ .JSON }};</script>\n{{ define \"js\" }}{{ end }}",
	"{{ define \"quote\\\"d\" }}x{{ end }}",
	"{{ define \"crlf\" }}\r\n{{ template \"x\" }}\r\n{{ end }}",
}

var goTemplateBroken = []string{
	`{{ define "a" }}`,
	"{{ define \"a\" }}\n{{ if .X }}\n{{ end }}",
	`{{ end }}`,
	"x\n\n{{ end }}",
	`{{ if }}{{ end }}`,
	"{{ define \"a\" }}{{ end }}\n{{ template }}",
	`{{ block "a" }}{{ end }}`,
	`{{ template "a" . `,
	"ok\n{{ .A.}}",
	`{{ else }}`,
	`{{ define a }}{{ end }}`,
	"{{ define \"a\" }}x{{ end }}\n{{ define \"a\" }}y{{ end }}",
	"{{ define \"a\" }}\n{{ define \"b\" }}{{ end }}{{ end }}",
	`{{ range }}{{ end }}`,
	`{{ $undefined }}{{ define "u" }}{{ end }}`,
	`{{ "unterminated }}{{ end }}`,
	`{{ /* open comment }}{{ end }}`,
	"{{ with .A }}\n{{ template \"x\" }}",
	`{{ break }}{{ define "z" }}{{ end }}`,
	"{{ define \"a\" }}\n\n{{ (.A }}{{ end }}",
}

// goTemplateValidSymbols is each valid seed's symbols as name:line, joined by |.
var goTemplateValidSymbols = []string{
	`a:1`,             // 0
	`a:1|b:3`,         // 1
	`a:1`,             // 2
	`raw:3`,           // 3
	`content:1`,       // 4
	`side:2`,          // 5
	``,                // 6
	``,                // 7
	``,                // 8
	``,                // 9
	``,                // 10
	``,                // 11
	``,                // 12
	``,                // 13
	`a:1`,             // 14
	`page:1`,          // 15
	`f:1`,             // 16
	`c:2`,             // 17
	``,                // 18
	``,                // 19
	`dir/name.html:1`, // 20
	`with space:1`,    // 21
	`e:2`,             // 22
	`e:1`,             // 23
	`multi:1`,         // 24
	`inner:1|outer:1`, // 25
	`a:1|nested:1`,    // 26
	``,                // 27
	`v:1`,             // 28
	`js:2`,            // 29
	`quote"d:1`,       // 30
	`crlf:1`,          // 31
}

// goTemplateBrokenSymbols is the same for the broken seeds: what the regexp finds.
var goTemplateBrokenSymbols = []string{
	`a:1`,     // 0
	`a:1`,     // 1
	``,        // 2
	``,        // 3
	``,        // 4
	`a:1`,     // 5
	`a:1`,     // 6
	``,        // 7
	``,        // 8
	``,        // 9
	``,        // 10
	`a:1`,     // 11
	`a:1|b:2`, // 12
	``,        // 13
	`u:1`,     // 14
	``,        // 15
	``,        // 16
	``,        // 17
	`z:1`,     // 18
	`a:1`,     // 19
}

var goTemplateOther = map[string]string{
	"a.tmpl":            "{{#if user}}\n<p>{{user.name}}</p>\n{{/if}}\n",
	"each.html":         "{{#each items}}<li>{{this}}</li>{{else}}none{{/each}}\n",
	"ng.html":           `<div *ngFor="let h of heroes">{{ h.name }}</div>`,
	"ng2.html":          `<p>{{ value | currency:'USD' }}</p>@if (x) { <b></b> }`,
	"vue.html":          `<div id="app" v-if="seen">{{ message }}</div>`,
	"jinja.html":        "{% if user %}{{ user.name }}{% endif %}\n{% block body %}{% endblock %}\n",
	"jinja.tmpl":        "{% for x in xs %}{{ x|e }}{% endfor %}\n",
	"plain.tmpl":        "hello world, define the end of a range.\n",
	"plain.html":        "<html><body><p id=\"x\">text</p></body></html>\n",
	"shell.tmpl":        "export A=${A}\n{{NAME}}\n",
	"web/mustache.tmpl": "{{> partial}}{{! if .x }}\n",
}

// oracle is the parser's reading: the names it defines, the calls of each
// template ("" for the file's own), and the line of its error or 0.
func oracle(t *testing.T, src string) (names []string, calls []string, errLine int) {
	t.Helper()
	trees := map[string]*parse.Tree{}
	tree := parse.New("root")
	tree.Mode = parse.SkipFuncCheck
	if _, err := tree.Parse(src, "", "", trees); err != nil {
		parts := strings.SplitN(err.Error(), ":", 4)
		errLine, err = strconv.Atoi(parts[2])
		if err != nil {
			t.Fatal(err)
		}
		return nil, nil, errLine
	}
	var walk func(from string, n parse.Node)
	walk = func(from string, n parse.Node) {
		var b *parse.BranchNode
		switch x := n.(type) {
		case *parse.TemplateNode:
			calls = append(calls, fmt.Sprintf("%s>%s:%d", from, x.Name, x.Line))
		case *parse.ListNode:
			if x != nil {
				for _, c := range x.Nodes {
					walk(from, c)
				}
			}
		case *parse.IfNode:
			b = &x.BranchNode
		case *parse.RangeNode:
			b = &x.BranchNode
		case *parse.WithNode:
			b = &x.BranchNode
		}
		if b != nil {
			walk(from, b.List)
			walk(from, b.ElseList)
		}
	}
	for name, tr := range trees {
		if name == "root" {
			walk("", tr.Root)
			continue
		}
		names = append(names, name)
		walk(name, tr.Root)
	}
	slices.Sort(names)
	slices.Sort(calls)
	return names, calls, 0
}

func TestGoTemplateDialect(t *testing.T) {
	if len(goTemplateValid) < 30 || len(goTemplateBroken) < 20 || len(goTemplateOther) < 10 {
		t.Fatalf("seeds %d, %d, %d", len(goTemplateValid), len(goTemplateBroken), len(goTemplateOther))
	}
	r, err := langroute.NewRouter()
	if err != nil {
		t.Fatal(err)
	}
	read := func(path, src string) (extractor.Extractor, string, extractor.DocResult) {
		t.Helper()
		e, tk, ok, _ := r.ResolveExtractor(path, []byte(src), nil)
		if !ok {
			return nil, "", extractor.DocResult{}
		}
		var doc extractor.DocResult
		if x, is := e.(*extractor.GoTemplateExtractor); is {
			if doc, err = x.ExtractDoorDoc("s", path, []byte(src)); err != nil {
				t.Fatalf("%s: %v", path, err)
			}
		}
		return e, langroute.DialectOf(e, tk, path, doc.Nodes), doc
	}
	seeds := append(slices.Clone(goTemplateValid), goTemplateBroken...)
	wantSymbols := append(slices.Clone(goTemplateValidSymbols), goTemplateBrokenSymbols...)
	if len(wantSymbols) != len(seeds) {
		t.Fatalf("%d seeds, %d symbol rows", len(seeds), len(wantSymbols))
	}
	for i, src := range seeds {
		broken := i >= len(goTemplateValid)
		names, calls, errLine := oracle(t, src)
		if broken != (errLine != 0) {
			t.Fatalf("seed %d %q: parser line %d", i, src, errLine)
		}
		path := fmt.Sprintf("v/%d.gotmpl", i)
		e, dialect, doc := read(path, src)
		if dialect != "go-template" {
			t.Fatalf("seed %d: dialect %q", i, dialect)
		}
		var symbols []string
		for _, n := range doc.Nodes {
			symbols = append(symbols, fmt.Sprintf("%s:%d", n.Name, n.Line))
		}
		if got := strings.Join(symbols, "|"); got != wantSymbols[i] {
			t.Errorf("seed %d %q: symbols %q, want %q", i, src, got, wantSymbols[i])
		}
		reporting, is := e.(extractor.ReportingExtractor)
		if !is {
			t.Fatalf("seed %d: %T reports no reason", i, e)
		}
		nodes, reason, err := reporting.ExtractReport("s", path, []byte(src))
		if err != nil || reason != doc.Incomplete || len(nodes) != len(doc.Nodes) || (reason != "") != broken {
			t.Errorf("seed %d %q: report %d symbols, reason %q, error %v", i, src, len(nodes), reason, err)
		}
		syntax := extractor.ReadNativeSyntax(e, dialect, path, []byte(src), nil)
		if broken {
			if len(syntax.Positions) != 1 || syntax.Positions[0].Line != errLine || syntax.Positions[0].Column != 0 {
				t.Errorf("seed %d %q: syntax %+v, parser line %d", i, src, syntax.Positions, errLine)
			}
			if doc.Incomplete == "" {
				t.Errorf("seed %d %q: read complete", i, src)
			}
			continue
		}
		if syntax.Positions == nil || len(syntax.Positions) != 0 || doc.Incomplete != "" {
			t.Errorf("seed %d %q: syntax %+v incomplete %q", i, src, syntax.Positions, doc.Incomplete)
		}
		var gotNames, gotCalls []string
		for _, n := range doc.Nodes {
			gotNames = append(gotNames, n.Name)
		}
		for _, c := range doc.Refs {
			gotCalls = append(gotCalls, fmt.Sprintf("%s>%s:%d", c.From, c.To, c.Line))
		}
		for _, c := range doc.CrossFile {
			gotCalls = append(gotCalls, fmt.Sprintf(">%s:%d", c.Target, c.Line))
		}
		slices.Sort(gotNames)
		slices.Sort(gotCalls)
		if !slices.Equal(gotNames, names) || !slices.Equal(gotCalls, calls) {
			t.Errorf("seed %d %q: names %q calls %q, parser %q %q", i, src, gotNames, gotCalls, names, calls)
		}
	}
	// Define lines, against the line each action is written on.
	_, _, doc := read("l.gohtml", "a\n{{ define \"a\" }}\n\nx{{ end }}\n\n{{-\n block \"b\" . }}\n{{ end }}\n")
	var lines []string
	for _, n := range doc.Nodes {
		lines = append(lines, fmt.Sprintf("%s:%d", n.Name, n.Line))
	}
	if want := []string{"a:2", "b:6"}; !slices.Equal(lines, want) {
		t.Errorf("lines %q, want %q", lines, want)
	}

	for path, src := range goTemplateOther {
		if _, dialect, _ := read(path, src); dialect == "go-template" {
			t.Errorf("%s read go-template", path)
		}
	}
	for _, path := range []string{"p.tmpl", "p.html"} {
		if _, dialect, _ := read(path, `{{ define "a" }}{{ end }}`); dialect != "go-template" {
			t.Errorf("%s: dialect %q", path, dialect)
		}
	}
	_, _, page := read("page.html", "<div id=\"main\">\n{{ template \"a\" }}\n</div>\n")
	if !slices.ContainsFunc(page.Nodes, func(n core.SymbolNode) bool { return n.Name == "main" }) {
		t.Errorf("html ids lost: %+v", page.Nodes)
	}

	idx := langroute.BuildSiblingIndex([]core.SourceRef{{Path: "c/Chart.yaml"}, {Path: "c/templates/_x.tpl"}, {Path: "c/templates/a.html"}})
	for _, path := range []string{"c/templates/NOTES.txt", "c/templates/_x.tpl", "c/templates/a.html"} {
		src := []byte(`{{ define "a" }}{{ end }}`)
		e, tk, ok, _ := r.ResolveExtractor(path, src, idx)
		if ok && langroute.DialectOf(e, tk, path, nil) == "go-template" {
			t.Errorf("%s read go-template under a chart", path)
		}
	}
}
