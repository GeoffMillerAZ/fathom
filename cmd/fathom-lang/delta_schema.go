package main

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"

	"github.com/geoffmilleraz/fathom/pkg/lang"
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

// pathlessError drops the path an OS error carries, which holds the absolute root.
func pathlessError(err error) string {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err.Error()
	}
	return err.Error()
}

// readGraphQLDelta compares the two schema documents. A side that cannot be opened leaves the comparison unknown.
func readGraphQLDelta(ctx context.Context, root, shown string, input deltaInput) *graphqlDeltaReport {
	report := &graphqlDeltaReport{SchemaVersion: schemaVersion, Path: shown,
		GraphQLDiff: view.GraphQLDiff{State: view.GraphQLUnknown}}
	read := func(path string) ([]byte, string) {
		if path == "-" {
			return input.Stdin, ""
		}
		file, seen, _ := resolvePath(root, path)
		if beforeRead != nil {
			beforeRead(seen)
		}
		if err := refuseLinkOut(root, file); err != nil {
			return nil, pathlessError(err)
		}
		f, err := os.Open(file)
		if err != nil {
			return nil, pathlessError(err)
		}
		defer f.Close()
		src, err := io.ReadAll(io.LimitReader(f, lang.DefaultMaxFileBytes+1))
		if err != nil {
			return nil, pathlessError(err)
		}
		return src, ""
	}
	before, beforeError := read(input.Paths[0])
	after, afterError := read(input.Paths[1])
	report.BeforeError, report.AfterError = beforeError, afterError
	if beforeError == "" && afterError == "" {
		report.GraphQLDiff = view.DiffGraphQLSchema(ctx, before, after)
	}
	return report
}
