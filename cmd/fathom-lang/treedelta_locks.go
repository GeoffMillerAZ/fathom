package main

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// lockSection is what changed in the lockfiles of two trees. Unread names what was not read and could hold a
// lockfile, so a list of files with no such entry is all of them.
type lockSection struct {
	Files  []deps.LockfileDelta `json:"files"`
	Unread []view.TreeSkip      `json:"unread"`
}

// diffTreeLocks compares each lockfile the delta does not find equal, path by path. It reads the lockfiles itself,
// because their size limit is larger than the delta's.
func diffTreeLocks(oldPath, newPath string, delta view.DeltaResult) *lockSection {
	out := &lockSection{Files: []deps.LockfileDelta{}, Unread: []view.TreeSkip{}}
	unread := func(path, reason string) {
		out.Unread = append(out.Unread, view.TreeSkip{Path: path, Reason: reason})
	}
	var roots [2]*os.Root
	for i, side := range [2]struct{ path, refused string }{{oldPath, delta.Old.Refused}, {newPath, delta.New.Refused}} {
		if side.refused == "" {
			roots[i], side.refused = openDeltaRoot(side.path)
		}
		if side.refused != "" {
			unread(".", side.refused)
			continue
		}
		defer roots[i].Close()
	}
	// A refused root decides nothing, so no lockfile is new or gone.
	if len(out.Unread) > 0 {
		out.Unread = slices.Compact(out.Unread)
		return out
	}
	// present says which sides hold a path.
	present := map[string][2]bool{}
	mark := func(path string, old, cur bool) {
		if deps.LockfileFormat(path) != "" {
			was := present[path]
			present[path] = [2]bool{was[0] || old, was[1] || cur}
		}
	}
	for _, e := range delta.Entries {
		mark(e.Path, e.Old != nil, e.New != nil)
	}
	for _, m := range delta.Moves {
		mark(m.From, true, false)
		mark(m.To, false, true)
	}
	for _, r := range delta.Residuals {
		switch {
		case deps.LockfileFormat(r.Path) != "":
			mark(r.Path, true, true)
		case r.Reason != view.ResidualOversize:
			unread(r.Path, r.Reason)
		}
	}
	for _, side := range [2]view.DeltaRoot{delta.Old, delta.New} {
		for _, skip := range side.Skipped {
			if skip.Path != ".git" {
				unread(skip.Path, skip.Reason)
			}
		}
	}
	slices.SortFunc(out.Unread, func(a, b view.TreeSkip) int {
		return strings.Compare(a.Path+"\x00"+a.Reason, b.Path+"\x00"+b.Reason)
	})
	out.Unread = slices.Compact(out.Unread)

	paths := make([]string, 0, len(present))
	for path := range present {
		paths = append(paths, path)
	}
	slices.Sort(paths)
	for _, path := range paths {
		var src [2][]byte
		var reasons [2]string
		for i, root := range roots {
			side := [2]view.DeltaRoot{delta.Old, delta.New}[i]
			for _, skip := range side.Skipped {
				if path == skip.Path || (skip.Subtree && strings.HasPrefix(path, skip.Path+"/")) {
					reasons[i] = skip.Reason
					break
				}
			}
			if reasons[i] != "" {
				continue
			}
			if present[path][i] {
				src[i], reasons[i] = readLockFile(root, path)
			}
		}
		reason, side := reasons[0], "old"
		switch {
		case reasons[0] != "" && reasons[1] != "":
			side = "both"
		case reasons[1] != "":
			reason, side = reasons[1], "new"
		}
		switch {
		case reason != "":
			out.Files = append(out.Files, deps.LockfileDelta{Path: path, Format: deps.LockfileFormat(path), Unknown: reason, UnknownSide: side})
		case src[0] == nil && src[1] == nil:
		// An oversize residual can be the same bytes on both sides.
		case src[0] != nil && src[1] != nil && bytes.Equal(src[0], src[1]):
		default:
			out.Files = append(out.Files, deps.DiffLockfiles(path, src[0], src[1]))
		}
	}
	return out
}

// readLockFile reads one regular file of at most the lockfile limit. A file that is not there is nil with no reason.
func readLockFile(root *os.Root, path string) ([]byte, string) {
	info, err := root.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, ""
	case err != nil:
		return nil, "unreadable"
	case !info.Mode().IsRegular():
		return nil, "not-regular"
	}
	file, err := root.Open(path)
	if err != nil {
		return nil, "unreadable"
	}
	defer file.Close()
	if after, err := file.Stat(); err != nil || !os.SameFile(info, after) {
		return nil, "unreadable"
	}
	src, err := io.ReadAll(io.LimitReader(file, deps.MaxLockfileBytes+1))
	switch {
	case err != nil:
		return nil, "unreadable"
	case len(src) > deps.MaxLockfileBytes:
		return nil, deps.LockTooLarge
	}
	return src, ""
}
