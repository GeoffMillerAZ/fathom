package deps

import (
	"encoding/json"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// RowsVersion is the version of the dependency row shape. It is its own number: it does not follow the extract rows'
// (view.RowsVersion) and moves only when the dependency rows change. Provisional (CH-D6).
const RowsVersion = 2

// RowKind names a kind of row. It is the value of a row's "row" field, and the same type as view.RowKind.
type RowKind = view.RowKind

// The closed set of dependency row kinds. Header and file are the extract rows' names.
const (
	RowHeader          = view.KindHeader
	RowFile    RowKind = view.KindFile
	RowEdge    RowKind = "edge"
	RowUnknown RowKind = "unknown"
	RowSkip    RowKind = "skip"
	// RowCoverage is a coverage record of a file, from CoverageRows.
	RowCoverage RowKind = "coverage"
)

// HeaderRow is the first row of an export.
type HeaderRow struct {
	RowsVersion   int
	SchemaVersion int
}

// Row is one line of the dependency row export. Kind says which of the other fields it holds: Header for
// RowHeader; Path and File for RowFile; Path, I and Edge or Unknown for the rest. I is the zero-based position
// in the file's array, or among its coverage records. File has no arrays: they are the edge and unknown rows. Its JSON form is MarshalJSON's.
type Row struct {
	Kind    RowKind
	Path    string
	I       int
	Header  HeaderRow
	File    FileRow
	Edge    Edge
	Unknown Unknown
	Skip    view.TreeSkip
	// Coverage is the record of a RowCoverage row.
	Coverage coverage.Record
}

// SkipRow is one tree path that was not read. It is identical to a tree
// companion skip and is emitted after every file row in dependency rows v2.
type SkipRow struct {
	Row     RowKind `json:"row"`
	Path    string  `json:"path"`
	Reason  string  `json:"reason"`
	Subtree bool    `json:"subtree,omitempty"`
}

// FileRow is the file row's content: every field of FileDeps except its two row-exploded arrays, with the JSON
// name it has. CompleteKinds is the one list it holds. It holds no Edges or Unknowns, so building a file row never
// writes a FileDeps edge slice. TestRowsCarryEveryJSONTag fails when a field added to FileDeps is not copied here.
type FileRow struct {
	Path     string `json:"path"`
	Dialect  string `json:"dialect"`
	Measured bool   `json:"measured"`
	Trusted  bool   `json:"trusted"`
	Complete bool   `json:"complete"`
	// CompleteKinds is the file's list of edge kinds proved complete when Complete is false, sorted by wire value
	// and omitted when empty. It is a per-file property, not an edge or unknown row.
	CompleteKinds    []Kind `json:"complete_kinds,omitempty"`
	SuppliedResolver bool   `json:"supplied_resolver,omitempty"`
}

// Header returns the first row of an export. schemaVersion is the schema_version of the nested deps document the
// rows mirror.
func Header(schemaVersion int) Row {
	return Row{Kind: RowHeader, Header: HeaderRow{RowsVersion: RowsVersion, SchemaVersion: schemaVersion}}
}

// Rows returns the rows of one file: its file row, then its edges, then its unknowns, each in array order. The
// file row holds every field of FileDeps except Edges and Unknowns (CompleteKinds included), so a field added to
// FileDeps is in the row with the JSON name it has. Rows hold copies of f's values, so a later change to f changes
// no row already returned. The readers return empty arrays, never nil, and Rows treats a nil array as empty, as it prints a nil
// DecidableBy as an empty array.
func Rows(f FileDeps) []Row {
	// CompleteKinds is cloned: a row must not share a backing array with f, or a later write to f's list would
	// change a row already returned.
	file := FileRow{f.Path, f.Dialect, f.Measured, f.Trusted, f.Complete, slices.Clone(f.CompleteKinds), f.SuppliedResolver}
	rows := make([]Row, 0, 1+len(f.Edges)+len(f.Unknowns))
	rows = append(rows, Row{Kind: RowFile, Path: f.Path, File: file})
	for i, e := range f.Edges {
		rows = append(rows, Row{Kind: RowEdge, Path: f.Path, I: i, Edge: e})
	}
	for i, u := range f.Unknowns {
		u.DecidableBy = slices.Clone(u.DecidableBy)
		rows = append(rows, Row{Kind: RowUnknown, Path: f.Path, I: i, Unknown: u})
	}
	return rows
}

// The wire forms. A file row embeds FileRow, and an edge or unknown row embeds the struct it mirrors, so a field
// added to FileRow, Edge or Unknown is in its row with the JSON name it already has.
type (
	headerLine struct {
		Row           RowKind `json:"row"`
		RowsVersion   int     `json:"rows_version"`
		SchemaVersion int     `json:"schema_version"`
		Schema        string  `json:"schema"`
		Tier          string  `json:"tier"`
	}
	fileLine struct {
		Row RowKind `json:"row"`
		FileRow
	}
	edgeLine struct {
		Row  RowKind `json:"row"`
		Path string  `json:"path"`
		I    int     `json:"i"`
		Edge
	}
	unknownLine struct {
		Row  RowKind `json:"row"`
		Path string  `json:"path"`
		I    int     `json:"i"`
		Unknown
	}
	coverageLine struct {
		Row  RowKind `json:"row"`
		Path string  `json:"path"`
		I    int     `json:"i"`
		coverage.Record
	}
)

// MarshalJSON is the stable encoding of a row: one compact JSON object whose fields come in the order of the
// row kind's shape, with the same string escaping as the nested document. Equal rows give equal bytes.
func (r Row) MarshalJSON() ([]byte, error) {
	switch r.Kind {
	case RowHeader:
		return json.Marshal(headerLine{r.Kind, r.Header.RowsVersion, r.Header.SchemaVersion, "deps-rows", "provisional"})
	case RowFile:
		return json.Marshal(fileLine{Row: r.Kind, FileRow: r.File})
	case RowEdge:
		return json.Marshal(edgeLine{r.Kind, r.Path, r.I, r.Edge})
	case RowUnknown:
		u := r.Unknown
		if u.DecidableBy == nil {
			u.DecidableBy = []DecidableBy{}
		}
		return json.Marshal(unknownLine{r.Kind, r.Path, r.I, u})
	case RowCoverage:
		return json.Marshal(coverageLine{r.Kind, r.Path, r.I, r.Coverage})
	case RowSkip:
		return json.Marshal(SkipRow{r.Kind, r.Skip.Path, r.Skip.Reason, r.Skip.Subtree})
	}
	return nil, &json.UnsupportedValueError{Str: "unknown row kind " + string(r.Kind)}
}
