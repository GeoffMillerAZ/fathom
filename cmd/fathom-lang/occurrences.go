package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type occurrenceFileRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	view.OccurrenceFile
}

type occurrenceSummaryRow struct {
	SchemaVersion int            `json:"schema_version"`
	Row           string         `json:"row"`
	FilesRead     int            `json:"files_read"`
	FilesSkipped  int            `json:"files_skipped"`
	Skipped       []treeSkipWire `json:"skipped"`
}

func cmdOccurrences(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("occurrences", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	root := flags.String("root", ".", "directory to read")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx = bounds(ctx)
	if flags.NArg() != 1 || flags.Arg(0) == "" || !utf8.ValidString(flags.Arg(0)) {
		return usageError{errors.New("occurrences needs one nonempty UTF-8 name")}
	}
	if strings.ContainsAny(flags.Arg(0), " \t()") {
		return usageError{errors.New("occurrences needs a name with no space, tab or bracket")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := treeLimits(ctx)
	report := view.ReadOccurrences(ctx, repo.FS(), flags.Arg(0), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	})
	writer := json.NewEncoder(out)
	for _, file := range report.Files {
		if len(file.Ranges) == 0 && len(file.Unknown) == 0 && file.CommentMatches == 0 && file.StringMatches == 0 {
			continue
		}
		row := occurrenceFileRow{SchemaVersion: schemaVersion, Row: "file", OccurrenceFile: file}
		if err := writer.Encode(row); err != nil {
			return err
		}
	}
	summary := occurrenceSummaryRow{
		SchemaVersion: schemaVersion, Row: "summary", FilesRead: report.FilesRead,
		FilesSkipped: len(report.Skipped), Skipped: treeSkipDisplay(report.Skipped),
	}
	if err := writer.Encode(summary); err != nil {
		return err
	}
	for i, skip := range report.Skipped {
		if skip.Reason == view.SkipUnmeasuredDialect || skip.Reason == view.SkipDottedName {
			continue
		}
		if err := treeReadExit(ctx, report.Skipped[i:i+1], "occurrences tree read incomplete; see skipped paths"); err != nil {
			return err
		}
	}
	return nil
}
