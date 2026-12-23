package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func loadCellFixtures(t *testing.T) (CapabilityMatrix, BandsFile) {
	t.Helper()
	m, err := LoadCapabilityMatrix("../../pkg/lang/capabilities.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadBands("../../docs/plans/language-bringup.bands.json")
	if err != nil {
		t.Fatal(err)
	}
	return m, b
}

func profileFacts(t *testing.T, b BandsFile, name string) []string {
	t.Helper()
	for _, p := range b.Profiles {
		if p.Name == name {
			return p.Facts
		}
	}
	t.Fatalf("no profile %s", name)
	return nil
}

// TestListOpenCellsCounts: per band, the open cells of the full profile equal a
// recount from the matrix. Dialects with no matrix row are reported unknown,
// and the unknown set is recounted too. Bands A and B match the design's §5 table.
func TestListOpenCellsCounts(t *testing.T) {
	m, b := loadCellFixtures(t)
	facts := profileFacts(t, b, "full")
	rows := map[string]bool{}
	for d := range m.Dialects {
		rows[d] = true
	}
	for _, band := range b.Bands {
		want := 0
		var wantUnknown []string
		for _, d := range band.Dialects {
			if !rows[d] {
				wantUnknown = append(wantUnknown, d)
				continue
			}
			for _, c := range m.Dialects[d] {
				if slices.Contains(facts, c.Name) && (c.State == "partial" || c.State == "unmeasured") {
					want++
				}
			}
		}
		got := 0
		var gotUnknown []string
		for _, state := range []string{"partial", "unmeasured"} {
			cells, unknown, err := ListOpenCells(m, b, band.ID, "full", state)
			if err != nil {
				t.Fatalf("band %s: %v", band.ID, err)
			}
			got += len(cells)
			for _, u := range unknown {
				if u.Fact == "" && !slices.Contains(gotUnknown, u.Dialect) {
					gotUnknown = append(gotUnknown, u.Dialect)
				}
				if u.Fact == "" && u.Reason == "" {
					t.Errorf("band %s dialect %s unknown without reason", band.ID, u.Dialect)
				}
			}
		}
		if got != want {
			t.Errorf("band %s: open cells %d, recount %d", band.ID, got, want)
		}
		if !slices.Equal(gotUnknown, wantUnknown) {
			t.Errorf("band %s: unknown dialects %v, want %v", band.ID, gotUnknown, wantUnknown)
		}
		if band.ID == "E" && len(wantUnknown) != len(band.Dialects) {
			t.Errorf("band E: %d of %d dialects have rows, want none", len(band.Dialects)-len(wantUnknown), len(band.Dialects))
		}
		if band.ID == "F" && (got == 0 || len(gotUnknown) == 0) {
			t.Errorf("band F: open %d, unknown %d, want both nonzero (templ has a row)", got, len(gotUnknown))
		}
	}
	if got := countOpen(t, m, b, "A"); got != 24 {
		t.Errorf("band A open cells = %d, design §5 says 24", got)
	}
	if got := countOpen(t, m, b, "B"); got != 51 {
		t.Errorf("band B open cells = %d, design §5 says 51", got)
	}
}

func countOpen(t *testing.T, m CapabilityMatrix, b BandsFile, band string) int {
	t.Helper()
	n := 0
	for _, state := range []string{"partial", "unmeasured"} {
		cells, _, err := ListOpenCells(m, b, band, "full", state)
		if err != nil {
			t.Fatal(err)
		}
		n += len(cells)
	}
	return n
}

// TestListOpenCellsNeverProvenOrCeiling: every listed cell has the requested
// open state in the matrix, and no proven, ceiling or not-applicable cell appears.
func TestListOpenCellsNeverProvenOrCeiling(t *testing.T) {
	m, b := loadCellFixtures(t)
	for _, band := range b.Bands {
		for _, p := range b.Profiles {
			for _, state := range []string{"partial", "unmeasured"} {
				cells, _, err := ListOpenCells(m, b, band.ID, p.Name, state)
				if err != nil {
					t.Fatalf("band %s profile %s: %v", band.ID, p.Name, err)
				}
				for _, c := range cells {
					if c.State != state {
						t.Errorf("%s/%s listed with state %s, want %s", c.Dialect, c.Fact, c.State, state)
					}
					if c.State == "proven" || c.State == "ceiling" {
						t.Errorf("%s/%s listed as %s", c.Dialect, c.Fact, c.State)
					}
				}
			}
		}
	}
}

// TestListOpenCellsExemplarsAndOrder: a replay cell names only dialects whose
// same fact is proven; output is sorted by class, dialect, then fact.
func TestListOpenCellsExemplarsAndOrder(t *testing.T) {
	m, b := loadCellFixtures(t)
	cells, _, err := ListOpenCells(m, b, "A", "full", "partial")
	if err != nil {
		t.Fatal(err)
	}
	if len(cells) == 0 {
		t.Fatal("band A lists no partial cell")
	}
	sawReplay := false
	for i, c := range cells {
		if i > 0 {
			p := cells[i-1]
			if p.Class > c.Class || (p.Class == c.Class && (p.Dialect > c.Dialect || (p.Dialect == c.Dialect && p.Fact > c.Fact))) {
				t.Errorf("order: %s/%s/%s before %s/%s/%s", p.Class, p.Dialect, p.Fact, c.Class, c.Dialect, c.Fact)
			}
		}
		if c.Class == "replay" {
			sawReplay = true
		}
		for _, e := range c.Exemplars {
			ok := false
			for _, cap := range m.Dialects[e] {
				if cap.Name == c.Fact && cap.State == "proven" {
					ok = true
				}
			}
			if !ok || e == c.Dialect {
				t.Errorf("%s/%s exemplar %s is not a proven dialect for the fact", c.Dialect, c.Fact, e)
			}
		}
		if c.Class == "replay" && len(c.Exemplars) == 0 {
			t.Errorf("%s/%s is replay with no exemplar", c.Dialect, c.Fact)
		}
		if c.Class == "resolver" && c.StartRung != "opus" || c.Class == "reader" && c.StartRung != "sonnet" || c.Class == "replay" && c.StartRung != "haiku" {
			t.Errorf("%s/%s class %s starts on %s", c.Dialect, c.Fact, c.Class, c.StartRung)
		}
	}
	if !sawReplay {
		t.Log("band A has no replay cell at partial; exemplar check ran on none")
	}
}

// TestCellNextUnbandedDialectFails: a matrix dialect in no band, or in two
// bands, is an error, not a silent skip.
func TestCellNextUnbandedDialectFails(t *testing.T) {
	m, b := loadCellFixtures(t)
	// Remove go from band A.
	dropped := b
	dropped.Bands = slices.Clone(b.Bands)
	for i := range dropped.Bands {
		if dropped.Bands[i].ID == "A" {
			dropped.Bands[i].Dialects = slices.DeleteFunc(slices.Clone(b.Bands[i].Dialects), func(d string) bool { return d == "go" })
		}
	}
	if _, _, err := ListOpenCells(m, dropped, "A", "full", "partial"); err == nil || !strings.Contains(err.Error(), "in no band") {
		t.Errorf("unbanded go: err = %v, want in no band", err)
	}
	// Add a dialect the matrix does not have to band F.
	m2 := CapabilityMatrix{Facts: m.Facts, Dialects: map[string][]CellCapability{}}
	for k, v := range m.Dialects {
		m2.Dialects[k] = v
	}
	m2.Dialects["zz-unbanded"] = m.Dialects["go"]
	if _, _, err := ListOpenCells(m2, b, "A", "full", "partial"); err == nil {
		t.Error("matrix dialect in no band: no error")
	}
	// A dialect in two bands.
	twice := b
	twice.Bands = slices.Clone(b.Bands)
	for i := range twice.Bands {
		if twice.Bands[i].ID == "B" {
			twice.Bands[i].Dialects = append(slices.Clone(b.Bands[i].Dialects), "go")
		}
	}
	if _, _, err := ListOpenCells(m, twice, "A", "full", "partial"); err == nil || !strings.Contains(err.Error(), "bands") {
		t.Errorf("go in two bands: err = %v", err)
	}
}

// TestCellNextRejectsBadArguments: unknown band, profile and state fail.
func TestCellNextRejectsBadArguments(t *testing.T) {
	m, b := loadCellFixtures(t)
	if _, _, err := ListOpenCells(m, b, "Z", "full", "partial"); err == nil {
		t.Error("unknown band: no error")
	}
	if _, _, err := ListOpenCells(m, b, "A", "nope", "partial"); err == nil {
		t.Error("unknown profile: no error")
	}
	if _, _, err := ListOpenCells(m, b, "A", "full", "proven"); err == nil {
		t.Error("proven is not an open state: no error")
	}
}

// TestCellNextCLI: the command prints tab-separated cells and exits 0; bad
// usage exits 2; an unknown band exits 1.
func TestCellNextCLI(t *testing.T) {
	var out, errb bytes.Buffer
	if code := cmdCellNext([]string{"-root", "../..", "-band", "A", "-profile", "full", "-state", "partial"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "\tgo\t") {
		t.Errorf("band A output has no go cell:\n%s", out.String())
	}
	out.Reset()
	if code := cmdCellNext([]string{"-root", "../..", "-band", "E", "-profile", "full", "-state", "partial"}, &out, &errb); code != 0 {
		t.Fatalf("band E: exit %d: %s", code, errb.String())
	}
	if !strings.Contains(out.String(), "unknown\tE\t") {
		t.Errorf("band E prints no unknown dialect:\n%s", out.String())
	}
	if code := cmdCellNext([]string{"-band", "A"}, &out, &errb); code != 2 {
		t.Errorf("missing flags: exit %d, want 2", code)
	}
	if code := cmdCellNext([]string{"-root", "../..", "-band", "Z", "-profile", "full", "-state", "partial"}, &out, &errb); code != 1 {
		t.Errorf("unknown band: exit %d, want 1", code)
	}
}

// TestListOpenCellsUntrackedRequirements: a requirement of the profile that the
// matrix has no fact for is unknown, so an empty cell list never reads as met.
func TestListOpenCellsUntrackedRequirements(t *testing.T) {
	m, b := loadCellFixtures(t)
	for profile, want := range map[string][]string{
		"structure": nil,
		"relate":    nil,
		"review":    {"roles", "version-cohorts", "waivers"},
		"full":      {"infrastructure-values", "occurrences", "reverse-completeness", "roles", "version-cohorts", "waivers"},
	} {
		_, unknown, err := ListOpenCells(m, b, "A", profile, "partial")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, u := range unknown {
			if u.Dialect == "*" && u.Reason != "" {
				got = append(got, u.Fact)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: untracked %v, want %v", profile, got, want)
		}
	}
}
