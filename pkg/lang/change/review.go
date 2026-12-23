// Package change is provisional: operators that need both the views of two
// trees and their composed graphs.
package change

import (
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// graphNotRead is the reason of a graph section with a side that was not
// built and no reason given.
const graphNotRead = "not-read"

// Trees is what ReviewTrees joins: the view review input of two trees and
// their graphs, built with the same options. GraphUnknown says why a graph
// was not built. Provisional.
type Trees struct {
	Review       view.ReviewInput
	Old, New     *compose.Graph
	GraphUnknown string
}

// Doc is view's review document with what changed in the graphs. Provisional.
type Doc struct {
	view.ReviewDoc
	Graph *Graph `json:"graph"`
}

// Graph is what changed in the graphs of two trees. When a tree's graph was
// not built it has no rows, and Unknown gives the reason. Provisional.
type Graph struct {
	*compose.GraphDelta
	Unknown string `json:"unknown,omitempty"`
}

// ReviewTrees returns view.Review of the two trees joined with
// compose.DiffGraphs of their graphs. It reads nothing. Provisional.
func ReviewTrees(in Trees) (Doc, error) {
	doc := Doc{ReviewDoc: view.Review(in.Review), Graph: &Graph{Unknown: in.GraphUnknown}}
	if doc.Graph.Unknown == "" && (in.Old == nil || in.New == nil) {
		doc.Graph.Unknown = graphNotRead
	}
	if doc.Graph.Unknown != "" {
		return doc, nil
	}
	delta, err := compose.DiffGraphs(in.Old, in.New)
	if err != nil {
		return Doc{}, err
	}
	doc.Graph.GraphDelta = &delta
	return doc, nil
}
