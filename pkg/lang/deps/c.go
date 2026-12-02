package deps

import (
	"bytes"
	"context"
	"io/fs"
	"path"
	"sort"
	"strings"
)

// The C reader is the LX-16 exact core: it states an edge only for a quoted
// include that names a tracked regular file beside the including file, and
// discloses every other include as an unknown. That edge rests on the
// compiler convention of searching the including file's directory first for a
// quoted include (ISO C leaves the search to the implementation; ruling D1).
// Scope is C17 lexical rules: trigraphs are not replaced, so a file with one
// is unsupported. The reader never infers the c dialect from a path; the
// caller names it, because .h and .c are shared with other languages. A caller
// that names this dialect for a C++ file gets C rules, and `#pragma
// include_alias` is outside the convention the edges rest on.

var cRawPrefixes = map[string]bool{"R": true, "LR": true, "uR": true, "UR": true, "u8R": true}

var cStringPrefixes = map[string]bool{"L": true, "u": true, "U": true, "u8": true}

// cLexStop ends a read: the file's text cannot be lexed exactly.
type cLexStop struct {
	code UnknownCode
	line int
}

type cLexer struct {
	src     []byte // spliced text
	splices []int  // offsets in src where a backslash-newline was removed
	pos     int

	lineOff, lineNo int // memo for monotonic line lookups within one read
}

// cSplice performs translation phase 2 and rejects inputs whose splicing is
// implementation-defined: a backslash followed by white space and a new-line,
// and a carriage return that does not end a CRLF pair. It also rejects any NUL
// byte: compilers drop it as white space, so it can hide a directive.
func cSplice(raw []byte) ([]byte, []int, *cLexStop) {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	out := make([]byte, 0, len(raw))
	var splices []int
	line := 1
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c == 0:
			return nil, nil, &cLexStop{UnknownUnsupportedConstruct, line}
		case c == '\r':
			if i+1 >= len(raw) || raw[i+1] != '\n' {
				return nil, nil, &cLexStop{UnknownUnsupportedConstruct, line}
			}
			continue
		case c == '\\':
			j := i + 1
			for j < len(raw) && (raw[j] == ' ' || raw[j] == '\t' || raw[j] == '\f' || raw[j] == '\v') {
				j++
			}
			if j < len(raw) && raw[j] == '\r' && j+1 < len(raw) && raw[j+1] == '\n' {
				j++
			}
			if j < len(raw) && raw[j] == '\n' {
				if j != i+1 && !(j == i+2 && raw[i+1] == '\r') {
					return nil, nil, &cLexStop{UnknownUnsupportedConstruct, line}
				}
				splices = append(splices, len(out))
				line++
				i = j
				continue
			}
		case c == '\n':
			line++
		case c == '?' && i+2 < len(raw) && raw[i+1] == '?' && strings.IndexByte("=/'()!<>-", raw[i+2]) >= 0:
			return nil, nil, &cLexStop{UnknownUnsupportedConstruct, line}
		}
		out = append(out, c)
	}
	return out, splices, nil
}

// line returns the one-based physical line of a spliced offset.
func (l *cLexer) line(off int) int {
	if off < l.lineOff || l.lineNo == 0 {
		l.lineOff, l.lineNo = 0, 1
	}
	l.lineNo += bytes.Count(l.src[l.lineOff:off], []byte{'\n'})
	l.lineOff = off
	return l.lineNo + sort.SearchInts(l.splices, off+1)
}

func (l *cLexer) peek(k int) byte {
	if l.pos+k < len(l.src) {
		return l.src[l.pos+k]
	}
	return 0
}

func cSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\f' || c == '\v' }

func cIdentStart(c byte) bool {
	return c == '_' || c == '$' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}

func cIdentPart(c byte) bool { return cIdentStart(c) || (c >= '0' && c <= '9') }

// skipBlank skips white space and comments on the current line. It reports
// whether a block comment crossed a new-line.
func (l *cLexer) skipBlank() (crossed bool, stop *cLexStop) {
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case cSpace(c):
			l.pos++
		case c == '/' && l.peek(1) == '*':
			end := bytes.Index(l.src[l.pos+2:], []byte("*/"))
			if end < 0 {
				return crossed, &cLexStop{UnknownParseError, l.line(l.pos)}
			}
			if bytes.IndexByte(l.src[l.pos:l.pos+2+end], '\n') >= 0 {
				crossed = true
			}
			l.pos += end + 4
		case c == '/' && l.peek(1) == '/':
			for l.pos < len(l.src) && l.src[l.pos] != '\n' {
				l.pos++
			}
		default:
			return crossed, nil
		}
	}
	return crossed, nil
}

// token lexes one preprocessing token that is not white space or a comment
// and returns its identifier text, if any. It flags __has_include and stops on
// raw strings, digit separators and unterminated literals.
func (l *cLexer) token() (ident string, hasInclude bool, stop *cLexStop) {
	start := l.pos
	c := l.src[l.pos]
	switch {
	case cIdentStart(c):
		for l.pos < len(l.src) && cIdentPart(l.src[l.pos]) {
			l.pos++
		}
		word := string(l.src[start:l.pos])
		if q := l.peek(0); q == '"' || q == '\'' {
			if q == '"' && cRawPrefixes[word] {
				return "", false, &cLexStop{UnknownUnsupportedConstruct, l.line(start)}
			}
			if cStringPrefixes[word] {
				return "", false, l.literal(q)
			}
		}
		return word, word == "__has_include" || word == "__has_include_next", nil
	case c >= '0' && c <= '9', c == '.' && l.peek(1) >= '0' && l.peek(1) <= '9':
		l.pos++
		for l.pos < len(l.src) {
			d := l.src[l.pos]
			switch {
			case (d == 'e' || d == 'E' || d == 'p' || d == 'P') && (l.peek(1) == '+' || l.peek(1) == '-'):
				l.pos += 2
			case cIdentPart(d) || d == '.':
				l.pos++
			case d == '\'':
				// C23 and C++14 digit separators are not C17 tokens.
				return "", false, &cLexStop{UnknownUnsupportedConstruct, l.line(start)}
			default:
				return "", false, nil
			}
		}
		return "", false, nil
	case c == '"' || c == '\'':
		return "", false, l.literal(c)
	}
	l.pos++
	return "", false, nil
}

// literal lexes a string or character literal starting at the quote.
func (l *cLexer) literal(q byte) *cLexStop {
	start := l.pos
	for l.pos++; l.pos < len(l.src); l.pos++ {
		switch l.src[l.pos] {
		case '\\':
			if l.peek(1) == '\n' {
				return &cLexStop{UnknownParseError, l.line(start)}
			}
			l.pos++
		case '\n':
			return &cLexStop{UnknownParseError, l.line(start)}
		case q:
			l.pos++
			return nil
		}
	}
	return &cLexStop{UnknownParseError, l.line(start)}
}

// restOfLine lexes the remaining tokens of a logical line and reports whether
// any token other than white space and comments was present.
func (l *cLexer) restOfLine() (tokens bool, crossed bool, hasInclude bool, stop *cLexStop) {
	for {
		c, s := l.skipBlank()
		crossed = crossed || c
		if s != nil {
			return tokens, crossed, hasInclude, s
		}
		if l.pos >= len(l.src) || l.src[l.pos] == '\n' {
			return tokens, crossed, hasInclude, nil
		}
		if crossed && (l.src[l.pos] == '#' || (l.src[l.pos] == '%' && l.peek(1) == ':')) {
			// Whether '#' after a comment that spans a new-line starts a
			// directive is not settled by the standard text.
			return tokens, crossed, hasInclude, &cLexStop{UnknownUnsupportedConstruct, l.line(l.pos)}
		}
		tokens = true
		_, has, s := l.token()
		hasInclude = hasInclude || has
		if s != nil {
			return tokens, crossed, hasInclude, s
		}
	}
}

type cInclude struct {
	line int
	raw  string
	form byte // '"' quoted, '<' angle, 'm' macro, 0 unsupported
}

type cScan struct {
	includes   []cInclude
	unknowns   []Unknown
	hasInclude int // line of the first __has_include, or zero
}

// scanC lexes src by translation phases 1 to 3 and collects include
// directives outside conditional groups.
func scanC(raw []byte) (cScan, *cLexStop) {
	var out cScan
	src, splices, stop := cSplice(raw)
	if stop != nil {
		return out, stop
	}
	l := &cLexer{src: src, splices: splices}
	var groups []int
	for l.pos < len(l.src) {
		lineStart := l.pos
		crossed, s := l.skipBlank()
		if s != nil {
			return out, s
		}
		if l.pos < len(l.src) && l.src[l.pos] >= 0x80 {
			// Some compilers lex a non-ASCII code point such as U+00A0 as
			// white space, so a '#' after it may start a directive.
			return out, &cLexStop{UnknownUnsupportedConstruct, l.line(l.pos)}
		}
		directive := false
		if l.pos < len(l.src) && (l.src[l.pos] == '#' || (l.src[l.pos] == '%' && l.peek(1) == ':')) {
			if crossed && lineStart != l.pos {
				// A comment spanning a new-line before '#': whether this is a
				// directive is not settled by the standard text.
				return out, &cLexStop{UnknownUnsupportedConstruct, l.line(l.pos)}
			}
			directive = true
		}
		if directive {
			hash := l.pos
			if l.src[l.pos] == '#' {
				l.pos++
			} else {
				l.pos += 2
			}
			if _, s := l.skipBlank(); s != nil {
				return out, s
			}
			name := ""
			if l.pos < len(l.src) && cIdentStart(l.src[l.pos]) {
				name, _, _ = l.token()
			}
			line := l.line(hash)
			switch name {
			case "if", "ifdef", "ifndef":
				groups = append(groups, line)
			case "endif":
				if len(groups) == 0 {
					return out, &cLexStop{UnknownParseError, line}
				}
				groups = groups[:len(groups)-1]
			case "include_next", "import", "embed":
				out.unknowns = append(out.unknowns, Unknown{Code: UnknownUnsupportedConstruct, Raw: name, Line: line})
			case "include":
				inc, s := l.includeOperand(line)
				if s != nil {
					return out, s
				}
				if len(groups) > 0 {
					inc.form = 0
				}
				out.includes = append(out.includes, inc)
				continue
			}
		}
		_, _, has, s := l.restOfLine()
		if s != nil {
			return out, s
		}
		if has && out.hasInclude == 0 {
			out.hasInclude = l.line(lineStart)
		}
		if l.pos < len(l.src) {
			l.pos++ // new-line
		}
	}
	if len(groups) > 0 {
		return out, &cLexStop{UnknownParseError, groups[len(groups)-1]}
	}
	return out, nil
}

// includeOperand reads an include directive's operand and the rest of its
// logical line, leaving the lexer past the new-line.
func (l *cLexer) includeOperand(line int) (cInclude, *cLexStop) {
	inc := cInclude{line: line}
	if _, s := l.skipBlank(); s != nil {
		return inc, s
	}
	if l.pos < len(l.src) {
		switch c := l.src[l.pos]; {
		case c == '"' || c == '<':
			closer := byte('"')
			if c == '<' {
				closer = '>'
			}
			end := bytes.IndexByte(l.src[l.pos+1:], closer)
			nl := bytes.IndexByte(l.src[l.pos+1:], '\n')
			if end < 0 || (nl >= 0 && nl < end) {
				if c == '"' {
					return inc, &cLexStop{UnknownParseError, line}
				}
				inc.form = 0
				break
			}
			inc.raw = string(l.src[l.pos+1 : l.pos+1+end])
			inc.form = c
			l.pos += end + 2
		case cIdentStart(c):
			inc.form = 'm'
		}
	}
	tokens, _, _, s := l.restOfLine()
	if s != nil {
		return inc, s
	}
	if tokens && inc.form != 'm' {
		inc.form, inc.raw = 0, ""
	}
	if inc.form == 'm' {
		inc.raw = "***"
	}
	if l.pos < len(l.src) {
		l.pos++
	}
	return inc, nil
}

func readCDependencies(ctx context.Context, repo repositoryFS, src []byte, out *result) {
	scan, stop := scanC(src)
	if stop != nil {
		out.addUnknown(Unknown{Code: stop.code, Line: stop.line})
		return
	}
	if scan.hasInclude != 0 {
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: scan.hasInclude})
	}
	for _, u := range scan.unknowns {
		out.addUnknown(u)
	}
	dir := path.Dir(out.Path)
	for _, inc := range scan.includes {
		if ctx.Err() != nil {
			return
		}
		switch inc.form {
		case 'm':
			out.addUnknown(Unknown{Code: UnknownComputedPath, Raw: inc.raw, Line: inc.line})
		case '<':
			out.addUnknown(Unknown{Code: UnknownMissingConfig, Raw: inc.raw, Line: inc.line,
				DecidableBy: []DecidableBy{DecideConfigFile}})
		case '"':
			if target, ok := cBesideTarget(repo, dir, inc.raw); ok {
				out.addEdge(Edge{Kind: KindInclude, Raw: inc.raw, To: target, Resolution: ResolvedFile,
					Line: inc.line, Provenance: ProvenanceBuiltin})
				continue
			}
			out.addUnknown(Unknown{Code: UnknownMissingConfig, Raw: inc.raw, Line: inc.line,
				DecidableBy: []DecidableBy{DecideConfigFile}})
		default:
			out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: inc.line})
		}
	}
}

// cBesideTarget admits a quoted header name only from a closed set: a valid
// relative slash path (no "." or ".." element, no leading slash, no empty
// element, a conservative character set) whose every directory is a real
// directory and whose target is a regular file, each element matching a
// directory entry byte for byte. A symlink anywhere fails.
func cBesideTarget(repo repositoryFS, dir, name string) (string, bool) {
	if !validPath(name) {
		return "", false
	}
	target := name
	if dir != "." {
		target = dir + "/" + name
	}
	if !validPath(target) {
		return "", false
	}
	info, err := repo.Stat(target)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	parent := "."
	for _, part := range strings.Split(target, "/") {
		entries, err := fs.ReadDir(repo.view, parent)
		if err != nil {
			return "", false
		}
		found := false
		for _, e := range entries {
			if e.Name() == part {
				found = e.Type()&fs.ModeSymlink == 0
				break
			}
		}
		if !found {
			return "", false
		}
		parent = path.Join(parent, part)
	}
	return target, true
}
