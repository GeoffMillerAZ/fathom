// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Stretch is a stretch of numbers, which a filter on a number field takes as its value: from
// Low, and below High. So neighbors never count a record twice. An end that is
// infinite is open, and a stretch whose ends are equal holds exactly that number.
type Stretch struct{ Low, High float64 }

// ParseStretch reads "30..60", "30..", "..60" and "3".
func ParseStretch(s string) (Stretch, bool) {
	low, high, ranged := strings.Cut(strings.TrimSpace(s), "..")
	x := Stretch{math.Inf(-1), math.Inf(1)}
	for _, end := range []struct {
		text string
		to   *float64
	}{{low, &x.Low}, {high, &x.High}} {
		if end.text == "" {
			continue
		}
		n, err := strconv.ParseFloat(end.text, 64)
		if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
			return Stretch{}, false
		}
		*end.to = n + 0 // so that -0 and 0 are one address
	}
	if !ranged {
		x.High = x.Low
	}
	if math.IsInf(x.Low, 0) && math.IsInf(x.High, 0) || x.Low > x.High || ranged && x.Low == x.High {
		return Stretch{}, false
	}
	return x, true
}

// String is the stretch as an address and a command take it.
func (s Stretch) String() string {
	number := func(n float64) string {
		if math.IsInf(n, 0) {
			return ""
		}
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
	if s.Low == s.High {
		return number(s.Low)
	}
	return number(s.Low) + ".." + number(s.High)
}

// Holds reports whether a number lies in the stretch.
func (s Stretch) Holds(n float64) bool {
	return n >= s.Low && (n < s.High || n == s.High && (n == s.Low || math.IsInf(n, 1)))
}

// stretchLabel words a stretch, such as "30 to under 60 s". Its ends are never rounded, because
// they decide which records are counted.
func (f FieldInfo) stretchLabel(s Stretch) string {
	_, money := Currency(f.Unit)
	number := func(n float64) string {
		digits := -1
		if money && n != math.Trunc(n) && n*100 == math.Trunc(n*100) {
			digits = 2 // "$0.40" and not "$0.4"
		}
		return WithUnit(formatNumber(n, digits), f.Unit)
	}
	switch {
	case s.Low == s.High:
		return number(s.Low)
	case math.IsInf(s.Low, 0):
		return "under " + number(s.High)
	case math.IsInf(s.High, 0):
		return number(s.Low) + " or more"
	}
	low := number(s.Low)
	if !money && f.Unit != "%" { // the unit is said once
		low = formatNumber(s.Low, -1)
	}
	return low + " to under " + number(s.High)
}

// filterValue is the one way to write a value of a filter, and whether the field has it.
func (f FieldInfo) filterValue(v string) (string, bool) {
	switch {
	case v == "":
	case f.Kind == KindNumber:
		s, ok := ParseStretch(v)
		return s.String(), ok
	case f.Kind == KindTime:
		s, ok := parseSpan(v, f.zone)
		return s.String(), ok
	case f.Kind == KindDays:
		d, ok := f.parseOnDays(v)
		return d.String(), ok
	}
	return v, true
}

// span is the value of a filter on a time field. A person and an address write it in days or in
// moments: "2026-01-01..2026-01-31", "2026-01-31T09:30.." and "2026-01-31" for one day.
//
// A day is the one that a reader sees, so it goes by the clock of the collection, or by that of the
// record when there is none. A last day is included. A moment is the same everywhere, and a last
// moment is not included.
type span struct{ low, high edge }

type edge struct {
	t   time.Time // a day is midnight in UTC
	day bool
}

func (e edge) open() bool { return e.t.IsZero() }

// compare is -1 when the edge is before t, by days when it is a day.
func (e edge) compare(t time.Time) int {
	if e.day {
		y, m, d := t.Date()
		t = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return e.t.Compare(t)
}

func (s span) single() bool { return s.low == s.high }

func (s span) holds(t time.Time) bool {
	if !s.low.open() && s.low.compare(t) > 0 {
		return false
	}
	if s.high.open() {
		return true
	}
	c := s.high.compare(t)
	return c > 0 || c == 0 && (s.high.day || s.single())
}

func parseSpan(v string, zone *time.Location) (s span, ok bool) {
	in := Schema{Zone: zone}.place()
	read := func(v string) (edge, bool) {
		if v == "" {
			return edge{}, true
		}
		t, day, err := parseTime(v, in)
		if day {
			t = DayIn(t, time.UTC)
		}
		return edge{t.UTC(), day}, err == nil && !t.IsZero()
	}
	low, high, ranged := strings.Cut(strings.TrimSpace(v), "..")
	if !ranged {
		high = low // one day, or one moment
	}
	var fine bool
	if s.low, ok = read(low); ok {
		s.high, fine = read(high)
	}
	switch {
	case !ok || !fine || s.low.open() && s.high.open():
		return span{}, false
	case s.low.open() || s.high.open() || !ranged:
		return s, true
	}
	c := s.low.t.Compare(s.high.t)
	if s.low.day != s.high.day { // the rest of a day, or its beginning
		c = DayIn(s.low.in(in), time.UTC).Compare(DayIn(s.high.in(in), time.UTC))
	}
	return s, c < 0 || c == 0 && (s.high.day || s.low.day)
}

// in is the edge on the clock of a place. A day is the same everywhere.
func (e edge) in(zone *time.Location) time.Time {
	if e.day {
		return e.t
	}
	return e.t.In(zone)
}

func (e edge) String() string {
	switch {
	case e.open():
		return ""
	case e.day:
		return e.t.Format(time.DateOnly)
	}
	return e.t.Format(time.RFC3339Nano)
}

func (s span) String() string {
	if s.single() {
		return s.low.String()
	}
	return s.low.String() + ".." + s.high.String()
}

// label words it: "Dec 1 to Dec 31, 2026", "from Dec 31, 2026, 15:04 UTC", "until Dec 31, 2026".
func (s span) label(zone *time.Location) string {
	word := func(e edge) string {
		t := e.in(Schema{Zone: zone}.place())
		switch {
		case e.day:
			return t.Format("Jan 2, 2006")
		case t.Nanosecond() != 0:
			return t.Format("Jan 2, 2006, 15:04:05.999999999 MST")
		case t.Second() != 0:
			return t.Format("Jan 2, 2006, 15:04:05 MST")
		}
		return t.Format("Jan 2, 2006, 15:04 MST")
	}
	last := "before "
	if s.high.day {
		last = "until "
	}
	switch {
	case s.single():
		return word(s.low)
	case s.high.open():
		return "from " + word(s.low)
	case s.low.open():
		return last + word(s.high)
	case s.low.day && s.high.day && s.low.t.Year() == s.high.t.Year():
		return s.low.t.Format("Jan 2") + " to " + word(s.high)
	case s.high.day:
		return word(s.low) + " to " + word(s.high)
	}
	return word(s.low) + " to " + last + word(s.high)
}

// Moments is the value of a filter on a time field: from low and before high. A zero time is open.
func Moments(low, high time.Time) string {
	return span{edge{low.UTC(), false}, edge{high.UTC(), false}}.String()
}

// WholeDays is the value of a filter on a time field: from the day of first to the day of last, both
// included, as their own clocks tell. A zero time is open.
func WholeDays(first, last time.Time) string {
	day := func(t time.Time) edge {
		if t.IsZero() {
			return edge{}
		}
		y, m, d := t.Date()
		return edge{time.Date(y, m, d, 0, 0, 0, 0, time.UTC), true}
	}
	return span{day(first), day(last)}.String()
}

// test is a filter that is ready to be asked about many records.
type test struct {
	Filter
	at        int // of the field
	stretches []Stretch
	spans     []span // of a time
	days      []onDays
}

// tests prepares filters. Those without a value and those on a field that is not there let
// every record through.
func (s Schema) tests(filters []Filter) []test {
	var out []test
	for _, f := range filters {
		field, at, ok := s.Field(f.Key)
		if !ok || len(f.Values) == 0 {
			continue
		}
		t := test{Filter: f, at: at}
		if field.Kind == KindNumber {
			for _, v := range f.Values {
				if x, ok := ParseStretch(v); ok {
					t.stretches = append(t.stretches, x)
				}
			}
		}
		if field.Kind == KindTime {
			for _, v := range f.Values {
				if x, ok := parseSpan(v, field.zone); ok {
					t.spans = append(t.spans, x)
				}
			}
		}
		if field.Kind == KindDays {
			for _, v := range f.Values {
				if x, ok := field.parseOnDays(v); ok {
					t.days = append(t.days, x)
				}
			}
		}
		out = append(out, t)
	}
	return out
}

func (t test) passes(c Cell) bool {
	hit := c.Missing && slices.Contains(t.Values, "")
	for _, v := range c.Values {
		hit = hit || slices.Contains(t.Values, v.Value)
	}
	if !c.Missing {
		hit = hit || slices.ContainsFunc(t.stretches, func(s Stretch) bool { return s.Holds(c.Number) }) ||
			slices.ContainsFunc(t.spans, func(s span) bool { return s.holds(c.Time) }) ||
			slices.ContainsFunc(t.days, func(d onDays) bool { return d.holds(c.Days) })
	}
	return hit != t.Not
}
