package view

import (
	"bytes"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The reasons a SQL spelling may or may not be the name.
const (
	reasonRoutineBody = "routine-body" // a dollar quoted body holds the spelling
	reasonKeywordWord = "keyword-word" // an unquoted keyword the scanner does not call a name
)

// sqlKeywords are the PostgreSQL words that are reserved, type or function names, or column names. Unquoted, the
// scanner does not read them as identifiers. Unreserved keywords are absent: they are names like any other.
var sqlKeywords = func() map[string]bool {
	out := map[string]bool{}
	for _, word := range strings.Fields(`all analyse analyze and any array as asc asymmetric authorization between bigint
		binary bit boolean both case cast char character check coalesce collate collation column concurrently
		constraint create cross current_catalog current_date current_role current_schema current_time
		current_timestamp current_user dec decimal default deferrable desc distinct do else end except exists
		extract false fetch float for foreign freeze from full grant greatest group grouping having ilike in
		initially inner inout int integer intersect interval into is isnull join json json_array json_arrayagg
		json_exists json_object json_objectagg json_query json_scalar json_serialize json_table json_value lateral
		leading least left like limit localtime localtimestamp merge_action national natural nchar none normalize
		not notnull null nullif numeric offset on only or order out outer overlaps overlay placing position
		precision primary real references returning right row select session_user setof similar smallint some
		substring symmetric system_user table tablesample then time timestamp to trailing treat trim true union
		unique user using values varchar variadic verbose when where window with xmlattributes xmlconcat
		xmlelement xmlexists xmlforest xmlnamespaces xmlparse xmlpi xmlroot xmlserialize xmltable`) {
		out[word] = true
	}
	return out
}()

// sqlWord is an identifier or keyword at [start, end). A quoted word's range holds its quotes.
type sqlWord struct {
	start, end int
	quoted     bool
	dotBefore  bool // only a dot stands between it and the word before
}

type sqlRead struct {
	words                     []sqlWord
	comments, strings, bodies [][2]int
}

// readSQLOccurrences reads one whole PostgreSQL file or gives the reason it is a skip. An unquoted word matches
// without ASCII case and a quoted word exactly. A dotted name matches words joined by dots. It binds nothing.
func readSQLOccurrences(src []byte, name string) (*OccurrenceResult, string) {
	read, reason := scanSQL(src)
	if reason != "" {
		return nil, reason
	}
	out := &OccurrenceResult{Ranges: []lang.SourceRange{}}
	index := lang.NewSourceIndex(src)
	parts := strings.Split(name, ".")
	unknown := func(start, end int, why string) {
		at, _ := index.Range(start, end)
		out.Unknown = append(out.Unknown, OccurrenceUnknown{Range: at, Reason: why})
	}
next:
	for i := 0; i+len(parts) <= len(read.words); i++ {
		keyword := false
		for j, part := range parts {
			word := read.words[i+j]
			text := string(src[word.start:word.end])
			switch {
			case j > 0 && !word.dotBefore:
				continue next
			case word.quoted:
				if strings.ReplaceAll(text[1:len(text)-1], `""`, `"`) != part {
					continue next
				}
			case asciiLower(text) != asciiLower(part):
				continue next
			// After a dot every word is a name.
			case j == 0 && !word.dotBefore && sqlKeywords[asciiLower(text)]:
				keyword = true
			}
		}
		start, end := read.words[i].start, read.words[i+len(parts)-1].end
		// After a dot the scanner still calls a keyword a keyword.
		if first := read.words[i]; len(parts) == 1 && !first.quoted && sqlKeywords[asciiLower(name)] {
			keyword = true
		}
		if keyword {
			unknown(start, end, reasonKeywordWord)
			continue
		}
		at, _ := index.Range(start, end)
		out.Ranges = append(out.Ranges, at)
	}
	lower := asciiLower(name)
	count := spellingCount
	if len(parts) > 1 {
		count = referenceCount
	}
	for _, span := range read.comments {
		out.CommentMatches += count(asciiLower(string(src[span[0]:span[1]])), lower)
	}
	for _, span := range read.strings {
		out.StringMatches += count(asciiLower(string(src[span[0]:span[1]])), lower)
	}
	// A body is not lexed, so a dotted name may be written there in any form that holds each of its parts.
	for _, span := range read.bodies {
		body := asciiLower(string(src[span[0]:span[1]]))
		if slices.ContainsFunc(parts, func(part string) bool { return len(sqlSpellings(body, asciiLower(part))) == 0 }) {
			continue
		}
		last := asciiLower(parts[len(parts)-1])
		for _, start := range sqlSpellings(body, last) {
			unknown(span[0]+start, span[0]+start+len(last), reasonRoutineBody)
		}
	}
	slices.SortStableFunc(out.Unknown, func(a, b OccurrenceUnknown) int { return a.Range.StartByte - b.Range.StartByte })
	return out, ""
}

// sqlSpellings gives where name stands in text and is not part of a longer word.
func sqlSpellings(text, name string) []int {
	var out []int
	for from := 0; name != ""; {
		i := strings.Index(text[from:], name)
		if i < 0 {
			break
		}
		start, end := from+i, from+i+len(name)
		if (start == 0 || !sqlNameByte(text[start-1])) && (end == len(text) || !sqlNameByte(text[end])) {
			out = append(out, start)
		}
		from = start + 1
	}
	return out
}

// asciiLower folds as PostgreSQL does in a multibyte encoding and keeps every byte offset.
func asciiLower(text string) string {
	out := []byte(text)
	for i, b := range out {
		if b >= 'A' && b <= 'Z' {
			out[i] = b + 'a' - 'A'
		}
	}
	return string(out)
}

func sqlNameStart(b byte) bool {
	return b == '_' || b >= 0x80 || (b|0x20 >= 'a' && b|0x20 <= 'z')
}

func sqlNameByte(b byte) bool { return sqlNameStart(b) || (b >= '0' && b <= '9') }

// scanSQL cuts PostgreSQL text into words, comments, strings and dollar bodies, or names why it cannot. A psql
// command line is passed over.
func scanSQL(src []byte) (sqlRead, string) {
	var out sqlRead
	n := len(src)
	at := func(i int) byte {
		if i < n {
			return src[i]
		}
		return 0
	}
	// subscript tells whether a [ here follows a value, as it does in PostgreSQL.
	subscript, dot, lineStart := false, false, true
	brackets := 0
	i := 0
	if bytes.HasPrefix(src, []byte("\xef\xbb\xbf")) {
		i = 3
	}
	for i < n {
		b := src[i]
		switch {
		case b == '\n':
			lineStart = true
			i++
			continue
		case b == ' ' || b == '\t' || b == '\r' || b == '\f' || b == '\v':
			i++
			continue
		case b == '-' && at(i+1) == '-':
			end := i
			for end < n && src[end] != '\n' && src[end] != '\r' {
				end++
			}
			out.comments = append(out.comments, [2]int{i, end})
			i = end
			continue
		case b == '/' && at(i+1) == '*':
			end, depth := i+2, 1
			for end < n && depth > 0 {
				switch {
				case src[end] == '*' && at(end+1) == '/':
					depth, end = depth-1, end+2
				case src[end] == '/' && at(end+1) == '*':
					depth, end = depth+1, end+2
				default:
					end++
				}
			}
			if depth > 0 {
				return sqlRead{}, "unreadable"
			}
			out.comments = append(out.comments, [2]int{i, end})
			i = end
			continue
		case b == '\\':
			if !lineStart {
				return sqlRead{}, "unreadable"
			}
			// \. ends the data of a COPY, which is not SQL text.
			if at(i+1) == '.' {
				return sqlRead{}, "copy-data"
			}
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		lineStart = false
		value, isDot := false, false
		switch {
		case b == '\'':
			end := sqlString(src, i, false)
			if end < 0 {
				return sqlRead{}, "unreadable"
			}
			out.strings = append(out.strings, [2]int{i, end})
			i, value = end, true
		case (b|0x20 == 'e' || b|0x20 == 'b' || b|0x20 == 'x' || b|0x20 == 'n') && at(i+1) == '\'':
			end := sqlString(src, i+1, b|0x20 == 'e')
			if end < 0 {
				return sqlRead{}, "unreadable"
			}
			out.strings = append(out.strings, [2]int{i, end})
			i, value = end, true
		case b|0x20 == 'u' && at(i+1) == '&' && at(i+2) == '"':
			return sqlRead{}, "unicode-escape-identifier"
		case b == '"':
			end := i + 1
			for end < n && (src[end] != '"' || at(end+1) == '"') {
				if src[end] == '"' {
					end++
				}
				end++
			}
			if end >= n || end == i+1 {
				return sqlRead{}, "unreadable"
			}
			out.words = append(out.words, sqlWord{start: i, end: end + 1, quoted: true, dotBefore: dot})
			i, value = end+1, true
		case sqlNameStart(b):
			end := i + 1
			for end < n && (sqlNameByte(src[end]) || src[end] == '$') {
				end++
			}
			out.words = append(out.words, sqlWord{start: i, end: end, dotBefore: dot})
			word := asciiLower(string(src[i:end]))
			// After these words a [ opens a quoted name of another dialect.
			value = !slices.Contains(sqlBeforeName, word)
			i = end
		case b >= '0' && b <= '9' || b == '.' && at(i+1) >= '0' && at(i+1) <= '9':
			end := sqlNumber(src, i)
			if end < n && sqlNameStart(src[end]) {
				return sqlRead{}, "unreadable"
			}
			i, value = end, true
		case b == '$' && at(i+1) >= '0' && at(i+1) <= '9':
			end := i + 1
			for end < n && src[end] >= '0' && src[end] <= '9' {
				end++
			}
			if end < n && sqlNameStart(src[end]) {
				return sqlRead{}, "unreadable"
			}
			i, value = end, true
		case b == '$':
			end := i + 1
			if sqlNameStart(at(end)) {
				for end < n && sqlNameByte(src[end]) {
					end++
				}
			}
			if at(end) != '$' {
				i++
				break
			}
			tag := src[i : end+1]
			length := bytes.Index(src[end+1:], tag)
			if length < 0 {
				return sqlRead{}, "unreadable"
			}
			out.bodies = append(out.bodies, [2]int{end + 1, end + 1 + length})
			i, value = end+1+length+len(tag), true
		case b == '`':
			return sqlRead{}, "other-dialect"
		case b == '[':
			if !subscript {
				return sqlRead{}, "other-dialect"
			}
			brackets++
			i, value = i+1, true
		case b == ']':
			brackets--
			i, value = i+1, true
		default:
			// A comma between the lists of ARRAY[[1],[2]] is inside brackets.
			value = b == ')' || b == ',' && brackets > 0
			isDot = b == '.' && len(out.words) > 0 && sqlOnlySpace(src, out, i)
			i++
		}
		subscript = value
		dot = isDot
	}
	return out, ""
}

var sqlBeforeName = strings.Fields(`add alter and as by column constraint drop exec execute exists from function index
	into join key on or proc procedure references select set table trigger update use view where`)

// sqlOnlySpace tells whether the dot at i directly follows the last word, apart from space and comments.
func sqlOnlySpace(src []byte, read sqlRead, i int) bool {
	from := read.words[len(read.words)-1].end
	for k := len(read.comments) - 1; from < i; {
		switch {
		case src[i-1] == ' ' || src[i-1] == '\t' || src[i-1] == '\n' || src[i-1] == '\r' || src[i-1] == '\f':
			i--
		case k >= 0 && read.comments[k][1] == i:
			i, k = read.comments[k][0], k-1
		default:
			return false
		}
	}
	return from == i
}

// sqlString gives the end of the string whose quote is at i, or -1. An E string has backslash escapes, also in the
// parts that continue it on a later line.
func sqlString(src []byte, i int, escapes bool) int {
	for i++; i < len(src); i++ {
		switch {
		case escapes && src[i] == '\\':
			i++
		case src[i] != '\'':
		case i+1 < len(src) && src[i+1] == '\'':
			i++
		default:
			if escapes {
				rest := bytes.TrimLeft(src[i+1:], " \t\r\n\f")
				if len(rest) > 0 && rest[0] == '\'' && bytes.ContainsAny(src[i+1:len(src)-len(rest)], "\r\n") {
					i = len(src) - len(rest)
					continue
				}
			}
			return i + 1
		}
	}
	return -1
}

// sqlNumber gives the end of the number at i.
func sqlNumber(src []byte, i int) int {
	digits := func(i int, set string) int {
		for i < len(src) && (strings.IndexByte(set, src[i]|0x20) >= 0 || src[i] == '_') {
			i++
		}
		return i
	}
	const decimal = "0123456789"
	if src[i] == '0' && i+2 < len(src) {
		for prefix, set := range map[byte]string{'x': decimal + "abcdef", 'o': "01234567", 'b': "01"} {
			if src[i+1]|0x20 == prefix {
				if end := digits(i+2, set); end > i+2 {
					return end
				}
			}
		}
	}
	end := digits(i, decimal)
	if end < len(src) && src[end] == '.' && (end+1 >= len(src) || src[end+1] != '.') {
		end = digits(end+1, decimal)
	}
	if end+1 < len(src) && src[end]|0x20 == 'e' {
		exponent := end + 1
		if src[exponent] == '+' || src[exponent] == '-' {
			exponent++
		}
		if exponent < len(src) && src[exponent] >= '0' && src[exponent] <= '9' {
			return digits(exponent, decimal)
		}
	}
	return end
}
