package extractor

import (
	"bytes"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// tsextract_css_repair.go: the css pre-parse step (LP2-206). Browsers and
// PostCSS read a stray `;`, a range media query and a named `@container`, and
// the pinned grammar does not. A Go template also writes actions into a
// stylesheet. Each is overwritten for the parse only: offsets and lines stay,
// and names are cut from the file as written. A `;` after `}` is no stray one,
// it breaks the next rule.

// cssRepairTexts returns the file with those spellings overwritten, or nothing
// when it holds none.
func cssRepairTexts(src []byte) [][]byte {
	if out := cssRepair(src); !bytes.Equal(out, src) {
		return [][]byte{out}
	}
	return nil
}

// cssPreprocessed is the lenient tsPreprocessed holding one tree at a time: two
// trees of a large stylesheet pass the grammar module's memory limit. A rewrite
// with no fewer errors is dropped and src is parsed again. The tree is nil on
// an error.
func cssPreprocessed(p *tsengine.Parser, tree *tsengine.Tree, src []byte, pre func([]byte) [][]byte) (*tsengine.Tree, []byte, error) {
	raw, err := tsErrorCount(p, tree)
	if err != nil || raw == 0 {
		return tree, src, err
	}
	texts := pre(src)
	if len(texts) == 0 {
		return tree, src, nil
	}
	tree.Close()
	next, err := p.Parse(texts[0])
	if err != nil {
		return nil, src, err
	}
	n, err := tsErrorCount(p, next)
	if err == nil && n < raw {
		return next, texts[0], nil
	}
	next.Close()
	if err != nil {
		return nil, src, err
	}
	if tree, err = p.Parse(src); err != nil {
		return nil, src, err
	}
	return tree, src, nil
}

func cssRepair(src []byte) []byte {
	out := append([]byte(nil), src...)
	cssBlankActions(out)
	var prev byte // the last byte outside space and comments
	for i := 0; i < len(out); {
		switch c := out[i]; {
		case c == '/' && i+1 < len(out) && out[i+1] == '*':
			i = tailwindSkipComment(out, i)
			continue
		case c == '"' || c == '\'':
			i = tailwindSkipString(out, i)
			prev = c
			continue
		case c == ';' && (prev == '{' || prev == ';'):
			out[i] = ' '
		case (c == '.' || c >= '0' && c <= '9') && (prev == '{' || prev == '}' || prev == ','):
			i = cssWholePercent(out, i)
			prev = out[i-1]
			continue
		case c == '@':
			j := i + 1
			for j < len(out) && tailwindIdent(out[j]) {
				j++
			}
			cssPlainPrelude(out, string(out[i+1:j]), j)
			prev = c
			i = j
			continue
		case !tailwindSpace(c):
			prev = c
		}
		i++
	}
	return out
}

// cssWholePercent makes the decimal percentage at i, where it is a keyframe
// selector, a whole one: its point becomes a digit. It returns where the
// digits and the point end.
func cssWholePercent(out []byte, i int) int {
	point, j := -1, i
	for ; j < len(out) && (out[j] >= '0' && out[j] <= '9' || out[j] == '.' && point < 0); j++ {
		if out[j] == '.' {
			point = j
		}
	}
	if point < 0 || j >= len(out) || out[j] != '%' {
		return max(j, i+1)
	}
	k := j + 1
	for k < len(out) && tailwindSpace(out[k]) {
		k++
	}
	if k < len(out) && (out[k] == '{' || out[k] == ',') {
		out[point] = '0'
	}
	return j
}

// cssTemplatedName is the reason a CSS read is incomplete when a template
// action is part of a name.
const cssTemplatedName = "css-templated-name"

// cssDropTemplated drops each definition and call whose name a template action
// is part of: the name as written holds template text, or what is left of it
// names nothing. A definition's name is also dropped with an action beside it
// on its line, which is part of the same prelude. read says the tree is of the
// repaired text. why is empty when nothing was dropped.
func cssDropTemplated(written []byte, read bool, defs []*tsDef, calls []tsCallSite) ([]*tsDef, []tsCallSite, string) {
	spans := cssBlankActions(append([]byte(nil), written...))
	if !read && len(spans) == 0 {
		return defs, calls, ""
	}
	why := ""
	templated := func(from int, name string, gap string) bool {
		to := from + len(name)
		hit := strings.Contains(name, "{{")
		for _, a := range spans {
			switch {
			case a[1] <= from:
				hit = hit || strings.Trim(string(written[a[1]:from]), gap) == ""
			case a[0] >= to:
				hit = hit || strings.Trim(string(written[to:a[0]]), gap) == ""
			default:
				hit = true
			}
		}
		if hit {
			why = cssTemplatedName
		}
		return hit
	}
	defs = slices.DeleteFunc(defs, func(d *tsDef) bool { return templated(int(d.nameStart), d.name, " \t") })
	calls = slices.DeleteFunc(calls, func(c tsCallSite) bool { return templated(int(c.position.offset), c.text, "") })
	return defs, calls, why
}

// cssBlankActions overwrites each `{{ ... }}` outside a CSS comment or string
// with spaces, or with `x` where it is the whole start of a value. It returns
// the start and end of each.
func cssBlankActions(out []byte) (spans [][2]int) {
	var prev byte
	for i := 0; i < len(out); {
		switch c := out[i]; {
		case c == '/' && i+1 < len(out) && out[i+1] == '*':
			i = tailwindSkipComment(out, i)
			continue
		case c == '"' || c == '\'':
			i = tailwindSkipString(out, i)
			prev = c
			continue
		case c == '{' && i+1 < len(out) && out[i+1] == '{':
			if end := cssActionEnd(out, i); end > 0 {
				fill := byte(' ')
				if prev == ':' && cssEndsValue(out, end) {
					fill = 'x'
				}
				spans = append(spans, [2]int{i, end})
				for ; i < end; i++ {
					if out[i] != '\n' {
						out[i] = fill
					}
				}
				continue
			}
			prev = c
			i += 2
			continue
		case !tailwindSpace(c):
			prev = c
		}
		i++
	}
	return spans
}

// cssActionEnd returns the offset just past the template action opening at i,
// or 0 when it is no action: a `{`, `}`, `;` or a `:` other than `:=` outside
// its strings and comments reads as CSS written with a doubled brace.
func cssActionEnd(src []byte, i int) int {
	for j := i + 2; j < len(src); j++ {
		switch src[j] {
		case '"', '\'', '`':
			q := src[j]
			for j++; j < len(src) && src[j] != q; j++ {
				if src[j] == '\\' && q != '`' {
					j++
				}
			}
		case '/':
			if j+1 < len(src) && src[j+1] == '*' {
				j = tailwindSkipComment(src, j) - 1
			}
		case '{', ';':
			return 0
		case ':':
			if j+1 >= len(src) || src[j+1] != '=' {
				return 0
			}
		case '}':
			if j+1 < len(src) && src[j+1] == '}' {
				return j + 2
			}
			return 0
		}
	}
	return 0
}

// cssEndsValue reports whether the next byte after space from i ends a
// declaration.
func cssEndsValue(src []byte, i int) bool {
	for i < len(src) && tailwindSpace(src[i]) {
		i++
	}
	return i >= len(src) || src[i] == ';' || src[i] == '}' || src[i] == '!'
}

// cssPlainPrelude overwrites with one plain word the prelude, starting at j, of
// an @media that compares with `<` or `>` and of an @container that names its
// container. A prelude with unbalanced parentheses stays.
func cssPlainPrelude(out []byte, name string, j int) {
	if name != "media" && name != "container" {
		return
	}
	depth, compares, end := 0, false, j
scan:
	for end < len(out) {
		switch c := out[end]; {
		case c == '{' || c == ';' || c == '}':
			break scan
		case c == '/' && end+1 < len(out) && out[end+1] == '*':
			end = tailwindSkipComment(out, end)
			continue
		case c == '"' || c == '\'':
			end = tailwindSkipString(out, end)
			continue
		case c == '(':
			depth++
		case c == ')':
			if depth--; depth < 0 {
				return
			}
		case c == '<' || c == '>':
			compares = true
		}
		end++
	}
	if depth != 0 || end >= len(out) || out[end] != '{' {
		return
	}
	first := j
	for first < end && tailwindSpace(out[first]) {
		first++
	}
	if name == "media" && !compares || name == "container" && !cssNamesContainer(out[first:end]) {
		return
	}
	at := max(first, j+1) // the word never joins the at-keyword
	if at >= end {
		return
	}
	for k := j; k < end; k++ {
		if out[k] != '\n' {
			out[k] = ' '
		}
	}
	out[at] = 'x'
}

// cssNamesContainer reports whether a @container prelude starts with a name
// followed by a condition.
func cssNamesContainer(p []byte) bool {
	n := 0
	for n < len(p) && tailwindIdent(p[n]) {
		n++
	}
	if n == 0 || n == len(p) || !tailwindSpace(p[n]) {
		return false
	}
	return string(p[:n]) != "not" && bytes.IndexByte(p[n:], '(') >= 0
}
