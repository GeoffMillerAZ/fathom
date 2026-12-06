package deps_test

// LX-69a round 3 (issue 440): a written name keeps only a spelling a walk
// lists (item 1), the written walk runs after every other walk (item 2), a
// .. segment at the end of a run is a pattern (item 3), and a walk cut at
// the deadline says so (item 4).

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// cancelFS cancels the run's context when name is opened, once.
type cancelFS struct {
	fs.FS
	name   string
	cancel context.CancelFunc
	once   *sync.Once
}

func (c cancelFS) Open(name string) (fs.File, error) {
	if name == c.name {
		c.once.Do(c.cancel)
	}
	return c.FS.Open(name)
}

// needsCancelRun runs Needs over root through a view that cancels the run
// when marker is opened.
func needsCancelRun(t *testing.T, root, marker string, opt deps.NeedsOptions) deps.NeedsReport {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	got, err := deps.Needs(ctx, cancelFS{FS: os.DirFS(root), name: marker, cancel: cancel, once: &sync.Once{}}, opt)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// Item 1: an occurrence is resolved by the exact entry names of each parent
// directory, never by Lstat: a case-folding view (as the macOS default file
// system) keeps no spelling the walks do not list, and a view with no Lstat
// does not follow a link.
func TestNeedsWrittenExactEntryNames(t *testing.T) {
	root := writtenTree(t, map[string]string{"docs/a.md": "lib/docs/ONE.md\nlib/b/b.GO\nlib/ln/one.md\nlib/docs/one.md\n"})
	if err := os.Symlink("docs", filepath.Join(root, "lib", "ln")); err != nil {
		t.Fatal(err)
	}
	views := map[string]fs.FS{
		"os":           os.DirFS(root),
		"case-folding": foldFS{os.DirFS(root)},
		"no-lstat":     struct{ fs.FS }{os.DirFS(root)},
	}
	for name, fsys := range views {
		t.Run(name, func(t *testing.T) {
			got, err := deps.Needs(t.Context(), fsys, writtenOpt())
			if err != nil {
				t.Fatal(err)
			}
			kept := writtenKept(t, got)
			if len(kept) != 1 || kept["lib/docs/one.md"] != (deps.NeedsStep{File: "docs/a.md", Line: 4, Kind: deps.NeedsWrittenPath}) {
				t.Errorf("written kept %v, want only lib/docs/one.md at docs/a.md:4", kept)
			}
			wantMissing := []deps.NeedsWrittenName{
				{Path: "lib/b/b.GO", File: "docs/a.md", Line: 2},
				{Path: "lib/docs/ONE.md", File: "docs/a.md", Line: 1},
			}
			if !slices.Equal(got.WrittenMissing, wantMissing) {
				t.Errorf("missing %+v, want %+v", got.WrittenMissing, wantMissing)
			}
			wantLinks := []deps.NeedsWrittenName{{Path: "lib/ln/one.md", File: "docs/a.md", Line: 3}}
			if !slices.Equal(got.WrittenLinks, wantLinks) {
				t.Errorf("links %+v, want %+v", got.WrittenLinks, wantLinks)
			}
			if len(got.WrittenGo) != 0 {
				t.Errorf("written_go %+v, want none", got.WrittenGo)
			}
		})
	}
}

// Item 2: the written walk runs after every other walk, so the time it
// spends is read by none: a run cancelled during the written walk widens
// the same units, with the same stoppers, as the run without -written.
func TestNeedsWrittenRunsAfterWiden(t *testing.T) {
	root := needsTree(t, map[string]string{
		"go.mod":           needsMod + "\nrequire example.com/other v1.0.0\n\nreplace example.com/other => ./lib/other\n",
		"cmd/app/main.go":  "package main\n\nimport _ \"example.com/other/x\"\n\nfunc main() {}\n",
		"docs/notes.md":    "nothing named\n",
		"lib/other/go.mod": "module example.com/other\n",
		"lib/other/x/x.go": "package x\n",
		"lib/plain/p.go":   "package plain\n",
	})
	for _, check := range []bool{false, true} {
		opt := deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}, OnUnknown: deps.NeedsWiden, Check: check}
		plain := needsCancelRun(t, root, "docs/notes.md", opt)
		opt.Written = true
		written := needsCancelRun(t, root, "docs/notes.md", opt)
		if len(plain.KeptWithoutProof) == 0 {
			t.Fatalf("check %v: the fixture widens nothing", check)
		}
		if !slices.Equal(written.Stoppers, plain.Stoppers) || written.Complete != plain.Complete ||
			!slices.Equal(written.KeptWithoutProof, plain.KeptWithoutProof) {
			t.Errorf("check %v: -written changed the reading:\nstoppers %+v\nwant     %+v\nwidened %+v\nwant    %+v",
				check, written.Stoppers, plain.Stoppers, written.KeptWithoutProof, plain.KeptWithoutProof)
		}
		if check && written.Check.Verdict != plain.Check.Verdict {
			t.Errorf("verdict %q, want %q", written.Check.Verdict, plain.Check.Verdict)
		}
		if !slices.ContainsFunc(written.WrittenUnread, func(s deps.NeedsSkip) bool { return s.Reason == deps.NeedsWrittenDeadline }) {
			t.Errorf("check %v: the written walk was not cut: %+v", check, written.WrittenUnread)
		}
	}
}

// Item 3: a .. segment is tested on the run before trailing dots and
// slashes are removed.
func TestNeedsWrittenTrailingDotDot(t *testing.T) {
	for text, kept := range map[string]bool{
		"lib/docs/one.md/..":     false,
		"lib/docs/one.md/../":    false,
		"lib/docs/one.md...//..": false,
		"lib/docs/one.md.":       true,
		"lib/docs/one.md...":     true,
		"lib/docs/one.md/...":    true,
	} {
		root := writtenTree(t, map[string]string{"docs/a.md": text + "\n"})
		got := needsRun(t, root, writtenOpt())
		if _, ok := writtenKept(t, got)["lib/docs/one.md"]; ok != kept {
			t.Errorf("%q: kept %v, want %v", text, ok, kept)
		}
		if kept {
			continue
		}
		want := deps.NeedsWrittenName{Path: text, File: "docs/a.md", Line: 1, Why: deps.NeedsWrittenDotDot}
		if !slices.Equal(got.WrittenPatterns, []deps.NeedsWrittenName{want}) {
			t.Errorf("%q: patterns %+v, want %+v", text, got.WrittenPatterns, want)
		}
	}
}

// Item 4: at the deadline the walk lists the file it reached, saying that
// it and every later file in walk order are unread, and the scope says the
// walk was cut. The verdict is the run's without -written, and the deadline
// enters no limit.
func TestNeedsWrittenDeadlineSaysCut(t *testing.T) {
	root := writtenTree(t, map[string]string{"0.md": "first\n", "docs/a.md": "lib/docs/one.md\n"})
	plain := needsCancelRun(t, root, "0.md", checkOpt(checkDeclared, "lib/tool"))
	got := needsCancelRun(t, root, "0.md", writtenOpt())
	want := []deps.NeedsSkip{{Path: "cmd/app/main.go", Reason: deps.NeedsWrittenDeadline}}
	if !slices.Equal(got.WrittenUnread, want) {
		t.Errorf("unread %+v, want %+v", got.WrittenUnread, want)
	}
	if !strings.Contains(deps.NeedsWrittenDeadline, "every later file in walk order") {
		t.Errorf("deadline reason %q does not say the later files are unread", deps.NeedsWrittenDeadline)
	}
	if !strings.HasSuffix(got.WrittenRead.Scope, deps.NeedsWrittenCutScope) {
		t.Errorf("scope %q does not say the walk was cut", got.WrittenRead.Scope)
	}
	if got.Check.Verdict != plain.Check.Verdict || len(got.Limits.Reached) != 0 || !slices.Equal(got.Stoppers, plain.Stoppers) {
		t.Errorf("verdict %q want %q; limits %v; stoppers %+v want %+v", got.Check.Verdict, plain.Check.Verdict, got.Limits.Reached, got.Stoppers, plain.Stoppers)
	}
	if _, ok := writtenKept(t, got)["lib/docs/one.md"]; ok {
		t.Error("a file past the deadline was read")
	}
}

// Item 2: with the written walk after the widened units, a file a written
// path keeps is kept with that proof and not also listed as kept without
// proof, as when the written walk ran first.
func TestNeedsWrittenKeptIsNotWidened(t *testing.T) {
	root := needsTree(t, map[string]string{
		"go.mod":           needsMod + "\nrequire example.com/other v1.0.0\n\nreplace example.com/other => ./lib/other\n",
		"cmd/app/main.go":  "package main\n\nimport _ \"example.com/other/x\"\n\nfunc main() {}\n",
		"docs/notes.md":    "see lib/other/go.mod\n",
		"lib/other/go.mod": "module example.com/other\n",
		"lib/other/x/x.go": "package x\n",
		"lib/plain/p.go":   "package plain\n",
	})
	got := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}, OnUnknown: deps.NeedsWiden, Written: true})
	if _, ok := writtenKept(t, got)["lib/other/go.mod"]; !ok {
		t.Fatalf("lib/other/go.mod not kept by its written path: %+v", got.Kept)
	}
	var widened []string
	for _, w := range got.KeptWithoutProof {
		widened = append(widened, w.Path)
	}
	if want := []string{"lib/other/x/x.go", "lib/plain/p.go"}; !slices.Equal(widened, want) {
		t.Errorf("widened %v, want %v", widened, want)
	}
}

// openLog records every name opened through it, in order.
type openLog struct {
	fs.FS
	mu    *sync.Mutex
	names *[]string
}

func (o openLog) Open(name string) (fs.File, error) {
	o.mu.Lock()
	*o.names = append(*o.names, name)
	o.mu.Unlock()
	return o.FS.Open(name)
}

// Item 6: each occurrence is classed as its file is read, not held until
// the walk ends: the provider directory a name runs through is read before
// the walk opens the next file.
func TestNeedsWrittenClassesPerFile(t *testing.T) {
	root := writtenTree(t, map[string]string{"docs/a.md": "lib/docs/one.md\n", "docs/b.md": "nothing\n"})
	var names []string
	fsys := openLog{FS: os.DirFS(root), mu: &sync.Mutex{}, names: &names}
	got, err := deps.Needs(t.Context(), fsys, writtenOpt())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := writtenKept(t, got)["lib/docs/one.md"]; !ok {
		t.Fatal("lib/docs/one.md not kept")
	}
	a := slices.Index(names, "docs/a.md")
	b := slices.Index(names, "docs/b.md")
	if a < 0 || b < a {
		t.Fatalf("opens %v: docs/a.md then docs/b.md", names)
	}
	if !slices.Contains(names[a:b], "lib/docs") {
		t.Errorf("lib/docs not read between docs/a.md and docs/b.md: %v", names[a:])
	}
}
