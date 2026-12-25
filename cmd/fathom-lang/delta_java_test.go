package main

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestReviewListsJavaEntriesAsAbsenceUnmeasured(t *testing.T) {
	oldDir, newDir := t.TempDir(), t.TempDir()
	writeReviewTree(t, oldDir, map[string]string{"C.java": "class C {\n  void f() { one(); }\n}\n"})
	writeReviewTree(t, newDir, map[string]string{"C.java": "class C {\n  void f() { two(); }\n}\n"})
	out, stderr, _ := runCmd(t, "review", oldDir, newDir)
	var rep view.ReviewDoc
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatal(stderr, err)
	}
	var got []string
	for _, f := range rep.Symbols.Files {
		for _, e := range f.Entries {
			got = append(got, f.Path+" "+e.Kind+" "+e.Identity.Name)
		}
	}
	want := []view.ReviewUnknownFile{{Path: "C.java", Reason: view.ReviewAbsenceUnmeasured}}
	if !slices.Equal(got, []string{"C.java changed C", "C.java changed C.f"}) || !slices.Equal(rep.Symbols.Unknown, want) {
		t.Fatalf("entries %q unknown %+v", got, rep.Symbols.Unknown)
	}
}
