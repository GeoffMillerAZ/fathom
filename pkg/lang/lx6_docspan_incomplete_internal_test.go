package lang

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/langroute"
)

// TestLX6DocSpansZeroOnIncompleteRead (K493, PR step 4): a read that is not whole binds no doc span even when it
// returns symbols and the door returned their spans. read marks the Result incomplete from the extraction's
// reason (an injected range that failed, say) before fill converts the nodes; fill must then drop the spans.
// No doc-span dialect hosts an injected range today, so the incomplete read with symbols and spans is built here;
// the control shows the same extraction binds when the read is whole.
func TestLX6DocSpansZeroOnIncompleteRead(t *testing.T) {
	ex := langroute.Extraction{
		Nodes:      []core.SymbolNode{{Name: "f", Kind: "JSFunc", Line: 2, EndLine: 2}},
		DocSpans:   []extractor.DocSpan{{Line: 1, EndLine: 1}},
		Incomplete: "injected css range at line 3 not read: budget",
	}
	canonical := func(string) (string, bool) { return "", false }
	for _, incomplete := range []bool{false, true} {
		res := Result{Incomplete: incomplete}
		res.fill(ex, canonical)
		if len(res.Symbols) != 1 {
			t.Fatalf("incomplete=%v: %d symbols, want 1", incomplete, len(res.Symbols))
		}
		got := [2]int{res.Symbols[0].DocLine, res.Symbols[0].DocEndLine}
		want := [2]int{1, 1}
		if incomplete {
			want = [2]int{}
		}
		if got != want {
			t.Errorf("incomplete=%v: doc span %v, want %v", incomplete, got, want)
		}
	}
}
