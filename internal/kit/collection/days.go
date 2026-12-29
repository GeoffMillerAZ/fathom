// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Day is what a record was on one day.
type Day struct {
	On  time.Time // a date, which is any time at midnight, or a moment, whose day the clock of the collection tells
	Was string    // one of the values that the field declares
}

// MaxDays is how many days a strip shows at most.
const MaxDays = 92

// Daily declares what a record was on each of some days, such as a service that was slow on two of them.
// Every row draws the same days below each other, so a day on which much went wrong is a column. The
// strip ends today, by the clock of the collection.
// A day that get leaves out has no mark: nobody recorded what it was. Of two values for a day the worse one counts.
func Daily[T any](key, label string, get func(T) []Day, choices ...Choice) Field[T] {
	f := Field[T]{info: FieldInfo{Key: key, Label: label, Kind: KindDays, Choices: slices.Clone(choices), Last: 31}}
	f.days = get
	return f
}

// Marked draws a small sign below the days on which something happened, such as a release. Each is a date or a
// moment, as in Day.
func (f Field[T]) Marked(label string, on func(T) []time.Time) Field[T] {
	f.info.Mark, f.marks = label, on
	return f
}

// WithLast sets how many days the strip shows at most. It is 31 without it.
func (f Field[T]) WithLast(days int) Field[T] { f.info.Last = days; return f }

// DayCell is one day of a record.
type DayCell struct {
	On     time.Time // midnight in UTC of that day
	Was    Choice    // without a value when nobody recorded it
	Marked bool
}

// bad is how much a value asks for attention.
func (c Choice) bad() int {
	switch c.Tone {
	case ToneDanger:
		return 3
	case ToneCaution:
		return 2
	case ToneUnknown:
		return 1
	}
	return 0
}

// Trouble is whether a value asks for attention, by its tone.
func (c Choice) Trouble() bool { return c.bad() > 0 }

func dayOf(t time.Time) time.Time { return dayAt(dayNumber(t)) }

// dayNumber counts the days from 1970 to the date that a time carries.
func dayNumber(t time.Time) int {
	_, ahead := t.Zone()
	n := t.Unix() + int64(ahead)
	return int((n - (n%86400+86400)%86400) / 86400)
}

// day is the day of a Day. Databases give a date as midnight in UTC, which is the evening before in New York, so a time
// at midnight is the date that it carries.
func (f *Field[T]) day(t time.Time) int {
	if f.info.zone != nil {
		if _, ahead := t.Zone(); (t.Unix()+int64(ahead))%86400 != 0 || t.Nanosecond() != 0 {
			t = t.In(f.info.zone)
		}
	}
	return dayNumber(t)
}

func dayAt(n int) time.Time { return time.Unix(int64(n)*86400, 0).UTC() }

// window is the days that a strip can show: the last ones up to today.
func (f *Field[T]) window(now time.Time) (first, last int) {
	if f.info.zone != nil {
		now = now.In(f.info.zone)
	}
	last = dayNumber(now)
	return last + 1 - f.info.Last, last
}

// daybook gives each value of a day a place in one list. What a value was called before has the place of that value.
type daybook struct {
	all   []Choice // those of the field, and behind them what nobody declared
	typed string   // the last one, because days in a row are mostly the same
	at    int
}

func (f *Field[T]) daybook() daybook { return daybook{all: slices.Clip(f.info.Choices)} }

// place is -1 for nothing.
func (b *daybook) place(was string) int {
	if was == b.typed && was != "" {
		return b.at
	}
	name := strings.TrimSpace(was)
	if name == "" {
		return -1
	}
	b.typed, b.at = was, slices.IndexFunc(b.all, func(c Choice) bool { return c.Value == name })
	if b.at < 0 {
		b.at = slices.IndexFunc(b.all, func(c Choice) bool { return slices.Contains(c.Was, name) })
	}
	if b.at < 0 {
		b.all, b.at = append(b.all, Choice{Value: name, Label: name}), len(b.all)
	}
	return b.at
}

// read writes what a record was on each day from first on, as places in the book, and -1 where nobody recorded it. Of
// two values for a day the worse one counts.
func (f *Field[T]) read(r T, b *daybook, first int, was []int16) {
	for i := range was {
		was[i] = -1
	}
	for _, d := range f.days(r) {
		if d.On.IsZero() {
			continue
		}
		n, at := f.day(d.On)-first, b.place(d.Was)
		if at >= 0 && n >= 0 && n < len(was) && (was[n] < 0 || b.all[at].bad() > b.all[was[n]].bad()) {
			was[n] = int16(at)
		}
	}
}

// strip is every day that the record has something for, in order.
func (f *Field[T]) strip(r T) []DayCell {
	var out []DayCell
	at := func(n int) *DayCell {
		t := dayAt(n)
		i, found := slices.BinarySearchFunc(out, t, func(c DayCell, t time.Time) int { return c.On.Compare(t) })
		if !found {
			out = slices.Insert(out, i, DayCell{On: t})
		}
		return &out[i]
	}
	book := f.daybook()
	for _, d := range f.days(r) {
		n := book.place(d.Was)
		if n < 0 || d.On.IsZero() {
			continue
		}
		if c, was := at(f.day(d.On)), book.all[n]; c.Was.Value == "" || was.bad() > c.Was.bad() {
			c.Was = was
		}
	}
	if f.marks != nil {
		for _, t := range f.marks(r) {
			if !t.IsZero() {
				at(f.day(t)).Marked = true
			}
		}
	}
	return out
}

// shown is what a record has on the days that a strip shows, or can show when days is 0.
func (f *Field[T]) shown(c Cell, now time.Time, days int) Cell {
	first, last := f.window(now)
	if days > 0 {
		first = last + 1 - days
	}
	c.Days = slices.DeleteFunc(c.Days, func(d DayCell) bool { n := dayNumber(d.On); return n < first || n > last })
	c.Text, c.Missing = f.info.DaysText(c.Days, days), len(c.Days) == 0
	return c
}

// DaysText says a strip in words: what asks for attention, the worst first, then on how many of the shown days nobody
// recorded anything, then the signs. shown is 0 when nobody knows how many days are shown.
// "Slow on Mar 3, 10, 11, 13 and 14. Not recorded on 2 days. Released on Mar 10."
func (f FieldInfo) DaysText(days []DayCell, shown int) string {
	var said []string
	var names []Choice
	on := map[string][]time.Time{}
	var marked []time.Time
	recorded := 0
	for _, d := range days {
		if d.Marked {
			marked = append(marked, d.On)
		}
		if d.Was.Value == "" {
			continue
		}
		recorded++
		if on[d.Was.Value] == nil {
			names = append(names, d.Was)
		}
		on[d.Was.Value] = append(on[d.Was.Value], d.On)
	}
	slices.SortStableFunc(names, func(a, b Choice) int { return cmp.Compare(b.bad(), a.bad()) })
	for i, c := range names {
		if i == 0 || c.Trouble() {
			if all := on[c.Value]; len(names) == 1 && len(all) > 3 {
				said = append(said, fmt.Sprintf("%s on all %d %s", c.Label, len(all), map[bool]string{true: "days", false: "recorded days"}[recorded == shown]))
			} else {
				said = append(said, c.Label+" on "+someDays(all))
			}
		}
	}
	if n := shown - recorded; n > 0 && recorded > 0 {
		said = append(said, fmt.Sprintf("Not recorded on %d %s", n, map[bool]string{true: "day", false: "days"}[n == 1]))
	}
	if len(marked) > 0 {
		said = append(said, f.Mark+" on "+someDays(marked))
	}
	return strings.Join(said, ". ")
}

// someDays writes days the way people do: "Mar 3, 10 and 11". Many are only counted.
func someDays(all []time.Time) string {
	if len(all) > 6 {
		return fmt.Sprintf("%d days, last on %s", len(all), all[len(all)-1].Format("Jan 2"))
	}
	var b strings.Builder
	for i, t := range all {
		switch {
		case i == 0:
		case i == len(all)-1:
			b.WriteString(" and ")
		default:
			b.WriteString(", ")
		}
		if i > 0 && t.Month() == all[i-1].Month() && t.Year() == all[i-1].Year() {
			b.WriteString(t.Format("2"))
			continue
		}
		b.WriteString(t.Format("Jan 2"))
	}
	return b.String()
}

// Calendar is the days that a column shows, the same for every row.
type Calendar struct {
	First time.Time // midnight in UTC
	Days  int
	Told  []DayTold // one for each day
}

// DayTold counts what the records of a list were on a day.
type DayTold struct {
	On      time.Time
	Counts  []DayCount // in the order of the field, the worst first, without those that no record was
	Trouble int        // how many asked for attention
	Unknown int        // how many recorded nothing
	Filter  Filter     // leads to those that asked for attention
}

// DayCount is how many records had one value on a day.
type DayCount struct {
	Choice
	Count int
}

// Place is where a day stands in the calendar, or false when it is outside.
func (c Calendar) Place(t time.Time) (int, bool) {
	n := int(dayOf(t).Sub(c.First) / (24 * time.Hour))
	return n, !dayOf(t).Before(c.First) && n < c.Days
}

// Says is a day in words: "Sat, Mar 14: 3 down, 1 slow, 6 working".
func (d DayTold) Says() string {
	var parts []string
	for _, c := range d.Counts {
		parts = append(parts, fmt.Sprintf("%d %s", c.Count, strings.ToLower(c.Label)))
	}
	if d.Unknown > 0 {
		parts = append(parts, fmt.Sprintf("%d not recorded", d.Unknown))
	}
	return d.On.Format("Mon, Jan 2") + ": " + strings.Join(parts, ", ")
}

// calendar finds the days that all records of the collection share, so that a filter moves nothing, and counts what
// those in the list were. The last one is always today: a strip that ended before would hide that nothing was recorded
// since, and one wrong date in the future would move everybody's days away.
func (l *look[T]) calendar(at int, matched []int32) Calendar {
	f := &l.c.cfg.Fields[at]
	earliest, last := f.window(l.c.now())
	first := last + 1
	for _, r := range l.items {
		if first == earliest {
			break // it goes no further back
		}
		for _, d := range f.days(r) {
			if n := f.day(d.On); n < first && !d.On.IsZero() && strings.TrimSpace(d.Was) != "" { // a sign alone is no day that somebody recorded
				first = max(n, earliest)
			}
		}
	}
	if first > last {
		return Calendar{}
	}
	c := Calendar{First: dayAt(first), Days: last + 1 - first}
	counts, book, was := make([][]int, c.Days), f.daybook(), make([]int16, c.Days)
	for _, i := range matched {
		f.read(l.items[i], &book, first, was)
		for n, at := range was {
			if at < 0 {
				continue
			}
			for len(counts[n]) <= int(at) {
				counts[n] = append(counts[n], 0)
			}
			counts[n][at]++
		}
	}
	for n := range c.Days {
		t := DayTold{On: dayAt(first + n), Unknown: len(matched), Filter: Filter{Key: f.info.Key}}
		for at, count := range counts[n] {
			if count == 0 {
				continue
			}
			choice := book.all[at]
			t.Counts, t.Unknown = append(t.Counts, DayCount{choice, count}), t.Unknown-count
			if choice.Trouble() {
				t.Trouble += count
				t.Filter.Values = append(t.Filter.Values, t.On.Format(time.DateOnly)+":"+choice.Value)
			}
		}
		slices.SortFunc(t.Counts, func(a, b DayCount) int {
			return cmp.Or(cmp.Compare(b.bad(), a.bad()), cmp.Compare(f.info.rank(a.Value), f.info.rank(b.Value)), cmp.Compare(a.Value, b.Value))
		})
		slices.Sort(t.Filter.Values)
		c.Told = append(c.Told, t)
	}
	return c
}

// onDays is the value of a filter on days: "2026-03-14:down", "2026-03-10..:slow", or "down" for any day.
type onDays struct {
	when span
	any  bool
	was  string
}

func (f FieldInfo) parseOnDays(v string) (d onDays, ok bool) {
	when, was, dated := strings.Cut(v, ":")
	if !dated {
		when, was = "", v
	}
	if dated {
		if d.when, ok = parseSpan(when, f.zone); !ok || !d.when.low.open() && !d.when.low.day || !d.when.high.open() && !d.when.high.day {
			return d, false
		}
	}
	d.any, d.was = !dated, was
	for _, c := range f.Choices {
		if slices.Contains(c.Was, was) {
			d.was = c.Value
		}
	}
	return d, len(f.Choices) == 0 && was != "" || f.declares(d.was)
}

// orList names the values of a field: "down, slow or working".
func orList(choices []Choice) string {
	var b strings.Builder
	for i, c := range choices {
		b.WriteString(map[bool]string{true: ", ", false: " or "}[i < len(choices)-1])
		b.WriteString(c.Value)
	}
	return b.String()[2+max(0, 2-len(choices))*2:]
}

func (d onDays) String() string {
	if d.any {
		return d.was
	}
	return d.when.String() + ":" + d.was
}

func (d onDays) label(f FieldInfo) string {
	was := f.Choice(d.was).Label
	if d.any {
		return was + " on any day"
	}
	return was + " on " + d.when.label(f.zone)
}

// once is whether a record has the value on such a day at all. A worse one on the same day can still outdo it.
func (d onDays) once(day int, was string) bool {
	return was == d.was && (d.any || d.when.holds(dayAt(day)))
}

func (d onDays) holds(days []DayCell) bool {
	return slices.ContainsFunc(days, func(c DayCell) bool { return c.Was.Value == d.was && (d.any || d.when.holds(c.On)) })
}
