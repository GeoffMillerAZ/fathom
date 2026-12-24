package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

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
	// The calls are present with -calls.
	Calls     *[]view.CommandCall      `json:"calls,omitempty"`
	CallGaps  *[]view.CommandGap       `json:"call_gaps,omitempty"`
	Unmatched *[]view.UnmatchedCommand `json:"unmatched,omitempty"`
	// The changed tasks are present with -changed.
	Changed   *[]view.TaskChange  `json:"changed,omitempty"`
	AlwaysRun *[]view.CommandTask `json:"always_run,omitempty"`
}

var _ = registerVerb(verbRecord{
	Name:        "commands",
	Usage:       "  fathom-lang commands [-root DIR] [-calls] [-changed PATH]...",
	Schemas:     []string{"commands"},
	Provisional: true,
	Run:         cmdCommands,
})

func cmdCommands(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("commands", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	root := flags.String("root", ".", "directory to read")
	calls := flags.Bool("calls", false, "also say which command each CI step, package script, task, lefthook command, shell script and instruction file runs; "+
		"a file with no extension is read only under .githooks, .husky, .lefthook, scripts or bin with a sh or bash shebang. "+
		"Of Markdown only AGENTS.md, CLAUDE.md, GEMINI.md, README.md, CONTRIBUTING.md and agent rule files are read")
	var changed []string
	flags.Func("changed", "also say which tasks have this changed file in their sources; "+
		"a path relative to the root, which need not exist. Repeat it for more files", func(value string) error {
		if !utf8.ValidString(value) || !filepath.IsLocal(value) || slices.Contains(strings.Split(value, "/"), "..") || path.Clean(value) == "." {
			return errors.New("needs a file path inside the root, with no \"..\"")
		}
		changed = append(changed, path.Clean(value))
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	ctx = bounds(ctx)
	if flags.NArg() != 0 {
		return usageError{errors.New("commands takes no PATH")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := treeLimits(ctx)
	opts := view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	}
	var document commandsDocument
	var report view.CommandsReport
	if *calls {
		read := view.ReadCommandCalls(ctx, repo.FS(), opts)
		report = read.CommandsReport
		document.Calls, document.CallGaps, document.Unmatched = &read.Calls, &read.CallGaps, &read.Unmatched
	} else {
		report = view.ReadCommands(ctx, repo.FS(), opts)
	}
	document.SchemaVersion, document.KindsRead, document.Files = schemaVersion, report.KindsRead, report.Files
	document.Commands, document.NotRead, document.FilesRead = report.Commands, report.NotRead, report.FilesRead
	document.Skipped = treeSkipDisplay(report.Skipped)
	if len(changed) != 0 {
		tasks := report.ChangedTasks(changed)
		document.Changed, document.AlwaysRun = &tasks.Changed, &tasks.AlwaysRun
	}
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(document); err != nil {
		return err
	}
	for _, file := range report.Files {
		if file.Status == view.CommandFileUnknown {
			return errors.New("commands could not read a command file; see files" + stoppedBy(ctx, report.Skipped))
		}
	}
	for i := range report.Skipped {
		if err := treeReadExit(ctx, report.Skipped[i:i+1], "commands tree read incomplete; see skipped paths"); err != nil {
			return err
		}
	}
	return nil
}
