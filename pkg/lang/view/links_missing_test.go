package view

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// An ignore file that was not read leaves a missing target open, and so does
// a path the tree does hold.
func TestMissingLinksGate(t *testing.T) {
	for _, tc := range []struct {
		name, target, status string
		file                 FileResult
	}{
		{"read", "a/gone", "missing", FileResult{Path: ".gitignore", Src: []byte("*.log\n")}},
		{"unread ignore", "a/gone", "unknown", FileResult{Path: ".gitignore", Err: "file-byte-limit"}},
		{"unread modules", "a/gone", "unknown", FileResult{Path: ".gitmodules", Err: "unreadable"}},
		{"ignored", "a/x.log", "unknown", FileResult{Path: ".gitignore", Src: []byte("*.log\n")}},
		{"unsupported kind", "a/gone", "unknown", FileResult{Path: ".gitignore", Src: []byte("gone/\n")}},
		{"holds files", "a", "unknown", FileResult{Path: "b", Result: lang.Result{}}},
	} {
		links := []Link{{Status: "unknown"}}
		links[0].missing(tc.target)
		got := GateMissingLinks(links, []FileResult{{Path: "a/kept"}, tc.file})[0]
		if got.Status != tc.status || (got.Target != nil) != (tc.status == "missing") {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
}

// Distinct missing names can share a module, source block and line.
// Their output order must not depend on the order of a map traversal.
func TestMissingLinksOrderByTargetName(t *testing.T) {
	missing := func(key string) Link {
		return Link{
			Family: "terraform", Edge: "references", Strategy: "module-name",
			From: LinkEnd{Path: "main.tf", Key: "main.module.app"}, Line: 31,
			Status: "missing", Reason: reasonNoName, Target: &LinkEnd{Path: ".", Key: key},
		}
	}
	a, b := missing("var.region"), missing("var.subnet")
	for _, order := range [][]Link{{a, b}, {b, a}} {
		got := finishLinks(order, nil)
		if len(got) != 2 {
			t.Fatalf("got %d links, want 2", len(got))
		}
		if got[0].Target.Key != "var.region" || got[1].Target.Key != "var.subnet" {
			t.Errorf("missing target order = %v, %v", got[0].Target, got[1].Target)
		}
	}
}
