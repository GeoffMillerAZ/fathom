package view_test

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func lineageTree(t *testing.T, reader *lang.Reader, files map[string]string) []view.FileResult {
	t.Helper()
	var out []view.FileResult
	for path, src := range files {
		result, err := reader.Extract(t.Context(), lang.File{Path: path, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, view.FileResult{Path: path, Result: result})
	}
	slices.SortFunc(out, func(a, b view.FileResult) int { return strings.Compare(a.Path, b.Path) })
	return out
}

func lineageReader(t *testing.T) *lang.Reader {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	return reader
}

// lineageVerdict is "moved" or the unknown reason of name.
func lineageVerdict(trace view.SymbolTrace, name string) string {
	var got []string
	for _, m := range trace.Moved {
		if m.From.Identity.Name == name {
			got = append(got, "moved")
		}
	}
	for _, u := range trace.Unknown {
		if u.From.Identity.Name == name {
			got = append(got, u.Reason)
		}
	}
	return strings.Join(got, ",")
}

func TestTraceMovedSymbolsOnGeneratedTrees(t *testing.T) {
	reader := lineageReader(t)
	rng := rand.New(rand.NewPCG(1, 2))
	for _, lineage := range []struct {
		ext, header, fn string
	}{
		{"go", "package %s\n", "\nfunc %s(x int) int { return x + %d }\n"},
		{"python", "# %s\n", "\ndef %s(x):\n    return x + %d\n"},
	} {
		ext := map[string]string{"go": ".go", "python": ".py"}[lineage.ext]
		for round := range 20 {
			t.Run(fmt.Sprintf("%s/%d", lineage.ext, round), func(t *testing.T) {
				name, value := fmt.Sprintf("F%d", rng.IntN(1000)), rng.IntN(1000)
				decl := fmt.Sprintf(lineage.fn, name, value)
				stay := fmt.Sprintf(lineage.fn, "Stay", value+1)
				from := fmt.Sprintf(lineage.header, "a")
				to := fmt.Sprintf(lineage.header, "b")
				before := map[string]string{"a/a" + ext: from + stay + decl, "b/b" + ext: to}
				after := func(moved string) map[string]string {
					return map[string]string{"a/a" + ext: from + stay, "b/b" + ext: to + moved}
				}
				old := lineageTree(t, reader, before)
				trace := view.TraceRenamedSymbols(old, lineageTree(t, reader, after(decl)))
				if got := lineageVerdict(trace, name); got != "moved" || trace.Same != 1 || trace.Changed != 0 {
					t.Fatalf("moved: %q %+v", got, trace)
				}
				first, _ := json.Marshal(trace)
				again, _ := json.Marshal(view.TraceRenamedSymbols(old, lineageTree(t, reader, after(decl))))
				if string(first) != string(again) {
					t.Fatalf("not byte-equal:\n%s\n%s", first, again)
				}

				token := fmt.Sprintf(lineage.fn, name, value+1000)
				second := after(decl)
				second["c/c"+ext] = fmt.Sprintf(lineage.header, "c") + decl
				unread := lineageTree(t, reader, after(decl))
				unread = append(unread, view.FileResult{Path: "c/c" + ext, Err: "unreadable"})
				for want, tree := range map[string][]view.FileResult{
					"no-equal-tokens": lineageTree(t, reader, after(token)),
					"tie":             lineageTree(t, reader, second),
					"unread-file":     unread,
				} {
					trace := view.TraceRenamedSymbols(old, tree)
					if got := lineageVerdict(trace, name); got != want || len(trace.Moved) != 0 {
						t.Fatalf("%s: got %q %+v", want, got, trace)
					}
				}
			})
		}
	}
}

func TestTraceMovedSymbolsGaps(t *testing.T) {
	reader := lineageReader(t)
	const fn = "package a\n\nfunc F() int { return 1 }\n"
	old := lineageTree(t, reader, map[string]string{"a.go": fn})
	moved := lineageTree(t, reader, map[string]string{"b.go": fn})
	for label, tc := range map[string]struct {
		extra view.FileResult
		want  string
	}{
		"root git":      {view.FileResult{Path: ".git", Err: "vcs-metadata"}, "moved"},
		"nested git":    {view.FileResult{Path: "x/.git", Err: "vcs-metadata"}, "unread-file"},
		"symlink":       {view.FileResult{Path: "dir", Err: "not-regular"}, "unread-file"},
		"large image":   {view.FileResult{Path: "x.png", Err: "file-byte-limit"}, "moved"},
		"other dialect": {view.FileResult{Path: "x.yaml", Result: lang.Result{Dialect: "yaml", Incomplete: true}}, "moved"},
		"skipped go":    {view.FileResult{Path: "x.go", Result: lang.Result{Skipped: lang.SkipGenerated}}, "unread-file"},
		"skipped py":    {view.FileResult{Path: "x.py", Result: lang.Result{Skipped: lang.SkipUnclassified}}, "moved"},
		"broken go":     {lineageTree(t, reader, map[string]string{"x.go": "package a\nfunc (\n"})[0], "unread-file"},
		"broken python": {lineageTree(t, reader, map[string]string{"x.py": "def broken(:\n"})[0], "moved"},
	} {
		tree := append(slices.Clone(moved), tc.extra)
		if got := lineageVerdict(view.TraceRenamedSymbols(old, tree), "F"); got != tc.want {
			t.Errorf("%s: got %q, want %q", label, got, tc.want)
		}
	}

	// A package change keeps the name. A declaration with no body is unknown.
	trace := view.TraceRenamedSymbols(
		lineageTree(t, reader, map[string]string{"a/a.go": fn + "\nvar V int\n"}),
		lineageTree(t, reader, map[string]string{"b/b.go": strings.Replace(fn, "package a", "package b", 1) + "\nvar V int\n"}))
	if f, v := lineageVerdict(trace, "F"), lineageVerdict(trace, "V"); f != "moved" || v != "no-body" {
		t.Errorf("F %q, V %q: %+v", f, v, trace)
	}
}

// A changed, added, removed or renamed file of a code dialect the trace does
// not compare is named unread on each side that holds it.
func TestListUnmeasuredNamesTheCodeFilesNotCompared(t *testing.T) {
	file := func(src string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(src)} }
	old := fstest.MapFS{
		"a.ts": file("export function foo() { return 1 }\n"), "gone.JS": file("function f() {}\n"),
		"from.rs": file("fn moved() {}\n"), "same.java": file("class S {}\n"),
		"Rakefile": file("def r; end\n"), "run": file("#!/bin/sh\nf() { :; }\n"),
		"doc.md": file("a\n"), "c.yaml": file("a: 1\n"), "d.json": file("{}\n"), "g.go": file("package a\n"),
	}
	tree := fstest.MapFS{
		"a.ts": file("export const z = 1\n"), "new.kt": file("fun f() {}\n"),
		"to.rs": file("fn moved() {}\n"), "same.java": file("class S {}\n"),
		"x.sh": file("f() { :; }\n"), "run": file("#!/bin/sh\n"),
		"doc.md": file("b\n"), "c.yaml": file("a: 2\n"), "d.json": file("[]\n"), "g.go": file("package b\n"),
	}
	trace := view.TraceRenamedSymbols(nil, nil)
	script := []view.FileResult{{Path: "run", Result: lang.Result{Dialect: "bash"}}}
	trace.ListUnmeasured(view.TreeDelta(t.Context(), old, tree, view.DeltaOptions{}), script, script)
	var got []string
	for _, u := range trace.Unread {
		got = append(got, u.Side+" "+u.Path+" "+u.Reason)
	}
	want := []string{
		"new a.ts unmeasured-dialect", "new new.kt unmeasured-dialect", "new run unmeasured-dialect",
		"new to.rs unmeasured-dialect", "new x.sh unmeasured-dialect", "old Rakefile unmeasured-dialect",
		"old a.ts unmeasured-dialect", "old from.rs unmeasured-dialect", "old gone.JS unmeasured-dialect",
		"old run unmeasured-dialect",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
