package compose

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func entryLines(files []FileEntries) []string {
	var out []string
	for _, f := range files {
		for _, e := range f.Entries {
			out = append(out, strings.TrimSpace(fmt.Sprintf("%s:%d %s %s", f.Path, e.Line, e.Kind, e.Name)))
		}
		for _, u := range f.Unknown {
			out = append(out, f.Path+" ? "+u)
		}
	}
	return out
}

func TestFindEntryPointsReadsEveryKind(t *testing.T) {
	files := map[string]string{
		"cmd/a/main.go":   "package main\n\nfunc main() {}\n",
		"cmd/a/x_test.go": "package main\n\nfunc main() {}\n",
		"lib/lib.go":      "package lib\n\nfunc main() {}\n",
		"lib/method.go":   "package main\n\ntype T int\n\nfunc (T) main() {}\n",
		"web/web.go": `package web

import "net/http"

var global = http.NewServeMux()

func f(m *http.ServeMux, s server, other router) {
	http.HandleFunc("/a", a)
	local := http.NewServeMux()
	local.Handle("/b", http.HandlerFunc(s.b))
	global.HandleFunc("/c", c)
	m.HandleFunc("/d", nil)
	other.HandleFunc("/e", e)
}
`,
		"web/shadow.go":      "package web\n\nfunc g(http router) {\n\thttp.HandleFunc(\"/a\", a)\n}\n",
		"py/run.py":          "import sys\nif __name__ == \"__main__\":\n    sys.exit()\n",
		"py/quoted.py":       "X = \"\"\"\nif __name__ == \"__main__\":\n\"\"\"\n# if __name__ == '__main__':\n",
		"py/flipped.py":      "if ('__main__' == __name__):\n    pass\n",
		"py/compound.py":     "if __name__ == '__main__' and True:\n    pass\n",
		"pyproject.toml":     "[project]\nname = \"x\"\n[project.scripts]\none = \"m:f\"\n[tool.poetry.scripts]\ntwo = { reference = \"m:g\" }\n",
		"sub/pyproject.toml": "[project]\ndynamic = [\"scripts\"]\n",
		"setup.cfg":          "[options.entry_points]\nconsole_scripts =\n    three = m:f\nother =\n    no = m:f\n",
		"setup.py":           "setup(entry_points={})\n",
	}
	root := t.TempDir()
	var names []string
	for name, src := range files {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	slices.Sort(names)
	got := entryLines(FindEntryPoints(context.Background(), os.DirFS(root), Tree{Inventory: names}, 1<<20))
	want := []string{
		"cmd/a/main.go:3 go-main",
		"py/compound.py ? a __main__ test in a form that is not read",
		"py/flipped.py:1 python-main-guard",
		"py/run.py:2 python-main-guard",
		"pyproject.toml:4 console-script one",
		"pyproject.toml:6 console-script two",
		"setup.cfg:3 console-script three",
		"setup.py ? setup.py declares entry points in code",
		"sub/pyproject.toml ? scripts are declared dynamic",
		"web/shadow.go ? a registration on a receiver whose type was not read",
		"web/web.go:8 go-handler a",
		"web/web.go:10 go-handler s.b",
		"web/web.go:11 go-handler c",
		"web/web.go:12 go-handler nil",
		"web/web.go ? a registration on a receiver whose type was not read",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestFindEntryPointsReadsWorkflowJobs(t *testing.T) {
	const name = ".github/workflows/ci.yml"
	src := "on: push\njobs:\n  build:\n    runs-on: x\n    steps: [{run: e}]\n  ship:\n    needs: build\n    runs-on: x\n    steps: [{run: e}]\n  odd:\n    needs: ghost\n    runs-on: x\n    steps: [{run: e}]\n"
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	result, err := reader.Extract(context.Background(), lang.File{Path: name, Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, path.Dir(name)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	tree := Tree{Inventory: []string{name}, Results: []view.FileResult{{Path: name, Result: result}}}
	got := entryLines(FindEntryPoints(context.Background(), os.DirFS(root), tree, 1<<20))
	if want := []string{name + ":3 workflow-entry-job build"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	tree.Results = nil
	got = entryLines(FindEntryPoints(context.Background(), os.DirFS(root), tree, 1<<20))
	if want := []string{name + " ? workflow not read in full"}; !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// The corpus is this repository: every main package go list reports has a
// Go main, and every unconditional Go main sits in such a package.
func TestFindEntryPointsAgreesWithGoList(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "list", "-e", "-f", `{{if eq .Name "main"}}{{.Dir}}{{end}}`, "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	listed := map[string]bool{}
	for _, dir := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		rel, err := filepath.Rel(root, dir)
		if err != nil {
			t.Fatal(err)
		}
		listed[filepath.ToSlash(rel)] = true
	}
	// go list reads folders git ignores, so the inventory does too.
	paths, _ := Inventory(lang.IncludeIgnored(context.Background()), os.DirFS(root), 200000)
	nested := map[string]bool{}
	for _, p := range paths {
		if path.Base(p) == "go.mod" && p != "go.mod" {
			nested[path.Dir(p)] = true
		}
	}
	outside := func(dir string) bool {
		for d := dir; d != "."; d = path.Dir(d) {
			base := path.Base(d)
			if nested[d] || base == "testdata" || base == "vendor" || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
				return true
			}
		}
		return false
	}
	var goFiles []string
	for _, p := range paths {
		if path.Ext(p) == ".go" && !outside(path.Dir(p)) {
			goFiles = append(goFiles, p)
		}
	}
	found := map[string]bool{}
	var fsys fs.FS = os.DirFS(root)
	for _, f := range FindEntryPoints(context.Background(), fsys, Tree{Inventory: goFiles}, 16<<20) {
		for _, e := range f.Entries {
			if e.Kind != EntryGoMain {
				continue
			}
			dir := path.Dir(f.Path)
			found[dir] = true
			if !e.Conditional && !listed[dir] {
				t.Errorf("%s: a Go main outside the main packages go list reports", f.Path)
			}
		}
	}
	if len(listed) == 0 {
		t.Fatal("go list reported no main package")
	}
	for dir := range listed {
		if !found[dir] {
			t.Errorf("%s: a main package with no Go main", dir)
		}
	}
}
