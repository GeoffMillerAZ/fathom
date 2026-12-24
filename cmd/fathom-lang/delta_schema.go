package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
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
