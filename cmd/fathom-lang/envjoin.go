package main

import (
	"context"
	"errors"
	"flag"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var _ = registerVerb(verbRecord{
	Name:        "envjoin",
	Usage:       "  fathom-lang envjoin [-root DIR]",
	Run:         cmdEnvJoin,
	Schemas:     []string{"envjoin"},
	Provisional: true,
})

type envJoinReport struct {
	SchemaVersion   int                  `json:"schema_version"`
	Strategy        string               `json:"strategy"`
	LookedFor       []view.CallKeyCallee `json:"looked_for"`
	Keys            []view.EnvKey        `json:"keys"`
	Gaps            []view.EnvGap        `json:"gaps"`
	WritersWithheld int                  `json:"writers_withheld"`
	FilesRead       int                  `json:"files_read"`
}

// cmdEnvJoin joins the environment keys the manifests write and the code reads.
// It exits 1 when a source file or a manifest was not read.
func cmdEnvJoin(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("envjoin", flag.ContinueOnError)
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
		return usageError{errors.New("envjoin takes no argument")}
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
	tree := view.ReadEnvTree(ctx, repo.FS(), opts)
	reads, err := view.ReadCallKeys(ctx, repo.FS(), "env", opts)
	if err != nil {
		return err
	}
	reader, err := deps.New()
	if err != nil {
		return err
	}
	got := view.JoinEnvKeys(tree, reads, compose.EnvPrograms(ctx, repo.FS(), tree.Files, reader))
	if err := writeDocument(out, "envjoin", envJoinReport{
		SchemaVersion: schemaVersion, Strategy: got.Strategy, LookedFor: reads.LookedFor, Keys: got.Keys,
		Gaps: got.Gaps, WritersWithheld: got.WritersWithheld, FilesRead: tree.FilesRead,
	}); err != nil {
		return err
	}
	for _, gap := range got.Gaps {
		if gap.Reason == "source-unread" || gap.Reason == "manifest-unread" {
			return treeReadExit(ctx, []view.TreeSkip{{Path: gap.Path, Reason: "unreadable"}}, "envjoin tree read incomplete; see gaps"+stoppedBy(ctx, tree.Skipped))
		}
	}
	return nil
}
