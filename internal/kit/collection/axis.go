// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/clock"
)

// Axis is the range of time a timeline draws.
type Axis struct{ From, To time.Time }

// Tick is one labeled mark on an axis.
type Tick struct {
	At    time.Time
	Label string
}

// Axis covers the date filter, or every dated row when there is none.
func (res Result) Axis() Axis {
	from, to := res.Query.From, res.Query.To
	var lo, hi time.Time
	for _, r := range res.Rows {
		if r.Start.IsZero() {
			continue
		}
		if lo.IsZero() || r.Start.Before(lo) {
			lo = r.Start
		}
		if r.End.After(hi) {
			hi = r.End
		}
	}
	if from.IsZero() {
		from = lo
	}
	if to.IsZero() {
		to = hi
	}
	if !to.After(from) {
		from, to = from.Add(-30*time.Minute), from.Add(30*time.Minute)
	}
	pad := to.Sub(from) / 50
	if res.Query.From.IsZero() {
		from = from.Add(-pad)
	}
	if res.Query.To.IsZero() {
		to = to.Add(pad)
	}
	return Axis{from, to}
}

// At places a time between 0 and 1. Times outside the axis sit on its edge.
func (a Axis) At(t time.Time) float64 {
	return min(max(float64(t.Sub(a.From))/float64(a.To.Sub(a.From)), 0), 1)
}

// Ticks picks a step people count in, landing on its natural boundaries, and
// returns about most marks.
func (a Axis) Ticks(most int) []Tick {
	total := a.To.Sub(a.From)
	for _, x := range []struct {
		step   time.Duration
		layout string
	}{
		{time.Second, "15:04:05"},
		{5 * time.Second, "15:04:05"},
		{15 * time.Second, "15:04:05"},
		{time.Minute, "15:04"},
		{5 * time.Minute, "15:04"},
		{10 * time.Minute, "15:04"},
		{15 * time.Minute, "15:04"},
		{30 * time.Minute, "15:04"},
		{time.Hour, "15:04"},
		{3 * time.Hour, "15:04"},
		{6 * time.Hour, "15:04"},
		{12 * time.Hour, "15:04"},
	} {
		if total/x.step > time.Duration(most) {
			continue
		}
		y, m, d := a.From.Date()
		t := clock.Midnight(y, m, d, a.From.Location())
		var out []Tick
		// Over more than a day, midnight says which day it starts.
		days := a.From.YearDay() != a.To.YearDay() || a.From.Year() != a.To.Year()
		if behind := a.From.Sub(t); behind > 0 {
			t = t.Add(behind / x.step * x.step)
		}
		for ; !t.After(a.To); t = t.Add(x.step) {
			if !t.Before(a.From) {
				layout := x.layout
				if days && t.Hour() == 0 && t.Minute() == 0 && t.Second() == 0 {
					layout = "Jan 2"
				}
				out = append(out, Tick{t, t.Format(layout)})
			}
		}
		return out
	}
	y, m, d := a.From.Date()
	for _, days := range []int{1, 2, 7, 14} {
		if total/(time.Duration(days)*24*time.Hour) > time.Duration(most) {
			continue
		}
		var out []Tick
		for day := d + 1; ; day += days {
			t := clock.Midnight(y, m, day, a.From.Location())
			if t.After(a.To) {
				break
			}
			out = append(out, Tick{t, t.Format("Jan 2")})
		}
		return out
	}
	for _, months := range []int{1, 3, 6, 12, 60, 120} {
		if int(total.Hours()/24/30)/months > most {
			continue
		}
		layout := "Jan 2006"
		if months >= 12 {
			layout = "2006"
		}
		first, year := 1, y
		if months < 12 {
			first = (int(m)-1)/months*months + 1
		} else {
			year = y / (months / 12) * (months / 12)
		}
		start := time.Date(year, time.Month(first), 1, 0, 0, 0, 0, a.From.Location())
		var out []Tick
		for t := start; !t.After(a.To); t = t.AddDate(0, months, 0) {
			if !t.Before(a.From) {
				out = append(out, Tick{t, t.Format(layout)})
			}
		}
		return out
	}
	return nil
}

// MarkTone colors a record on a timeline: by its own tone, or else by its first
// toned category, leaving out the field that already separates the lanes. The choice has the
// label and the meaning of that category.
func (s Schema) MarkTone(r Row, except string) Choice {
	if r.Tone != ToneNone {
		return Choice{Tone: r.Tone}
	}
	for i, f := range s.Fields {
		if f.Kind != KindCategory || f.Key == except || r.Cells[i].Missing {
			continue
		}
		if c := r.Cells[i].Values[0]; c.Tone != ToneNone {
			return c
		}
	}
	return Choice{}
}

// Span writes a length of time the way a person reads it, such as "3 min 5 s".
func Span(d time.Duration) string {
	text, _ := Lasting(d.Seconds(), "s")
	return text
}
