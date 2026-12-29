// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"math"
	"strconv"
	"strings"
)

var seconds = map[string]float64{
	"ns": 1e-9, "µs": 1e-6, "us": 1e-6, "ms": 1e-3, "s": 1, "sec": 1, "seconds": 1, "min": 60, "minutes": 60, "h": 3600, "hours": 3600,
}

// Seconds is how many seconds one of this unit has. ok is false when it is not a unit of time.
func Seconds(unit string) (size float64, ok bool) { size, ok = seconds[unit]; return size, ok }

// Lasting writes a length of time the way a person reads it, such as "3 min 5 s" for 185 and "s". ok is
// false when the unit is not one of time.
func Lasting(v float64, unit string) (text string, ok bool) {
	size, ok := seconds[unit]
	switch {
	case !ok:
		return "", false
	case v < 0:
		return "-" + duration(-v*size), true
	}
	return duration(v * size), true
}

func duration(s float64) string {
	part := func(whole float64, unit string, rest float64, small string) string {
		text := Amount(whole) + " " + unit
		if rest > 0 {
			text += " " + Amount(rest) + " " + small
		}
		return text
	}
	split := func(total, size float64) (whole, rest float64) {
		whole = math.Floor(total / size)
		return whole, total - whole*size
	}
	switch {
	case s == 0:
		return "0 s"
	case s < 0.9995e-6:
		return short(s*1e9) + " ns"
	case s < 0.9995e-3:
		return short(s*1e6) + " µs"
	case s < 0.9995:
		return short(s*1e3) + " ms"
	case s < 59.95:
		return short(s) + " s"
	case s < 3599.5:
		whole, rest := split(math.Round(s), 60)
		return part(whole, "min", rest, "s")
	case s < 48*3600-30:
		whole, rest := split(math.Round(s/60), 60)
		return part(whole, "h", rest, "min")
	}
	whole, rest := split(math.Round(s/3600), 24)
	if whole >= 100 {
		rest = 0
	}
	return part(whole, "days", rest, "h")
}

// short keeps three digits below ten and one decimal below a hundred.
func short(v float64) string {
	switch {
	case v < 9.995:
		return trimmed(v, 2)
	case v < 99.95:
		return trimmed(v, 1)
	}
	return Amount(math.Round(v))
}

func trimmed(v float64, places int) string {
	s := strconv.FormatFloat(v, 'f', places, 64)
	return strings.TrimRight(strings.TrimRight(s, "0"), ".")
}
