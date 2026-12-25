package view_test

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"text/template"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// Each want is "file:line name status [target path]...". A target in the same
// directory is written by its path.
func TestGoTemplateLinks(t *testing.T) {
	const call = `{{template "x"}}`
	const goHead = "package p\nimport (\n\"net/url\"\n\"text/template\"\n)\nfunc f(t *template.Template, s string) {\n"
	cases := []struct {
		name  string
		files map[string]string
		errs  map[string]string
		want  []string
		// dialects replaces what the reader says a file is.
		dialects map[string]string
	}{
		{name: "same file", files: map[string]string{
			"a.tmpl": "{{define \"x\"}}a{{end}}\n{{template \"x\"}}\n{{block \"y\" .}}b{{end}}\n{{if .A}}{{template \"x\"}}\n{{else}}{{template \"y\"}}{{end}}\n{{range .}}{{template \"x\"}}\n{{else}}{{template \"y\"}}{{end}}\n{{define \"r\"}}{{template \"r\"}}\n{{template \"x\"}}\n{{template \"y\"}}{{end}}\n",
			"b.tmpl": "{{define \"x\"}}other{{end}}",
		}, want: []string{"a.tmpl:2 x linked a.tmpl", "a.tmpl:3 y linked a.tmpl", "a.tmpl:4 x linked a.tmpl", "a.tmpl:5 y linked a.tmpl",
			"a.tmpl:6 x linked a.tmpl", "a.tmpl:7 y linked a.tmpl", "a.tmpl:8 r linked a.tmpl", "a.tmpl:9 x linked a.tmpl", "a.tmpl:10 y linked a.tmpl"}},
		{name: "other files", files: map[string]string{
			"a.gohtml": "{{template \"x\"}}\n{{range .}}{{template \"row.html\" .}}{{end}}\n{{with .}}{{template \"z\"}}{{end}}\n",
			"b.gotmpl": "{{define \"x\"}}{{template \"z\"}}{{end}}",
			"c.tmpl":   "{{define \"x\"}}{{end}}\n{{define \"z\"}}{{template \"x\"}}{{template \"b.gotmpl\"}}{{end}}",
			"row.html": "<tr></tr>",
		}, want: []string{"a.gohtml:1 x candidate b.gotmpl c.tmpl", "a.gohtml:2 row.html candidate row.html", "a.gohtml:3 z candidate c.tmpl",
			"b.gotmpl:1 z candidate c.tmpl", "c.tmpl:2 b.gotmpl candidate b.gotmpl", "c.tmpl:2 x linked c.tmpl"}},
		{name: "missing", files: map[string]string{
			"a.tmpl": "{{template \"m1\"}}\n{{template \"m2\" .}}\n{{if .}}{{template \"m3\"}}{{end}}\n{{define \"d\"}}{{template \"m4\"}}{{end}}\n",
			"b.tmpl": "{{template \"m5\"}}{{template \"m6\"}}\n{{template \"m7.html\"}}\n{{template \"X\"}}\n{{template \"d\"}}",
			"x.tmpl": "{{define \"x\"}}{{end}}",
		}, want: []string{"a.tmpl:1 m1 missing", "a.tmpl:2 m2 missing", "a.tmpl:3 m3 missing", "a.tmpl:4 m4 missing",
			"b.tmpl:1 m5 missing", "b.tmpl:1 m6 missing", "b.tmpl:2 m7.html missing", "b.tmpl:3 X missing", "b.tmpl:4 d candidate a.tmpl"}},
		{name: "go literals", files: map[string]string{
			"a.tmpl": "{{template \"x\"}}\n{{template \"n\"}}\n{{template \"gone\"}}",
			"p.go":   goHead + "t.Parse(`{{define \"x\"}}{{end}}`)\nt.New(\"n\").Parse(\"text\")\nurl.Parse(s)\n}",
		}, want: []string{"a.tmpl:1 x candidate p.go", "a.tmpl:2 n candidate p.go", "a.tmpl:3 gone missing"}},
		{name: "go without templates", files: map[string]string{
			"a.tmpl": call, "p.go": "package p\nfunc f(d D, s string) { d.Parse(s); d.New(s) }",
		}, want: []string{"a.tmpl:1 x missing"}},
		{name: "built parse", files: map[string]string{"a.tmpl": call, "p.go": goHead + "t.Parse(s)\n}"},
			want: []string{"a.tmpl:1 x unknown"}},
		{name: "built name", files: map[string]string{"a.tmpl": call, "p.go": goHead + "template.New(s)\n}"},
			want: []string{"a.tmpl:1 x unknown"}},
		{name: "parse tree", files: map[string]string{"a.tmpl": call, "p.go": "package p\nfunc f(t T) { t.AddParseTree(n, tr) }"},
			want: []string{"a.tmpl:1 x unknown"}},
		{name: "other delimiters", files: map[string]string{"a.tmpl": call, "p.go": goHead + "t.Delims(\"[[\", \"]]\")\n}"},
			want: []string{"a.tmpl:1 x unknown"}},
		{name: "parse in another file", files: map[string]string{"a.tmpl": call,
			"base.go": goHead + "}", "p.go": "package p\nfunc f(s string) { base.Parse(s) }"}, want: []string{"a.tmpl:1 x unknown"}},
		{name: "name in another file", files: map[string]string{"a.tmpl": call,
			"base.go": goHead + "}", "p.go": "package p\nfunc f(s string) { base.New(s) }"}, want: []string{"a.tmpl:1 x unknown"}},
		{name: "another dialect", files: map[string]string{"a.tmpl": call, "b.html": `{{define "x"}}{{end}}`},
			dialects: map[string]string{"b.html": "html"}, want: []string{"a.tmpl:1 x candidate b.html"}},
		{name: "another dialect unparsed", files: map[string]string{"a.tmpl": call, "b.html": "{{#each a}}{{/each}}"},
			dialects: map[string]string{"b.html": "handlebars"}, want: []string{"a.tmpl:1 x unknown"}},
		{name: "skipped folder", files: map[string]string{"a.tmpl": call}, errs: map[string]string{"vendor": "skipped-folder"},
			want: []string{"a.tmpl:1 x unknown"}},
		{name: "bad go", files: map[string]string{"a.tmpl": call, "p.go": "package"}, want: []string{"a.tmpl:1 x unknown"}},
		{name: "bad template", files: map[string]string{"a.tmpl": call, "b.tmpl": "{{define \"x\"}}"},
			want: []string{"a.tmpl:1 x unknown"}},
		{name: "unread template", files: map[string]string{"a.tmpl": call + "\n" + `{{template "y"}}{{define "y"}}{{end}}`},
			errs: map[string]string{"b.tmpl": "file-byte-limit"}, want: []string{"a.tmpl:1 x unknown", "a.tmpl:2 y linked a.tmpl"}},
		{name: "unread go", files: map[string]string{"a.tmpl": call}, errs: map[string]string{"p.go": "byte-limit"},
			want: []string{"a.tmpl:1 x unknown"}},
		{name: "unread directory", files: map[string]string{"a.tmpl": call}, errs: map[string]string{"sub": "unreadable"},
			want: []string{"a.tmpl:1 x unknown"}},
		{name: "tpl file", files: map[string]string{"a.tmpl": call, "b.tpl": "x"}, want: []string{"a.tmpl:1 x unknown"}},
		{name: "unrelated skips", files: map[string]string{"a.tmpl": call, "notes.xyz": "x"},
			errs: map[string]string{"big.bin": "file-byte-limit", ".git": "vcs-metadata"}, want: []string{"a.tmpl:1 x missing"}},
	}
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	calls, missing, looked := 0, 0, 0
	for _, tc := range cases {
		var files []view.FileResult
		dir, parsedFiles, oneDir := t.TempDir(), []string{}, len(tc.errs) == 0 && tc.dialects == nil
		for name, src := range tc.files {
			result, err := reader.Extract(context.Background(), lang.File{Path: name, Src: []byte(src)})
			if err != nil {
				t.Fatal(err)
			}
			if dialect, ok := tc.dialects[name]; ok {
				result.Dialect = dialect
			}
			file := view.FileResult{Path: name, Result: result}
			if view.NeedsSource(name) {
				file.Src = []byte(src)
			}
			files = append(files, file)
			switch path.Ext(name) {
			case ".tmpl", ".gotmpl", ".gohtml", ".html":
				full := filepath.Join(dir, name)
				if err := os.WriteFile(full, []byte(src), 0o600); err != nil {
					t.Fatal(err)
				}
				parsedFiles = append(parsedFiles, full)
			default:
				oneDir = false
			}
		}
		for name, reason := range tc.errs {
			files = append(files, view.FileResult{Path: name, Err: reason})
		}
		got := map[string]string{}
		var set *template.Template
		if oneDir {
			slices.Sort(parsedFiles)
			// A bad template is a case of its own.
			set, _ = template.ParseFiles(parsedFiles...)
		}
		for _, link := range view.Links(files) {
			if link.Family != "go-template" {
				continue
			}
			name := ""
			switch {
			case link.Target != nil:
				name = link.Target.Key
			default:
				line := strings.Split(tc.files[link.From.Path], "\n")[link.Line-1]
				for _, want := range tc.want {
					fields := strings.Fields(want)
					if fields[0] == link.From.Path+":"+strconv.Itoa(link.Line) && strings.Contains(line, `"`+fields[1]+`"`) &&
						(link.To == nil || slices.Contains(fields[3:], link.To.Path)) {
						name = fields[1]
					}
				}
			}
			id := link.From.Path + ":" + strconv.Itoa(link.Line) + " " + name
			if _, ok := got[id]; !ok {
				got[id] = link.Status
			}
			if link.To != nil {
				got[id] += " " + link.To.Path
			}
			if link.Edge != "calls" || (link.Status == "unknown") != (link.Reason == "template-set-not-read") {
				t.Errorf("%s: %+v", tc.name, link)
			}
			if set != nil {
				looked++
				if (set.Lookup(name) == nil) != (link.Status == "missing") {
					t.Errorf("%s: Lookup disagrees on %s", tc.name, id)
				}
			}
		}
		var have []string
		for id, status := range got {
			have = append(have, id+" "+status)
		}
		slices.Sort(have)
		want := slices.Sorted(slices.Values(tc.want))
		if !slices.Equal(have, want) {
			t.Errorf("%s:\n got %q\nwant %q", tc.name, have, want)
		}
		calls += len(tc.want)
		missing += strings.Count(strings.Join(tc.want, "\n"), " missing")
	}
	if calls < 40 || missing < 8 || looked < 15 {
		t.Fatalf("seeds: %d calls, %d missing, %d lookups", calls, missing, looked)
	}
}
