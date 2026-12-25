package extractor

import (
	"bytes"
	"slices"
)

// tsrepair_modern.go: the TypeScript the pinned grammar does not read (LP2-241):
// `in` and `out` on a type parameter, `export type *`, `using` as a name, the
// type arguments and `[]` of an import type, type arguments with an object type
// before a template tag, and `abstract override`. A copy of the same length is
// parsed: offsets and lines stay, and names are cut from the file as written.

// tsRepairToken is one token outside comments. A string or a regular expression
// is "0" and the text of a template is "`".
type tsRepairToken struct {
	text       string
	start, end int
	line       int
}

// TSRepair is the repair of one TypeScript file.
type TSRepair struct {
	// Text is the copy to parse, of the length of the file.
	Text []byte
	// Blanked are the start and end of each part overwritten with spaces.
	Blanked [][2]int
}

// RepairTypeScript returns the copy of src to parse when src does not parse as
// written. ok is false when src holds none of the repaired forms.
func RepairTypeScript(src []byte) (TSRepair, bool) {
	toks := tsRepairTokens(src)
	out := TSRepair{Text: bytes.Clone(src)}
	at := func(i int) string {
		if i < 0 || i >= len(toks) {
			return ""
		}
		return toks[i].text
	}
	isWord := func(i int) bool { t := at(i); return t != "" && t != "0" && tsWordByte(t[0]) }
	// blank overwrites the tokens from i to j.
	blank := func(i, j int) {
		from, to := toks[i].start, toks[j].end
		for k := from; k < to; k++ {
			if out.Text[k] != '\n' && out.Text[k] != '\r' {
				out.Text[k] = ' '
			}
		}
		out.Blanked = append(out.Blanked, [2]int{from, to})
	}
	// closing returns the ">" that ends the "<" at i, or -1.
	closing := func(i int) int {
		depth := 0
		for j := i; j < len(toks); j++ {
			switch at(j) {
			case "<":
				depth++
			case ">":
				if depth--; depth == 0 {
					return j
				}
			}
		}
		return -1
	}
	// variance blanks the modifiers of the type parameters opening at i.
	variance := func(i int) {
		depth, first := 0, true
		for j := i; j < len(toks); j++ {
			if first && depth == 1 {
				for k := j; (at(k) == "in" || at(k) == "out" || at(k) == "const") && isWord(k+1); k++ {
					if at(k) != "const" {
						blank(k, k)
					}
				}
			}
			first = false
			switch at(j) {
			case "<", "(", "{", "[":
				depth++
				first = at(j) == "<" && depth == 1
			case ">", ")", "}", "]":
				if depth--; depth == 0 {
					return
				}
			case ",":
				first = depth == 1
			case ";":
				if depth == 1 {
					return
				}
			}
		}
	}
	renamed := false
	for i := range toks {
		switch at(i) {
		case "interface", "class", "type":
			switch {
			case at(i+1) == "<":
				variance(i + 1)
			case isWord(i+1) && at(i+2) == "<":
				variance(i + 2)
			}
		case "export":
			if at(i+1) == "type" && at(i+2) == "*" {
				blank(i+1, i+1)
			}
		case "using":
			// A declaration names its binding on the same line.
			if !isWord(i+1) || toks[i+1].line != toks[i].line {
				out.Text[toks[i].end-1] = 'z'
				renamed = true
			}
		case "abstract":
			if at(i+1) == "override" && isWord(i+2) {
				blank(i+1, i+1)
			}
		case "import":
			if at(i+1) != "(" || at(i+2) != "0" || at(i+3) != ")" {
				continue
			}
			j := i + 4
			for at(j) == "." && isWord(j+1) {
				j += 2
			}
			if j == i+4 {
				continue
			}
			array := false
			if at(j) == "<" {
				if end := closing(j); end > 0 && !isWord(end+1) && at(end+1) != "(" {
					blank(j, end)
					j = end + 1
				}
			}
			for at(j) == "[" && at(j+1) == "]" {
				blank(j, j+1)
				j, array = j+2, true
			}
			if array && at(i-1) == "readonly" {
				blank(i-1, i-1)
			}
		case "<":
			if !isWord(i-1) && at(i-1) != ")" {
				continue
			}
			end := closing(i)
			if end < 0 || at(end+1) != "`" {
				continue
			}
			if slices.ContainsFunc(toks[i:end], func(t tsRepairToken) bool { return t.text == "{" }) {
				blank(i, end)
			}
		}
	}
	return out, renamed || len(out.Blanked) > 0
}

// tsRepairTokens splits src into words and single bytes, "=>" being one.
func tsRepairTokens(src []byte) []tsRepairToken {
	var (
		toks   []tsRepairToken
		braces []bool // true for a template hole
		line   int
	)
	last := func() string {
		if len(toks) == 0 {
			return ""
		}
		return toks[len(toks)-1].text
	}
	token := func(t string, start, end int) { toks = append(toks, tsRepairToken{t, start, end, line}) }
	// template scans template text from i and returns the last byte it took.
	template := func(i int) int {
		for ; i < len(src); i++ {
			switch {
			case src[i] == '\\':
				i++
			case src[i] == '\n':
				line++
			case src[i] == '`':
				return i
			case src[i] == '$' && i+1 < len(src) && src[i+1] == '{':
				braces = append(braces, true)
				return i + 1
			}
		}
		return i
	}
	for i := 0; i < len(src); i++ {
		c := src[i]
		var next byte
		if i+1 < len(src) {
			next = src[i+1]
		}
		switch {
		case c == '\n':
			line++
		case c == ' ' || c == '\t' || c == '\r':
		case c == '/' && next == '/':
			for i+1 < len(src) && src[i+1] != '\n' {
				i++
			}
		case c == '/' && next == '*':
			stop := len(src)
			if end := bytes.Index(src[i+2:], []byte("*/")); end >= 0 {
				stop = i + 2 + end + 2
			}
			line += bytes.Count(src[i:stop], []byte("\n"))
			i = stop - 1
		case c == '\'' || c == '"':
			start := i
			for i+1 < len(src) && src[i+1] != '\n' {
				i++
				if src[i] == '\\' {
					i++
				} else if src[i] == c {
					break
				}
			}
			token("0", start, min(i+1, len(src)))
		case c == '`':
			token("`", i, i+1)
			i = template(i + 1)
		case c == '/' && tsRegexFollows(last()):
			start, class := i, false
			for i+1 < len(src) && src[i+1] != '\n' {
				i++
				if src[i] == '\\' {
					i++
				} else if src[i] == '[' || src[i] == ']' {
					class = src[i] == '['
				} else if src[i] == '/' && !class {
					break
				}
			}
			token("0", start, min(i+1, len(src)))
		case tsWordByte(c):
			j := i
			for j+1 < len(src) && tsWordByte(src[j+1]) {
				j++
			}
			token(string(src[i:j+1]), i, j+1)
			i = j
		case c == '=' && next == '>':
			token("=>", i, i+2)
			i++
		case c == '{':
			braces = append(braces, false)
			token("{", i, i+1)
		case c == '}':
			hole := false
			if n := len(braces); n > 0 {
				hole, braces = braces[n-1], braces[:n-1]
			}
			if hole {
				i = template(i + 1)
			} else {
				token("}", i, i+1)
			}
		default:
			token(string(c), i, i+1)
		}
	}
	return toks
}

// tsRepairTexts is the pre-parse step of TypeScript and TSX: the two repairs
// in one copy, or nothing when the file holds neither.
func tsRepairTexts(src []byte) [][]byte {
	repair, ok := RepairTypeScript(src)
	if !ok {
		return tsSeparateCallSignatures(src)
	}
	if texts := tsSeparateCallSignatures(repair.Text); len(texts) > 0 {
		return texts
	}
	return [][]byte{repair.Text}
}
