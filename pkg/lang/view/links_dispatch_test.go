package view

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestTreeLinkJoinerReceivesTheCompleteTreeOnce(t *testing.T) {
	files := []FileResult{
		{Path: "chart/Chart.yaml", Result: lang.Result{Dialect: "sample"}},
		{Path: "chart/values.schema.json", Result: lang.Result{Dialect: "json-schema"}},
		{Path: "chart/templates", Err: "unreadable"},
	}
	index := make(map[string][]FileResult)
	for _, f := range files {
		index[f.Path] = append(index[f.Path], f)
	}
	calls := 0
	joiner := linkJoiner{
		family: "sample",
		joinTree: func(tree []FileResult, byPath map[string][]FileResult, out []Link) []Link {
			calls++
			if len(tree) != len(files) || byPath[files[1].Path][0].Result.Dialect != "json-schema" ||
				byPath[files[2].Path][0].Err != "unreadable" {
				t.Fatalf("incomplete tree or index: %+v, %+v", tree, byPath)
			}
			return append(out, Link{Family: "sample"})
		},
	}
	got := joiner.appendLinks(files, index, []Link{{Family: "existing"}})
	if calls != 1 || len(got) != 2 || got[0].Family != "existing" || got[1].Family != "sample" {
		t.Fatalf("tree dispatch calls=%d links=%+v", calls, got)
	}
}
