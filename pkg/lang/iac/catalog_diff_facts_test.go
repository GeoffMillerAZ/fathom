package iac

import (
	"slices"
	"testing"
)

// A catalog whose manifest says it carries no replacement facts reads unknown on its own side only, whatever an
// entry holds. No importer writes such an entry, so this is held on the comparison itself.
func TestDiffCatalogAbsentReplacementSide(t *testing.T) {
	attr := &ContractAttr{Optional: true, Replacement: &Replacement{Class: "replace"}}
	for _, c := range []struct{ factsA, factsB, from, to string }{
		{"absent", "contract", "unknown", "replace"},
		{"contract", "absent", "replace", "unknown"},
	} {
		r := catalogAttributeChange(attr, attr, c.factsA, c.factsB)
		if r.ReplacementFrom != c.from || r.ReplacementTo != c.to || !slices.Equal(r.Changes, []string{ChangeReplacementUnknown}) {
			t.Errorf("%s to %s: %q %q %v", c.factsA, c.factsB, r.ReplacementFrom, r.ReplacementTo, r.Changes)
		}
	}
}
