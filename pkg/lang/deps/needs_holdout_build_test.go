package deps_test

// LX-67e: B9 on the F82 holdout pins
// (calibration/oracles/lx-needs/holdout-pins-f82.json), each step also run on
// the unmodified subject as the control. Opt-in, skipped without
// FATHOM_LX67E=1. One subject and one toolchain per run; the module cache
// (GOMODCACHE) is filled once beforehand and every step runs offline.
//
//	FATHOM_LX67E=1               enable
//	FATHOM_LX67E_SUBJECTS=DIR    DIR/<repository base name> is the subject at its pin
//	FATHOM_LX67_GOROOTS=DIR      DIR/<go version>/bin/go
//	FATHOM_LX67E_GO=VERSION      the toolchain, e.g. go1.26.0
//	FATHOM_LX67E_ONLY=NAME       the subject (repository base name)
//	FATHOM_LX67E_OUT=DIR         the JSON reading is written here

import (
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const lx67eHoldoutPinsFile = "../../../calibration/oracles/lx-needs/holdout-pins-f82.json"

// lx67eMeasuredFloor is the number of the fifteen steps that must pass on
// the unmodified subject for B9 to be established (issue 444, bar 7).
const lx67eMeasuredFloor = 9

// lx67eStep is one step of one platform, on the control and on the kept set.
type lx67eStep struct {
	Platform string `json:"platform"`
	Step     string `json:"step"`
	Cgo      bool   `json:"cgo"`
	Control  bool   `json:"control_ok"`
	Kept     bool   `json:"kept_ok"`
	// Status is "pass" (both pass), "B9 failure" (control passes, kept set
	// fails), "not measured" (the control fails) or "not measured, kept
	// passes" (the control fails and the kept set passes).
	Status        string `json:"status"`
	ControlOutput string `json:"control_output,omitempty"`
	KeptOutput    string `json:"kept_output,omitempty"`
}

// lx67eVerdict pairs the control and kept steps and grades them by bar 7:
// FAIL on one step that passes on the control and fails on the kept set,
// else ESTABLISHED when at least lx67eMeasuredFloor steps pass on the
// control, else NOT ESTABLISHED.
func lx67eVerdict(control, kept []lx67BuildStep) (steps []lx67eStep, measured int, verdict string) {
	failed := false
	for i, c := range control {
		k := kept[i]
		s := lx67eStep{Platform: c.Platform, Step: c.Step, Cgo: c.Cgo, Control: c.OK, Kept: k.OK,
			ControlOutput: c.Output, KeptOutput: k.Output}
		switch {
		case c.OK && k.OK:
			s.Status = "pass"
			measured++
		case c.OK:
			s.Status = "B9 failure"
			measured++
			failed = true
		case k.OK:
			s.Status = "not measured, kept passes"
		default:
			s.Status = "not measured"
		}
		steps = append(steps, s)
	}
	switch {
	case failed:
		verdict = "FAIL"
	case measured >= lx67eMeasuredFloor:
		verdict = "ESTABLISHED"
	default:
		verdict = "NOT ESTABLISHED"
	}
	return steps, measured, verdict
}

type lx67eHoldoutPin struct {
	Repository, Commit, Provider, Release string
}

type lx67eReading struct {
	Subject      string      `json:"subject"`
	Release      string      `json:"release"`
	Commit       string      `json:"commit"`
	Provider     string      `json:"provider"`
	Go           string      `json:"go"`
	GoVersion    string      `json:"go_version"`
	Complete     bool        `json:"complete"`
	Kept         int         `json:"kept_files"`
	Needed       int         `json:"needed_directories"`
	Consumer     int         `json:"consumer_packages"`
	Measured     int         `json:"measured_steps"`
	Verdict      string      `json:"verdict"`
	Steps        []lx67eStep `json:"steps"`
	ControlDirty string      `json:"control_tree_changes,omitempty"`
}

func TestLX67eVerdict(t *testing.T) {
	mk := func(ok ...bool) []lx67BuildStep {
		var s []lx67BuildStep
		for i, o := range ok {
			s = append(s, lx67BuildStep{Platform: lx67Platforms[i/3], Step: []string{"build", "vet", "test"}[i%3], OK: o})
		}
		return s
	}
	all := func(v bool) []bool {
		b := make([]bool, 15)
		for i := range b {
			b[i] = v
		}
		return b
	}
	for _, tc := range []struct {
		name          string
		control, kept []bool
		measured      int
		verdict       string
	}{
		{"all pass", all(true), all(true), 15, "ESTABLISHED"},
		{"one kept failure", all(true), append(all(true)[:14], false), 15, "FAIL"},
		{"control fails the same", append(all(true)[:6], all(false)[:9]...), append(all(true)[:6], all(false)[:9]...), 6, "NOT ESTABLISHED"},
		{"nine measured", append(all(true)[:9], all(false)[:6]...), append(all(true)[:9], all(false)[:6]...), 9, "ESTABLISHED"},
		{"failure outweighs floor", append(all(false)[:14], true), all(false), 1, "FAIL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			steps, measured, verdict := lx67eVerdict(mk(tc.control...), mk(tc.kept...))
			if measured != tc.measured || verdict != tc.verdict || len(steps) != 15 {
				t.Fatalf("got %d measured %s over %d steps, want %d %s", measured, verdict, len(steps), tc.measured, tc.verdict)
			}
		})
	}
}

// TestLX67eHoldoutBuild runs B9 and its control on one holdout subject.
func TestLX67eHoldoutBuild(t *testing.T) {
	if os.Getenv("FATHOM_LX67E") != "1" {
		t.Skip("opt-in LX-67e: set FATHOM_LX67E=1")
	}
	data, err := os.ReadFile(lx67eHoldoutPinsFile)
	if err != nil {
		t.Fatal(err)
	}
	var pins struct{ Subjects []lx67eHoldoutPin }
	if err := json.Unmarshal(data, &pins); err != nil {
		t.Fatal(err)
	}
	goVersion := os.Getenv("FATHOM_LX67E_GO")
	for _, hp := range pins.Subjects {
		name := path.Base(hp.Repository)
		if only := os.Getenv("FATHOM_LX67E_ONLY"); only != "" && only != name {
			continue
		}
		t.Run(name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(filepath.Join(os.Getenv("FATHOM_LX67E_SUBJECTS"), name))
			if err != nil {
				t.Fatal(err)
			}
			if head, err := exec.Command("git", "-C", root, "rev-parse", "HEAD").Output(); err != nil || strings.TrimSpace(string(head)) != hp.Commit {
				t.Fatalf("%s: tree is not at the pin %s (%v)", name, hp.Commit, err)
			}
			pin := lx67Pin{Name: name, Commit: hp.Commit, Go: goVersion, Round4Provider: hp.Provider}
			consumer := func(d string) bool { return !lx67Under(d, hp.Provider) }
			provider := func(d string) bool { return lx67Under(d, hp.Provider) }
			// The provider by the pin, no -consumer flag (bar 2).
			r, _ := lx67Run(t, root, deps.NeedsOptions{Provider: hp.Provider})
			if !r.Complete {
				t.Fatalf("%s: the view reads not complete; B9 needs a complete reading", name)
			}
			ver, err := lx67GoCmd(pin, root, "linux/amd64", false, "version").Output()
			if err != nil {
				t.Fatal(err)
			}
			scratch := filepath.Join(t.TempDir(), "tree")
			lx67KeptTree(t, root, scratch, r, consumer, provider)
			pkgs, buildPkgs := lx67BuildPkgs(pin, scratch, r)
			noCgo := func(string) bool { return false }
			control := lx67BuildSteps(pin, root, pkgs, buildPkgs, noCgo)
			kept := lx67BuildSteps(pin, scratch, pkgs, buildPkgs, noCgo)
			steps, measured, verdict := lx67eVerdict(control, kept)
			g := lx67eReading{Subject: name, Release: hp.Release, Commit: hp.Commit, Provider: hp.Provider, Go: goVersion,
				GoVersion: strings.TrimSpace(string(ver)), Complete: r.Complete, Kept: len(r.Kept), Needed: len(r.Needed),
				Consumer: len(pkgs), Measured: measured, Verdict: verdict, Steps: steps}
			if st, err := exec.Command("git", "-C", root, "status", "--porcelain").Output(); err == nil {
				g.ControlDirty = strings.TrimSpace(string(st))
			}
			if out := os.Getenv("FATHOM_LX67E_OUT"); out != "" {
				b, _ := json.MarshalIndent(g, "", "  ")
				if err := os.MkdirAll(out, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(out, "lx67e-"+name+"-"+goVersion+".json"), append(b, '\n'), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for _, s := range steps {
				t.Logf("%s %s %s: control %v kept %v -> %s", name, s.Platform, s.Step, s.Control, s.Kept, s.Status)
				if s.Status == "B9 failure" {
					t.Errorf("B9 failure %s %s:\n%s", s.Platform, s.Step, s.KeptOutput)
				}
			}
			t.Logf("%s %s: %d of 15 measured, verdict %s", name, g.GoVersion, measured, verdict)
		})
	}
}

// TestLX67KeptTreeSkipsVCS: a consumer at the module root does not carry the
// subject's version-control metadata into the scratch tree, which would make
// the toolchain's VCS stamping read a partial repository.
func TestLX67KeptTreeSkipsVCS(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":        "module example.com/m\n\ngo 1.17\n",
		"main.go":       "package main\n\nfunc main() {}\n",
		".git/HEAD":     "ref: refs/heads/main\n",
		"assets/a.txt":  "a\n",
		"sub/.hg/store": "x\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scratch := filepath.Join(t.TempDir(), "tree")
	r := deps.NeedsReport{ConsumerDirs: []string{"."}}
	lx67KeptTree(t, root, scratch, r, func(string) bool { return true }, func(string) bool { return false })
	for _, want := range []string{"go.mod", "main.go", "assets/a.txt"} {
		if _, err := os.Stat(filepath.Join(scratch, want)); err != nil {
			t.Errorf("%s not copied: %v", want, err)
		}
	}
	for _, vcs := range []string{".git", "sub/.hg"} {
		if _, err := os.Stat(filepath.Join(scratch, vcs)); err == nil {
			t.Errorf("%s copied into the scratch tree", vcs)
		}
	}
}
