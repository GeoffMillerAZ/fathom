package verify

import (
	"bytes"
	"flag"
	"os"
	"testing"
)

var updateSARIFGolden = flag.Bool("update-sarif-golden", false, "rewrite testdata/sarif/gate.golden.sarif")

// LP2-23: the gate's SARIF is byte-equal across the renderer's move to pkg/lang/export. The golden was written
// by the renderer before the move.
func TestGateSARIFBytesMatchGolden(t *testing.T) {
	reports := []Report{{Tasks: []TaskVerdict{
		{TaskID: "A-1", Title: "one <&>", Claimed: true, Status: Fail, Line: 4,
			Criteria: []Criterion{{Name: "symbol_present", Status: Fail, Detail: "not found"}, {Name: "test_reaches", Status: Fail, Detail: "none"}}},
		{TaskID: "A-2", Title: "two", Claimed: true, Status: Unknown, Label: "no-contract", Line: 9},
	}}}
	prov := testProvenance()
	prov.RepositoryURI = "https://example.invalid/acme/widgets.git"
	results := append(GateSARIF([]string{"docs/plans/a.md"}, reports, true), testRunResults()...)
	got := append(RenderSARIFRun("fathom verify", prov, results), renderSARIF("fathom verify", results, nil)...)
	got = append(got, RenderSARIFRun("fathom config audit", RunProvenance{}, nil)...)
	const golden = "testdata/sarif/gate.golden.sarif"
	if *updateSARIFGolden {
		if err := os.WriteFile(golden, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("gate SARIF changed:\n%s", got)
	}
}
