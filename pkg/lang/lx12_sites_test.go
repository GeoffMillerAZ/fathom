package lang_test

import (
	"slices"
	"testing"
)

func TestLX12DependencyPositions(t *testing.T) {
	reader := newReader(t)
	for _, tc := range []struct {
		path, src, edge string
		want            []int
	}{
		{"compose.yaml", "services:\n  app:\n    depends_on: [missing, missing,\n      missing, db]\n  db: {}\n", "depends_on", []int{3, 3, 4}},
		{".github/workflows/u.yaml", "name: sample\non: [push]\njobs:\n  build:\n    needs: [missing, missing,\n      missing, db]\n    runs-on: ubuntu-latest\n  db:\n    runs-on: ubuntu-latest\n", "needs", []int{5, 5, 6}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			got := extract(t, reader, tc.path, tc.src)
			checkJoins(t, got)
			var lines []int
			bound := 0
			for _, ref := range got.References {
				if ref.Edge != tc.edge {
					continue
				}
				if len(ref.Lines) > 0 {
					t.Errorf("document position appeared as a code call: %+v", ref)
				}
				if ref.To == "missing" && ref.ToKey == "" {
					lines = append(lines, ref.Line)
				}
				if ref.To == "db" && ref.ToKey != "" {
					bound++
				}
			}
			if bound != 1 || !slices.Equal(lines, tc.want) {
				t.Errorf("got %d bound, unbound positions %v, want one and %v", bound, lines, tc.want)
			}
		})
	}
}
