// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package listpart is what a list can show besides itself: a timeline, what a record is made of, and
// what it is connected to. Each comes from the package that draws it, as timelineview.List does, so a
// program has only those that it names.
package listpart

import (
	"net/http"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/evidence"
)

// Place is where in a list a part stands.
type Place string

const (
	Proof     Place = "proof"     // in an open record: what shows that it is so
	Timeline  Place = "timeline"  // the view of that name, which a list with times offers
	Inside    Place = "inside"    // in an open record: what its time went into
	Connected Place = "connected" // in an open record: the records around it
)

// Part draws one of them. The page needs its styles and scripts, each once although two parts can name
// the same.
type Part struct {
	Place           Place
	Styles, Scripts []string
	Draw            func(Ask) string // HTML, or "" when there is nothing to show
}

// Ask is what a part is drawn from.
type Ask struct {
	Result collection.Result // Selected is the open record
	ID     string            // the id of the part's section in the page
	Level  int               // of its first heading
	// Href is the address of the same page with another question.
	Href func(collection.Query) string
	// Page is the address of a record's own page, for a list that opens no record in place, or nil.
	Page func(id string) string
	// Under draws the open record as an element with this id, for the timeline, or is nil. Open is the name
	// in the page at which an open record begins.
	Under func(id string) string
	Open  string
	// Base is where the app lives, such as "/ledger". An address that begins with a slash goes below it.
	Base string
	// Fit names the layout that the reader's window has room for, or is "" when nobody knows it yet. It is nil
	// for a page that is sent once and shown anywhere. See [Fit].
	Fit func(id string) string
	// Looks is what the sources of the open record's evidence say now, when somebody asked for that. Again is the
	// address that asks it, of one piece or of all with "", and Can says of which. Both are nil when nobody can read them.
	Looks map[string]evidence.Look
	Again func(id string) string
	Can   func(evidence.Piece) bool
}

// Fit reads which layout each part of a page has room for. A script writes it into a cookie, so that from the
// second time on only that one is sent and not one for each width. A phone gets the list the first time too,
// which can be read at every width, and the script asks for another one when there is room.
func Fit(r *http.Request) func(id string) string {
	c, err := r.Cookie("ak-fit")
	first := ""
	if strings.Contains(r.UserAgent(), "Mobi") { // all browsers of phones say so, and no other ones
		first = "list"
	}
	return func(id string) string {
		if err == nil {
			for one := range strings.SplitSeq(c.Value, ".") {
				if name, is, _ := strings.Cut(one, ":"); name == id {
					return is
				}
			}
		}
		return first
	}
}

// Record is the address of a record, opened as this one is.
func (a Ask) Record(id string) string {
	q := a.Result.Query.WithPage(0).WithSelected(id)
	q.Full = a.Result.Query.Full
	return a.Href(q) + "#" + a.Open
}

// CSS is the styles of all parts together, after those that come first.
func CSS(first string, parts []Part) string {
	return once(first, parts, func(p Part) []string { return p.Styles })
}

// Script is their scripts.
func Script(first string, parts []Part) string {
	return once(first, parts, func(p Part) []string { return p.Scripts })
}

func once(first string, parts []Part, of func(Part) []string) string {
	all := []string{first}
	for _, p := range parts {
		for _, s := range of(p) {
			if !slices.Contains(all, s) {
				all = append(all, s)
			}
		}
	}
	return strings.Join(all, "")
}

// Find is the part for a place.
func Find(parts []Part, place Place) (Part, bool) {
	for _, p := range parts {
		if p.Place == place && p.Draw != nil {
			return p, true
		}
	}
	return Part{}, false
}
