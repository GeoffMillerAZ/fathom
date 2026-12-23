package view_test

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func create(name, mode, body string) string {
	return section(name, name, "new file mode "+mode+"\n--- /dev/null\n+++ b/"+name+"\n@@ -0,0 +1 @@\n"+body)
}

func drop(name, mode, body string) string {
	return section(name, name, "deleted file mode "+mode+"\n--- a/"+name+"\n+++ /dev/null\n@@ -1 +0,0 @@\n"+body)
}

// A file or symlink can become a directory, and a deep directory a file.
func TestPatchTreeReplacesFilesAndDirectories(t *testing.T) {
	const link = "-t\n\\ No newline at end of file\n"
	for name, tc := range map[string]struct {
		base, want fstest.MapFS
		diff       string
	}{
		"file to directory": {
			base: fstest.MapFS{"a": {Data: []byte("x\n"), Mode: 0o644}},
			diff: drop("a", "100644", "-x\n") + create("a/b/c", "100644", "+y\n"),
			want: fstest.MapFS{"a/b/c": {Data: []byte("y\n"), Mode: 0o644}},
		},
		"directory to file": {
			base: fstest.MapFS{"a/sub/f": {Data: []byte("x\n"), Mode: 0o644}},
			diff: create("a", "100644", "+y\n") + drop("a/sub/f", "100644", "-x\n"),
			want: fstest.MapFS{"a": {Data: []byte("y\n"), Mode: 0o644}},
		},
		"symlink to directory": {
			base: fstest.MapFS{"a": {Data: []byte("t"), Mode: fs.ModeSymlink},
				"t/old": {Data: []byte("o\n"), Mode: 0o644}},
			diff: drop("a", "120000", link) + create("a/b/c", "100644", "+y\n"),
			want: fstest.MapFS{"a/b/c": {Data: []byte("y\n"), Mode: 0o644},
				"t/old": {Data: []byte("o\n"), Mode: 0o644}},
		},
	} {
		got, err := view.PatchTree(tc.base, []byte(tc.diff))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		sum := digest(t, got)
		if sum != digest(t, tc.want) {
			t.Errorf("%s: patched tree differs", name)
		}
		for _, gone := range []string{"a/old", "a/b/old"} {
			if _, err := fs.Lstat(got, gone); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s: %s reads through the replaced entry: %v", name, gone, err)
			}
		}
	}
}
