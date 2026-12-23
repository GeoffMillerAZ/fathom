package main

import (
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
