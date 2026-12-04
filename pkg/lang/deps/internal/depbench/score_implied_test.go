package depbench

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// Implied edges are not direct operands. They must neither pair with oracle
// operands (B2 inconclusive) nor count as comparable or extra edges.
func TestScoreIgnoresImpliedEdges(t *testing.T) {
	direct := deps.Edge{Kind: deps.KindImport, Raw: "a", Line: 1, Resolution: deps.ResolvedFile, To: "a.py", Provenance: deps.ProvenanceBuiltin}
	implied := deps.Edge{Kind: deps.KindImport, Resolution: deps.ResolvedFile, To: "pkg/__init__.py", Provenance: deps.ProvenanceBuiltin, Implied: true}
	files := []deps.FileDeps{{Path: "m.py", Complete: true, Edges: []deps.Edge{direct, implied}}}
	got := Score(Observation{
		Files: files, Repeat: files, Relocated: files,
		Truth: []TruthFile{{Path: "m.py", Edges: []TruthEdge{{Kind: deps.KindImport, Raw: "a", Line: 1, Resolution: deps.ResolvedFile, To: "a.py"}}}},
	})
	if got.B2Inconclusive != 0 || got.Extra != 0 || got.B4Extra != 0 || got.B4ComparableEdges != 1 || got.CompleteEdges != 1 || !got.B1 || !got.B2 {
		t.Fatalf("implied edge leaked into the direct grade: %+v", got)
	}
}
