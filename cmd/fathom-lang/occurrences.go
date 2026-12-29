package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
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

type occurrenceBriefRow struct {
	SchemaVersion int         `json:"schema_version"`
	Row           string      `json:"row"`
	Brief         bool        `json:"brief"`
	FilesRead     int         `json:"files_read"`
	FilesSkipped  int         `json:"files_skipped"`
	SkippedCounts []briefSkip `json:"skipped_counts"`
}

func cmdOccurrences(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("occurrences", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	root := flags.String("root", ".", "directory to read")
	of := flags.String("of", "", "PATH#NAME of one Go package level declaration")
	brief := flags.Bool("brief", false, "count the skipped files by reason (provisional)")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	file, name, found := "", "", false
	if i := strings.LastIndex(*of, "#"); i >= 0 {
		file, name, found = (*of)[:i], (*of)[i+1:], true
	}
	switch {
	case *of != "" && (flags.NArg() != 0 || !found || file == "" || name == ""):
		return usageError{errors.New("occurrences -of needs PATH#NAME and no name argument")}
	case *of != "":
	case flags.NArg() != 1 || flags.Arg(0) == "" || !utf8.ValidString(flags.Arg(0)):
		return usageError{errors.New("occurrences needs one nonempty UTF-8 name")}
	case strings.ContainsAny(flags.Arg(0), " \t()"):
		return usageError{errors.New("occurrences needs a name with no space, tab or bracket")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := treeLimits(ctx)
	options := view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	}
	var report view.OccurrenceTreeResult
	if *of == "" {
		report = view.ReadOccurrences(ctx, repo.FS(), flags.Arg(0), options)
	} else if report, err = view.ReadGoUses(ctx, repo.FS(), file, name, options); err != nil {
		return fmt.Errorf("occurrences -of: %w", err)
	}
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
	var summary any = occurrenceSummaryRow{
		SchemaVersion: schemaVersion, Row: "summary", FilesRead: report.FilesRead,
		FilesSkipped: len(report.Skipped), Skipped: treeSkipDisplay(report.Skipped),
	}
	if *brief {
		summary = occurrenceBriefRow{
			SchemaVersion: schemaVersion, Row: "summary", Brief: true, FilesRead: report.FilesRead,
			FilesSkipped: len(report.Skipped), SkippedCounts: briefTreeSkips(treeSkipDisplay(report.Skipped)),
		}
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
