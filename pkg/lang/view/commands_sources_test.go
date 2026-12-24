package view_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The native file holds what `task --status` answers for each pair of sources
// list and changed path, recorded by
// calibration/oracles/lang-library/lp2-112/oracle.py.
func TestTaskSourcesAgreeWithGoTask(t *testing.T) {
	src, err := os.ReadFile("testdata/tasksources.native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native struct {
		Cases []struct {
			Sources           []any
			Dir, Path         string
			Affected, Unknown bool
		}
	}
	if err := json.Unmarshal(src, &native); err != nil {
		t.Fatal(err)
	}
	if len(native.Cases) < 150 {
		t.Fatalf("%d pairs, want at least 150", len(native.Cases))
	}
	changes := func(taskfile string, path string) view.CommandTaskChanges {
		tree := fstest.MapFS{"Taskfile.yml": &fstest.MapFile{Data: []byte(taskfile)}}
		return view.ReadCommands(context.Background(), tree, view.TreeOptions{}).ChangedTasks([]string{path})
	}
	for _, c := range native.Cases {
		task := map[string]any{"sources": c.Sources}
		if c.Dir != "" {
			task["dir"] = c.Dir
		}
		taskfile, err := json.Marshal(map[string]any{"version": "3", "tasks": map[string]any{"t": task}})
		if err != nil {
			t.Fatal(err)
		}
		got := changes(string(taskfile), c.Path).Changed
		unknown := len(got) == 1 && got[0].Status == view.TaskUnknown
		if unknown != c.Unknown {
			t.Errorf("%s %q %s: unknown %v, want %v", c.Dir, c.Sources, c.Path, unknown, c.Unknown)
		} else if affected := len(got) == 1; !unknown && affected != c.Affected {
			t.Errorf("%s %q %s: affected %v, go-task says %v", c.Dir, c.Sources, c.Path, affected, c.Affected)
		}
	}

	// What go-task reads from outside the list or the tree.
	for taskfile, want := range map[string]string{
		"tasks:\n  t: {dir: '{{.D}}', sources: [a]}\n":                   "templated-folder",
		"tasks:\n  t: {dir: /tmp, sources: [a]}\n":                       "folder-outside-root",
		"tasks:\n  t: {sources: ['../a']}\n":                             "pattern-outside-root",
		"tasks:\n  t: {sources: a}\n":                                    "pattern-not-read",
		"use_gitignore: true\ntasks:\n  t: {sources: [a]}\n":             "gitignore",
		"includes: {x: ./gone}\ntasks:\n  t: {sources: [b]}\n":           "partial-taskfile",
		"tasks:\n  t: {sources: ['{{.X}}']}\n":                           "templated-pattern",
		"tasks:\n  t: {use_gitignore: true, sources: [a]}\n":             "gitignore",
		"tasks:\n  t: {sources: [{exclude: a}, {glob: a}]}\n":            "pattern-not-read",
		"includes: {x: ./gone}\ntasks:\n  t: {sources: ['{{.X}}', b]}\n": "templated-pattern",
	} {
		got := changes(taskfile, "a")
		if len(got.Changed) != 1 || got.Changed[0].Status != view.TaskUnknown || got.Changed[0].Reason != want {
			t.Errorf("%q: %+v, want unknown %s", taskfile, got.Changed, want)
		}
	}
	got := changes("tasks:\n  a: echo\n  b: {sources: []}\n  c:\n    sources:\n      - x\n      - exclude: y\n      - a\n", "a")
	if len(got.AlwaysRun) != 2 || got.AlwaysRun[0].Name != "a" || got.AlwaysRun[1].Name != "b" {
		t.Errorf("always run: %+v", got.AlwaysRun)
	}
	want := view.TaskChange{
		CommandTask: view.CommandTask{Entry: "Taskfile.yml", Name: "c", File: "Taskfile.yml", Line: 4},
		Status:      view.TaskAffected, Path: "a", PatternLine: 8,
	}
	if len(got.Changed) != 1 || got.Changed[0] != want {
		t.Errorf("changed: %+v, want %+v", got.Changed, want)
	}
}
