package deps_test

// LX-69a round 3 (issue 440): a written name keeps only a spelling a walk
// lists (item 1), the written walk runs after every other walk (item 2), a
// .. segment at the end of a run is a pattern (item 3), and a walk cut at
// the deadline says so (item 4).

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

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
