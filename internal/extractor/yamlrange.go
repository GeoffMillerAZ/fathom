package extractor

import (
	"bytes"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"gopkg.in/yaml.v3"
)

// The closed set of reasons an authored operand range is withheld (LX-55b
// R4). A reader stores one in a result's RangeWithheld; RangeNotWritten is
// the links view's own, for a value taken from a default or a convention.
const (
	RangeBlockScalar   = "block-scalar"  // a literal or folded scalar
	RangeMultiLine     = "multi-line"    // a plain or quoted scalar that continues on another line
	RangeEscape        = "escape"        // a double-quoted scalar with a backslash
	RangeAlias         = "alias"         // an alias node: the text lives at the anchor
	RangeProperty      = "property"      // an anchor or an explicit tag: the node starts at the property
	RangeMerge         = "merge"         // the value is inherited through a merge key
	RangeInterpolation = "interpolation" // the reader's own interpolation rule marks the value
	RangeReadback      = "readback"      // the self-check failed for another reason: a defect to class
	RangeNotWritten    = "not-written"   // no operand is written: a default or a convention
)

var yamlZeroRange core.SourceRange

var yamlBOM = []byte{0xEF, 0xBB, 0xBF}

// yamlScalarRange returns the authored byte range of the scalar n, read from
// a yaml.v3 parse of src, or the reason it is withheld. The range covers the
// path text only (between the quotes of a quoted scalar). It is emitted only
// when the bytes at the range read back to the parser's value under one of
// three closed forms: a plain scalar on one line, a single-quoted scalar on
// one line, or a double-quoted scalar on one line with no backslash. n must
// be the raw node, before any alias is followed or any line rewritten.
func yamlScalarRange(src []byte, n *yaml.Node) (core.SourceRange, string) {
	return newYAMLRanger(src).scalar(n)
}

// yamlRanger holds what one file's ranges share: the UTF-8 verdict, the
// byte offset of each line under the YAML break rule, the column marks of its
// long lines, and the LF index the SourceRange coordinates come from. A reader
// builds one per file.
type yamlRanger struct {
	src    []byte
	valid  bool
	starts []int
	index  core.SourceIndex
	marks  map[int][]int // by line, made by columnMarks on first use
	steps  int           // characters walked to find columns, for the growth test
}

func newYAMLRanger(src []byte) *yamlRanger {
	r := &yamlRanger{src: src, valid: utf8.Valid(src)}
	if !r.valid {
		return r
	}
	i := 0
	if bytes.HasPrefix(src, yamlBOM) {
		i = len(yamlBOM)
	}
	r.starts = append(r.starts, i)
	for i < len(src) {
		if size := yamlBreak(src, i); size > 0 {
			i += size
			r.starts = append(r.starts, i)
			continue
		}
		i++
	}
	r.index = core.NewSourceIndex(src)
	return r
}

// yamlBreak returns the length of the line break at i, or 0: CRLF, CR, LF,
// NEL, LS or PS, the breaks yaml.v3 counts lines by.
func yamlBreak(src []byte, i int) int {
	switch {
	case i >= len(src):
		return 0
	case src[i] == '\r' && i+1 < len(src) && src[i+1] == '\n':
		return 2
	case src[i] == '\r' || src[i] == '\n':
		return 1
	case src[i] == 0xC2 && i+1 < len(src) && src[i+1] == 0x85:
		return 2
	case src[i] == 0xE2 && i+2 < len(src) && src[i+1] == 0x80 && (src[i+2] == 0xA8 || src[i+2] == 0xA9):
		return 3
	}
	return 0
}

// offset converts a yaml.v3 one-based line and character column to a byte
// offset: the line from the break table, the column one per UTF-8 character.
func (r *yamlRanger) offset(line, col int) (int, bool) {
	if line < 1 || line > len(r.starts) || col < 1 {
		return 0, false
	}
	i, c := r.starts[line-1], 1
	if col > yamlMarkStride {
		marks := r.columnMarks(line)
		k := min((col-1)/yamlMarkStride, len(marks)-1)
		i, c = marks[k], k*yamlMarkStride+1
	}
	for ; c < col; c++ {
		r.steps++
		if i >= len(r.src) || yamlBreak(r.src, i) > 0 {
			return 0, false
		}
		_, size := utf8.DecodeRune(r.src[i:])
		i += size
	}
	return i, true
}

// yamlMarkStride is the number of characters between two column marks.
const yamlMarkStride = 256

// columnMarks returns the byte offsets of characters 1, 257, 513 and on of a
// line, so that offset walks fewer than yamlMarkStride characters from one. It
// reads the line once, on the first column past the stride.
func (r *yamlRanger) columnMarks(line int) []int {
	if marks, ok := r.marks[line]; ok {
		return marks
	}
	var marks []int
	for i, n := r.starts[line-1], 0; ; n++ {
		if n%yamlMarkStride == 0 {
			marks = append(marks, i)
		}
		if i >= len(r.src) || yamlBreak(r.src, i) > 0 {
			break
		}
		r.steps++
		_, size := utf8.DecodeRune(r.src[i:])
		i += size
	}
	if r.marks == nil {
		r.marks = map[int][]int{}
	}
	r.marks[line] = marks
	return marks
}

func (r *yamlRanger) scalar(n *yaml.Node) (core.SourceRange, string) {
	switch {
	case n == nil:
		return yamlZeroRange, RangeReadback
	case n.Kind == yaml.AliasNode:
		return yamlZeroRange, RangeAlias
	case n.Kind != yaml.ScalarNode:
		return yamlZeroRange, RangeReadback
	case n.Anchor != "" || n.Style&yaml.TaggedStyle != 0:
		return yamlZeroRange, RangeProperty
	case n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0:
		return yamlZeroRange, RangeBlockScalar
	case !r.valid:
		return yamlZeroRange, RangeReadback
	}
	src := r.src
	at, ok := r.offset(n.Line, n.Column)
	if !ok || at >= len(src) {
		return yamlZeroRange, RangeReadback
	}
	if src[at] == '!' || src[at] == '&' {
		return yamlZeroRange, RangeProperty
	}
	start, end, reason := 0, 0, ""
	switch {
	case n.Style&yaml.DoubleQuotedStyle != 0:
		start, end, reason = yamlDoubleQuoted(src, at, n.Value)
	case n.Style&yaml.SingleQuotedStyle != 0:
		start, end, reason = yamlSingleQuoted(src, at, n.Value)
	default:
		start, end, reason = yamlPlain(src, at, n.Value)
	}
	if reason != "" {
		return yamlZeroRange, reason
	}
	out, ok := r.index.Range(start, end)
	if !ok {
		return yamlZeroRange, RangeReadback
	}
	return out, ""
}

func yamlDoubleQuoted(src []byte, at int, value string) (int, int, string) {
	if src[at] != '"' {
		return 0, 0, RangeReadback
	}
	for i := at + 1; ; i++ {
		switch {
		case i >= len(src) || yamlBreak(src, i) > 0:
			return 0, 0, RangeMultiLine
		case src[i] == '\\':
			return 0, 0, RangeEscape
		case src[i] == '"':
			if string(src[at+1:i]) != value {
				return 0, 0, RangeReadback
			}
			return at + 1, i, ""
		}
	}
}

func yamlSingleQuoted(src []byte, at int, value string) (int, int, string) {
	if src[at] != '\'' {
		return 0, 0, RangeReadback
	}
	for i := at + 1; ; i++ {
		switch {
		case i >= len(src) || yamlBreak(src, i) > 0:
			return 0, 0, RangeMultiLine
		case src[i] == '\'' && i+1 < len(src) && src[i+1] == '\'':
			i++
		case src[i] == '\'':
			if strings.ReplaceAll(string(src[at+1:i]), "''", "'") != value {
				return 0, 0, RangeReadback
			}
			return at + 1, i, ""
		}
	}
}

func yamlPlain(src []byte, at int, value string) (int, int, string) {
	end := at + len(value)
	if value != "" && end <= len(src) && string(src[at:end]) == value && yamlPlainEnd(src, end) {
		return at, end, ""
	}
	// A plain scalar that continues on another line: its first line is a
	// proper prefix of the value.
	lineEnd := at
	for lineEnd < len(src) && yamlBreak(src, lineEnd) == 0 {
		lineEnd++
	}
	text := string(src[at:lineEnd])
	for _, mark := range []string{" #", "\t#"} {
		if cut := strings.Index(text, mark); cut >= 0 {
			text = text[:cut]
		}
	}
	text = strings.TrimRight(text, " \t")
	if lineEnd < len(src) && text != "" && len(value) > len(text) && strings.HasPrefix(value, text) {
		return 0, 0, RangeMultiLine
	}
	return 0, 0, RangeReadback
}

// yamlPlainEnd reports whether a plain scalar can end at i: at a break or
// the end of input, after blanks before a comment, a break or the end, or
// at a flow indicator (which ends a plain scalar only in flow context; in
// block context the parser's value would have included it).
func yamlPlainEnd(src []byte, i int) bool {
	blanks := false
	for ; i < len(src) && (src[i] == ' ' || src[i] == '\t'); i++ {
		blanks = true
	}
	switch {
	case i >= len(src), yamlBreak(src, i) > 0:
		return true
	case src[i] == '#':
		return blanks
	case src[i] == ',' || src[i] == ']' || src[i] == '}':
		return true
	}
	return false
}

// yamlRangeReadsBack is the B1 check a consumer can repeat: the bytes at r,
// decoded for n's form, equal n's value.
func yamlRangeReadsBack(src []byte, r core.SourceRange, n *yaml.Node) bool {
	if r.StartByte < 0 || r.EndByte > len(src) || r.StartByte > r.EndByte {
		return false
	}
	text := string(src[r.StartByte:r.EndByte])
	if n.Style&yaml.SingleQuotedStyle != 0 {
		text = strings.ReplaceAll(text, "''", "'")
	}
	return text == n.Value
}
