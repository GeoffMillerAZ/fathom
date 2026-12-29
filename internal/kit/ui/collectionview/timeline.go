// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"slices"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/ui/listpart"
)

var noTime time.Time

// timeline is a window on all matching records that have a time. The groups are its lanes.
func (v *view) timeline() {
	p, _ := listpart.Find(v.o.Parts, listpart.Timeline)
	a := listpart.Ask{Result: v.res, ID: v.id("time"), Level: 3, Href: v.href, Open: v.id("open"), Fit: v.o.Fit}
	switch {
	case v.o.Piece != "":
		a.Level = 4
	case v.o.Title != "":
		a.Level = 2
	}
	switch {
	case v.o.Href != nil:
		at := map[string]collection.Row{}
		for _, r := range slices.Concat(v.res.Timeline, v.res.Linked) {
			at[r.ID] = r
		}
		a.Page = func(id string) string { return v.o.Href(at[id]) }
	case v.o.FullPage:
		a.Page = func(id string) string { return v.href(v.q.WithFull(id)) }
	}
	if v.res.Selected != nil && !v.res.SelectedHidden {
		a.Under = func(id string) string {
			part := &view{res: v.res, s: v.s, q: v.q, o: v.o}
			part.record(*v.res.Selected, false, id)
			return part.String()
		}
	}
	v.F(`%s`, raw(p.Draw(a)))
}
