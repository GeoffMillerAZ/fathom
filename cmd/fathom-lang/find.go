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
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const findDefaultMax = 1000

type findSymbol struct {
	SchemaVersion int         `json:"schema_version"`
	Row           string      `json:"row"`
	Path          string      `json:"path"`
	Dialect       string      `json:"dialect"`
	Match         string      `json:"match"`
	Symbol        lang.Symbol `json:"symbol"`
}

type findSummary struct {
	SchemaVersion int        `json:"schema_version"`
	Row           string     `json:"row"`
	FilesRead     int        `json:"files_read"`
	FilesSkipped  int        `json:"files_skipped"`
	Truncated     bool       `json:"truncated"`
	Skipped       []linkSkip `json:"skipped"`
	// Unfit lists each file the search read and its -dialect filter admits
	// for which view.UnfitSyntax holds, with reason unfit-syntax, whether or
	// not -max cut the matches short (LX-53b N-D5). Its matches are printed,
	// but the reader may have missed declarations in it. Omitted when empty.
	Unfit []linkSkip `json:"unfit,omitempty"`
}

// findUnfitReason is the reason of an entry of the summary's unfit list.
const findUnfitReason = "unfit-syntax"

type treeSkipWire struct {
	linkSkip
	PathBytes []byte `json:"path_bytes,omitempty"`
}

func treeSkipDisplay(skipped []linkSkip) []treeSkipWire {
	var wire []treeSkipWire
	if skipped != nil {
		wire = make([]treeSkipWire, len(skipped))
	}
	for i, item := range skipped {
		wire[i].linkSkip = item
		if !utf8.ValidString(item.Path) {
			wire[i].Path = strconv.Quote(item.Path)
			wire[i].PathBytes = []byte(item.Path)
		}
	}
	return wire
}

// MarshalJSON keeps raw skip identity for names JSON cannot represent.
func (s findSummary) MarshalJSON() ([]byte, error) {
	type summary findSummary
	return json.Marshal(struct {
		summary
		Skipped []treeSkipWire `json:"skipped"`
		Unfit   []treeSkipWire `json:"unfit,omitempty"`
	}{summary(s), treeSkipDisplay(s.Skipped), treeSkipDisplay(s.Unfit)})
}

func cmdFind(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("find", flag.ContinueOnError)
	root := flags.String("root", ".", "directory to read")
	kind := flags.String("kind", "", "only symbols with this canonical kind")
	dialect := flags.String("dialect", "", "only results from this dialect")
	max := flags.Int("max", findDefaultMax, "maximum number of matching symbols")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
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
	limits := defaultTreeLimits()
	report := view.ReadTree(ctx, repo.FS(), view.TreeOptions{
		Workers: 1, MaxEntries: limits.entries, MaxFiles: limits.files,
		MaxBytes: limits.bytes, MaxFileBytes: limits.fileBytes, Timeout: linksDeadline,
	})
	files, skipped, filesRead := report.Files, report.Skipped, report.FilesRead
	writer := json.NewEncoder(out)
	// LX-53b N-D5: every flagged file the search reads and the filter admits,
	// listed whatever -max does to the matches.
	var unfit []linkSkip
	for _, file := range files {
		if findReads(file, *dialect) && view.UnfitSyntax(file.Result) {
			unfit = append(unfit, linkSkip{Path: file.Path, Reason: findUnfitReason})
		}
	}
	written, truncated := 0, false
more:
	for _, file := range files {
		if !findReads(file, *dialect) {
			continue
		}
		for _, sym := range file.Result.Symbols {
			if *kind != "" && sym.Canonical != *kind {
				continue
			}
			match := findNameMatch(pattern, sym.Name, glob)
			if match == "" {
				continue
			}
			if written == *max {
				truncated = true
				break more
			}
			if err := writer.Encode(findSymbol{schemaVersion, "symbol", file.Path, file.Result.Dialect, match, sym}); err != nil {
				return err
			}
			written++
		}
	}
	if err := writer.Encode(findSummary{schemaVersion, "summary", filesRead, len(skipped), truncated, skipped, unfit}); err != nil {
		return err
	}
	if len(unfit) != 0 {
		if treeReadExit(skipped, "") != nil {
			return errors.New("find tree read incomplete; see skipped and unfit paths")
		}
		return errors.New("find tree read incomplete; see unfit paths")
	}
	return treeReadExit(skipped, "find tree read incomplete; see skipped paths")
}

// findReads reports whether find reads the matches of file: a complete read
// that the -dialect filter admits. An incomplete or skipped read is listed
// under skipped by the tree read.
func findReads(file view.FileResult, dialect string) bool {
	if file.Result.Incomplete || file.Result.Skipped != "" {
		return false
	}
	return dialect == "" || file.Result.Dialect == dialect
}

func findNameMatch(pattern, name string, glob bool) string {
	switch {
	case glob:
		if ok, _ := path.Match(pattern, name); ok {
			return "glob"
		}
	case name == pattern:
		return "exact"
	case strings.HasPrefix(name, pattern):
		return "prefix"
	}
	return ""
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
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return nil, fmt.Errorf("opening tree root: %w", err)
	}
	return repo, nil
}
