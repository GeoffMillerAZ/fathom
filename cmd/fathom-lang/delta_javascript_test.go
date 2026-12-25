package main

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestDeltaJavaScriptCommandAndTree(t *testing.T) {
	before, after := "function f() { return 1 }\n", "function f() { return 2 }\n"
	names := func(docs ...view.DeltaDoc) []string {
		out := []string{}
		for _, d := range docs {
			for _, e := range d.Entries {
				out = append(out, d.Path+" "+e.Kind+" "+e.Identity.Name)
			}
		}
		return out
	}

	root := t.TempDir()
	writeReviewTree(t, root, map[string]string{"old.js": before, "new.js": after})
	out, stderr, code := runCmd(t, "delta", "-root", root, "old.js", "new.js")
	var doc deltaReport
	if err := json.Unmarshal([]byte(out), &doc); err != nil || code != 0 {
		t.Fatal(code, stderr, err)
	}
	if got := names(doc.DeltaDoc); !slices.Equal(got, []string{"new.js changed f"}) {
		t.Fatalf("delta %v %+v", got, doc.Residuals)
	}

	oldDir, newDir := t.TempDir(), t.TempDir()
	writeReviewTree(t, oldDir, map[string]string{"a.js": before, "gone.mjs": "function g() {}\n", "n.txt": "1"})
	writeReviewTree(t, newDir, map[string]string{"a.js": after, "n.txt": "2"})
	out, stderr, code = runCmd(t, "treedelta", "-symbols", oldDir, newDir)
	var tree treeDeltaReport
	if err := json.Unmarshal([]byte(out), &tree); err != nil || code != 0 {
		t.Fatal(code, stderr, err)
	}
	want := []string{"a.js changed f", "gone.mjs removed g"}
	if got := names(tree.JavaScript...); !slices.Equal(got, want) {
		t.Fatalf("treedelta %v, want %v: %s", got, want, out)
	}
}
