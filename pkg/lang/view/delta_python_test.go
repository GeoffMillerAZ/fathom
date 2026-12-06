package view_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type pythonDeltaSide struct {
	Path string
	UTF8 string
}

type pythonDeltaEntry struct {
	Kind          string
	Identity      view.DeltaIdentity
	Before        bool     `json:"before_present"`
	After         bool     `json:"after_present"`
	ChangedRegion []string `json:"changed_regions"`
}

type pythonDeltaResidual struct {
	view.DeltaDocResidual
	Counts string
}

func TestPythonDeltaAuthoredDocuments(t *testing.T) {
	var cases []struct {
		Case, Mode    string
		Before, After pythonDeltaSide
		Expected      struct {
			Path      string
			Partial   bool
			Entries   []pythonDeltaEntry
			Residuals []pythonDeltaResidual
		}
	}
	raw, err := os.ReadFile("testdata/delta/python_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, tc := range cases {
		t.Run(tc.Case, func(t *testing.T) {
			read := func(side pythonDeltaSide) lang.Result {
				if side.UTF8 == "" {
					return lang.Result{}
				}
				if tc.Mode == "cli" {
					side.Path = tc.Expected.Path
				}
				result, err := reader.Extract(t.Context(), lang.File{Path: side.Path, Src: []byte(side.UTF8)})
				if err != nil {
					t.Fatal(err)
				}
				return result
			}
			before, after := read(tc.Before), read(tc.After)
			doc := view.Delta(tc.Expected.Path, before, after, view.Sources{
				Before: []byte(tc.Before.UTF8), After: []byte(tc.After.UTF8),
			})
			if doc.Path != tc.Expected.Path || doc.Partial != tc.Expected.Partial || len(doc.Entries) != len(tc.Expected.Entries) {
				t.Fatalf("delta header or entry count: %+v", doc)
			}
			for i, want := range tc.Expected.Entries {
				got := doc.Entries[i]
				if got.Kind != want.Kind || got.Identity != want.Identity ||
					(got.Before != nil) != want.Before || (got.After != nil) != want.After {
					t.Fatalf("entry %d: %+v, expected %+v", i, got, want)
				}
				if !slices.Equal(pythonChangedRegions(got), want.ChangedRegion) {
					t.Fatalf("entry %d changed regions %v, expected %v", i, pythonChangedRegions(got), want.ChangedRegion)
				}
			}
			wantResiduals := make([]view.DeltaDocResidual, 0, len(tc.Expected.Residuals))
			for _, expected := range tc.Expected.Residuals {
				row := expected.DeltaDocResidual
				if expected.Counts == "all-emitted-symbols" {
					row.Before, row.After = len(before.Symbols), len(after.Symbols)
					t.Logf("recovered malformed-input counts: before %d, after %d", row.Before, row.After)
				}
				wantResiduals = append(wantResiduals, row)
			}
			if !slices.Equal(doc.Residuals, wantResiduals) {
				t.Fatalf("residuals %+v, expected %+v", doc.Residuals, wantResiduals)
			}
		})
	}
}

func pythonChangedRegions(entry view.DeltaDocEntry) []string {
	if entry.Before == nil || entry.After == nil {
		return nil
	}
	var regions []string
	if entry.Before.BodyFingerprint != entry.After.BodyFingerprint {
		regions = append(regions, "body")
	}
	if entry.Before.ContextFingerprint != entry.After.ContextFingerprint {
		regions = append(regions, "context")
	}
	if entry.Before.SignatureFingerprint != entry.After.SignatureFingerprint {
		regions = append(regions, "signature")
	}
	return regions
}
