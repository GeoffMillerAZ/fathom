package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// defaultNeedsDeadline is how long the needs view may walk and read.
const defaultNeedsDeadline = 2 * time.Minute

// needsReport is the needs view's JSON: the report with its schema version.
type needsReport struct {
	SchemaVersion int `json:"schema_version"`
	view.NeedsReport
	Deadline string `json:"deadline"`
}

type needsRequest struct {
	Options  view.NeedsOptions `json:"options"`
	Deadline time.Duration     `json:"deadline"`
}

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// cmdNeeds is LX-67: the provider files a consumer needs, for Go, over every
// build configuration at once (docs/design/minimal-vendoring-needs-go.md). It
// reads in a supervised child under a memory ceiling and a deadline.
func cmdNeeds(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("needs", flag.ContinueOnError)
	root := flags.String("root", ".", "module root (the directory holding go.mod)")
	provider := flags.String("provider", "", "provider directory, relative to -root")
	var consumers stringList
	flags.Var(&consumers, "consumer", "consumer package directory, or DIR/... for a subtree (repeatable; default: every package outside the provider)")
	noTests := flags.Bool("no-tests", false, "leave the consumer's test files out of the roots")
	onUnknown := flags.String("on-unknown", view.NeedsRefuse, "refuse (keep nothing more) or widen (keep the smallest unit that holds every possible target, without proof)")
	maxFiles := flags.Int("max-files", view.DefaultNeedsMaxFiles, "walk limit; reaching it is a stopper")
	deadline := flags.Duration("deadline", defaultNeedsDeadline, "how long the view may walk and read; reaching it is a stopper")
	maxMemory := flags.String("max-memory", defaultMaxMemory, "memory ceiling of the reader process")
	child := flags.Bool("supervised-child", false, "run as the supervised child (internal)")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	memory, err := parseSize(*maxMemory)
	if err != nil {
		return usageError{err}
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if *child {
		return runNeedsChild(ctx, rootAbs, memory, in, out)
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("needs takes no PATH: name the provider with -provider")}
	}
	if *provider == "" {
		return usageError{errors.New("needs requires -provider")}
	}
	if *deadline <= 0 || *maxFiles <= 0 {
		return usageError{errors.New("-deadline and -max-files must be positive")}
	}
	req := needsRequest{Options: view.NeedsOptions{Provider: filepath.ToSlash(*provider), Consumer: consumers,
		NoTests: *noTests, OnUnknown: *onUnknown, MaxFiles: *maxFiles}, Deadline: *deadline}
	if req.Options.OnUnknown != view.NeedsRefuse && req.Options.OnUnknown != view.NeedsWiden {
		return usageError{errors.New("-on-unknown is refuse or widen")}
	}
	if info, err := os.Stat(rootAbs); err != nil || !info.IsDir() {
		return fmt.Errorf("opening needs root: not a directory")
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return err
	}
	ctx, stop := supervisedInterrupt(ctx)
	defer stop()
	sup := &supervisor[*needsReport]{
		root: rootAbs, deadline: *deadline, memory: memory,
		task: task[*needsReport]{
			childArgs: func(root string, memory uint64) []string {
				return []string{"needs", "-supervised-child", "-root", root, "-max-memory", strconv.FormatUint(memory, 10)}
			},
			killed: func(path, reason string) entry[*needsReport] {
				return entry[*needsReport]{Path: path, Result: needsKilled(req, reason)}
			},
			abandoned: func(entry[*needsReport]) bool { return false },
		},
	}
	defer sup.stop()
	result, err := sup.readInput(ctx, string(payload), ".")
	if err != nil {
		return err
	}
	if result.Error != "" {
		if strings.HasPrefix(result.Error, view.ErrNeedsInput.Error()) {
			return usageError{errors.New(result.Error)}
		}
		return errors.New(result.Error)
	}
	if result.Result == nil {
		return errors.New("the needs reader answered without a result")
	}
	if err := writeJSON(out, result.Result); err != nil {
		return err
	}
	if !result.Result.Complete {
		return errUnreadable
	}
	return nil
}

// needsKilled is the report of a child that was killed: not complete, with
// the limit that ended it as a stopper.
func needsKilled(req needsRequest, reason string) *needsReport {
	limit := "deadline"
	if strings.Contains(reason, "memory") {
		limit = "max_memory"
	}
	rep := view.NeedsReport{Provider: req.Options.Provider, Consumer: req.Options.Consumer, NoTests: req.Options.NoTests,
		OnUnknown: req.Options.OnUnknown, Needed: []string{}, Kept: []view.NeedsKept{},
		Stoppers:         []view.NeedsStopper{{Cause: view.NeedsU7Limit, Detail: limit + ": " + reason}},
		UnresolvedListed: []view.NeedsStopper{}, KeptWithoutProof: []view.NeedsWidened{}, Reaches: []view.NeedsReach{},
		ConsumerDirs: []string{}, Skipped: []view.NeedsSkip{},
		Limits: view.NeedsLimits{MaxFiles: req.Options.MaxFiles, Reached: []string{limit}}}
	if rep.Consumer == nil {
		rep.Consumer = []string{}
	}
	return &needsReport{SchemaVersion: view.NeedsSchemaVersion, NeedsReport: rep, Deadline: req.Deadline.String()}
}

func runNeedsChild(ctx context.Context, root string, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(_ childHeader) (
		func(context.Context, string) (entry[*needsReport], error), func(), error,
	) {
		repo, err := os.OpenRoot(root)
		if err != nil {
			var pathErr *fs.PathError
			if errors.As(err, &pathErr) {
				err = pathErr.Err
			}
			return nil, nil, fmt.Errorf("opening needs root: %w", err)
		}
		read := func(ctx context.Context, payload string) (entry[*needsReport], error) {
			var req needsRequest
			if err := json.Unmarshal([]byte(payload), &req); err != nil {
				return entry[*needsReport]{}, errors.New("invalid needs request")
			}
			ctx, cancel := context.WithTimeout(ctx, req.Deadline)
			defer cancel()
			fsys := repo.FS()
			rep, err := view.Needs(ctx, fsys, deps.GoNeeds(ctx, fsys), req.Options)
			if err != nil {
				return entry[*needsReport]{Path: ".", Error: err.Error()}, nil
			}
			if rep.Consumer == nil {
				rep.Consumer = []string{}
			}
			return entry[*needsReport]{Path: ".", Result: &needsReport{SchemaVersion: view.NeedsSchemaVersion, NeedsReport: rep,
				Deadline: req.Deadline.String()}}, nil
		}
		return read, func() { repo.Close() }, nil
	})
}
