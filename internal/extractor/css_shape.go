package extractor

import (
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// cssSyntaxErrors is the reason a CSS read is incomplete when the parse left
// an error or a missing node: a rule inside it may be unread or half read.
const cssSyntaxErrors = "css-syntax-errors"

// shapeCSSRead shapes the definitions of a CSS tree and returns why the read
// is incomplete, "" when it is not, and where the parse errors are. An error
// whose place is unknown is put at the start of the file.
func shapeCSSRead(p *tsengine.Parser, tree *tsengine.Tree, defs []*tsDef) (string, []tsengine.Node) {
	shapeCSSDefs(defs)
	n, err := tsErrorCount(p, tree)
	if err == nil && n == 0 {
		return "", nil
	}
	var errs []tsengine.Node
	if q, ok := p.Cached("errors").(*tsengine.Query); ok && err == nil {
		matches, err := q.Run(tree)
		if err == nil {
			for _, m := range matches {
				for _, c := range m.Captures {
					errs = append(errs, c.Node)
				}
			}
		}
	}
	if len(errs) == 0 {
		errs = []tsengine.Node{{}}
	}
	return cssSyntaxErrors, errs
}

// shapeCSSDefs gives every selector of a list its rule's first line, as the
// range is the rule's, and takes comment text out of names.
func shapeCSSDefs(defs []*tsDef) {
	for _, d := range defs {
		d.line = d.defLine
		if strings.Contains(d.name, "/*") {
			d.name = cssWithoutComments(d.name)
		}
	}
}

// cssWithoutComments replaces each comment outside a quoted string with a
// space and trims the ends. An unclosed comment runs to the end.
func cssWithoutComments(s string) string {
	var b strings.Builder
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\' && i+1 < len(s):
			b.WriteByte(c)
			i++
			c = s[i]
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return strings.TrimSpace(b.String())
			}
			i += end + 3
			b.WriteByte(' ')
			continue
		}
		b.WriteByte(c)
	}
	return strings.TrimSpace(b.String())
}
