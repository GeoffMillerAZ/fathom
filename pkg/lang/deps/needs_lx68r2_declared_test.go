package deps_test

// LX-68 round 2 (issue 433, items 2 and 3): a declaration the check's walk
// lists under no spelling is a failed declaration, and every why a
// declaration fails with is true.

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// Item 2: a declaration Stat accepts under a spelling the check's walk does
// not list is a failed declaration. The case-folding view stands in for a
// case-insensitive file system; on such a system os.DirFS does the same.
func TestNeedsCheckDeclarationUnderAnotherSpelling(t *testing.T) {
	root := checkTree(t)
	declared := checkDeclared + "lib/a/readme.md\tx\n"
	for name, fsys := range map[string]fs.FS{"os": os.DirFS(root), "case-folding": foldFS{os.DirFS(root)}} {
		t.Run(name, func(t *testing.T) {
			got, err := deps.Needs(t.Context(), fsys, checkOpt(declared, "lib/tool"))
			if err != nil {
				t.Fatal(err)
			}
			c := got.Check
			if !slices.ContainsFunc(c.FailedDeclarations, func(f deps.NeedsFailedDeclaration) bool {
				return f.Path == "lib/a/readme.md" && f.Line == 8
			}) {
				t.Errorf("lib/a/readme.md not a failed declaration: verdict %q failed %+v declared %+v", c.Verdict, c.FailedDeclarations, c.Declared)
			}
			if c.Verdict != deps.NeedsFail {
				t.Errorf("verdict %q, want fail", c.Verdict)
			}
		})
	}
}

// Item 3: a declared directory the reader cannot read is not called a
// symbolic link.
func TestNeedsCheckDeclaredUnreadable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a directory of mode 000")
	}
	root := checkTree(t)
	writeFile(t, root, "lib/locked/f.txt", "f\n")
	locked := filepath.Join(root, "lib/locked")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })
	assertWhy(t, root, "lib/locked/f.txt")
}

// declaredUnreadableWhy is true of every Stat error other than not-exist.
const declaredUnreadableWhy = "a symbolic link, an irregular file, or a path the reader cannot read"

// assertWhy runs the check with one declared path that Stat refuses for a
// reason other than not-exist, and asserts the why is the true one.
func assertWhy(t *testing.T, root, declaredPath string) {
	t.Helper()
	got := needsRun(t, root, checkOpt(checkDeclared+declaredPath+"\tx\n", "lib/tool"))
	i := slices.IndexFunc(got.Check.FailedDeclarations, func(f deps.NeedsFailedDeclaration) bool { return f.Path == declaredPath })
	if i < 0 {
		t.Fatalf("%s not a failed declaration: %+v", declaredPath, got.Check.FailedDeclarations)
	}
	if why := got.Check.FailedDeclarations[i].Why; why != declaredUnreadableWhy {
		t.Errorf("why %q, want %q", why, declaredUnreadableWhy)
	}
}

// foldFS resolves each path component case-insensitively when no entry has
// the exact spelling, as the macOS default file system does.
type foldFS struct{ inner fs.FS }

func (f foldFS) resolve(name string) string {
	if name == "." {
		return name
	}
	out := "."
	for part := range strings.SplitSeq(name, "/") {
		next := path.Join(out, part)
		if _, err := f.inner.(fs.ReadLinkFS).Lstat(next); err == nil {
			out = next
			continue
		}
		entries, err := fs.ReadDir(f.inner, out)
		if err != nil {
			return name
		}
		found := false
		for _, e := range entries {
			if strings.EqualFold(e.Name(), part) {
				out, found = path.Join(out, e.Name()), true
				break
			}
		}
		if !found {
			return name
		}
	}
	return out
}

func (f foldFS) Open(name string) (fs.File, error) { return f.inner.Open(f.resolve(name)) }

func (f foldFS) Lstat(name string) (fs.FileInfo, error) {
	return f.inner.(fs.ReadLinkFS).Lstat(f.resolve(name))
}

func (f foldFS) ReadLink(name string) (string, error) {
	return f.inner.(fs.ReadLinkFS).ReadLink(f.resolve(name))
}
