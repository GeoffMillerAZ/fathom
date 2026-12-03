package conserve

// pinloss_vendored_test.go — HK-11: a test in a file under a vendored path
// (repofacts.IsVendored: a third_party, vendor or node_modules segment) is
// never a pin. The gate neither vets nor runs a vendored mirror, so a test
// there enforces nothing in this repository: its removal, rename, skip or
// weakening is reported in a class of its own (PinLoss.Vendored) and never
// blocks. A test outside vendored paths keeps today's rule exactly, whatever
// its vendored namesakes do.

import (
	"context"
	"strings"
	"testing"
)

const (
	vendoredDetTest = "third_party/agentic-kit/pkg/det/det_test.go"
	ownDetTest      = "internal/query/det_test.go"
	detBody         = "(t *testing.T) {\n\tif got := 1 + 1; got != 2 {\n\t\tt.Fatalf(\"got %d\", got)\n\t}\n}\n"
)

func detFile(pkg string, names ...string) string {
	s := "package " + pkg + "\n\nimport \"testing\"\n"
	for _, n := range names {
		s += "\nfunc " + n + detBody
	}
	return s
}

func detInvariants(cell string) string {
	return "# Invariants\n\n| # | Invariant | Enforced by | Source |\n|---|---|---|---|\n| I1 | output is deterministic | " + cell + " | ADR-1 |\n"
}

// TestPinLossesVendoredRemovalIsNotAPin is the false refusal: a range removes
// a vendored TestDeterminism while I1 names the bare name and this
// repository's own TestDeterminism stays at head. The removal is listed,
// flagged vendored with its path, and does not block.
func TestPinLossesVendoredRemovalIsNotAPin(t *testing.T) {
	inv := detInvariants("test `TestDeterminism`")
	own := detFile("query", "TestDeterminism")
	in := PinLossInput{
		Base: "base", Head: "head",
		ChangedFiles: []string{vendoredDetTest},
		Read: pinRevs{
			"base": {vendoredDetTest: detFile("det", "TestDeterminism"), ownDetTest: own, pinInvariants: inv},
			"head": {ownDetTest: own, pinInvariants: inv},
		}.read,
	}
	got, err := PinLosses(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("PinLosses = %+v, want the removed vendored test listed once", got)
	}
	l := got[0]
	if l.Test != "TestDeterminism" || l.Kind != "deleted" || l.BaseFile != vendoredDetTest {
		t.Fatalf("loss = %s %s at %s, want deleted TestDeterminism at %s", l.Kind, l.Test, l.BaseFile, vendoredDetTest)
	}
	if !l.Vendored {
		t.Errorf("Vendored = false, want true (%s is under third_party/)", l.BaseFile)
	}
	if l.Blocks() {
		t.Errorf("Blocks() = true, want false: a vendored test is never a pin")
	}
	if len(l.Sources) != 1 || l.Sources[0].Path != pinInvariants {
		t.Errorf("sources = %+v, want the invariant that names the bare name, still reported", l.Sources)
	}
}

// TestPinLossesOwnRemovalBlocksDespiteVendoredNamesake: nothing else changes.
// Removing this repository's TestDeterminism while a vendored namesake stays
// is a silent loss that blocks, exactly as before.
func TestPinLossesOwnRemovalBlocksDespiteVendoredNamesake(t *testing.T) {
	inv := detInvariants("test `TestDeterminism`")
	vend := detFile("det", "TestDeterminism")
	in := PinLossInput{
		Base: "base", Head: "head",
		ChangedFiles: []string{ownDetTest},
		// The head file keeps no test, so the removal reads as deleted, not renamed.
		Read: pinRevs{
			"base": {ownDetTest: detFile("query", "TestDeterminism"), vendoredDetTest: vend, pinInvariants: inv},
			"head": {ownDetTest: "package query\n", vendoredDetTest: vend, pinInvariants: inv},
		}.read,
	}
	got, err := PinLosses(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Test != "TestDeterminism" || got[0].Kind != "deleted" || got[0].BaseFile != ownDetTest {
		t.Fatalf("PinLosses = %+v, want deleted TestDeterminism at %s", got, ownDetTest)
	}
	if got[0].Vendored || !got[0].Silent() || !got[0].Blocks() {
		t.Errorf("vendored = %v, silent = %v, blocks = %v; want a non-vendored silent loss that blocks",
			got[0].Vendored, got[0].Silent(), got[0].Blocks())
	}
}

// TestPinLossesVendoredPackagePathCite: a governing source that names the
// test by a vendored package path and name reads as a source citing a test
// the gate does not run: the removal is reported with that source and does
// not block.
func TestPinLossesVendoredPackagePathCite(t *testing.T) {
	inv := detInvariants("test `third_party/agentic-kit/pkg/det.TestDeterminism`")
	in := PinLossInput{
		Base: "base", Head: "head",
		ChangedFiles: []string{vendoredDetTest},
		Read: pinRevs{
			"base": {vendoredDetTest: detFile("det", "TestDeterminism"), pinInvariants: inv},
			"head": {pinInvariants: inv},
		}.read,
	}
	got, err := PinLosses(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].Vendored || got[0].Blocks() {
		t.Fatalf("PinLosses = %+v, want one vendored, non-blocking loss", got)
	}
	if len(got[0].Sources) != 1 || got[0].Sources[0].Reason != "invariant_enforcement" || got[0].Sources[0].Line != 5 {
		t.Errorf("sources = %+v, want invariant_enforcement %s:5 reported", got[0].Sources, pinInvariants)
	}
}

// TestPinLossesVendoredRenameAndSkip: a vendored test renamed, or skipped in
// place, is reported vendored and does not block.
func TestPinLossesVendoredRenameAndSkip(t *testing.T) {
	inv := detInvariants("test `TestDeterminism`")
	base := detFile("det", "TestDeterminism")
	for _, tc := range []struct {
		name, head, kind string
	}{
		{"rename", detFile("det", "TestDeterminismStable"), "renamed"},
		{"skip", strings.Replace(base, "{\n\tif got", "{\n\tt.Skip(\"later\")\n\tif got", 1), "skipped"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := PinLosses(context.Background(), PinLossInput{
				Base: "base", Head: "head",
				ChangedFiles: []string{vendoredDetTest},
				Read: pinRevs{
					"base": {vendoredDetTest: base, pinInvariants: inv},
					"head": {vendoredDetTest: tc.head, pinInvariants: inv},
				}.read,
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Kind != tc.kind || got[0].Test != "TestDeterminism" {
				t.Fatalf("PinLosses = %+v, want one %s TestDeterminism", got, tc.kind)
			}
			if !got[0].Vendored || got[0].Blocks() {
				t.Errorf("vendored = %v, blocks = %v; want vendored and non-blocking", got[0].Vendored, got[0].Blocks())
			}
		})
	}
}
