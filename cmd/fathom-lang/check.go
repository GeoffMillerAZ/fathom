package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"path/filepath"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type checkObservation struct {
	Checked          bool               `json:"checked"`
	CheckState       string             `json:"check_state"`
	Advisory         bool               `json:"advisory,omitempty"`
	Reason           string             `json:"reason,omitempty"`
	Dialect          string             `json:"dialect"`
	Clean            bool               `json:"clean"`
	SyntaxErrorCount int                `json:"syntax_error_count"`
	SyntaxErrors     []lang.SyntaxError `json:"syntax_errors"`
	Incomplete       bool               `json:"incomplete"`
}

type checkFile struct {
	Path  string `json:"path"`
	Error string `json:"error"`
	checkObservation
}

type checkChildResult struct {
	Observation checkObservation `json:"observation"`
	Abandoned   bool             `json:"abandoned"`
}

var errCheckFindings = errors.New("syntax check found a file that is not clean")

func cmdCheck(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	root := fs.String("root", ".", "directory the PATH arguments are relative to")
	strict := fs.Bool("strict", false, "exit 1 for findings in a proven dialect")
	child := fs.Bool("supervised-child", false, "run as the supervised child (internal)")
	if err := fs.Parse(args); err != nil {
		return parseError(err)
	}
	if !*child && fs.NArg() == 0 {
		return usageError{errors.New("check needs at least one PATH")}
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
		return runCheckChild(ctx, rootAbs, memory, in, out)
	}
	files, unreadable, err := superviseAll(ctx, &supervisor[*checkChildResult]{
		root: rootAbs, deadline: lang.DefaultReadDeadline, memory: memory, task: checkTask(),
	}, fs.Args())
	if err != nil {
		return err
	}
	rows := make([]checkFile, len(files))
	dirty := false
	for i, f := range files {
		observation := checkObservation{CheckState: "unmeasured", SyntaxErrors: []lang.SyntaxError{}, Incomplete: true}
		if f.Result != nil {
			observation = f.Result.Observation
		}
		dirty = dirty || observation.strictFinding()
		rows[i] = checkFile{Path: f.Path, Error: f.Error, checkObservation: observation}
	}
	if err := writeJSON(out, struct {
		SchemaVersion int         `json:"schema_version"`
		Files         []checkFile `json:"files"`
	}{schemaVersion, rows}); err != nil {
		return err
	}
	if unreadable {
		return errUnreadable
	}
	if *strict && dirty {
		return errCheckFindings
	}
	return nil
}

func checkTask() task[*checkChildResult] {
	return task[*checkChildResult]{
		childArgs: func(root string, _ uint64) []string {
			return []string{"check", "-supervised-child", "-root", root}
		},
		killed: func(path, _ string) entry[*checkChildResult] {
			return entry[*checkChildResult]{Path: path}
		},
		abandoned: func(f entry[*checkChildResult]) bool {
			return f.Result != nil && f.Result.Abandoned
		},
		shown: func(root, path string) string {
			_, shown, _ := resolvePath(root, path)
			return shown
		},
	}
}

func runCheckChild(ctx context.Context, root string, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(header childHeader) (
		func(context.Context, string) (entry[*checkChildResult], error), func(), error,
	) {
		r, err := lang.New()
		if err != nil {
			return nil, nil, err
		}
		checks := make(map[string]lang.FactCapability)
		for _, dialect := range r.CapabilityMatrix().Dialects {
			for _, fact := range dialect.Capabilities {
				if fact.Name == "check" {
					checks[dialect.ID] = fact
				}
			}
		}
		read := func(ctx context.Context, path string) (entry[*checkChildResult], error) {
			f, err := readOne(ctx, r, root, header.Siblings, path)
			row := entry[*checkChildResult]{Path: f.Path, Error: f.Error}
			if f.Result != nil {
				row.Result = &checkChildResult{
					Observation: observeSyntax(*f.Result, checks[f.Result.Dialect]), Abandoned: abandoned(f),
				}
			}
			return row, err
		}
		return read, func() { r.Close() }, nil
	})
}

func (o checkObservation) strictFinding() bool {
	return o.CheckState == "proven" && !o.Clean
}

func observeSyntax(r lang.Result, capability lang.FactCapability) checkObservation {
	state := capability.State
	if state == "" {
		state = "unmeasured"
	}
	reason := ""
	if state == "ceiling" && strings.HasPrefix(capability.Reason, "grammar-false-alarms:") {
		reason = "grammar-false-alarms"
	}
	checked := r.Skipped == "" && r.SyntaxErrors != nil && state != "ceiling"
	incomplete := r.Incomplete || !checked
	clean := !incomplete && r.SyntaxErrorCount == 0
	positions := r.SyntaxErrors
	if positions == nil {
		positions = []lang.SyntaxError{}
	}
	return checkObservation{
		Checked: checked, CheckState: state, Advisory: state != "proven" && !clean, Reason: reason,
		Dialect: r.Dialect, Clean: clean,
		SyntaxErrorCount: r.SyntaxErrorCount, SyntaxErrors: positions, Incomplete: incomplete,
	}
}
