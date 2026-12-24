package view_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The names come from go-task's own list and dry runs, recorded by
// calibration/oracles/lang-library/lp2-108/oracle.py.
func TestTaskAliasesAgreeWithGoTask(t *testing.T) {
	src, err := os.ReadFile("testdata/taskaliases.native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native struct {
		Tasks []struct {
			Name    string
			Aliases []string
		}
		Runs, Wrong []string
	}
	if err := json.Unmarshal(src, &native); err != nil {
		t.Fatal(err)
	}
	if len(native.Runs) < 40 || len(native.Wrong) != 15 {
		t.Fatalf("%d names and %d wrong names recorded", len(native.Runs), len(native.Wrong))
	}
	tree := os.DirFS("testdata/taskaliases")
	files := map[string]string{}
	err = fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		body, err := fs.ReadFile(tree, name)
		files[name] = string(body)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	workflow := "jobs:\n  a:\n    steps:\n"
	for _, name := range slices.Concat(native.Runs, native.Wrong) {
		workflow += "      - run: task " + name + "\n"
	}
	files[".github/workflows/w.yaml"] = workflow
	report := view.ReadCommandCalls(context.Background(), commandTree(files), view.TreeOptions{})

	for _, file := range report.Files {
		if file.Status != view.CommandFileRead {
			t.Errorf("%s is %s: %+v", file.Path, file.Status, file.Gaps)
		}
	}
	var got, want []string
	for _, c := range report.Commands {
		if c.Entry == "Taskfile.yml" && c.Callable {
			got = append(got, c.Name+" "+strings.Join(c.Aliases, ","))
		}
	}
	for _, task := range native.Tasks {
		want = append(want, task.Name+" "+strings.Join(task.Aliases, ","))
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("tasks:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	status := map[string]string{}
	for _, c := range report.Calls {
		status[c.Name] = c.Status + " " + c.Reason
	}
	for _, name := range native.Runs {
		if status[name] != view.CallLinked+" " {
			t.Errorf("%s runs and reads %q", name, status[name])
		}
	}
	for _, name := range native.Wrong {
		if status[name] != view.CallMissing+" " {
			t.Errorf("%s does not run and reads %q", name, status[name])
		}
	}
	for _, c := range report.Unmatched {
		if c.Entry == "Taskfile.yml" && c.Name != "hid:secret" {
			t.Errorf("unmatched: %s", c.Name)
		}
	}
}

func TestReadCommandTaskAliasesLeaveUnknown(t *testing.T) {
	calls := func(taskfile string, names ...string) []string {
		workflow := "jobs:\n  a:\n    steps:\n"
		for _, name := range names {
			workflow += "      - run: task " + name + "\n"
		}
		report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
			"Taskfile.yml": taskfile, ".github/workflows/w.yaml": workflow,
			"wild.yml": "tasks:\n  build:*: echo\n",
			"in.yml":   "includes:\n  deep: {taskfile: ./gone.yml, optional: true, aliases: [dg]}\ntasks:\n  t: echo\n",
		}), view.TreeOptions{})
		var out []string
		for _, c := range report.Calls {
			out = append(out, c.Name+" "+c.Status+" "+c.Reason)
		}
		return out
	}
	for _, test := range []struct {
		taskfile    string
		names, want []string
	}{
		{"includes:\n  o: {taskfile: ./gone.yml, optional: true, aliases: [p]}\n  i: {taskfile: ./in.yml, aliases: [j]}\n",
			[]string{"o", "o:x", "p:x", "j:deep:x", "i:dg", "i:x", "x"},
			[]string{"o unknown optional-include", "o:x unknown optional-include", "p:x unknown optional-include",
				"j:deep:x unknown optional-include", "i:dg unknown optional-include", "i:x missing ", "x missing "}},
		{"includes:\n  o: {taskfile: ./gone.yml, optional: true, flatten: true}\ntasks:\n  t: echo\n",
			[]string{"t", "x"}, []string{"t linked ", "x unknown optional-include"}},
		{"tasks:\n  t: {aliases: ['{{.A}}']}\n", []string{"x"}, []string{"x unknown partial-list"}},
		{"tasks:\n  t: {aliases: [u]}\n  v: {aliases: [u]}\n", []string{"u", "t"},
			[]string{"u unknown ambiguous-alias", "t linked "}},
		{"includes:\n  docker: {taskfile: ./wild.yml, aliases: [dk]}\ntasks:\n  t: {aliases: ['st:*']}\n",
			[]string{"st:x", "dk:build:x", "gone"},
			[]string{"st:x unknown wildcard-task", "dk:build:x unknown wildcard-task", "gone missing "}},
	} {
		if got := calls(test.taskfile, test.names...); !slices.Equal(got, test.want) {
			t.Errorf("%s: %q", test.taskfile, got)
		}
	}
	report := view.ReadCommands(context.Background(), commandTree(map[string]string{
		"Taskfile.yml": "tasks:\n  t: {aliases: ['{{.A}}', u]}\n",
	}), view.TreeOptions{})
	if gaps := report.Files[0].Gaps; len(gaps) != 1 || gaps[0].Reason != "variable-alias" {
		t.Errorf("gaps: %+v", gaps)
	}
}
