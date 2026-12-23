package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type roleFileRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	view.FileRole
}

func cmdRoles(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("roles", flag.ContinueOnError)
	root := flags.String("root", ".", "directory to read")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("roles takes no arguments; name the directory with -root")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := defaultTreeLimits()
	report := view.ClassifyFiles(ctx, repo.FS(), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: linksDeadline,
	})
	writer := json.NewEncoder(out)
	for _, file := range report.Files {
		if err := writer.Encode(roleFileRow{SchemaVersion: schemaVersion, Row: "file", FileRole: file}); err != nil {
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
	return treeReadExit(report.Skipped, "roles tree read incomplete; see skipped paths")
}
