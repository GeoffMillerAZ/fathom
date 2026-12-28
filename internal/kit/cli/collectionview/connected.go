// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"fmt"
	"io"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/cli/listpart"
	"github.com/geoffmilleraz/fathom/internal/kit/cli/text"
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
)

// around reports a question about a record that does not exist, with the one that was meant.
func around(res collection.Result, q collection.Query) error {
	for _, x := range [][3]string{{"reaches", q.Reaches, res.Query.Reaches}, {"behind", q.Behind, res.Query.Behind}, {"within", q.Within, res.Query.Within},
		{"like", q.Like, res.Query.Like}} {
		if x[1] == x[2] {
			continue
		}
		e := &UsageError{Message: fmt.Sprintf("There is no %s %q. -%s takes an ID", res.Schema.One, x[1], x[0])}
		rows := res.Rows
		if res.All != nil {
			rows = res.All
		}
		var ids []string
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		if at, near := text.Closest(x[1], ids); near {
			e.Suggestion = ids[at]
		}
		return e
	}
	return nil
}

// connected writes below an open record what its time went into and the records that it is linked to, each after an empty
// line. An answer that was asked for stands alone.
func (d display) connected(res collection.Result) error {
	a := listpart.Ask{Result: res, Options: d.options, Window: window}
	if p, ok := listpart.Find(d.parts, listpart.Connected); ok && p.Answer != nil {
		if write := p.Answer(a); write != nil {
			return after(d.w, write)
		}
	}
	if res.Schema.Nested {
		if err := part(d.w, res, len(res.Inside(res.Selected.ID)), d.options); err != nil {
			return err
		}
	}
	for _, place := range []listpart.Place{listpart.Inside, listpart.Connected} {
		p, ok := listpart.Find(d.parts, place)
		if !ok {
			continue
		}
		if write := p.Draw(a); write != nil {
			if err := after(d.w, write); err != nil {
				return err
			}
		}
	}
	return nil
}

// proof writes what shows that a record is so.
func (d display) proof(res collection.Result) error {
	if p, ok := listpart.Find(d.parts, listpart.Proof); ok {
		if write := p.Draw(listpart.Ask{Result: res, Options: d.options, Window: window, Markdown: d.markdown, Looks: d.looks}); write != nil {
			return after(d.w, write)
		}
	}
	return nil
}

// part says what a record is a part of, and how to list what is inside it.
func part(w io.Writer, res collection.Result, inside int, o text.Options) error {
	r, words := res.Selected, ""
	if r.Parent != "" {
		title := r.Parent
		for _, x := range res.All {
			if x.ID == r.Parent && x.Title != x.ID {
				title = "“" + x.Title + "”" + " (" + x.ID + ")"
			}
		}
		words = "It is a part of " + title + "."
	}
	switch {
	case inside == 1:
		words += " One " + res.Schema.One + " is inside it. Show it with -within " + r.ID + "."
	case inside > 1:
		words += " " + collection.Amount(float64(inside)) + " " + res.Schema.Many + " are inside it. List them with -within " + r.ID + "."
	}
	if words == "" {
		return nil
	}
	return after(w, func(w io.Writer) error {
		for _, l := range text.Wrap(strings.TrimSpace(text.Clean(words)), o.Width) {
			if _, err := fmt.Fprintln(w, l); err != nil {
				return err
			}
		}
		return nil
	})
}

func after(w io.Writer, write listpart.Write) error {
	if _, err := fmt.Fprintln(w); err != nil {
		return err
	}
	return write(w)
}
