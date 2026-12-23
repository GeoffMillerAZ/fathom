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

type nodesAndSidecars struct {
	nodes []core.SymbolNode
	out   *DoorOut
}

func (n nodesAndSidecars) Len() int { return len(n.nodes) }

func (n nodesAndSidecars) Less(i, j int) bool {
	if n.nodes[i].Line != n.nodes[j].Line {
		return n.nodes[i].Line < n.nodes[j].Line
	}
	return n.nodes[i].Name < n.nodes[j].Name
}

func (n nodesAndSidecars) Swap(i, j int) {
	n.nodes[i], n.nodes[j] = n.nodes[j], n.nodes[i]
	if n.out.wantsCallLines() {
		lines := n.out.CallLines
		lines[i], lines[j] = lines[j], lines[i]
	}
	if n.out.wantsFingerprints() {
		facts := n.out.Fingerprints
		facts[i], facts[j] = facts[j], facts[i]
	}
	if n.out.wantsVisibility() {
		marks := n.out.Visibility
		marks[i], marks[j] = marks[j], marks[i]
	}
	if n.out.wantsDocSpans() {
		docs := n.out.DocSpans
		docs[i], docs[j] = docs[j], docs[i]
	}
}

// sortNodesWithSidecars sorts nodes by line, then name, and moves each wanted
// sidecar with them. A wanted sidecar whose length is not len(nodes) is a
// fault, returned before anything moves (K255): sorting it would bind facts
// to the wrong symbols. A nil out sorts the nodes alone.
func sortNodesWithSidecars(nodes []core.SymbolNode, out *DoorOut) error {
	if out != nil {
		if err := out.aligned(len(nodes)); err != nil {
			return err
		}
	}
	sort.Sort(nodesAndSidecars{nodes, out})
	return nil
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
