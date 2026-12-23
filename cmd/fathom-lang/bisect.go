package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"io/fs"
	"os"
	"slices"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

const bisectUsage = `  fathom-lang bisect DIR...

bisect reads the trees in the order given, one step each, and prints each step where a predicate flips. The
predicate is pinned: a workflow step or a base image is pinned to a commit or a digest. It reads workflow files,
action files and Dockerfiles. A step number counts from 0 in the directories as written. A flip is exact when at is
after+1, and a window otherwise. A step that gives no answer is listed in unknown and is never skipped.`

type bisectSiteRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	change.Site
}

type bisectGapRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	change.Gap
}

type bisectSummaryRow struct {
	SchemaVersion int      `json:"schema_version"`
	Row           string   `json:"row"`
	Predicate     string   `json:"predicate"`
	Steps         []string `json:"steps"`
	Sites         int      `json:"sites"`
	Flips         int      `json:"flips"`
	Gaps          int      `json:"gaps"`
	FilesRead     int      `json:"files_read"`
	FilesReused   int      `json:"files_reused"`
}

var _ = registerVerb(verbRecord{
	Name:        "bisect",
	Usage:       bisectUsage,
	Schemas:     []string{"bisect"},
	Provisional: true,
	Run:         cmdBisect,
})

// stepDir is one step's directory. It holds no open handle between calls, so
// the number of steps is not bounded by the number of open files.
type stepDir string

func (d stepDir) Open(name string) (fs.File, error) {
	root, err := os.OpenRoot(string(d))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.FS().Open(name)
}

func cmdBisect(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("bisect", flag.ContinueOnError)
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	dirs := flags.Args()
	if len(dirs) == 0 || slices.ContainsFunc(dirs, func(d string) bool { return d == "" || !utf8.ValidString(d) }) {
		return usageError{errors.New("bisect needs one or more directories")}
	}
	steps := make([]change.Step, len(dirs))
	for i, dir := range dirs {
		steps[i] = change.Step{Label: dir, Tree: stepDir(dir)}
	}
	predicate := change.Pinned()
	found := change.FindFlips(ctx, steps, predicate)
	writer := json.NewEncoder(out)
	summary := bisectSummaryRow{
		SchemaVersion: schemaVersion, Row: "summary", Predicate: predicate.Name, Steps: dirs, Sites: len(found.Sites),
		Gaps: len(found.Gaps), FilesRead: found.FilesRead, FilesReused: found.FilesReused,
	}
	for _, site := range found.Sites {
		summary.Flips += len(site.Flips)
		if err := writer.Encode(bisectSiteRow{SchemaVersion: schemaVersion, Row: "site", Site: site}); err != nil {
			return err
		}
	}
	unopened := false
	for _, gap := range found.Gaps {
		unopened = unopened || gap.Path == "."
		if err := writer.Encode(bisectGapRow{SchemaVersion: schemaVersion, Row: "gap", Gap: gap}); err != nil {
			return err
		}
	}
	if err := writer.Encode(summary); err != nil {
		return err
	}
	if unopened {
		return errors.New("bisect could not read a step; see the gap rows")
	}
	return nil
}
