// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package evidence declares what an answer rests on: the exact words, where they are from, who found
// them and how, and what is missing. The same type serves an investigation, a record that needs proof
// and a check that somebody asks about.
package evidence

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/verdict"
)

// Piece is one piece of evidence. Only ID and Title are needed. What is left out is said on the page,
// calmly, because a reader has to know what cannot be checked.
type Piece struct {
	ID      string `json:"id"`
	Title   string `json:"title"`             // What it shows, in a sentence.
	Kind    string `json:"kind,omitempty"`    // Log, Metrics, Statute.
	Excerpt string `json:"excerpt,omitempty"` // The exact words, lines or numbers.
	Source  Source `json:"source,omitzero"`

	Readings *Readings `json:"readings,omitempty"` // Numbers with their times, which a picture can draw beside what happened.

	By   string    `json:"by,omitempty"`   // Who or what found it: a person, an agent or a program.
	With string    `json:"with,omitempty"` // The command or the query that gives it.
	Read time.Time `json:"read,omitzero"`  // When the source was read.

	At    time.Time `json:"at,omitzero"`     // The moment that it is about, or the beginning of the stretch it covers.
	Until time.Time `json:"until,omitzero"`  // The end of that stretch.
	Event string    `json:"event,omitempty"` // The ID of the event that it belongs to.

	// Verdict is how it came out, when it is a check such as a test. It is told as it stands now, so a pass that is
	// older than its GoodUntil is not known any more, and a check that nobody ran is not known either.
	Verdict *verdict.Verdict `json:"verdict,omitempty"`

	Lacks  string `json:"lacks,omitempty"`  // What is not in it, and why.
	Copies string `json:"copies,omitempty"` // The ID of a piece from the same origin. For one side of a claim the two count once.

	here bool // the app can compare it with its source: see [Mark]
}

// Source is where a piece of evidence is from.
type Source struct {
	Label    string `json:"label"`
	Href     string `json:"href,omitempty"`
	Revision string `json:"revision,omitempty"`
	Place    string `json:"place,omitempty"` // Where in it: "line 38", "page 12".
}

// Search is what somebody looked for because it would change the claim. "Nothing is recorded against it"
// and "somebody looked and found nothing" are two things, and only the second one is a reason to believe it.
type Search struct {
	ID    string    `json:"id"`
	For   string    `json:"for"`             // "Connections that climbed before the release"
	Claim string    `json:"claim,omitempty"` // The ID of the claim that it tests. Empty is the answer as a whole.
	In    string    `json:"in,omitempty"`    // Where: "the connection metrics from 08:00 to 09:02".
	By    string    `json:"by,omitempty"`
	With  string    `json:"with,omitempty"`
	At    time.Time `json:"at,omitzero"`

	Outcome Outcome  `json:"outcome,omitempty"` // What came of it. Without one the page says that nobody wrote it down.
	Note    string   `json:"note,omitempty"`    // More on that: "They stayed between 35 and 41", or why nobody could look.
	Shows   []string `json:"shows,omitempty"`   // The IDs of the evidence it gave.
}

// Outcome is what came of a search.
type Outcome string

const (
	Nothing   Outcome = "nothing"   // Somebody looked, and it was not there.
	Something Outcome = "something" // It was there, so the claim may be wrong.
	Barred    Outcome = "barred"    // Somebody tried, and could not look.
)

// Check refuses what says that something came of a search and not what.
func (s Search) Check() error {
	switch s.Outcome {
	case Nothing, Something, Barred:
		return nil
	case "":
		if s.Note == "" && len(s.Shows) == 0 {
			return nil
		}
		return fmt.Errorf("Search %q has a note or evidence, but no outcome. Say nothing, something or barred", s.ID)
	}
	return fmt.Errorf("Search %q has the unknown outcome %q. Say nothing, something or barred", s.ID, string(s.Outcome))
}

// Way is how a person can check a piece of evidence.
type Way string

const (
	Opens Way = "opens" // its source has an address that a page can open
	Here  Way = "here"  // it has none, and the app can compare the quoted words with the source
	Again Way = "again" // the app cannot either, and the command or the query is recorded
	Lost  Way = "lost"  // nothing of that
)

// Way says how a person can check it.
func (p Piece) Way() Way {
	switch {
	case opens(p.Source.Href):
		return Opens
	case p.here:
		return Here
	case p.With != "":
		return Again
	}
	return Lost
}

// opens is the rule by which the pages of the kit make a link. A path on somebody's computer is not an
// address that others can open.
func opens(href string) bool {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil || strings.TrimSpace(href) == "" || strings.HasPrefix(href, "//") || strings.ContainsAny(href, "\\\n\r\t") {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "", "http", "https", "mailto":
		return true
	}
	return false
}

// Missing says what is not recorded and would be needed to check a piece, or nothing. all are the
// pieces it may be a copy of.
func Missing(all []Piece, p Piece) string {
	if way(all, p) != Lost {
		return ""
	}
	if p.Source.Href != "" {
		return "A page cannot open its address, and no command is recorded, so nobody can check it from here."
	}
	return "No address and no command are recorded, so nobody can check it."
}

// way is how a person can check a piece, or what it was copied from.
func way(all []Piece, p Piece) Way {
	for range all {
		next := find(all, p.Copies)
		if p.Way() != Lost || next < 0 {
			break
		}
		p = all[next]
	}
	return p.Way()
}

// Origin is the ID of the piece that a piece was copied from in the end, or its own.
func Origin(all []Piece, p Piece) string {
	for range all {
		next := find(all, p.Copies)
		if next < 0 {
			break
		}
		p = all[next]
	}
	return p.ID
}

func find(all []Piece, id string) int {
	if id == "" {
		return -1
	}
	return slices.IndexFunc(all, func(p Piece) bool { return p.ID == id })
}

// Support is what speaks for and against something, and how much of it a person can check.
type Support struct {
	For, Against       int // Pieces. Copies of one origin count once.
	Opens, Here, Again int // how a person can check them, see [Way]
	Lost               []Piece
}

// Weigh counts the pieces with these IDs. It gives no grade, because five pieces that say the same are not
// better than one that proves it.
func Weigh(all []Piece, for_, against []string) Support {
	var s Support
	count := func(ids []string) (n int) {
		origins := map[string]bool{}
		for _, id := range ids {
			at := find(all, id)
			if at < 0 {
				continue
			}
			p := all[at]
			if origin := Origin(all, p); !origins[origin] {
				origins[origin], n = true, n+1
			}
			s.count(all, p)
		}
		return n
	}
	s.For, s.Against = count(for_), count(against)
	return s
}

// count notes how a person can check a piece.
func (s *Support) count(all []Piece, p Piece) {
	switch way(all, p) {
	case Opens:
		s.Opens++
	case Here:
		s.Here++
	case Again:
		s.Again++
	default:
		s.Lost = append(s.Lost, p)
	}
}

// Says is a sentence on what speaks for and against it, and another one when nobody can check any of it.
func (s Support) Says() string {
	says := s.speaks()
	switch all := s.For + s.Against; {
	case all == 0 || s.Opens+s.Here+s.Again > 0:
		return says
	case all == 1:
		return says + " Nobody can check it."
	}
	return says + " Nobody can check any of it."
}

func (s Support) speaks() string {
	pieces := func(n int) string { return plural(n, "piece of evidence", "pieces of evidence") }
	speak := func(n int) string {
		if n == 1 {
			return " speaks "
		}
		return " speak "
	}
	switch {
	case s.For+s.Against == 0:
		return "No evidence is recorded."
	case s.Against == 0:
		return pieces(s.For) + speak(s.For) + "for it, and none is recorded against it."
	case s.For == 0:
		return pieces(s.Against) + speak(s.Against) + "against it, and none is recorded for it."
	}
	return pieces(s.For) + speak(s.For) + "for it, and " + strconv.Itoa(s.Against) + " against it."
}

// Checks says how much of it a person can check, without the period, because the pieces that nobody can
// check may be named behind it. It is empty without evidence.
func (s Support) Checks() string {
	const lost = "cannot be checked"
	all := s.Opens + s.Here + s.Again + len(s.Lost)
	of := func(n int, says string) string {
		switch {
		case n == 0:
			return ""
		case n < all:
			return strconv.Itoa(n) + " " + says
		case all == 1:
			return "It " + says
		case all == 2 && says == lost:
			return "Neither can be checked"
		case all == 2:
			return "Both " + says
		case says == lost:
			return "None of them can be checked"
		}
		return "All of them " + says
	}
	var parts []string
	for _, part := range []string{of(s.Opens, "can be opened"), of(s.Here, "can be checked against the source"), of(s.Again, "can be read again with a command"), of(len(s.Lost), lost)} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	if n := len(parts); n > 1 {
		last := " and " + parts[n-1]
		if n > 2 {
			last = "," + last
		}
		return strings.Join(parts[:n-1], ", ") + last
	}
	return strings.Join(parts, "")
}

// Check names copies of evidence that is not there or that copies them back, and stretches that end before
// they begin.
func Check(pieces []Piece) error {
	var errs []error
	for _, p := range pieces {
		if !p.Until.IsZero() && p.Until.Before(p.At) {
			errs = append(errs, fmt.Errorf("Evidence %q ends before it begins", p.ID))
		}
		if p.Readings != nil {
			if err := p.Readings.check(p.ID); err != nil {
				errs = append(errs, err)
			}
		}
		if p.Copies == "" {
			continue
		}
		if p.Copies == p.ID || find(pieces, p.Copies) < 0 {
			errs = append(errs, fmt.Errorf("Evidence %q is a copy of %q, which is no other evidence", p.ID, p.Copies))
		} else if last := find(pieces, Origin(pieces, p)); pieces[last].Copies != "" && find(pieces, pieces[last].Copies) >= 0 {
			errs = append(errs, fmt.Errorf("Evidence %q is a copy of %q, and in the end of itself. One of them has to be the origin", p.ID, p.Copies))
		}
	}
	return errors.Join(errs...)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
