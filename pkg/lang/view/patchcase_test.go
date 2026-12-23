package view_test

import (
	"errors"
	"io/fs"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// foldFS finds names without regard to case, as the default macOS volume does.
type foldFS struct{ m fstest.MapFS }

func (f foldFS) real(name string) string {
	out := "."
	for _, part := range strings.Split(name, "/") {
		entries, _ := f.m.ReadDir(out)
		found := part
		for _, e := range entries {
			if e.Name() == part {
				found = part
				break
			}
			if strings.EqualFold(e.Name(), part) {
				found = e.Name()
			}
		}
		out = path.Join(out, found)
	}
	return out
}

func (f foldFS) Open(name string) (fs.File, error)          { return f.m.Open(f.real(name)) }
func (f foldFS) ReadDir(name string) ([]fs.DirEntry, error) { return f.m.ReadDir(f.real(name)) }
func (f foldFS) Lstat(name string) (fs.FileInfo, error)     { return f.m.Lstat(f.real(name)) }
func (f foldFS) ReadLink(name string) (string, error)       { return f.m.ReadLink(f.real(name)) }

func TestPatchTreeCaseOnlyRename(t *testing.T) {
	rename := func(a, b string) string {
		return section(a, b, "similarity index 100%\nrename from "+a+"\nrename to "+b+"\n")
	}
	file := &fstest.MapFile{Data: []byte("x\n"), Mode: 0o644}
	for name, tc := range map[string]struct {
		base     fs.FS
		diff     string
		from, to string
	}{
		"file":         {foldFS{fstest.MapFS{"Foo.py": file}}, rename("Foo.py", "foo.py"), "Foo.py", "foo.py"},
		"in directory": {foldFS{fstest.MapFS{"Dir/Foo.py": file}}, rename("Dir/Foo.py", "Dir/foo.py"), "Dir/Foo.py", "Dir/foo.py"},
	} {
		got, err := view.PatchTree(tc.base, []byte(tc.diff))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if data, err := fs.ReadFile(got, tc.to); err != nil || string(data) != "x\n" {
			t.Errorf("%s: %s = %q, %v", name, tc.to, data, err)
		}
	}
	for name, tc := range map[string]struct {
		base fs.FS
		diff string
	}{
		"directory case": {foldFS{fstest.MapFS{"Dir/a.py": file, "Dir/b.py": file}},
			rename("Dir/a.py", "dir/a.py") + section("Dir/b.py", "Dir/b.py", "deleted file mode 100644\n--- a/Dir/b.py\n+++ /dev/null\n@@ -1 +0,0 @@\n-x\n")},
		"other file, folded":    {foldFS{fstest.MapFS{"a.py": file, "B.py": file}}, rename("a.py", "b.py")},
		"other file, sensitive": {fstest.MapFS{"Foo.py": file, "foo.py": file}, rename("Foo.py", "foo.py")},
	} {
		_, err := view.PatchTree(tc.base, []byte(tc.diff))
		var refusal *view.PatchRefusal
		if !errors.As(err, &refusal) || refusal.Reason != view.PatchExists {
			t.Errorf("%s: got %v, want %s", name, err, view.PatchExists)
		}
	}
}
