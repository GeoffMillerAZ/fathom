package langcapgen

import (
	"fmt"
	"strings"
	"testing"
)

const resolvedLinkSitesTestPattern = `(?m)^sites (?P<resolved>\d+)/(?P<sites>\d+): (?P<unknown>\d+) unknown, (?P<ungraded>\d+) ungraded, (?P<disagreed>\d+) disagreed$`

func TestResolvedLinkSitesMeasuresOnlyLinks(t *testing.T) {
	const reading = "docs/bench/readings/test.md"
	base := rule{
		fact: fact{Name: "links", State: "partial", Scope: "pinned sites", Reason: "Attested scope.",
			Evidence: []citation{{Path: reading}}},
		Reading: "resolved_link_sites", CountMatch: resolvedLinkSitesTestPattern,
	}
	for _, tc := range []struct {
		name, capability, text, wantError string
	}{
		{"valid", "links", "sites 2/6: 3 unknown, 1 ungraded, 0 disagreed", ""},
		{"wrong capability", "inputs", "sites 2/6: 3 unknown, 1 ungraded, 0 disagreed", "measures links"},
		{"excess residue", "links", "sites 2/6: 4 unknown, 1 ungraded, 0 disagreed", "invalid resolved link counts"},
		{"zero sites", "links", "sites 0/0: 0 unknown, 0 ungraded, 0 disagreed", "invalid resolved link counts"},
		{"duplicate", "links", "sites 2/6: 3 unknown, 1 ungraded, 0 disagreed\nsites 2/6: 3 unknown, 1 ungraded, 0 disagreed", "exactly one"},
		{"full share", "links", "sites 6/6: 0 unknown, 0 ungraded, 0 disagreed", "measured share below one"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			candidate := base
			candidate.Name = tc.capability
			got, err := resolve(func(string) ([]byte, error) { return []byte(tc.text), nil }, candidate)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("resolve error = %v, want %q", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Coverage.Measure != "resolved_link_sites" || got.Coverage.Numerator != 2 ||
				got.Coverage.Denominator != 6 || !strings.Contains(got.Reason, "3 unknown, 1 ungraded, 0 disagreed") {
				t.Fatalf("unexpected link coverage %+v", got)
			}
		})
	}
}

func TestResolvedLinkSitesRejectsOmittedRows(t *testing.T) {
	// The original public replay counted six emitted rows. Drop one
	// unknown row, then both rows of that edge family, from the split.
	for _, remainingUnknown := range []int{2, 1} {
		reading := fmt.Sprintf("sites 2/6: %d unknown, 1 ungraded, 0 disagreed", remainingUnknown)
		_, _, err := resolvedLinkSitesCoverage([]byte(reading), resolvedLinkSitesTestPattern)
		if err == nil || !strings.Contains(err.Error(), "invalid resolved link counts") {
			t.Errorf("omitted %d unknown rows, got %v", 3-remainingUnknown, err)
		}
	}
}
