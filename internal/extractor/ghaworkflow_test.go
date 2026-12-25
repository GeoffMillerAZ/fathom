package extractor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const actionlintCases = "../../calibration/oracles/lang-library/lp2-85/cases.json"

// judged is the YAML check, then the structure check of a file that parses.
func judged(x *GitHubActionsDocExtractor, path string, src []byte) SyntaxReport {
	r := x.documentSyntax(path, src)
	if r.Positions == nil || r.Count != 0 {
		return r
	}
	if s, ok := ReadNativeStructure(x, path, src); ok {
		return s
	}
	return r
}

func TestWorkflowStructureAgreesWithActionlint(t *testing.T) {
	x, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	read := func(src []byte) int {
		r := judged(x, ".github/workflows/m.yml", src)
		if r.Positions == nil {
			t.Fatal("check did not finish")
		}
		return r.Count
	}
	seeds, err := filepath.Glob("testdata/workflowstructure/*.yml")
	if err != nil || len(seeds) == 0 {
		t.Fatal("no seeds", err)
	}
	for _, seed := range seeds {
		src, err := os.ReadFile(seed)
		if err != nil {
			t.Fatal(err)
		}
		if n := read(src); n != 0 {
			t.Errorf("%s: actionlint accepts it, got %d errors", seed, n)
		}
	}
	data, err := os.ReadFile(actionlintCases)
	if err != nil {
		t.Fatal(err)
	}
	var recorded struct {
		Seeds map[string]string
		Cases []struct {
			Name, Insert string
			At, Delete   int
		}
	}
	if err := json.Unmarshal(data, &recorded); err != nil || len(recorded.Cases) != 500 {
		t.Fatal("want 500 cases", len(recorded.Cases), err)
	}
	cases := recorded.Cases
	found := 0
	for _, c := range cases {
		name, _, _ := strings.Cut(c.Name, "/")
		base := recorded.Seeds[name]
		if base == "" {
			t.Fatal("no seed for", c.Name)
		}
		if read([]byte(base[:c.At]+c.Insert+base[c.At+c.Delete:])) > 0 {
			found++
		} else {
			t.Log("missed", c.Name)
		}
	}
	if found*10 < len(cases)*9 {
		t.Fatalf("not clean on %d of %d rejected mutants", found, len(cases))
	}
}

func TestWorkflowStructureCases(t *testing.T) {
	x, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	const job = "on: push\njobs:\n  a:\n    runs-on: x\n"
	for _, c := range []struct {
		name, path, src string
		errors          int
	}{
		{"empty", "", "", 1},
		{"no jobs", "", "on: push\n", 1},
		{"no jobs map", "", "on: push\njobs: {}\n", 1},
		{"jobs list", "", "on: push\njobs: [a]\n", 1},
		{"no steps", "", job, 1},
		{"no runs-on", "", "on: push\njobs:\n  a:\n    steps:\n      - run: x\n", 1},
		{"empty needs", "", job + "    needs: []\n    steps:\n      - run: x\n", 0},
		{"with on a job of steps", "", job + "    with: {a: b}\n    steps:\n      - run: x\n", 1},
		{"unknown keys", "", "zz: 1\n" + job + "    zz: 1\n    steps:\n      - run: x\n", 2},
		{"new keys", "", "cache-mode: x\n" + job + "    concurrency: {group: g, queue: max}\n    steps:\n      - parallel:\n          - run: x\n      - run: y\n        background: true\n      - wait-all:\n", 0},
		{"recursive alias", "", "on: push\njobs:\n  a:\n    runs-on: x\n    steps: &s\n      - parallel: *s\n", -1},
		{"nested folder", ".github/workflows/scripts/p.yml", "model: x\n", 0},
		{"under a root", "a/.github/workflows/p.yml", "model: x\n", 3},
		{"action", "action.yml", "name: x\n", 0},
	} {
		if c.path == "" {
			c.path = ".github/workflows/m.yml"
		}
		r := judged(x, c.path, []byte(c.src))
		if c.errors < 0 {
			if r.Positions != nil && r.Count == 0 {
				t.Errorf("%s: read clean", c.name)
			}
		} else if r.Count != c.errors {
			t.Errorf("%s: %d errors %v, want %d", c.name, r.Count, r.Positions, c.errors)
		}
	}
}
