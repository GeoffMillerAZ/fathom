package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const mentionsUsage = `  fathom-lang mentions [-root DIR]

mentions prints one JSON line per inline code span of the .md and .markdown files, with the Go, Python and
TypeScript symbols the span may name. A span matches when its whole text, less a trailing call, is a name or a
dotted owner and name. Every match is a candidate. A span with none is unknown: not-a-name, no-symbol or
unread-code. The text of a span is not printed. The final row reports skips.`

type mentionRow struct {
	SchemaVersion int    `json:"schema_version"`
	Row           string `json:"row"`
	view.Mention
}

type mentionSummaryRow struct {
	SchemaVersion int            `json:"schema_version"`
	Row           string         `json:"row"`
	Mentions      int            `json:"mentions"`
	Candidate     int            `json:"candidate"`
	Unknown       int            `json:"unknown"`
	FilesRead     int            `json:"files_read"`
	FilesSkipped  int            `json:"files_skipped"`
	Skipped       []treeSkipWire `json:"skipped"`
}

var _ = registerVerb(verbRecord{
	Name:        "mentions",
	Usage:       mentionsUsage,
	Schemas:     []string{"mentions"},
	Provisional: true,
	Run:         cmdMentions,
})

func cmdMentions(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("mentions", flag.ContinueOnError)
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
		return usageError{errors.New("mentions takes no arguments")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := treeLimits(ctx)
	report := view.ResolveMentions(ctx, repo.FS(), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	})
	writer := json.NewEncoder(out)
	summary := mentionSummaryRow{
		SchemaVersion: schemaVersion, Row: "summary", Mentions: len(report.Mentions), FilesRead: report.FilesRead,
		FilesSkipped: len(report.Skipped), Skipped: treeSkipDisplay(report.Skipped),
	}
	for _, mention := range report.Mentions {
		if mention.Status == view.MentionCandidate {
			summary.Candidate++
		} else {
			summary.Unknown++
		}
		if err := writer.Encode(mentionRow{SchemaVersion: schemaVersion, Row: "mention", Mention: mention}); err != nil {
			return err
		}
	}
	if err := writer.Encode(summary); err != nil {
		return err
	}
	for i, skip := range report.Skipped {
		if skip.Reason == view.SkipUnmeasuredDialect {
			continue
		}
		if err := treeReadExit(ctx, report.Skipped[i:i+1], "mentions tree read incomplete; see skipped paths"); err != nil {
			return err
		}
	}
	return nil
}
