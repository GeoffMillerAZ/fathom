package view_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// nativeTask is where go-task declares a task, recorded as [file, line].
type nativeTask struct {
	File string
	Line int
}

func (n *nativeTask) UnmarshalJSON(src []byte) error {
	return json.Unmarshal(src, &[]any{&n.File, &n.Line})
}

// nativeTarget finds a written name among the merged names a caller calls.
func nativeTarget(called map[string]nativeTask, written string) (nativeTask, bool) {
	// A merged name has lost its leading colon.
	for _, name := range []string{written, strings.TrimLeft(written, ":")} {
		if want, ok := called[name]; ok {
			return want, true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(called)) {
		if strings.HasSuffix(name, ":"+strings.TrimLeft(written, ":")) {
			return called[name], true
		}
	}
	return nativeTask{}, false
}

// The native file holds what `task --dry` answers for each task of the tree,
// the file and line `task --summary` and `task --list-all` give each name,
// recorded by calibration/oracles/lang-library/lp2-109/oracle.py record.
func TestTaskfileCallsAgreeWithGoTask(t *testing.T) {
	src, err := os.ReadFile("testdata/taskcalls.native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native struct {
		Runs    []string
		Missing map[string]string
		Targets map[string]map[string]nativeTask
		Names   map[string]nativeTask
	}
	if err := json.Unmarshal(src, &native); err != nil {
		t.Fatal(err)
	}
	report := view.ReadCommandCalls(context.Background(), os.DirFS("testdata/taskcalls"), view.TreeOptions{})
	calls, missing := 0, 0
	wrong := map[string]bool{}
	for _, c := range report.Calls {
		if c.Source != view.CallInTaskfile {
			continue
		}
		calls++
		switch {
		case c.Status == view.CallMissing:
			missing++
			// go-task spells the name with the namespaces of the caller.
			name, ok := native.Missing[c.From]
			if !ok || !strings.HasSuffix(name, strings.TrimLeft(c.Name, ":")) {
				t.Errorf("%s:%d %s reads missing, go-task does not say so", c.File, c.Line, c.Name)
			}
			wrong[c.From] = true
		case c.Status == view.CallLinked && c.Tool == view.ToolTask:
			want, ok := nativeTarget(native.Targets[c.From], c.Name)
			if !ok {
				// The summary leaves out the calls of checks and variables.
				want, ok = native.Names[c.Name]
			}
			if got := (nativeTask{c.TargetFile, c.TargetLine}); !ok || got != want {
				t.Errorf("%s:%d %s from %s reaches %v, go-task says %v", c.File, c.Line, c.Name, c.From, got, want)
			}
		case c.Status != view.CallLinked:
			// a/g.yml has one includer, so nothing here is unknown.
			t.Errorf("%s:%d %s is %s %s", c.File, c.Line, c.Name, c.Status, c.Reason)
		}
	}
	if calls < 40 || len(native.Missing) != 12 || missing != 12 || len(wrong) != 12 {
		t.Errorf("%d calls, %d missing of %d seeded", calls, missing, len(native.Missing))
	}
	if len(report.CallGaps) != 0 {
		t.Errorf("gaps: %+v", report.CallGaps)
	}
	for _, c := range report.Unmatched {
		if c.Name == "leaf" || c.Name == "other" || c.Name == "a:only" || c.Name == "only" {
			t.Errorf("unmatched: %s %s", c.Entry, c.Name)
		}
	}
}

func TestReadCommandTaskfileUnknowns(t *testing.T) {
	report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
		"Taskfile.yml": `includes:
  one: ./in.yml
  two: ./in.yml
  gone: ./gone.yml
tasks:
  one:only: echo
  v: {cmds: [{task: 'x-{{.Y}}'}, 'make {{.Z}}', '{{if .A}}echo{{end}}']}
`,
		"in.yml": "tasks:\n  t: {cmds: [{task: ':one:only'}, {task: only}]}\n",
	}), view.TreeOptions{})
	var got []string
	for _, c := range report.Calls {
		got = append(got, c.From+" "+c.Name+" "+c.Status+" "+c.Reason)
	}
	// ":one:only" starts at the root from both includers. "only" is declared
	// below one and not below two.
	want := []string{"v  unknown computed-word", "v  unknown computed-word",
		"one:t :one:only linked ", "one:t only unknown several-includers"}
	if !slices.Equal(got, want) {
		t.Errorf("calls: %q", got)
	}
	var gaps []string
	for _, g := range report.CallGaps {
		gaps = append(gaps, g.File+" "+g.Reason)
	}
	if want := []string{"Taskfile.yml include-not-in-tree", "Taskfile.yml computed-command", "Taskfile.yml template"}; !slices.Equal(gaps, want) {
		t.Errorf("gaps: %q", gaps)
	}
}

func TestReadCommandTaskfileUnmatchedOneLine(t *testing.T) {
	report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
		"Taskfile.yml":    "includes: {one: ./in}\ntasks: {c: {cmds: [{task: 'one:a'}]}}\n",
		"in/Taskfile.yml": "tasks: {a: echo, b: echo}\n",
	}), view.TreeOptions{})
	var got []string
	for _, c := range report.Unmatched {
		got = append(got, c.Entry+" "+c.Name)
	}
	if want := []string{"Taskfile.yml c", "Taskfile.yml one:b", "in/Taskfile.yml b"}; !slices.Equal(got, want) {
		t.Errorf("unmatched: %q", got)
	}
}
