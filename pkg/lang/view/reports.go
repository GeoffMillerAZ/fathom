package view

import (
	"encoding/json"
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// This file builds the documents of fathom-lang at, window, outline and find, so a Go caller gets the same
// answers as the command. All of it is provisional.

// reportVersion is the schema_version of the four documents.
const reportVersion = 1

// AtAnswer is one query of the at document. Enclosing is null when there is no candidate symbol (none, a skipped
// file, an unreadable file). Touched is an empty array, never null.
type AtAnswer struct {
	Path      string        `json:"path"`
	Start     int           `json:"start"`
	End       int           `json:"end"`
	Status    Status        `json:"status"`
	Enclosing *lang.Symbol  `json:"enclosing"`
	Touched   []lang.Symbol `json:"touched"`
	Complete  bool          `json:"complete"`
	Error     string        `json:"error"`
}

// AtReport is the at document.
type AtReport struct {
	SchemaVersion int        `json:"schema_version"`
	Queries       []AtAnswer `json:"queries"`
}

// NewAtReport wraps the answers in the at document.
func NewAtReport(answers []AtAnswer) AtReport { return AtReport{reportVersion, answers} }

// AnswerAt answers lines start to end of one file from its Index. A file with no Index is unknown, with errText.
func AnswerAt(shown string, start, end int, ix *Index, errText string) AtAnswer {
	a := AtAnswer{Path: shown, Start: start, End: end, Status: StatusUnknown, Touched: []lang.Symbol{}, Error: errText}
	if ix == nil {
		return a
	}
	enc, st := ix.EnclosingRange(start, end)
	a.Status = st
	if st == StatusFound || (st == StatusUnknown && enc != (lang.Symbol{})) {
		a.Enclosing = &enc
	}
	touched, complete := ix.Touched(start, end)
	if touched != nil {
		a.Touched = touched
	}
	a.Complete = complete
	return a
}

// WindowAnswer is one query of the window document. Plan is null when there is no plan (an unreadable file, a line
// past the end of the file). Lines is the number of lines of the file, 0 when it could not be counted.
type WindowAnswer struct {
	Path  string      `json:"path"`
	Line  int         `json:"line"`
	Size  int         `json:"size"`
	Lines int         `json:"lines"`
	Plan  *WindowPlan `json:"plan"`
	Error string      `json:"error"`
}

// WindowReport is the window document.
type WindowReport struct {
	SchemaVersion int            `json:"schema_version"`
	Queries       []WindowAnswer `json:"queries"`
}

// NewWindowReport wraps the answers in the window document.
func NewWindowReport(answers []WindowAnswer) WindowReport {
	return WindowReport{reportVersion, answers}
}

// AnswerWindow plans size lines around line of one file of lines lines. A file with no Index has no plan and
// carries errText.
func AnswerWindow(shown string, line, size, lines int, ix *Index, errText string) WindowAnswer {
	a := WindowAnswer{Path: shown, Line: line, Size: size, Lines: lines, Error: errText}
	if ix == nil {
		return a
	}
	plan, ok := Window(ix, line, size).Clamp(lines)
	if ok {
		a.Plan = &plan
	} else {
		a.Error = fmt.Sprintf("line %d is past the end of the file (%d lines)", line, lines)
	}
	return a
}

// OutlineFile is one file of the outline document. Outline is null when the file could not be read.
type OutlineFile struct {
	Path    string      `json:"path"`
	Error   string      `json:"error"`
	Outline *OutlineDoc `json:"outline"`
}

// OutlineReport is the outline document.
type OutlineReport struct {
	SchemaVersion int           `json:"schema_version"`
	Files         []OutlineFile `json:"files"`
}

// NewOutlineReport wraps the files in the outline document.
func NewOutlineReport(files []OutlineFile) OutlineReport {
	return OutlineReport{reportVersion, files}
}

// OutlineEntry outlines one read file. A nil result is an entry with an error and no outline.
func OutlineEntry(shown, errText string, res *lang.Result, opts OutlineOptions) OutlineFile {
	e := OutlineFile{Path: shown, Error: errText}
	if res != nil {
		d := Outline(shown, *res, opts)
		e.Outline = &d
	} else if e.Error == "" {
		e.Error = "no result"
	}
	return e
}

// FindSymbolRow is one match row of find.
type FindSymbolRow struct {
	SchemaVersion int         `json:"schema_version"`
	Row           string      `json:"row"`
	Path          string      `json:"path"`
	Dialect       string      `json:"dialect"`
	Match         string      `json:"match"`
	Symbol        lang.Symbol `json:"symbol"`
}

// FindSummaryRow is the last row of find.
type FindSummaryRow struct {
	SchemaVersion int        `json:"schema_version"`
	Row           string     `json:"row"`
	FilesRead     int        `json:"files_read"`
	FilesSkipped  int        `json:"files_skipped"`
	Truncated     bool       `json:"truncated"`
	Skipped       []TreeSkip `json:"skipped"`
	// Unfit lists each file the search read and its dialect filter admits
	// for which UnfitSyntax holds, with reason unfit-syntax, whether or
	// not Max cut the matches short (LX-53b N-D5). Its matches are listed,
	// but the reader may have missed declarations in it. Omitted when empty.
	Unfit []TreeSkip `json:"unfit,omitempty"`
}

// TreeSkipWire is a TreeSkip as JSON carries it: a path that is not UTF-8 is quoted, with its bytes beside it.
type TreeSkipWire struct {
	TreeSkip
	PathBytes []byte `json:"path_bytes,omitempty"`
}

// TreeSkipDisplay is the wire form of skipped. A nil list stays nil.
func TreeSkipDisplay(skipped []TreeSkip) []TreeSkipWire {
	var wire []TreeSkipWire
	if skipped != nil {
		wire = make([]TreeSkipWire, len(skipped))
	}
	for i, item := range skipped {
		wire[i].TreeSkip = item
		if !utf8.ValidString(item.Path) {
			wire[i].Path = strconv.Quote(item.Path)
			wire[i].PathBytes = []byte(item.Path)
		}
	}
	return wire
}

// MarshalJSON keeps raw skip identity for names JSON cannot represent.
func (s FindSummaryRow) MarshalJSON() ([]byte, error) {
	type summary FindSummaryRow
	return json.Marshal(struct {
		summary
		Skipped []TreeSkipWire `json:"skipped"`
		Unfit   []TreeSkipWire `json:"unfit,omitempty"`
	}{summary(s), TreeSkipDisplay(s.Skipped), TreeSkipDisplay(s.Unfit)})
}

// FindOptions selects symbols by name. Pattern is a path.Match glob when it holds a glob character, else an exact
// name or a prefix. The caller checks a glob is well formed. Kind and Dialect filter when not empty. Max bounds
// the matches.
type FindOptions struct {
	Pattern, Kind, Dialect string
	Max                    int
}

// FindReport is the find rows: the matches in file order, then the summary.
type FindReport struct {
	Matches []FindSymbolRow
	Summary FindSummaryRow
}

// Find selects symbols from a tree read.
func Find(tree TreeResult, opts FindOptions) FindReport {
	reads := func(file FileResult) bool {
		if file.Result.Incomplete || file.Result.Skipped != "" {
			return false
		}
		return opts.Dialect == "" || file.Result.Dialect == opts.Dialect
	}
	var unfit []TreeSkip
	for _, file := range tree.Files {
		if reads(file) && UnfitSyntax(file.Result) {
			unfit = append(unfit, TreeSkip{Path: file.Path, Reason: "unfit-syntax"})
		}
	}
	glob := strings.ContainsAny(opts.Pattern, "*?[\\")
	var matches []FindSymbolRow
	truncated := false
more:
	for _, file := range tree.Files {
		if !reads(file) {
			continue
		}
		for _, sym := range file.Result.Symbols {
			if opts.Kind != "" && sym.Canonical != opts.Kind {
				continue
			}
			match := findNameMatch(opts.Pattern, sym.Name, glob)
			if match == "" {
				continue
			}
			if len(matches) == opts.Max {
				truncated = true
				break more
			}
			matches = append(matches, FindSymbolRow{reportVersion, "symbol", file.Path, file.Result.Dialect, match, sym})
		}
	}
	return FindReport{matches, FindSummaryRow{reportVersion, "summary", tree.FilesRead, len(tree.Skipped), truncated, tree.Skipped, unfit}}
}

func findNameMatch(pattern, name string, glob bool) string {
	switch {
	case glob:
		if ok, _ := path.Match(pattern, name); ok {
			return "glob"
		}
	case name == pattern:
		return "exact"
	case strings.HasPrefix(name, pattern):
		return "prefix"
	}
	return ""
}
