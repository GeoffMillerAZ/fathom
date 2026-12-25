package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang/gittree"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// extractTree names the tree extract -git read.
type extractTree struct {
	treeDigest
}

// gitDigest is the tree digest and verified git tree id of tree. A tree with an
// entry the digest cannot read, such as a submodule, has unknown in its place.
func gitDigest(ctx context.Context, tree *gittree.Tree) extractTree {
	got := digestSide(ctx, tree, view.DeltaRoot{}, treeLimits(ctx).bytes)
	got.GitTree = tree.TreeID()
	return extractTree{got}
}

// gitReason is the refusal code of a repository read that failed.
func gitReason(err error) string {
	switch {
	case errors.Is(err, gittree.ErrCorrupt):
		return "git-corrupt"
	case errors.Is(err, gittree.ErrLimit):
		return "git-limit"
	case errors.Is(err, gittree.ErrNotFound):
		return "git-not-found"
	case errors.Is(err, gittree.ErrUnsupported), errors.Is(err, gittree.ErrShallow), errors.Is(err, gittree.ErrReplaced):
		return "git-unsupported"
	}
	return "unreadable"
}

// readGitOne is readOne for a path of a git tree.
func readGitOne(ctx context.Context, r fileReader, tree *gittree.Tree, sibs []string, p string) (fileResult, error) {
	name := path.Clean(filepath.ToSlash(p))
	if beforeRead != nil {
		beforeRead(name)
	}
	src, err := tree.ReadFile(name)
	if err != nil {
		return fileResult{Path: name, Error: gitReason(err)}, nil
	}
	got, _, err := extractSource(ctx, r, "", name, name, src, sibs)
	return got, err
}

// walkTree lists every regular file of a tree, sorted, to at most maxWalk files.
func walkTree(tree fs.FS) ([]string, error) {
	var out []string
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		if len(out) >= maxWalk {
			return fmt.Errorf("-walk: more than %d files in the tree; give -siblings instead", maxWalk)
		}
		out = append(out, name)
		return nil
	})
	slices.Sort(out)
	return out, err
}

// readTreeFile is readFile for a tree that is not a directory.
func (b *linkByteBudget) readTreeFile(tree fs.FS, name string) ([]byte, error) {
	info, err := fs.Lstat(tree, name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("expected regular tree file")
	}
	if info.Size() > min(b.remaining, b.perFile) {
		if b.remaining < b.perFile {
			return nil, errLinksByteLimit
		}
		return nil, errPathFilterSize
	}
	f, err := tree.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return b.read(f, func() (int64, error) { return info.Size(), nil })
}
