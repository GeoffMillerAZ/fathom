package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

var _ = registerVerbTest(verbTest{
	Name:   "tasks",
	Recipe: "tasks",
	Cases: map[string]recipeCase{
		"tasks": {0, "tasks", "json", func(t *testing.T, out, _ string) {
			if !strings.Contains(out, `"left_out": [`) || !strings.Contains(out, `"skipped": []`) {
				t.Errorf("tasks: %s", out)
			}
		}},
	},
	Schemas: map[string][]verbShape{
		"tasks": {
			{"Task", jsonTags(change.MaskTask{})},
			{"Span", jsonTags(change.Span{})},
			{"Import", append(jsonTags(change.TaskImport{}), jsonTags(change.Span{})...)},
			{"LeftOut", jsonTags(change.LeftOut{})},
		},
	},
})

func TestTasks(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":    "module m\n",
		"a.go":      "package m\n\nimport \"strings\"\n\n// private-words\nfunc F() string { return strings.ToUpper(\"private-words\") }\n",
		"a_test.go": "package m\n\nimport \"testing\"\n\nfunc TestF(t *testing.T) { F() }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out, stderr, code := runCmd(t, "tasks", "-root", root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validator(t, "tasks")([]byte(out)); err != nil {
		t.Error(err)
	}
	var report taskReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Tasks) != 1 || report.Tasks[0].Name != "F" || len(report.Tasks[0].Imports) != 1 || strings.Contains(out, "private") {
		t.Errorf("tasks: %s", out)
	}
	if again, _, _ := runCmd(t, "tasks", "-root", root); again != out {
		t.Error("not byte-equal on rerun")
	}
	if _, _, code := runCmd(t, "tasks", "extra"); code != 2 {
		t.Error("an argument must be a usage error")
	}
}
