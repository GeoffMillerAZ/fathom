// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"fmt"
	"slices"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/cli/text"
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
)

// scales are what -scale takes, by the name of the scale.
var scales = map[string]collection.Scale{"real": collection.ScaleReal, "folded": collection.ScaleFolded, "order": collection.ScaleOrder}

var scaleNames = []string{"real", "folded", "order"}

// askNames are what -ask takes.
var askNames = []string{string(collection.AskLed), string(collection.AskDays), string(collection.AskBefore), string(collection.AskHours)}

// counted says what is wrong with the record that a timeline should count its times from.
func counted(res collection.Result, id string) error {
	if id == "" || res.Query.View != collection.ViewTimeline {
		return nil
	}
	ids := make([]string, len(res.Timeline))
	for i, r := range res.Timeline {
		if ids[i] = r.ID; r.ID == id {
			return nil
		}
	}
	if res.Query.Since != "" { // it exists
		return &UsageError{Message: fmt.Sprintf("%q is not on this timeline, so no time can be counted from it. The filters leave it out, or it has no date", id)}
	}
	e := &UsageError{Message: fmt.Sprintf("There is no %s %q to count from. -since takes an ID from the list", res.Schema.One, id)}
	if at, near := text.Closest(id, ids); near {
		e.Suggestion = ids[at]
	}
	return e
}

// pinned says what is wrong with the first record that cannot be pinned.
func pinned(res collection.Result, ids []string) error {
	if res.Query.View != collection.ViewTimeline {
		return nil
	}
	for _, id := range ids {
		if slices.Contains(res.Query.Pins, id) {
			continue
		}
		e := &UsageError{Message: fmt.Sprintf("%q cannot be pinned, because there is no %s with this ID, or it has no date", id, res.Schema.One)}
		all := make([]string, len(res.Timeline))
		for i, r := range res.Timeline {
			all[i] = r.ID
		}
		if at, near := text.Closest(id, all); near {
			e.Suggestion = all[at]
		}
		return e
	}
	return nil
}

// window writes a stretch of time as --from and --to, which Cobra and the standard library both
// understand. It is rounded outward to what a person would
// type.
func window(first, last time.Time) []string {
	if first.IsZero() && last.IsZero() {
		return []string{"without --from and --to"}
	}
	_, offset := first.Zone()
	step := time.Microsecond
	switch d := last.Sub(first); {
	case d >= 3*24*time.Hour && offset == 0:
		step = 24 * time.Hour
	case d >= time.Hour:
		step = time.Minute
	case d >= time.Minute:
		step = time.Second
	case d >= time.Second:
		step = time.Millisecond
	}
	from, to := first.Truncate(step), last.Add(step-1).Truncate(step)
	return []string{"--from " + typed(from, false), "--to " + typed(to, true)}
}

// typed writes a time as -from and -to read it: a time without a zone is UTC, and a day as the end
// counts to its last moment.
func typed(t time.Time, end bool) string {
	if _, offset := t.Zone(); offset != 0 {
		return t.Format(time.RFC3339Nano)
	}
	day := t.Truncate(24 * time.Hour)
	switch {
	case t.Equal(day) && end:
		return day.AddDate(0, 0, -1).Format(time.DateOnly)
	case t.Equal(day):
		return day.Format(time.DateOnly)
	case t.Equal(t.Truncate(time.Minute)):
		return t.Format("2006-01-02T15:04")
	case t.Equal(t.Truncate(time.Second)):
		return t.Format("2006-01-02T15:04:05")
	}
	return t.UTC().Format(time.RFC3339Nano)
}
