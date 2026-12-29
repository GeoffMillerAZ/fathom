package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type licenceFileRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	view.LicenceFile
}

type licenceSummaryRow struct {
	SchemaVersion   int            `json:"schema_version"`
	Row             string         `json:"row"`
	SPDXListVersion string         `json:"spdx_list_version"`
	FilesRead       int            `json:"files_read"`
	FilesSkipped    int            `json:"files_skipped"`
	Skipped         []treeSkipWire `json:"skipped"`
}

var _ = registerVerb(verbRecord{
	Name:        "licences",
	Usage:       "  fathom-lang licences [-root DIR]",
	Schemas:     []string{"licences"},
	Provisional: true,
	Run:         cmdLicences,
})

func cmdLicences(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("licences", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	root := flags.String("root", ".", "directory to read")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("licences takes no arguments")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := treeLimits(ctx)
	report := view.ReadLicences(ctx, repo.FS(), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	})
	writer := json.NewEncoder(out)
	for _, file := range report.Files {
		if err := writer.Encode(licenceFileRow{SchemaVersion: schemaVersion, Row: "file", LicenceFile: file}); err != nil {
			return err
		}
	}
	summary := licenceSummaryRow{
		SchemaVersion: schemaVersion, Row: "summary", SPDXListVersion: report.SPDXListVersion,
		FilesRead: report.FilesRead, FilesSkipped: len(report.Skipped), Skipped: treeSkipDisplay(report.Skipped),
	}
	if err := writer.Encode(summary); err != nil {
		return err
	}
	return treeReadExit(ctx, report.Skipped, "licences tree read incomplete; see skipped paths")
}
