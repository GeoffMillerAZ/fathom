package main

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// TestTreeDeltaTreeDigests checks that treedelta prints the tree digest of
// each root, equal to lang.DigestTree of the same directory, and that a root
// it cannot open has no digest and says why.
func TestTreeDeltaTreeDigests(t *testing.T) {
	oldRoot := deltaTree(t, map[string]string{"a": "file:one", "run.sh": "exec:x"})
	newRoot := deltaTree(t, map[string]string{"a": "file:two", "run.sh": "exec:x"})
	report, code := runTreeDelta(t, oldRoot, newRoot)
	if code != 0 {
		t.Fatalf("exit %d, want 0 for a complete delta", code)
	}
	wantOld, err := lang.DigestTree(os.DirFS(oldRoot))
	if err != nil {
		t.Fatal(err)
	}
	wantNew, err := lang.DigestTree(os.DirFS(newRoot))
	if err != nil {
		t.Fatal(err)
	}
	if report.TreeDigests.Old.Digest != wantOld || report.TreeDigests.Old.Unknown != "" {
		t.Fatalf("old digest %+v, want %s", report.TreeDigests.Old, wantOld)
	}
	if report.TreeDigests.New.Digest != wantNew || report.TreeDigests.New.Unknown != "" {
		t.Fatalf("new digest %+v, want %s", report.TreeDigests.New, wantNew)
	}
	if wantOld == wantNew {
		t.Fatal("changed file left the two tree digests equal")
	}

	missing := t.TempDir() + "/missing"
	refused, code := runTreeDelta(t, missing, newRoot)
	if code != 1 {
		t.Fatalf("exit %d for a missing root, want 1", code)
	}
	if refused.TreeDigests.Old != (treeDigest{Unknown: "unreadable"}) {
		t.Fatalf("refused old side %+v, want unreadable", refused.TreeDigests.Old)
	}
	if refused.TreeDigests.New != (treeDigest{Unknown: "not-read"}) {
		t.Fatalf("unopened new side %+v, want not-read", refused.TreeDigests.New)
	}
}

// TestTreeDeltaTreeDigestsIgnoreRootGit checks that two roots differing only
// under the root .git entry, which the delta skips, have equal digests.
func TestTreeDeltaTreeDigestsIgnoreRootGit(t *testing.T) {
	oldRoot := deltaTree(t, map[string]string{"a": "file:one", ".git/index": "file:first"})
	newRoot := deltaTree(t, map[string]string{"a": "file:one", ".git/index": "file:second"})
	report, _ := runTreeDelta(t, oldRoot, newRoot)
	if report.Counts.Added+report.Counts.Removed+report.Counts.Changed != 0 {
		t.Fatalf("roots differing under .git are not equal: %+v", report.Counts)
	}
	if report.TreeDigests.Old.Digest == "" || report.TreeDigests.Old.Digest != report.TreeDigests.New.Digest {
		t.Fatalf("digests %+v differ under .git only", report.TreeDigests)
	}
}

// TestTreeDeltaTreeDigestsOversize checks that a root with an oversize residual
// names that residual as the digest's reason and digests nothing.
func TestTreeDeltaTreeDigestsOversize(t *testing.T) {
	oldRoot := deltaTree(t, map[string]string{"big": "file:x", "a": "file:one"})
	newRoot := deltaTree(t, map[string]string{"big": "file:x", "a": "file:two"})
	if err := os.Truncate(filepath.Join(oldRoot, "big"), lang.DefaultMaxFileBytes+1); err != nil {
		t.Fatal(err)
	}
	report, _ := runTreeDelta(t, oldRoot, newRoot)
	if got := report.TreeDigests.Old; got != (treeDigest{Unknown: view.ResidualOversize}) {
		t.Fatalf("old digest %+v, want unknown %s", got, view.ResidualOversize)
	}
	if got := report.TreeDigests.New; got.Digest == "" {
		t.Fatalf("new digest %+v, want a digest for a root with no residual", got)
	}
}

// TestTreeDeltaTreeDigestsFIFO checks that a FIFO, a residual the delta names
// not-regular, gives the digest that reason and not unreadable.
func TestTreeDeltaTreeDigestsFIFO(t *testing.T) {
	oldRoot := deltaTree(t, map[string]string{"a": "file:one"})
	newRoot := deltaTree(t, map[string]string{"a": "file:one"})
	if err := syscall.Mkfifo(filepath.Join(oldRoot, "pipe"), 0o644); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	report, _ := runTreeDelta(t, oldRoot, newRoot)
	var residual string
	for _, r := range report.Old.Residuals {
		if r.Path == "pipe" {
			residual = r.Reason
		}
	}
	if residual != view.ResidualNotRegular || report.TreeDigests.Old != (treeDigest{Unknown: residual}) {
		t.Fatalf("old digest %+v, residual reason %q", report.TreeDigests.Old, residual)
	}
}

// TestTreeDeltaTreeDigestsStops checks that the digest stops on an ended
// context with time-limit and on a spent byte budget with byte-limit.
func TestTreeDeltaTreeDigestsStops(t *testing.T) {
	root := deltaTree(t, map[string]string{"a": "file:0123456789"})
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if got := digestSide(cancelled, os.DirFS(root), view.DeltaRoot{}, 1<<20); got != (treeDigest{Unknown: "time-limit"}) {
		t.Fatalf("ended context gave %+v, want time-limit", got)
	}
	if got := digestSide(context.Background(), os.DirFS(root), view.DeltaRoot{}, 4); got != (treeDigest{Unknown: "byte-limit"}) {
		t.Fatalf("spent byte budget gave %+v, want byte-limit", got)
	}
}
