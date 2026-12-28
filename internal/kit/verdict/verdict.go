// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package verdict says how something stands, and what several answers add up to.
//
// Its one rule is that a missing answer never looks like a good one. The zero [Verdict] is
// not known. An answer that is older than it said it would stay good is not known either, and
// it still says what it was. An exception ends on its date, and then the failure is back. A
// group passes only when everything in it that applies was looked at and passes.
//
// Say what should have been checked with [Expect], so that a check nobody ran is counted
// too. Then add up with [Count].
package verdict

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// State is the answer in one word. The zero value is Unknown.
type State uint8

const (
	Unknown       State = iota // nobody looked, looking failed, or the answer is too old
	Pass                       // looked at, and as it should be
	Warn                       // looked at, and it needs attention but stops nothing
	Fail                       // looked at, and not as it should be
	Excepted                   // it fails, and a person allows that until a date
	NotApplicable              // there is nothing here to look at
)

type words struct{ code, label, past, tone string }

// The order is worst first: the first state found in a group is the group's own.
var order = []State{Fail, Unknown, Warn, Excepted, Pass, NotApplicable}

var said = map[State]words{
	Unknown:       {"unknown", "Not known", "Was not known", "unknown"},
	Pass:          {"pass", "Pass", "Passed", "positive"},
	Warn:          {"warn", "Warning", "Had a warning", "caution"},
	Fail:          {"fail", "Fail", "Failed", "danger"},
	Excepted:      {"excepted", "Excepted", "Was excepted", "info"},
	NotApplicable: {"not-applicable", "Does not apply", "Did not apply", "muted"},
}

func (s State) words() words {
	if w, ok := said[s]; ok {
		return w
	}
	return said[Unknown]
}

// States lists every state, worst first. That is the order to sort and to add up in.
func States() []State { return slices.Clone(order) }

// Compare sorts the worst first.
func Compare(a, b State) int { return a.place() - b.place() }

func (s State) place() int {
	if i := slices.Index(order, s); i >= 0 {
		return i
	}
	return Unknown.place()
}

// Label is the state in words for a person: "Not known".
func (s State) Label() string { return s.words().label }

// Past is the label of what was so then, at the beginning of a sentence: "Passed".
func (s State) Past() string { return s.words().past }

// Means says what the state is, for a person who asks.
func (s State) Means() string {
	switch s {
	case Pass:
		return "Somebody or something looked, and it is as it should be."
	case Warn:
		return "It was looked at and needs attention. It stops nothing yet."
	case Fail:
		return "It was looked at, and it is not as it should be."
	case Excepted:
		return "It fails, and a person allows that until a date. After that date it is a failure again."
	case NotApplicable:
		return "There is nothing here to look at, so it counts neither for nor against."
	}
	return "Nobody looked, looking failed, or the answer is too old to count. It never counts as a pass."
}

// String is the label inside a sentence: "not known".
func (s State) String() string { return strings.ToLower(s.Label()) }

// Code is the word for files, addresses and programs: "unknown". It does not change.
func (s State) Code() string { return s.words().code }

// Tone names the emphasis that pages and terminals give the state: "danger". It is one of
// the kit's tones, so collection.Tone(s.Tone()) is valid.
func (s State) Tone() string { return s.words().tone }

// Parse reads a code. A word it does not know is an error, and the state is then Unknown.
func Parse(code string) (State, error) {
	codes := make([]string, len(order))
	for i, s := range order {
		if codes[i] = s.Code(); codes[i] == code {
			return s, nil
		}
	}
	return Unknown, fmt.Errorf("%q is not a verdict. Use one of: %s", code, strings.Join(codes, ", "))
}

// MarshalText writes the code.
func (s State) MarshalText() ([]byte, error) { return []byte(s.Code()), nil }

// UnmarshalText reads a code.
func (s *State) UnmarshalText(text []byte) (err error) {
	*s, err = Parse(string(text))
	return err
}

// Verdict is one answer about one thing: what was found, when, by whom, and how long that
// may be relied on. Fill in State, At and GoodUntil, and what helps the reader.
//
// The state of a stored verdict is what it was then. Read it through [Verdict.AsOf], which
// says how it stands now. [Count] does that by itself.
type Verdict struct {
	State  State  `json:"state"`
	Detail string `json:"detail,omitempty"` // what was found, as a sentence
	Remedy string `json:"remedy,omitempty"` // what to do about it

	At        time.Time `json:"at,omitzero"`         // when somebody looked
	By        string    `json:"by,omitempty"`        // who or what looked
	GoodUntil time.Time `json:"good_until,omitzero"` // when the answer is too old; [Always] for what cannot change

	Exception *Exception `json:"exception,omitempty"` // allows a failure for a while

	// AsOf fills in these two. Was is the state before the answer became too old, and Note
	// is what time did to it, as a sentence.
	Was  State  `json:"was,omitzero"`
	Note string `json:"note,omitempty"`
}

// Exception allows one failure until a date. It counts only when all three are filled in.
type Exception struct {
	Reason string    `json:"reason"`
	By     string    `json:"by"`    // the person who allows it
	Until  time.Time `json:"until"` // the moment it ends. For a whole last day, use the start of the next one
}

// Equal reports whether two are the same, by whom, why and until when.
func (e *Exception) Equal(o *Exception) bool {
	return (e == nil) == (o == nil) && (e == nil || e.Reason == o.Reason && e.By == o.By && e.Until.Equal(o.Until))
}

// Always is a GoodUntil for an answer about something that cannot change, such as the tests
// of one commit.
var Always = time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC)

// Clocks of two machines rarely agree to the second.
const skew = time.Minute

// AsOf says how the verdict stands at a moment, which is usually time.Now(). An answer that
// is too old, or does not say when it was found and how long it stays good, becomes Unknown.
// A failure with an exception is Excepted until the exception ends.
func (v Verdict) AsOf(now time.Time) Verdict {
	if v.State.words() == said[Unknown] {
		v.State = Unknown
		return v
	}
	when := func(t time.Time) string {
		if t = t.In(now.Location()); t.Year() != now.Year() {
			return t.Format("January 2, 2006 at 15:04")
		}
		return t.Format("January 2 at 15:04")
	}
	old := func(note string) Verdict {
		v.State, v.Was, v.Note = Unknown, v.State, note
		return v
	}
	// A time at midnight is how a date is written, so the clock is not told.
	ran := func() string {
		if h, m, s := v.At.Clock(); h+m+s+v.At.Nanosecond() == 0 {
			return strings.TrimSuffix(when(time.Date(v.At.Year(), v.At.Month(), v.At.Day(), 0, 0, 0, 0, now.Location())), " at 00:00")
		}
		return when(v.At)
	}
	past := v.State.words().past
	switch {
	case v.At.IsZero():
		return old(past + ", but it does not say when.")
	case v.At.After(now.Add(skew)):
		return old(fmt.Sprintf("%s on %s, which has not happened yet. One of the two clocks is wrong.", past, when(v.At)))
	case v.GoodUntil.IsZero():
		return old(fmt.Sprintf("%s on %s, and it does not say how long that stays good.", past, ran()))
	case now.After(v.GoodUntil):
		return old(fmt.Sprintf("%s on %s. That was good until %s.", past, ran(), when(v.GoodUntil)))
	}
	return v.excepted(now, when)
}

func (v Verdict) excepted(now time.Time, when func(time.Time) string) Verdict {
	if v.State != Fail && v.State != Excepted {
		return v
	}
	e, claimed := v.Exception, v.State == Excepted
	v.State, v.Note = Fail, ""
	switch {
	case e == nil && claimed:
		v.Note = "It is marked as excepted, but no exception is given."
	case e == nil:
	case strings.TrimSpace(e.Reason) == "" || strings.TrimSpace(e.By) == "" || e.Until.IsZero():
		v.Note = "Its exception does not count, because it needs a reason, a person and an end date."
	case !now.Before(e.Until):
		v.Note = fmt.Sprintf("The exception by %s ended on %s.", e.By, when(e.Until))
	default:
		v.State = Excepted
		v.Note = fmt.Sprintf("%s allows it until %s: %s", e.By, when(e.Until), e.Reason)
	}
	return v
}

// Says is the detail with what time did to it, for a table or a page. An answer that is too
// old begins with that, so that nobody reads the old detail as the present one.
func (v Verdict) Says() string {
	switch {
	case v.Note == "":
		return v.Detail
	case v.Detail == "":
		return v.Note
	case v.State == Unknown:
		return v.Note + " It said: " + v.Detail
	}
	return v.Detail + " " + v.Note
}

// Named is a verdict about one named thing.
type Named struct {
	Name string `json:"name"`
	Verdict
}

// Expect puts what was observed beside what should have been. A name without an answer is
// Unknown, so a check that nobody ran cannot go unnoticed. Answers nobody expected come last.
func Expect(names []string, observed map[string]Verdict) []Named {
	parts := make([]Named, 0, max(len(names), len(observed)))
	seen := make(map[string]bool, len(names))
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			parts = append(parts, Named{name, observed[name]})
		}
	}
	for _, name := range names {
		add(name)
	}
	for _, name := range slices.Sorted(maps.Keys(observed)) {
		add(name)
	}
	return parts
}
