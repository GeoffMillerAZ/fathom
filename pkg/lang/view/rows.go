package view

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// RowsVersion is the version of the row shape. Provisional (CH-D6).
const RowsVersion = 2

// RowKind names a kind of row. It is the value of a row's "row" field.
type RowKind string

// The closed set of row kinds.
const (
	KindHeader     RowKind = "header"
	KindFile       RowKind = "file"
	KindSymbol     RowKind = "symbol"
	KindReference  RowKind = "reference"
	KindUnresolved RowKind = "unresolved"
	KindFact       RowKind = "fact"
	KindNote       RowKind = "note"
	// KindSite is one recorded site of a reference: one row per entry of its Lines, or one row at its Line
	// (NULL when 0) when it has no Lines. Rows version 2.
	KindSite RowKind = "site"
	// KindSyntaxError is one syntax position of the file.
	KindSyntaxError RowKind = "syntax_error"
)

// FileRow is the per-file row: what the nested document holds for a file apart from its arrays, and what is
// needed to rebuild the nested entry exactly. HasResult is false when the nested entry's result is null (the
// file could not be read): its Error says why and the other fields are zero. NullArrays names the Result arrays
// that are null, not empty, in the nested document, from symbols, references, unresolved, facts and notes.
type FileRow struct {
	Error            string
	Dialect          string
	Language         string
	Skipped          string
	Level            string
	Incomplete       bool
	HasResult        bool
	NullArrays       []string
	SyntaxErrorCount int
	Stop             string // the Result's Stop (LX-54s); omitted from the row when empty
	// Structure is the Result's Structure; omitted from the row when nil.
	Structure *lang.Structure
}

// HeaderRow is the first row of an export.
type HeaderRow struct {
	RowsVersion   int
	SchemaVersion int
}

// Row is one line of the row export. Kind says which of the other fields it holds: Header for KindHeader;
// Path and File for KindFile; Path, I and one of Symbol, Reference, Unresolved, Fact, Note, Site or SyntaxError for the rest. I
// is the zero-based position in the Result's array (for a site, its position among the file's sites). Its JSON
// form is MarshalJSON's.
//
// ToI, FromI and EntityI are the join positions of rows version 2, from lang.Result.Joins: the position in the
// same file's symbols of a reference's target (ToI) and source (FromI), of an unresolved reference's source
// (FromI) and of a fact's entity (EntityI). Nil is unknown, and loads as NULL: no one symbol is known, or the
// Result carries no Joins. Join rows on (path, i), never on a key: keys repeat within a file.
type Row struct {
	Kind        RowKind
	Path        string
	I           int
	Header      HeaderRow
	File        FileRow
	Symbol      lang.Symbol
	Reference   lang.Reference
	Unresolved  lang.Unresolved
	Fact        lang.Fact
	Note        string
	Site        SiteRow
	SyntaxError lang.SyntaxError
	// BodyTokenCount is the size of a Go symbol's fingerprinted body.
	// Zero when the row carries no count.
	BodyTokenCount int
	ToI            *int
	FromI          *int
	EntityI        *int
}

// SiteRow is one recorded site of a reference: Reference is the reference's i, Line the site's line, 0 when the
// reader recorded none.
type SiteRow struct {
	Reference int
	Line      int
}

// Header returns the first row of an export. schemaVersion is the schema_version of the nested extract document
// the rows mirror.
func Header(schemaVersion int) Row {
	return Row{Kind: KindHeader, Header: HeaderRow{RowsVersion: RowsVersion, SchemaVersion: schemaVersion}}
}

// Rows returns the rows of one file: its file row, then its symbols, references, unresolved references, facts,
// notes and syntax errors, each in array order. errText is the error the nested document shows for the file. When it
// is not empty the file has no result: Rows returns the file row alone, with HasResult false, and ignores r. The rows
// hold copies of r's values, so a later change to r changes no row already returned.
func Rows(path string, errText string, r lang.Result) []Row {
	if errText != "" {
		return []Row{{Kind: KindFile, Path: path, File: FileRow{Error: errText, NullArrays: []string{}}}}
	}
	null := []string{}
	for _, a := range []struct {
		name string
		null bool
	}{{"symbols", r.Symbols == nil}, {"references", r.References == nil}, {"unresolved", r.Unresolved == nil}, {"facts", r.Facts == nil}, {"notes", r.Notes == nil}} {
		if a.null {
			null = append(null, a.name)
		}
	}
	rows := make([]Row, 0, 1+len(r.Symbols)+len(r.References)+len(r.Unresolved)+len(r.Facts)+len(r.Notes)+len(r.SyntaxErrors))
	rows = append(rows, Row{Kind: KindFile, Path: path, File: FileRow{
		Dialect: r.Dialect, Language: r.Language, Skipped: r.Skipped, Level: r.Level,
		Incomplete: r.Incomplete, HasResult: true, NullArrays: null, SyntaxErrorCount: r.SyntaxErrorCount, Stop: r.Stop,
		Structure: r.Structure,
	}})
	j := r.Joins
	for i, s := range r.Symbols {
		row := Row{Kind: KindSymbol, Path: path, I: i, Symbol: s}
		if j != nil && i < len(j.BodyTokenCounts) && s.BodyFingerprint != "" {
			row.BodyTokenCount = j.BodyTokenCounts[i]
		}
		rows = append(rows, row)
	}
	for i, s := range r.References {
		s.Lines = slices.Clone(s.Lines)
		row := Row{Kind: KindReference, Path: path, I: i, Reference: s}
		if j != nil {
			row.ToI, row.FromI = position(j.ReferenceTo, i), position(j.ReferenceFrom, i)
		}
		rows = append(rows, row)
	}
	for i, s := range r.Unresolved {
		row := Row{Kind: KindUnresolved, Path: path, I: i, Unresolved: s}
		if j != nil {
			row.FromI = position(j.UnresolvedFrom, i)
		}
		rows = append(rows, row)
	}
	for i, s := range r.Facts {
		row := Row{Kind: KindFact, Path: path, I: i, Fact: s}
		if j != nil {
			row.EntityI = position(j.FactEntity, i)
		}
		rows = append(rows, row)
	}
	for i, s := range r.Notes {
		rows = append(rows, Row{Kind: KindNote, Path: path, I: i, Note: s})
	}
	site := 0
	for i, s := range r.References {
		lines := s.Lines
		if len(lines) == 0 {
			lines = []int{s.Line}
		}
		for _, l := range lines {
			rows = append(rows, Row{Kind: KindSite, Path: path, I: site, Site: SiteRow{Reference: i, Line: l}})
			site++
		}
	}
	for i, position := range r.SyntaxErrors {
		rows = append(rows, Row{Kind: KindSyntaxError, Path: path, I: i, SyntaxError: position})
	}
	return rows
}

// position is xs[i] when it names a symbol, nil when it is -1 or xs has no entry i.
func position(xs []int, i int) *int {
	if i >= len(xs) || xs[i] < 0 {
		return nil
	}
	p := xs[i]
	return &p
}

// The wire forms. A row's struct fields are the matching lang struct, embedded, so a field added to lang.Symbol
// or its siblings is in the rows with the JSON name it already has.
type (
	headerLine struct {
		Row           RowKind `json:"row"`
		RowsVersion   int     `json:"rows_version"`
		SchemaVersion int     `json:"schema_version"`
		Schema        string  `json:"schema"`
		Tier          string  `json:"tier"`
	}
	fileLine struct {
		Row              RowKind  `json:"row"`
		Path             string   `json:"path"`
		Error            string   `json:"error"`
		Dialect          string   `json:"dialect"`
		Language         string   `json:"language"`
		Skipped          string   `json:"skipped"`
		Level            string   `json:"level"`
		Incomplete       bool     `json:"incomplete"`
		HasResult        bool     `json:"has_result"`
		NullArrays       []string `json:"null_arrays"`
		SyntaxErrorCount int      `json:"syntax_error_count,omitempty"`
		Stop             string   `json:"stop,omitempty"`

		Structure *lang.Structure `json:"structure,omitempty"`
	}
	symbolLine struct {
		Row  RowKind `json:"row"`
		Path string  `json:"path"`
		I    int     `json:"i"`
		lang.Symbol
		BodyTokenCount int `json:"body_token_count,omitempty"`
	}
	referenceLine struct {
		Row  RowKind `json:"row"`
		Path string  `json:"path"`
		I    int     `json:"i"`
		lang.Reference
		ToI   *int `json:"to_i"`
		FromI *int `json:"from_i"`
	}
	unresolvedLine struct {
		Row  RowKind `json:"row"`
		Path string  `json:"path"`
		I    int     `json:"i"`
		lang.Unresolved
		FromI *int `json:"from_i"`
	}
	factLine struct {
		Row  RowKind `json:"row"`
		Path string  `json:"path"`
		I    int     `json:"i"`
		lang.Fact
		EntityI *int `json:"entity_i"`
	}
	siteLine struct {
		Row        RowKind `json:"row"`
		Path       string  `json:"path"`
		I          int     `json:"i"`
		ReferenceI int     `json:"reference_i"`
		Line       *int    `json:"line"`
	}
	syntaxErrorLine struct {
		Row  RowKind `json:"row"`
		Path string  `json:"path"`
		I    int     `json:"i"`
		lang.SyntaxError
	}
	noteLine struct {
		Row  RowKind `json:"row"`
		Path string  `json:"path"`
		I    int     `json:"i"`
		Note string  `json:"note"`
	}
)

// MarshalJSON is the stable encoding of a row: one compact JSON object whose fields come in the order of the
// row kind's shape, with the same string escaping as the nested document. Equal rows give equal bytes.
func (r Row) MarshalJSON() ([]byte, error) {
	switch r.Kind {
	case KindHeader:
		return json.Marshal(headerLine{r.Kind, r.Header.RowsVersion, r.Header.SchemaVersion, "rows", "provisional"})
	case KindFile:
		f := r.File
		null := f.NullArrays
		if null == nil {
			null = []string{}
		}
		return json.Marshal(fileLine{r.Kind, r.Path, f.Error, f.Dialect, f.Language, f.Skipped, f.Level, f.Incomplete, f.HasResult, null, f.SyntaxErrorCount, f.Stop, f.Structure})
	case KindSymbol:
		return json.Marshal(symbolLine{r.Kind, r.Path, r.I, r.Symbol, r.BodyTokenCount})
	case KindReference:
		return json.Marshal(referenceLine{r.Kind, r.Path, r.I, r.Reference, r.ToI, r.FromI})
	case KindUnresolved:
		return json.Marshal(unresolvedLine{r.Kind, r.Path, r.I, r.Unresolved, r.FromI})
	case KindFact:
		return json.Marshal(factLine{r.Kind, r.Path, r.I, r.Fact, r.EntityI})
	case KindSite:
		var line *int
		if r.Site.Line > 0 {
			l := r.Site.Line
			line = &l
		}
		return json.Marshal(siteLine{r.Kind, r.Path, r.I, r.Site.Reference, line})
	case KindNote:
		return json.Marshal(noteLine{r.Kind, r.Path, r.I, r.Note})
	case KindSyntaxError:
		return json.Marshal(syntaxErrorLine{r.Kind, r.Path, r.I, r.SyntaxError})
	}
	return nil, &json.UnsupportedValueError{Str: "unknown row kind " + string(r.Kind)}
}

// WriteLines writes each row as its MarshalJSON line followed by a newline: JSON Lines. It is the one writer of
// row exports: WriteJSONLines is its form for Row, and the dependency rows of pkg/lang/deps use it too.
func WriteLines[R json.Marshaler](w io.Writer, rows []R) error {
	var buf bytes.Buffer
	for _, r := range rows {
		b, err := r.MarshalJSON()
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	_, err := w.Write(buf.Bytes())
	return err
}

// WriteJSONLines writes each row as its MarshalJSON line followed by a newline: JSON Lines. It is what
// fathom-lang extract -rows prints.
func WriteJSONLines(w io.Writer, rows []Row) error { return WriteLines(w, rows) }
