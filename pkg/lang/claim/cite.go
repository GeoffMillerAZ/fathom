// Package claim is provisional: it answers claims about source files with yes, no or unknown.
//
// A claim says that a file defines a symbol, that a symbol encloses a line, that a file imports a target or that a
// line writes a name. The caller reads the files and hands over the symbols, the import arcs, the identifiers and
// the coverage records. The package reads nothing itself. Every answer has a ground and the coverage record it rests
// on. "No" needs a record that reads Vouched. Everything else that is not shown reads unknown.
package claim

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// Kind is what a claim says.
type Kind string

// The kinds.
const (
	Defines  Kind = "defines"  // the file of the address declares the symbol
	Encloses Kind = "encloses" // the symbol's lines, first to last, hold the line
	Imports  Kind = "imports"  // a statement of the file imports the target directly
)

// The fact families a claim cites. FamilyImports is the import family of pkg/lang/deps.
const (
	FamilySymbols coverage.Family = "symbols"
	FamilyImports coverage.Family = "import"
)

// Claim is one statement to check. Subject is a symbol address (see lang.FormatSymbolAddress) for Defines and
// Encloses, and a slash path for Imports. PATH#KEY stands for every symbol of that key. Line is set for Encloses
// and Occurs only. Target is set for Imports only: a slash path in the tree, or the ecosystem:name of an external
// package. Occurs takes a slash path as its Subject and Name, the caller's own text, which answers echo.
type Claim struct {
	Kind    Kind   `json:"kind"`
	Subject string `json:"subject"`
	Line    int    `json:"line,omitempty"`
	Target  string `json:"target,omitempty"`
	Name    string `json:"name,omitempty"`
}

// Arc is one import of a file, as the caller's reader resolved it. To is a file or directory path in the tree, an
// ecosystem:name, or empty when the reader gave no target. Implied marks an arc that no statement wrote.
type Arc struct {
	To      string
	Line    int
	Implied bool
}

// File is what the caller read of one file. Result answers Defines and Encloses, and Arcs answer Imports. Coverage
// holds the records of the families. A family with no record is Unvouched, and two records of a family meet.
type File struct {
	Path     string
	Result   lang.Result
	Arcs     []Arc
	Coverage []coverage.Record
	Lexical  *Lexical // answers Occurs
}

// Answer is yes, no or unknown.
type Answer string

// The answers.
const (
	Yes     Answer = "yes"
	No      Answer = "no"
	Unknown Answer = "unknown"
)

// Ground is why an answer is what it is. The set is closed.
type Ground string

// The grounds of Yes and No.
const (
	GroundSymbol Ground = "symbol" // yes: the reader lists the symbol
	GroundArc    Ground = "arc"    // yes: the reader lists the import
	GroundAbsent Ground = "absent" // no: it is not listed, and the coverage is vouched
)

// The grounds of Unknown.
const (
	GroundNotVouched         Ground = "not-vouched"         // it is not listed, and the coverage does not vouch for absence
	GroundUnreadFile         Ground = "unread-file"         // the caller gave no read of the file
	GroundMisread            Ground = "misread"             // the read broke off or is not measured, so what it lists may be wrong
	GroundSeveralOfKey       Ground = "several-of-key"      // the address names several symbols
	GroundSpanUnknown        Ground = "span-unknown"        // the symbol's last line is not known
	GroundFingerprintUnknown Ground = "fingerprint-unknown" // a symbol of the key has no fingerprint to compare
	GroundNotADefinition     Ground = "not-a-definition"    // the symbol's kind has no canonical meaning
	GroundImpliedArc         Ground = "implied-arc"         // the file depends on the target, and no statement says so
	GroundDirectoryArc       Ground = "directory-arc"       // one of the target and an import is a directory that holds the other
	GroundUnresolvedArc      Ground = "unresolved-arc"      // an import has no target
	GroundExternalTarget     Ground = "external-target"     // an import may name the package another way
)

// Cited is the answer to one claim. EvidenceLine is where the symbol or the import starts for Yes, and 0 when it
// is not known. Ranges are where the line writes the name of an Occurs claim. Coverage is the record the answer rests on.
type Cited struct {
	Claim
	Answer       Answer             `json:"answer"`
	Ground       Ground             `json:"ground"`
	EvidenceLine int                `json:"evidence_line,omitempty"`
	Ranges       []lang.SourceRange `json:"ranges,omitempty"`
	Coverage     coverage.Record    `json:"coverage"`
}

// symbolDialects are the dialects whose symbol addresses and spans were read against a native parser.
var symbolDialects = []string{"go", "java", "python", "rust", "typescript"}

// misreadCodes are the grounds under which a listed symbol or import may itself be wrong.
var misreadCodes = []coverage.Code{
	coverage.CodeExtractorError, coverage.CodeIncomplete, coverage.CodeModuleMemoryLimit, coverage.CodeParseDeadline,
	coverage.CodeParseError, coverage.CodeSyntaxError, coverage.CodeUnmeasuredReader, coverage.CodeUnrecognized,
}

// SymbolCoverage is the coverage record of a file's symbols. It never reads Vouched, because no reading has proved
// the symbols of a dialect complete.
func SymbolCoverage(r lang.Result) coverage.Record {
	return coverage.MeetCoverage(symbolRead(r), coverage.Record{
		Scope: coverage.ScopeFile, Family: FamilySymbols, State: coverage.Vouched, Grounds: []coverage.Code{coverage.CodeKindNotComplete},
	})
}

// symbolRead holds what the reader says of its own read.
func symbolRead(r lang.Result) coverage.Record {
	var grounds []coverage.Code
	for _, reason := range []string{r.Skipped, r.Stop} {
		if reason != "" {
			grounds = append(grounds, coverage.Code(reason))
		}
	}
	if r.Incomplete {
		grounds = append(grounds, coverage.CodeIncomplete)
	}
	if r.SyntaxErrorCount > 0 {
		grounds = append(grounds, coverage.CodeSyntaxError)
	}
	if !slices.Contains(symbolDialects, r.Dialect) {
		grounds = append(grounds, coverage.CodeUnmeasuredReader)
	}
	return coverage.Record{Scope: coverage.ScopeFile, Family: FamilySymbols, State: coverage.Vouched, Grounds: grounds}
}

// CiteClaims answers each claim from the files, sorted by kind, subject, line and target with repeats removed.
// A claim whose file is not in files reads Unknown. The error is for a malformed claim and for a path given twice.
// It names positions only.
func CiteClaims(claims []Claim, files []File) ([]Cited, error) {
	byPath := make(map[string]File, len(files))
	for i, f := range files {
		if _, ok := byPath[f.Path]; ok {
			return nil, fmt.Errorf("file %d repeats a path", i+1)
		}
		byPath[f.Path] = f
	}
	out := make([]Cited, 0, len(claims))
	for i, c := range claims {
		path, err := c.Path()
		if err != nil {
			return nil, fmt.Errorf("claim %d: %w", i+1, err)
		}
		f, ok := byPath[path]
		if c.Kind == Occurs {
			out = append(out, citeOccurrence(c, f, ok))
			continue
		}
		// A file given for its identifiers alone was not read for any other claim.
		out = append(out, answer(c, f, ok && (f.Lexical == nil || len(f.Coverage) > 0)))
	}
	slices.SortFunc(out, func(a, b Cited) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Subject, b.Subject), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Target, b.Target), cmp.Compare(a.Name, b.Name))
	})
	return slices.CompactFunc(out, func(a, b Cited) bool { return a.Claim == b.Claim }), nil
}

var unescape = strings.NewReplacer("%25", "%", "%23", "#")

// Path returns the path of the file the claim is about, or an error when the claim is malformed.
func (c Claim) Path() (string, error) {
	path := c.Subject
	if c.Kind != Occurs && c.Name != "" {
		return "", errors.New("only occurs takes a name")
	}
	switch c.Kind {
	case Occurs:
		if c.Line < 1 || c.Target != "" || !identifierText(c.Name) {
			return "", errors.New("occurs needs a line from 1 and one identifier as its name, and takes no target")
		}
	case Defines, Encloses:
		written, key, ok := strings.Cut(c.Subject, "#")
		path = unescape.Replace(written)
		if !ok || key == "" || strings.Contains(key, "#") || lang.FormatSymbolAddress(path, "", "") != written+"#" {
			return "", errors.New("the subject is not a symbol address: want PATH#KEY or PATH#KEY~DISAMBIGUATOR")
		}
		if c.Target != "" || (c.Kind == Encloses) != (c.Line > 0) || c.Line < 0 {
			return "", errors.New("encloses needs a line from 1, defines takes none, and neither takes a target")
		}
	case Imports:
		if c.Line != 0 || !external(c.Target) && !fs.ValidPath(c.Target) {
			return "", errors.New("imports needs a target, a clean path or ECOSYSTEM:NAME, and takes no line")
		}
	default:
		return "", errors.New("the kind is not defines, encloses, imports or occurs")
	}
	if !fs.ValidPath(path) || path == "." {
		return "", errors.New("the subject's path is not a clean slash path")
	}
	return path, nil
}

var ecosystemName = regexp.MustCompile(`^[a-z][a-z0-9-]*:.`)

func external(target string) bool { return ecosystemName.MatchString(target) }

func answer(c Claim, f File, read bool) Cited {
	out := Cited{Claim: c, Answer: Unknown}
	family := FamilySymbols
	if c.Kind == Imports {
		family = FamilyImports
	}
	out.Coverage = familyRecord(f, family, read)
	switch {
	case !read || family == FamilySymbols && f.Result.Skipped != "":
		out.Ground = GroundUnreadFile
	case slices.ContainsFunc(out.Coverage.Grounds, misread):
		out.Ground = GroundMisread
	case c.Kind == Imports:
		out.Ground, out.EvidenceLine = citeArc(c.Target, f.Arcs, out.Coverage)
	default:
		out.Ground, out.EvidenceLine = citeSymbol(c, f)
	}
	switch {
	case out.Ground == GroundSymbol || out.Ground == GroundArc:
		out.Answer = Yes
	case out.Ground == GroundAbsent && out.Coverage.State == coverage.Vouched:
		out.Answer = No
	case out.Ground == GroundAbsent:
		out.Ground = GroundNotVouched
	}
	return out
}

// misread reports a ground that puts what was listed in doubt. A code that coverage does not recognize does too.
func misread(c coverage.Code) bool {
	return slices.Contains(misreadCodes, c) || !slices.Contains(coverage.Codes(), c)
}

// familyRecord meets the caller's records of a family, and for symbols what the reader says of its own read.
func familyRecord(f File, family coverage.Family, read bool) coverage.Record {
	out := coverage.Record{Scope: coverage.ScopeFile, Family: family, State: coverage.Vouched}
	if !slices.ContainsFunc(f.Coverage, func(r coverage.Record) bool { return r.Family == family }) {
		out.State = coverage.Unvouched
	}
	if read && family == FamilySymbols {
		out = coverage.MeetCoverage(out, symbolRead(f.Result))
	}
	for _, r := range f.Coverage {
		if r.Family == family {
			out = coverage.MeetCoverage(out, r)
		}
	}
	return coverage.MeetCoverage(out, out)
}

func citeSymbol(c Claim, f File) (Ground, int) {
	var match []lang.Symbol
	unprinted := false // a symbol of the key has no fingerprint, so it may be the one a disambiguator names
	for i, address := range lang.SymbolAddresses(f.Path, f.Result.Symbols) {
		s := f.Result.Symbols[i]
		if address == "" {
			continue
		}
		bare := lang.FormatSymbolAddress(f.Path, s.Key, "")
		if c.Subject == address || c.Subject == bare {
			match = append(match, s)
		} else if s.SignatureFingerprint == "" && strings.HasPrefix(c.Subject, bare+"~") {
			unprinted = true
		}
	}
	switch {
	case len(match) == 0 && unprinted:
		return GroundFingerprintUnknown, 0
	case len(match) == 0:
		return GroundAbsent, 0
	case slices.ContainsFunc(match, func(s lang.Symbol) bool { return s.Canonical == "" }):
		return GroundNotADefinition, 0
	case c.Kind == Defines:
		return GroundSymbol, match[0].Line
	case len(match) > 1:
		return GroundSeveralOfKey, 0
	}
	switch s := match[0]; {
	case s.Line < 1 || s.EndLine < s.Line:
		return GroundSpanUnknown, 0
	case s.Line <= c.Line && c.Line <= s.EndLine:
		return GroundSymbol, s.Line
	}
	return GroundAbsent, 0
}

func citeArc(target string, arcs []Arc, record coverage.Record) (Ground, int) {
	line, written := 0, false
	var implied, unresolved, directory bool
	for _, a := range arcs {
		switch {
		case a.To == "":
			unresolved = true
		case a.To == target && a.Implied:
			implied = true
		case a.To == target:
			if !written || a.Line < line {
				line = a.Line
			}
			written = true
		case !external(a.To) && !external(target) && (holds(a.To, target) || holds(target, a.To)):
			directory = true
		}
	}
	switch {
	case written:
		return GroundArc, line
	case implied:
		return GroundImpliedArc, 0
	case directory:
		return GroundDirectoryArc, 0
	case unresolved:
		return GroundUnresolvedArc, 0
	case external(target) && (len(arcs) > 0 || slices.Contains(record.Grounds, coverage.CodeOutsideTree)):
		return GroundExternalTarget, 0
	}
	return GroundAbsent, 0
}

// holds reports whether path lies under dir.
func holds(dir, path string) bool { return dir == "." || strings.HasPrefix(path, dir+"/") }
