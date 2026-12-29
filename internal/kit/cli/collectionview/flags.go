// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package collectionview turns a collection declaration into a terminal list
// command. Use List.Run for a standalone command or Bind to add the flags to
// an existing flag.FlagSet.
package collectionview

import (
	"flag"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/cli/listpart"
	"github.com/geoffmilleraz/fathom/internal/kit/cli/text"
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/evidence"
)

var formats = []string{"table", "json", "jsonl", "csv", "markdown"}

// Flags holds one invocation's flag values.
type Flags struct {
	schema collection.Schema
	parts  []listpart.Part

	output, view, search, sort, group, split, from, to, columns string
	scale, since, ask, like, when                               string
	pins                                                        []string
	reaches, behind, within, titled                             string
	where, also                                                 []string
	started                                                     bool
	limit                                                       int
	sortSet, all, check                                         bool
	looks                                                       map[string]evidence.Look
}

// complete finds a view that the list offers and nothing here can write.
func complete(s collection.Schema, parts []listpart.Part) error {
	if _, ok := listpart.Find(parts, listpart.Timeline); !ok && slices.Contains(s.Views, collection.ViewTimeline) {
		return fmt.Errorf("collectionview: the list %q offers a timeline, and its Parts have none. Add timelineview.List() of appkit/cli/timelineview, or leave the timeline out of Config.Views", s.Name)
	}
	return nil
}

// Bind adds the flags of a list to a command. parts are what the list can write besides itself: see
// [List]. It panics when the list offers a timeline and none of them is one, as the flag package does for a
// flag that is defined twice.
func Bind(fs *flag.FlagSet, s collection.Schema, parts ...listpart.Part) *Flags {
	if err := complete(s, parts); err != nil {
		panic(err)
	}
	f := &Flags{schema: s, parts: parts}
	fs.StringVar(&f.output, "output", "table", "Output format: "+strings.Join(formats, ", "))
	fs.StringVar(&f.output, "o", "table", "Alias for -output")
	fs.Func("where", "Only records with key=value, or without them with key!=value (repeatable; values of one key are alternatives). A number takes a range, such as took=30..60, 30.. or ..60, and a time one of days, such as due=..2026-01-31", func(value string) error {
		f.where = append(f.where, value)
		return nil
	})
	fs.Func("also", "Narrow again with key=value, beside what -where asks of the same key (repeatable)", func(value string) error {
		f.also = append(f.also, value)
		return nil
	})
	fs.StringVar(&f.view, "view", "table", "Layout: "+strings.Join(f.views(), ", "))
	fs.StringVar(&f.search, "search", "", "Words that must all appear")
	fs.StringVar(&f.search, "s", "", "Alias for -search")
	fs.Func("sort", "Comma-separated sort keys; prefix with - for descending", func(value string) error {
		f.sort, f.sortSet = value, true
		return nil
	})
	fs.StringVar(&f.group, "group", s.Default.Group, "Group by a category or tags field")
	fs.StringVar(&f.split, "split", "", "Count groups against a second field; implies -view matrix")
	if s.Timed {
		fs.StringVar(&f.from, "from", "", "Start date (inclusive)")
		fs.StringVar(&f.to, "to", "", "End date (inclusive)")
		fs.BoolVar(&f.started, "started", false, "-from and -to are about when records started, not when they were running")
	}
	if len(s.Relations) > 0 {
		reaches, behind := "leads to the record with this ID by its links", "the record with this ID leads to"
		if len(s.Relations) == 1 { // then the app's own word says which way it goes
			name := s.Relations[0].Name
			reaches, behind = name+" the record with this ID", "the record with this ID "+name
		}
		fs.StringVar(&f.reaches, "reaches", "", "Only what "+reaches+", directly or through others. With a record: the way from it to that one")
		fs.StringVar(&f.behind, "behind", "", "Only what "+behind+", directly or through others")
	}
	if s.Nested {
		fs.StringVar(&f.within, "within", "", "Only what is a part of the record with this ID, at any depth")
	}
	fs.StringVar(&f.titled, "title", "", "Only "+s.Many+" with exactly this title")
	fs.StringVar(&f.like, "like", "", "Only the same kind of thing as the record with this ID")
	if s.Timed {
		fs.StringVar(&f.when, "when", "", "Only what started in a part of the week, such as \"tue\", \"mon-fri 9-17\" or \"22-06\"")
	}
	if slices.Contains(s.Views, collection.ViewTimeline) {
		fs.StringVar(&f.scale, "scale", "", "Distance on the timeline: real (the default), folded (long silences are cut out) or order (only what came before what); implies -view timeline")
		fs.StringVar(&f.since, "since", "", "Count the times of the timeline from the record with this ID; implies -view timeline")
		fs.StringVar(&f.ask, "ask", "", "Ask the timeline about the open "+s.One+", or else the most important one: "+strings.Join(askNames, ", ")+"; implies -view timeline")
		fs.Func("pin", "Keep the record with this ID in view on the timeline, and measure the time to the others that are pinned. Repeat it for each one; implies -view timeline", func(id string) error {
			f.pins = append(f.pins, id)
			return nil
		})
	}
	if s.Aside != nil {
		fs.BoolVar(&f.all, "all", false, "Also list the "+s.Aside.Name)
	}
	fs.IntVar(&f.limit, "limit", 0, "Maximum records to show (0 for all)")
	fs.StringVar(&f.columns, "columns", "", "Comma-separated field keys in display order")
	return f
}

// views are the layouts that suit a terminal.
func (f *Flags) views() []string {
	views := []string{"table"}
	for _, v := range []collection.View{collection.ViewTimeline, collection.ViewMatrix} {
		if slices.Contains(f.schema.Views, v) {
			views = append(views, string(v))
		}
	}
	return views
}

// UsageError describes invalid input and, when available, suggests a correction.
type UsageError struct {
	Message    string
	Valid      []string
	Suggestion string
}

func (e *UsageError) Error() string {
	msg := e.Message
	if len(e.Valid) > 0 {
		msg += ". Valid values: " + strings.Join(e.Valid, ", ")
	}
	if e.Suggestion != "" {
		msg += fmt.Sprintf(". Did you mean %q?", e.Suggestion)
	}
	return msg
}

func invalid(message, input string, valid []string) *UsageError {
	e := &UsageError{Message: message, Valid: valid}
	if at, _ := text.Closest(input, valid); at >= 0 {
		e.Suggestion = valid[at]
	}
	return e
}

// What a field has to be good for.
func anything(collection.Kind) bool { return true }

func (f *Flags) keys(good func(collection.Kind) bool) []string {
	var keys []string
	for _, field := range f.schema.Fields {
		if good(field.Kind) {
			keys = append(keys, field.Key)
		}
	}
	return keys
}

func (f *Flags) validateKey(key string, good func(collection.Kind) bool, expected string) error {
	field, _, exists := f.schema.Field(f.schema.Key(key))
	if !exists {
		return invalid(fmt.Sprintf("Unknown field %q", key), key, f.keys(good))
	}
	if !good(field.Kind) {
		return invalid(fmt.Sprintf("Field %q is %s; expected a %s field", key, field.Kind, expected), key, f.keys(good))
	}
	return nil
}

// Query validates the flags and parses their values with the collection's URL
// parser, so filtering and date boundaries are shared with web views.
func (f *Flags) Query() (collection.Query, error) {
	if !slices.Contains(formats, f.output) {
		return collection.Query{}, invalid(fmt.Sprintf("Unknown output format %q", f.output), f.output, slices.Clone(formats))
	}
	if !slices.Contains(f.views(), f.view) {
		return collection.Query{}, invalid(fmt.Sprintf("Unknown view %q", f.view), f.view, f.views())
	}
	if f.view == "matrix" && f.split == "" {
		f.split = f.schema.Default.Split
	}
	if _, ok := scales[f.scale]; !ok && f.scale != "" {
		return collection.Query{}, invalid(fmt.Sprintf("Unknown scale %q", f.scale), f.scale, slices.Clone(scaleNames))
	}
	if f.ask != "" && !slices.Contains(askNames, f.ask) {
		return collection.Query{}, invalid(fmt.Sprintf("Unknown question %q", f.ask), f.ask, slices.Clone(askNames))
	}
	if len(f.pins) > collection.MostPins {
		return collection.Query{}, &UsageError{Message: fmt.Sprintf("No more than %d can be pinned, and there are %d", collection.MostPins, len(f.pins))}
	}
	timed := f.scale != "" || f.since != "" || f.ask != "" || len(f.pins) > 0
	if timed && (f.view == "matrix" || f.split != "") {
		return collection.Query{}, &UsageError{Message: "-scale, -since, -ask and -pin are about a timeline, and a matrix has none. Leave them out, or leave out -split and use -view timeline"}
	}
	if f.limit < 0 {
		return collection.Query{}, &UsageError{Message: "Limit must be zero or greater"}
	}
	params := url.Values{}
	put := func(name, value string) { params.Set(f.schema.Prefix+name, value) }
	put("q", f.search)
	put("from", f.from)
	put("to", f.to)
	put("reaches", f.reaches)
	put("behind", f.behind)
	put("within", f.within)
	put("title", f.titled)
	put("like", f.like)
	put("when", f.when)
	for _, alias := range []struct{ name, key string }{{"group", f.group}, {"split", f.split}} {
		if alias.key == "" {
			continue
		}
		if err := f.validateKey(alias.key, collection.Kind.Groupable, "category or tags"); err != nil {
			return collection.Query{}, err
		}
		put(alias.name, alias.key)
	}
	if f.split != "" && (f.group == "" || f.group == f.split) {
		return collection.Query{}, &UsageError{Message: "Split requires a different group field", Valid: f.keys(collection.Kind.Groupable)}
	}
	if f.sortSet {
		for _, part := range strings.Split(f.sort, ",") {
			if part == "" && f.sort == "" {
				continue
			}
			if err := f.validateKey(strings.TrimPrefix(part, "-"), anything, ""); err != nil {
				return collection.Query{}, err
			}
		}
		put("sort", f.sort)
	}
	// The names are those of the address: f.key for the alternatives, f.key.not for
	// what is left out and f.key.2 and on for each further filter on the same field.
	for _, filter := range f.where {
		key, value, ok := strings.Cut(filter, "=")
		if !ok {
			return collection.Query{}, invalid(fmt.Sprintf("Expected key=value or key!=value in %q", filter), key, f.keys(collection.Kind.Filterable))
		}
		key, not := strings.CutSuffix(key, "!")
		if err := f.validateKey(key, collection.Kind.Filterable, "category, tags or number"); err != nil {
			return collection.Query{}, err
		}
		value = f.typed(key, value)
		if not {
			key += ".not"
		}
		params.Add(f.schema.Prefix+"f."+key, value)
	}
	further := map[string]int{}
	for _, filter := range f.also {
		key, value, ok := strings.Cut(filter, "=")
		if !ok || strings.HasSuffix(key, "!") {
			return collection.Query{}, invalid(fmt.Sprintf("Expected key=value in -also %q. To leave a value out, use -where key!=value", filter), key, f.keys(collection.Kind.Filterable))
		}
		if err := f.validateKey(key, collection.Kind.Filterable, "category, tags or number"); err != nil {
			return collection.Query{}, err
		}
		further[key]++
		put(fmt.Sprintf("f.%s.%d", key, further[key]+1), f.typed(key, value))
	}
	if f.started {
		if f.from == "" && f.to == "" {
			return collection.Query{}, &UsageError{Message: "-started says what -from and -to are about, so give one of them"}
		}
		put("dates", "started")
	}
	if f.columns != "" {
		for _, key := range strings.Split(f.columns, ",") {
			if err := f.validateKey(key, anything, ""); err != nil {
				return collection.Query{}, err
			}
		}
	}
	put("group", f.group)
	put("split", f.split)
	if f.all {
		put("all", "1")
	}
	q, problems := f.schema.ParseQuery(params)
	if len(problems) != 0 {
		return collection.Query{}, &UsageError{Message: problems[0].Message}
	}
	switch {
	case f.split != "":
		q.View = collection.ViewMatrix
	case timed:
		q.View = collection.ViewTimeline
	default:
		q.View = collection.View(f.view)
	}
	q.Scale, q.Since, q.Ask, q.Pins = scales[f.scale], f.since, collection.Ask(f.ask), slices.Clone(f.pins)
	return q.Unpaged(), nil
}

// typed is the value that a person means who types what the table shows.
func (f *Flags) typed(key, value string) string {
	field, _, _ := f.schema.Field(f.schema.Key(key))
	return field.Typed(value)
}

// Completions returns choices for value-taking flags. The prefix can include
// preceding comma-separated keys, a descending sort marker or a filter key.
func (f *Flags) Completions(name, prefix string) []string {
	var choices []string
	var start string
	switch name {
	case "output", "o":
		choices = formats
	case "view":
		choices = f.views()
	case "scale":
		choices = scaleNames
	case "ask":
		choices = askNames
	case "where", "also":
		if typed, _, ok := strings.Cut(prefix, "="); ok {
			field, _, found := f.schema.Field(strings.TrimSuffix(typed, "!"))
			if found && field.Kind.Groupable() {
				for _, choice := range field.Choices {
					choices = append(choices, typed+"="+choice.Value)
				}
			}
		} else {
			for _, key := range f.keys(collection.Kind.Filterable) {
				choices = append(choices, key+"=")
			}
		}
	case "group", "split":
		choices = f.keys(collection.Kind.Groupable)
	case "sort", "columns":
		if i := strings.LastIndexByte(prefix, ','); i >= 0 {
			start = prefix[:i+1]
		}
		if name == "sort" && strings.HasPrefix(prefix[len(start):], "-") {
			start += "-"
		}
		choices = f.keys(anything)
	}
	var matches []string
	for _, choice := range choices {
		full := start + choice
		if strings.HasPrefix(full, prefix) {
			matches = append(matches, full)
		}
	}
	return matches
}
