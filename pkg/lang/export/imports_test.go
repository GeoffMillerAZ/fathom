package export_test

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/export"
)

func importRows() []export.Import {
	return []export.Import{
		{Path: "b.js", Line: 4, URL: "pkg:npm/%40scope/lib@1.2.0#one"},
		{Path: "a.js", Line: 2, URL: "pkg:npm/%40scope/lib@1.2.0#two"},
		{Path: "a.js", Line: 2, URL: "pkg:npm/%40scope/lib@1.2.0#two"},
		{Path: "main.go", Line: 3, URL: "pkg:golang/example.invalid/m@v1.0.0#x"},
		{Path: "main.go", Line: 4, URL: "pkg:golang/example.invalid/m@v1.0.0#y"},
		{Path: "p/a.py", Line: 0, Withheld: "ecosystem-unmeasured", Implied: true},
		{Path: "p/a.py", Line: 1, Withheld: "ecosystem-unmeasured"},
		{Path: "p/a.py", Line: 2, Withheld: "ecosystem-unmeasured"},
		{Path: "c.js", Line: 1, Withheld: "unpinned"},
		{Path: credentialLiteral + ".js", Line: 1, URL: "pkg:npm/lib@1"},
	}
}

func importInput() export.Input {
	in := cycloneDXFixtures()[1].in
	in.Imports = importRows()
	return in
}

func TestAddImportEvidence(t *testing.T) {
	bare := export.BuildCycloneDX(cycloneDXFixtures()[1].in)
	doc := export.BuildCycloneDX(importInput())

	got := map[string][]export.BOMOccurrence{}
	for _, c := range doc.Components {
		if slices.ContainsFunc(bare.Components, func(b export.BOMComponent) bool { return reflect.DeepEqual(b, c) }) {
			continue
		}
		got[c.PURL] = c.Evidence.Occurrences
	}
	want := map[string][]export.BOMOccurrence{
		"pkg:npm/%40scope/lib@1.2.0":          {{Location: "a.js", Line: 2}, {Location: "b.js", Line: 4}},
		"pkg:golang/example.invalid/m@v1.0.0": {{Location: "main.go", Line: 3}, {Location: "main.go", Line: 4}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("package components = %v, want %v", got, want)
	}
	if len(doc.Components) != len(bare.Components)+len(want) {
		t.Fatalf("inventory components changed")
	}
	properties := map[string][]string{}
	for _, p := range doc.Metadata.Properties {
		properties[p.Name] = append(properties[p.Name], p.Value)
	}
	wantWithheld := []string{
		`{"reason":"credential-shaped-evidence","count":1}`,
		`{"reason":"ecosystem-unmeasured","count":2}`,
		`{"reason":"unpinned","count":1}`,
	}
	if !reflect.DeepEqual(properties["fathom:import-withheld"], wantWithheld) {
		t.Fatalf("withheld = %v", properties["fathom:import-withheld"])
	}
	if !reflect.DeepEqual(properties["fathom:implied-import-count"], []string{"1"}) {
		t.Fatalf("implied = %v", properties["fathom:implied-import-count"])
	}
	if last := doc.Metadata.Properties[len(doc.Metadata.Properties)-1].Name; last != "fathom:provenance" {
		t.Fatalf("last property = %s", last)
	}
	wire, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{credentialLiteral, "vulnerabilities", `"analysis"`} {
		if bytes.Contains(wire, []byte(banned)) {
			t.Errorf("document carries %q", banned)
		}
	}
	if !bytes.Contains(wire, []byte("No transitive package is listed")) {
		t.Error("scope does not say that transitive packages are absent")
	}
}

func TestAddImportEvidenceMarksWithheldImportsIncomplete(t *testing.T) {
	for _, tc := range []struct {
		row  export.Import
		want string
	}{
		{export.Import{Path: "a.js", Line: 1, URL: "pkg:npm/lib@1"}, "complete"},
		{export.Import{Path: "a.py", Line: 0, Withheld: "ecosystem-unmeasured", Implied: true}, "complete"},
		{export.Import{Path: "a.js", Line: 1, Withheld: "unpinned"}, "incomplete"},
	} {
		doc := export.BuildCycloneDX(export.Input{Imports: []export.Import{tc.row}})
		if got := doc.Compositions[0].Aggregate; got != tc.want {
			t.Errorf("%+v: aggregate = %s, want %s", tc.row, got, tc.want)
		}
	}
}

// TestWriteCycloneDXImportsPassedValidator checks that the document with language packages is the one the
// pinned CycloneDX 1.6 validator passed.
func TestWriteCycloneDXImportsPassedValidator(t *testing.T) {
	var out bytes.Buffer
	if err := export.WriteCycloneDX(&out, importInput()); err != nil {
		t.Fatal(err)
	}
	if dir := os.Getenv("LP2_65B_DOCS"); dir != "" {
		if err := os.WriteFile(dir+"/fixture-imports.json", out.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-65b/records.json")
	if err != nil {
		t.Fatal(err)
	}
	var record cycloneDXRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	for _, doc := range record.Documents {
		if doc.Name == "fixture-imports" {
			if got := sha256Hex(out.Bytes()); got != doc.SHA256 {
				t.Fatalf("document digest %s is not the validated %s: rerun validate.py", got, doc.SHA256)
			}
			return
		}
	}
	t.Fatal("no validated document in the record: rerun validate.py")
}
