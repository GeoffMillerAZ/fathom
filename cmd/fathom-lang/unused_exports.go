package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"io/fs"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var _ = registerVerb(verbRecord{
	Name:        "unused-exports",
	Usage:       "  fathom-lang unused-exports [-root DIR]",
	Run:         cmdUnusedExports,
	Schemas:     []string{"unused-exports"},
	Provisional: true,
})

type unusedExportsReport struct {
	SchemaVersion int `json:"schema_version"`
	view.UnusedExportsResult
}

// cmdUnusedExports lists the exports of JavaScript and TypeScript modules that no file of the tree imports.
// It exits 1 when a script file was not read or parsed, also when the rest of the tree reads.
func cmdUnusedExports(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("unused-exports", flag.ContinueOnError)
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
		return usageError{errors.New("unused-exports takes no argument")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	limits := treeLimits(ctx)
	got, err := view.ReadUnusedExports(ctx, repo.FS(), view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	}, moduleResolver(repo.FS()))
	if err != nil {
		return err
	}
	if err := writeDocument(out, "unused-exports", unusedExportsReport{SchemaVersion: schemaVersion, UnusedExportsResult: got}); err != nil {
		return err
	}
	var skips []view.TreeSkip
	for _, gap := range got.Unknown {
		// These three were read in full.
		if gap.Reason != "commonjs" && gap.Reason != "no-javascript-module" && gap.Reason != "star-target" {
			skips = append(skips, view.TreeSkip{Path: gap.Path, Reason: gap.Reason})
		}
	}
	return treeReadExit(ctx, skips, "unused-exports tree read incomplete; see unknown"+stoppedBy(ctx, skips))
}

// moduleResolver resolves specifiers with the dependency reader.
func moduleResolver(repo fs.FS) view.ModuleResolver {
	return func(ctx context.Context, files []string) (map[string]map[string]string, error) {
		reader, err := deps.New()
		if err != nil {
			return nil, err
		}
		inputs := make([]deps.Input, len(files))
		for i, name := range files {
			inputs[i] = deps.Input{Path: name}
		}
		read, err := reader.ReadFiles(ctx, repo, inputs)
		if err != nil {
			return nil, err
		}
		out := map[string]map[string]string{}
		for _, file := range read {
			out[file.Path] = map[string]string{}
			for _, edge := range file.Edges {
				if edge.Resolution == deps.ResolvedFile {
					out[file.Path][edge.Raw] = edge.To
				}
			}
		}
		return out, nil
	}
}
