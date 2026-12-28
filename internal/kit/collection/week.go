// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"fmt"
	"iter"
	"strconv"
	"strings"
	"time"
)

// Week is a part of the week: some of its days, some hours of the day, or both. The zero Week is all
// of it. Two of them can be compared with ==.
type Week struct {
	days     uint8 // one bit for each day from Sunday, and none for every day
	from, to uint8 // whole hours, and both 0 for the whole day
}

const everyDay = 1<<7 - 1

// Hours is the time from one hour up to another, on these days or on all. When it ends before it
// begins, it goes on past midnight and belongs to the day on which it began.
func Hours(from, to int, days ...time.Weekday) (w Week) {
	if from, to = (from%24+24)%24, (to%24+24)%24; from != to {
		w.from, w.to = uint8(from), uint8(to)
	}
	for _, d := range days {
		w.days |= 1 << (d % 7)
	}
	return w.tidy()
}

func (w Week) tidy() Week {
	if w.days == everyDay {
		w.days = 0
	}
	return w
}

// Days are whole days of the week.
func Days(days ...time.Weekday) Week { return Hours(0, 0, days...) }

// Holds reports whether a moment lies in it, by the clock of that moment.
func (w Week) Holds(t time.Time) bool {
	day, hour := t.Weekday(), uint8(t.Hour())
	switch {
	case w.from < w.to && (hour < w.from || hour >= w.to):
		return false
	case w.from > w.to && hour < w.to:
		day = (day + 6) % 7 // it began the evening before
	case w.from > w.to && hour < w.from:
		return false
	}
	return w.days == 0 || w.days>>day&1 == 1
}

// On is the part of it on one day of the calendar. It is false when that is empty, and when it is two
// stretches, such as Monday in "22-10".
func (w Week) On(day time.Weekday) (Week, bool) {
	before := (day + 6) % 7
	has := func(d time.Weekday) bool { return w.days == 0 || w.days>>d&1 == 1 }
	switch late := has(day); {
	case w.from <= w.to:
		return Hours(int(w.from), int(w.to), day), late
	case w.to == 0 || !has(before):
		return Hours(int(w.from), 0, day), late
	default: // the evening before goes on until w.to
		return Hours(0, int(w.to), day), !late
	}
}

// each gives the runs of days, from Monday.
func (w Week) each() iter.Seq2[time.Weekday, time.Weekday] {
	return func(yield func(first, last time.Weekday) bool) {
		has := func(i int) bool { return i < 7 && w.days>>((i+1)%7)&1 == 1 }
		for i := 0; i < 7; i++ {
			if first := i; has(i) {
				for has(i + 1) {
					i++
				}
				if !yield(time.Weekday((first+1)%7), time.Weekday((i+1)%7)) {
					return
				}
			}
		}
	}
}

// String is what [ParseWeek] reads: "mon-fri 09-17".
func (w Week) String() string {
	short := func(d time.Weekday) string { return strings.ToLower(d.String()[:3]) }
	var days []string
	for a, b := range w.each() {
		if days = append(days, short(a)); a != b {
			days[len(days)-1] += "-" + short(b)
		}
	}
	out := strings.Join(days, ",")
	if w.from != w.to {
		out = strings.TrimSpace(fmt.Sprintf("%s %02d-%02d", out, w.from, w.to))
	}
	return out
}

// Text says it to a person: "Monday to Friday, 09:00 to 17:00".
func (w Week) Text() string {
	var days []string
	for a, b := range w.each() {
		switch (b - a + 7) % 7 {
		case 0:
			days = append(days, a.String())
		case 1:
			days = append(days, a.String(), b.String())
		default:
			days = append(days, a.String()+" to "+b.String())
		}
	}
	out := strings.Join(days, ", ")
	if n := len(days); n > 1 {
		out = and(days)
	}
	if w.from != w.to {
		hours := fmt.Sprintf("%02d:00 to %02d:00", w.from, w.to)
		if out == "" {
			return hours
		}
		out += ", " + hours
	}
	return out
}

// ParseWeek reads days and hours as a person types them: "tue", "mon-fri 9-17", "sat,sun",
// "weekend" or "22-06". An hour alone is that hour.
func ParseWeek(s string) (w Week, err error) {
	bad := func(part string) (Week, error) {
		return Week{}, fmt.Errorf("%q is no part of a week. Write days and hours, such as \"tue\", \"mon-fri 9-17\" or \"22-06\"", part)
	}
	timed := false
	for _, part := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ' ' || r == ',' }) {
		a, b, ranged := strings.Cut(part, "-")
		switch part {
		case "weekend":
			a, b, ranged = "sat", "sun", true
		case "weekdays":
			a, b, ranged = "mon", "fri", true
		}
		if first, ok := weekday(a); ok {
			last := first
			if ranged {
				if last, ok = weekday(b); !ok {
					return bad(part)
				}
			}
			for d := first; ; d = (d + 1) % 7 {
				if w.days |= 1 << d; d == last {
					break
				}
			}
			continue
		}
		from, ok := hour(a)
		to := from + 1
		if ok && ranged {
			to, ok = hour(b)
		}
		if !ok || timed || from == 24 || from == to%24 && ranged && to != 24 {
			return bad(part)
		}
		timed = true
		at := Hours(from, to)
		w.from, w.to = at.from, at.to
	}
	return w.tidy(), nil
}

func weekday(s string) (time.Weekday, bool) {
	if len(s) < 3 {
		return 0, false
	}
	for d := range time.Saturday + 1 {
		if strings.HasPrefix(strings.ToLower(d.String()), s) {
			return d, true
		}
	}
	return 0, false
}

func hour(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimSuffix(s, ":00"))
	return n, err == nil && n >= 0 && n <= 24
}

// Zone is where the times of records are told, and whether they disagree about that. Then it is UTC,
// and not the place of whichever record comes first.
func Zone(times iter.Seq[time.Time]) (at *time.Location, mixed bool) {
	for t := range times {
		if t.IsZero() {
			continue
		}
		switch here := t.Location(); {
		case at == nil:
			at = here
		case here == at:
		case here.String() != at.String():
			return time.UTC, true
		case at.String() == "" || at.String() == "Local": // without a name only the distance to UTC tells
			_, a := t.Zone()
			if _, b := t.In(at).Zone(); a != b {
				return time.UTC, true
			}
		}
	}
	if at == nil {
		at = time.UTC
	}
	return at, false
}
