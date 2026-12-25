package extractor

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The tree-sitter SQL grammar has no procedure rule, and names a return type
// as a second function. So routines are read from the statement heads by a
// small scanner that knows quotes, dollar quotes and comments.

type sqlToken struct {
	kind       byte // 'w' word, 'q' quoted name, 's' string, or the punctuation byte
	start, end int
	line       int
}

type sqlScan struct {
	toks      []sqlToken
	comments  [][2]int
	open      int // line of a quote or comment that never closes, 0 for none
	ambiguous int // line of a string a backslash-escape reading would end elsewhere
}

// scanSQL splits src into tokens. escapes reads a backslash in every quoted
// string as MySQL does; without it only E'...' does.
func scanSQL(src []byte, escapes bool) sqlScan {
	var s sqlScan
	delim, stmt, copyData, line := "", 0, false, 1
	at := func(i int, p string) bool { return bytes.HasPrefix(src[i:], []byte(p)) }
	eol := func(i int) int {
		if n := bytes.IndexByte(src[i:], '\n'); n >= 0 {
			return i + n
		}
		return len(src)
	}
	word := func(c byte) bool {
		return c == '_' || c == '$' || c >= utf8.RuneSelf || c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z'
	}
	emit := func(kind byte, start, end int) {
		s.toks = append(s.toks, sqlToken{kind, start, end, line})
	}
	for i := 0; i < len(src); {
		c, j := src[i], i+1
		lineStart := len(bytes.TrimSpace(src[bytes.LastIndexByte(src[:i], '\n')+1:i])) == 0
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
		case delim != "" && at(i, delim):
			j = i + len(delim)
			emit(';', i, j)
		case lineStart && len(src)-i > 10 && strings.EqualFold(string(src[i:i+10]), "delimiter "):
			j = eol(i)
			if delim = strings.TrimSpace(string(src[i+10 : j])); delim == ";" {
				delim = ""
			}
		case at(i, "--") || c == '\\' && lineStart || c == '#' && lineStart && (j == len(src) || strings.IndexByte(" \t\r\n#", src[j]) >= 0):
			j = eol(i)
			s.comments = append(s.comments, [2]int{i, j})
		case at(i, "/*"):
			depth := 1
			for j = i + 2; j < len(src) && depth > 0; j++ {
				if at(j, "*/") {
					depth, j = depth-1, j+1
				} else if at(j, "/*") {
					depth, j = depth+1, j+1
				}
			}
			if depth > 0 {
				s.open = line
			}
			s.comments = append(s.comments, [2]int{i, j})
		case c == '\'' || c == '"' || c == '`':
			esc := c != '`' && escapes
			if c == '\'' && i > 0 && src[i-1]|0x20 == 'e' && (i == 1 || !word(src[i-2])) {
				esc = true
			}
			closed, slashes := false, 0
			for ; j < len(src) && !closed; j++ {
				switch {
				case esc && src[j] == '\\':
					j++
				case src[j] == '\\':
					slashes++
					continue
				case src[j] == c && j+1 < len(src) && src[j+1] == c:
					j++
				case src[j] == c:
					closed = true
					if !esc && c != '`' && slashes%2 == 1 && s.ambiguous == 0 {
						s.ambiguous = line
					}
				}
				slashes = 0
			}
			j = min(j, len(src))
			if !closed {
				s.open = line
			}
			kind := byte('q')
			if c == '\'' {
				kind = 's'
			}
			emit(kind, i, j)
		case c == '$':
			for j < len(src) && src[j] != '$' && word(src[j]) {
				j++
			}
			if j < len(src) && src[j] == '$' && (j == i+1 || src[i+1] < '0' || src[i+1] > '9') {
				tag := src[i : j+1]
				if n := bytes.Index(src[j+1:], tag); n >= 0 {
					j += 1 + n + len(tag)
				} else {
					s.open, j = line, len(src)
				}
				emit('s', i, j)
			} else {
				emit('w', i, j)
			}
		case word(c):
			for j < len(src) && word(src[j]) && (delim == "" || !at(j, delim)) {
				j++
			}
			emit('w', i, j)
		default:
			emit(c, i, j)
		}
		// COPY ... FROM stdin is followed by data lines, ended by "\.".
		if n := len(s.toks); n > stmt && s.toks[n-1].start == i {
			t := s.toks[n-1]
			if t.kind == 'w' && strings.EqualFold(string(src[i:j]), "stdin") {
				copyData = strings.EqualFold(string(src[s.toks[stmt].start:s.toks[stmt].end]), "copy")
			}
			if t.kind == ';' {
				stmt = n
				if copyData {
					copyData = false
					if end := bytes.Index(src[j:], []byte("\n\\.")); end >= 0 {
						line += bytes.Count(src[i:j+end], []byte{'\n'})
						i, j = j+end, j+end
					}
				}
			}
		}
		line += bytes.Count(src[i:j], []byte{'\n'})
		i = j
	}
	return s
}

type sqlRoutine struct {
	name             string
	start, body, end int
	line             int
}

// sqlObjects are the words that end the search for FUNCTION after CREATE: the
// statement creates something else.
var sqlObjects = []string{"TABLE", "VIEW", "INDEX", "TRIGGER", "TYPE", "SCHEMA", "SEQUENCE", "EXTENSION", "DOMAIN", "ROLE", "USER", "LANGUAGE", "SERVER", "POLICY", "RULE", "DATABASE", "PACKAGE", "SYNONYM", "EVENT_TRIGGER"}

// routines reads every routine head. unread holds the lines of the heads that
// name a routine this scanner cannot read.
func (s sqlScan) routines(src []byte) (found []sqlRoutine, unread []int) {
	toks := s.toks
	word := func(i int) string {
		if i < 0 || i >= len(toks) || toks[i].kind != 'w' {
			return ""
		}
		return strings.ToUpper(string(src[toks[i].start:toks[i].end]))
	}
	is := func(i int, kind byte) bool { return i >= 0 && i < len(toks) && toks[i].kind == kind }
	// part is the token past one part of a name that starts at i, or i.
	part := func(i int) int {
		if is(i, 'q') || is(i, 'w') && !strings.ContainsRune("$0123456789", rune(src[toks[i].start])) {
			return i + 1
		}
		if is(i, '[') {
			for j := i + 1; j < len(toks) && toks[j].line == toks[i].line; j++ {
				if is(j, ']') {
					return j + 1
				}
			}
		}
		return i
	}
	for i := range toks {
		if word(i) != "CREATE" || is(i-1, ',') || slices.Contains([]string{"GRANT", "REVOKE", "DENY"}, word(i-1)) {
			continue
		}
		j, unknown := i+1, 0
		for ; unknown < 4; j++ {
			w := word(j)
			if w == "DEFINER" && is(j+1, '=') {
				j += 2
				if is(j+1, '@') {
					j += 2
				} else if is(j+1, '(') && is(j+2, ')') {
					j += 2
				}
			} else if w == "SQL" && word(j+1) == "SECURITY" {
				j += 2
			} else if w == "" || w == "FUNCTION" || w == "PROCEDURE" || w == "PROC" || slices.Contains(sqlObjects, w) {
				break
			} else if !slices.Contains([]string{"OR", "REPLACE", "ALTER", "TEMP", "TEMPORARY", "EDITIONABLE", "NONEDITIONABLE", "SECURE", "AGGREGATE"}, w) {
				unknown++
			}
		}
		if w := word(j); w != "FUNCTION" && w != "PROCEDURE" && w != "PROC" {
			continue
		}
		if unknown > 0 {
			unread = append(unread, toks[i].line)
			continue
		}
		j++
		if word(j) == "IF" && word(j+1) == "NOT" && word(j+2) == "EXISTS" {
			j += 3
		}
		first, last := j, j
		j = part(j)
		for j > last && is(j, '.') {
			last = j + 1
			j = part(last)
		}
		glued := j > first && j < len(toks) && toks[j].start == toks[j-1].end && !is(j, '(') && !is(j, ';')
		if j <= last || glued {
			unread = append(unread, toks[i].line)
			continue
		}
		r := sqlRoutine{name: string(src[toks[last].start:toks[j-1].end]), start: toks[i].start, line: toks[i].line}
		var open bool
		if r.body, r.end, open = sqlStatementEnd(src, toks, j, word); open {
			unread = append(unread, r.line)
		}
		found = append(found, r)
	}
	return found, unread
}

// sqlStatementEnd reads on from a routine's name: body is where its signature
// stops and end where its statement does, BEGIN ... END blocks included. A GO
// line ends it at any depth. open says a block never closed, so end is a guess.
func sqlStatementEnd(src []byte, toks []sqlToken, from int, word func(int) string) (body, end int, open bool) {
	parens, blocks, first := 0, 0, 0
	for i := from; i < len(toks); i++ {
		t, w := toks[i], word(i)
		switch {
		case t.kind == '(':
			parens++
		case t.kind == ')':
			parens--
		case parens > 0:
		case t.kind == ';':
			if first == 0 {
				first = t.start
			}
			if blocks <= 0 {
				return cmp.Or(body, t.start), t.start, false
			}
		case w == "AS" || w == "IS" || w == "BEGIN" || w == "RETURN":
			body = cmp.Or(body, t.start)
			// BEGIN TRAN starts a transaction, which no END closes.
			if w == "BEGIN" && !slices.Contains([]string{"TRAN", "TRANSACTION", "DISTRIBUTED"}, word(i+1)) {
				blocks++
			}
		case w == "CASE":
			blocks++
		case w == "END":
			switch word(i + 1) {
			case "IF", "LOOP", "WHILE", "REPEAT", "FOR":
				i++
			case "CASE":
				blocks--
				i++
			default:
				blocks--
			}
		case w == "GO" && t.line != toks[i-1].line, blocks <= 0 && (w == "CREATE" || w == "ALTER"):
			end = toks[i-1].end
			return cmp.Or(body, end), end, blocks > 0
		}
	}
	end = cmp.Or(first, len(bytes.TrimRight(src, " \t\r\n")))
	return cmp.Or(body, end), end, blocks > 0
}

// sqlRoutines replaces the grammar's reading of functions with one definition
// per routine head, and drops what the grammar read inside those statements
// (a return type, the columns of RETURNS TABLE). why names the lines of what
// could not be read, or is empty.
func sqlRoutines(src []byte, defs []*tsDef, lineOffset int) (out []*tsDef, why string) {
	scan := scanSQL(src, false)
	found, unread := scan.routines(src)
	if scan.open > 0 {
		unread = append(unread, scan.open)
	}
	if scan.ambiguous > 0 {
		other := scanSQL(src, true)
		again, _ := other.routines(src)
		if other.open > 0 || !slices.Equal(found, again) {
			unread = append(unread, scan.ambiguous)
		}
	}
	comments := make([]tsengine.Node, len(scan.comments))
	for i, c := range scan.comments {
		comments[i] = tsengine.Node{StartByte: uint32(c[0]), EndByte: uint32(c[1])}
	}
	inside := func(at int) bool {
		n, _ := slices.BinarySearchFunc(found, at+1, func(r sqlRoutine, b int) int { return r.start - b })
		return n > 0 && at < found[n-1].end
	}
	for _, d := range defs {
		switch {
		case inside(int(d.start)):
		case d.kind == core.KindSQLFunction:
			// The grammar saw a function where the scanner read no head.
			if !slices.Contains(unread, d.defLine) {
				unread = append(unread, d.defLine)
			}
		default:
			out = append(out, d)
		}
	}
	for _, r := range found {
		out = append(out, &tsDef{
			kind: core.KindSQLFunction, callable: true, name: r.name, qualName: r.name, parent: -1,
			start: uint32(r.start), end: uint32(r.end), bodyStart: uint32(r.body), hasBody: true,
			line: r.line, defLine: r.line, comments: comments,
		})
	}
	if len(unread) == 0 {
		return out, ""
	}
	slices.Sort(unread)
	unread = slices.Compact(unread)
	lines := make([]string, 0, 8)
	for _, n := range unread[:min(len(unread), 8)] {
		lines = append(lines, fmt.Sprint(n+lineOffset))
	}
	why = "SQL routines not read at line " + strings.Join(lines, ", ")
	if more := len(unread) - len(lines); more > 0 {
		why += fmt.Sprintf(" and %d more", more)
	}
	return out, why
}
