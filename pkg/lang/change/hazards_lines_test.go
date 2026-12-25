package change

import (
	"slices"
	"strings"
	"testing"
)

func TestAddedSuppressionsLineDiff(t *testing.T) {
	removed, added, ok := changedLines(strings.Fields("a b c d e"), strings.Fields("a c x d x e"))
	if !ok || !slices.Equal(removed, []bool{false, true, false, false, false}) ||
		!slices.Equal(added, []bool{false, false, true, false, true, false}) {
		t.Errorf("removed %v added %v ok %t", removed, added, ok)
	}
}
