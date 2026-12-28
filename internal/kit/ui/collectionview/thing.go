// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/ui/explainview"
)

// Thing is a record in a few words, for a link that leads to it: how it stands, when it was, up to three more of its
// columns, and what its first text says.
func Thing(s collection.Schema, r collection.Row) explainview.Thing {
	how := s.MarkTone(r, "")
	t := explainview.Thing{Kind: upperFirst(s.One), Title: r.Title, State: explainview.Stands(how.Label, how.Tone), Says: r.About(s)}
	if t.Says == r.ID {
		t.Kind, t.Says = t.Kind+" "+r.ID, ""
	}
	most := 3
	if !r.Start.IsZero() {
		layout := "Jan 2, 2006, 15:04"
		if r.Start.Hour() == 0 && r.Start.Minute() == 0 && r.Start.Second() == 0 {
			layout = "Jan 2, 2006"
		}
		when := r.Start.Format(layout)
		if lasted := r.Lasted(); lasted != "" {
			when += ", " + lasted
		}
		t.Facts, most = append(t.Facts, when), most+1
	}
	for i, f := range s.Fields {
		c := r.Cells[i]
		if len(t.Facts) == most || c.Missing || f.DetailOnly || c.Text == t.State.Label || c.Text == t.Says || c.Text == t.Title {
			continue
		}
		switch {
		case f.Kind == collection.KindCategory:
			t.Facts = append(t.Facts, c.Text)
		case f.Kind == collection.KindNumber, f.Kind == collection.KindTime && !c.Time.Equal(r.Start):
			t.Facts = append(t.Facts, f.Label+" "+c.Text)
		}
	}
	return t
}
