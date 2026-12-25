package view

import (
	"bytes"

	"golang.org/x/net/html"
)

type markupAttr struct{ Name, Value string }

// markupElement is one start tag of a page.
type markupElement struct {
	Tag string
	// Attrs has lower-case names and decoded values, the first of each name.
	Attrs []markupAttr
	Line  int
	// Body is the content of a style or script element.
	Body []byte
	// BodyLine is the line Body starts on.
	BodyLine int
	// InTemplate reports an element of a template's own document.
	InTemplate bool
}

func (e markupElement) attr(name string) (string, bool) {
	for _, a := range e.Attrs {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// readMarkup lists the elements of src in document order. It reads tokens and
// builds no tree.
func readMarkup(src []byte) []markupElement {
	z := html.NewTokenizer(bytes.NewReader(src))
	var out []markupElement
	line, templates, foreign, body := 1, 0, 0, -1
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			return out
		}
		// Count first: reading the tag rewrites the raw bytes.
		at := line
		line += bytes.Count(z.Raw(), []byte{'\n'})
		switch kind {
		case html.TextToken:
			if body >= 0 {
				if out[body].Body == nil {
					out[body].BodyLine = at
				}
				out[body].Body = append(out[body].Body, z.Text()...)
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name, more := z.TagName()
			e := markupElement{Tag: string(name), Line: at, InTemplate: templates > 0}
			for more {
				var key, value []byte
				key, value, more = z.TagAttr()
				if _, seen := e.attr(string(key)); !seen {
					e.Attrs = append(e.Attrs, markupAttr{string(key), string(value)})
				}
			}
			out = append(out, e)
			body = -1
			// noscript holds elements where no script runs, and SVG and MathML
			// have no raw text.
			if e.Tag == "noscript" || foreign > 0 {
				z.NextIsNotRawText()
			}
			// Foreign text is read as tokens, and a CDATA section is text.
			if e.Tag == "script" || e.Tag == "style" {
				body = len(out) - 1
			}
			switch {
			case e.Tag == "template":
				templates++
			case (e.Tag == "svg" || e.Tag == "math") && kind == html.StartTagToken:
				foreign++
			}
			z.AllowCDATA(foreign > 0)
			continue
		case html.EndTagToken:
			name, _ := z.TagName()
			switch string(name) {
			case "template":
				templates = max(templates-1, 0)
			case "svg", "math":
				foreign = max(foreign-1, 0)
			}
			z.AllowCDATA(foreign > 0)
		}
		body = -1
	}
}
