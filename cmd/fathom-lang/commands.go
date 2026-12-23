package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type commandsDocument struct {
	SchemaVersion int                      `json:"schema_version"`
	KindsRead     []string                 `json:"kinds_read"`
	Files         []view.CommandFile       `json:"files"`
	Commands      []view.Command           `json:"commands"`
	NotRead       []view.UnreadCommandFile `json:"not_read"`
	FilesRead     int                      `json:"files_read"`
	Skipped       []treeSkipWire           `json:"skipped"`
}

var _ = registerVerb(verbRecord{
	Name:        "commands",
	Usage:       "  fathom-lang commands [-root DIR]",
	Schemas:     []string{"commands"},
	Provisional: true,
	Run:         cmdCommands,
})

func cmdCommands(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("commands", flag.ContinueOnError)
	root := flags.String("root", ".", "directory to read")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("commands takes no PATH")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := defaultTreeLimits()
	report := view.ReadCommands(ctx, repo.FS(), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: linksDeadline,
	})
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(commandsDocument{
		SchemaVersion: schemaVersion, KindsRead: report.KindsRead, Files: report.Files, Commands: report.Commands,
		NotRead: report.NotRead, FilesRead: report.FilesRead, Skipped: treeSkipDisplay(report.Skipped),
	}); err != nil {
		return err
	}
	for _, file := range report.Files {
		if file.Status == view.CommandFileUnknown {
			return errors.New("commands could not read a command file; see files")
		}
	}
	for i := range report.Skipped {
		if err := treeReadExit(report.Skipped[i:i+1], "commands tree read incomplete; see skipped paths"); err != nil {
			return err
		}
	}
	return nil
}
