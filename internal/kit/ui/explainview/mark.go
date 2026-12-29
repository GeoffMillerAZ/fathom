// Copied from app-kit. Return a fix with: slipstock back app-kit

package explainview

import (
	"html"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/markup"
	"github.com/geoffmilleraz/fathom/internal/kit/terms"
)

// proses are the elements whose sentences are searched for terms.
var proses = []string{"p", "li", "dd", "td", "figcaption"}

// others are the elements inside them in which nothing is marked: what somebody presses, what is a name,
// and what is not a sentence of this page.
var others = []string{"a", "button", "summary", "label", "select", "h1", "h2", "h3", "h4", "h5", "h6", "code", "pre", "kbd", "samp", "blockquote", "q", "svg", "time", "nav"}

// raws hold text that is no HTML up to their end.
var raws = []string{"script", "style", "textarea", "title"}

// voids have no end.
var voids = []string{"area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr"}

// Mark finds the terms of a project in the sentences of a page, and makes each one a link to the page
// that explains it, where it first stands in a section. After the page it adds a card with those that it
// found, from which the script shows them beside the word. The rest of the page stays as it is.
//
// Headings, links, buttons, code and quotations are left alone. So is everything with the attribute
// translate="no" or data-ake-off, which is for names. What a reader does not see at first, such as closed
// details, does not count as the first time. href is the address that explains a term.
func Mark(body string, words *terms.List, card string, href func(terms.Term) string) string {
	if len(words.All()) == 0 {
		return body
	}
	var out strings.Builder
	var open []element // the elements around this place
	prose, closed := 0, 0
	seen, used := map[string]bool{}, map[string]terms.Term{}
	for i := 0; i < len(body); {
		at := strings.IndexByte(body[i:], '<')
		if at < 0 {
			at = len(body) - i
		}
		if text := body[i : i+at]; prose > 0 && closed == 0 && strings.TrimSpace(text) != "" {
			mark(&out, text, words, seen, used, card, href)
		} else {
			out.WriteString(text)
		}
		if i += at; i == len(body) {
			break
		}
		end := tagEnd(body, i)
		tag := body[i:end]
		out.WriteString(tag)
		i = end
		name, ends := tagName(tag)
		switch {
		case name == "" || slices.Contains(voids, name) || strings.HasSuffix(tag, "/>") && (name == "svg" || within(open, "svg")): // elsewhere the slash means nothing
		case ends:
			at := within(open, name)
			if !at {
				break
			}
			for at {
				x := open[len(open)-1]
				open = open[:len(open)-1]
				prose, closed = prose-x.prose, closed-x.closed
				if x.outside != nil {
					seen = x.outside
				}
				at = x.name != name
			}
		case slices.Contains(raws, name):
			stop := closing(body, i, name)
			out.WriteString(body[i:stop])
			i = stop
		default:
			x := element{name: name, prose: count(proses, name), closed: count(others, name)}
			if strings.Contains(tag, ` translate="no"`) || strings.Contains(tag, " popover") || strings.Contains(tag, " data-ake=") || strings.Contains(tag, " data-ake-off") {
				x.closed++
			}
			if name == "section" || name == "article" || strings.Contains(tag, " hidden") || name == "details" && !strings.Contains(tag, " open") {
				x.outside, seen = seen, map[string]bool{}
			}
			open = append(open, x)
			prose, closed = prose+x.prose, closed+x.closed
		}
	}
	if len(used) == 0 {
		return body
	}
	g := Group{Key: "term", Title: "Words of this project"}
	for _, t := range words.All() {
		if _, ok := used[t.Word]; ok {
			g.Words = append(g.Words, Word{Key: t.Word, Label: t.Word, Means: t.Means})
		}
	}
	out.WriteString(string(Card(card, []Group{g})))
	return out.String()
}

func mark(out *strings.Builder, text string, words *terms.List, seen map[string]bool, used map[string]terms.Term, card string, href func(terms.Term) string) {
	plain := html.UnescapeString(text)
	found := words.Find(plain, seen)
	if len(found) == 0 {
		out.WriteString(text)
		return
	}
	from := 0
	for _, s := range found {
		used[s.Term.Word] = s.Term
		var p markup.Page
		p.F(`%s<a class="ake-word" href="%s"%s>%s</a>`, plain[from:s.From], href(s.Term), attribute(card, "term", s.Term.Word), plain[s.From:s.To])
		out.WriteString(p.String())
		from = s.To
	}
	out.WriteString(markup.Escape(plain[from:]))
}

// tagEnd is the place after the ">" that ends a tag. One in a quoted value does not.
func tagEnd(s string, i int) int {
	if strings.HasPrefix(s[i:], "<!--") {
		if at := strings.Index(s[i:], "-->"); at >= 0 {
			return i + at + 3
		}
		return len(s)
	}
	quote := byte(0)
	for j := i + 1; j < len(s); j++ {
		switch c := s[j]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return j + 1
		}
	}
	return len(s)
}

// closing is the place of the next "</name", in any capitals.
func closing(s string, i int, name string) int {
	for {
		at := strings.Index(s[i:], "</")
		if at < 0 {
			return len(s)
		}
		if i += at; len(s) >= i+2+len(name) && strings.EqualFold(s[i+2:i+2+len(name)], name) {
			return i
		}
		i += 2
	}
}

func tagName(tag string) (name string, ends bool) {
	tag = strings.TrimPrefix(tag, "<")
	if ends = strings.HasPrefix(tag, "/"); ends {
		tag = tag[1:]
	}
	at := strings.IndexFunc(tag, func(r rune) bool {
		return r != '-' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	})
	if at < 0 {
		at = len(tag)
	}
	return strings.ToLower(tag[:at]), ends
}

// element is one that began and has not ended yet.
type element struct {
	name          string
	prose, closed int             // whether sentences are searched in it, and whether nothing is marked in it
	outside       map[string]bool // the terms that were seen around it, when it has first times of its own
}

func within(open []element, name string) bool {
	return slices.ContainsFunc(open, func(x element) bool { return x.name == name })
}

func count(names []string, x string) int {
	if slices.Contains(names, x) {
		return 1
	}
	return 0
}
