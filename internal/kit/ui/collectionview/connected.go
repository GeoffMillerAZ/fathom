// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"net/url"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/internal/markup"
	"github.com/geoffmilleraz/fathom/internal/kit/ui/listpart"
)

// part draws one of the parts that the list was given, or nothing. level is that of its first heading.
func (v *view) part(place listpart.Place, id string, level int) string {
	p, ok := listpart.Find(v.o.Parts, place)
	if !ok {
		return ""
	}
	a := listpart.Ask{Result: v.res, ID: v.id(id), Level: level, Href: v.href, Open: v.id("open"), Base: v.o.Base, Looks: v.o.looks}
	if v.o.again {
		a.Can = v.o.Sources.Can
		a.Again = func(id string) string {
			at := v.href(v.q)
			between := "?"
			if strings.Contains(at, "?") {
				between = "&"
			}
			return at + between + url.Values{v.s.Prefix + checkParam: {id}}.Encode()
		}
	}
	return p.Draw(a)
}

// inside says what the record is a part of, and shows what the time of its own parts went into.
func (v *view) inside(r collection.Row, level int) {
	if !v.s.Nested {
		return
	}
	n := len(v.res.Inside(r.ID))
	if n == 0 && r.Parent == "" {
		return
	}
	v.F(`<section class="akc-around">`)
	if r.Parent != "" {
		title := r.Parent
		for _, x := range v.res.All {
			if x.ID == r.Parent {
				title = x.Title
			}
		}
		v.F(`<p>Part of <a href="%s">%s</a></p>`, listpart.Ask{Result: v.res, Href: v.href, Open: v.id("open")}.Record(r.Parent), title)
	}
	v.F(`%s`, raw(v.part(listpart.Inside, "inside", level)))
	if n > 0 {
		all, view := v.q.Cleared().WithSelected("").WithWithin(r.ID), "The one "+v.s.One+" inside it"
		if slices.Contains(v.s.Views, collection.ViewTimeline) {
			all = all.WithView(collection.ViewTimeline)
		}
		if n > 1 {
			view = "All " + markup.Count(n) + " " + v.s.Many + " inside it"
		}
		v.F(`<p><a href="%s">%s</a></p>`, v.href(all), view)
	}
	v.F(`</section>`)
}

// connected draws the record among those that it is linked to, and returns the links that are still to be
// listed.
func (v *view) connected(r collection.Row, level int) []collection.Link {
	if _, ok := listpart.Find(v.o.Parts, listpart.Connected); !ok || len(v.s.Relations) == 0 {
		return r.Links
	}
	if drawn := v.part(listpart.Connected, "links", level); drawn != "" {
		v.F(`<section class="akc-around">%s</section>`, raw(drawn))
	}
	return v.res.Loose(r.Links)
}
