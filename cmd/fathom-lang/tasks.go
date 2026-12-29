package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

type taskReport struct {
	SchemaVersion int               `json:"schema_version"`
	Tasks         []change.MaskTask `json:"tasks"`
	LeftOut       []change.LeftOut  `json:"left_out"`
	FilesRead     int               `json:"files_read"`
	Skipped       []treeSkipWire    `json:"skipped"`
}

var _ = registerVerb(verbRecord{
	Name:        "tasks",
	Usage:       "  fathom-lang tasks [-root DIR]",
	Schemas:     []string{"tasks"},
	Provisional: true,
	Run:         cmdLangTasks,
})

func cmdLangTasks(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("tasks", flag.ContinueOnError)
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
		return usageError{errors.New("tasks takes no arguments")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	limits := treeLimits(ctx)
	listed, err := change.ListMaskTasks(ctx, repo.FS(), change.TaskLimits{
		Entries: limits.entries, Files: limits.files, Bytes: limits.bytes, FileBytes: int64(limits.fileBytes),
	})
	if err != nil {
		return timeLimitError(ctx, err)
	}
	// A path is repository bytes. A row with one that is not UTF-8 cannot say
	// which file it means, so it is refused.
	for _, task := range listed.Tasks {
		if !utf8.ValidString(task.Path) {
			return errors.New("a task path is not UTF-8")
		}
	}
	for _, left := range listed.LeftOut {
		if !utf8.ValidString(left.Path) {
			return errors.New("a left-out path is not UTF-8")
		}
	}
	skipped := treeSkipDisplay(listed.Skipped)
	if skipped == nil {
		skipped = []treeSkipWire{}
	}
	if err := writeDocument(out, "tasks", taskReport{
		SchemaVersion: schemaVersion, Tasks: listed.Tasks, LeftOut: listed.LeftOut,
		FilesRead: listed.FilesRead, Skipped: skipped,
	}); err != nil {
		return err
	}
	return treeReadExit(ctx, listed.Skipped, "tasks tree read incomplete; see skipped paths")
}
