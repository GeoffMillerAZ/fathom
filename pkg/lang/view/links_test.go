package view_test

import (
	"cmp"
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestLinksComposeInclude(t *testing.T) {
	src := view.FileResult{Path: "compose.yaml", Result: lang.Result{
		Dialect: "docker-compose",
		Symbols: []lang.Symbol{{Kind: "ComposeFile", Key: "compose.yaml"}},
		References: []lang.Reference{
			{Edge: "includes", To: "other/compose.yaml", Strategy: "repo-path", Line: 2},
			{Edge: "includes", To: "missing/compose.yaml", Strategy: "repo-path", Line: 3},
			{Edge: "includes", To: "unreadable/compose.yaml", Strategy: "repo-path", Line: 4},
			{Edge: "includes", To: "ambiguous/compose.yaml", Strategy: "repo-path", Line: 5},
			{Edge: "includes", To: "folder/sub/compose.yaml", Strategy: "repo-path", Line: 6},
		},
	}}
	dst := view.FileResult{Path: "other/compose.yaml", Result: lang.Result{
		Dialect: "docker-compose",
		Symbols: []lang.Symbol{{Kind: "ComposeFile", Key: "other.compose.yaml"}},
	}}
	broken := view.FileResult{Path: "unreadable/compose.yaml", Err: "file-byte-limit"}
	duplicate := view.FileResult{Path: "ambiguous/compose.yaml", Result: dst.Result}
	blocked := view.FileResult{Path: "folder", Err: "unreadable"}
	input := []view.FileResult{src, dst, broken, duplicate, duplicate, blocked}
	got := view.Links(input)
	if len(got) != 5 {
		t.Fatalf("links: %#v", got)
	}
	for i, reason := range []string{"", "target-not-in-tree", "unreadable", "ambiguous", "unreadable"} {
		link := got[i]
		if link.Family != "docker-compose" || link.Edge != "includes" || link.Strategy != "repo-path" ||
			link.Line != i+2 || link.From.Path != src.Path || link.From.Key != "compose.yaml" || link.Reason != reason {
			t.Errorf("link %d: %+v", i, link)
		}
		if i == 0 {
			if link.Status != "linked" || link.To == nil || link.To.Path != dst.Path || link.To.Key != "other.compose.yaml" {
				t.Errorf("local link: %+v", link)
			}
		} else if want := map[int]string{1: "missing"}[i]; link.Status != cmp.Or(want, "unknown") || link.To != nil {
			t.Errorf("unknown link: %+v", link)
		}
	}
	slices.Reverse(input)
	if again := view.Links(input); !reflect.DeepEqual(again, got) {
		t.Fatalf("reordered inputs changed output: %+v", again)
	}
}

func TestLinksComposeIncludeUnderUnreadableRoot(t *testing.T) {
	source := view.FileResult{Path: "compose.yaml", Result: lang.Result{
		Dialect: "docker-compose",
		References: []lang.Reference{
			{Edge: "includes", To: "missing/compose.yaml", Strategy: "repo-path", Line: 2},
		},
	}}
	links := view.Links([]view.FileResult{{Path: ".", Err: "unreadable"}, source})
	if len(links) != 1 || links[0].Reason != "unreadable" {
		t.Fatalf("partial root: %+v", links)
	}
}
