package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// treeDeltaReport is the treedelta output: the envelope version and the
// file-level delta of two roots.
type treeDeltaReport struct {
	SchemaVersion int `json:"schema_version"`
	view.DeltaResult
}

var errTreeDeltaIncomplete = errors.New("tree delta incomplete; see refused, skipped and residuals")

// cmdTreeDelta compares two directory trees file by file from bytes and
// modes only. It reads no version control, no network and no store.
func cmdTreeDelta(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("treedelta", flag.ContinueOnError)
	listUnchanged := flags.Bool("list-unchanged", false, "also list unchanged paths per root (test harness)")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 2 {
		return usageError{errors.New("treedelta takes OLD and NEW")}
	}
	result := treeDelta(ctx, flags.Arg(0), flags.Arg(1), *listUnchanged, 0)
	if err := writeJSON(out, treeDeltaReport{SchemaVersion: schemaVersion, DeltaResult: result}); err != nil {
		return err
	}
	if !result.Complete {
		return errTreeDeltaIncomplete
	}
	return nil
}

// treeDelta opens both roots and compares them; zero workers takes the
// default.
func treeDelta(ctx context.Context, oldPath, newPath string, listUnchanged bool, workers int) view.DeltaResult {
	oldRoot, reason := openDeltaRoot(oldPath)
	if reason != "" {
		return view.RefusedRoot("old", reason)
	}
	defer oldRoot.Close()
	newRoot, reason := openDeltaRoot(newPath)
	if reason != "" {
		return view.RefusedRoot("new", reason)
	}
	defer newRoot.Close()
	limits := defaultTreeLimits()
	return view.TreeDelta(ctx, oldRoot.FS(), newRoot.FS(), view.DeltaOptions{
		Tree: view.TreeOptions{
			Workers:      workers,
			MaxEntries:   limits.entries,
			MaxFiles:     limits.files,
			MaxBytes:     limits.bytes,
			MaxFileBytes: limits.fileBytes,
			Timeout:      linksDeadline,
		},
		ListUnchanged: listUnchanged,
	})
}

// openDeltaRoot opens a root that is a real directory, never a symlink.
func openDeltaRoot(name string) (*os.Root, string) {
	info, err := os.Lstat(name)
	switch {
	case err != nil:
		return nil, "unreadable"
	case !info.IsDir():
		return nil, "not-directory"
	}
	root, err := os.OpenRoot(name)
	if err != nil {
		return nil, "unreadable"
	}
	if after, err := root.Lstat("."); err != nil || !os.SameFile(info, after) || after.Mode()&fs.ModeSymlink != 0 {
		root.Close()
		return nil, "unreadable"
	}
	return root, ""
}
