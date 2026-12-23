package compose

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestGraphVerbsTreeLimitsDisclosed(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.py", "b.py", "c.py", "d.py"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x = 1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	reader, _ := deps.New()
	limits := defaultLimits()
	limits.Files = 2
	tree, err := ReadTree(context.Background(), root, ReadOptions{Kinds: Kinds{Deps: true}, Limits: limits, Reader: reader})
	if err != nil {
		t.Fatal(err)
	}
	var reasons []string
	for _, s := range tree.Skipped {
		reasons = append(reasons, s.Path+":"+s.Reason)
	}
	if !slices.Equal(reasons, []string{"c.py:file-limit", "d.py:file-limit"}) {
		t.Fatalf("skipped %v", reasons)
	}
	if tree.FilesRead != 2 || len(tree.Skipped) == 0 {
		t.Errorf("files read %d, skipped %+v", tree.FilesRead, tree.Skipped)
	}
	b := BuildGraph(tree, Kinds{Deps: true}, lang0())
	// Unread files stop both directions, whether or not they are reached.
	r, _ := depgraph.Closure(b.g, []string{"f:a.py"}, depgraph.WalkOptions{Reverse: true})
	if r.Complete {
		t.Error("an unread tree file must make a reverse closure incomplete")
	}
	if b.reason("f:c.py", depgraph.Stop{Code: depgraph.StopNotRead}) != "file-limit" {
		t.Error("the stop reason names the limit")
	}
	// A byte limit.
	limits = defaultLimits()
	limits.Bytes = 12
	tree, _ = ReadTree(context.Background(), root, ReadOptions{Kinds: Kinds{Deps: true}, Limits: limits, Reader: reader})
	if len(tree.Skipped) != 2 || tree.Skipped[0].Reason != "byte-limit" {
		t.Errorf("byte limit skipped %+v", tree.Skipped)
	}
}

// A workspace refusal stays a stopper on a reverse walk.
func TestGraphStopWorkspaceRefusalIsInward(t *testing.T) {
	if !stopInward("unresolved-alias") {
		t.Error("unresolved-alias must stay a stopper on a reverse walk")
	}
}
