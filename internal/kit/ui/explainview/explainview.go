// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package explainview says what a word, a state or a color on a page means, when somebody asks.
//
// A page has one [Card] with all of its words, which a [Button] opens. That works without a script,
// by a tap and with a key. A word on the page that carries [At] shows its own entry beside it when a
// pointer rests on it, when it gets the focus, or when a finger taps it.
//
// A card never holds what a person needs in order to decide. That stands on the page.
package explainview

import (
	_ "embed"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/markup"
)

//go:embed explain.css
var css string

//go:embed explain.js
var script string

// CSS styles the card, the button and the words that can be asked about.
func CSS() string { return css }

// Script shows the entry of one word beside it. The page is complete without it.
func Script() string { return script }

// Group is a set of words that belong together, such as the states of a check.
type Group struct {
	Key, Title string
	Means      string // what they are about
	Words      []Word
}

// Word is one word and what it means, in a sentence or two.
type Word struct {
	Key, Label, Means string
	Sign              markup.Raw // the shape that stands before it on the page
}

// Any reports whether there is anything to explain.
func Any(groups []Group) bool {
	for _, g := range groups {
		if g.Means != "" {
			return true
		}
		for _, w := range g.Words {
			if w.Means != "" {
				return true
			}
		}
	}
	return false
}

// At is the attribute of an element that shows a word, with a space before it. The key is that of a
// group, or of a group and a word in it. It is empty when that word has no meaning on the card.
func At(card string, groups []Group, group, word string) markup.Raw {
	for _, g := range groups {
		if g.Key != group {
			continue
		}
		if word == "" && g.Means != "" {
			return attribute(card, group, "")
		}
		for _, w := range g.Words {
			if word != "" && w.Key == word && w.Means != "" {
				return attribute(card, group, word)
			}
		}
	}
	return ""
}

func attribute(card, group, word string) markup.Raw {
	var p markup.Page
	p.F(` data-ake="%s"`, name(card, group, word))
	return markup.Raw(p.String())
}

func name(card, group, word string) string {
	id := card + "." + strings.Join(strings.Fields(group), "_")
	if word != "" {
		id += "." + strings.Join(strings.Fields(word), "_")
	}
	return id
}

// Button opens the card with this id.
func Button(card string) markup.Raw {
	var p markup.Page
	p.F(`<button type="button" class="ake-ask" popovertarget="%s">What the words mean</button>`, card)
	return markup.Raw(p.String())
}

// Term is a word in a line of its own, such as the risk of a proposal. It shows its entry like every
// other word, and opens the card, so that the other words it could have been are one press away.
func Term(card string, groups []Group, group, word string, shown markup.Raw) markup.Raw {
	at := At(card, groups, group, word)
	if at == "" {
		return shown
	}
	var p markup.Page
	p.F(`<button type="button" class="ake-term" popovertarget="%s"%s>%s</button>`, card, at, shown)
	return markup.Raw(p.String())
}

// Card is the list of all words. Its id is the one that the button and the words name. Words without a
// meaning are left out.
func Card(id string, groups []Group) markup.Raw {
	var p markup.Page
	p.F(`<div class="ake" id="%s" popover role="dialog" aria-labelledby="%s.title"><div class="ake-top"><h2 id="%s.title">What the words mean</h2>`+
		`<button type="button" class="ake-close" popovertarget="%s" popovertargetaction="hide">Close</button></div>`, id, id, id, id)
	for _, g := range groups {
		if !Any([]Group{g}) {
			continue
		}
		p.F(`<section><div id="%s"><h3>%s</h3>`, name(id, g.Key, ""), g.Title)
		if g.Means != "" {
			p.F(`<p>%s</p>`, g.Means)
		}
		p.F(`</div>`)
		open := false
		for _, w := range g.Words {
			if w.Means == "" {
				continue
			}
			if !open {
				p.F(`<dl>`)
				open = true
			}
			p.F(`<div id="%s"><dt>%s%s</dt><dd>%s</dd></div>`, name(id, g.Key, w.Key), w.Sign, w.Label, w.Means)
		}
		if open {
			p.F(`</dl>`)
		}
		p.F(`</section>`)
	}
	p.F(`</div>`)
	return markup.Raw(p.String())
}
