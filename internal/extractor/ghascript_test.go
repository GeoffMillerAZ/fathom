package extractor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestGHAScriptExpressionsClasses(t *testing.T) {
	for source, want := range map[string]string{
		"github.event.issue.title":                                             "untrusted:github.event.issue.title",
		"github['event']['Issue'].TITLE":                                       "untrusted:github.event.issue.title",
		"github.event.commits[0].author.email":                                 "untrusted:github.event.commits.*.author.email",
		"github.event.commits.*.message":                                       "untrusted:github.event.commits.*.message",
		"format('{0}{1}', github.event.*.id, github.event.commits[0].message)": "untrusted:github.event.commits.*.message",
		"format('{0}', github.head_ref)":                                       "untrusted:github.head_ref",
		"(github.event).comment.body == 'x'":                                   "untrusted:github.event.comment.body",
		"contains(github.event.issue.title, 'x')":                              "trusted",
		"github.event.issue.number":                                            "trusted",
		"github.event.workflow_run.head_branch":                                "untrusted:github.event.workflow_run.head_branch",
		"github.event.workflow_run.head_commit.message":                        "untrusted:github.event.workflow_run.head_commit.message",
		"github.event.workflow_run.head_commit.author.name":                    "untrusted:github.event.workflow_run.head_commit.author.name",
		"github.event.workflow_run.head_commit.author.email":                   "untrusted:github.event.workflow_run.head_commit.author.email",
		"github.event.workflow_run.display_title":                              "untrusted:github.event.workflow_run.display_title",
		"github.event.workflow_run.head_commit.committer.name":                 "untrusted:github.event.workflow_run.head_commit.committer.name",
		"github.event.workflow_run.head_commit.committer.email":                "untrusted:github.event.workflow_run.head_commit.committer.email",
		"github.event.workflow_run.head_repository.default_branch":             "untrusted:github.event.workflow_run.head_repository.default_branch",
		"github.event.workflow_run.head_repository.description":                "untrusted:github.event.workflow_run.head_repository.description",
		"github.event.workflow_run.head_sha":                                   "trusted",
		"toJSON(github.event.workflow_run.head_commit)":                        "unknown:untrusted-parent",
		"secrets.TOKEN":                               "trusted",
		"env.TITLE":                                   "indirect",
		"steps.one.outputs.value":                     "indirect",
		"needs.one.result":                            "indirect",
		"inputs.name || 'x'":                          "indirect",
		"github.event.inputs.name":                    "indirect",
		"toJSON(matrix)":                              "indirect",
		"toJSON(github.event)":                        "unknown:untrusted-parent",
		"github.event[matrix.key]":                    "unknown:computed-index",
		"other.value":                                 "unknown:unknown-context",
		"github.event.issue.title +":                  "unknown:parse",
		`"double"`:                                    "unknown:parse",
		"github.event.pull_request.head.repo.fork":    "trusted",
		"github.event.pull_request.head.ref || env.A": "untrusted:github.event.pull_request.head.ref",
	} {
		if got := classifyGHAScriptExpression(source); got != want {
			t.Errorf("%s: %s, want %s", source, got, want)
		}
	}
}

func TestGHAScriptExpressionsLinesAndSteps(t *testing.T) {
	src := []byte(`name: Check
on: push
jobs:
  check:
    runs-on: ubuntu-latest
    env:
      TITLE: ${{ github.event.issue.title }}
    steps:
      - run: echo "$TITLE"
      - run: |
          true

          echo ${{ github.head_ref }} ${{ env.A }}
      - run: >-
          echo
          ${{ format('${{', github.sha) }}
          ${{ runner.os }}
      - run: "echo ${{ unclosed"
      - uses: actions/github-script@v7
        with:
          script: return ${{ vars.A }}
      - uses: actions/checkout@v4
        with:
          script: ${{ github.head_ref }}
`)
	x, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	result, err := x.ExtractDoorDoc("fixture", ".github/workflows/check.yaml", src)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, fact := range result.Facts {
		if fact.Key == ghaScriptKey {
			got = append(got, fmt.Sprintf("%s %d %s", fact.Entity, fact.Line, fact.Value))
		}
	}
	want := []string{
		"check/steps[1] 13 untrusted:github.head_ref",
		"check/steps[1] 13 indirect",
		"check/steps[2] 16 trusted",
		"check/steps[2] 17 trusted",
		"check/steps[3] 18 unknown:unterminated",
		"check/steps[4] 21 trusted",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("facts: %q", got)
	}
}

// testdata/ghascript holds hand written workflows. actionlint.txt is what
// actionlint reports on them, written by calibration/oracles/lang-library/lp2-55a.
func TestGHAScriptExpressionsAgreeWithActionlint(t *testing.T) {
	const dir = "testdata/ghascript"
	names, err := filepath.Glob(dir + "/*.yml")
	if err != nil {
		t.Fatal(err)
	}
	x, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	entries := map[string]bool{}
	for _, name := range names {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		result, err := x.ExtractDoorDoc("fixture", ".github/workflows/fixture.yml", src)
		if err != nil {
			t.Fatal(err)
		}
		for _, fact := range result.Facts {
			list, found := strings.CutPrefix(fact.Value, "untrusted:")
			if fact.Key != ghaScriptKey || !found {
				continue
			}
			got = append(got, fmt.Sprintf("%s %d %s", filepath.Base(name), fact.Line, list))
			if filepath.Base(name) != "shapes.yml" {
				entries[list] = true
			}
		}
	}
	native, err := os.ReadFile(dir + "/actionlint.txt")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(string(native)), "\n")
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("reader and actionlint differ:\n%q\n%q", got, want)
	}
	for _, entry := range ghaUntrusted {
		if !entries[entry] {
			t.Errorf("no fixture for %s", entry)
		}
	}
}
