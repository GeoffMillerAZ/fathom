package deps_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestNeedsWrittenExactProviderNames(t *testing.T) {
	t.Run("case-folding view", func(t *testing.T) {
		root := writtenTree(t, map[string]string{"note.md": "lib/docs/ONE.md lib/b/b.GO"})
		got, err := deps.Needs(t.Context(), foldFS{inner: os.DirFS(root)}, writtenOpt())
		if err != nil {
			t.Fatal(err)
		}
		if kept := writtenKept(t, got); len(kept) != 0 {
			t.Errorf("kept non-exact names: %v", kept)
		}
		want := []deps.NeedsWrittenName{
			{Path: "lib/b/b.GO", File: "note.md", Line: 1},
			{Path: "lib/docs/ONE.md", File: "note.md", Line: 1},
		}
		if !slices.Equal(got.WrittenMissing, want) {
			t.Errorf("missing %v, want %v", got.WrittenMissing, want)
		}
		if len(got.WrittenGo) != 0 || len(got.WrittenLinks) != 0 {
			t.Errorf("Go names %v, links %v", got.WrittenGo, got.WrittenLinks)
		}
	})
	t.Run("view without lstat", func(t *testing.T) {
		root := writtenTree(t, map[string]string{"note.md": "lib/ln/one.md"})
		if err := os.Symlink("docs", filepath.Join(root, "lib", "ln")); err != nil {
			t.Fatal(err)
		}
		got, err := deps.Needs(t.Context(), struct{ fs.FS }{os.DirFS(root)}, writtenOpt())
		if err != nil {
			t.Fatal(err)
		}
		if kept := writtenKept(t, got); len(kept) != 0 {
			t.Errorf("kept a name through a link: %v", kept)
		}
		want := []deps.NeedsWrittenName{{Path: "lib/ln/one.md", File: "note.md", Line: 1}}
		if !slices.Equal(got.WrittenLinks, want) {
			t.Errorf("links %v, want %v", got.WrittenLinks, want)
		}
		if len(got.WrittenMissing) != 0 {
			t.Errorf("missing %v, want none", got.WrittenMissing)
		}
	})
}

type writtenCancelFS struct {
	fs.FS
	cancel context.CancelFunc
	opened bool
}

func (f *writtenCancelFS) Open(name string) (fs.File, error) {
	if name == "00-written.md" {
		f.opened = true
		f.cancel()
	}
	return f.FS.Open(name)
}

func TestNeedsWrittenWalkFollowsWiden(t *testing.T) {
	root := needsTree(t, map[string]string{
		"go.mod":           needsMod + "\nrequire example.com/other v1.0.0\n\nreplace example.com/other => ./lib/other\n",
		"cmd/app/main.go":  "package main\n\nimport _ \"example.com/other/x\"\n\nfunc main() {}\n",
		"lib/other/go.mod": "module example.com/other\n",
		"lib/other/x/x.go": "package x\n",
		"lib/plain/p.go":   "package plain\n",
		"00-written.md":    "first written file\n",
	})
	for _, check := range []bool{false, true} {
		name := "no check"
		if check {
			name = "check"
		}
		t.Run(name, func(t *testing.T) {
			run := func(written bool) deps.NeedsReport {
				t.Helper()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				view := &writtenCancelFS{FS: os.DirFS(root), cancel: cancel}
				opt := deps.NeedsOptions{
					Provider: "lib", Consumer: []string{"cmd/app"}, OnUnknown: deps.NeedsWiden,
					Check: check, Written: written,
				}
				got, err := deps.Needs(ctx, view, opt)
				if err != nil {
					t.Fatal(err)
				}
				if view.opened != written {
					t.Fatalf("written file opened = %v, written = %v", view.opened, written)
				}
				return got
			}
			before, after := run(false), run(true)
			if len(before.KeptWithoutProof) == 0 {
				t.Fatal("control fixture did not widen")
			}
			if !reflect.DeepEqual(before.Stoppers, after.Stoppers) ||
				before.Complete != after.Complete ||
				!reflect.DeepEqual(before.KeptWithoutProof, after.KeptWithoutProof) {
				t.Errorf("written cancellation changed widening: stoppers %v -> %v, complete %v -> %v, widened %v -> %v",
					before.Stoppers, after.Stoppers, before.Complete, after.Complete, before.KeptWithoutProof, after.KeptWithoutProof)
			}
		})
	}
}

func TestNeedsWrittenTerminalDotDot(t *testing.T) {
	root := writtenTree(t, map[string]string{
		"note.md": "lib/docs/one.md/..\nlib/docs/one.md...//..\nlib/docs/two.md. lib/docs/three.md...\n",
	})
	got := needsRun(t, root, writtenOpt())
	kept := writtenKept(t, got)
	if len(kept) != 2 || kept["lib/docs/two.md"].Line != 3 || kept["lib/docs/three.md"].Line != 3 {
		t.Errorf("written keeps %v, want only the two files followed by punctuation", kept)
	}
	want := []deps.NeedsWrittenName{
		{Path: "lib/docs/one.md...//..", File: "note.md", Line: 2, Why: deps.NeedsWrittenDotDot},
		{Path: "lib/docs/one.md/..", File: "note.md", Line: 1, Why: deps.NeedsWrittenDotDot},
	}
	if !slices.Equal(got.WrittenPatterns, want) {
		t.Errorf("patterns %v, want %v", got.WrittenPatterns, want)
	}
}

func TestNeedsWrittenDeadlineNamesUnreadTail(t *testing.T) {
	root := checkTree(t)
	writeFile(t, root, "00-written.md", "the first file\n")
	writeFile(t, root, "99-written.md", "a later file\n")
	opt := writtenOpt()
	opt.Written = false
	before := needsRun(t, root, opt)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	view := &writtenCancelFS{FS: os.DirFS(root), cancel: cancel}
	opt.Written = true
	got, err := deps.Needs(ctx, view, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !view.opened || got.Check.Verdict != before.Check.Verdict || len(got.Limits.Reached) != 0 {
		t.Errorf("opened %v, verdict %q (want %q), reached %v", view.opened, got.Check.Verdict, before.Check.Verdict, got.Limits.Reached)
	}
	want := []deps.NeedsSkip{{Path: "00-written.md", Reason: "deadline: the walk stopped here; this file and every later file in walk order are unread"}}
	if !slices.Equal(got.WrittenUnread, want) {
		t.Errorf("unread %v, want %v", got.WrittenUnread, want)
	}
	if !strings.HasSuffix(got.WrittenRead.Scope, "; the walk was cut at the deadline") || got.WrittenRead.Files != 0 {
		t.Errorf("written read %+v, want a disclosed cut before the first completed read", got.WrittenRead)
	}
}

type writtenOrderFS struct {
	fs.FS
	events []string
}

func (f *writtenOrderFS) Open(name string) (fs.File, error) {
	if name == "00-written.md" || name == "99-written.md" || name == "lib/docs" || name == "lib/docs/one.md" {
		f.events = append(f.events, name)
	}
	return f.FS.Open(name)
}

func TestNeedsWrittenClassifiesBeforeReadingNextFile(t *testing.T) {
	root := writtenTree(t, map[string]string{
		"00-written.md": "lib/docs/one.md",
		"99-written.md": "lib/docs/two.md",
	})
	view := &writtenOrderFS{FS: os.DirFS(root)}
	opt := writtenOpt()
	opt.Check = false
	opt.Declared = nil
	got, err := deps.Needs(t.Context(), view, opt)
	if err != nil {
		t.Fatal(err)
	}
	if kept := writtenKept(t, got); len(kept) != 2 {
		t.Fatalf("written keeps %v, want two files", kept)
	}
	first, last := slices.Index(view.events, "00-written.md"), slices.Index(view.events, "99-written.md")
	if first < 0 || last <= first {
		t.Fatalf("missing ordered written reads: %v", view.events)
	}
	if !slices.Contains(view.events[first+1:last], "lib/docs") &&
		!slices.Contains(view.events[first+1:last], "lib/docs/one.md") {
		t.Errorf("no target classification between the two file reads: %v", view.events)
	}
}

func TestNeedsWrittenDotDotTakesPrecedenceOverGlobAndCut(t *testing.T) {
	root := writtenTree(t, map[string]string{"note.md": "lib/docs/*/..\nlib/docs/..$X\n"})
	got := needsRun(t, root, writtenOpt())
	want := []deps.NeedsWrittenName{
		{Path: "lib/docs/*/..", File: "note.md", Line: 1, Why: deps.NeedsWrittenDotDot},
		{Path: "lib/docs/..", File: "note.md", Line: 2, Why: deps.NeedsWrittenDotDot},
	}
	if !slices.Equal(got.WrittenPatterns, want) {
		t.Errorf("patterns %v, want %v", got.WrittenPatterns, want)
	}
	if kept := writtenKept(t, got); len(kept) != 0 {
		t.Errorf("written keeps %v, want none", kept)
	}
}

func TestNeedsWrittenFindsExactNameInWideProviderDirectory(t *testing.T) {
	root := checkTree(t)
	for index := range 4_097 {
		writeFile(t, root, fmt.Sprintf("lib/wide/file-%04d.md", index), "provider contents\n")
	}
	const target = "lib/wide/file-4096.md"
	writeFile(t, root, "note.md", target+"\n")
	got := needsRun(t, root, writtenOpt())
	want := deps.NeedsStep{File: "note.md", Line: 1, Kind: deps.NeedsWrittenPath}
	if kept := writtenKept(t, got); len(kept) != 1 || kept[target] != want {
		t.Errorf("written keeps %v, want %s with step %+v", kept, target, want)
	}
	if slices.ContainsFunc(got.WrittenMissing, func(name deps.NeedsWrittenName) bool { return name.Path == target }) {
		t.Errorf("listed %s as missing", target)
	}
}
