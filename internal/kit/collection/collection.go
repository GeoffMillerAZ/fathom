// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/evidence"
	"github.com/geoffmilleraz/fathom/internal/kit/internal/words"
)

// Link connects a record to evidence or to another record.
type Link struct {
	Relation string `json:"relation,omitempty"` // "evidence", "blocks", "derived from"
	Label    string `json:"label,omitempty"`
	Href     string `json:"href,omitempty"`   // leaves the collection
	RecordID string `json:"record,omitempty"` // or selects another record in it
	Note     string `json:"note,omitempty"`
}

// Config declares a collection of T.
type Config[T any] struct {
	Name      string // lower-case, URL-safe: "requirements"
	One, Many string // "requirement", "requirements"
	Prefix    string // parameter prefix when a page shows several collections
	ID        func(T) string
	Title     func(T) string
	Fields    []Field[T]

	// Start turns on the timeline and date filtering. End is optional and makes
	// a record an interval.
	Start, End func(T) time.Time
	// Ending says how much is known about the end of a record: it ended, it is still going, or
	// End is only when it was last seen to go on. Without it every record has ended.
	Ending func(T) Ending
	// Now is the last moment that the records can speak of, such as the time of the last export.
	// What is still going reaches up to it. It is the present unless set.
	Now func() time.Time
	// Zone is the clock that every time of the records is told by, and by which a day begins and ends.
	// Without it each time has its own, which suits records that were written down in several places.
	Zone *time.Location
	// Cause is the ID of the record that led to this one, or "".
	Cause func(T) string
	// Known is when somebody learned of it, or the zero time when that is not recorded. A timeline says for
	// how long nobody knew.
	Known func(T) time.Time
	// Story says that the records are one story, such as the events of an incident. A reader can then go
	// through the timeline moment by moment and see what was true.
	Story bool
	// Weight is how much a record deserves its name on a crowded timeline. Without it, the tone
	// and the length decide.
	Weight func(T) int
	// Skew is how far the clocks of the sources may differ. Records closer together than this
	// are never shown in an order that nobody knows.
	Skew time.Duration
	// Gaps are the stretches of time that the records cannot speak of. Without them, a place without
	// records reads as a quiet one.
	Gaps func() []Gap
	// Source says who or what wrote this record down, such as "Database log", with a link to the
	// place when there is one. An empty label says that nobody recorded it.
	Source func(T) Link
	// Same names what a record is an occurrence of, such as "Settings release" for "Settings release
	// 4471". A timeline counts and compares by it. It is the title unless set.
	Same func(T) string
	// Tone is a record's own emphasis on a timeline. Without it, or when it
	// returns ToneNone, the first toned category of the record is used.
	Tone func(T) Tone
	// Links lists related records, shown on the record.
	Links func(T) []Link
	// Evidence is what shows that a record is what it says, such as the tests of a requirement.
	Evidence func(T) []evidence.Piece
	// Relations name the links between records in both directions, the most important first. The
	// record then shows what it is connected to and how it reaches another, and the list can
	// keep everything that leads to a record or that a record leads to.
	Relations []Relation
	// Parent is the ID of the record that this one is a part of, or "": the request that a call
	// was made in, or the folder of a file. The record then shows its parts and, when they have
	// times, which of them its own time went into.
	Parent func(T) string
	// Keywords are other words that people search for. The search finds the record by
	// them, and nothing shows them.
	Keywords func(T) []string
	// QuietID says that the ID is for programs and addresses. A list then shows only
	// the title, and the record itself shows both.
	QuietID bool
	// Together names what a record belongs to, such as the session of a call, or "". Records of
	// one session are alike, so a comparison counts them as one observation and not as many.
	Together func(T) string
	// Aside keeps some records out of the list until a person asks for them.
	Aside *Aside
	// Views limits and orders the offered views. Empty offers every view the
	// fields support.
	Views []View
	// Default is the starting layout. It cannot hide records.
	Default Query
}

// Aside names records that few people come for, such as archived ones: those with any
// of Values in the category field Key. The list leaves them out, says how many there
// are and offers them. They are never hidden from someone who asks for them: a filter
// on the field, Query.All, a question about what is connected to a record or a link to one of
// them shows them, and a search that finds nothing else shows what it finds among them.
type Aside struct {
	Key    string
	Values []string
	Name   string // what they are called together, such as "archived projects"
}

// Collection is a validated Config. It holds no records and is safe for
// concurrent use.
type Collection[T any] struct {
	day    dayCollection
	cfg    Config[T]
	schema Schema
}

var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,47}$`)

// New validates a declaration.
func New[T any](c Config[T]) (*Collection[T], error) {
	var errs []error
	fail := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	if !keyPattern.MatchString(c.Name) {
		fail("name %q must be lower-case letters, digits, - or _", c.Name)
	}
	if c.ID == nil || c.Title == nil {
		fail("ID and Title are required")
	}
	if c.Start == nil && (c.End != nil || c.Ending != nil || c.Now != nil && !slices.ContainsFunc(c.Fields, func(f Field[T]) bool { return f.days != nil }) && c.Evidence == nil || c.Cause != nil || c.Known != nil || c.Story || c.Weight != nil || c.Skew != 0 || c.Gaps != nil) {
		fail("End, Ending, Now, Cause, Known, Story, Weight, Skew and Gaps need Start")
	}
	if c.Skew < 0 {
		fail("Skew cannot be below zero")
	}
	if len(c.Fields) == 0 {
		fail("at least one field is required")
	}
	s := Schema{Zone: c.Zone, Name: c.Name, One: c.One, Many: c.Many, Prefix: c.Prefix, QuietID: c.QuietID, Timed: c.Start != nil, Skew: c.Skew, Sourced: c.Source != nil, told: c.Now != nil, spans: c.End != nil || c.Ending != nil, Relations: slices.Clone(c.Relations), Nested: c.Parent != nil, Story: c.Story, Linked: c.Links != nil || c.Evidence != nil}
	c.checkRelations(fail)
	if s.One == "" {
		s.One = "record"
	}
	if s.Many == "" {
		s.Many = s.One + "s"
	}
	if c.Zone != nil {
		told := func(get func(T) time.Time) func(T) time.Time {
			if get == nil {
				return nil
			}
			return func(r T) time.Time {
				if t := get(r); !t.IsZero() {
					return t.In(c.Zone)
				}
				return time.Time{}
			}
		}
		c.Start, c.End = told(c.Start), told(c.End)
		if now := c.Now; now != nil {
			c.Now = func() time.Time { return now().In(c.Zone) }
		}
	}
	c.Fields = slices.Clone(c.Fields)
	seen, groupable := map[string]bool{}, 0
	for i, f := range c.Fields {
		c.Fields[i] = f.in(c.Zone)
		in := c.Fields[i].info
		switch {
		case f.get == nil && f.one == nil && f.many == nil && f.days == nil:
			fail("a field was not built with Text, Number, Time, Category, Tags, Daily, Points or Code")
			continue
		case !keyPattern.MatchString(in.Key):
			fail("field key %q must be lower-case letters, digits, - or _", in.Key)
		case seen[in.Key]:
			fail("field key %q is declared twice", in.Key)
		case in.Label == "":
			fail("field %q needs a label", in.Key)
		}
		seen[in.Key] = true
		values := map[string]bool{}
		for i, ch := range in.Choices {
			if ch.Value == "" || values[ch.Value] {
				fail("field %q has an empty or repeated choice %q", in.Key, ch.Value)
			}
			if !ch.Tone.Valid() {
				fail("field %q choice %q has unknown tone %q", in.Key, ch.Value, ch.Tone)
			}
			values[ch.Value] = true
			in.Choices[i].Label = ch.label()
		}
		if in.Kind.Groupable() {
			groupable++
		}
		if in.Kind == KindDays && (len(in.Choices) == 0 || in.Last < 1 || in.Last > MaxDays) {
			fail("field %q needs the values that a day can have, and shows 1 to %d days", in.Key, MaxDays)
		}
		if in.Scaled && in.Kind != KindNumber || in.Mark != "" && in.Kind != KindDays || in.Under && in.Kind != KindText {
			fail("field %q: only a number stands on a scale, only days have signs, and only a text stands below the title", in.Key)
		}
		if in.Limit != nil && (in.Limit.Name == "" || math.IsNaN(in.Limit.At) || math.IsInf(in.Limit.At, 0)) {
			fail("field %q has a limit without a name or a number", in.Key)
		}
		if in.limits > 1 {
			fail("field %q has %d limits, and a scale shows one. Use WarnFrom or WarnBelow", in.Key, in.limits)
		}
		s.Fields = append(s.Fields, in)
	}

	// A former name means one thing only.
	for _, f := range s.Fields {
		for _, was := range f.Was {
			if seen[was] || !keyPattern.MatchString(was) {
				fail("the former key %q of the field %q is the key of another one, or no key", was, f.Key)
			}
			seen[was] = true
		}
		called := map[string]bool{}
		for _, ch := range f.Choices {
			for _, was := range ch.Was {
				if called[was] || was == "" || f.declares(was) {
					fail("the former value %q of the field %q is also another value", was, f.Key)
				}
				called[was] = true
			}
		}
	}

	if c.Aside != nil {
		aside := *c.Aside
		aside.Values = slices.Clone(aside.Values)
		s.Aside = &aside
		if f, _, ok := s.Field(aside.Key); !ok || f.Kind != KindCategory || len(aside.Values) == 0 || aside.Name == "" {
			fail("what is set aside needs a category field, values of it and a name")
		}
	}

	supported := []View{ViewTable}
	if groupable > 0 {
		supported = append(supported, ViewBoard)
	}
	if s.Timed {
		supported = append(supported, ViewTimeline)
	}
	if groupable > 1 {
		supported = append(supported, ViewMatrix)
	}
	s.Views = supported
	if len(c.Views) > 0 {
		s.Views = append([]View(nil), c.Views...)
		for _, v := range c.Views {
			if !slices.Contains(supported, v) {
				fail("the fields do not support a %q view", v)
			}
		}
	}

	d := c.Default.clone()
	if d.Narrowed() || d.Started || d.All || d.Selected != "" || d.Page > 1 {
		fail("the default query cannot filter, select or page")
	}
	if d.View == "" {
		d.View = s.Views[0]
	} else if !slices.Contains(s.Views, d.View) {
		fail("the default view %q is not offered", d.View)
	}
	if d.Size == 0 {
		d.Size = DefaultSize
	}
	for _, key := range []string{d.Group, d.Split} {
		if key != "" && !s.groupable(key) {
			fail("the default groups by %q, which is not a category or tags field", key)
		}
	}
	for _, o := range d.Sort {
		if !seen[o.Key] {
			fail("the default sorts by unknown field %q", o.Key)
		}
	}
	d.Filters, s.Default = nil, d
	if len(errs) > 0 {
		return nil, fmt.Errorf("collection %q: %w", c.Name, errors.Join(errs...))
	}
	for i, f := range c.Fields {
		c.Fields[i] = f.renamed()
	}
	if own := c.Evidence; own != nil {
		c.Evidence = func(it T) []evidence.Piece { return evidence.Named(own(it)) }
	}
	return &Collection[T]{cfg: c, schema: s}, nil
}

// MustNew is New for package-level declarations. It panics on a bad declaration.
func MustNew[T any](c Config[T]) *Collection[T] {
	col, err := New(c)
	if err != nil {
		panic(err)
	}
	return col
}

// Schema describes the collection to renderers, flags and documentation.
func (c *Collection[T]) Schema() Schema { return c.schema }

// Row is one record, ready to draw. Cells follow Schema.Fields.
type Row struct {
	At         int // its place among the records that were given, those beside them last
	ID, Title  string
	Cells      []Cell
	Start, End time.Time // End equals Start for an instant
	Links      []Link
	Evidence   []evidence.Piece
	Ending     Ending    // what is known about the end
	Cause      string    // the ID of the record that led to this one, or ""
	Known      time.Time // when somebody learned of it, or the zero time
	Parent     string    // the ID of the record that this one is a part of, or ""
	Weight     int       // how much it deserves its name on a timeline, or 0 when nobody said
	Tone       Tone      // the record's own emphasis, if it has one
	Source     Link      // who or what wrote it down, or nothing
	Same       string    // what it is an occurrence of: the title, unless the collection says more
}

// About is a line that tells this record from others with a similar name: what its first
// text field says, or its ID.
func (r Row) About(s Schema) string {
	for i, f := range s.Fields {
		if f.Kind == KindText && !r.Cells[i].Missing && r.Cells[i].Text != r.Title {
			return r.Cells[i].Text
		}
	}
	if r.ID == r.Title || s.QuietID {
		return ""
	}
	return r.ID
}

// Group is one value of the grouping field. Count covers every match, while Rows holds only those
// on the current page in a table, and the first [MaxCards] on a board.
type Group struct {
	Choice
	Missing bool // the records with no value
	Count   int
	Rows    []Row
}

// Facet counts the values of one field under every other active filter, so the
// numbers say what choosing a value would show.
type Facet struct {
	Field  FieldInfo
	Values []FacetValue
}

type FacetValue struct {
	Choice
	Count  int
	Active bool
}

// Matrix counts records at each crossing of two fields. Zero is a real answer:
// it is where nothing covers the pair.
type Matrix struct {
	RowField, ColField FieldInfo
	Rows, Cols         []Choice // a trailing empty Value holds missing values
	Counts             [][]int
	RowTotals          []int // distinct records, not a sum of tags
	Max                int
}

// Result is everything a renderer needs.
type Result struct {
	Schema  Schema
	Query   Query // with defaults and clamping applied
	Total   int
	Matched int
	Pages   int
	Rows    []Row   // what this page shows, and every match when paging is off or on a timeline
	Groups  []Group // nil when not grouped
	Matrix  *Matrix // only in the matrix view
	Facets  []Facet
	Undated int // matches the timeline cannot place
	// Zone is where the times of the records are told: their own, or UTC when they are Mixed.
	Zone  *time.Location
	Mixed bool
	Now   time.Time // the last moment that the records can speak of, when they have times
	Gaps  []Gap     // the stretches that they cannot speak of
	// Timeline is what the timeline view is a window on: every match that has a time, also those
	// outside the period. Lanes has the same by group, or is nil when not grouped.
	Timeline []Row
	Lanes    []Group
	// Linked are the records that a filter or a search hides from the timeline, and that led to one
	// that it shows, or that such a one led to. Without them a chain would seem to begin in the middle.
	// What is pinned stays among them for the same reason: someone wants to see it beside the others.
	Linked  []Row
	Aside   int   // records that would match and are set aside
	Near    []Row // when a search finds nothing, up to three that come closest
	Without int   // when the search finds nothing here, how many it finds without filters and dates

	// Rulers and Calendars are what the columns of a table draw on, by the place of the field.
	Rulers    map[int]Ruler
	Calendars map[int]Calendar

	// Columns are the fields that belong in a table, without those that no record of the
	// collection has a value for, and without what is the same for all because the others
	// are set aside.
	Columns []int

	Selected       *Row
	SelectedHidden bool // the selected record does not match the filters
	// All has every record while one is selected that may be connected to others. It is nil when
	// the collection declares neither Relations nor Parent.
	All        []Row
	Prev, Next string
	Problems   []Problem
	// Around says in words what the list keeps because of how records are connected.
	Around []Around
}

// Apply searches, filters, sorts, groups and pages the records.
func (c *Collection[T]) Apply(items []T, q Query) Result { return c.ApplyBeside(items, nil, q) }

// ApplyBeside is Apply for a list that has only the records in the dates of q. beside are the ones
// that q names and that lie outside them, such as a pinned one. See [Query.Names]. They can be shown,
// and they are not counted.
//
// It asks the records themselves, and writes only what a page shows. A list of a hundred thousand
// records therefore takes little more time than the application's own functions.
func (c *Collection[T]) ApplyBeside(items, beside []T, q Query) Result {
	s := c.schema
	q = c.withDefaults(q)
	res := Result{Schema: s, Total: len(items), Pages: 1}
	if len(beside) > 0 {
		items = slices.Concat(items, beside)
	}
	if s.Timed || c.cfg.Evidence != nil {
		res.Now = c.now()
	}
	if s.Timed {
		res.Gaps, res.Problems = c.gaps()
	}
	if u := c.Unheard(q.Filters...); u != nil {
		for _, it := range items {
			u.See(it)
		}
		res.Problems = append(res.Problems, u.Problems()...)
	}
	l := c.look(items)
	repeated, unnamed := l.index()
	if repeated > 0 {
		res.Problems = append(res.Problems, Problem{Message: fmt.Sprintf("%d %s share an ID with another, so only the first can be opened.", repeated, s.Many)})
	}
	if unnamed > 0 {
		res.Problems = append(res.Problems, Problem{Message: fmt.Sprintf("%d %s have no ID and cannot be opened.", unnamed, s.Many)})
	}
	for _, i := range s.Visible() {
		if len(items) == 0 || slices.ContainsFunc(items, c.cfg.Fields[i].known) {
			res.Columns = append(res.Columns, i)
		}
	}
	res.Zone, res.Mixed = l.zone()

	x := l.choose(&q, &res)
	matched := x.matched
	res.Matched, res.Aside = len(matched), len(x.aside)
	if res.Aside > 0 && len(matched) > 1 {
		// What sets the others aside is usually the same for all that are left.
		_, at, _ := s.Field(s.Aside.Key)
		same := c.cfg.Fields[at].one
		if first := same(items[matched[0]]); !slices.ContainsFunc(matched, func(i int32) bool { return same(items[i]) != first }) {
			res.Columns = slices.DeleteFunc(res.Columns, func(i int) bool { return i == at })
		}
	}
	if typed := words.Parse(q.Search); len(matched) == 0 && !typed.Empty() {
		for i := range items {
			if l.score[i] > 0 || l.answers(typed, i) {
				res.Without++
			}
		}
		if res.Without == 0 {
			res.Near = l.nearest(typed)
		}
	}
	if s.Timed {
		for _, i := range matched {
			if c.cfg.Start(items[i]).IsZero() {
				res.Undated++
			}
		}
	}
	res.Facets = l.facets(x, q)
	for i, f := range s.Fields {
		switch {
		case q.View != ViewTable && q.Selected == "" || !f.Scaled && f.Kind != KindDays:
		case f.Kind == KindDays:
			if c := l.calendar(i, matched); c.Days > 0 {
				if res.Calendars == nil {
					res.Calendars, l.days = map[int]Calendar{}, map[int]int{}
				}
				res.Calendars[i], l.days[i] = c, c.Days
			}
		default:
			if c := l.ruler(i, matched); c.High > c.Low {
				if res.Rulers == nil {
					res.Rulers = map[int]Ruler{}
				}
				res.Rulers[i] = c
			}
		}
	}

	by := l.order(matched, q.Sort)
	if q.Selected != "" {
		if i, ok := l.at(q.Selected); ok {
			sel := l.row(int32(i))
			res.Selected = &sel
			if s.connected() {
				res.All = l.all()
			}
			before, after, _, there := beside32(matched, int32(i), by)
			if res.SelectedHidden = !there; there {
				res.Prev, res.Next = l.name(before), l.name(after)
			}
		} else {
			res.Problems = append(res.Problems, Problem{Param: s.Prefix + "sel", Message: fmt.Sprintf("There is no %s %q.", s.One, q.Selected)})
			q.Selected = ""
		}
	}
	q.Full = q.Full && res.Selected != nil

	switch paged := q.Size > 0; {
	case paged && q.View == ViewTable:
		l.page(&res, matched, &q, by)
	case paged && q.View == ViewBoard:
		if q.Group != "" {
			for _, g := range l.lanes(matched, q.Group) {
				g.Rows = l.made(window(g.places, 0, MaxCards, by))
				res.Groups = append(res.Groups, g.Group)
			}
		}
	case paged && q.View == ViewMatrix:
	default:
		slices.SortFunc(matched, by)
		res.Rows = l.made(matched)
		if q.Group != "" {
			res.Groups = l.groups(l.lanes(matched, q.Group), q)
		}
	}
	if q.View == ViewMatrix {
		res.Matrix = l.matrix(matched, q.Group, q.Split)
	}
	if q.View == ViewTimeline {
		l.timeline(&res, matched, x.elsewhere, &q)
	}
	res.Query = q
	return res
}

// timeline adds what the timeline is a window on, what is pinned and what is connected to it.
func (l *look[T]) timeline(res *Result, matched, elsewhere []int32, q *Query) {
	s := l.c.schema
	shown := slices.DeleteFunc(slices.Concat(matched, elsewhere), func(i int32) bool { return l.c.StartOf(l.items[i]).IsZero() })
	res.Timeline = l.made(shown)
	if _, ok := l.at(q.Since); !ok && q.Since != "" {
		res.Problems = append(res.Problems, Problem{Param: s.Prefix + "since", Message: fmt.Sprintf("There is no %s %q to count from.", s.One, q.Since)})
		q.Since = ""
	}
	var pins []string
	for _, id := range q.Pins {
		at, ok := l.at(id)
		if slices.Contains(pins, id) {
			continue
		}
		if !ok || l.c.StartOf(l.items[at]).IsZero() {
			res.Problems = append(res.Problems, Problem{Param: s.Prefix + "pin", Message: map[bool]string{false: fmt.Sprintf("There is no %s %q to pin.", s.One, id), true: fmt.Sprintf("%q has no date, so it cannot be pinned.", id)}[ok]})
			continue
		}
		pins = append(pins, id)
	}
	q.Pins = pins
	res.Linked = l.linked(shown, pins)
	if q.Group != "" {
		for _, g := range l.lanes(shown, q.Group) {
			g.Rows = l.made(g.places)
			res.Lanes = append(res.Lanes, g.Group)
		}
	}
}

func (c *Collection[T]) withDefaults(q Query) Query {
	s, d := c.schema, c.schema.Default
	q = q.clone()
	if q.View == "" {
		q.View = d.View
	}
	if q.Size == 0 {
		q.Size = d.Size
	}
	if q.Sort == nil {
		q.Sort = d.Sort
	}
	// Board and matrix need groups, so fall back to the first fields that work.
	first := func(not string) string {
		for _, f := range s.Fields {
			if f.Kind.Groupable() && f.Key != not {
				return f.Key
			}
		}
		return ""
	}
	if (q.View == ViewBoard || q.View == ViewMatrix) && !s.groupable(q.Group) {
		if q.Group = d.Group; q.Group == "" {
			q.Group = first("")
		}
	}
	if q.View == ViewMatrix && (!s.groupable(q.Split) || q.Split == q.Group) {
		if q.Split = d.Split; q.Split == "" || q.Split == q.Group {
			q.Split = first(q.Group)
		}
	}
	return q
}

func (c *Collection[T]) row(it T) Row {
	r := Row{ID: c.cfg.ID(it), Title: c.title(it), Cells: make([]Cell, len(c.cfg.Fields)), Same: c.same(it)}
	for i, f := range c.cfg.Fields {
		r.Cells[i] = f.cell(it)
	}
	if c.cfg.Tone != nil {
		if t := c.cfg.Tone(it); t.Valid() {
			r.Tone = t
		}
	}
	r.Start, r.End = c.times(it)
	if c.cfg.Ending != nil && !r.Start.IsZero() {
		r.Ending = c.cfg.Ending(it)
	}
	if c.cfg.Cause != nil {
		r.Cause = c.cfg.Cause(it)
	}
	if c.cfg.Known != nil {
		r.Known = c.cfg.Known(it)
	}
	if c.cfg.Parent != nil {
		r.Parent = c.cfg.Parent(it)
	}
	if c.cfg.Weight != nil {
		r.Weight = c.cfg.Weight(it)
	}
	if c.cfg.Source != nil {
		r.Source = c.cfg.Source(it)
	}
	if c.cfg.Links != nil {
		r.Links = c.cfg.Links(it)
	}
	if c.cfg.Evidence != nil {
		r.Evidence = c.cfg.Evidence(it)
	}
	return r
}

// Row is one record as a list shows it, without the list.
func (c *Collection[T]) Row(item T) Row { return c.row(item) }

// Linking is a record with links that lead to what somebody looks for.
type Linking struct {
	ID    string
	Hrefs []string
	Row   func() Row
}

// Linking returns the records with a link, or a source of their evidence, that leads to what is looked for. There can
// be many, so each becomes a row only when somebody asks for it.
func (c *Collection[T]) Linking(items []T, to func(href string) bool) (out []Linking) {
	for _, it := range items {
		var hrefs []string
		add := func(href string) {
			if href != "" && to(href) {
				hrefs = append(hrefs, href)
			}
		}
		if c.cfg.Links != nil {
			for _, l := range c.cfg.Links(it) {
				add(l.Href)
			}
		}
		if c.cfg.Evidence != nil {
			for _, p := range c.cfg.Evidence(it) {
				add(p.Source.Href)
			}
		}
		if hrefs != nil {
			out = append(out, Linking{c.cfg.ID(it), hrefs, func() Row { return c.row(it) }})
		}
	}
	return out
}

func (c *Collection[T]) title(it T) string {
	if t := c.cfg.Title(it); strings.TrimSpace(t) != "" {
		return t
	}
	return c.cfg.ID(it)
}

// same is what a record is an occurrence of: its title, unless the collection says more.
func (c *Collection[T]) same(it T) string {
	if c.cfg.Same != nil {
		if s := strings.TrimSpace(c.cfg.Same(it)); s != "" {
			return s
		}
	}
	return c.title(it)
}

// aside is whether a record is one of those that the collection sets aside.
func (c *Collection[T]) aside(it T) bool {
	_, i, _ := c.schema.Field(c.schema.Aside.Key)
	return slices.Contains(c.schema.Aside.Values, strings.TrimSpace(c.cfg.Fields[i].one(it)))
}

// times returns when the record started and ended. The end is never earlier than
// the start, and both are zero for a record without a date. What is still going has
// lasted until now.
func (c *Collection[T]) times(it T) (start, end time.Time) {
	if c.cfg.Start == nil {
		return
	}
	start = c.cfg.Start(it)
	end = start
	if start.IsZero() {
		return
	}
	if c.cfg.End != nil {
		if e := c.cfg.End(it); e.After(start) {
			end = e
		}
	}
	if c.cfg.Ending != nil && c.cfg.Ending(it) == Going {
		if e := c.now(); e.After(start) {
			end = e
		}
	}
	return start, end
}

// NameOf is the ID of a record and its title.
func (c *Collection[T]) NameOf(it T) (id, title string) {
	id, title = c.cfg.ID(it), strings.TrimSpace(c.cfg.Title(it))
	if title == "" {
		title = id
	}
	return id, title
}

// StartOf is when a record started, or the zero time when that is not known.
func (c *Collection[T]) StartOf(it T) time.Time {
	if c.cfg.Start == nil {
		return time.Time{}
	}
	return c.cfg.Start(it)
}

// ValuesOf returns a function that appends a record's values of a category or tags
// field to a slice: trimmed, distinct and without blank ones, as everywhere else in
// the collection. A record without a value adds nothing. It returns nil when the
// field cannot group records.
func (c *Collection[T]) ValuesOf(key string) func(it T, into []string) []string {
	if _, i, ok := c.schema.Field(key); ok && c.schema.groupable(key) {
		return c.cfg.Fields[i].appendValues
	}
	return nil
}

// DaysOf returns a function that appends what a record was on any day of a days field to a slice. It
// returns nil when there is no such field.
func (c *Collection[T]) DaysOf(key string) func(it T, into []string) []string {
	f, i, ok := c.schema.Field(key)
	if !ok || f.Kind != KindDays {
		return nil
	}
	field := &c.cfg.Fields[i]
	return func(it T, into []string) []string {
		book := field.daybook()
		for _, d := range field.days(it) {
			if at := book.place(d.Was); at >= 0 {
				into = append(into, book.all[at].Value)
			}
		}
		return into
	}
}

// NumberOf returns a function that reads the number in a field of this key, and whether it is
// known. It is nil when there is no such number field.
func (c *Collection[T]) NumberOf(key string) func(it T) (float64, bool) {
	f, i, ok := c.schema.Field(key)
	if !ok || f.Kind != KindNumber {
		return nil
	}
	get := c.cfg.Fields[i].get
	return func(it T) (float64, bool) {
		x := get(it)
		return x.Number, !x.Missing
	}
}

// TogetherOf names what a record belongs to. It is nil when the collection does not say.
func (c *Collection[T]) TogetherOf() func(it T) string { return c.cfg.Together }

// Matcher returns a function that says whether one record passes the search, the
// filters and the dates of q. It agrees with [Collection.Apply], keeps nothing and
// may be called concurrently, so records can be read from a stream of any length.
func (c *Collection[T]) Matcher(q Query) func(T) bool {
	q = q.clone()
	filters := c.keepers(c.schema.tests(q.Filters))
	typed := words.Parse(q.Search)
	dated := !q.From.IsZero() || !q.To.IsZero()
	return func(it T) bool {
		if dated {
			if start, end := c.times(it); !inDates(start, end, q) {
				return false
			}
		}
		if misses(it, filters) != missesNothing {
			return false
		}
		if typed.Empty() {
			return true
		}
		_, ok := typed.Score(c.texts(it, nil)...)
		return ok
	}
}

// setsAside is whether this query leaves some records out until someone asks for them.
func (s Schema) setsAside(q Query) bool {
	return s.Aside != nil && !q.All && q.Reaches == "" && q.Behind == "" && q.Within == "" && q.Titled == "" &&
		!slices.ContainsFunc(q.Filters, func(f Filter) bool { return f.Key == s.Aside.Key })
}

// rank is the declared position of a value; undeclared values follow.
func (f FieldInfo) rank(value string) int {
	if i := slices.IndexFunc(f.Choices, func(c Choice) bool { return c.Value == value }); i >= 0 {
		return i
	}
	return len(f.Choices)
}

// naturalCompare orders text the way people do: case-insensitively, with REQ-9
// before REQ-10.
func naturalCompare(a, b string) int {
	x, y := strings.ToLower(a), strings.ToLower(b)
	for x != "" && y != "" {
		dx, dy := digits(x), digits(y)
		if dx > 0 && dy > 0 {
			nx, ny := strings.TrimLeft(x[:dx], "0"), strings.TrimLeft(y[:dy], "0")
			if n := cmp.Compare(len(nx), len(ny)); n != 0 {
				return n
			}
			if n := strings.Compare(nx, ny); n != 0 {
				return n
			}
			x, y = x[dx:], y[dy:]
			continue
		}
		if x[0] != y[0] {
			return cmp.Compare(x[0], y[0])
		}
		x, y = x[1:], y[1:]
	}
	if n := cmp.Compare(len(x), len(y)); n != 0 {
		return n
	}
	return strings.Compare(a, b)
}

func digits(s string) int {
	n := 0
	for n < len(s) && s[n] >= '0' && s[n] <= '9' {
		n++
	}
	return n
}
