package extractor

import (
	"sort"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// CallLines holds source occurrences for one extracted node, by its Calls
// target. An extraction's sidecar is indexed by node position, since two
// distinct declarations can share the same symbol key.
type CallLines map[string][]int

// CallLineExtractor is the standalone door's optional location read.
type CallLineExtractor interface {
	ExtractCallLines(service, relPath string, src []byte) ([]core.SymbolNode, []CallLines, string, error)
}

type nodesAndCallLines struct {
	nodes []core.SymbolNode
	lines *[]CallLines
	facts *[]NodeFingerprint
}

func (n nodesAndCallLines) Len() int { return len(n.nodes) }

func (n nodesAndCallLines) Less(i, j int) bool {
	if n.nodes[i].Line != n.nodes[j].Line {
		return n.nodes[i].Line < n.nodes[j].Line
	}
	return n.nodes[i].Name < n.nodes[j].Name
}

func (n nodesAndCallLines) Swap(i, j int) {
	n.nodes[i], n.nodes[j] = n.nodes[j], n.nodes[i]
	if n.lines != nil {
		lines := *n.lines
		lines[i], lines[j] = lines[j], lines[i]
	}
	if n.facts != nil {
		facts := *n.facts
		facts[i], facts[j] = facts[j], facts[i]
	}
}

func sortNodesWithCallLines(nodes []core.SymbolNode, lines *[]CallLines) {
	sortNodesWithSidecars(nodes, lines, nil)
}

// sortNodesWithSidecars sorts nodes by line, then name, and moves each
// non-nil sidecar with them.
func sortNodesWithSidecars(nodes []core.SymbolNode, lines *[]CallLines, facts *[]NodeFingerprint) {
	sort.Sort(nodesAndCallLines{nodes, lines, facts})
}

func extractCallLines(e Extractor, service, relPath string, src []byte) ([]core.SymbolNode, []CallLines, string, error) {
	if located, ok := e.(CallLineExtractor); ok {
		return located.ExtractCallLines(service, relPath, src)
	}
	if reporting, ok := e.(ReportingExtractor); ok {
		nodes, why, err := reporting.ExtractReport(service, relPath, src)
		return nodes, nil, why, err
	}
	nodes, err := e.Extract(service, relPath, src)
	return nodes, nil, "", err
}
