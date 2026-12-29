package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/cue"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type deltaInput struct {
	Paths   [2]string
	Logical string
	Stdin   []byte
	Schema  bool
	Params  bool
	Folders bool // -schema over two CUE folders
}

type deltaReport struct {
	SchemaVersion int `json:"schema_version"`
	view.DeltaDoc
	Parameters  *view.PythonParameterDoc `json:"parameters,omitempty"`
	BeforeError string                   `json:"before_error,omitempty"`
	AfterError  string                   `json:"after_error,omitempty"`
	Error       string                   `json:"error,omitempty"`
}

type deltaChildResult struct {
	Report    deltaReport         `json:"report"`
	Schema    *graphqlDeltaReport `json:"schema,omitempty"`
	CUE       *cueDeltaReport     `json:"cue,omitempty"`
	Abandoned bool                `json:"abandoned"`
}

func cmdDelta(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("delta", flag.ContinueOnError)
	root := fs.String("root", ".", "directory the paths are relative to")
	logical := fs.String("path", "", "logical path for stdin")
	schema := fs.Bool("schema", false, "compare two GraphQL schema documents, two CUE files or two CUE folders")
	parameters := fs.Bool("parameters", false, "also compare the parameters of Python, JavaScript and TypeScript functions")
	child := fs.Bool("supervised-child", false, "run as the supervised child (internal)")
	if err := fs.Parse(args); err != nil {
		return parseError(err)
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return err
	}
	if *child {
		return runDeltaChild(ctx, rootAbs, memory, in, unredacted(out))
	}
	if *schema && *parameters {
		return usageError{errors.New("use -schema or -parameters, not both")}
	}
	if fs.NArg() != 2 {
		return usageError{errors.New("delta needs OLD and NEW")}
	}
	old, new := fs.Arg(0), fs.Arg(1)
	fromStdin := old == "-" || new == "-"
	if (old == "-" && new == "-") || fromStdin != (*logical != "") {
		return usageError{errors.New("use -path with exactly one stdin snapshot")}
	}
	input := deltaInput{Paths: [2]string{old, new}, Logical: new, Schema: *schema, Params: *parameters}
	if fromStdin {
		input.Logical = *logical
		input.Stdin, err = io.ReadAll(io.LimitReader(in, lang.DefaultMaxFileBytes+1))
		if err != nil {
			return fmt.Errorf("reading stdin: %w", err)
		}
	}
	if *schema {
		if input.Folders, err = schemaFolders(rootAbs, input); err != nil {
			return err
		}
	}
	_, shown, _ := resolvePath(rootAbs, input.Logical)
	payload, err := json.Marshal(input)
	if err != nil {
		return err
	}
	sup := &supervisor[*deltaChildResult]{
		root: rootAbs, deadline: lang.DefaultReadDeadline, memory: memory,
		task: task[*deltaChildResult]{
			childArgs: func(root string, _ uint64) []string {
				return []string{"delta", "-supervised-child", "-root", root}
			},
			killed: func(path, reason string) entry[*deltaChildResult] {
				report := deltaReport{SchemaVersion: schemaVersion, Error: reason,
					DeltaDoc: view.DeltaDoc{Path: path, Partial: true, Entries: []view.DeltaDocEntry{}, Residuals: []view.DeltaDocResidual{}}}
				result := &deltaChildResult{Report: report}
				if input.Schema && (input.Folders || isCUEDelta(input)) {
					result.CUE = &cueDeltaReport{SchemaVersion: schemaVersion, Path: path, Error: reason,
						SchemaDiff: cue.SchemaDiff{State: cue.SchemaUnknown}}
				} else if input.Schema {
					result.Schema = &graphqlDeltaReport{SchemaVersion: schemaVersion, Path: path, Error: reason,
						GraphQLDiff: view.GraphQLDiff{State: view.GraphQLUnknown}}
				}
				return entry[*deltaChildResult]{Path: path, Result: result}
			},
			abandoned: func(result entry[*deltaChildResult]) bool {
				return result.Result != nil && result.Result.Abandoned
			},
		},
	}
	defer sup.stop()
	result, err := sup.readInput(ctx, string(payload), shown)
	if err != nil {
		return err
	}
	if result.Result == nil {
		return errors.New("the delta reader answered without a result")
	}
	if s := result.Result.Schema; s != nil {
		if err := writeDocument(out, "delta-graphql", s); err != nil {
			return err
		}
		if s.State != view.GraphQLCompared {
			return errUnreadable
		}
		return nil
	}
	if c := result.Result.CUE; c != nil {
		if err := writeDocument(out, "delta-cue", c); err != nil {
			return err
		}
		if c.State != cue.SchemaCompared {
			return errUnreadable
		}
		return nil
	}
	report := result.Result.Report
	if err := writeDocument(out, "delta", report); err != nil {
		return err
	}
	if report.BeforeError != "" || report.AfterError != "" || report.Error != "" {
		return errUnreadable
	}
	return nil
}

func runDeltaChild(ctx context.Context, root string, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(_ childHeader) (
		func(context.Context, string) (entry[*deltaChildResult], error), func(), error,
	) {
		reader, err := lang.New()
		if err != nil {
			return nil, nil, err
		}
		read := func(ctx context.Context, payload string) (entry[*deltaChildResult], error) {
			var input deltaInput
			if err := json.Unmarshal([]byte(payload), &input); err != nil {
				return entry[*deltaChildResult]{}, errors.New("invalid delta request")
			}
			_, shown, classified := resolvePath(root, input.Logical)
			if input.Folders {
				return entry[*deltaChildResult]{Path: shown,
					Result: &deltaChildResult{CUE: readCUEFolderDelta(ctx, root, shown, input)}}, ctx.Err()
			}
			if input.Schema && isCUEDelta(input) {
				return entry[*deltaChildResult]{Path: shown,
					Result: &deltaChildResult{CUE: readCUEDelta(ctx, root, shown, input)}}, ctx.Err()
			}
			if input.Schema {
				return entry[*deltaChildResult]{Path: shown,
					Result: &deltaChildResult{Schema: readGraphQLDelta(ctx, root, shown, input)}}, ctx.Err()
			}
			markdownPath := filepath.Ext(classified) == ".md"
			for _, snapshot := range input.Paths {
				markdownPath = markdownPath && (snapshot == "-" || filepath.Ext(filepath.Clean(snapshot)) == ".md")
			}
			before, oldSrc, oldPath, oldError := readDeltaSnapshot(ctx, reader, root, classified, input.Paths[0], input.Stdin, markdownPath)
			after, newSrc, newPath, newError := readDeltaSnapshot(ctx, reader, root, classified, input.Paths[1], input.Stdin, markdownPath)
			if (before.Dialect == "python" || after.Dialect == "python") &&
				(before.Dialect == "python" || oldSrc != nil && len(oldSrc) == 0) &&
				(after.Dialect == "python" || newSrc != nil && len(newSrc) == 0) {
				if before.Dialect == "python" && oldPath != classified {
					before, oldSrc, oldError = readPythonDeltaLogical(ctx, reader, classified, oldSrc)
				}
				if after.Dialect == "python" && newPath != classified {
					after, newSrc, newError = readPythonDeltaLogical(ctx, reader, classified, newSrc)
				}
			}
			if ctx.Err() != nil {
				return entry[*deltaChildResult]{}, ctx.Err()
			}
			if before.Dialect != "markdown" && after.Dialect != "markdown" &&
				(before.Dialect != "" || after.Dialect != "" || filepath.Ext(shown) != ".md") {
				if before.Skipped != "" {
					oldSrc = nil
				}
				if after.Skipped != "" {
					newSrc = nil
				}
			}
			report := deltaReport{SchemaVersion: schemaVersion, BeforeError: oldError, AfterError: newError,
				DeltaDoc: view.Delta(shown, before, after, view.Sources{Before: oldSrc, After: newSrc})}
			if input.Params {
				var doc view.PythonParameterDoc
				if view.IsScriptParameterPath(oldPath) || view.IsScriptParameterPath(newPath) {
					doc = view.DiffScriptParameters(ctx, view.ScriptParameterSide{Path: oldPath, Result: before, Source: oldSrc},
						view.ScriptParameterSide{Path: newPath, Result: after, Source: newSrc})
				} else {
					doc = view.DiffPythonParameters(ctx, before, after, view.Sources{Before: oldSrc, After: newSrc})
				}
				report.Parameters = &doc
				if ctx.Err() != nil {
					return entry[*deltaChildResult]{}, ctx.Err()
				}
			}
			result := &deltaChildResult{Report: report,
				Abandoned: abandoned(fileResult{Result: &before}) || abandoned(fileResult{Result: &after})}
			return entry[*deltaChildResult]{Path: shown, Result: result}, nil
		}
		return read, func() { reader.Close() }, nil
	})
}

func readDeltaSnapshot(ctx context.Context, reader *lang.Reader, root, logical, path string, stdin []byte, markdownPath bool) (lang.Result, []byte, string, string) {
	src := stdin
	classified := logical
	if path != "-" {
		file, shown, actual := resolvePath(root, path)
		pythonPath := strings.EqualFold(filepath.Ext(actual), ".py") && strings.EqualFold(filepath.Ext(logical), ".py")
		shell := func(p string) bool { return filepath.Ext(p) == ".sh" || filepath.Ext(p) == ".bash" }
		javaScript := func(p string) bool { e := filepath.Ext(p); return e == ".js" || e == ".cjs" || e == ".mjs" }
		typeScript := filepath.Ext(actual) == filepath.Ext(logical) &&
			slices.Contains([]string{".ts", ".tsx", ".mts", ".cts"}, filepath.Ext(actual))
		cuePath := filepath.Ext(actual) == ".cue" && filepath.Ext(logical) == ".cue"
		if !markdownPath && !pythonPath && !cuePath && !typeScript && !(javaScript(actual) && javaScript(logical)) && !(shell(actual) && shell(logical)) {
			classified = actual
		}
		if beforeRead != nil {
			beforeRead(shown)
		}
		if err := refuseLinkOut(root, file); err != nil {
			return lang.Result{Incomplete: true}, nil, classified, lang.PublicReadError(root, err).Error()
		}
		f, err := os.Open(file)
		if err != nil {
			return lang.Result{Incomplete: true}, nil, classified, lang.PublicReadError(root, err).Error()
		}
		defer f.Close()
		src, err = io.ReadAll(io.LimitReader(f, lang.DefaultMaxFileBytes+1))
		if err != nil {
			return lang.Result{Incomplete: true}, nil, classified, lang.PublicReadError(root, err).Error()
		}
	}
	result, src, err := extractDeltaSnapshot(ctx, reader, classified, src)
	return result, src, classified, err
}

func readPythonDeltaLogical(ctx context.Context, reader *lang.Reader, path string, src []byte) (lang.Result, []byte, string) {
	// Force the known Python dialect when the logical path has no suffix
	// that selects its reader. Retain the logical stem as the owner.
	logical := strings.TrimSuffix(path, filepath.Ext(path)) + ".py"
	return extractDeltaSnapshot(ctx, reader, logical, src)
}

func extractDeltaSnapshot(ctx context.Context, reader *lang.Reader, path string, src []byte) (lang.Result, []byte, string) {
	// A deliberately supplied zero-byte snapshot is a boundary with no symbols.
	if len(src) == 0 {
		return lang.Result{}, []byte{}, ""
	}
	got, err := reader.Extract(ctx, lang.File{Path: path, Src: src})
	if err != nil {
		return lang.Result{Incomplete: true}, nil, err.Error()
	}
	// Retain bytes observed before a skip for the Markdown document residual.
	return got, src, ""
}
