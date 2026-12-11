package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"
	"path/filepath"
	"slices"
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
	physicalRoot := rootAbs
	if physical, err := filepath.EvalSymlinks(rootAbs); err == nil {
		physicalRoot = physical
	}
	rows := make([]checkFile, fs.NArg())
	var paths, chartPaths []string
	var positions []int
	for i, input := range fs.Args() {
		_, path, inside := canonicalPath(rootAbs, input, physicalRoot)
		if inside {
			chartPaths = append(chartPaths, path)
		}
		if inside || !needsCheckTreeContext(path) {
			paths = append(paths, path)
			positions = append(positions, i)
			continue
		}
		rows[i] = checkFile{Path: path, checkObservation: checkObservation{
			CheckState: "unobserved", Reason: "outside-root", Advisory: true,
			SyntaxErrors: []lang.SyntaxError{}, Incomplete: true,
		}}
	}
	files, unreadable, err := superviseAll(ctx, &supervisor[*checkChildResult]{
		// The positions are already canonical. Reading them through the
		// supplied root retains that spelling in ordinary file errors.
		root: rootAbs, sibs: checkSiblings(physicalRoot, chartPaths), deadline: lang.DefaultReadDeadline, memory: memory, task: checkTask(),
	}, paths)
	if err != nil {
		return err
	}
	dirty := false
	for i, f := range files {
		observation := checkObservation{CheckState: "unmeasured", SyntaxErrors: []lang.SyntaxError{}, Incomplete: true}
		if f.Result != nil {
			observation = f.Result.Observation
		}
		dirty = dirty || observation.strictFinding()
		rows[positions[i]] = checkFile{Path: f.Path, Error: f.Error, checkObservation: observation}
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
		shown: func(_, path string) string { return path },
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
			siblings := header.Siblings
			if filepath.IsAbs(path) {
				siblings = nil
			}
			f, err := readOne(ctx, r, root, siblings, path)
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

// YAML routes can depend on chart ancestry even when a basename has a
// definite route. CUE and template routing can also require tree markers.
func needsCheckTreeContext(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".yaml", ".yml", ".cue", ".tpl", ".gotmpl":
		return true
	}
	return false
}

// checkSiblings reads only chart markers on the canonical paths' ancestor
// chains. Outside-root paths never reach it.
func checkSiblings(root string, paths []string) []string {
	repo, err := os.OpenRoot(root)
	if err != nil {
		return nil
	}
	defer repo.Close()
	var siblings []string
	seen := make(map[string]bool)
	for _, name := range paths {
		for dir := filepath.Dir(filepath.FromSlash(name)); ; dir = filepath.Dir(dir) {
			marker := filepath.ToSlash(filepath.Join(dir, "Chart.yaml"))
			if seen[marker] {
				break
			}
			seen[marker] = true
			if info, err := repo.Stat(marker); err == nil && info.Mode().IsRegular() {
				siblings = append(siblings, marker)
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	slices.Sort(siblings)
	return siblings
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
