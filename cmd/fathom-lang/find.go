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
	"strings"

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

func treeSkipDisplay(skipped []linkSkip) []treeSkipWire { return view.TreeSkipDisplay(skipped) }

func cmdFind(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("find", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	root := flags.String("root", ".", "directory to read")
	kind := flags.String("kind", "", "only symbols with this canonical kind")
	dialect := flags.String("dialect", "", "only results from this dialect")
	max := flags.Int("max", findDefaultMax, "maximum number of matching symbols")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx = bounds(ctx)
	if flags.NArg() != 1 || flags.Arg(0) == "" {
		return usageError{errors.New("find needs one nonempty name pattern")}
	}
	if *max < 0 {
		return usageError{errors.New("-max must be zero or more")}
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
	report := view.ReadTree(ctx, tree, view.TreeOptions{
		Workers: 1, MaxEntries: limits.entries, MaxFiles: limits.files,
		MaxBytes: limits.bytes, MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	})
	found := view.Find(report, view.FindOptions{Pattern: pattern, Kind: *kind, Dialect: *dialect, Max: *max})
	writer := json.NewEncoder(out)
	for _, match := range found.Matches {
		if err := writer.Encode(match); err != nil {
			return err
		}
	}
	if err := writer.Encode(found.Summary); err != nil {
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
