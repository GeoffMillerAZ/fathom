package compose

import (
	"bytes"
	"encoding/json"
	"io"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// GraphRowsVersion is the version of the graph row shape. Provisional.
const GraphRowsVersion = 1

// GraphCoverageFamily is the fact family of a walk's coverage record.
const GraphCoverageFamily coverage.Family = "closure"

// GraphAnswer is the closure answer the graph rows are written from. Its slices
// are in the order of the nested closure document.
type GraphAnswer struct {
	SchemaVersion int
	Reverse       bool
	Depth         int
	Kinds         []string
	DepsKinds     []string
	GoConfig      string
	Trusted       []string
	Nodes         []NodeOut
	Arcs          []ArcOut
	Stoppers      []StopperOut
	Complete      bool
	TreeComplete  bool
	DepthCut      bool
}

type graphHeaderRow struct {
	Row           string   `json:"row"`
	RowsVersion   int      `json:"rows_version"`
	SchemaVersion int      `json:"schema_version"`
	Reverse       bool     `json:"reverse"`
	Depth         int      `json:"depth"`
	Kinds         []string `json:"kinds"`
	DepsKinds     []string `json:"deps_kinds"`
	GoConfig      string   `json:"go_config,omitempty"`
	Trusted       []string `json:"trusted"`
	Schema        string   `json:"schema"`
	Tier          string   `json:"tier"`
}

type graphNodeRow struct {
	Row string `json:"row"`
	I   int    `json:"i"`
	NodeOut
}

type graphArcRow struct {
	Row string `json:"row"`
	I   int    `json:"i"`
	ArcOut
}

// graphStopperRow is one stop of a stopper.
type graphStopperRow struct {
	Row   string `json:"row"`
	I     int    `json:"i"`
	ID    string `json:"id"`
	Class string `json:"class"`
	StopOut
}

type graphCoverageRow struct {
	Row string `json:"row"`
	I   int    `json:"i"`
	coverage.Record
	Complete     bool `json:"complete"`
	TreeComplete bool `json:"tree_complete"`
	DepthCut     bool `json:"depth_cut"`
}

// WriteGraphRows writes a closure answer as JSON Lines: the header, then the
// node, arc, stopper and coverage rows. Provisional.
//
// The one coverage record speaks for the whole walk. A node absent from the
// node rows is proven unreached over the followed kinds only when its state is
// vouched.
func WriteGraphRows(w io.Writer, a GraphAnswer) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	rows := []any{graphHeaderRow{
		Row: "header", RowsVersion: GraphRowsVersion, SchemaVersion: a.SchemaVersion, Reverse: a.Reverse, Depth: a.Depth,
		Kinds: orEmpty(a.Kinds), DepsKinds: orEmpty(a.DepsKinds), GoConfig: a.GoConfig, Trusted: orEmpty(a.Trusted), Schema: "closure-rows", Tier: "provisional",
	}}
	for i, n := range a.Nodes {
		rows = append(rows, graphNodeRow{"node", i, n})
	}
	for i, arc := range a.Arcs {
		rows = append(rows, graphArcRow{"arc", i, arc})
	}
	i := 0
	for _, s := range a.Stoppers {
		for _, stop := range s.Stops {
			rows = append(rows, graphStopperRow{"stopper", i, s.ID, s.Class, stop})
			i++
		}
	}
	rows = append(rows, graphCoverageRow{"coverage", 0, graphCoverage(a), a.Complete, a.TreeComplete, a.DepthCut})
	for _, row := range rows {
		if err := enc.Encode(row); err != nil {
			return err
		}
	}
	_, err := w.Write(buf.Bytes())
	return err
}

// graphCoverage holds the walk to its stops. A stop code outside the coverage
// code set reads unvouched. An incomplete walk and a depth cut never read
// vouched, whatever their stop codes allow.
func graphCoverage(a GraphAnswer) coverage.Record {
	r := coverage.Record{Scope: coverage.ScopeTree, Family: GraphCoverageFamily, State: coverage.Vouched}
	for _, s := range a.Stoppers {
		for _, stop := range s.Stops {
			r.Grounds = append(r.Grounds, coverage.Code(stop.Code))
		}
	}
	if !a.Complete {
		r.Grounds = append(r.Grounds, coverage.CodeIncomplete)
	}
	if a.DepthCut {
		r.Grounds = append(r.Grounds, coverage.CodeReadLimit)
	}
	r = coverage.MeetCoverage(r, r)
	if r.Grounds == nil {
		r.Grounds = []coverage.Code{}
	}
	return r
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
