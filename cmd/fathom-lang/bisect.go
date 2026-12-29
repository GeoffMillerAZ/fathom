package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/gittree"
)

const bisectUsage = `  fathom-lang bisect [-predicate pinned|exported] DIR...
  fathom-lang bisect [-predicate pinned|exported] -git DIR OLD..NEW

bisect reads the trees in the order given, one step each, and prints each step where a predicate flips. The
predicate pinned, the default, is: a workflow step or a base image is pinned to a commit or a digest. It reads
workflow files, action files and Dockerfiles. The predicate exported is: this name is part of the file's public
surface. It reads Go and Python files, a site is a path and a name, a name absent from a file read whole is no,
and a file with a syntax error or a computed __all__ is unknown. A name is not followed to another file, and each
of its flips says so. A step number counts from 0 in the directories as written. A flip is exact when at is
after+1, and a window otherwise. A step that gives no answer is listed in unknown and is never skipped.

With -git the steps are commits read from the object store of DIR, with no git binary: OLD as step 0, then its
first-parent chain up to NEW in parent order. steps holds their ids, and a flip names after_commit and at_commit.
OLD and NEW are full ids or ref names. A range that cannot be walked whole prints one refused row with its reason.`

type bisectSiteRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	change.Site
}

// bisectFlip is a flip that also names its commits.
type bisectFlip struct {
	change.Flip
	AfterCommit string `json:"after_commit"`
	AtCommit    string `json:"at_commit"`
}

// bisectCommitSiteRow is a site row of -git. Its Flips hide the ones of Site,
// and Unknown is repeated to keep the field order.
type bisectCommitSiteRow struct {
	bisectSiteRow
	Flips   []bisectFlip         `json:"flips"`
	Unknown []change.UnknownSpan `json:"unknown"`
}

type bisectRefusedRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	Reason        string `json:"reason"`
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
	repo := flags.String("git", "", "repository whose commit range OLD..NEW gives the steps")
	name := flags.String("predicate", "pinned", "pinned or exported")
	cache := treeCacheFlag(flags)
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := cache(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	dirs := flags.Args()
	if len(dirs) == 0 || slices.ContainsFunc(dirs, func(d string) bool { return d == "" || !utf8.ValidString(d) }) {
		return usageError{errors.New("bisect needs one or more directories")}
	}
	predicate := change.Pinned()
	switch *name {
	case predicate.Name:
	case change.Exported().Name:
		predicate = change.Exported()
	default:
		return usageError{errors.New("bisect -predicate is pinned or exported")}
	}
	writer := json.NewEncoder(out)
	var steps []change.Step
	var commits []string
	if *repo == "" {
		for _, dir := range dirs {
			steps = append(steps, change.Step{Label: dir, Tree: stepDir(dir)})
		}
	} else {
		oldRev, newRev, ok := strings.Cut(dirs[0], "..")
		if len(dirs) != 1 || !ok || oldRev == "" || newRev == "" || strings.HasPrefix(newRev, ".") {
			return usageError{errors.New("bisect -git needs one range OLD..NEW")}
		}
		chain, err := gittree.ListFirstParents(*repo, oldRev, newRev, gittree.Limits{})
		if err != nil {
			row := bisectRefusedRow{SchemaVersion: schemaVersion, Row: "refused", Reason: refusal(err)}
			if encodeErr := writer.Encode(row); encodeErr != nil {
				return encodeErr
			}
			return fmt.Errorf("bisect did not walk the range: %w", err)
		}
		commits = append([]string{chain.Old}, chain.Commits...)
		last := &openCommit{chain: chain}
		for _, id := range commits {
			steps = append(steps, change.Step{Label: id, Tree: stepCommit{last, id}})
		}
		dirs = commits
	}
	found := change.FindFlips(ctx, steps, predicate)
	summary := bisectSummaryRow{
		SchemaVersion: schemaVersion, Row: "summary", Predicate: predicate.Name, Steps: dirs, Sites: len(found.Sites),
		Gaps: len(found.Gaps), FilesRead: found.FilesRead, FilesReused: found.FilesReused,
	}
	for _, site := range found.Sites {
		summary.Flips += len(site.Flips)
		if err := writer.Encode(siteRow(site, commits)); err != nil {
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

// siteRow is the row of one site. With commits, each flip names its two.
func siteRow(site change.Site, commits []string) any {
	row := bisectSiteRow{SchemaVersion: schemaVersion, Row: "site", Site: site}
	if commits == nil {
		return row
	}
	flips := []bisectFlip{}
	for _, f := range site.Flips {
		flips = append(flips, bisectFlip{Flip: f, AfterCommit: commits[f.After], AtCommit: commits[f.At]})
	}
	row.Row = "commit-site"
	return bisectCommitSiteRow{bisectSiteRow: row, Flips: flips, Unknown: site.Unknown}
}

// stepCommit is one commit's tree. The steps share one open tree, the last one
// asked for, so memory does not grow with the range.
type stepCommit struct {
	last *openCommit
	id   string
}

type openCommit struct {
	chain *gittree.Chain
	id    string
	tree  *gittree.Tree
	err   error
}

func (s stepCommit) tree() (*gittree.Tree, error) {
	if s.last.id != s.id {
		s.last.id = s.id
		s.last.tree, s.last.err = s.last.chain.Open(s.id)
	}
	return s.last.tree, s.last.err
}

func (s stepCommit) Open(name string) (fs.File, error) {
	tree, err := s.tree()
	if err != nil {
		return nil, err
	}
	return tree.Open(name)
}

// ReadDir lists a submodule as a directory that does not list. A checkout has
// files there, so a walk must record it as unread and not pass over it.
func (s stepCommit) ReadDir(name string) ([]fs.DirEntry, error) {
	tree, err := s.tree()
	if err != nil {
		return nil, err
	}
	entries, err := tree.ReadDir(name)
	for i, e := range entries {
		if e.Type()&fs.ModeIrregular != 0 {
			entries[i] = submodule{e}
		}
	}
	return entries, err
}

type submodule struct{ fs.DirEntry }

func (submodule) IsDir() bool       { return true }
func (submodule) Type() fs.FileMode { return fs.ModeDir }

// refusal is the reason a range was not walked.
func refusal(err error) string {
	for _, r := range []struct {
		is     error
		reason string
	}{
		{gittree.ErrShallow, "shallow-boundary"},
		{gittree.ErrNotFirstParent, "old-not-on-chain"},
		{gittree.ErrReplaced, "replaced-history"},
		{gittree.ErrNotFound, "not-found"},
		{fs.ErrNotExist, "not-found"},
		{gittree.ErrLimit, "limit"},
		{gittree.ErrCorrupt, "corrupt"},
		{gittree.ErrUnsupported, "unsupported"},
	} {
		if errors.Is(err, r.is) {
			return r.reason
		}
	}
	return "unreadable"
}
