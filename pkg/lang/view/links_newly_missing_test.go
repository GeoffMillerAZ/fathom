package view

import (
	"slices"
	"testing"
)

func TestNewlyMissing(t *testing.T) {
	broken := func(from, target string, line int) Link {
		return Link{Family: "markdown", Edge: "link", From: LinkEnd{Path: from}, Line: line, Status: "missing", Target: &LinkEnd{Path: target}}
	}
	for _, tc := range []struct {
		name     string
		old, new []Link
		want     []int // lines listed
	}{
		{"moved line", []Link{broken("a.md", "x", 1)}, []Link{broken("a.md", "x", 9)}, nil},
		{"duplicate reference in one file", []Link{broken("a.md", "x", 1)}, []Link{broken("a.md", "x", 1), broken("a.md", "x", 2)}, []int{2}},
		{"deleted target with unchanged source", []Link{{Family: "markdown", Edge: "link", From: LinkEnd{Path: "a.md"}, Line: 1, Status: "linked", To: &LinkEnd{Path: "x"}}},
			[]Link{broken("a.md", "x", 1)}, []int{1}},
		{"incomplete old", []Link{{Family: "markdown", Edge: "link", From: LinkEnd{Path: "a.md"}, Line: 1, Status: "unknown", Reason: "unreadable"}},
			[]Link{broken("a.md", "x", 1)}, []int{1}},
		{"other source file", []Link{broken("a.md", "x", 1)}, []Link{broken("b.md", "x", 1)}, []int{1}},
	} {
		got := NewlyMissing(tc.old, tc.new)
		var lines []int
		for _, l := range got {
			lines = append(lines, l.Line)
		}
		if got == nil || !slices.Equal(lines, tc.want) {
			t.Errorf("%s: lines %v, want %v", tc.name, lines, tc.want)
		}
	}
}
