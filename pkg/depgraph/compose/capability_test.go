package compose

import (
	"testing"
)

// Order edges belong to symbols, so a seed symbol must still see the file's
// capability stop.
func TestGraphAdapterSymbolInheritsFileOrderCapability(t *testing.T) {
	b := newGraph()
	b.addFile("ci.yml")
	b.capabilityStop("ci.yml", "github-actions", capFactOrder, "unmeasured", true)
	b.symbolNode("ci.yml", "late")
	n, _ := nodeByID(b.graph(), "s:ci.yml#late")
	if len(n.Stops) != 1 || n.Stops[0].Code != "capability-unmeasured" {
		t.Errorf("symbol stops %+v", n.Stops)
	}
}
