// Copied from app-kit. Return a fix with: slipstock back app-kit

package verdict

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Tally is how many parts of a group are in each state. The zero Tally is a group with
// nothing in it.
type Tally struct {
	Fail          int `json:"fail"`
	Unknown       int `json:"unknown"`
	Warn          int `json:"warn"`
	Excepted      int `json:"excepted"`
	Pass          int `json:"pass"`
	NotApplicable int `json:"not_applicable"`
}

// Count adds up how each part stands at a moment, which is usually time.Now(). It takes a
// list of [Verdict], of [Named], or of any type of your own that has a Verdict embedded.
func Count[T interface{ AsOf(time.Time) Verdict }](now time.Time, parts []T) Tally {
	var t Tally
	for _, p := range parts {
		t.AddState(p.AsOf(now).State)
	}
	return t
}

// Add counts one more part, as it stands at a moment.
func (t *Tally) Add(now time.Time, v Verdict) { t.AddState(v.AsOf(now).State) }

// AddState counts one more part that was worked out just now and has no time of its own. Use
// [Tally.Add] for a stored answer, because its state says only how it was then.
func (t *Tally) AddState(s State) {
	switch s {
	case Fail:
		t.Fail++
	case Warn:
		t.Warn++
	case Excepted:
		t.Excepted++
	case Pass:
		t.Pass++
	case NotApplicable:
		t.NotApplicable++
	default:
		t.Unknown++
	}
}

// Together adds up groups. A group with nothing in it counts as one part that is not known,
// because adding it to others must not hide that nobody looked.
func Together(groups ...Tally) Tally {
	var all Tally
	for _, t := range groups {
		if t == (Tally{}) {
			t.Unknown = 1
		}
		all.Fail += t.Fail
		all.Unknown += t.Unknown
		all.Warn += t.Warn
		all.Excepted += t.Excepted
		all.Pass += t.Pass
		all.NotApplicable += t.NotApplicable
	}
	return all
}

// State is the state of the whole group. A failure wins, then what is not known, then a
// warning, then an exception. It is Pass only when everything that applies passes, and at
// least one thing does. A group with nothing in it is Unknown.
func (t Tally) State() State {
	switch {
	case t.Fail > 0:
		return Fail
	case t.Unknown > 0:
		return Unknown
	case t.Warn > 0:
		return Warn
	case t.Excepted > 0:
		return Excepted
	case t.Pass > 0:
		return Pass
	case t.NotApplicable > 0:
		return NotApplicable
	}
	return Unknown
}

// Applies is how many parts there are without those that do not apply.
func (t Tally) Applies() int { return t.Fail + t.Unknown + t.Warn + t.Excepted + t.Pass }

// Passing is the first half of the count: "41 of 44 pass". It always names the whole, so
// that nobody reads a share without its size.
func (t Tally) Passing() string {
	switch n := t.Applies(); {
	case n == 0 && t.NotApplicable == 0:
		return "Nothing was checked"
	case n == 0:
		return aside(t.NotApplicable)
	case t.Pass == 1:
		return "1 of " + number(n) + " passes"
	default:
		return number(t.Pass) + " of " + number(n) + " pass"
	}
}

// Others is the second half: "2 fail, 1 not known". It is empty when everything passes.
func (t Tally) Others() string {
	var parts []string
	add := func(n int, one, many string) {
		if n == 1 {
			parts = append(parts, "1 "+one)
		} else if n > 1 {
			parts = append(parts, number(n)+" "+many)
		}
	}
	add(t.Fail, "fails", "fail")
	add(t.Unknown, "not known", "not known")
	add(t.Warn, "warning", "warnings")
	add(t.Excepted, "excepted", "excepted")
	if t.NotApplicable > 0 && t.Applies() > 0 {
		parts = append(parts, aside(t.NotApplicable))
	}
	return strings.Join(parts, ", ")
}

func aside(n int) string {
	if n == 1 {
		return "1 does not apply"
	}
	return number(n) + " do not apply"
}

// Says is the whole count: "41 of 44 pass, 2 fail, 1 not known".
func (t Tally) Says() string {
	if rest := t.Others(); rest != "" {
		return t.Passing() + ", " + rest
	}
	return t.Passing()
}

func number(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = fmt.Sprintf("%s,%s", s[:i], s[i:])
	}
	return s
}
