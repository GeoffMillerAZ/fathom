// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/clock"
)

// View names one way to look at a collection.
type View string

const (
	ViewTable    View = "table"
	ViewBoard    View = "board"    // columns by group
	ViewTimeline View = "timeline" // needs Config.Start
	ViewMatrix   View = "matrix"   // group against split, with counts
)

// Ask is a question about one event that a timeline answers below its lanes. The event is the one that is
// open, or else the most important one.
type Ask string

const (
	AskNothing Ask = ""
	AskLed     Ask = "led"    // what led to it, and what it led to
	AskDays    Ask = "days"   // what was different from other days
	AskBefore  Ask = "before" // whether it has happened before
	AskHours   Ask = "hours"  // when it happens
)

// Scale is how a timeline turns time into distance.
type Scale string

const (
	ScaleReal   Scale = ""       // twice as long is twice as far
	ScaleFolded Scale = "folded" // long silences are cut out, and each cut says how long it is
	ScaleOrder  Scale = "order"  // only what came before what, each at the same distance
)

const (
	DefaultSize = 50
	MaxSize     = 500
	// AllRows as Query.Size turns paging off, for exports and terminals.
	AllRows = -1

	// MaxValues is how many filter values an address holds, all fields together.
	MaxValues = 64

	maxSearch = 200
)

// Filter keeps records whose field holds any of Values, or with Not, none of them.
// An empty string among Values stands for records where the field is missing. The values of
// a number field are stretches such as "30..60". See [Stretch].
type Filter struct {
	Key    string
	Values []string
	Not    bool
}

// Sort orders by one field. Missing values come last in both directions.
type Sort struct {
	Key  string
	Desc bool
}

// Query is the complete view state. Start from Schema.Default or ParseQuery. In a
// Query built by hand, an empty View, a zero Size and a nil Sort take the
// default; an empty non-nil Sort keeps the application's order.
type Query struct {
	View     View
	Search   string
	Filters  []Filter // every filter must match, also when several name one field
	From, To time.Time
	Started  bool // the dates are about when a record started, not when it was running
	All      bool // also the records that Config.Aside keeps out of the list
	Sort     []Sort
	Group    string
	Split    string // matrix columns
	Selected string
	Full     bool // the selected record has the page to itself
	Page     int  // from 1
	Size     int

	// Each is the ID of a record or nothing. Reaches keeps what leads to it by links, directly or
	// through others. Behind keeps what it leads to. Within keeps what is a part of it, at any depth.
	Reaches, Behind, Within string
	Titled                  string // keeps the records with exactly this title, or nothing
	Like                    string // the ID of a record, to keep all that are the same kind of thing
	When                    Week   // keeps what started in this part of the week

	Scale Scale     // of the timeline
	Ask   Ask       // what the timeline answers below its lanes
	Since string    // the ID of the record from which the timeline counts its times, or nothing
	At    time.Time // the moment that somebody looks at on the timeline, or the zero time
	// Pins are the IDs of records that a timeline keeps in view, whatever its window and filters, and
	// between which it measures the time.
	Pins []string
}

// MostPins is how many records can be pinned, so that the address stays short enough to send.
const MostPins = 12

// Problem is something the person should know about: an ignored parameter or a
// defect in the records. Renderers show it instead of failing silently.
type Problem struct {
	Param   string // the name in the address, or "" when the records are the reason
	Message string
	Allowed []string // what could stand there, when that is a short list
}

// Schema is the renderer-facing description of a collection.
type Schema struct {
	Name      string // stable, URL-safe and file-safe
	One, Many string
	Prefix    string // prepended to every URL parameter
	Fields    []FieldInfo
	Views     []View
	QuietID   bool   // the ID is for programs, so lists leave it out
	Aside     *Aside // what lists leave out until someone asks, or nil
	Timed     bool
	Relations []Relation     // how records are linked to each other
	Nested    bool           // a record can be a part of another
	Story     bool           // the records are one story, told moment by moment
	Linked    bool           // records can link to other pages
	Skew      time.Duration  // how far the clocks of the sources may differ
	Sourced   bool           // records say who or what wrote them down
	Zone      *time.Location // the one clock of these records, or nil when each has its own
	Default   Query

	told  bool // the records say themselves up to which moment they reach. Else it is the present, and an export would never be the same twice
	spans bool // records have an end, so running and starting in a period differ
}

// Field returns the field with this key.
func (s Schema) Field(key string) (FieldInfo, int, bool) {
	for i, f := range s.Fields {
		if f.Key == key {
			return f, i, true
		}
	}
	return FieldInfo{}, -1, false
}

func (s Schema) groupable(key string) bool {
	f, _, ok := s.Field(key)
	return ok && f.Kind.Groupable()
}

// ParseQuery reads view state from URL parameters. Anything it cannot honor is
// ignored and reported, never guessed.
func (s Schema) ParseQuery(v url.Values) (Query, []Problem) {
	q := s.Default.clone()
	v = s.Current(v)
	var ps []Problem
	bad := func(param, format string, a ...any) {
		ps = append(ps, Problem{Param: s.Prefix + param, Message: fmt.Sprintf(format, a...)})
	}
	get := func(name string) (string, bool) {
		vals, ok := v[s.Prefix+name]
		if !ok || len(vals) == 0 {
			return "", false
		}
		return vals[0], true
	}

	if x, ok := get("view"); ok {
		if view := View(x); slices.Contains(s.Views, view) {
			q.View = view
		} else {
			bad("view", "There is no %q view here.", x)
		}
	}
	if x, ok := get("q"); ok {
		x = strings.TrimSpace(x)
		if r := []rune(x); len(r) > maxSearch {
			x = string(r[:maxSearch])
			bad("q", "The search was shortened to %d characters.", maxSearch)
		}
		q.Search = x
	}
	for name, dst := range map[string]*string{"group": &q.Group, "split": &q.Split} {
		if x, ok := get(name); ok {
			if x == "" || s.groupable(x) {
				*dst = x
			} else {
				bad(name, "Records cannot be grouped by %q.", x)
			}
		}
	}
	if x, ok := get("sort"); ok {
		q.Sort = []Sort{}
		for _, part := range strings.Split(x, ",") {
			key, desc := strings.CutPrefix(part, "-")
			if key == "" {
				continue
			}
			if _, _, ok := s.Field(key); !ok {
				bad("sort", "There is no %q field to sort by.", key)
				continue
			}
			q.Sort = append(q.Sort, Sort{Key: key, Desc: desc})
		}
	}
	for name, dst := range map[string]*time.Time{"from": &q.From, "to": &q.To, "at": &q.At} {
		if x, ok := get(name); ok && x != "" {
			t, dateOnly, err := parseTime(x, s.place())
			switch {
			case !s.Timed:
				bad(name, "These records have no dates to filter.")
			case err != nil:
				bad(name, "%q is not a date. Use 2026-01-31 or 2026-01-31T09:30.", x)
			default:
				if dateOnly && name == "to" {
					y, m, d := t.Date()
					t = clock.Midnight(y, m, d+1, s.place()).Add(-time.Nanosecond) // include the whole day
				}
				*dst = t
			}
		}
	}
	if x, ok := get("dates"); ok {
		if q.Started = x == "started"; !q.Started && x != "" {
			bad("dates", "Dates can be about \"started\", not about %q.", x)
		}
	}
	if x, ok := get("all"); ok {
		if q.All = x == "1" && s.Aside != nil; !q.All && x != "" {
			bad("all", "Nothing is set aside here, so this is all of it.")
		}
	}
	if x, ok := get("sel"); ok {
		q.Selected = x
		full, _ := get("full")
		q.Full = x != "" && full == "1"
	}
	if x, ok := get("when"); ok && x != "" {
		w, err := ParseWeek(x)
		switch {
		case !s.Timed:
			bad("when", "The %s here have no times.", s.Many)
		case err != nil:
			bad("when", "%s.", err)
		default:
			q.When = w
		}
	}
	if x, ok := get("like"); ok {
		q.Like = x
	}
	if x, ok := get("scale"); ok {
		if q.Scale = Scale(x); !slices.Contains([]Scale{ScaleReal, ScaleFolded, ScaleOrder}, q.Scale) {
			q.Scale = ScaleReal
			bad("scale", "A timeline can be \"folded\" or show only the \"order\", and not %q.", x)
		}
	}
	if x, ok := get("since"); ok {
		q.Since = x
	}
	for _, x := range v[s.Prefix+"pin"] {
		switch {
		case x == "" || slices.Contains(q.Pins, x):
		case len(q.Pins) == MostPins:
			bad("pin", "No more than %d can be pinned, so %q is not.", MostPins, x)
		default:
			q.Pins = append(q.Pins, x)
		}
	}
	if x, ok := get("ask"); ok {
		if q.Ask = Ask(x); !slices.Contains([]Ask{AskNothing, AskLed, AskDays, AskBefore, AskHours}, q.Ask) {
			q.Ask = AskNothing
			bad("ask", "A timeline answers \"led\", \"days\", \"before\" and \"hours\", and not %q.", x)
		}
	}
	if !q.At.IsZero() && !s.Story {
		bad("at", "The %s here are not one story that somebody can go through moment by moment.", s.Many)
		q.At = time.Time{}
	}
	for _, ask := range []struct {
		name string
		id   *string
		can  bool
		what string
	}{{"reaches", &q.Reaches, len(s.Relations) > 0, "linked to each other"}, {"behind", &q.Behind, len(s.Relations) > 0, "linked to each other"}, {"within", &q.Within, s.Nested, "a part of each other"}} {
		if x, ok := get(ask.name); ok && ask.can {
			*ask.id = x
		} else if x != "" {
			bad(ask.name, "The %s here are not %s.", s.Many, ask.what)
		}
	}
	if x, ok := get("title"); ok {
		q.Titled = x
	}
	if x, ok := get("page"); ok {
		if n, err := strconv.Atoi(x); err == nil && n > 0 {
			q.Page = n
		} else {
			bad("page", "%q is not a page number.", x)
		}
	}
	if x, ok := get("size"); ok {
		if n, err := strconv.Atoi(x); err == nil && n > 0 {
			q.Size = min(n, MaxSize)
		} else {
			bad("size", "%q is not a page size.", x)
		}
	}

	// Filters follow field order so equal queries always produce equal URLs.
	n, used := 0, map[string]bool{}
	for _, f := range s.Fields {
		for i := 1; ; i++ {
			name, not := "f."+f.Key, false
			if i > 1 {
				name = fmt.Sprintf("f.%s.%d", f.Key, i)
			}
			vals, ok := v[s.Prefix+name]
			if !ok && i > 1 { // the numbered filters end here
				name, not = "f."+f.Key+".not", true
				vals, ok = v[s.Prefix+name]
			}
			if i == 1 && f.Kind == KindNumber { // a form asks for the two ends by themselves
				low, high := v.Get(s.Prefix+name+".from"), v.Get(s.Prefix+name+".to")
				if low != "" || high != "" {
					vals, ok = append(slices.Clone(vals), low+".."+high), true
				}
				used[s.Prefix+name+".from"], used[s.Prefix+name+".to"] = true, true
			}
			known := make([]string, 0, len(vals))
			for _, x := range vals {
				if value, fine := f.filterValue(x); fine {
					known = append(known, value)
				} else {
					if f.Kind == KindTime {
						bad(name, "%q is not a range of days. Use 2026-01-01..2026-01-31, 2026-01-01.. or ..2026-01-31.", x)
						continue
					}
					if f.Kind == KindDays {
						bad(name, "%q is not what a day can be. Use %s, with a day in front when only that one counts: 2026-03-14:%s.", x, orList(f.Choices), f.Choices[0].Value)
						continue
					}
					bad(name, "%q is not a range of numbers. Use 30..60, 30.. or ..60.", x)
				}
			}
			ok = ok && (len(known) > 0 || len(vals) == 0)
			switch uniq := dedupe(known); {
			case !ok:
			case !f.Kind.Filterable():
				bad(name, "%s cannot be used as a filter.", f.Label)
			case n+len(uniq) > MaxValues:
				bad(name, "Only %d filter values can be active at once.", MaxValues)
			default:
				n += len(uniq)
				q.Filters = append(q.Filters, Filter{Key: f.Key, Values: uniq, Not: not})
			}
			used[s.Prefix+name] = true
			if not || i > MaxValues {
				break
			}
		}
	}
	for name := range v {
		if key, ok := strings.CutPrefix(name, s.Prefix+"f."); ok && !used[name] {
			bad("f."+key, "There is no %q field to filter by.", key)
		}
	}
	slices.SortFunc(ps, func(a, b Problem) int {
		return strings.Compare(a.Param+a.Message, b.Param+b.Message)
	})
	return q, ps
}

// Values writes view state as URL parameters, leaving out everything that equals
// the default. A default that was switched off is written as an empty parameter.
func (s Schema) Values(q Query) url.Values {
	v := url.Values{}
	d := s.Default
	set := func(name, val, def string) {
		if val != def {
			v.Set(s.Prefix+name, val)
		}
	}
	set("view", string(q.View), string(d.View))
	set("q", q.Search, "")
	set("group", q.Group, d.Group)
	set("split", q.Split, d.Split)
	set("sort", sortParam(q.Sort), sortParam(d.Sort))
	set("from", s.timeParam(q.From, false), "")
	set("to", s.timeParam(q.To, true), "")
	if q.Started && s.spans && !(q.From.IsZero() && q.To.IsZero()) {
		v.Set(s.Prefix+"dates", "started")
	}
	if q.All && s.Aside != nil {
		v.Set(s.Prefix+"all", "1")
	}
	set("sel", q.Selected, "")
	if q.Full && q.Selected != "" {
		v.Set(s.Prefix+"full", "1")
	}
	set("scale", string(q.Scale), "")
	set("since", q.Since, "")
	if !q.At.IsZero() {
		v.Set(s.Prefix+"at", q.At.Format(time.RFC3339Nano))
	}
	set("ask", string(q.Ask), "")
	for _, id := range q.Pins {
		v.Add(s.Prefix+"pin", id)
	}
	set("reaches", q.Reaches, "")
	set("behind", q.Behind, "")
	set("within", q.Within, "")
	set("title", q.Titled, "")
	set("like", q.Like, "")
	set("when", q.When.String(), "")
	if q.Page > 1 {
		v.Set(s.Prefix+"page", strconv.Itoa(q.Page))
	}
	if q.Size > 0 && q.Size != d.Size {
		v.Set(s.Prefix+"size", strconv.Itoa(q.Size))
	}
	times := map[string]int{}
	for _, f := range q.Filters {
		name := s.Prefix + "f." + f.Key
		switch {
		case len(f.Values) == 0:
		case f.Not: // none of these and none of those is none of either
			v[name+".not"] = dedupe(append(v[name+".not"], f.Values...))
		default:
			if times[f.Key]++; times[f.Key] > 1 {
				name = fmt.Sprintf("%s.%d", name, times[f.Key])
			}
			v[name] = slices.Clone(f.Values)
		}
	}
	return v
}

// Href is path plus the query's parameters.
func (s Schema) Href(path string, q Query) string {
	if enc := s.Values(q).Encode(); enc != "" {
		return path + "?" + enc
	}
	return path
}

func (q Query) clone() Query {
	q.Sort = slices.Clone(q.Sort) // keeps "no sort" distinct from "default sort"
	fs := make([]Filter, len(q.Filters))
	for i, f := range q.Filters {
		fs[i] = Filter{Key: f.Key, Values: append([]string(nil), f.Values...), Not: f.Not}
	}
	q.Filters = fs
	q.Pins = slices.Clone(q.Pins)
	return q
}

// The With and Toggle methods return a changed copy for building links. Changing
// what is listed returns to the first page.

func (q Query) WithView(v View) Query { q = q.clone(); q.View, q.Page = v, 0; return q }

func (q Query) WithGroup(key string) Query { q = q.clone(); q.Group, q.Page = key, 0; return q }

func (q Query) WithSplit(key string) Query { q = q.clone(); q.Split = key; return q }

// WithAll shows or leaves out what the collection sets aside.
func (q Query) WithAll(all bool) Query { q = q.WithSelected(""); q.All, q.Page = all, 0; return q }

func (q Query) WithPage(n int) Query { q = q.WithSelected(""); q.Page = n; return q }

// WithSelected opens a record beside its neighbors. An empty id closes it.
func (q Query) WithSelected(id string) Query {
	q = q.clone()
	q.Selected, q.Full = id, false
	return q
}

// WithFull opens a record on its own page, remembering the view it came from.
func (q Query) WithFull(id string) Query { q = q.WithSelected(id); q.Full = id != ""; return q }

func (q Query) WithSearch(s string) Query { q = q.clone(); q.Search, q.Page = s, 0; return q }

// Between keeps records that overlap the range. A zero time leaves that end open.
func (q Query) Between(from, to time.Time) Query {
	q = q.clone()
	q.From, q.To, q.Started, q.Page = from, to, false, 0
	return q
}

// StartedIn keeps records that started at or after from and before until, however
// long they ran. Neighboring periods never share a record, so counts made over them
// add up. A zero time leaves that end open.
func (q Query) StartedIn(from, until time.Time) Query {
	if !until.IsZero() {
		until = until.Add(-time.Nanosecond) // To is included
	}
	q = q.Between(from, until)
	q.Started = !from.IsZero() || !until.IsZero()
	return q
}

// Unpaged returns every matching record, for exports and terminals.
func (q Query) Unpaged() Query { q = q.clone(); q.Page, q.Size = 0, AllRows; return q }

// WithSort sorts by key, reversing the direction when it is already first.
func (q Query) WithSort(key string) Query {
	q = q.clone()
	desc := len(q.Sort) > 0 && q.Sort[0].Key == key && !q.Sort[0].Desc
	q.Sort, q.Page = []Sort{{Key: key, Desc: desc}}, 0
	return q
}

// Only replaces every filter on key with exactly these values.
func (q Query) Only(key string, values ...string) Query {
	q = q.clone()
	q.Page = 0
	q.Filters = slices.DeleteFunc(q.Filters, func(f Filter) bool { return f.Key == key })
	return q.Also(key, values...)
}

// Also narrows further: a record must have any of these values and still match every
// filter there already is. A record with several tags can match two filters on one field.
func (q Query) Also(key string, values ...string) Query {
	return q.and(Filter{Key: key, Values: dedupe(values)})
}

// Except leaves out records with any of these values.
func (q Query) Except(key string, values ...string) Query {
	return q.and(Filter{Key: key, Values: dedupe(values), Not: true})
}

// Keep narrows further by filters as they are, those that leave out included.
func (q Query) Keep(filters ...Filter) Query {
	for _, f := range filters {
		f.Values = dedupe(f.Values)
		q = q.and(f)
	}
	return q
}

func (q Query) and(f Filter) Query {
	q = q.clone()
	q.Page = 0
	same := func(x Filter) bool { return x.Key == f.Key && x.Not == f.Not && slices.Equal(x.Values, f.Values) }
	if len(f.Values) > 0 && !slices.ContainsFunc(q.Filters, same) {
		q.Filters = append(q.Filters, f)
	}
	return q
}

// Toggle adds value to the filter on key, or removes it when already active.
func (q Query) Toggle(key, value string) Query {
	var vals []string
	for _, f := range q.Filters {
		if f.Key == key && !f.Not {
			vals = append(vals, f.Values...)
		}
	}
	if i := slices.Index(vals, value); i >= 0 {
		vals = slices.Delete(vals, i, i+1)
	} else {
		vals = append(vals, value)
	}
	return q.Only(key, vals...)
}

// Names are the IDs of the records that q asks for by name, whatever its dates and filters are.
func (q Query) Names() (ids []string) {
	for _, id := range slices.Concat(q.Pins, []string{q.Selected, q.Since, q.Like, q.Reaches, q.Behind, q.Within}) {
		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// WithPins pins these records on the timeline, and no others.
func (q Query) WithPins(ids []string) Query { q = q.clone(); q.Pins = slices.Clone(ids); return q }

// WithAsk asks the timeline a question about one event.
func (q Query) WithAsk(a Ask) Query { q = q.clone(); q.Ask = a; return q }

// WithScale changes how the timeline turns time into distance.
func (q Query) WithScale(s Scale) Query { q = q.clone(); q.Scale = s; return q }

// WithSince makes the timeline count its times from a record. An empty id goes back to the clock.
func (q Query) WithSince(id string) Query { q = q.clone(); q.Since = id; return q }

// WithAt looks at one moment of the timeline. The zero time leaves that to the timeline.
func (q Query) WithAt(t time.Time) Query { q = q.clone(); q.At = t; return q }

// Cleared removes everything that narrows the list but keeps the layout.
func (q Query) Cleared() Query {
	q = q.clone()
	q.Search, q.Filters, q.From, q.To, q.Started, q.All, q.Page = "", nil, time.Time{}, time.Time{}, false, false, 0
	q.Reaches, q.Behind, q.Within, q.Titled, q.Like, q.When = "", "", "", "", "", Week{}
	return q
}

// Narrowed reports whether the query hides any records.
func (q Query) Narrowed() bool {
	return q.Search != "" || len(q.Filters) > 0 || !q.From.IsZero() || !q.To.IsZero() || q.Reaches != "" || q.Behind != "" || q.Within != "" || q.Titled != "" || q.Like != "" || q.When != (Week{})
}

// Has reports whether value is active in the filter on key.
func (q Query) Has(key, value string) bool {
	for _, f := range q.Filters {
		if f.Key == key && !f.Not && slices.Contains(f.Values, value) {
			return true
		}
	}
	return false
}

// FilterText words what a filter keeps, to follow the name of its field: "Red or
// Blue", "not Red", "none" for the records without a value, "Red or none", "any"
// for the records that have one, and "any but Red" for those that have one other
// than Red.
func (s Schema) FilterText(f Filter) string {
	info, _, _ := s.Field(f.Key)
	var words []string
	for _, v := range f.Values {
		if v != "" {
			words = append(words, info.Choice(v).Label)
		}
	}
	missing := len(words) < len(f.Values)
	text := strings.Join(words, " or ")
	switch {
	case !f.Not && !missing:
		return text
	case !f.Not && text == "":
		return "none"
	case !f.Not:
		return text + " or none"
	case !missing:
		return "not " + text
	case text == "":
		return "any"
	}
	return "any but " + text
}

func dedupe(in []string) []string {
	var out []string
	for _, s := range in {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}

func sortParam(ss []Sort) string {
	parts := make([]string, len(ss))
	for i, s := range ss {
		if parts[i] = s.Key; s.Desc {
			parts[i] = "-" + s.Key
		}
	}
	return strings.Join(parts, ",")
}

// place is where the days of an address are. Without a clock of the records' own it is UTC.
func (s Schema) place() *time.Location {
	if s.Zone == nil {
		return time.UTC
	}
	return s.Zone
}

func parseTime(s string, in *time.Location) (t time.Time, dateOnly bool, err error) {
	if t, err = time.Parse(time.DateOnly, s); err == nil {
		return DayIn(t, in), true, nil
	}
	// A browser's date and time field sends no zone. It means the same clock as a date.
	for _, layout := range []string{"2006-01-02T15:04", "2006-01-02T15:04:05"} {
		if t, err = time.Parse(layout, s); err == nil {
			y, m, d := t.Date()
			return clock.Wall(y, m, d, t.Hour(), t.Minute(), t.Second(), 0, in), false, nil
		}
	}
	t, err = time.Parse(time.RFC3339Nano, s)
	return t, false, err
}

func (s Schema) timeParam(t time.Time, end bool) string {
	if t.IsZero() {
		return ""
	}
	if s.Zone != nil {
		t = t.In(s.Zone)
	}
	begins := t
	if end {
		begins = t.Add(time.Nanosecond)
	}
	if (s.Zone != nil || t.Location() == time.UTC) && clock.IsMidnight(begins) {
		return t.Format(time.DateOnly) // at the end of a day, t is still inside of it
	}
	return t.Format(time.RFC3339Nano)
}

// Between words the time from a up to b. Whole days are named by their dates. A b
// that stops just short of a moment, as the end of a slot or of a day does, reads as
// that moment.
func Between(a, b time.Time) string {
	const day, full = "Jan 2", "Jan 2, 2006"
	hours := "15:04"
	last, short := b, !b.IsZero() && b.Nanosecond() == 999999999
	if short {
		b = b.Add(time.Nanosecond)
	}
	switch size := b.Sub(a); {
	case a.IsZero() || b.IsZero():
	case size < 10*time.Second:
		hours = "15:04:05.000"
	case size < time.Hour && (a.Second() > 0 || b.Second() > 0):
		hours = "15:04:05"
	}
	moment := func(t time.Time) string {
		if clock.IsMidnight(t) {
			return t.Format(full)
		}
		return t.Format(full + ", 15:04")
	}
	switch {
	case a.IsZero() && short && clock.IsMidnight(b):
		return "until " + last.Format(full)
	case a.IsZero():
		return "until " + moment(b)
	case b.IsZero():
		return "from " + moment(a)
	}
	sameDay := a.Format(full) == last.Format(full)
	switch whole := short && clock.IsMidnight(a) && clock.IsMidnight(b); {
	case whole && sameDay:
		return a.Format(full)
	case whole:
	case sameDay:
		return a.Format(day+", "+hours) + " to " + b.Format(hours)
	case b.Sub(a) < 7*24*time.Hour:
		return a.Format(day+", "+hours) + " to " + b.Format(day+", "+hours)
	}
	if a.Year() == last.Year() {
		return a.Format(day) + " to " + last.Format(full)
	}
	return a.Format(full) + " to " + last.Format(full)
}

// Chosen says what a search, filters and dates choose. What a list keeps because of how records are connected
// is in [Result.Around].
func (s Schema) Chosen(q Query) (parts []string) {
	if q.Search != "" {
		parts = append(parts, "“"+q.Search+"”")
	}
	for _, f := range q.Filters {
		info, _, _ := s.Field(f.Key)
		parts = append(parts, info.Label+": "+s.FilterText(f))
	}
	if !q.From.IsZero() || !q.To.IsZero() {
		parts = append(parts, Between(q.From, q.To))
	}
	return parts
}

// Describe is what a query asks for, in one line: "Checkouts, Payment: Failed, Mar 14, 09:00 to 10:30".
func (s Schema) Describe(title string, q Query) string {
	parts := append([]string{title}, s.Chosen(q)...)
	if len(q.Sort) > 0 && !slices.Equal(q.Sort, s.Default.Sort) {
		info, _, _ := s.Field(q.Sort[0].Key)
		parts = append(parts, "sorted by "+info.Label)
	}
	return strings.Join(parts, ", ")
}
