package view

import (
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// readRows renders "key line to-or-reason status" for the reads of one file.
func readRows(links []Link, from string) []string {
	var rows []string
	for _, l := range links {
		if l.From.Path != from || l.Edge != "reads" {
			continue
		}
		to := l.Reason
		if l.To != nil {
			to = l.To.Path
		}
		rows = append(rows, strings.TrimSpace(fmt.Sprintf("%s %d %s %s", l.From.Key, l.Line, l.Status, to)))
	}
	slices.Sort(rows)
	return rows
}

func treeFiles(t *testing.T, tree fstest.MapFS) []FileResult {
	t.Helper()
	var files []FileResult
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(tree, name)
		files = append(files, FileResult{Path: name, Src: src})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestTaskfileReadLinks(t *testing.T) {
	const root = `version: "3"
dotenv: [.env, gone.env, "{{.E}}.env"]
tasks:
  a:
    generates: [out/a]
    sources:
      - src/*.go
      - src/main.go
      - exclude: src/b.go
      - nope.go
      - "{{.DIR}}/*.go"
      - ../*.go
  b:
    dir: sub
    dotenv: [local.env]
    sources: ["*.txt"]
  c:
    dir: "{{.D}}"
    sources: ["*.txt"]
  d:
    sources: [src/*.go, exclude: "{{.X}}"]
  e:
    sources: [node_modules/x.js, "**/*.txt"]
`
	tree := fstest.MapFS{"Taskfile.yml": {Data: []byte(root)}}
	for _, name := range []string{".env", "out/a", "src/main.go", "src/a.go", "src/b.go", "sub/x.txt", "sub/local.env"} {
		tree[name] = &fstest.MapFile{}
	}
	files := treeFiles(t, tree)
	files = append(files, FileResult{Path: "node_modules", Err: lang.SkipFolder},
		// A file no dialect reads is still a source.
		FileResult{Path: "src/logo.go", Err: lang.SkipBinary})
	for i := range files {
		if files[i].Path == "Taskfile.yml" {
			for _, name := range []string{"a", "b", "c", "d", "e"} {
				files[i].Result.Symbols = append(files[i].Result.Symbols, lang.Symbol{Name: name, Key: name, Kind: "TaskfileTask"})
			}
		}
	}
	want := []string{
		"2 linked .env", "2 unknown needs-render", "2 unknown target-not-in-tree",
		"a 10 unmatched", "a 11 unknown needs-render", "a 12 unknown outside-tree",
		"a 7 linked src/a.go", "a 7 linked src/logo.go", "a 8 linked src/main.go",
		"b 15 linked sub/local.env", "b 16 linked sub/x.txt",
		"c 19 unknown needs-render",
		"d 21 candidate src/a.go", "d 21 candidate src/b.go", "d 21 candidate src/logo.go", "d 21 candidate src/main.go", "d 21 unknown needs-render",
		"e 23 linked sub/x.txt", "e 23 unknown skipped-folder", "e 23 unknown skipped-folder",
	}
	slices.Sort(want)
	if got := readRows(TreeLinks(files), "Taskfile.yml"); !slices.Equal(got, slices.Compact(want)) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestTaskfileSourceLinksCapOneEntry(t *testing.T) {
	tree := fstest.MapFS{"Taskfile.yml": {Data: []byte("version: '3'\ntasks:\n  a: {sources: ['f/*']}\n")}}
	for i := range maxSourceMatches + 1 {
		tree[fmt.Sprintf("f/%d", i)] = &fstest.MapFile{}
	}
	got := readRows(Links(treeFiles(t, tree)), "Taskfile.yml")
	if !slices.Equal(got, []string{"3 unknown too-many-matches"}) {
		t.Errorf("got %q", got)
	}
}

// testdata/links-taskfile/task.stale records, for each task, the files whose
// change made go-task 3.54.0 report it stale. The links name the same set.
func TestTaskfileSourceLinksAgreeWithGoTask(t *testing.T) {
	read := func(name string) string {
		raw, err := os.ReadFile("testdata/links-taskfile/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	tree := fstest.MapFS{}
	for _, name := range strings.Fields(read("files.txt")) {
		tree[name] = &fstest.MapFile{}
	}
	tree["Taskfile.yml"] = &fstest.MapFile{Data: []byte(read("Taskfile.yml"))}
	files := treeFiles(t, tree)
	var tasks []string
	got := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(read("task.stale")), "\n") {
		task, _, _ := strings.Cut(line, ":")
		tasks = append(tasks, task)
	}
	for i := range files {
		if files[i].Path == "Taskfile.yml" {
			for _, name := range tasks {
				files[i].Result.Symbols = append(files[i].Result.Symbols, lang.Symbol{Name: name, Key: name, Kind: "TaskfileTask"})
			}
		}
	}
	for _, l := range Links(files) {
		if l.Status == "linked" {
			got[l.From.Key] = append(got[l.From.Key], l.To.Path)
		} else if l.Status != "unmatched" {
			t.Errorf("unexpected row %+v", l)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(read("task.stale")), "\n") {
		task, list, _ := strings.Cut(line, ":")
		have := got[task]
		slices.Sort(have)
		if want := strings.Fields(list); !slices.Equal(have, want) {
			t.Errorf("%s: links %q, go-task %q", task, have, want)
		}
	}
}

// A literal that names a file is not unmatched when an exclude drops the file.
func TestTaskfileExcludedLiteralIsNotUnmatched(t *testing.T) {
	links := Links([]FileResult{
		srcFile("Taskfile.yml", "version: '3'\ntasks:\n  a: {sources: [src/main.go, exclude: 'src/*', gone.go]}\n"),
		{Path: "src/main.go"},
	})
	if got := readRows(links, "Taskfile.yml"); !slices.Equal(got, []string{"3 unmatched"}) || len(links) != 1 {
		t.Errorf("got %q, %d links", got, len(links))
	}
	links = Links([]FileResult{
		srcFile("Taskfile.yml", "version: '3'\ntasks:\n  a: {sources: [src/main.go, exclude: 'src/*']}\n"),
		{Path: "src/main.go"},
	})
	if got := readRows(links, "Taskfile.yml"); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

// The reader states a mapped include on its name line.
func TestTaskfileReadLinksFromTheIncludeDir(t *testing.T) {
	root := srcFile("Taskfile.yml", "version: '3'\nincludes:\n  w:\n    taskfile: t\n    dir: w\n")
	root.Result.References = []lang.Reference{{Edge: "includes", Raw: "t", To: "t", Strategy: "repo-path", Line: 3}}
	links := Links([]FileResult{root, srcFile("t/Taskfile.yml", "version: '3'\ntasks:\n  x: {sources: [a.txt]}\n"), {Path: "w/a.txt"}})
	if got := readRows(links, "t/Taskfile.yml"); !slices.Equal(got, []string{"3 linked w/a.txt"}) {
		t.Errorf("got %q", got)
	}
}
