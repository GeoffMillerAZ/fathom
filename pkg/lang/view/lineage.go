package view

import (
	"cmp"
	pathpkg "path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Unknown reasons of SymbolTrace: a closed set.
const (
	TraceNoEqualTokens = "no-equal-tokens" // no symbol of the new tree is equal
	TraceTie           = "tie"             // more than one holder of the body and signature
	TraceNoBody        = "no-body"         // the declaration has no body value
	TraceNoFingerprint = "no-fingerprint"  // the signature or context value is absent
	TraceUnreadFile    = "unread-file"     // a file of the dialect was not read in full
)

// SymbolTrace says which Go and Python symbols moved between files of two
// trees. It never reads a symbol as deleted.
type SymbolTrace struct {
	// Same and Changed count symbols their file still declares. Uncompared
	// counts those with a value absent on either side.
	Same       int             `json:"same"`
	Changed    int             `json:"changed"`
	Uncompared int             `json:"uncompared"`
	Moved      []SymbolMove    `json:"moved"`
	Unknown    []SymbolUnknown `json:"unknown"`
	// Unread names what was not read in full. Symbols only there are not listed.
	Unread []SymbolUnread `json:"unread"`
}

// SymbolPosition is one declaration: its identity and where it is.
type SymbolPosition struct {
	Identity DeltaIdentity `json:"identity"`
	Path     string        `json:"path"`
	Line     int           `json:"line"`
	EndLine  int           `json:"end_line"`
}

// SymbolMove claims equal tokens in another file, never intent.
type SymbolMove struct {
	From SymbolPosition `json:"from"`
	To   SymbolPosition `json:"to"`
}

// SymbolUnknown is a symbol gone from its old file with no proven new place.
type SymbolUnknown struct {
	From   SymbolPosition `json:"from"`
	Reason string         `json:"reason"`
}

// SymbolUnread is a path of one side, "old" or "new", that was not read.
type SymbolUnread struct {
	Side   string `json:"side"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// traceDecl is a declaration's name within one file. A move across Go packages
// or Python modules changes the owner scope and Key, so neither is compared.
// A method's receiver or class is part of Name.
type traceDecl struct{ path, dialect, kind, name string }

type traceTokens struct{ dialect, body, signature string }

type traceSymbol struct {
	at                       SymbolPosition
	body, signature, context string
}

func (s traceSymbol) decl() traceDecl {
	return traceDecl{s.at.Path, s.at.Identity.Dialect, s.at.Identity.Kind, s.at.Identity.Name}
}

func (s traceSymbol) tokens() traceTokens {
	return traceTokens{s.at.Identity.Dialect, s.body, s.signature}
}

func (s traceSymbol) comparable() bool {
	return s.body != "" && s.signature != "" && s.context != ""
}

func (s traceSymbol) equal(o traceSymbol) bool {
	return s.body == o.body && s.signature == o.signature && s.context == o.context
}

type traceSide struct {
	symbols []traceSymbol
	decls   map[traceDecl][]traceSymbol
	holders map[traceTokens][]traceSymbol
}

// TraceMovedSymbols traces the symbols of old that their file in new no longer
// declares. Each side is the reading of a whole tree, unread paths included.
func TraceMovedSymbols(old, new []FileResult) SymbolTrace {
	out := SymbolTrace{Moved: []SymbolMove{}, Unknown: []SymbolUnknown{}, Unread: []SymbolUnread{}}
	blocked := map[string]bool{}
	before := out.readSide("old", old, blocked)
	after := out.readSide("new", new, blocked)
	for decl, from := range before.decls {
		out.compareInPlace(from, after.decls[decl])
	}
	for _, s := range before.symbols {
		if len(after.decls[s.decl()]) != 0 {
			continue
		}
		reason := ""
		holders := after.holders[s.tokens()]
		match := slices.IndexFunc(holders, func(o traceSymbol) bool {
			return o.at.Identity.Kind == s.at.Identity.Kind && o.at.Identity.Name == s.at.Identity.Name && o.context == s.context
		})
		switch {
		case blocked[s.at.Identity.Dialect]:
			reason = TraceUnreadFile
		case s.signature == "" || s.context == "":
			reason = TraceNoFingerprint
		case s.body == "":
			reason = TraceNoBody
		case match < 0:
			reason = TraceNoEqualTokens
		case len(holders) != 1 || len(before.holders[s.tokens()]) != 1:
			reason = TraceTie
		}
		if reason != "" {
			out.Unknown = append(out.Unknown, SymbolUnknown{From: s.at, Reason: reason})
			continue
		}
		out.Moved = append(out.Moved, SymbolMove{From: s.at, To: holders[match].at})
	}
	slices.SortFunc(out.Moved, func(a, b SymbolMove) int { return compareSymbolPosition(a.From, b.From) })
	slices.SortFunc(out.Unknown, func(a, b SymbolUnknown) int { return compareSymbolPosition(a.From, b.From) })
	slices.SortFunc(out.Unread, func(a, b SymbolUnread) int {
		return cmp.Or(cmp.Compare(a.Side, b.Side), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	return out
}

func compareSymbolPosition(a, b SymbolPosition) int {
	x, y := a.Identity, b.Identity
	return cmp.Or(cmp.Compare(x.Dialect, y.Dialect), cmp.Compare(x.Name, y.Name), cmp.Compare(x.Kind, y.Kind),
		cmp.Compare(a.Path, b.Path), cmp.Compare(x.Occurrence, y.Occurrence))
}

// compareInPlace counts the declarations one file holds on both sides, equal
// ones first. An old one left over, of several with one name, is a tie.
func (out *SymbolTrace) compareInPlace(from, to []traceSymbol) {
	if len(to) == 0 {
		return
	}
	left := slices.Clone(to)
	var rest []traceSymbol
	for _, s := range from {
		i := slices.IndexFunc(left, func(o traceSymbol) bool { return s.comparable() && s.equal(o) })
		if i < 0 {
			rest = append(rest, s)
			continue
		}
		out.Same++
		left = slices.Delete(left, i, i+1)
	}
	for i, s := range rest {
		switch {
		case i >= len(left):
			out.Unknown = append(out.Unknown, SymbolUnknown{From: s.at, Reason: TraceTie})
		case s.comparable() && left[i].comparable():
			out.Changed++
		default:
			out.Uncompared++
		}
	}
}

// readSide indexes one tree and records the dialects it could not read in full.
func (out *SymbolTrace) readSide(side string, files []FileResult, blocked map[string]bool) traceSide {
	read := traceSide{decls: map[traceDecl][]traceSymbol{}, holders: map[traceTokens][]traceSymbol{}}
	for _, file := range files {
		if dialects, reason := traceUnread(file); len(dialects) != 0 {
			for _, dialect := range dialects {
				blocked[dialect] = true
			}
			out.Unread = append(out.Unread, SymbolUnread{Side: side, Path: file.Path, Reason: reason})
		}
		dialect := file.Result.Dialect
		if dialect != "go" && dialect != "python" {
			continue
		}
		symbols := slices.Clone(file.Result.Symbols)
		slices.SortStableFunc(symbols, func(a, b lang.Symbol) int { return cmp.Compare(a.Line, b.Line) })
		for _, s := range symbols {
			if s.Kind == "PythonModule" {
				continue // the file itself, not a declaration
			}
			row := traceSymbol{
				at: SymbolPosition{
					Identity: DeltaIdentity{Dialect: dialect, Kind: s.Kind, Name: s.Name, Owner: s.Package},
					Path:     file.Path, Line: s.Line, EndLine: s.EndLine,
				},
				body: s.BodyFingerprint, signature: s.SignatureFingerprint, context: s.ContextFingerprint,
			}
			decl := row.decl()
			row.at.Identity.Occurrence = len(read.decls[decl]) + 1
			read.symbols = append(read.symbols, row)
			read.decls[decl] = append(read.decls[decl], row)
			if row.body != "" && row.signature != "" {
				read.holders[row.tokens()] = append(read.holders[row.tokens()], row)
			}
		}
	}
	return read
}

// traceUnread names the dialects a file may hold unread declarations of, and
// why. A path the inventory or a limit left out follows the file move rule:
// only the root .git entry is known to hide nothing. A file too large to read
// is known by its extension.
func traceUnread(file FileResult) ([]string, string) {
	var byName []string
	ext := strings.ToLower(pathpkg.Ext(file.Path))
	switch ext {
	case ".go":
		byName = []string{"go"}
	case ".py", ".pyi", ".pyw":
		byName = []string{"python"}
	}
	both := []string{"go", "python"}
	r := file.Result
	switch {
	case file.Err != "":
		switch {
		case file.Path == ".git":
			return nil, ""
		case byName != nil:
			return byName, file.Err
		case file.Err == "file-byte-limit" && ext != "":
			return nil, ""
		}
		return both, file.Err
	case r.Skipped == "" && !r.Incomplete && r.SyntaxErrorCount == 0:
		return nil, ""
	}
	reason := cmp.Or(r.Skipped, "incomplete")
	switch {
	case r.Dialect == "go" || r.Dialect == "python":
		return []string{r.Dialect}, reason
	case byName != nil:
		return byName, reason
	case r.Skipped == lang.SkipUnclassified || r.Skipped == lang.SkipBinary:
		return nil, "" // read, and no source of either dialect
	case r.Dialect == "" && ext == "":
		return both, reason
	}
	return nil, ""
}
