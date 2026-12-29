// Copied from app-kit. Return a fix with: slipstock back app-kit

package evidence

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Readings are numbers that somebody read, each with its time. A picture then puts them beside what happened,
// and says where nothing was read. Numbers that are only in an excerpt are words to it.
type Readings struct {
	What   string    `json:"what"`            // "Open connections"
	Unit   string    `json:"unit,omitempty"`  // "ms", or nothing for a plain number
	Every  Every     `json:"every,omitempty"` // How often it was read. Without it no two of them are joined.
	All    []Reading `json:"all"`
	Limits []Limit   `json:"limits,omitempty"`
}

// Reading is one number and when it was read.
type Reading struct {
	At time.Time `json:"at"`
	V  float64   `json:"v"`
}

// Limit is what a number should stay below, for as long as it was in force. The zero time is always.
type Limit struct {
	Name string    `json:"name"` // "The limit"
	V    float64   `json:"v"`
	From time.Time `json:"from,omitzero"`
	To   time.Time `json:"to,omitzero"`
}

// Every is a length of time that a file has as "5m" and not as a number.
type Every time.Duration

// String leaves out what is zero at the end: "5m" and "1h", and not "5m0s".
func (e Every) String() string {
	s := time.Duration(e).String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}
	return s
}

func (e Every) MarshalText() ([]byte, error) { return []byte(e.String()), nil }

func (e *Every) UnmarshalText(text []byte) error {
	d, err := time.ParseDuration(string(text))
	if err != nil {
		return fmt.Errorf("%q is no length of time, such as 5m or 1h30m", text)
	}
	*e = Every(d)
	return nil
}

// Words are the exact words of a piece, and its readings as text when it has no excerpt.
func (p Piece) Words() string {
	if p.Excerpt != "" || p.Readings == nil {
		return p.Excerpt
	}
	return p.Readings.Text()
}

// Text writes the readings with their times, one on a line, or six when there are many.
func (r Readings) Text() string {
	all := slices.Clone(r.All)
	slices.SortStableFunc(all, func(a, b Reading) int { return a.At.Compare(b.At) })
	layout, row := "15:04", 1
	if n := len(all); n > 0 {
		if first, last := all[0].At, all[n-1].At; first.YearDay() != last.YearDay() || first.Year() != last.Year() {
			layout = "2006-01-02 15:04"
		}
		if slices.ContainsFunc(all, func(x Reading) bool { return x.At.Second() != 0 }) {
			layout += ":05"
		}
		if n > 8 {
			row = 6
		}
	}
	wide := 0
	for _, x := range all {
		wide = max(wide, len(number(x.V)))
	}
	var b strings.Builder
	for i, x := range all {
		switch {
		case i == 0:
		case i%row == 0:
			b.WriteString("\n")
		default:
			b.WriteString("    ")
		}
		fmt.Fprintf(&b, "%s  %*s", x.At.Format(layout), wide, number(x.V))
	}
	if r.Unit != "" {
		b.WriteString("\n(" + r.Unit + ")")
	}
	return b.String()
}

func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

func (r Readings) check(id string) error {
	var errs []error
	if strings.TrimSpace(r.What) == "" {
		errs = append(errs, fmt.Errorf("The readings of evidence %q do not say what was read", id))
	}
	if r.Every < 0 {
		errs = append(errs, fmt.Errorf("The readings of evidence %q cannot be %s apart", id, r.Every))
	}
	for _, x := range r.All {
		if x.At.IsZero() || math.IsNaN(x.V) || math.IsInf(x.V, 0) {
			errs = append(errs, fmt.Errorf("A reading of evidence %q has no time or no number", id))
			break
		}
	}
	for _, l := range r.Limits {
		if !l.To.IsZero() && l.To.Before(l.From) {
			errs = append(errs, fmt.Errorf("The limit %q of evidence %q ends before it begins", cmp.Or(l.Name, number(l.V)), id))
		}
	}
	return errors.Join(errs...)
}
