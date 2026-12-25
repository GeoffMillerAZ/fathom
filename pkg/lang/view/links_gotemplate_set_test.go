package view_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// A program reports each value it loads with "//dump v" after the load. The
// test compiles that line into a list of the files v holds, which it knows by
// a define it adds to each. Each template body is the path of its
// file, and each execute prints the body it reached, then "|" and its error.
// A load whose error is printed is "load(err)".
type goTemplateProgram struct {
	name  string
	files map[string]string // templates by path, their body is filled in
	go_   map[string]string // Go files, without package and imports
	cwd   string
}

func goTemplateProgramSource(body string) string {
	var imports []string
	for name, spec := range map[string]string{"template.": `"text/template"`, "html.": `html "html/template"`, "os.": `"os"`,
		"fmt.": `"fmt"`, "embed.": `"embed"`, "fs.": `"io/fs"`} {
		if strings.Contains(body, name) || name == "fmt." && strings.Contains(body, "//dump ") {
			imports = append(imports, spec)
		} else if name == "embed." && strings.Contains(body, "//go:embed") {
			imports = append(imports, `_ "embed"`)
		}
	}
	slices.Sort(imports)
	return "package main\n\nimport (\n" + strings.Join(imports, "\n") + "\n)\n\n" + body
}

const (
	goRun   = "func run(err error) { fmt.Printf(\"|%v\\n\", err) }\n"
	goLoad  = "func load(err error) { fmt.Printf(\"load %v\\n\", err != nil) }\n"
	goFuncs = goRun + goLoad
)

func goTemplatePrograms() []goTemplateProgram {
	x := func(define string) string { return "{{define \"" + define + "\"}}@{{end}}" }
	main := func(decls, body string) map[string]string {
		return map[string]string{"main.go": decls + "\nfunc main() {\n" + body + "\n}\n" + goFuncs}
	}
	embed := func(pattern string) string { return "//go:embed " + pattern + "\nvar files embed.FS\n" }
	return []goTemplateProgram{
		{name: "embed glob", files: map[string]string{"t/a.tmpl": "@", "t/b.tmpl": x("x"), "t/c.txt.tmpl": "@"},
			go_: main(embed("t/*.tmpl"), `t := template.Must(template.ParseFS(files, "t/*.tmpl"))
//dump t
run(t.ExecuteTemplate(os.Stdout, "a.tmpl", nil))
run(t.ExecuteTemplate(os.Stdout, "x", nil))`)},
		{name: "embed directory", files: map[string]string{"t/a.tmpl": "@", "t/_h.tmpl": "@", "t/.d.tmpl": "@", "t/sub/s.tmpl": "@"},
			go_: main(embed("t"), `t := template.Must(template.ParseFS(files, "t/*.tmpl", "t/sub/*"))
//dump t
run(t.ExecuteTemplate(os.Stdout, "s.tmpl", nil))`)},
		{name: "embed hidden left out, wrong name", files: map[string]string{"t/a.tmpl": "@", "t/_h.tmpl": "@"},
			go_: main(embed("t"), `t := template.Must(template.ParseFS(files, "t/*"))
//dump t
run(t.ExecuteTemplate(os.Stdout, "a.tmpl", nil))
run(t.ExecuteTemplate(os.Stdout, "_h.tmpl", nil))`)},
		{name: "embed all", files: map[string]string{"t/a.tmpl": "@", "t/_h.tmpl": "@"},
			go_: main(embed("all:t"), `t := template.Must(template.ParseFS(files, "t/*"))
//dump t
run(t.ExecuteTemplate(os.Stdout, "_h.tmpl", nil))`)},
		{name: "fs sub, later define wins", files: map[string]string{"w/t/a.tmpl": x("x"), "w/t/b.tmpl": x("x") + "{{define \"y\"}}{{template \"x\"}}{{end}}"},
			go_: main(embed("w"), `sub, err := fs.Sub(files, "w/t")
load(err)
t := template.Must(template.ParseFS(sub, "a.tmpl", "b.tmpl"))
//dump t
run(t.ExecuteTemplate(os.Stdout, "x", nil))`)},
		{name: "empty define keeps the body", files: map[string]string{"t/a.tmpl": x("x"), "t/b.tmpl": "{{define \"x\"}}  {{end}}"},
			go_: main(embed("t"), `t := template.Must(template.ParseFS(files, "t/a.tmpl", "t/b.tmpl"))
//dump t
run(t.ExecuteTemplate(os.Stdout, "x", nil))`)},
		{name: "package var", files: map[string]string{"t/a.tmpl": "@", "t/b.tmpl": x("row")},
			go_: map[string]string{
				"main.go": "//go:embed t\nvar files embed.FS\n\nvar pages = template.Must(template.ParseFS(files, \"t/*.tmpl\"))\n\nfunc main() {\n//dump pages\nshow()\n}\n" + goFuncs,
				"show.go": "func show() {\nrun(pages.ExecuteTemplate(os.Stdout, \"row\", nil))\nrun(pages.ExecuteTemplate(os.Stdout, \"a.tmpl\", nil))\n}\n"}},
		{name: "html template, wrong name", files: map[string]string{"t/page.html": "@"},
			go_: main(embed("t/*.html"), `t := html.Must(html.ParseFS(files, "t/*.html"))
//dump t
run(t.ExecuteTemplate(os.Stdout, "page.htm", nil))`)},
		{name: "new then parse fs, wrong root", files: map[string]string{"t/a.tmpl": x("x")},
			go_: main(embed("t"), `t := template.Must(template.New("root").Option("missingkey=error").ParseFS(files, "t/*.tmpl"))
//dump t
run(t.ExecuteTemplate(os.Stdout, "x", nil))
run(t.ExecuteTemplate(os.Stdout, "root", nil))`)},
		{name: "added parse, wrong name", files: map[string]string{"t/a.tmpl": "@"},
			go_: main(embed("t"), `t := template.New("n")
t = template.Must(t.ParseFS(files, "t/a.tmpl"))
//dump t
template.Must(t.Parse("{{define \"z\"}}main.go{{end}}"))
run(t.ExecuteTemplate(os.Stdout, "z", nil))
run(t.ExecuteTemplate(os.Stdout, "zz", nil))`)},
		{name: "parse files at root", files: map[string]string{"t/a.tmpl": "@", "t/b.tmpl": x("x")},
			go_: main("", `t := template.Must(template.ParseFiles("t/a.tmpl", "t/b.tmpl"))
//dump t
run(t.ExecuteTemplate(os.Stdout, "a.tmpl", nil))
run(t.ExecuteTemplate(os.Stdout, "x", nil))`)},
		{name: "parse glob from the root", files: map[string]string{"web/a.tmpl": "@", "web/b.tmpl": "@"},
			go_: map[string]string{"app/main.go": "func main() {\nt, err := template.ParseGlob(\"web/*.tmpl\")\nload(err)\n//dump t\nrun(t.ExecuteTemplate(os.Stdout, \"b.tmpl\", nil))\n}\n" + goFuncs}},
		{name: "parse glob beside the package", cwd: "app", files: map[string]string{"app/web/a.tmpl": "@"},
			go_: map[string]string{"app/main.go": "func main() {\nt := template.Must(template.ParseGlob(\"web/*.tmpl\"))\n//dump t\nrun(t.ExecuteTemplate(os.Stdout, \"a.tmpl\", nil))\n}\n" + goFuncs}},
		{name: "dir fs, wrong name", files: map[string]string{"web/a.tmpl": x("x")},
			go_: main("", `t := template.Must(template.ParseFS(os.DirFS("web"), "*.tmpl"))
//dump t
run(t.ExecuteTemplate(os.Stdout, "x", nil))
run(t.ExecuteTemplate(os.Stdout, "y", nil))`)},
		{name: "pattern matches nothing", files: map[string]string{"t/a.tmpl": "@"},
			go_: main(embed("t"), `_, err := template.ParseFS(files, "t/*.gohtml")
load(err)`)},
		{name: "literal path not in the fs", files: map[string]string{"t/a.tmpl": "@"},
			go_: main(embed("t"), `_, err := template.ParseFS(files, "t/b.tmpl")
load(err)`)},
		{name: "inline and local", files: map[string]string{"t/a.tmpl": x("x"), "u/b.tmpl": x("y")},
			go_: main("//go:embed t u\nvar files embed.FS\n", `run(template.Must(template.ParseFS(files, "t/*")).ExecuteTemplate(os.Stdout, "x", nil))
//dump template.Must(template.ParseFS(files, "t/*"))
u := template.Must(template.ParseFS(files, "u/*"))
//dump u
run(u.ExecuteTemplate(os.Stdout, "y", nil))
run(u.ExecuteTemplate(os.Stdout, "x", nil))`)},
		{name: "discarded result", files: map[string]string{"t/a.tmpl": "@"},
			go_: main(embed("t"), `t := template.New("n")
_, err := t.ParseFS(files, "t/*")
load(err)
//dump t
_, err = t.Parse("{{define \"z\"}}main.go{{end}}")
load(err)
run(t.ExecuteTemplate(os.Stdout, "a.tmpl", nil))
run(t.ExecuteTemplate(os.Stdout, "z", nil))`)},
		{name: "new in a chain", files: map[string]string{},
			go_: main("", `t := template.New("base")
template.Must(t.New("a").Parse("main.go"))
template.Must(t.Parse("main.go"))
run(t.ExecuteTemplate(os.Stdout, "base", nil))
run(t.ExecuteTemplate(os.Stdout, "a", nil))`)},
		{name: "parse after a load names the first file", files: map[string]string{"t/a.tmpl": "@"},
			go_: main(embed("t"), `t := template.Must(template.ParseFS(files, "t/a.tmpl"))
//dump t
template.Must(t.New("b").Parse("main.go"))
template.Must(t.Parse("main.go"))
run(t.ExecuteTemplate(os.Stdout, "a.tmpl", nil))`)},
	}
}

// files is the program's tree. A "@" in a template is its own path.
func (p goTemplateProgram) tree() map[string]string {
	out := map[string]string{}
	for name, src := range p.files {
		out[name] = strings.ReplaceAll(src, "@", name) + "{{define \"file:" + name + "\"}}{{end}}"
	}
	for name, body := range p.go_ {
		out[name] = goTemplateProgramSource(body)
	}
	return out
}

func goTemplateLinksOf(t *testing.T, reader *lang.Reader, tree map[string]string) []view.Link {
	t.Helper()
	var files []view.FileResult
	for name, src := range tree {
		result, err := reader.Extract(context.Background(), lang.File{Path: name, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		file := view.FileResult{Path: name, Result: result}
		if view.NeedsSource(name) {
			file.Src = []byte(src)
		}
		files = append(files, file)
	}
	return slices.DeleteFunc(view.Links(files), func(l view.Link) bool { return l.Family != "go-template" })
}

func goTemplateRun(t *testing.T, p goTemplateProgram) []string {
	t.Helper()
	dir := t.TempDir()
	tree := p.tree()
	tree["go.mod"] = "module p\n\ngo 1.22\n"
	for name, src := range tree {
		lines := strings.Split(src, "\n")
		for i, line := range lines {
			if v, ok := strings.CutPrefix(line, "//dump "); ok {
				lines[i] = fmt.Sprintf("for _, x := range %s.Templates() { if n := x.Name(); len(n) > 5 && n[:5] == \"file:\" { fmt.Println(\"file\", %d, n[5:], %q) } }", v, i+1, name)
				if !strings.Contains(src, "\"fmt\"") {
					t.Fatalf("%s: %s needs fmt", p.name, name)
				}
			}
		}
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pkg := "."
	for name := range p.go_ {
		pkg = "./" + path.Dir(name)
	}
	bin := filepath.Join(t.TempDir(), "p")
	build := exec.Command("go", "build", "-o", bin, pkg)
	build.Dir = dir
	build.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%s: build: %v\n%s", p.name, err, out)
	}
	run := exec.Command(bin)
	run.Dir = filepath.Join(dir, p.cwd)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: run: %v\n%s", p.name, err, out)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

func TestGoTemplateSetLinks(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	programs := goTemplatePrograms()
	wrong, executes := 0, 0
	for _, p := range programs {
		tree := p.tree()
		links := goTemplateLinksOf(t, reader, tree)
		var ran []string
		// dumped holds the files Go found at each dump, by "path:line".
		dumped := map[string][]string{}
		for name, src := range tree {
			for i, line := range strings.Split(src, "\n") {
				if strings.HasPrefix(line, "//dump ") {
					dumped[fmt.Sprintf("%s:%d", name, i+1)] = nil
				}
			}
		}
		failedLoad, loadErrors := false, 0
		for _, line := range goTemplateRun(t, p) {
			switch {
			case strings.HasPrefix(line, "file "):
				fields := strings.Fields(line)
				at := strings.Trim(fields[3], "\"") + ":" + fields[1]
				dumped[at] = append(dumped[at], fields[2])
			case strings.HasPrefix(line, "load "):
				if line == "load true" {
					failedLoad = true
					loadErrors++
				}
			default:
				ran = append(ran, line)
			}
		}
		var loads, got []view.Link
		missingLoads := 0
		for _, l := range links {
			switch {
			case l.Status == "unknown":
				t.Errorf("%s: unknown %+v", p.name, l)
			case l.Edge == "loads" && l.Status == "linked":
				loads = append(loads, l)
			case l.Edge == "loads":
				missingLoads++
			case l.Edge == "executes":
				got = append(got, l)
			}
		}
		if failedLoad != (missingLoads > 0) || missingLoads != loadErrors {
			t.Errorf("%s: %d missing loads, %d load errors", p.name, missingLoads, loadErrors)
		}
		goTemplateLoadsAgree(t, p.name, loads, dumped)
		// Executes are in source order, one file of them per program.
		slices.SortStableFunc(got, func(a, b view.Link) int { return a.Line - b.Line })
		if len(got) != len(ran) {
			t.Fatalf("%s: %d executes, %d ran: %q %+v", p.name, len(got), len(ran), ran, got)
		}
		for i, l := range got {
			body, message, _ := strings.Cut(ran[i], "|")
			executes++
			switch {
			case message == "<nil>":
				if l.Status != "linked" || l.To.Path != body && l.To.Path != path.Join(path.Dir(l.From.Path), body) {
					t.Errorf("%s: execute %d reached %q, link %+v %+v", p.name, i, body, l, l.To)
				}
			case strings.Contains(message, "no template") || strings.Contains(message, "no such template") || strings.Contains(message, "incomplete"), strings.Contains(message, "is undefined"):
				wrong++
				if l.Status != "missing" || !strings.Contains(message, `"`+l.Target.Key+`"`) {
					t.Errorf("%s: execute %d failed %q, link %+v", p.name, i, message, l)
				}
			default:
				t.Errorf("%s: execute %d: %s", p.name, i, ran[i])
			}
		}
	}
	if len(programs) < 15 || wrong < 5 || executes < 20 {
		t.Fatalf("seeds: %d programs, %d wrong names, %d executes", len(programs), wrong, executes)
	}
	goTemplateSetUnread(t, reader)
}

// goTemplateLoadsAgree compares each linked load with what Go loaded. A load
// belongs to the first dump below it in its file.
func goTemplateLoadsAgree(t *testing.T, program string, loads []view.Link, dumped map[string][]string) {
	t.Helper()
	linked := map[string][]string{}
	for _, l := range loads {
		at, below := "", 0
		for dump := range dumped {
			file, number, _ := strings.Cut(dump, ":")
			line, err := strconv.Atoi(number)
			if err != nil {
				t.Fatal(err)
			}
			if file == l.From.Path && line > l.Line && (at == "" || line < below) {
				at, below = dump, line
			}
		}
		if at == "" {
			t.Errorf("%s: no dump for %+v %+v", program, l, l.To)
			continue
		}
		linked[at] = append(linked[at], l.To.Path)
	}
	for dump, files := range dumped {
		want, got := slices.Sorted(slices.Values(files)), slices.Sorted(slices.Values(linked[dump]))
		if !slices.Equal(got, want) {
			t.Errorf("%s: %s: linked %q, Go loaded %q", program, dump, got, want)
		}
	}
}

// goTemplateSetUnread pins what is not run: every value the source does not
// give, and the calls that a loaded set resolves.
func goTemplateSetUnread(t *testing.T, reader *lang.Reader) {
	t.Helper()
	const head = "//go:embed t\nvar files embed.FS\n\n"
	const load = "t := template.Must(template.ParseFS(files, \"t/*\"))\n"
	const exe = "t.ExecuteTemplate(os.Stdout, \"gone\", nil)\n"
	for _, c := range []struct {
		name, body string
		want       []string
	}{
		{"parameter", "func f(t *template.Template) {\n" + exe + "}", []string{"executes unknown receiver-not-traced"}},
		{"field", "type s struct{ t *template.Template }\nfunc f(v s) {\nv.t.ExecuteTemplate(os.Stdout, \"a\", nil)\n}", []string{"executes unknown receiver-not-traced"}},
		{"map", "func f(m map[string]*template.Template) {\nm[\"a\"].ExecuteTemplate(os.Stdout, \"a\", nil)\n}", []string{"executes unknown receiver-not-traced"}},
		{"escapes", head + "func f() {\n" + load + "register(t)\n" + exe + "}", []string{"executes unknown receiver-not-traced", "loads linked "}},
		{"exported", head + "func f() {\n" + load + "t.Lookup(\"a\").Parse(x)\n" + exe + "}", []string{"executes unknown receiver-not-traced", "loads linked "}},
		{"conditional add", head + "func f(b bool) {\n" + load + "if b {\nt.Parse(\"{{define `gone`}}{{end}}\")\n}\n" + exe + "}", []string{"executes candidate ", "loads linked "}},
		{"added in an if statement", head + "func f() {\n" + load + "if _, err := t.Parse(\"{{define `x`}}{{end}}\"); err != nil {\n}\n" + exe + "}", []string{"executes unknown receiver-not-traced", "loads linked "}},
		{"computed name", head + "func f(n string) {\n" + load + "t.ExecuteTemplate(os.Stdout, n, nil)\n}", []string{"executes unknown computed-name", "loads linked "}},
		{"computed pattern", head + "func f(n string) {\nt := template.Must(template.ParseFS(files, n))\n" + exe + "}", []string{"executes unknown computed-pattern", "loads unknown computed-pattern"}},
		{"computed file system", "func f(d fs.FS) {\nt := template.Must(template.ParseFS(d, \"*\"))\n" + exe + "}", []string{"executes unknown computed-file-system", "loads unknown computed-file-system"}},
		{"two folders", "func f() {\ntemplate.ParseFiles(\"t/a.tmpl\")\n}", []string{"loads unknown working-directory-not-known"}},
		{"no folder", "func f() {\ntemplate.ParseGlob(\"none/*\")\n}", []string{"loads unknown working-directory-not-known"}},
	} {
		tree := map[string]string{"app/p.go": goTemplateProgramSource(c.body), "t/a.tmpl": "a", "app/t/a.tmpl": "a"}
		var got []string
		for _, l := range goTemplateLinksOf(t, reader, tree) {
			s := l.Edge + " " + l.Status + " " + l.Reason
			got = append(got, s)
		}
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
	for _, broken := range []string{"package main\nfunc {", ""} {
		tree := map[string]string{"p.go": goTemplateProgramSource(head + "func f() {\n" + load + exe + "}"), "t/a.tmpl": "a", "q.go": broken}
		var got []string
		for _, l := range goTemplateLinksOf(t, reader, tree) {
			got = append(got, l.Edge+" "+l.Status+" "+l.Reason)
		}
		slices.Sort(got)
		if want := []string{"executes unknown template-set-not-read", "loads linked "}; !slices.Equal(got, want) {
			t.Errorf("unread Go file %q: got %q want %q", broken, got, want)
		}
	}
	tree := map[string]string{
		"p.go":     goTemplateProgramSource(head + "func f() {\n" + load + "}"),
		"t/a.tmpl": "{{template \"x\"}}", "t/b.tmpl": "{{define \"x\"}}{{end}}", "u/c.tmpl": "{{define \"x\"}}{{end}}",
	}
	got := map[string]string{}
	for _, l := range goTemplateLinksOf(t, reader, tree) {
		if l.Edge == "calls" {
			got[l.To.Path] = l.Status + " " + l.Strategy
		}
	}
	want := map[string]string{"t/b.tmpl": "linked template-set", "u/c.tmpl": "candidate template-name"}
	if !maps.Equal(got, want) {
		t.Error(fmt.Sprintf("upgrade: got %v want %v", got, want))
	}
}
