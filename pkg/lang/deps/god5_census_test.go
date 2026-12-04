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

func god5SpentPins(t *testing.T) []covGoPin {
	t.Helper()
	spentBytes, err := os.ReadFile(filepath.Join(covOracleDir, "god_holdout_pins.json"))
	if err != nil {
		t.Fatal(err)
	}
	var spent struct{ Subjects []covGoPin }
	if err := json.Unmarshal(spentBytes, &spent); err != nil || len(spent.Subjects) != 2 {
		t.Fatal("invalid GOD-5 former-holdout pins")
	}
	return spent.Subjects
}

func god5Subject(t *testing.T, root string, pin covGoPin) (covSubject, string) {
	t.Helper()
	primary := filepath.Join(root, pin.Subject, "primary")
	url, err := exec.CommandContext(t.Context(), "git", "-C", primary, "remote", "get-url", "origin").Output()
	if err != nil {
		t.Fatal("GOD-5 checkout origin unavailable")
	}
	return covSubject{tsjsSubject: tsjsSubject{
		Name: pin.Subject, URL: strings.TrimSpace(string(url)), Commit: pin.Commit,
		Dialect: "go", Prefixes: []string{""}, Suffixes: []string{".go"},
		Files: pin.Files, SelectionSHA256: pin.SelectionSHA256,
	}}, primary
}

func god5Remaining(file deps.GOD5HarnessFile) map[string]bool {
	remaining := map[string]bool{}
	if file.Rejected {
		remaining["rejected-input"] = true
		return remaining
	}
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
	return remaining
}

func TestGOD5F76EtcdReachability(t *testing.T) {
	if os.Getenv("FATHOM_GOD5_WITNESS") != "1" {
		t.Skip("opt-in F76 real-workspace reachability preflight")
	}
	root := requiredPythonEnv(t, "FATHOM_GOD5_ROOT")
	for _, pin := range god5SpentPins(t) {
		if pin.Subject != "etcd" {
			continue
		}
		subject, primary := god5Subject(t, root, pin)
		tree, selected := covFreeze(t, subject, primary)
		view := covView(tree)
		stoppers := map[string]int{}
		for _, name := range selected {
			files, err := deps.ReadGOD5Harness(t.Context(), view, []deps.Input{{Path: name, Dialect: "go"}})
			if err != nil || len(files) != 1 {
				t.Fatal("F76 real-workspace reachability read failed")
			}
			file := files[0]
			if file.Modeled.Complete && !file.Baseline.Complete {
				t.Logf("F76 reachability: etcd %s reads complete under the amended model and incomplete with the baseline reader", name)
				return
			}
			for reason := range god5Remaining(file) {
				stoppers[reason]++
			}
		}
		t.Fatalf("F76 reachability failed on etcd; files stopped by construct: %v", stoppers)
	}
	t.Fatal("F76 workspace subject was absent from the pins")
}

func TestGOD5WorkspaceCensus(t *testing.T) {
	if os.Getenv("FATHOM_GOD5_CENSUS") != "1" {
		t.Skip("opt-in five-subject GOD-5 census")
	}
	root := requiredPythonEnv(t, "FATHOM_GOD5_ROOT")
	pins := append(covGoPins(t), god5SpentPins(t)...)
	var subjects []god5SubjectCount
	for _, pin := range pins {
		subject, primary := god5Subject(t, root, pin)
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
			for reason := range god5Remaining(file) {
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
