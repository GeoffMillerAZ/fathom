package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// segmentVersion is the schema_version of segment's output. Provisional (CH-D6).
const segmentVersion = 1

// segmentFile is one entry of segment's output. Segment is null when the file could not be read.
type segmentFile struct {
	Path    string             `json:"path"`
	Error   string             `json:"error"`
	Segment *view.Segmentation `json:"segment"`
}

// cmdSegment partitions each PATH into header, symbol and gap regions (view.SegmentFile). It reads on window's
// read path, so the offsets and the symbols come from the same bytes.
func cmdSegment(ctx context.Context, args []string, out io.Writer) error {
	fs := flag.NewFlagSet("segment", flag.ContinueOnError)
	root := fs.String("root", ".", "directory the PATH arguments are relative to")
	deadline := fs.Duration("deadline", lang.DefaultReadDeadline, "the time one file's read may take; it may only be lowered")
	maxMemory := fs.String("max-memory", defaultMaxMemory, "the memory the supervised child may hold, such as 512MiB or 4GiB")
	inProcess := fs.Bool("in-process", false, "read in this process, with no supervised child")
	if err := fs.Parse(args); err != nil {
		return parseError(err)
	}
	if *deadline <= 0 || *deadline > lang.DefaultReadDeadline {
		return usageError{fmt.Errorf("-deadline %v must be above 0 and at most %v", *deadline, lang.DefaultReadDeadline)}
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	if fs.NArg() == 0 {
		return usageError{errors.New("segment needs at least one PATH")}
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	cfg := readConfig{deadline: *deadline, segment: true}
	var files []windowEntry
	var unreadable bool
	if *inProcess {
		files, unreadable, err = windowInProcess(ctx, cfg, rootAbs, fs.Args())
	} else {
		ctx, stop := supervisedInterrupt(ctx)
		files, unreadable, err = windowSupervised(ctx, cfg, rootAbs, memory, fs.Args())
		stop()
	}
	if err != nil {
		return err
	}
	entries := make([]segmentFile, 0, len(files))
	for _, f := range files {
		e := segmentFile{Path: f.Path, Error: f.Error}
		if f.Result != nil {
			e.Segment = f.Result.Segment
		}
		if e.Segment == nil && e.Error == "" {
			e.Error = "no result"
		}
		unreadable = unreadable || e.Error != ""
		entries = append(entries, e)
	}
	if err := writeDocument(out, "segment", struct {
		SchemaVersion int           `json:"schema_version"`
		Files         []segmentFile `json:"files"`
	}{segmentVersion, entries}); err != nil {
		return err
	}
	if unreadable {
		return errUnreadable
	}
	return nil
}
