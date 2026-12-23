package view

import (
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func srcFile(name, src string) FileResult {
	return FileResult{Path: name, Src: []byte(src)}
}

// linkRows renders "line edge to-or-reason strategy" for one source file.
func linkRows(links []Link, from string) []string {
	var rows []string
	for _, l := range links {
		if l.From.Path != from {
			continue
		}
		to := l.Reason
		if l.To != nil {
			to = l.To.Path
		}
		rows = append(rows, fmt.Sprintf("%d %s %s %s", l.Line, l.Edge, to, l.Strategy))
	}
	return rows
}

func TestMakefileLinks(t *testing.T) {
	files := []FileResult{
		srcFile("Makefile", `include common.mk
-include missing.mk $(EXTRA)
sinclude mk/*.mk
# include hidden.mk
define RECIPE
	./hidden.sh
include hidden.mk
endef
all: dep
	@./a.sh
	-bash -eu scripts/b.sh arg
	+python3 c.py > out.log 2>&1
	. ./a.sh && source scripts/b.sh
	echo ./hidden.sh # ./hidden.sh
	# ./hidden.sh
	go test ./...
	./$(NAME).sh
	bash $$SCRIPT
	$(PYTHON) c.py
	cd scripts && ./b.sh
	./a.sh; \
	  ./gone.sh
	$(MAKE) -C sub
	$(MAKE) -f other.mk target
	$(MAKE) -C $(DIR)
	$(MAKE) target
	bash -c './a.sh'
dep: ; sh a.sh
`),
		srcFile("common.mk", "x:\n\t./a.sh\n"),
		srcFile("other.mk", ""),
		srcFile("sub/Makefile", "y:\n\t./run.sh\n\t../a.sh\n"),
		{Path: "sub/run.sh"}, {Path: "a.sh"}, {Path: "scripts/b.sh"}, {Path: "c.py"}, {Path: "hidden.sh"},
	}
	got := linkRows(Links(files), "Makefile")
	want := []string{
		"1 includes common.mk make-dir",
		"2 includes needs-render make-dir",
		"2 includes target-not-in-tree make-dir",
		"3 includes computed-path make-dir",
		"10 runs a.sh make-dir",
		"11 runs scripts/b.sh make-dir",
		"12 runs c.py make-dir",
		"13 runs a.sh make-dir",
		"13 runs scripts/b.sh make-dir",
		"17 runs needs-render make-dir",
		"18 runs computed-path make-dir",
		"19 runs needs-render make-dir",
		"20 runs computed-path make-dir",
		"21 runs a.sh make-dir",
		"21 runs target-not-in-tree make-dir",
		"23 runs sub/Makefile make-dir",
		"24 runs other.mk make-dir",
		"25 runs needs-render make-dir",
		"27 runs computed-path make-dir",
		"28 runs a.sh make-dir",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	if rows := linkRows(Links(files), "common.mk"); !slices.Equal(rows, []string{"2 runs a.sh includer-dir"}) {
		t.Fatalf("fragment: %q", rows)
	}
	if rows := linkRows(Links(files), "sub/Makefile"); !slices.Equal(rows, []string{"2 runs sub/run.sh make-dir", "3 runs a.sh make-dir"}) {
		t.Fatalf("sub: %q", rows)
	}
	all := Links(files)
	slices.Reverse(files)
	if !reflect.DeepEqual(Links(files), all) {
		t.Fatal("order depends on input")
	}
}

func TestMakefileFragmentRunsInIncluderDirAndUnreadIsDisclosed(t *testing.T) {
	files := []FileResult{
		srcFile("Makefile", "include make/x.mk vars.env\n"),
		srcFile("make/x.mk", "x:\n\t./a.sh\n"),
		{Path: "vars.env"},
		{Path: "a.sh"},
		{Path: "bad/Makefile", Err: "unreadable"},
		srcFile("one/Makefile", ".ONESHELL:\nx:\n\tcd ..\n\t./a.sh\n"),
	}
	links := Links(files)
	for from, want := range map[string][]string{
		"make/x.mk":    {"2 runs a.sh includer-dir"},
		"vars.env":     {"0 includes unreadable includer-dir"},
		"bad/Makefile": {"0 includes unreadable make-dir"},
		"one/Makefile": {"4 runs computed-path make-dir"},
	} {
		if got := linkRows(links, from); !slices.Equal(got, want) {
			t.Errorf("%s: got %q want %q", from, got, want)
		}
	}
}

func TestTaskfileLinks(t *testing.T) {
	root := srcFile("Taskfile.yml", `version: "3"
includes:
  ops: ./ops
tasks:
  short: ./a.sh
  list:
    - bash a.sh
    - task: short
    - echo ./hidden.sh
  map:
    dir: scripts
    cmds:
      - ./b.sh
      - cmd: sh b.sh
      - defer: ./b.sh
      - |
        cd ..
        ./b.sh
  one:
    cmd: python3 gone.py
  templ:
    dir: '{{.ROOT_DIR}}'
    cmds: ["./a.sh"]
  templ2:
    cmds:
      - ./{{.NAME}}.sh
      - bash $SCRIPT
      - ./scripts/*.sh
      - |
        cat <<X
        ./a.sh
        X
`)
	root.Result = lang.Result{
		Dialect:    "taskfile",
		Symbols:    []lang.Symbol{{Name: "short", Key: "T.short", Kind: "TaskfileTask"}},
		References: []lang.Reference{{Edge: "includes", Raw: "./ops", To: "ops", Strategy: "repo-path", Line: 3}},
	}
	files := []FileResult{
		root,
		srcFile("ops/Taskfile.yml", "version: '3'\ntasks:\n  x: ./a.sh\n"),
		{Path: "a.sh"}, {Path: "scripts/b.sh"}, {Path: "hidden.sh"},
	}
	links := Links(files)
	want := []string{
		"3 includes ops/Taskfile.yml repo-path",
		"5 runs a.sh taskfile-dir",
		"7 runs a.sh taskfile-dir",
		"13 runs scripts/b.sh taskfile-dir",
		"14 runs scripts/b.sh taskfile-dir",
		"15 runs scripts/b.sh taskfile-dir",
		"18 runs computed-path taskfile-dir",
		"20 runs target-not-in-tree taskfile-dir",
		"23 runs needs-render taskfile-dir",
		"26 runs needs-render taskfile-dir",
		"27 runs computed-path taskfile-dir",
		"28 runs computed-path taskfile-dir",
		"30 runs computed-path taskfile-dir",
	}
	if got := linkRows(links, "Taskfile.yml"); !slices.Equal(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
	// An included Taskfile runs in the includer's directory.
	if got := linkRows(links, "ops/Taskfile.yml"); !slices.Equal(got, []string{"3 runs a.sh includer-dir"}) {
		t.Fatalf("included: %q", got)
	}
	for _, l := range links {
		if l.Line == 5 && (l.From.Path != "Taskfile.yml" || l.From.Key != "T.short") {
			t.Fatalf("key: %+v", l.From)
		}
	}
}

func TestTaskfileIncludeDirSetsTheRunDirectory(t *testing.T) {
	root := srcFile("Taskfile.yml", "version: '3'\n")
	root.Result = lang.Result{References: []lang.Reference{
		{Edge: "includes", Raw: "./t/a.yml", To: "t/a.yml", Strategy: "repo-path", Line: 4},
		{Edge: "includes", Raw: "./t/Taskfile.yml", To: "t/Taskfile.yml", Strategy: "repo-path", Line: 7},
	}}
	root.Src = []byte("version: '3'\nincludes:\n  a:\n    taskfile: ./t/a.yml\n    dir: ./d\n  b:\n    taskfile: ./t/Taskfile.yml\n    dir: '{{.X}}'\n")
	files := []FileResult{
		root,
		srcFile("t/a.yml", "version: '3'\n"),
		srcFile("t/Taskfile.yml", "version: '3'\ntasks:\n  x: ./a.sh\n"),
		{Path: "t/a.sh"},
	}
	links := Links(files)
	for from, want := range map[string][]string{
		"Taskfile.yml":   {"4 includes t/a.yml repo-path", "7 includes t/Taskfile.yml repo-path"},
		"t/a.yml":        {"0 includes unreadable includer-dir"},
		"t/Taskfile.yml": {"3 runs computed-path includer-dir"},
	} {
		if got := linkRows(links, from); !slices.Equal(got, want) {
			t.Errorf("%s: got %q want %q", from, got, want)
		}
	}
}

// testdata/links-make/*.ran records the scripts that make and task really ran
// over testdata/links-make/tree. The links name the same set.
func TestMakeAndTaskfileLinksMatchTheRecordedRuns(t *testing.T) {
	tree := os.DirFS("testdata/links-make/tree")
	var files []FileResult
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(tree, name)
		file := FileResult{Path: name, Src: src}
		if name == "Taskfile.yml" {
			file.Result.References = []lang.Reference{{Edge: "includes", Raw: "./ops", To: "ops", Strategy: "repo-path", Line: 4}}
		}
		files = append(files, file)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	links := Links(files)
	for family, record := range map[string]string{"makefile": "make.ran", "taskfile": "task.ran"} {
		raw, err := os.ReadFile("testdata/links-make/" + record)
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Fields(string(raw)[strings.IndexByte(string(raw), '\n'):])
		var got []string
		for _, l := range links {
			if l.Family == family && l.To != nil && scriptSuffix(l.To.Path) {
				got = append(got, l.To.Path)
			}
		}
		slices.Sort(got)
		if got = slices.Compact(got); !slices.Equal(got, want) {
			t.Errorf("%s: links %q, ran %q", family, got, want)
		}
	}
}

// linkSet checks the rows of each file and that every link names a strategy.
func linkSet(t *testing.T, files []FileResult, want map[string][]string) {
	t.Helper()
	links := Links(files)
	for _, l := range links {
		if l.Strategy == "" {
			t.Errorf("empty strategy: %+v", l)
		}
	}
	for from, rows := range want {
		if got := linkRows(links, from); !slices.Equal(got, rows) {
			t.Errorf("%s: got %q want %q", from, got, rows)
		}
	}
}

func TestMakeSharedFragmentRunDirIsUnknown(t *testing.T) {
	for range 20 {
		linkSet(t, []FileResult{
			srcFile("a/Makefile", "include ../common.mk\n"),
			srcFile("b/Makefile", "include ../common.mk\n"),
			srcFile("common.mk", "x:\n\t$(MAKE) -C sub\n"),
			srcFile("b/sub/Makefile", ""),
		}, map[string][]string{"common.mk": {"2 runs computed-path includer-dir"}})
	}
}

func TestMakeFragmentBesideAnUnresolvedIncludeIsUnknown(t *testing.T) {
	linkSet(t, []FileResult{
		srcFile("Makefile", "include $(CURDIR)/mk/a.mk\n"),
		srcFile("mk/a.mk", "include b.mk\nx:\n\t./run.sh\n"),
		srcFile("mk/b.mk", "y:\n\t./run.sh\n"),
		{Path: "run.sh"}, {Path: "mk/run.sh"},
	}, map[string][]string{
		"mk/a.mk": {"1 includes computed-path includer-dir", "3 runs computed-path includer-dir"},
		"mk/b.mk": {"2 runs computed-path includer-dir"},
	})
}

func TestMakeRecursionAndShellFunctions(t *testing.T) {
	linkSet(t, []FileResult{
		srcFile("Makefile", `V := $(shell ./v.sh)
W != ./v.sh
a:
	cd sub && $(MAKE) all
	$(MAKE) -sC sub
	$(MAKE) -ksCsub
	bash -euo pipefail v.sh
	echo $(shell ./v.sh)
	echo $$(./v.sh)
	echo '$$(./v.sh)'
	sudo ./v.sh
	find . -exec bash v.sh {} +
	$(MAKE) -j4 all
	sudo true
`),
		srcFile("sub/Makefile", ""), {Path: "v.sh"},
	}, map[string][]string{"Makefile": {
		"1 runs v.sh make-dir", "2 runs v.sh make-dir", "4 runs computed-path make-dir",
		"5 runs sub/Makefile make-dir", "6 runs sub/Makefile make-dir", "7 runs v.sh make-dir",
		"8 runs v.sh make-dir", "9 runs v.sh make-dir",
		"11 runs computed-path make-dir", "12 runs computed-path make-dir",
	}})
}

func TestTaskfileShellStringsOutsideCmds(t *testing.T) {
	linkSet(t, []FileResult{
		srcFile("Taskfile.yml", `version: '3'
vars:
  V: {sh: ./v.sh}
tasks:
  x:
    env:
      E:
        sh: ./v.sh
    preconditions:
      - ./v.sh
      - sh: ./v.sh
    status:
      - test -f $(./v.sh)
    cmds:
      - bash -euo pipefail v.sh
      - sudo ./v.sh
`),
		{Path: "v.sh"},
	}, map[string][]string{"Taskfile.yml": {
		"3 runs v.sh taskfile-dir", "8 runs v.sh taskfile-dir", "10 runs v.sh taskfile-dir",
		"11 runs v.sh taskfile-dir", "13 runs v.sh taskfile-dir", "15 runs v.sh taskfile-dir",
		"16 runs computed-path taskfile-dir",
	}})
}

func TestMakeIncludeThroughAnUnreadFileIsUnknown(t *testing.T) {
	linkSet(t, []FileResult{
		srcFile("Makefile", "include Makefile.common\n"), srcFile("Makefile.common", "include mk/x.mk\n"),
		srcFile("mk/x.mk", "x:\n\t./a.sh\n"), srcFile("a.sh", ""), srcFile("mk/a.sh", ""),
	}, map[string][]string{"mk/x.mk": {"2 runs computed-path includer-dir"}})
}

func TestMakeDefaultFileIncludedFromAnotherDirIsUnknown(t *testing.T) {
	linkSet(t, []FileResult{
		srcFile("Makefile", "all:\n\t./a.sh\n"), srcFile("sub/Makefile", "x:\n\t$(MAKE) -f ../Makefile all\n"),
		srcFile("a.sh", ""), srcFile("sub/a.sh", ""),
	}, map[string][]string{"Makefile": {"2 runs computed-path includer-dir"}})
}

func TestMakeShellByAbsolutePath(t *testing.T) {
	linkSet(t, []FileResult{
		srcFile("Makefile", "x:\n\t/bin/bash a.sh\n\t/usr/bin/env bash a.sh\n"), srcFile("a.sh", ""),
	}, map[string][]string{"Makefile": {"2 runs a.sh make-dir", "3 runs a.sh make-dir"}})
}
