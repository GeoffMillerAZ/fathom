package callgraph

// startup.go: the product files and the test files of a Go package share one
// start-up key, "<pkg>.init". The key belongs to the product when a product
// file has a start-up edge from it, and to the test only when none has. What
// only test files put under a product key stays in the graph for test reach
// and is marked here, so the product walk skips it.

import (
	"path"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// markStartup keeps the start-up marks true for typed edge e, whose FromSymbol
// is a node of g. It runs before e is added. A product file's edge moves a key
// a test init() holds to the product's own vertex, and unmarks its pair. A
// test file's edge marks its pair unless a typed edge already added it.
func (g *Graph) markStartup(e core.Edge) {
	n := g.nodes[e.FromSymbol]
	if n.Kind != core.KindGoFunc || n.Name != "init" {
		return
	}
	pair := e.FromSymbol + "\x00" + e.ToSymbol
	_, known := g.edgeKind[pair]
	if e.Kind == core.EdgeInstantiates {
		pair = instantiateMark(e.FromSymbol, e.ToSymbol)
		known = containsStr(g.instantiates[e.FromSymbol], e.ToSymbol)
	}
	switch {
	case strings.HasSuffix(e.FromFile, "_test.go"):
		if !known {
			g.markTestStartup(pair)
		}
	case isGoProductFile(e.FromFile):
		defer delete(g.testStartup, pair) // after a move marks what is held
		p, ok := productInitNode(e)
		if !ok || !strings.HasSuffix(n.FilePath, "_test.go") || path.Dir(n.FilePath) != path.Dir(e.FromFile) {
			return
		}
		// Everything the key holds so far came from test files.
		g.nodes[e.FromSymbol] = p
		for _, callee := range g.callees[e.FromSymbol] {
			g.markTestStartup(e.FromSymbol + "\x00" + callee)
		}
		for _, t := range g.instantiates[e.FromSymbol] {
			g.markTestStartup(instantiateMark(e.FromSymbol, t))
		}
	}
}

// productInitNode returns the product's own start-up vertex for a typed edge
// from a product file of the package whose start-up key the edge leaves.
func productInitNode(e core.Edge) (core.SymbolNode, bool) {
	if !isGoProductFile(e.FromFile) {
		return core.SymbolNode{}, false
	}
	return packageInitNode(e)
}

func (g *Graph) markTestStartup(mark string) {
	if g.testStartup == nil {
		g.testStartup = map[string]bool{}
	}
	g.testStartup[mark] = true
}

// instantiateMark is the testStartup key of an instantiation fact, kept apart
// from the call pair of the same two keys.
func instantiateMark(caller, typ string) string { return "instantiates\x00" + caller + "\x00" + typ }
