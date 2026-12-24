package view_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The native file holds each call of the run strings `lefthook dump` prints and
// of the shell files, recorded by
// calibration/oracles/lang-library/lp2-110/oracle.py record.
func TestHookAndScriptCalls(t *testing.T) {
	src, err := os.ReadFile("testdata/hookcalls.native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native []struct {
		File, Tool, Name string
		Line             int
	}
	if err := json.Unmarshal(src, &native); err != nil {
		t.Fatal(err)
	}
	report := view.ReadCommandCalls(context.Background(), os.DirFS("testdata/hookcalls"), view.TreeOptions{})
	got := map[string][]string{}
	for _, c := range report.Calls {
		if c.Source == view.CallInLefthook || c.Source == view.CallInShell {
			key := fmt.Sprintf("%s:%d %s %s", c.File, c.Line, c.Tool, c.Name)
			got[key] = append(got[key], c.Status+" "+c.Reason)
		}
	}
	wrong := 0
	for _, want := range native {
		key := fmt.Sprintf("%s:%d %s %s", want.File, want.Line, want.Tool, want.Name)
		status := view.CallLinked + " "
		if want.Name[0] == 'w' {
			status, wrong = view.CallMissing+" ", wrong+1
		}
		// A placeholder on the line is a computed word.
		if slices.Contains([]string{"r01", "r07", "r25"}, want.Name) {
			status = view.CallUnknown + " computed-word"
		}
		if !slices.Equal(got[key], []string{status}) {
			t.Errorf("%s: %q, want %q", key, got[key], status)
		}
		delete(got, key)
	}
	if len(native) < 40 || wrong != 12 {
		t.Errorf("%d calls, %d wrong", len(native), wrong)
	}
	if len(got) != 0 {
		t.Errorf("not recorded: %v", got)
	}
	if len(report.CallGaps) != 0 {
		t.Errorf("gaps: %+v", report.CallGaps)
	}

	t.Run("unknowns", func(t *testing.T) {
		report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
			"Makefile":   "a:\n",
			"sub/x.sh":   "make a\ncd .. && make a\n",
			"x.sh":       "make $X\n",
			"z.sh":       "#!/usr/bin/env zsh\nmake a\n",
			"sub/bad.sh": "if then\n",
			"lefthook.yml": `extends: [more.yml]
pre-commit:
  commands:
    a: {run: "make '{staged_files}'"}
    b: {run: make a, root: "{x}/"}
  scripts:
    gone.sh: {runner: bash}
    s.py: {runner: python}
`,
			".lefthook/pre-commit/s.py": "",
			"lefthook-local.yml":        "",
		}), view.TreeOptions{})
		var got []string
		for _, c := range report.Calls {
			got = append(got, fmt.Sprintf("%s:%d %s %s %s %s", c.File, c.Line, c.From, c.Dir, c.Status, c.Reason))
		}
		want := []string{
			"lefthook.yml:4 pre-commit.a . unknown computed-word",
			"lefthook.yml:5 pre-commit.b  unknown computed-directory",
			"sub/x.sh:1   unknown run-directory",
			"sub/x.sh:2   unknown run-directory",
			"x.sh:1  . unknown computed-word",
		}
		if !slices.Equal(got, want) {
			t.Errorf("calls: %q", got)
		}
		var gaps []string
		for _, g := range report.CallGaps {
			gaps = append(gaps, fmt.Sprintf("%s:%d %s", g.File, g.Line, g.Reason))
		}
		want = []string{
			".lefthook/pre-commit/gone.sh:0 not-in-tree",
			".lefthook/pre-commit/s.py:0 shell-not-sh",
			"lefthook-local.yml:0 lefthook-merged",
			"lefthook.yml:1 lefthook-merged",
			"sub/bad.sh:1 shell-parse-error",
			"z.sh:1 shell-not-sh",
		}
		if !slices.Equal(gaps, want) {
			t.Errorf("gaps: %q", gaps)
		}
	})
}
