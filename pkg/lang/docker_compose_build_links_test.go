package lang_test

import (
	"context"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestComposeMergedAndGitHubBuildLinks(t *testing.T) {
	const source = `x-build: &build {build: ./app}
x-plain: &plain {restart: always}
services:
  merged: {<<: *build}
  listed:
    <<: [*plain, *build]
    image: example/listed:1
  plain: {<<: *plain, image: example/plain:1}
  remote: {build: github.com/org/repo}
  mapped: {build: {context: github.com/org/repo}}
  local: {build: ./github.com/org/repo}
`
	got, err := newReader(t).Extract(context.Background(), lang.File{Path: "compose.yaml", Src: []byte(source)})
	if err != nil {
		t.Fatal(err)
	}
	links := view.Links([]view.FileResult{
		{Path: "compose.yaml", Result: got},
		{Path: "app/Dockerfile", Result: lang.Result{Skipped: lang.SkipUnclassified}},
		{Path: "github.com/org/repo/Dockerfile", Result: lang.Result{Skipped: lang.SkipUnclassified}},
	})
	want := map[string]string{
		"compose.merged": "needs-render",
		"compose.listed": "needs-render",
		"compose.remote": "remote",
		"compose.mapped": "remote",
		"compose.local":  "github.com/org/repo/Dockerfile",
	}
	for _, link := range links {
		if link.Edge != "build_dockerfile" {
			continue
		}
		outcome := link.Reason
		if link.To != nil {
			outcome = link.To.Path
		}
		if expected := want[link.From.Key]; expected != outcome {
			t.Errorf("site %+v resolved as %q, want %q", link, outcome, expected)
		}
		delete(want, link.From.Key)
	}
	if len(want) != 0 {
		t.Errorf("missing sites: %+v", want)
	}
}

// The github.com/ rule is for build contexts. An include keeps its operand.
func TestComposeIncludeGitHubPrefixKeepsOperand(t *testing.T) {
	got, err := newReader(t).Extract(context.Background(),
		lang.File{Path: "compose.yaml", Src: []byte("include:\n  - github.com/org/repo.yaml\n")})
	if err != nil {
		t.Fatal(err)
	}
	for _, link := range view.Links([]view.FileResult{{Path: "compose.yaml", Result: got}}) {
		if link.Edge == "includes" && len(link.Operands) == 1 && link.Operands[0].Range != nil {
			return
		}
	}
	t.Errorf("no include operand: %+v", got.References)
}
