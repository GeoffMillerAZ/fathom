package main

import (
	"cmp"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

const pathFilterWorkflowDir = ".github/workflows"

type changedRunReport struct {
	SchemaVersion   int               `json:"schema_version"`
	Changed         []string          `json:"changed"`
	Results         []changedRun      `json:"results"`
	NotPathFiltered []notPathFiltered `json:"not_path_filtered"`
}

type changedRun struct {
	Workflow     string   `json:"workflow"`
	Event        string   `json:"event,omitempty"`
	Verdict      string   `json:"verdict"`
	Passed       []string `json:"passed"`
	NotEvaluated []string `json:"not_evaluated"`
	Reason       string   `json:"reason,omitempty"`
}

type notPathFiltered struct {
	Workflow string `json:"workflow"`
	Event    string `json:"event"`
}

// changedPathRuns says which workflows under root a change to these files runs.
// It evaluates path filters only and names every other condition.
func changedPathRuns(root string, changed []string, out io.Writer) error {
	repo, err := os.OpenRoot(root)
	if err != nil {
		return errors.New("cannot open pathfilters root")
	}
	defer repo.Close()

	slices.Sort(changed)
	report := changedRunReport{SchemaVersion: schemaVersion, Changed: slices.Compact(changed),
		Results: []changedRun{}, NotPathFiltered: []notPathFiltered{}}
	names, err := listPathFilterWorkflows(repo)
	if err != nil {
		report.Results = append(report.Results, unknownChangedRun(pathFilterWorkflowDir, "unreadable-directory"))
	}
	for _, name := range names {
		report.addWorkflow(repo, name)
	}
	slices.SortFunc(report.Results, func(a, b changedRun) int {
		return cmp.Or(cmp.Compare(a.Workflow, b.Workflow), cmp.Compare(a.Event, b.Event))
	})
	slices.SortFunc(report.NotPathFiltered, func(a, b notPathFiltered) int {
		return cmp.Or(cmp.Compare(a.Workflow, b.Workflow), cmp.Compare(a.Event, b.Event))
	})
	if err := writeDocument(out, "pathfilters-changed", report); err != nil {
		return errors.New("cannot write pathfilters JSON")
	}
	if slices.ContainsFunc(report.Results, func(r changedRun) bool { return r.Verdict == "unknown" }) {
		return errPathFilterFindings
	}
	return nil
}

// listPathFilterWorkflows returns no names and no error when there is no
// workflow directory. A symlink in its place is not followed.
func listPathFilterWorkflows(repo *os.Root) ([]string, error) {
	for _, dir := range []string{".github", pathFilterWorkflowDir} {
		info, err := repo.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil || !info.IsDir() {
			return nil, errors.New("expected a real checkout directory")
		}
	}
	entries, err := fs.ReadDir(repo.FS(), pathFilterWorkflowDir)
	var names []string
	for _, entry := range entries {
		if ext := path.Ext(entry.Name()); !entry.IsDir() && (ext == ".yml" || ext == ".yaml") {
			names = append(names, pathFilterWorkflowDir+"/"+entry.Name())
		}
	}
	return names, err
}

func unknownChangedRun(workflow, reason string) changedRun {
	return changedRun{Workflow: workflow, Verdict: "unknown", Passed: []string{}, NotEvaluated: []string{}, Reason: reason}
}

func (report *changedRunReport) addWorkflow(repo *os.Root, workflow string) {
	src, err := readPathFilterFile(repo, workflow, 2<<20)
	if err != nil {
		report.Results = append(report.Results, unknownChangedRun(workflow, "unreadable-workflow"))
		return
	}
	filters, err := extractor.ReadGitHubChangeFilters(src)
	if err != nil {
		report.Results = append(report.Results, unknownChangedRun(workflow, "invalid-workflow"))
		return
	}
	for _, event := range filters.Other {
		report.NotPathFiltered = append(report.NotPathFiltered, notPathFiltered{workflow, event})
	}
	var jobs []string
	for job, condition := range filters.Jobs {
		if condition != "" {
			jobs = append(jobs, "job "+job+": "+condition)
		}
	}
	for _, event := range filters.Events {
		run := changedRun{Workflow: workflow, Event: event.Name, Verdict: "skipped",
			Passed: []string{}, NotEvaluated: slices.Clone(jobs)}
		for _, selector := range event.Selectors {
			run.NotEvaluated = append(run.NotEvaluated, "event selector "+selector)
		}
		if run.NotEvaluated == nil {
			run.NotEvaluated = []string{}
		}
		slices.Sort(run.NotEvaluated)
		for _, name := range report.Changed {
			if event.Includes(name) {
				run.Passed, run.Verdict = append(run.Passed, name), "runs"
			}
		}
		report.Results = append(report.Results, run)
	}
}
