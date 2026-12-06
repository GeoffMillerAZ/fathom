package main

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestRejectsCorruptedComparisons(t *testing.T) {
	const kind = "PythonFunc"
	base := witness{Path: "sample.py", Entries: []entry{{
		Change: "changed", Kind: kind, Name: "f", Shape: "function", Regions: []string{"body"},
		Before: []int{0, 20}, After: []int{0, 20},
	}}}
	row := view.DeltaDocEntry{
		Kind: "changed", Identity: view.DeltaIdentity{Dialect: "python", Kind: kind, Name: "f", Owner: "sample", Occurrence: 1},
		Before: &lang.Symbol{Node: &lang.SourceRange{StartByte: 0, EndByte: 20}, BodyFingerprint: "old"},
		After:  &lang.Symbol{Node: &lang.SourceRange{StartByte: 0, EndByte: 20}, BodyFingerprint: "new"},
	}
	rows := [2]map[identity]int{{{kind, "f"}: 1}, {{kind, "f"}: 1}}
	module := view.DeltaDocResidual{Record: "<module>", Reason: "outside-exact-scope", Before: 1, After: 1}
	check := func(w witness, entries ...view.DeltaDocEntry) tally {
		result := fresh()
		result.gradeDelta(w, view.DeltaDoc{Entries: entries, Residuals: []view.DeltaDocResidual{module}}, rows)
		return result
	}
	if got := check(base, row); len(got.Defects) != 0 {
		t.Fatalf("valid comparison: %v", got.Defects)
	}
	assert := func(name, defect string, w witness, entries ...view.DeltaDocEntry) {
		t.Run(name, func(t *testing.T) {
			if got := check(w, entries...); got.Defects[defect] != 1 {
				t.Fatalf("want %s, got %v", defect, got.Defects)
			}
		})
	}
	assert("omitted", "missing-entry", base)
	falseIdentity := row
	falseIdentity.Identity.Name = "other"
	assert("false identity", "false-entry", base, falseIdentity)
	wrongKind := row
	wrongKind.Kind = "added"
	assert("wrong kind", "wrong-entry-kind", base, wrongKind)
	wrongRegion := row
	endpoint := *row.After
	endpoint.SignatureFingerprint = "signature"
	wrongRegion.After = &endpoint
	assert("wrong region", "wrong-entry-region", base, wrongRegion)
	assert("duplicate", "duplicate-entry", base, row, row)
	repeated := base
	repeated.Entries = nil
	repeated.RepeatIDs = []struct{ Kind, Name string }{{kind, "f"}}
	assert("repeat entry", "entry-in-repeat", repeated, row)
	unusable := base
	unusable.Entries = nil
	unusable.Before.Unusable = true
	assert("unusable side", "entry-from-unusable-side", unusable, row)
}
