// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/clock"
	"github.com/geoffmilleraz/fathom/internal/kit/verdict"
)

// Tone is the semantic emphasis of a value. Renderers map it to a color role
// and always pair it with text, so meaning never depends on color alone.
type Tone string

const (
	ToneNone     Tone = ""
	ToneAccent   Tone = "accent"
	TonePositive Tone = "positive"
	ToneCaution  Tone = "caution"
	ToneDanger   Tone = "danger"
	ToneInfo     Tone = "info"
	ToneMuted    Tone = "muted"
	ToneUnknown  Tone = "unknown" // nobody knows; an outline where danger is filled
)

// Valid reports whether the kit knows this tone, including the default.
func (t Tone) Valid() bool {
	switch t {
	case ToneNone, ToneAccent, TonePositive, ToneCaution, ToneDanger, ToneInfo, ToneMuted, ToneUnknown:
		return true
	}
	return false
}

// Kind says how a field compares, aligns, filters and exports.
type Kind string

const (
	KindText     Kind = "text"
	KindNumber   Kind = "number"
	KindTime     Kind = "time"
	KindCategory Kind = "category" // one value from a small set
	KindTags     Kind = "tags"     // any number of values from a small set
	KindPoints   Kind = "points"   // a list of sentences, only on the record itself
	KindCode     Kind = "code"     // lines to copy as they are, only on the record itself
	KindDays     Kind = "days"     // one value from a small set for each of some days
)

// Groupable reports whether records can be grouped and filtered by this kind.
func (k Kind) Groupable() bool { return k == KindCategory || k == KindTags }

// Filterable reports whether a filter can name values of this kind. For a number the values
// are stretches, such as "30..60". See [Stretch]. For days they say on which one, "2026-03-14:down", or
// only what it was: "down".
func (k Kind) Filterable() bool {
	return k.Groupable() || k == KindNumber || k == KindTime || k == KindDays
}

// Choice is one value of a category or tags field. Declaring choices fixes their
// order and keeps empty ones visible, which is how a gap shows up in a matrix.
type Choice struct {
	Value string
	Label string // defaults to Value
	Tone  Tone
	Means string   // what the value means, in a sentence or two, for a person who asks
	Was   []string // what the value was called before, so that a saved link still works
}

func (c Choice) label() string {
	if c.Label != "" {
		return c.Label
	}
	return c.Value
}

// Cell is one field of one record, already formatted, with its raw value kept
// for comparison and export.
type Cell struct {
	Text    string
	Number  float64
	Time    time.Time
	Values  []Choice
	Points  []string // the sentences of a points field. Text joins them.
	Days    []DayCell
	Usual   *Usual // where a number usually is, when that is known
	Missing bool
}

// Field reads one value from a record of type T. Build it with [Text], [Number],
// [Time], [Date], [Category], [Verdict], [Tags], [Daily], [Points] or [Code] so the getter's type is checked by the compiler.
type Field[T any] struct {
	info  FieldInfo
	get   func(T) Cell
	one   func(T) string   // a category's raw value
	many  func(T) []string // a tags field's raw values
	late  func(T) bool     // whether a time is only the latest it can have been
	days  func(T) []Day
	marks func(T) []time.Time
	usual func(T) (low, high float64, known bool)

	dated bool // a time that is a whole day
}

// FieldInfo is the part of a field that renderers need.
type FieldInfo struct {
	Key        string // stable name in URLs, flags and exports
	Label      string
	Help       string
	Kind       Kind
	Unit       string
	Choices    []Choice
	DetailOnly bool     // shown on the record, not in the table
	PartOf     string   // the key of the number that this one goes into, or ""
	Was        []string // the keys it had before
	Empty      string   // what a record without a value says, "Nobody yet", or "" for "No owner" in a filter and "Not recorded" in a record
	Under      bool     // written below the title in a table, and not in a column of its own

	Scaled bool   // the numbers stand on one scale that all rows share
	Limit  *Limit // where they begin to ask for attention, or nil
	Usual  bool   // a record can say where its number usually is
	Mark   string // what a sign below a day means, or ""
	Last   int    // how many days a strip shows at most

	layout string
	digits int
	limits int            // how many were declared
	zone   *time.Location // the one clock of the records, or nil
}

// Text declares free text. An empty string is a missing value.
func Text[T any](key, label string, get func(T) string) Field[T] {
	return Field[T]{
		info: FieldInfo{Key: key, Label: label, Kind: KindText},
		get: func(r T) Cell {
			s := get(r)
			return Cell{Text: s, Missing: strings.TrimSpace(s) == ""}
		},
	}
}

// Points declares a list of sentences, such as what is known to be missing. It is shown
// on the record itself and not in the table.
func Points[T any](key, label string, get func(T) []string) Field[T] {
	return Field[T]{
		info: FieldInfo{Key: key, Label: label, Kind: KindPoints, DetailOnly: true},
		get: func(r T) Cell {
			var c Cell
			for _, s := range get(r) {
				if s = strings.TrimSpace(s); s != "" {
					c.Points = append(c.Points, s)
				}
			}
			c.Text, c.Missing = strings.Join(c.Points, " "), len(c.Points) == 0
			return c
		},
	}
}

// Code declares lines that a reader copies as they are, such as a command, a query or
// a few lines of a program. It is shown on the record itself and not in the table.
func Code[T any](key, label string, get func(T) string) Field[T] {
	return Field[T]{
		info: FieldInfo{Key: key, Label: label, Kind: KindCode, DetailOnly: true},
		get: func(r T) Cell {
			s := strings.Trim(get(r), "\n")
			return Cell{Text: s, Missing: strings.TrimSpace(s) == ""}
		},
	}
}

// Number declares a quantity. The getter's second result is false when the value
// is unknown, so an unknown is never shown, sorted or exported as zero. An infinite number, or one
// with three hundred digits, is a mistake of the source and not known either.
func Number[T any](key, label string, get func(T) (float64, bool)) Field[T] {
	f := Field[T]{info: FieldInfo{Key: key, Label: label, Kind: KindNumber, digits: -1}}
	f.get = func(r T) Cell {
		n, ok := get(r)
		if !ok || !(math.Abs(n) < 1e300) { // also NaN
			return Cell{Missing: true}
		}
		return Cell{Number: n}
	}
	return f
}

// Time declares an instant. The zero time is a missing value.
func Time[T any](key, label string, get func(T) time.Time) Field[T] {
	return Field[T]{
		info: FieldInfo{Key: key, Label: label, Kind: KindTime, layout: "2006-01-02 15:04"},
		get: func(r T) Cell {
			t := get(r)
			return Cell{Time: t, Missing: t.IsZero()}
		},
	}
}

// Date declares a day without a time of day, such as a due date. It is the day that the time's own
// clock tells, whatever the zone of the collection. The zero time is a missing value.
func Date[T any](key, label string, get func(T) time.Time) Field[T] {
	f := Time(key, label, get)
	f.info.layout, f.dated = time.DateOnly, true
	return f
}

// in tells every time of the field by one clock.
func (f Field[T]) in(zone *time.Location) Field[T] {
	if f.info.Kind == KindDays {
		f.info.zone = zone
	}
	if f.info.Kind != KindTime || zone == nil {
		return f
	}
	get, dated := f.get, f.dated
	f.info.zone = zone
	f.get = func(r T) Cell {
		c := get(r)
		switch {
		case c.Missing:
		case dated:
			c.Time = DayIn(c.Time, zone)
		default:
			c.Time = c.Time.In(zone)
		}
		return c
	}
	return f
}

// DayIn is the beginning, in a zone, of the day that a time's own clock tells.
func DayIn(t time.Time, zone *time.Location) time.Time {
	y, m, d := t.Date()
	return clock.Midnight(y, m, d, zone)
}

// Category declares one value from a small set. Undeclared values still appear,
// after the declared ones.
func Category[T any](key, label string, get func(T) string, choices ...Choice) Field[T] {
	return Field[T]{info: FieldInfo{Key: key, Label: label, Kind: KindCategory, Choices: slices.Clone(choices)}, one: get}
}

// Verdict declares how something stands, in the words of the verdict package and with the
// worst first. An answer that has become too old shows as not known.
func Verdict[T any](key, label string, get func(T) verdict.Verdict) Field[T] {
	var choices []Choice
	for _, s := range verdict.States() {
		choices = append(choices, Choice{Value: s.Code(), Label: s.Label(), Tone: Tone(s.Tone()), Means: s.Means()})
	}
	return Category(key, label, func(r T) string { return get(r).AsOf(time.Now()).State.Code() }, choices...)
}

// Tags declares any number of values from a small set.
func Tags[T any](key, label string, get func(T) []string, choices ...Choice) Field[T] {
	return Field[T]{info: FieldInfo{Key: key, Label: label, Kind: KindTags, Choices: slices.Clone(choices)}, many: get}
}

// appendValues adds the record's distinct values, without blank ones, to into.
func (f Field[T]) appendValues(r T, into []string) []string {
	if f.one != nil {
		if v := strings.TrimSpace(f.one(r)); v != "" {
			into = append(into, v)
		}
		return into
	}
	start := len(into)
	for _, v := range f.many(r) {
		if v = strings.TrimSpace(v); v != "" && !slices.Contains(into[start:], v) {
			into = append(into, v)
		}
	}
	return into
}

// known is whether the record has a value for this field.
func (f Field[T]) known(r T) bool {
	switch {
	case f.one != nil:
		return strings.TrimSpace(f.one(r)) != ""
	case f.many != nil:
		return slices.ContainsFunc(f.many(r), func(v string) bool { return strings.TrimSpace(v) != "" })
	case f.days != nil:
		return len(f.days(r)) > 0
	}
	return !f.get(r).Missing
}

// keeps is the question whether a filter on this field lets a record through. It gives the same
// answer as test.passes on the record's cell, without writing one.
func (f Field[T]) keeps(filter test) func(T) bool {
	switch {
	case f.one != nil && len(filter.Values) == 1:
		return func(r T) bool { return (strings.TrimSpace(f.one(r)) == filter.Values[0]) != filter.Not }
	case f.one != nil:
		return func(r T) bool { return slices.Contains(filter.Values, strings.TrimSpace(f.one(r))) != filter.Not }
	case f.days != nil:
		return func(r T) bool {
			// Most records never were it, and then no strip is written. "" asks for those without any day.
			book := f.daybook()
			if !slices.Contains(filter.Values, "") && !slices.ContainsFunc(f.days(r), func(d Day) bool {
				at := book.place(d.Was)
				return at >= 0 && !d.On.IsZero() && slices.ContainsFunc(filter.days, func(o onDays) bool { return o.once(f.day(d.On), book.all[at].Value) })
			}) {
				return filter.Not
			}
			return filter.passes(f.cell(r))
		}
	case f.many == nil:
		return func(r T) bool { return filter.passes(f.get(r)) }
	}
	return func(r T) bool {
		missing, hit := true, false
		for _, v := range f.many(r) {
			if v = strings.TrimSpace(v); v != "" {
				missing, hit = false, hit || slices.Contains(filter.Values, v)
			}
		}
		return (hit || missing && slices.Contains(filter.Values, "")) != filter.Not
	}
}

// Choice describes one value of the field: as declared, as itself when it was not
// declared, and in words such as "No owner" when it is empty.
func (f FieldInfo) Choice(value string) Choice {
	if value == "" {
		return Choice{Label: cmp.Or(f.Empty, "No "+strings.ToLower(f.Label)), Tone: ToneMuted}
	}
	for _, c := range f.Choices {
		if c.Value == value {
			c.Label = c.label()
			return c
		}
	}
	if f.Kind == KindNumber {
		if s, ok := ParseStretch(value); ok {
			return Choice{Value: value, Label: f.stretchLabel(s)}
		}
	}
	if f.Kind == KindTime {
		if s, ok := parseSpan(value, f.zone); ok {
			return Choice{Value: value, Label: s.label(f.zone)}
		}
	}
	if f.Kind == KindDays {
		if d, ok := f.parseOnDays(value); ok && !d.any {
			return Choice{Value: value, Label: d.label(f)}
		}
	}
	return Choice{Value: value, Label: value}
}

// Nothing is what stands where a record has no value, so that nobody takes it for a mistake of the
// page: "No owner", or "Due not recorded".
func (f FieldInfo) Nothing() string {
	if f.Kind.Groupable() {
		return f.Choice("").Label
	}
	return f.Label + " not recorded"
}

// WithHelp says what the field means, in a sentence or two, for a person who asks.
func (f Field[T]) WithHelp(s string) Field[T] { f.info.Help = s; return f }

// WithEmpty says in words what it means when a record has no value: "Nobody yet".
func (f Field[T]) WithEmpty(s string) Field[T] { f.info.Empty = s; return f }

// WithUnit adds a unit shown with a number, such as "ms", "%" or "$". Money has its sign
// in front, "$0.012", also when the unit is a code such as USD or EUR.
func (f Field[T]) WithUnit(s string) Field[T] { f.info.Unit = s; return f }

// WithDigits fixes the decimal places of a number.
func (f Field[T]) WithDigits(n int) Field[T] { f.info.digits = n; return f }

// WithLayout sets the Go time layout used to display an instant.
func (f Field[T]) WithLayout(s string) Field[T] { f.info.layout = s; return f }

// OrBefore writes "or before" after a time that is only the latest it can have been, such as the moment
// at which somebody found that a thing was broken.
func (f Field[T]) OrBefore(late func(T) bool) Field[T] { f.late = late; return f }

// PartOf says that this field goes into the number of another field or measure, as the words
// that were sent go into the cost of a call. Dear calls then always have more of it, which
// explains nothing, so a comparison shows it as the way the cost came about and never as a reason.
func (f Field[T]) PartOf(key string) Field[T] { f.info.PartOf = key; return f }

// OnDetail keeps a field off the table and shows it on the record itself.
func (f Field[T]) OnDetail() Field[T] { f.info.DetailOnly = true; return f }

// UnderTitle writes the text below the title of the record in a table, so that it takes no column.
func (f Field[T]) UnderTitle() Field[T] { f.info.Under = true; return f }

func (f Field[T]) cell(r T) Cell {
	if f.info.Kind.Groupable() {
		var c Cell
		var labels []string
		for _, v := range f.appendValues(r, nil) {
			choice := f.info.Choice(v)
			c.Values, labels = append(c.Values, choice), append(labels, choice.Label)
		}
		c.Text, c.Missing = strings.Join(labels, ", "), len(c.Values) == 0
		return c
	}
	if f.days != nil {
		days := f.strip(r)
		return Cell{Days: days, Text: f.info.DaysText(days, 0), Missing: len(days) == 0}
	}
	c := f.get(r)
	if c.Missing {
		return c
	}
	if f.usual != nil {
		if low, high, ok := f.usual(r); ok && math.Abs(low) < 1e300 && math.Abs(high) < 1e300 {
			c.Usual = &Usual{min(low, high), max(low, high)}
		}
	}
	switch f.info.Kind {
	case KindNumber:
		if text, ok := Lasting(c.Number, f.info.Unit); ok && f.info.digits < 0 {
			c.Text = text
		} else {
			c.Text = WithUnit(formatNumber(c.Number, f.info.digits), f.info.Unit)
		}
	case KindTime:
		c.Text = c.Time.Format(f.info.layout)
		if f.late != nil && f.late(r) {
			c.Text += " or before"
		}
	}
	return c
}

// text is what a person reads in the cell.
func (f Field[T]) text(r T) string {
	if f.days != nil {
		return "" // nearly every record worked on some day, so a search would find them all
	}
	if f.one == nil {
		return f.cell(r).Text
	}
	if v := strings.TrimSpace(f.one(r)); v != "" {
		return f.info.Choice(v).Label
	}
	return ""
}

var currencies = map[string]string{
	"$": "$", "USD": "$", "€": "€", "EUR": "€", "£": "£", "GBP": "£", "¥": "¥", "JPY": "¥",
}

// Currency is the sign written before an amount in this unit, and whether it is money.
func Currency(unit string) (sign string, ok bool) {
	sign, ok = currencies[unit]
	return sign, ok
}

// WithUnit joins a number that is already written with its unit: "$0.012", "-$5", "4.2%"
// or "12 ms". Every view uses it, so an amount looks the same in a list and in a chart.
func WithUnit(number, unit string) string {
	if sign, ok := Currency(unit); ok {
		if rest, below := strings.CutPrefix(number, "-"); below {
			return "-" + sign + rest
		}
		return sign + number
	}
	switch unit {
	case "":
		return number
	case "%":
		return number + "%"
	}
	return number + " " + unit
}

func formatNumber(n float64, digits int) string {
	s := strconv.FormatFloat(n, 'f', digits, 64)
	sign, frac := "", ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s, frac = s[:i], s[i:]
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s + frac
}

// Amount writes a number the way a person reads it: thousands separated, and only as many
// decimals as its size deserves. [WithUnit] adds the unit.
func Amount(v float64) string {
	if math.IsNaN(v) {
		return "no data"
	}
	if v == 0 {
		return "0" // also for negative zero
	}
	places := 0
	switch a := math.Abs(v); {
	case math.IsInf(v, 0), a == math.Trunc(a):
	case a < 0.000001:
		return strconv.FormatFloat(v, 'g', 2, 64)
	case a < 1:
		// Two digits that count, so a small value never reads as zero.
		places = 1 - int(math.Floor(math.Log10(a)))
	case a < 100:
		places = 1
	}
	s := strconv.FormatFloat(v, 'f', places, 64)
	if places > 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	whole, frac, _ := strings.Cut(s, ".")
	sign := ""
	if strings.HasPrefix(whole, "-") {
		sign, whole = "-", whole[1:]
	}
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	if frac != "" {
		return sign + whole + "." + frac
	}
	return sign + whole
}
