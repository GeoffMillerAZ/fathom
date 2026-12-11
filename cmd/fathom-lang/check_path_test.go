package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// F160-R3(P): check reaches a file through the door extract uses. For every
// spelling the two verbs name the same file or both report the same error.
func TestCheckAndExtractNameTheSameFile(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	write := func(name, src string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const clean, broken = "package p\nfunc Clean() {}\n", "package p\nfunc Broken( {\n"
	write("a.go", clean)
	write("x.go", clean)           // root/x.go is clean
	write("real/sub/x.go", broken) // the file a physical walk through the link would reach
	write("real/b.go", broken)
	write("locked/f.go", clean)
	if err := os.Symlink(filepath.Join(root, "real", "sub"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "a.go"), filepath.Join(root, "alias.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "outside.go"), []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "locked"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(filepath.Join(root, "locked"), 0o755) })
	unsearchable := os.Geteuid() != 0

	spellings := []struct {
		name, path string
		skip       bool
	}{
		{"relative", "a.go", false},
		{"dot relative", "./a.go", false},
		{"lexical parent", "real/../a.go", false},
		{"absolute", filepath.Join(root, "a.go"), false},
		{"absolute with parent step", filepath.Join(root, "real", "..", "a.go"), false},
		{"symlink", "alias.go", false},
		{"absolute symlink", filepath.Join(root, "alias.go"), false},
		{"outside absolute", filepath.Join(parent, "outside.go"), false},
		{"outside relative", filepath.Join("..", "outside.go"), false},
		{"regular file used as a directory", "a.go/../a.go", false},
		{"regular file used as a directory, missing target", "a.go/../absent.go", false},
		{"symlink then parent step", "link/../x.go", false},
		{"symlink then parent step, absolute", filepath.Join(root, "link", "..", "x.go"), false},
		{"missing", "absent.go", false},
		{"unsearchable directory", "locked/f.go", !unsearchable},
	}
	type row struct {
		Path, Error      string
		SyntaxErrorCount int `json:"syntax_error_count"`
		Dialect          string
		Result           *struct {
			SyntaxErrorCount int    `json:"syntax_error_count"`
			Dialect          string `json:"dialect"`
		}
	}
	// read flattens extract's nested result and check's flat row to one shape.
	read := func(t *testing.T, verb, path string) row {
		t.Helper()
		out, _, _ := runCmd(t, verb, "-root", root, path)
		var doc struct{ Files []row }
		if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.Files) != 1 {
			t.Fatalf("%s %q: %v: %s", verb, path, err, out)
		}
		f := doc.Files[0]
		if f.Result != nil {
			f.SyntaxErrorCount, f.Dialect = f.Result.SyntaxErrorCount, f.Result.Dialect
		}
		return f
	}
	for _, s := range spellings {
		t.Run(s.name, func(t *testing.T) {
			if s.skip {
				t.Skip("running as root: the directory is searchable")
			}
			ext, chk := read(t, "extract", s.path), read(t, "check", s.path)
			if ext.Path != chk.Path {
				t.Errorf("extract names %q, check names %q", ext.Path, chk.Path)
			}
			if ext.Error != chk.Error {
				t.Errorf("extract error %q, check error %q", ext.Error, chk.Error)
			}
			if ext.Error == "" && ext.SyntaxErrorCount != chk.SyntaxErrorCount {
				t.Errorf("extract read %d syntax errors, check read %d: not the same file", ext.SyntaxErrorCount, chk.SyntaxErrorCount)
			}
			if ext.Dialect != chk.Dialect && ext.Error == "" {
				t.Errorf("extract dialect %q, check dialect %q", ext.Dialect, chk.Dialect)
			}
			if strings.Contains(s.name, "symlink then parent") && ext.Error == "" && chk.SyntaxErrorCount != 0 {
				t.Errorf("check walked through the link physically: %+v", chk)
			}
		})
	}
}
