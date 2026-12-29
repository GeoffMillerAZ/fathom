package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const findDefaultMax = 1000

// findSymbol and findSummary are find's rows, built by pkg/lang/view.
type (
	findSymbol   = view.FindSymbolRow
	findSummary  = view.FindSummaryRow
	treeSkipWire = view.TreeSkipWire
)

type findBriefRow struct {
	SchemaVersion int         `json:"schema_version"`
	Row           string      `json:"row"`
	Brief         bool        `json:"brief"`
	FilesRead     int         `json:"files_read"`
	FilesSkipped  int         `json:"files_skipped"`
	Truncated     bool        `json:"truncated"`
	SkippedCounts []briefSkip `json:"skipped_counts"`
	UnfitCounts   []briefSkip `json:"unfit_counts,omitempty"`
}

func treeSkipDisplay(skipped []linkSkip) []treeSkipWire { return view.TreeSkipDisplay(skipped) }

func cmdFind(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("find", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	jobs := treeJobsFlag(flags)
	root := flags.String("root", ".", "directory to read")
	kind := flags.String("kind", "", "only symbols with this canonical kind")
	dialect := flags.String("dialect", "", "only results from this dialect")
	max := flags.Int("max", findDefaultMax, "maximum number of matching symbols")
	brief := flags.Bool("brief", false, "count the skipped and unfit files by reason (provisional)")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	ctx = jobs(ctx)
	if flags.NArg() != 1 || flags.Arg(0) == "" {
		return usageError{errors.New("find needs one nonempty name pattern")}
	}
	if *max < 0 {
		return usageError{errors.New("-max must be zero or more")}
	}
	if err := refuseFindFilter(*kind, *dialect); err != nil {
		return err
	}
	pattern := flags.Arg(0)
	glob := strings.ContainsAny(pattern, "*?[\\")
	if glob {
		if _, err := path.Match(pattern, "symbol"); err != nil {
			return usageError{fmt.Errorf("invalid find pattern: %w", err)}
		}
	}

	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := treeLimits(ctx)
	tree := supervise.OverlayTree(ctx)
	if tree == nil {
		tree = repo.FS()
	}
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return err
	}
	ctx, stop := supervisedInterrupt(ctx)
	defer stop()
	children := parallelTreeRead(ctx, treeJobs(ctx), memory)
	defer children.close()
	// ReadTree admits the files in path order and keeps at most as many waiting as it has workers.
	report := view.ReadTree(ctx, tree, view.TreeOptions{
		Workers: treeJobs(ctx), Read: children.extract, MaxEntries: limits.entries, MaxFiles: limits.files,
		MaxBytes: limits.bytes, MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	})
	found := view.Find(report, view.FindOptions{Pattern: pattern, Kind: *kind, Dialect: *dialect, Max: *max})
	writer := json.NewEncoder(out)
	for _, match := range found.Matches {
		if err := writer.Encode(match); err != nil {
			return err
		}
	}
	var summary any = found.Summary
	if *brief {
		s := found.Summary
		summary = findBriefRow{
			SchemaVersion: s.SchemaVersion, Row: s.Row, Brief: true, FilesRead: s.FilesRead,
			FilesSkipped: s.FilesSkipped, Truncated: s.Truncated,
			SkippedCounts: briefTreeSkips(treeSkipDisplay(s.Skipped)), UnfitCounts: briefTreeSkips(treeSkipDisplay(s.Unfit)),
		}
	}
	if err := writer.Encode(summary); err != nil {
		return err
	}
	skipped, unfit := found.Summary.Skipped, found.Summary.Unfit
	if len(unfit) != 0 {
		if treeReadExit(ctx, skipped, "") != nil {
			return errors.New("find tree read incomplete; see skipped and unfit paths")
		}
		return errors.New("find tree read incomplete; see unfit paths")
	}
	return treeReadExit(ctx, skipped, "find tree read incomplete; see skipped paths")
}

// refuseFindFilter refuses a -kind or -dialect value that no symbol can carry.
func refuseFindFilter(kind, dialect string) error {
	if kinds := extractor.CanonicalKinds(); kind != "" && !slices.Contains(kinds, kind) {
		return usageError{fmt.Errorf("-kind %q: choose one of %v", kind, kinds)}
	}
	if dialect == "" {
		return nil
	}
	reader, err := lang.New()
	if err != nil {
		return err
	}
	defer reader.Close()
	var ids []string
	for _, d := range reader.Dialects() {
		ids = append(ids, d.ID)
	}
	if !slices.Contains(ids, dialect) {
		slices.Sort(ids)
		return usageError{fmt.Errorf("-dialect %q: choose one of %v", dialect, ids)}
	}
	return nil
}

func openTreeRoot(root string) (*os.Root, error) {
	written := root
	if written != "" {
		// Ask the operating system for a directory during path resolution.
		// Opening an idle FIFO before checking its mode can block.
		written += string(filepath.Separator)
	}
	repo, err := os.OpenRoot(written)
	if err != nil {
		return nil, fmt.Errorf("opening tree root: %w", lang.PublicReadError(root, err))
	}
	return repo, nil
}
