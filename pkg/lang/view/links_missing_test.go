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
