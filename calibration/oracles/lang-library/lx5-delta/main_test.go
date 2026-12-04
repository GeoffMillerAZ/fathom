package main

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestGradeRejectsWrongOccurrenceAndMissingChange(t *testing.T) {
	rev := revision{
		Path: "two.go", Before: []byte("package p; var A = 1; var B = 2"),
		After: []byte("package p; var A = 3; var B = 2"),
	}
	left, right, original := nativeControl(t, rev)
	valid := grade(rev, left, right, original)
	if valid.Changed != 1 || valid.TokensEqual != 1 || valid.InvalidEntries != 0 || valid.MissingEntries != 0 {
		t.Fatalf("unmodified fixture: %+v", valid)
	}
	for name, edit := range map[string]func(*view.DeltaDoc){
		"wrong identity": func(doc *view.DeltaDoc) { doc.Entries[0].Identity.Name = "B" },
		"wrong span": func(doc *view.DeltaDoc) {
			wrong := *doc.Entries[0].Before
			span := *wrong.Node
			span.StartByte++
			wrong.Node = &span
			doc.Entries[0].Before = &wrong
		},
		"wrong ordinal":        func(doc *view.DeltaDoc) { doc.Entries[0].Identity.Occurrence++ },
		"wrong classification": func(doc *view.DeltaDoc) { doc.Entries[0].Kind = "added" },
	} {
		t.Run(name, func(t *testing.T) {
			mutated := original
			mutated.Entries = slices.Clone(original.Entries)
			edit(&mutated)
			got := grade(rev, left, right, mutated)
			if got.InvalidEntries != 1 || got.MissingEntries != 1 {
				t.Fatalf("mutation passed either direction: %+v", got)
			}
		})
	}
	omitted := original
	omitted.Entries = nil
	got := grade(rev, left, right, omitted)
	if got.MissingEntries != 1 || got.InvalidEntries != 0 {
		t.Fatalf("omission check: %+v", got)
	}
	duplicate := original
	duplicate.Entries = append(slices.Clone(original.Entries), original.Entries[0])
	got = grade(rev, left, right, duplicate)
	if got.InvalidEntries != 1 || got.MissingEntries != 0 {
		t.Fatalf("duplicate check: %+v", got)
	}
}

func TestGradeRejectsInventedResidualCount(t *testing.T) {
	rev := revision{
		Path: "group.go", Before: []byte("package p; const (A, B = 1, 2)"),
		After: []byte("package p; const (A, B = 3, 2)"),
	}
	left, right, doc := nativeControl(t, rev)
	initial := grade(rev, left, right, doc)
	if initial.ResidualMismatch || initial.ResidualBefore != 2 || initial.ResidualAfter != 2 {
		t.Fatalf("invalid initial reading: %+v", initial)
	}
	doc.Residuals[0].After++
	if got := grade(rev, left, right, doc); !got.ResidualMismatch {
		t.Fatalf("invented residual count passed: %+v", got)
	}
}

func nativeControl(t *testing.T, rev revision) (lang.Result, lang.Result, view.DeltaDoc) {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	extract := func(src []byte) lang.Result {
		r, err := reader.Extract(t.Context(), lang.File{Path: rev.Path, Src: src})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	left, right := extract(rev.Before), extract(rev.After)
	return left, right, view.Delta(rev.Path, left, right, view.Sources{Before: rev.Before, After: rev.After})
}

func TestGradeRejectsLostContextOnlyChange(t *testing.T) {
	rev := revision{
		Path: "group.go", Before: []byte("package p; const (A int = iota; B)"),
		After: []byte("package p; const (A int64 = iota; B)"),
	}
	left, right, doc := nativeControl(t, rev)
	baseline := grade(rev, left, right, doc)
	if baseline.Changed != 2 || baseline.InvalidEntries != 0 || baseline.MissingEntries != 0 || baseline.ResidualMismatch {
		t.Fatalf("native context and product differ: %+v", baseline)
	}
	doc.Entries = slices.DeleteFunc(doc.Entries, func(e view.DeltaDocEntry) bool { return e.Identity.Name == "B" })
	if got := grade(rev, left, right, doc); got.MissingEntries != 1 {
		t.Fatalf("graded across an omitted context-only change: %+v", got)
	}
}
