// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/ui/explainview"
)

// words is what the declaration says about its fields and their values.
func words(s collection.Schema) []explainview.Group {
	var groups []explainview.Group
	for _, f := range s.Fields {
		g := explainview.Group{Key: f.Key, Title: f.Label, Means: f.Help}
		for _, c := range f.Choices {
			c = f.Choice(c.Value)
			g.Words = append(g.Words, explainview.Word{Key: c.Value, Label: c.Label, Means: c.Means, Sign: dot(c.Tone)})
		}
		groups = append(groups, g)
	}
	return groups
}

// ask is the attribute of an element that shows a field, or one value of it.
func (v *view) ask(field, value string) raw {
	return explainview.At(v.id("words"), v.words, field, value)
}

func (v *view) card() {
	if explainview.Any(v.words) {
		v.F(`%s`, explainview.Card(v.id("words"), v.words))
	}
}
