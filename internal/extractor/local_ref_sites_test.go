package extractor

import (
	"reflect"
	"slices"
	"testing"
)

// LX-12. A target is one dependency in Calls, but each written operand
// has a position in the standalone file evidence.
func TestLX12DocumentDependencySites(t *testing.T) {
	compose := &ComposeDocExtractor{DocExtractor: loadDockerComposeExtractor(t)}
	actions, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	type read func(string, string, []byte) (DocResult, error)
	for _, tc := range []struct {
		name, path, source, edge string
		lines                    []int
		product, standalone      read
	}{
		{"compose", "compose.yaml", "services:\n  app:\n    depends_on: [missing, missing,\n      missing]\n", "depends_on", []int{3, 3, 4}, compose.ExtractDoc, compose.ExtractDoorDoc},
		{"actions", ".github/workflows/u.yaml", "name: example\non: [push]\njobs:\n  build:\n    needs: [missing, missing,\n      missing]\n    runs-on: ubuntu-latest\n", "needs", []int{5, 5, 6}, actions.ExtractDoc, actions.ExtractDoorDoc},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := func(fn read) DocResult {
				t.Helper()
				res, err := fn("svc", tc.path, []byte(tc.source))
				if err != nil || res.Incomplete != "" {
					t.Fatalf("extract: %v, %s", err, res.Incomplete)
				}
				return res
			}
			lines := func(doc DocResult) []int {
				var got []int
				for _, r := range doc.Refs {
					if r.Edge == tc.edge && r.To == "missing" {
						got = append(got, r.Line)
					}
				}
				return got
			}
			before := run(tc.product)
			standalone := run(tc.standalone)
			if got := lines(standalone); !slices.Equal(got, tc.lines) {
				t.Errorf("standalone lines %v, want %v", got, tc.lines)
			}
			if got := lines(before); !slices.Equal(got, tc.lines[:1]) {
				t.Errorf("product lines %v", got)
			}
			if !reflect.DeepEqual(before.Nodes, standalone.Nodes) || !reflect.DeepEqual(before, run(tc.product)) {
				t.Error("standalone sites changed product nodes or document")
			}
		})
	}
}
