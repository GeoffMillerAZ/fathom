package supervise

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// This file is the overlay of serve: a tree the caller names, held in memory until the session ends. Provisional.

// overlayMethod is the built-in method that makes an overlay.
const overlayMethod = "overlay"

// Bound both the number of retained layers and their changed file contents.
// A session can retain up to one full patch's worth of bytes across all layers.
const (
	maxOverlays     = 64
	maxOverlayBytes = 256 << 20
)

type overlaySet struct {
	trees map[string]fs.FS
	bytes int
}

// keep never evicts a named tree. Replacing an existing digest with a new
// layer would let repeated edits grow the chain without adding a digest.
func (set *overlaySet) keep(digest string, tree fs.FS) bool {
	if set.trees[digest] != nil {
		return true
	}
	patch, ok := tree.(interface{ PatchBytes() int })
	if !ok || len(set.trees) >= maxOverlays {
		return false
	}
	size := patch.PatchBytes()
	if size > maxOverlayBytes-set.bytes {
		return false
	}
	set.trees[digest] = tree
	set.bytes += size
	return true
}

// OverlayChanges is what an overlay does to its base: either whole files and deletions, or one unified diff.
type OverlayChanges struct {
	Files  map[string][]byte `json:"files"`
	Delete []string          `json:"delete"`
	Diff   string            `json:"diff"`
}

// ApplyOverlay returns base with c applied, in memory. Nothing is written. Files and deletions become a diff, so
// every change is held to the rules of view.PatchTree. A refusal is a *view.PatchRefusal and applies nothing. The
// result reads unchanged files from base.
func ApplyOverlay(base fs.FS, c OverlayChanges) (fs.FS, error) {
	if c.Diff != "" {
		if len(c.Files) != 0 || len(c.Delete) != 0 {
			return nil, &view.PatchRefusal{Reason: view.PatchMalformed}
		}
		return view.PatchTree(base, []byte(c.Diff))
	}
	// An unchanged write has no diff section, so PatchTree alone cannot
	// catch every path named both for writing and for deletion.
	for _, name := range c.Delete {
		if _, written := c.Files[name]; written {
			return nil, &view.PatchRefusal{Reason: view.PatchNamedTwice}
		}
	}
	var diff bytes.Buffer
	for _, name := range slices.Sorted(maps.Keys(c.Files)) {
		if err := writeChange(&diff, base, name, c.Files[name], false); err != nil {
			return nil, err
		}
	}
	for _, name := range c.Delete {
		if err := writeChange(&diff, base, name, nil, true); err != nil {
			return nil, err
		}
	}
	if diff.Len() == 0 {
		return base, nil
	}
	return view.PatchTree(base, diff.Bytes())
}

// writeChange appends the diff section that replaces or deletes name. A write keeps the mode of the file it
// replaces. A symlink can be deleted and not written, since a write on disk would follow it.
func writeChange(diff *bytes.Buffer, base fs.FS, name string, data []byte, remove bool) error {
	refuse := func(reason string) error { return &view.PatchRefusal{Reason: reason} }
	if !fs.ValidPath(name) || name == "." {
		return refuse(view.PatchOutsideRoot)
	}
	var old []byte
	mode := ""
	info, err := fs.Lstat(base, name)
	switch {
	case err != nil: // nothing is there, or PatchTree says why a new file cannot be
		if remove {
			return refuse(view.PatchMissing)
		}
	case info.Mode().IsRegular():
		mode = "100644"
		if info.Mode().Perm()&0o100 != 0 {
			mode = "100755"
		}
		if info.Size() > view.PatchMaxBytes {
			return refuse(view.PatchTooLarge)
		}
		if old, err = fs.ReadFile(base, name); err != nil {
			return refuse(view.PatchUnreadable)
		}
	case info.Mode().Type() == fs.ModeSymlink && remove:
		target, err := fs.ReadLink(base, name)
		if err != nil {
			return refuse(view.PatchUnreadable)
		}
		mode, old = "120000", []byte(target)
	case info.IsDir() && !remove: // PatchTree refuses it unless the deletions empty it
	default:
		return refuse(view.PatchUnsupported)
	}
	if mode != "" && !remove && bytes.Equal(old, data) {
		return nil
	}
	a, b := strconv.Quote("a/"+name), strconv.Quote("b/"+name)
	fmt.Fprintf(diff, "diff --git %s %s\n", a, b)
	switch {
	case remove:
		fmt.Fprintf(diff, "deleted file mode %s\n", mode)
		b = "/dev/null"
	case mode == "":
		diff.WriteString("new file mode 100644\n")
		a = "/dev/null"
	}
	before, after := bytes.SplitAfter(old, []byte("\n")), bytes.SplitAfter(data, []byte("\n"))
	if len(before[len(before)-1]) == 0 {
		before = before[:len(before)-1]
	}
	if len(after[len(after)-1]) == 0 {
		after = after[:len(after)-1]
	}
	if len(before)+len(after) == 0 {
		return nil // an empty file is named by the headers alone
	}
	fmt.Fprintf(diff, "--- %s\n+++ %s\n@@ -%d,%d +%d,%d @@\n", a, b,
		min(1, len(before)), len(before), min(1, len(after)), len(after))
	for i, side := range [][][]byte{before, after} {
		for _, line := range side {
			diff.WriteByte("-+"[i])
			diff.Write(line)
			if !bytes.HasSuffix(line, []byte("\n")) {
				diff.WriteString("\n\\ No newline at end of file\n")
			}
		}
		if diff.Len() > view.PatchMaxBytes {
			return refuse(view.PatchTooLarge)
		}
	}
	return nil
}

type overlayKey struct{}

// OverlayTree is the overlay a ServeMethod was asked about, and nil when the request names the session's tree. A
// method must read this tree in place of its own, or refuse.
func OverlayTree(ctx context.Context) fs.FS {
	tree, _ := ctx.Value(overlayKey{}).(fs.FS)
	return tree
}

// overlayError is the refusal of a change that was not applied.
func overlayError(err error) *serveError {
	var refusal *view.PatchRefusal
	if errors.As(err, &refusal) {
		return refused(refusal.Reason)
	}
	return refused(view.PatchUnreadable)
}
