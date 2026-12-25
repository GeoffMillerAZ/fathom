package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// graphqlDeltaReport is the document of `delta -schema`.
type graphqlDeltaReport struct {
	SchemaVersion int    `json:"schema_version"`
	Path          string `json:"path"`
	view.GraphQLDiff
	BeforeError string `json:"before_error,omitempty"`
	AfterError  string `json:"after_error,omitempty"`
	Error       string `json:"error,omitempty"`
}

// readGraphQLDelta compares the two schema documents. A side that cannot be opened leaves the comparison unknown.
func readGraphQLDelta(ctx context.Context, root, shown string, input deltaInput) *graphqlDeltaReport {
	report := &graphqlDeltaReport{SchemaVersion: schemaVersion, Path: shown,
		GraphQLDiff: view.GraphQLDiff{State: view.GraphQLUnknown}}
	read := deltaDocumentReader(root, input)
	before, beforeError := read(input.Paths[0])
	after, afterError := read(input.Paths[1])
	report.BeforeError, report.AfterError = beforeError, afterError
	if beforeError == "" && afterError == "" {
		report.GraphQLDiff = view.DiffGraphQLSchema(ctx, before, after)
	}
	return report
}

// deltaDocumentReader reads one side of `delta -schema`: its bytes, or why they could not be read.
func deltaDocumentReader(root string, input deltaInput) func(string) ([]byte, string) {
	return func(path string) ([]byte, string) {
		if path == "-" {
			return input.Stdin, ""
		}
		file, seen, _ := resolvePath(root, path)
		if beforeRead != nil {
			beforeRead(seen)
		}
		if err := refuseLinkOut(root, file); err != nil {
			return nil, lang.PublicReadError(root, err).Error()
		}
		f, err := os.Open(file)
		if err != nil {
			return nil, lang.PublicReadError(root, err).Error()
		}
		defer f.Close()
		src, err := io.ReadAll(io.LimitReader(f, lang.DefaultMaxFileBytes+1))
		if err != nil {
			return nil, lang.PublicReadError(root, err).Error()
		}
		return src, ""
	}
}

// cueDeltaReport is the document of `delta -schema` on CUE files.
type cueDeltaReport struct {
	SchemaVersion int    `json:"schema_version"`
	Path          string `json:"path"`
	cue.SchemaDiff
	BeforeError string `json:"before_error,omitempty"`
	AfterError  string `json:"after_error,omitempty"`
	Error       string `json:"error,omitempty"`
}

// isCUEDelta says that the extension of the logical path or of either side is .cue.
func isCUEDelta(input deltaInput) bool {
	return slices.ContainsFunc([]string{input.Logical, input.Paths[0], input.Paths[1]},
		func(p string) bool { return filepath.Ext(p) == ".cue" })
}

// schemaFolders says that both sides are folders. One folder beside anything else is a usage error.
func schemaFolders(root string, input deltaInput) (bool, error) {
	var folders [2]bool
	for i, p := range input.Paths {
		if p == "-" {
			continue
		}
		file, _, _ := resolvePath(root, p)
		info, err := os.Stat(file)
		folders[i] = err == nil && info.IsDir()
	}
	if folders[0] != folders[1] {
		return false, usageError{errors.New("delta -schema takes two files or two folders")}
	}
	return folders[0], nil
}

// readCUEFolderDelta compares the packages of the two folders, read below the root only.
func readCUEFolderDelta(ctx context.Context, root, shown string, input deltaInput) *cueDeltaReport {
	report := &cueDeltaReport{SchemaVersion: schemaVersion, Path: shown,
		SchemaDiff: cue.SchemaDiff{State: cue.SchemaUnknown}}
	repo, err := os.OpenRoot(root)
	if err != nil {
		report.Error = "cannot open the root"
		return report
	}
	defer repo.Close()
	var dirs [2]string
	for i, p := range input.Paths {
		file, dir, _ := resolvePath(root, p)
		if beforeRead != nil {
			beforeRead(dir)
		}
		why := ""
		if err := refuseLinkOut(root, file); err != nil {
			why = lang.PublicReadError(root, err).Error()
		} else if !fs.ValidPath(dir) {
			why = "the folder is outside the root"
		}
		dirs[i] = dir
		if i == 0 {
			report.BeforeError = why
		} else {
			report.AfterError = why
		}
	}
	if report.BeforeError == "" && report.AfterError == "" {
		report.SchemaDiff = cue.DiffSchemaPackages(ctx, repo.FS(), repo.FS(), dirs[0], dirs[1], deps.CUEImports)
	}
	return report
}

// readCUEDelta compares the two CUE files. A side that cannot be opened leaves the comparison unknown.
func readCUEDelta(ctx context.Context, root, shown string, input deltaInput) *cueDeltaReport {
	report := &cueDeltaReport{SchemaVersion: schemaVersion, Path: shown,
		SchemaDiff: cue.SchemaDiff{State: cue.SchemaUnknown}}
	read := deltaDocumentReader(root, input)
	before, beforeError := read(input.Paths[0])
	after, afterError := read(input.Paths[1])
	report.BeforeError, report.AfterError = beforeError, afterError
	if beforeError == "" && afterError == "" {
		report.SchemaDiff = cue.DiffSchema(ctx, before, after)
	}
	return report
}
