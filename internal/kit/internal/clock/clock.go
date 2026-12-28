// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package clock says at which moment a clock on a wall shows a time, also on the days on which it is
// turned. In Santiago, Havana and Beirut a day of spring begins at one o'clock.
package clock

import "time"

// Midnight is the first moment of a day in a zone. The day and the month may be outside of their
// range, as in time.Date.
func Midnight(y int, m time.Month, d int, in *time.Location) time.Time {
	return Wall(y, m, d, 0, 0, 0, 0, in)
}

// IsMidnight reports whether a day begins at t, by the clock of t itself.
func IsMidnight(t time.Time) bool {
	y, m, d := t.Date()
	return t.Equal(Midnight(y, m, d, t.Location()))
}

// Wall is the first moment at which a clock in the zone shows this date and time. When
// the clocks skip it, that is the moment they jump. time.Date leaves both cases open,
// and slots that touch each other need one answer.
func Wall(y int, m time.Month, d, hour, minute, sec, nsec int, in *time.Location) time.Time {
	shown := time.Date(y, m, d, hour, minute, sec, nsec, time.UTC)
	near := time.Date(y, m, d, hour, minute, sec, nsec, in)
	from, to := near.ZoneBounds()
	offset := func(t time.Time) time.Duration {
		_, seconds := t.Zone()
		return time.Duration(seconds) * time.Second
	}
	offsets := []time.Duration{offset(near)}
	for _, change := range []time.Time{from, to} {
		if change.IsZero() {
			continue
		}
		before, after := offset(change.Add(-1)), offset(change)
		if clock := shown.Sub(change); after > before && clock >= before && clock < after {
			return change.In(in) // skipped
		}
		offsets = append(offsets, before, after)
	}
	first := near
	for _, o := range offsets {
		if t := shown.Add(-o).In(in); offset(t) == o && t.Before(first) {
			first = t
		}
	}
	return first
}
