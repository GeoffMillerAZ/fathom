package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// paths reads a node id as its endpoint: the answer is the same as for the
// plain path, byte for byte.
func TestGraphPathsNodeIDTargets(t *testing.T) {
	plain, _, code := runGraph(t, "paths", "-root", graphRoot, "py/c.py", "py/b.py")
	if code != 0 {
		t.Fatal(code)
	}
	byID, _, code := runGraph(t, "paths", "-root", graphRoot, "f:py/c.py", "f:py/b.py")
	if code != 0 {
		t.Fatalf("exit %d for node ids", code)
	}
	if byID != plain {
		t.Errorf("node id answer differs from the path answer:\n%s\nwant:\n%s", byID, plain)
	}
}

// A node id whose path is read, while the same spelling is also a read file,
// names two nodes: paths refuses it with exit 2 and does not pick one.
func TestGraphPathsNodeIDAmbiguousSpelling(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.py", "f:a.py"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, stderr, code := runGraph(t, "paths", "-root", root, "f:a.py", "a.py")
	if code != 2 || !strings.Contains(stderr, "ambiguous") {
		t.Errorf("exit %d, stderr %q: want exit 2 with an ambiguity message", code, stderr)
	}
	if _, _, code := runGraph(t, "paths", "-root", root, "a.py", "a.py"); code != 0 {
		t.Errorf("plain path exit %d, want 0", code)
	}
}

func TestGraphPathsNodeIDSymbols(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"plain.go", "a#b.go", "a%23b.go"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("package sample\nfunc A() {}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	query := func(t *testing.T, arg string) string {
		t.Helper()
		out, stderr, code := runGraph(t, "paths", "-root", root, "-kinds", "order", arg, arg)
		if code != 0 {
			t.Fatalf("%q: exit %d: %s", arg, code, stderr)
		}
		return out
	}
	for _, tc := range []struct{ path, id string }{
		{"plain.go", "s:plain.go#sample.A"},
		{"a#b.go", "s:a%23b.go#sample.A"},
		{"a%23b.go", "s:a%2523b.go#sample.A"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			plain := query(t, tc.path+"#sample.A")
			var got struct{ From string }
			if err := json.Unmarshal([]byte(plain), &got); err != nil || !strings.HasPrefix(got.From, tc.id+"~") {
				t.Fatalf("unexpected endpoint %q: %v", got.From, err)
			}
			for _, id := range []string{tc.id, got.From} {
				if query(t, id) != plain {
					t.Errorf("target %q did not resolve to %q", id, got.From)
				}
			}
		})
	}
}

func TestGraphPathsNodeIDExternal(t *testing.T) {
	root := t.TempDir()
	write := func(path, src string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/sample\n\ngo 1.25\n")
	write("a.go", "package sample\nimport \"fmt\"\nfunc A(){fmt.Println()}\n")
	query := func(arg string) (string, string, int) {
		return runGraph(t, "paths", "-root", root, "-kinds", "deps", "a.go", arg)
	}
	out, stderr, code := query("x:go:fmt")
	var report struct {
		To    string
		Found bool
	}
	if code != 0 || json.Unmarshal([]byte(out), &report) != nil || report.To != "x:go:fmt" || !report.Found {
		t.Errorf("external endpoint %+v, exit %d: %s", report, code, stderr)
	}
	if _, stderr, code := query("x:go:absent"); code != 2 || !strings.Contains(stderr, "external") {
		t.Errorf("absent external: exit %d: %s", code, stderr)
	}
	write("x:file.go", "package sample\n")
	if out, stderr, code := query("x:file.go"); code != 0 || !strings.Contains(out, `"f:x:file.go"`) {
		t.Errorf("literal file: exit %d: %s", code, stderr)
	}
}
