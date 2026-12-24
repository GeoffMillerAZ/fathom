package extractor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func ghaTriggerFacts(t *testing.T, path, src string) []string {
	t.Helper()
	x, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	result, err := x.ExtractDoorDoc("fixture", path, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range result.Facts {
		if f.Key == ghaTriggerKey || f.Key == ghaPersistKey || f.Key == ghaRefKey {
			got = append(got, fmt.Sprintf("%s %s %d %s", f.Entity, strings.TrimPrefix(strings.TrimPrefix(f.Key, "gha."), "workflow."), f.Line, f.Value))
		}
	}
	for _, u := range result.Unresolved {
		if u.Edge == ghaTriggerKey || u.Edge == ghaPersistKey || u.Edge == ghaRefKey {
			got = append(got, fmt.Sprintf("%s %s %d unknown:%s", u.From, strings.TrimPrefix(strings.TrimPrefix(u.Edge, "gha."), "workflow."), u.Line, u.Reason))
		}
	}
	return got
}

func TestGHATriggersEvents(t *testing.T) {
	for on, want := range map[string][]string{
		"on: push":                            {"w trigger 2 push"},
		"\"on\": [push, pull_request_target]": {"w trigger 2 push", "w trigger 2 pull_request_target"},
		"on:\n  workflow_run:\n    types: [completed]\n  push:": {"w trigger 3 workflow_run", "w trigger 5 push"},
		"on: []":                  {"w trigger 2 unknown:empty-on"},
		"on: {}":                  {"w trigger 2 unknown:empty-on"},
		"on:":                     {"w trigger 2 unknown:empty-on"},
		"x: 1":                    {"w trigger 1 unknown:missing-on"},
		"on: ${{ vars.EVENT }}":   {"w trigger 2 unknown:unreadable-event"},
		"on: [push, [nested]]":    {"w trigger 2 push", "w trigger 2 unknown:unreadable-event"},
		"on: push\non: issues":    {"w trigger 1 unknown:ambiguous-on"},
		"on:\n  <<: {push: null}": {"w trigger 3 unknown:unreadable-event"},
	} {
		got := ghaTriggerFacts(t, ".github/workflows/w.yml", "name: w\n"+on+"\njobs:\n  j:\n    runs-on: x\n    steps: []\n")
		if !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", on, got, want)
		}
	}
}

func TestGHATriggersCheckoutClasses(t *testing.T) {
	for with, want := range map[string][2]string{
		"{}":                           {"not-set", "not-set"},
		"{persist-credentials: false}": {"off", "not-set"},
		"{Persist-Credentials: 'TRUE', REF: main}":                                              {"on", "literal"},
		"{persist-credentials: '${{ inputs.p }}', ref: '${{ github.sha }}'}":                    {"expression", "expression"},
		"{persist-credentials: maybe, ref: ''}":                                                 {"unknown:unsupported-value", "literal"},
		"{ref: '${{ github.event.pull_request.head.sha }}'}":                                    {"not-set", "fork-head"},
		"{ref: \"${{ github['event']['Pull_Request'].HEAD.ref }}\"}":                            {"not-set", "fork-head"},
		"{ref: '${{ github.head_ref || github.ref }}'}":                                         {"not-set", "fork-head"},
		"{ref: '${{ github.event.workflow_run.head_branch }}'}":                                 {"not-set", "fork-head"},
		"{ref: '${{ github.event.workflow_run.pull_requests[0].head.sha }}'}":                   {"not-set", "fork-head"},
		"{ref: '${{ github.event.pull_request.merge_commit_sha }}'}":                            {"not-set", "fork-head"},
		"{ref: 'refs/pull/${{ github.event.number }}/merge'}":                                   {"not-set", "fork-head"},
		"{ref: refs/pull/7/head}":                                                               {"not-set", "fork-head"},
		"{ref: \"${{ format('refs/pull/{0}/merge', inputs.n) }}\"}":                             {"not-set", "fork-head"},
		"{ref: '${{ github.event.pull_request.base.sha }}'}":                                    {"not-set", "expression"},
		"{ref: '${{ github.event.workflow_run.id }}'}":                                          {"not-set", "expression"},
		"{ref: \"${{ 'github.head_ref' }}\"}":                                                   {"not-set", "expression"},
		"{repository: '${{ github.event.pull_request.head.repo.full_name }}'}":                  {"not-set", "fork-head"},
		"{ref: main, repository: '${{ github.event.workflow_run.head_repository.full_name }}'}": {"not-set", "fork-head"},
		"{ref: '${{ unclosed'}":                                                                 {"not-set", "unknown:unterminated-expression"},
		"{ref: '${{ \"x\" }}'}":                                                                 {"not-set", "unknown:expression-parse"},
		"{ref: [a]}":                                                                            {"not-set", "unknown:unreadable-input"},
		"{ref: a, Ref: b}":                                                                      {"not-set", "unknown:ambiguous-input"},
		"'${{ fromJSON(inputs.with) }}'":                                                        {"unknown:unreadable-with", "unknown:unreadable-with"},
		"{<<: {persist-credentials: false}}":                                                    {"unknown:merge-key", "unknown:merge-key"},
	} {
		src := "on: push\njobs:\n  j:\n    steps:\n      - uses: Actions/Checkout@v4\n        with: " + with + "\n"
		got := ghaTriggerFacts(t, ".github/workflows/w.yml", src)
		var values []string
		for _, line := range got {
			if strings.HasPrefix(line, "j/steps[0] ") {
				values = append(values, line[strings.LastIndex(line, " ")+1:])
			}
		}
		slices.Sort(values)
		sorted := []string{want[0], want[1]}
		slices.Sort(sorted)
		if !slices.Equal(values, sorted) {
			t.Errorf("%s: %q, want %q", with, values, want)
		}
	}
}

func TestGHATriggersCheckoutSteps(t *testing.T) {
	src := `on: push
jobs:
  j:
    steps:
      - uses: actions/checkout/sub@v4
      - uses: other/checkout@v4
      - &co
        uses: actions/checkout@0123456789012345678901234567890123456789
        with:
          ref: main
      - *co
      - parallel:
          - uses: actions/checkout@v4
  k:
    steps: ${{ fromJSON(inputs.steps) }}
`
	want := []string{
		"w trigger 1 push",
		"j/steps[2] checkout.persist 8 not-set",
		"j/steps[2] checkout.ref 10 literal",
		"j/steps[3] checkout.persist 8 not-set",
		"j/steps[3] checkout.ref 10 literal",
		"j/steps[4]/parallel[0] checkout.persist 13 not-set",
		"j/steps[4]/parallel[0] checkout.ref 13 not-set",
		"k/steps checkout.persist 15 unknown:unreadable-steps",
		"k/steps checkout.ref 15 unknown:unreadable-steps",
	}
	if got := ghaTriggerFacts(t, ".github/workflows/w.yml", "name: w\n"+src); !slices.Equal(got, shiftLines(want)) {
		t.Errorf("%q", got)
	}
	action := "name: a\nruns:\n  using: composite\n  steps:\n    - uses: actions/checkout@v4\n"
	want = []string{"a/steps[0] checkout.persist 5 not-set", "a/steps[0] checkout.ref 5 not-set"}
	if got := ghaTriggerFacts(t, "a/action.yml", action); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

// A merge key is not expanded, so steps it may supply are unknown.
func TestGHATriggersMergedSteps(t *testing.T) {
	const workflow, action = ".github/workflows/w.yml", "a/action.yml"
	const anchor = "x: &s {steps: [{uses: actions/checkout@v4}]}\n"
	for _, c := range []struct{ path, src, owner, unknown string }{
		{workflow, "name: w\non: push\n" + anchor + "jobs:\n  j:\n    <<: *s\n", "j/steps", "6 unknown:merge-key"},
		{action, "name: a\n" + anchor + "runs:\n  using: composite\n  <<: *s\n", "a/steps", "4 unknown:merge-key"},
		{action, "name: a\nruns: ${{ inputs.runs }}\n", "a/steps", "2 unknown:unreadable-runs"},
		{action, "name: a\nruns:\n  using: node20\n  main: i.js\n", "", ""},
	} {
		var want []string
		if c.owner != "" {
			want = []string{c.owner + " checkout.persist " + c.unknown, c.owner + " checkout.ref " + c.unknown}
		}
		got := slices.DeleteFunc(ghaTriggerFacts(t, c.path, c.src), func(line string) bool { return !strings.Contains(line, " checkout.") })
		if !slices.Equal(got, want) {
			t.Errorf("%q: %q, want %q", c.src, got, want)
		}
	}
}

// shiftLines moves expected lines down by the name line put before the source.
func shiftLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		f := strings.Fields(line)
		var n int
		fmt.Sscan(f[2], &n)
		f[2] = fmt.Sprint(n + 1)
		out[i] = strings.Join(f, " ")
	}
	return out
}

// testdata/ghatriggers holds hand written workflows. native.json is what
// GitHub's workflow parser, zizmor and Scorecard report on them, written by
// calibration/oracles/lang-library/lp2-55b.
func TestGHATriggersAgreeWithNativeTools(t *testing.T) {
	const dir = "testdata/ghatriggers"
	var native map[string]struct {
		Events []string `json:"events"`
		// Inputs maps a checkout step to the inputs GitHub's parser reads.
		Inputs     map[string][]string `json:"inputs"`
		Artipacked []string            `json:"artipacked"`
		Untrusted  []string            `json:"untrusted"`
	}
	data, err := os.ReadFile(dir + "/native.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &native); err != nil {
		t.Fatal(err)
	}
	names, err := filepath.Glob(dir + "/*.yml")
	if err != nil || len(names) != len(native) || len(names) == 0 {
		t.Fatalf("%d fixtures, %d records, %v", len(names), len(native), err)
	}
	x, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	// Scorecard reports any ref that reads the pull request. This one reads
	// its base, so it is not the fork's head.
	base := map[string]string{"target.yml": "build/steps[2]"}
	untrusted := 0
	for _, name := range names {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		result, err := x.ExtractDoorDoc("fixture", ".github/workflows/"+filepath.Base(name), src)
		if err != nil {
			t.Fatal(err)
		}
		want := native[filepath.Base(name)]
		var events, steps, kept, forks []string
		for _, f := range result.Facts {
			switch f.Key {
			case ghaTriggerKey:
				events = append(events, f.Value)
			case ghaPersistKey:
				steps = append(steps, f.Entity)
				if (f.Value == "not-set") == slices.Contains(want.Inputs[f.Entity], "persist-credentials") {
					t.Errorf("%s %s: persist %s, native inputs %q", name, f.Entity, f.Value, want.Inputs[f.Entity])
				}
				if f.Value != "off" {
					kept = append(kept, f.Entity)
				}
			case ghaRefKey:
				given := slices.Contains(want.Inputs[f.Entity], "ref")
				if f.Value == "fork-head" {
					forks = append(forks, f.Entity)
				} else if (f.Value == "not-set") == given {
					t.Errorf("%s %s: ref %s, native inputs %q", name, f.Entity, f.Value, want.Inputs[f.Entity])
				}
			}
		}
		if !slices.ContainsFunc(events, func(e string) bool { return e == "pull_request_target" || e == "workflow_run" }) {
			forks = nil
		}
		var inputs []string
		for step := range want.Inputs {
			inputs = append(inputs, step)
		}
		for _, list := range [][]string{events, want.Events, steps, inputs, kept, want.Artipacked} {
			slices.Sort(list)
		}
		want.Untrusted = slices.DeleteFunc(want.Untrusted, func(step string) bool { return step == base[filepath.Base(name)] })
		slices.Sort(forks)
		slices.Sort(want.Untrusted)
		untrusted += len(forks)
		if !slices.Equal(events, want.Events) {
			t.Errorf("%s: events %q, native %q", name, events, want.Events)
		}
		if !slices.Equal(steps, inputs) {
			t.Errorf("%s: checkout steps %q, native %q", name, steps, inputs)
		}
		if !slices.Equal(kept, want.Artipacked) {
			t.Errorf("%s: credentials not off %q, zizmor %q", name, kept, want.Artipacked)
		}
		if !slices.Equal(forks, want.Untrusted) {
			t.Errorf("%s: fork-head %q, Scorecard %q", name, forks, want.Untrusted)
		}
	}
	if untrusted == 0 {
		t.Error("no fixture has an untrusted checkout")
	}
}
