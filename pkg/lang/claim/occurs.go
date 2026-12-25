package claim

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// Occurs says that Name is written as an identifier at the line of the file. It claims a written name and never
// what the name binds to. Columns are not claimed.
const Occurs Kind = "occurs"

// FamilyOccurrences is the family of a lexical read of identifiers.
const FamilyOccurrences coverage.Family = "occurrences"

// The grounds of an Occurs claim.
const (
	GroundWritten         Ground = "written"             // yes: the line writes the name as an identifier
	GroundNoFile          Ground = "no-file"             // no: a tree read whole has no such file
	GroundNoLine          Ground = "no-line"             // no: the file ends before the line
	GroundCommentOrString Ground = "comment-or-string"   // no: the line has the name only in a comment or a string
	GroundNotWritten      Ground = "not-written"         // no: the line exists and does not have the name
	GroundUnmeasured      Ground = "unmeasured-language" // unknown: no admitted occurrence reader for the language
)

// occurrenceDialects are the dialects whose identifier reader was held to a native token list.
var occurrenceDialects = []string{"go", "python"}

// Lexical is what the caller's identifier reader saw of one file.
type Lexical struct {
	Dialect string        // the reader that ran, empty when the language has none
	Skipped coverage.Code // why the file was not read whole, empty when it was
	Missing bool          // a tree that was read whole has no such file
	Lines   int
	Names   []Written // one for each name claimed of the file
}

// Written is where one name stands in a file. OtherLines are the lines that have it in a comment or a string.
type Written struct {
	Name       string
	Ranges     []lang.SourceRange
	OtherLines []int
}

// identifierText reports whether name can be one written identifier in some language.
func identifierText(name string) bool {
	return name != "" && utf8.ValidString(name) && !strings.ContainsFunc(name, func(r rune) bool {
		if r < utf8.RuneSelf {
			return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r)
		}
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
}

func citeOccurrence(c Claim, f File, read bool) Cited {
	out := Cited{Claim: c, Answer: Unknown}
	out.Coverage = coverage.Record{Scope: coverage.ScopeFile, Family: FamilyOccurrences, State: coverage.Unvouched}
	lex := f.Lexical
	switch {
	case !read || lex == nil:
		out.Ground = GroundUnreadFile
	case !slices.Contains(occurrenceDialects, lex.Dialect):
		out.Ground = GroundUnmeasured
		out.Coverage.Grounds = []coverage.Code{coverage.CodeUnmeasuredReader}
	case lex.Missing:
		out.Answer, out.Ground = No, GroundNoFile
		out.Coverage.Scope, out.Coverage.State = coverage.ScopeTree, coverage.Vouched
	case lex.Skipped != "":
		out.Ground = GroundUnreadFile
		out.Coverage.Grounds = []coverage.Code{lex.Skipped}
	default:
		at := slices.IndexFunc(lex.Names, func(w Written) bool { return w.Name == c.Name })
		if at < 0 {
			out.Ground = GroundUnreadFile
			break
		}
		out.Coverage.State = coverage.Vouched
		for _, r := range lex.Names[at].Ranges {
			if r.Line == uint64(c.Line) {
				out.Ranges = append(out.Ranges, r)
			}
		}
		out.Answer = No
		switch {
		case len(out.Ranges) > 0:
			out.Answer, out.Ground, out.EvidenceLine = Yes, GroundWritten, c.Line
		case c.Line > lex.Lines:
			out.Ground = GroundNoLine
		case slices.Contains(lex.Names[at].OtherLines, c.Line):
			out.Ground = GroundCommentOrString
		default:
			out.Ground = GroundNotWritten
		}
	}
	out.Coverage = coverage.MeetCoverage(out.Coverage, out.Coverage)
	return out
}
