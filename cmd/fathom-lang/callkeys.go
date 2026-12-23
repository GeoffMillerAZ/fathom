package main

import (
	"context"
	"errors"
	"flag"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var _ = registerVerb(verbRecord{
	Name:        "callkeys",
	Usage:       "  fathom-lang callkeys -table env [-root DIR]",
	Run:         cmdCallKeys,
	Schemas:     []string{"callkeys"},
	Provisional: true,
})

type callKeysReport struct {
	SchemaVersion int                  `json:"schema_version"`
	Table         string               `json:"table"`
	LookedFor     []view.CallKeyCallee `json:"looked_for"`
	Sites         []view.CallKeySite   `json:"sites"`
	FilesRead     int                  `json:"files_read"`
	FilesSkipped  int                  `json:"files_skipped"`
	Skipped       []treeSkipWire       `json:"skipped"`
}

// cmdCallKeys prints the call sites of one table. It exits 1 when a file the table reads was not read.
func cmdCallKeys(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("callkeys", flag.ContinueOnError)
	root := flags.String("root", ".", "directory to read")
	table := flags.String("table", "", "call table to read: env")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 0 || *table != "env" {
		return usageError{errors.New("callkeys needs -table env and no other argument")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := defaultTreeLimits()
	got, err := view.ReadCallKeys(ctx, repo.FS(), *table, view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: linksDeadline,
	})
	if err != nil {
		return err
	}
	if err := writeJSON(out, callKeysReport{
		SchemaVersion: schemaVersion, Table: got.Table, LookedFor: got.LookedFor, Sites: got.Sites,
		FilesRead: got.FilesRead, FilesSkipped: len(got.Skipped), Skipped: treeSkipDisplay(got.Skipped),
	}); err != nil {
		return err
	}
	for i, skip := range got.Skipped {
		if skip.Reason == view.SkipUnmeasuredDialect {
			continue
		}
		if err := treeReadExit(got.Skipped[i:i+1], "callkeys tree read incomplete; see skipped paths"); err != nil {
			return err
		}
	}
	return nil
}
