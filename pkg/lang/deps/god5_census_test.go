package deps_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type god5SubjectCount struct {
	Subject           string
	Selected          int
	Rejected          int
	WorkspaceOnly     int
	BaselineComplete  int
	ModeledComplete   int
	ImportsNewlyBound int
	Remaining         map[string]int
	NewlyComplete     []deps.FileDeps
}

func TestGOD5WorkspaceCensus(t *testing.T) {
	if os.Getenv("FATHOM_GOD5_CENSUS") != "1" {
		t.Skip("opt-in five-subject GOD-5 census")
	}
	root := requiredPythonEnv(t, "FATHOM_GOD5_ROOT")
	spentBytes, err := os.ReadFile(filepath.Join(covOracleDir, "god_holdout_pins.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spent struct{ Subjects []covGoPin }
	if err := json.Unmarshal(spentBytes, &spent); err != nil || len(spent.Subjects) != 2 {
		t.Fatal("invalid GOD-5 former-holdout pins")
	}
	pins := append(covGoPins(t), spent.Subjects...)
	var subjects []god5SubjectCount
	for _, pin := range pins {
		primary := filepath.Join(root, pin.Subject, "primary")
		url, err := exec.CommandContext(t.Context(), "git", "-C", primary, "remote", "get-url", "origin").Output()
		if err != nil {
			t.Fatal("GOD-5 checkout origin unavailable")
		}
		subject := covSubject{tsjsSubject: tsjsSubject{
			Name: pin.Subject, URL: strings.TrimSpace(string(url)), Commit: pin.Commit,
			Dialect: "go", Prefixes: []string{""}, Suffixes: []string{".go"},
			Files: pin.Files, SelectionSHA256: pin.SelectionSHA256,
		}}
		tree, selected := covFreeze(t, subject, primary)
		inputs := make([]deps.Input, len(selected))
		for i, file := range selected {
			inputs[i] = deps.Input{Path: file, Dialect: "go"}
		}
		files, err := deps.ReadGOD5Harness(t.Context(), covView(tree), inputs)
		if err != nil || len(files) != len(selected) {
			t.Fatal("GOD-5 modeled dependency observation failed")
		}
		row := god5SubjectCount{Subject: pin.Subject, Selected: len(selected),
			Remaining: map[string]int{}, NewlyComplete: []deps.FileDeps{}}
		for _, file := range files {
			if file.Rejected {
				row.Rejected++
				row.Remaining["rejected-input"]++
				continue
			}
			if file.WorkspaceOnly {
				row.WorkspaceOnly++
			}
			if file.Baseline.Complete {
				row.BaselineComplete++
			}
			if file.Modeled.Complete {
				row.ModeledComplete++
				if !file.Baseline.Complete {
					row.NewlyComplete = append(row.NewlyComplete, file.Modeled)
				}
			}
			row.ImportsNewlyBound += file.Bindings
			remaining := map[string]bool{}
			for _, reason := range file.Refusals {
				remaining[reason] = true
			}
			for _, unknown := range file.Modeled.Unknowns {
				if unknown.Code == deps.UnknownUnsupportedConstruct && unknown.Line == 0 && path.Base(unknown.Raw) == "go.work" {
					if len(file.Refusals) == 0 {
						remaining["workspace-other"] = true
					}
				} else {
					remaining[string(unknown.Code)] = true
				}
			}
			for reason := range remaining {
				row.Remaining[reason]++
			}
		}
		if after, _ := covFreeze(t, subject, primary); !reflect.DeepEqual(tree, after) {
			t.Fatal("GOD-5 tracked input changed during observation")
		}
		subjects = append(subjects, row)
	}
	covWrite(t, filepath.Join(root, "observations.json"), asJSON(t, subjects))
	t.Log("Five subject observations written for the GOD-5 native comparison")
}
