// Copied from app-kit. Return a fix with: slipstock back app-kit

package explainview

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/markup"
)

// Thing is what a link leads to, in as few words as somebody needs to choose whether to follow it.
type Thing struct {
	Kind  string   // what it is and where, such as "Service" or "Evidence D3 in INC-314"
	Title string   //
	State State    // how it stands, or nothing
	Facts []string // two or three more, such as "Updated Mar 14"
	Says  string   // the first words of what it says
	Exact bool     // these words are quoted just as they were found
	Href  string   // where it is, when the reader is somewhere else

	rest int // it stands for so many
}

// State is one word for how a thing stands, and the tone that it has everywhere else in the app. A tone without a word
// is a sign before the title.
type State struct{ Label, Tone string }

// Stands is a State with a tone of a collection or of a verdict.
func Stands[T ~string](label string, tone T) State { return State{label, string(tone)} }

// Gone is the card of a link that leads nowhere any more.
func Gone(kind, id string) Thing {
	first, n := utf8.DecodeRuneInString(kind)
	if n > 0 {
		kind = string(unicode.ToUpper(first)) + kind[n:]
	}
	return Thing{Kind: kind, Title: id, State: Stands("Not found", "unknown"), Says: "Nothing has this name now."}
}

// Tells reports whether there is more to say than the link says itself.
func (t Thing) Tells() bool {
	return t.Title != "" && (t.State.Label != "" || len(t.Facts) > 0 || t.Says != "")
}

// longest is how much of a text a card shows. The page behind the link has all of it.
const longest = 240

// HTML is the card for the script, which puts it beside the link.
func (t Thing) HTML() string {
	var p markup.Page
	if t.Kind != "" {
		p.F(`<p class="ake-kind">%s</p>`, t.Kind)
	}
	alone := markup.Raw("")
	if t.State.Label == "" {
		alone = sign(t.State.Tone)
	}
	p.F(`<h3 dir="auto">%s%s</h3>`, alone, brief(t.Title, longest))
	if t.State.Label != "" || len(t.Facts) > 0 {
		p.F(`<p class="ake-facts">`)
		if t.State.Label != "" {
			p.F(`<b>%s%s</b>`, sign(t.State.Tone), t.State.Label)
		}
		for _, f := range t.Facts {
			p.F(`<span>%s</span>`, f)
		}
		p.F(`</p>`)
	}
	switch {
	case strings.TrimSpace(t.Says) == "":
	case t.Exact:
		p.F(`<blockquote dir="auto">%s</blockquote>`, lines(t.Says))
	default:
		p.F(`<p dir="auto">%s</p>`, brief(t.Says, longest))
	}
	return p.String()
}

// lower begins a text that stands inside a sentence. A name in capitals stays as it is.
func lower(s string) string {
	if len(s) > 1 && s[1] >= 'a' && s[1] <= 'z' {
		return strings.ToLower(s[:1]) + s[1:]
	}
	return s
}

// literal is text that stands in this file.
type literal string

func sign(tone string) markup.Raw {
	if tone == "" {
		return ""
	}
	return markup.Made(`<i class="ake-sign" data-tone="%s" aria-hidden="true"></i>`, tone)
}

// lines are the first lines of a quotation, each as it was found, and an ellipsis for the rest.
func lines(s string) string {
	const most = 5
	all := strings.Split(strings.Trim(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
	cut := len(all) > most
	all = all[:min(most, len(all))]
	for i, line := range all {
		if r := []rune(line); len(r) > longest/2 {
			all[i], cut = string(r[:longest/2]), true
			all = all[:i+1]
			break
		}
	}
	out := strings.Join(all, "\n")
	if cut {
		out += " …"
	}
	return out
}

// brief is a text in one line, cut between two words when it is long.
func brief(s string, most int) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= most {
		return s
	}
	cut := string([]rune(s)[:most])
	if i := strings.LastIndexByte(cut, ' '); i > len(cut)/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:.(-") + "…"
}

// A Mention is a thing that has the address of another one in it.
type Mention struct {
	Of   string       // the address
	From string       // where the thing is that has it
	By   func() Thing // that thing. Of very many only the first ones are asked for
}

// Rest stands for so many more that are not named.
func Rest(n int) Thing {
	return Thing{Title: markup.Count(n) + " more", Kind: "not listed here", rest: n}
}

// Mentions says where else a thing with this title is named, for the end of its page, under a heading of this level. It
// is empty when nothing names it.
func Mentions(title string, all []Thing, level int) markup.Raw {
	if len(all) == 0 {
		return ""
	}
	const most = 5
	var p markup.Page
	p.F(`<section class="ake-from"><h%[1]d>Mentioned in</h%[1]d>`, level)
	var things, notes []Thing
	for _, t := range all {
		if t.Href == "" && t.rest == 0 {
			notes = append(notes, t)
			continue
		}
		// A link with the title of this page would look like one to where the reader is, also with an ID behind it.
		if rest, same := strings.CutPrefix(t.Title, title); same && title != "" && (rest == "" || strings.HasPrefix(rest, " (")) && t.Kind != "" {
			t.Title, t.Kind = t.Kind, ""
		}
		things = append(things, t)
	}
	write := func(all []Thing) {
		if len(all) == 0 {
			return
		}
		p.F(`<ul>`)
		for _, t := range all {
			p.F(`<li dir="auto">%s</li>`, t.line("", ""))
		}
		p.F(`</ul>`)
	}
	write(things[:min(most, len(things))])
	if len(things) > most {
		more := 0
		for _, t := range things[most:] {
			more += max(1, t.rest)
		}
		p.F(`<details><summary>And %s more</summary>`, markup.Count(more))
		write(things[most:])
		p.F(`</details>`)
	}
	write(notes) // never folded away
	p.F(`</section>`)
	return markup.Raw(p.String())
}

// line is a thing in one line, with its link, and what it is between two signs.
func (t Thing) line(before, after literal) markup.Raw {
	var p markup.Page
	title := markup.Raw(markup.Escape(brief(t.Title, longest/2)))
	if href, ok := markup.Href(t.Href); ok {
		title = markup.Made(`<a href="%s">%s</a>`, href, title)
	}
	kind, state := t.Kind, ""
	if before != "" {
		kind = lower(kind)
	}
	if t.State.Label != "" {
		if state = lower(t.State.Label); kind != "" {
			state = ", " + state
		}
	}
	p.F(`%s%s <span>%s%s%s%s</span>`, sign(t.State.Tone), title, markup.Raw(before), kind, state, markup.Raw(after))
	return markup.Raw(p.String())
}

// Named is the same inside a line of facts: "Mentioned in: Raise the limit to 60".
func Named(all []Thing) markup.Raw {
	if len(all) == 0 {
		return ""
	}
	out := markup.Raw("Mentioned in: ")
	for i, t := range all {
		if i > 0 {
			out += ", "
		}
		out += t.line("(", ")")
	}
	return out
}
