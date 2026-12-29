// Copied from app-kit. Return a fix with: slipstock back app-kit

package evidence

import (
	"cmp"
	"strings"
	"time"
)

// Name is the source in words, with the place in it and its version: "Release 4471, line 38".
func (s Source) Name() string {
	name := cmp.Or(strings.TrimSpace(s.Label), s.Href)
	if s.Place != "" && !strings.Contains(name, s.Place) {
		name = strings.TrimPrefix(name+", "+s.Place, ", ")
	}
	if s.Revision != "" && !strings.Contains(name, s.Revision) { // a name often has its version in it
		name = strings.TrimPrefix(name+", revision "+s.Revision, ", ")
	}
	return name
}

// When is the moment or the stretch that a piece is about: "Mar 14, 09:00 to 10:05", or only the
// days when it covers whole ones.
func (p Piece) When() string {
	day, whole, clock := "Jan 2", "Jan 2, 15:04", "15:04"
	if !p.Until.IsZero() && !p.At.IsZero() {
		if p.Until = p.Until.In(p.At.Location()); p.Until.Year() != p.At.Year() {
			day, whole = "Jan 2, 2006", "Jan 2, 2006, 15:04"
		}
	}
	begins, ends := p.At.Format(clock) == "00:00", p.Until.Format(clock) >= "23:59"
	switch {
	case p.At.IsZero() && p.Until.IsZero():
		return ""
	case p.At.IsZero():
		return "until " + p.Until.Format(whole)
	case p.Until.IsZero():
		return p.At.Format(whole)
	case p.At.Format(time.DateOnly) == p.Until.Format(time.DateOnly) && begins && ends:
		return p.At.Format(day)
	case p.At.Format(time.DateOnly) == p.Until.Format(time.DateOnly):
		return p.At.Format(whole) + " to " + p.Until.Format(clock)
	}
	if begins && ends {
		return p.At.Format(day) + " to " + p.Until.Format(day)
	}
	return p.At.Format(whole) + " to " + p.Until.Format(whole)
}

// Found says who read the source and when, and who made a check: "Read by Jonas on Mar 14 at 09:58". now is the moment at
// which somebody reads this, so that a time in another year says its year. It is empty when nothing of that is recorded,
// and With is not in it, because a command is set in type of its own.
func (p Piece) Found(now time.Time) string {
	var says []string
	if p.By != "" || !p.Read.IsZero() {
		says = append(says, "Read"+by(p.By)+on(p.Read, now))
	}
	if v := p.Verdict; v != nil && (v.By != "" || !v.At.IsZero()) {
		says = append(says, "Checked"+by(v.By)+on(v.At, now))
	}
	return strings.Join(says, ". ")
}

// In is the piece with its times by the clock of a place, to write them. A time at midnight there where it was written is
// a date, and stays the same one. That moves the moment, so ask the piece as it was recorded how its check stands.
func (p Piece) In(zone *time.Location) Piece {
	for _, t := range []*time.Time{&p.At, &p.Until, &p.Read} {
		*t = in(*t, zone)
	}
	if p.Verdict != nil {
		v := *p.Verdict
		v.At = in(v.At, zone)
		p.Verdict = &v
	}
	return p
}

func in(t time.Time, zone *time.Location) time.Time {
	if t.IsZero() {
		return t
	}
	if isDate(t) {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, zone)
	}
	return t.In(zone)
}

func isDate(t time.Time) bool {
	return t.Equal(time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()))
}

// Says is what came of a search, in one or two sentences.
func (s Search) Says() string {
	who, where := cmp.Or(s.By, "Somebody"), ""
	if s.In != "" {
		where = " in " + s.In
	}
	says := ""
	switch s.Outcome {
	case Nothing:
		says = who + " looked" + on(s.At, time.Time{}) + where + " and found nothing."
	case Something:
		says = who + " looked" + on(s.At, time.Time{}) + where + " and found something."
	case Barred:
		says = who + " tried to look" + on(s.At, time.Time{}) + where + " and could not."
	default:
		if s.By == "" && s.At.IsZero() {
			return "Nobody has written down that they looked, or what came of it."
		}
		says = who + " looked" + on(s.At, time.Time{}) + where + ". What came of it is not recorded."
	}
	if note := strings.TrimSuffix(strings.TrimSpace(s.Note), "."); note != "" {
		says += " " + note + "."
	}
	return says
}

func by(who string) string {
	if who == "" {
		return ""
	}
	return " by " + who
}

func on(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	says := " on Jan 2"
	if !now.IsZero() && t.Year() != now.Year() {
		says += ", 2006"
	}
	if !isDate(t) {
		says += " at 15:04"
	}
	return t.Format(says)
}
