package deps_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// TestLX67CExplainSubject uses the B2 toolchain matcher and reach-chain proof
// on a pinned replacement subject. The harness supplies the five-port
// package receipt, not a new interpretation of the provider's build rules.
func TestLX67CExplainSubject(t *testing.T) {
	root := os.Getenv("FATHOM_LX67C_SUBJECT_ROOT")
	if root == "" {
		t.Skip("opt-in to compare a pinned subject's full report with its native receipts")
	}
	var input struct {
		Report deps.NeedsReport
		Truth  map[string]bool
		Built  map[string]bool
	}
	f, err := os.Open(os.Getenv("FATHOM_LX67C_EXPLAIN_INPUT"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := json.NewDecoder(f).Decode(&input); err != nil {
		t.Fatal(err)
	}
	explained, unexplained := lx67ExplainExtras(input.Report, input.Truth, input.Built, os.DirFS(root))
	for _, extra := range explained {
		if len(extra.Origins) == 0 {
			unexplained = append(unexplained, extra.Dir)
		}
	}
	lx67Write(t, "lx67c-a2.json", map[string]any{"explained": explained, "unexplained": unexplained})
	if len(unexplained) > 0 {
		t.Errorf("A2 has %d unexplained extra directories: %v", len(unexplained), unexplained)
	}
}
