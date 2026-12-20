//go:build fathom_grammar_audit

package tsengine

import (
	"context"
	"testing"
)

// The limit holds at the grammar audit site (T177-R3 b).
func TestLimitHoldsAtGrammarAudit(t *testing.T) {
	raw, spec := auditCPPFixture(t)
	p, err := NewGrammarAuditParser(context.Background(), raw, spec)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	checkLimitHolds(t, p.mod, p.mem)
}
