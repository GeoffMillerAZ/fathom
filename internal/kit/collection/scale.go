// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Limit is where a number on a scale begins to ask for attention.
type Limit struct {
	At    float64
	Below bool   // what is less than At asks for attention, and not what is At or more
	Name  string // what such a number is called: "Slow"
}

// Over is whether a number asks for attention.
func (l *Limit) Over(v float64) bool { return l != nil && (v < l.At) == l.Below }

// stretch is the filter for the numbers that ask for attention.
func (l *Limit) stretch() Stretch {
	if l.Below {
		return Stretch{math.Inf(-1), l.At}
	}
	return Stretch{l.At, math.Inf(1)}
}

// OnScale draws the numbers of this field on one scale that all rows share, so that the eye compares them.
// A scale with a wide range counts in steps of ten times the one before, and the head of the column says so
// with its marks.
func (f Field[T]) OnScale() Field[T] { f.info.Scaled = true; return f }

// WarnFrom draws a limit on the scale. A number that is at the limit or above it asks for attention.
func (f Field[T]) WarnFrom(limit float64, name string) Field[T] {
	f.info.limits++
	f.info.Scaled, f.info.Limit = true, &Limit{At: limit, Name: name}
	return f
}

// WarnBelow draws a limit on the scale. A number below it asks for attention.
func (f Field[T]) WarnBelow(limit float64, name string) Field[T] {
	f.info.limits++
	f.info.Scaled, f.info.Limit = true, &Limit{At: limit, Below: true, Name: name}
	return f
}

// Usually draws where the number of each record usually is behind the one of now, such as the middle
// eighty of the last hundred. A number outside of it stands out, also when it is below the limit.
func (f Field[T]) Usually(between func(T) (low, high float64, known bool)) Field[T] {
	f.info.Scaled, f.info.Usual, f.usual = true, true, between
	return f
}

// Usual is where a number usually is.
type Usual struct{ Low, High float64 }

// Ruler is where the numbers of a column stand, from 0 to 1, the same for every row.
type Ruler struct {
	Low, High float64
	Tens      bool // each step is ten times the one before, and not as much more
	Ticks     []RulerTick
	Over      int    // how many records of the list are over the limit
	Filter    Filter // leads to them
}

// RulerTick is a number that the head of the column writes.
type RulerTick struct {
	At    float64
	Text  string
	Limit bool
}

// Place is where a number stands, from 0 to 1.
func (s Ruler) Place(v float64) float64 {
	low, high := s.Low, s.High
	if s.Tens {
		if v <= 0 {
			return 0
		}
		v, low, high = math.Log(v), math.Log(low), math.Log(high)
	}
	return min(max((v-low)/(high-low), 0), 1)
}

// scale finds the numbers of all records of the collection, so that a filter moves nothing.
func (l *look[T]) ruler(at int, matched []int32) Ruler {
	f := &l.c.cfg.Fields[at]
	low, high := math.Inf(1), math.Inf(-1)
	see := func(v float64) {
		if math.Abs(v) < 1e300 { // what has no end, such as "no upper limit", has no place on a scale
			low, high = min(low, v), max(high, v)
		}
	}
	for _, r := range l.items {
		if c := f.get(r); !c.Missing {
			see(c.Number)
		}
		if f.usual != nil {
			if a, b, ok := f.usual(r); ok {
				see(a)
				see(b)
			}
		}
	}
	if low > high {
		return Ruler{}
	}
	limit := f.info.Limit
	if limit != nil {
		see(limit.At)
	}
	s := newRuler(low, high, f.info)
	if limit != nil {
		for _, i := range matched {
			if c := f.get(l.items[i]); !c.Missing && limit.Over(c.Number) {
				s.Over++
			}
		}
		s.Filter = Filter{Key: f.info.Key, Values: []string{limit.stretch().String()}}
	}
	return s
}

func newRuler(low, high float64, f FieldInfo) Ruler {
	var s Ruler
	var ticks []float64
	if low > 0 && high/low >= 20 {
		s.Tens = true
		s.Low, s.High = roundDown(low*.95), roundUp(high*1.02)
		for v := math.Pow(10, math.Ceil(math.Log10(s.Low)-1e-9)); v <= s.High*(1+1e-9); v *= 10 {
			ticks = append(ticks, v)
		}
	} else {
		from := low
		if low > 0 && low <= .4*high {
			from = 0
		}
		if from >= 0 && from != 0 || high < 0 { // far from zero, so the marks say where it begins
			step := RoundSteps(0, high-low, 3)
			size := step[1] - step[0]
			for n := math.Floor(low/size + 1e-9); len(ticks) < 8; n++ { // whole steps, because a small one added to a huge number changes nothing
				if ticks = append(ticks, n*size); n*size >= high-size*1e-9 {
					break
				}
			}
			if f.Unit == "%" && high <= 100 && ticks[len(ticks)-1] > 100 {
				ticks[len(ticks)-1] = 100
			}
		} else {
			ticks = RoundSteps(from, high, 3)
		}
		s.Low, s.High = ticks[0], ticks[len(ticks)-1]
		if s.Low == s.High {
			s.High = s.Low + 1
		}
	}
	limited := func(v float64) bool { return f.Limit != nil && math.Abs(s.Place(v)-s.Place(f.Limit.At)) < 1e-9 }
	if f.Limit != nil && !slices.ContainsFunc(ticks, limited) {
		ticks = append(ticks, f.Limit.At)
		slices.Sort(ticks)
	}
	// The unit is said once: "10 ms, 100, 400". On a scale with two of them each number has its own, because one that
	// has no room is left out: "10 ms, 100 ms, 1 s, 10 s".
	units := map[string]bool{}
	for _, v := range ticks {
		if _, u, ok := strings.Cut(f.Amount(v), " "); ok && v != 0 {
			units[u] = true
		}
	}
	unit := ""
	for _, v := range ticks {
		text := f.Amount(v)
		if n, u, ok := strings.Cut(text, " "); ok && unit == u && len(units) < 2 && !strings.Contains(u, " ") {
			text = n
		} else if ok {
			unit = u
		}
		s.Ticks = append(s.Ticks, RulerTick{At: s.Place(v), Text: text, Limit: limited(v)})
	}
	return s
}

// roundDown and roundUp find the next of 1, 2, 5, 10, 20, 50 and so on.
func roundDown(v float64) float64 {
	unit := math.Pow(10, math.Floor(math.Log10(v)+1e-9))
	for _, m := range []float64{5, 2} {
		if m*unit <= v*(1+1e-9) {
			return m * unit
		}
	}
	return unit
}

func roundUp(v float64) float64 {
	unit := math.Pow(10, math.Floor(math.Log10(v)+1e-9))
	for _, m := range []float64{1, 2, 5} {
		if m*unit >= v*(1-1e-9) {
			return m * unit
		}
	}
	return 10 * unit
}

// RoundSteps returns round steps that cover everything from low to high and always hold zero, about
// as many as asked for. Bars start at zero, so a scale without it would lie.
func RoundSteps(low, high float64, about int) []float64 {
	low, high = min(low, 0), max(high, 0)
	if math.IsNaN(low+high) || math.IsInf(high-low, 0) || high-low < 1e-300 {
		return []float64{0, 1}
	}
	raw := (high - low) / float64(max(about, 1))
	unit := math.Pow(10, math.Floor(math.Log10(raw)))
	step := 10 * unit
	for _, m := range []float64{1, 2, 2.5, 5} {
		if m*unit >= raw*.8 { // one step more is better than a fifth of the picture left empty
			step = m * unit
			break
		}
	}
	return Multiples(low, high, step)
}

// Multiples returns every multiple of step from the last one at or below low to the first one at or above high.
func Multiples(low, high, step float64) []float64 {
	first, last := math.Floor(low/step+1e-9), math.Ceil(high/step-1e-9)
	steps := make([]float64, 0, int(last-first)+1)
	for i := first; i <= last; i++ {
		steps = append(steps, i*step)
	}
	return steps
}

// Amount writes a number with the unit of the field, as short as it can be: "1 s" for 1000 ms.
func (f FieldInfo) Amount(v float64) string {
	if text, ok := Lasting(v, f.Unit); ok {
		return text
	}
	return WithUnit(Amount(v), f.Unit)
}

// ScaleText says what a scale shows about a number, for somebody who does not see it:
// "above 400 ms, which is slow. Usually 180 to 220 ms". It is empty when there is nothing to say.
func (f FieldInfo) ScaleText(c Cell) string {
	if c.Missing {
		return ""
	}
	var said []string
	if f.Limit.Over(c.Number) {
		said = append(said, f.LimitText())
	}
	if c.Usual != nil {
		if c.Usual.Low == c.Usual.High {
			said = append(said, "Usually "+f.Amount(c.Usual.Low))
		} else {
			said = append(said, fmt.Sprintf("Usually %s to %s", f.Amount(c.Usual.Low), f.Amount(c.Usual.High)))
		}
	}
	return strings.Join(said, ". ")
}

// LimitText is the limit in words: "Slow from 400 ms" or "Missed below 99.9%".
func (f FieldInfo) LimitText() string {
	if f.Limit == nil {
		return ""
	}
	return f.Limit.Name + map[bool]string{false: " from ", true: " below "}[f.Limit.Below] + f.Amount(f.Limit.At)
}
