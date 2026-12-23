package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// A review of a base and a diff reads as the review of the two trees, and
// leaves the base as it was.
func TestReviewBaseAndDiffMatchesTwoTrees(t *testing.T) {
	old := map[string]string{"go.mod": "module m\n\ngo 1.26\n", "a.go": "package m\n\nfunc A() int { return 1 }\n", "gone.txt": "g\n"}
	changed := map[string]string{"go.mod": old["go.mod"], "a.go": "package m\n\nfunc A() int { return 2 }\n", "sub/b.go": "package sub\n"}
	oldDir, newDir := t.TempDir(), t.TempDir()
	for dir, files := range map[string]map[string]string{oldDir: old, newDir: changed} {
		for name, src := range files {
			full := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	patch := filepath.Join(t.TempDir(), "p.diff")
	if err := os.WriteFile(patch, []byte("diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1,3 +1,3 @@\n package m\n \n"+
		"-func A() int { return 1 }\n+func A() int { return 2 }\n"+
		"diff --git a/gone.txt b/gone.txt\ndeleted file mode 100644\n--- a/gone.txt\n+++ /dev/null\n@@ -1 +0,0 @@\n-g\n"+
		"diff --git a/sub/b.go b/sub/b.go\nnew file mode 100644\n--- /dev/null\n+++ b/sub/b.go\n@@ -0,0 +1 @@\n+package sub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	review := func(args ...string) (int, map[string]any, string) {
		var out, errw bytes.Buffer
		code := run(context.Background(), append([]string{"review"}, args...), strings.NewReader(""), &out, &errw)
		var doc map[string]any
		if out.Len() > 0 {
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatal(err)
			}
		}
		return code, doc, errw.String()
	}
	listing := func() []string {
		var names []string
		if err := fs.WalkDir(os.DirFS(oldDir), ".", func(name string, _ fs.DirEntry, err error) error {
			names = append(names, name)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return names
	}
	if err := os.Symlink("a.go", filepath.Join(oldDir, "link")); err != nil {
		t.Skip("no symlinks")
	}
	if err := os.Symlink("a.go", filepath.Join(newDir, "link")); err != nil {
		t.Fatal(err)
	}
	before := listing()
	wantCode, want, wantErr := review(oldDir, newDir)
	gotCode, got, gotErr := review("-base", oldDir, "-diff", patch)
	if gotCode != wantCode || gotCode != 0 {
		t.Fatalf("exit %d, want %d: %s%s", gotCode, wantCode, gotErr, wantErr)
	}
	if header, _ := json.Marshal(got["provenance"]); strings.Contains(string(header), `"unknown":"unreadable"`) {
		t.Errorf("a tree with a symlink has no digest: %s", header)
	}
	a, _ := json.Marshal(want)
	b, _ := json.Marshal(got)
	if !bytes.Equal(a, b) {
		t.Errorf("patched review differs\n%s\n%s", a, b)
	}
	if after := listing(); !slices.Equal(before, after) {
		t.Errorf("base changed: %v", after)
	}

	if err := os.WriteFile(filepath.Join(oldDir, "a.go"), []byte("package secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, doc, stderr := review("-base", oldDir, "-diff", patch)
	header, _ := doc["header"].(map[string]any)
	refused, _ := header["refused"].(map[string]any)
	if code != 1 || refused["new"] != "patch-context-mismatch" || !strings.Contains(stderr, "file 1, diff line") ||
		strings.Contains(stderr, "secret") {
		t.Errorf("exit %d refused %v: %s", code, refused, stderr)
	}
	for _, args := range [][]string{{"-base", oldDir}, {"-diff", patch}, {"-base", oldDir, "-diff", patch, newDir}} {
		if code, _, _ := review(args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
}
