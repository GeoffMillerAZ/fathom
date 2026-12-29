// Copied from app-kit. Return a fix with: slipstock back app-kit

package evidence

import (
	"slices"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/verdict"
)

// Standing says in one word how well the evidence of one thing holds. "" says that it has none and needs none.
type Standing string

const (
	Refuted   Standing = "refuted"   // a check says that it is not so
	Absent    Standing = "absent"    // it needs evidence, and none is recorded
	Unchecked Standing = "unchecked" // there is some, and nobody can check any of it
	Outdated  Standing = "outdated"  // a check is too old, or nobody ran it
	Allowed   Standing = "allowed"   // a check fails, and a person allows that until a date
	Warns     Standing = "warns"     // no check fails, and one gives a warning
	Gaps      Standing = "gaps"      // no check fails, and a piece says what it does not cover
	Checkable Standing = "checkable" // somebody can look at it, and nothing in it was a check
	Holds     Standing = "holds"     // no check fails, and none is too old
)

type standing struct{ label, tone, means string }

// The order is worst first, which is the order to sort by.
var standings = []Standing{Refuted, Absent, Unchecked, Outdated, Allowed, Warns, Gaps, Checkable, Holds}

var standingWords = map[Standing]standing{
	Refuted:   {"A check fails", "danger", "A check of it fails, and that answer is not too old to rely on."},
	Absent:    {"No evidence", "caution", "What it says about itself needs evidence, and none is recorded."},
	Unchecked: {"Nobody can check it", "caution", "Evidence is named, but without an address to open or a command to run."},
	Outdated:  {"Not known now", "unknown", "The last answer of a check is too old to rely on, or nobody ran it."},
	Allowed:   {"A failure is allowed", "info", "A check fails, and a person allows that until a date. After that date it is a failure again."},
	Warns:     {"A check warns", "caution", "No check of it fails, and at least one gives a warning."},
	Gaps:      {"Checks pass, with gaps", "info", "No check of it fails. The evidence says itself what it does not cover."},
	Checkable: {"Can be checked", "info", "There is evidence that a person can open or read again. No check says how it stands."},
	Holds:     {"Checks pass", "positive", "No check of it fails, and none is too old to rely on."},
}

// Standings lists all of them, the worst first.
func Standings() []Standing { return slices.Clone(standings) }

func (s Standing) Label() string { return standingWords[s].label } // in words for a person
func (s Standing) Tone() string  { return standingWords[s].tone }  // one of the tones of the kit
func (s Standing) Means() string { return standingWords[s].means } // for a person who asks

// Enough reports whether it is what a claim can rest on.
func (s Standing) Enough() bool { return s == Warns || s == Gaps || s == Checkable || s == Holds }

// State is what it says about the thing itself, to add it up with others. Evidence that is there and was never a check
// is not known yet: somebody has to look.
func (s Standing) State() verdict.State {
	switch s {
	case Holds:
		return verdict.Pass
	case Refuted:
		return verdict.Fail
	case Allowed:
		return verdict.Excepted
	case Warns, Gaps:
		return verdict.Warn
	}
	return verdict.Unknown
}

// Stands says how the evidence of one thing holds at a moment, which is usually time.Now(). needed is whether what
// the thing says about itself needs evidence, as "Proven" does and "Proposed" does not.
func Stands(all []Piece, needed bool, now time.Time) Standing {
	if len(all) == 0 {
		if needed {
			return Absent
		}
		return ""
	}
	tally, checkable := checks(all, now), slices.ContainsFunc(all, func(p Piece) bool { return way(all, p) != Lost })
	switch {
	case tally.Fail > 0:
		return Refuted
	case !checkable:
		return Unchecked
	case tally.Unknown > 0:
		return Outdated
	case tally.Excepted > 0:
		return Allowed
	case tally.Warn > 0:
		return Warns
	case tally.Pass > 0:
		if slices.ContainsFunc(all, func(p Piece) bool { return p.Lacks != "" }) {
			return Gaps
		}
		return Holds
	}
	return Checkable
}

func checks(all []Piece, now time.Time) (t verdict.Tally) {
	for _, p := range all {
		if p.Verdict != nil {
			t.AddState(p.Verdict.AsOf(now).State)
		}
	}
	return t
}

// Sum is a sentence or two on all evidence of one thing: how its checks came out, and of several pieces how many a
// person can check. It is empty when one piece says it all.
func Sum(all []Piece, now time.Time) string {
	var out []string
	if t := checks(all, now); t != (verdict.Tally{}) {
		out = append(out, "Checks: "+t.Says()+".")
	}
	if len(all) > 1 {
		s := Support{For: len(all)}
		for _, p := range all {
			s.count(all, p)
		}
		out = append(out, s.Checks()+".")
	}
	return strings.Join(out, " ")
}
