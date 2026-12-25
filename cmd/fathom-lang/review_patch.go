package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// reviewSource is one side of a review: a directory, a git tree, or base with a
// diff applied in memory. refused is why there is no such side.
type reviewSource struct {
	dir     string
	fsys    fs.FS
	base    *os.Root
	refused string
	refusal *view.PatchRefusal
}

// patchSource applies diff over the base directory.
func patchSource(base string, diff []byte) reviewSource {
	root, reason := openDeltaRoot(base)
	if reason != "" {
		// Comparing base with itself names the old side's refusal.
		return reviewSource{dir: base}
	}
	fsys, err := view.PatchTree(root.FS(), diff)
	var refusal *view.PatchRefusal
	switch {
	case errors.As(err, &refusal):
		root.Close()
		return reviewSource{refused: "patch-" + refusal.Reason, refusal: refusal}
	case err != nil:
		root.Close()
		return reviewSource{refused: "patch-" + view.PatchUnreadable}
	}
	return reviewSource{fsys: fsys, base: root}
}

func (s reviewSource) close() {
	if s.base != nil {
		s.base.Close()
	}
}

// gitSource is the tree of a revision of the repository at dir.
func gitSource(dir, rev string) reviewSource {
	side := openGitSide(dir)(rev)
	return reviewSource{fsys: side.fsys, refused: side.refused}
}

// open opens the side: its tree, or else its directory. The caller closes it.
func (s reviewSource) open() comparedTree {
	if s.fsys != nil {
		return comparedTree{fsys: s.fsys}
	}
	return openDirSide(s.dir)
}

// unknown is the provenance reason of a side that was never built.
func (s reviewSource) unknown() string { return s.refused }

// delta compares the OLD side with this NEW side.
func (s reviewSource) delta(ctx context.Context, old reviewSource) view.DeltaResult {
	if s.fsys == nil {
		return treeDelta(ctx, old.dir, s.dir, true, 0)
	}
	side := old.open()
	if side.refused != "" {
		return view.RefusedRoot("old", side.refused)
	}
	defer side.close()
	return view.TreeDelta(ctx, side.fsys, s.fsys, treeDeltaOptions(treeLimits(ctx), true, 0))
}

// readPatchFile reads the diff, one byte past the limit so PatchTree refuses
// an oversize one.
func readPatchFile(name string) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, fmt.Errorf("review: the -diff file is unreadable: %w", err)
	}
	defer f.Close()
	diff, err := io.ReadAll(io.LimitReader(f, view.PatchMaxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("review: the -diff file is unreadable: %w", err)
	}
	return diff, nil
}

// readSource reads one file of the tree under the byte budget.
func (t *reviewTree) readSource(name string) ([]byte, error) {
	if t.root != nil {
		return t.budget.readFile(t.root, name)
	}
	info, err := fs.Lstat(t.fsys, name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("expected regular file")
	}
	if info.Size() > min(t.budget.remaining, t.budget.perFile) {
		if t.budget.remaining < t.budget.perFile {
			return nil, errLinksByteLimit
		}
		return nil, errPathFilterSize
	}
	f, err := t.fsys.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return t.budget.read(f, func() (int64, error) { return info.Size(), nil })
}

// fsClassTree reads the fileclass rule files of a patched tree.
type fsClassTree struct{ fsys fs.FS }

func (t fsClassTree) Head(rel string, limit int) ([]byte, bool, error) {
	info, err := fs.Lstat(t.fsys, rel)
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, errors.New("not a regular file")
	}
	f, err := t.fsys.Open(rel)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, false, err
	}
	return data[:min(len(data), limit)], len(data) > limit, nil
}
