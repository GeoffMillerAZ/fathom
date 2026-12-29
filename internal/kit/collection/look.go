// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"cmp"
	"hash/maphash"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/internal/words"
)

// MaxCards bounds the cards in one column of a board. What is hidden is counted, with a link to all of
// them.
const MaxCards = 12

// look is one question asked of many records. It works with their places in the list. A Row, which
// has every field as text, is only made for a record that somebody will see.
type look[T any] struct {
	c     *Collection[T]
	items []T
	ids   []string
	table []int32 // from the hash of an ID to 1 + the place of the first record that has it
	seed  maphash.Seed
	rows  []*Row
	score []int // how well each record answers the search, or nil
	texts []words.Text
	days  map[int]int // how many days the strips of a field show
}

func (c *Collection[T]) look(items []T) *look[T] {
	return &look[T]{c: c, items: items, ids: make([]string, len(items)), seed: maphash.MakeSeed()}
}

// Choose returns the records that the list of q shows on all its pages together, in the same order. It
// writes none of them, so it takes little more time than the application's own functions.
func (c *Collection[T]) Choose(items []T, q Query) []T {
	q = c.withDefaults(q.Unpaged())
	q.View = "" // the one that writes nothing
	l := c.look(items)
	l.index()
	res := Result{Schema: c.schema}
	res.Zone, res.Mixed = l.zone()
	matched := l.choose(&q, &res).matched
	slices.SortFunc(matched, l.order(matched, q.Sort))
	out := make([]T, len(matched))
	for n, i := range matched {
		out[n] = items[i]
	}
	return out
}

// CountBy counts records by the values of a category or tags field: every declared value in its order,
// then others that were found, then the records without one. A record with several tags counts for each.
func (c *Collection[T]) CountBy(items []T, key string) []Group {
	info, field, ok := c.schema.Field(key)
	if !ok || !info.Kind.Groupable() {
		return nil
	}
	l := c.look(items)
	every := make([]int32, len(items))
	for i := range every {
		every[i] = int32(i)
	}
	t := l.tally(every, field)
	var out []Group
	for _, choice := range info.choices(t) {
		out = append(out, Group{Choice: choice, Missing: choice.Value == "", Count: t.count(choice.Value)})
	}
	return out
}

// index reads the IDs, and counts the records that share one or have none.
func (l *look[T]) index() (repeated, unnamed int) {
	size := 16
	for size < 2*len(l.items) {
		size *= 2
	}
	l.table = make([]int32, size)
	for i, it := range l.items {
		id := l.c.cfg.ID(it)
		if dayOn {
			id = l.c.dayID(i, id)
		}
		if l.ids[i] = id; id == "" {
			unnamed++
			continue
		}
		at := l.slot(id)
		if l.table[at] != 0 {
			repeated++
			continue
		}
		l.table[at] = int32(i) + 1
	}
	return repeated, unnamed
}

func (l *look[T]) slot(id string) int {
	mask := len(l.table) - 1
	at := int(maphash.String(l.seed, id)) & mask
	for l.table[at] != 0 && l.ids[l.table[at]-1] != id {
		at = (at + 1) & mask
	}
	return at
}

// at is where the record with this ID is.
func (l *look[T]) at(id string) (int, bool) {
	if id == "" {
		return 0, false
	}
	i := l.table[l.slot(id)]
	return int(i) - 1, i != 0
}

// write puts the row of a record into a place of its own. A record is only written once, so its
// row on a page and the one in a group share their cells.
func (l *look[T]) write(i int32, into *Row) {
	if l.rows == nil {
		l.rows = make([]*Row, len(l.items))
	}
	if l.rows[i] != nil {
		*into = *l.rows[i]
		return
	}
	*into = l.c.row(l.items[i])
	if dayOn {
		into.ID = l.c.dayID(int(i), into.ID)
		into.Title = l.c.dayTitle(into.Title)
	}
	for at := range l.c.cfg.Fields {
		if f := &l.c.cfg.Fields[at]; f.days != nil {
			into.Cells[at] = f.shown(into.Cells[at], l.c.now(), l.days[at])
		}
	}
	into.At, l.rows[i] = int(i), into
}

func (l *look[T]) row(i int32) (r Row) { l.write(i, &r); return r }

func (l *look[T]) made(places []int32) []Row {
	out := make([]Row, len(places))
	for n, i := range places {
		l.write(i, &out[n])
	}
	return out
}

func (l *look[T]) all() []Row {
	out := make([]Row, len(l.items))
	for i := range out {
		l.write(int32(i), &out[i])
	}
	return out
}

func (l *look[T]) name(i int32) string {
	if i < 0 {
		return ""
	}
	return l.ids[i]
}

// answers is whether a record answers the search, and remembers how well.
func (l *look[T]) answers(typed words.Query, i int) (ok bool) {
	if l.texts = l.c.texts(l.items[i], l.texts[:0]); !typed.Could(l.texts...) {
		return false
	}
	l.score[i], ok = typed.Score(l.texts...)
	return ok
}

// nearest are the records that share the most with a search that found nothing.
func (l *look[T]) nearest(typed words.Query) []Row {
	var near []int32
	for i := range l.items {
		l.texts = l.c.texts(l.items[i], l.texts[:0])
		if l.score[i] = typed.Near(l.texts...); l.score[i] > 0 && l.ids[i] != "" {
			near = append(near, int32(i))
		}
	}
	return l.made(window(near, 0, 3, l.order(near, nil)))
}

// texts are what a search looks in. The name counts most, then the words people search
// for, then everything else.
func (c *Collection[T]) texts(it T, into []words.Text) []words.Text {
	keywords := ""
	if c.cfg.Keywords != nil {
		keywords = strings.Join(c.cfg.Keywords(it), "\n")
	}
	into = append(into, words.Text{In: c.title(it), Weight: 8}, words.Text{In: c.cfg.ID(it), Weight: 4}, words.Text{In: keywords, Weight: 3})
	for _, f := range c.cfg.Fields {
		into = append(into, words.Text{In: f.text(it), Weight: 1})
	}
	return into
}

// What a record misses: nothing, the filters on one field, whose place it then is, or on several.
const (
	missesNothing = -1
	missesMore    = -2
)

type keeper[T any] struct {
	at   int
	pass func(T) bool
}

func (c *Collection[T]) keepers(filters []test) []keeper[T] {
	out := make([]keeper[T], len(filters))
	for i, f := range filters {
		out[i] = keeper[T]{f.at, c.cfg.Fields[f.at].keeps(f)}
	}
	return out
}

func misses[T any](it T, filters []keeper[T]) int16 {
	at := missesNothing
	for _, f := range filters {
		if f.at == at || f.pass(it) {
			continue
		}
		if at != missesNothing {
			return missesMore
		}
		at = f.at
	}
	return int16(at)
}

// tally counts the values of one field. Most fields have few, and those are quicker to compare
// one by one than to look up.
type tally struct {
	values  []string
	counts  []int
	places  map[string]int
	missing int
}

func (t *tally) place(v string) int {
	if t.places == nil {
		for i, x := range t.values {
			if x == v {
				return i
			}
		}
	} else if i, ok := t.places[v]; ok {
		return i
	}
	t.values, t.counts = append(t.values, v), append(t.counts, 0)
	last := len(t.values) - 1
	if t.places != nil {
		t.places[v] = last
	} else if len(t.values) > 12 {
		t.places = make(map[string]int, 32)
		for i, x := range t.values {
			t.places[x] = i
		}
	}
	return last
}

func (t *tally) add(values []string) {
	if len(values) == 0 {
		t.missing++
	}
	for _, v := range values {
		t.counts[t.place(v)]++
	}
}

// find is where a value stands, or -1.
func (t *tally) find(value string) int {
	if t.places == nil {
		return slices.Index(t.values, value)
	}
	if i, ok := t.places[value]; ok {
		return i
	}
	return -1
}

func (t *tally) count(value string) int {
	if value == "" {
		return t.missing
	}
	if i := t.find(value); i >= 0 {
		return t.counts[i]
	}
	return 0
}

// choices lists declared values in order, then undeclared ones that were counted,
// then an empty Choice when some records have no value.
func (f FieldInfo) choices(t *tally) []Choice {
	out := slices.Clone(f.Choices)
	var extra []Choice
	for _, v := range t.values {
		if !f.declares(v) {
			extra = append(extra, f.Choice(v))
		}
	}
	slices.SortFunc(extra, func(a, b Choice) int { return naturalCompare(a.Label, b.Label) })
	out = append(out, extra...)
	if t.missing > 0 {
		out = append(out, f.Choice(""))
	}
	return out
}

func (l *look[T]) tally(places []int32, field int) *tally {
	var t tally
	var into []string
	f := &l.c.cfg.Fields[field]
	for _, i := range places {
		into = f.appendValues(l.items[i], into[:0])
		t.add(into)
	}
	return &t
}

// reading is what one field of some records says. It asks each record once, because a value that goes
// by the clock can be another one a moment later.
type reading struct {
	tally
	each []int32 // the values of all records, one after another, by their place in the tally
	ends []int   // for each record, where its values end
}

func (l *look[T]) read(places []int32, field int) *reading {
	r := &reading{each: make([]int32, 0, len(places)), ends: make([]int, len(places))}
	var into []string
	f := &l.c.cfg.Fields[field]
	for n, i := range places {
		into = f.appendValues(l.items[i], into[:0])
		r.add(into)
		for _, v := range into {
			r.each = append(r.each, int32(r.place(v)))
		}
		r.ends[n] = len(r.each)
	}
	return r
}

// of are the values of the record at n.
func (r *reading) of(n int) []int32 {
	if n == 0 {
		return r.each[:r.ends[0]]
	}
	return r.each[r.ends[n-1]:r.ends[n]]
}

// zone is where the times of the records are told.
func (l *look[T]) zone() (at *time.Location, mixed bool) {
	switch {
	case !l.c.schema.Timed:
		return nil, false
	case l.c.schema.Zone != nil:
		return l.c.schema.Zone, false
	}
	return Zone(func(yield func(time.Time) bool) {
		for _, it := range l.items {
			if !yield(l.c.cfg.Start(it)) {
				return
			}
		}
	})
}

// chosen are the records that a question keeps, by their places.
type chosen struct {
	found     []int32 // passes the search and the dates, before filters
	missed    []int16 // for each found: which filters keep it out
	held      []bool  // for each found: whether it is set aside, or nil
	matched   []int32
	aside     []int32 // would match, and is set aside
	elsewhere []int32 // passes everything, and lies outside the dates of a timeline
}

// choose asks every record. The cheap questions come first and the search last, because it reads every
// field as text. What q asks about a record that does not exist is dropped, and res says so.
func (l *look[T]) choose(q *Query, res *Result) (x chosen) {
	c, near := l.c, l.related(q, res)
	typed := words.Parse(q.Search)
	setsAside, filters := c.schema.setsAside(*q), c.keepers(c.schema.tests(q.Filters))
	for _, id := range []string{q.Selected, q.Like} {
		if i, ok := l.at(id); ok && setsAside && c.aside(l.items[i]) {
			setsAside = false // someone asked for one of them
		}
	}
	x.found, x.missed, x.matched = make([]int32, 0, len(l.items)), make([]int16, 0, len(l.items)), make([]int32, 0, len(l.items))
	dated := !q.From.IsZero() || !q.To.IsZero()
	var asideElsewhere []int32
	if !typed.Empty() {
		l.score = make([]int, len(l.items))
	}
	for i, it := range l.items {
		if near != nil && !near[i] {
			continue
		}
		outside := false
		if dated {
			if start, end := c.times(it); !inDates(start, end, *q) {
				if outside = q.View == ViewTimeline; !outside {
					continue
				}
			}
		}
		if l.score != nil && !l.answers(typed, i) {
			continue
		}
		miss, hold := misses(it, filters), setsAside && c.aside(it)
		if outside {
			switch {
			case miss != missesNothing:
			case hold:
				asideElsewhere = append(asideElsewhere, int32(i))
			default:
				x.elsewhere = append(x.elsewhere, int32(i))
			}
			continue
		}
		x.found, x.missed = append(x.found, int32(i)), append(x.missed, miss)
		if setsAside {
			x.held = append(x.held, hold)
		}
		switch {
		case miss != missesNothing:
		case hold:
			x.aside = append(x.aside, int32(i))
		default:
			x.matched = append(x.matched, int32(i))
		}
	}
	if len(x.matched) == 0 && q.Search != "" {
		x.matched, x.aside, x.held = append(x.matched, x.aside...), nil, nil
		x.elsewhere = append(x.elsewhere, asideElsewhere...)
		slices.Sort(x.elsewhere)
	}
	return x
}

// facets count, for each field, the records that would be there without the filters on that field.
func (l *look[T]) facets(x chosen, q Query) []Facet {
	s := l.c.schema
	var out []Facet
	var into []string
	for at, info := range s.Fields {
		if !info.Kind.Groupable() {
			continue
		}
		var t tally
		f := &l.c.cfg.Fields[at]
		// Choosing a value of the field that sets records aside shows them.
		aside := x.held != nil && info.Key != s.Aside.Key
		for n, i := range x.found {
			if m := x.missed[n]; m != missesNothing && int(m) != at || aside && x.held[n] {
				continue
			}
			into = f.appendValues(l.items[i], into[:0])
			t.add(into)
		}
		fc, choices := Facet{Field: info}, info.choices(&t)
		// An active value stays visible even when nothing matches it any more,
		// so it can always be switched off.
		for _, flt := range q.Filters {
			if flt.Key != info.Key || flt.Not {
				continue
			}
			for _, v := range flt.Values {
				if !slices.ContainsFunc(choices, func(c Choice) bool { return c.Value == v }) {
					choices = append(choices, info.Choice(v))
				}
			}
		}
		for _, c := range choices {
			fc.Values = append(fc.Values, FacetValue{Choice: c, Count: t.count(c.Value), Active: q.Has(info.Key, c.Value)})
		}
		out = append(out, fc)
	}
	return out
}

// lane is a group before its rows are made.
type lane struct {
	Group
	places []int32
}

func (l *look[T]) lanes(places []int32, key string) []lane {
	info, field, _ := l.c.schema.Field(key)
	t := l.read(places, field)
	choices := info.choices(&t.tally)
	out := make([]lane, len(choices))
	at := make([]int, len(t.values)) // from the place in the tally to the group
	missing := -1
	for n, c := range choices {
		count := t.count(c.Value)
		out[n] = lane{Group: Group{Choice: c, Missing: c.Value == "", Count: count}, places: make([]int32, 0, count)}
		if i := t.find(c.Value); i >= 0 {
			at[i] = n // a value that is declared twice counts for the last one
		} else if c.Value == "" {
			missing = n
		}
	}
	for n, i := range places {
		values := t.of(n)
		if len(values) == 0 {
			out[missing].places = append(out[missing].places, i)
		}
		for _, v := range values {
			g := &out[at[v]]
			g.places = append(g.places, i)
		}
	}
	return out
}

// groups are the lanes that a list shows, with every record written.
func (l *look[T]) groups(lanes []lane, q Query) []Group {
	out := make([]Group, 0, len(lanes))
	for _, g := range l.useful(lanes, q) {
		g.Rows = l.made(g.places)
		out = append(out, g.Group)
	}
	return out
}

// useful leaves out the empty groups of a search, where they are only in the way. In the whole
// list an empty group is news.
func (l *look[T]) useful(lanes []lane, q Query) []lane {
	if q.View != ViewTable || !q.Narrowed() {
		return lanes
	}
	lanes = slices.DeleteFunc(lanes, func(g lane) bool { return g.Count == 0 })
	if l.score != nil && len(q.Sort) == 0 {
		best := func(g lane) (n int) {
			for _, i := range g.places {
				n = max(n, l.score[i])
			}
			return n
		}
		slices.SortStableFunc(lanes, func(a, b lane) int { return best(b) - best(a) })
	}
	return lanes
}

// page writes the rows of one page. With groups, pages run through the groups in order, and a
// record with several tags takes one line in each of its groups.
func (l *look[T]) page(res *Result, matched []int32, q *Query, by order) {
	lanes := []lane{{places: matched}}
	if q.Group != "" {
		lanes = l.useful(l.lanes(matched, q.Group), *q)
	}
	lines, line := 0, -1
	selected, ok := l.at(q.Selected)
	for _, g := range lanes {
		if ok && q.Page == 0 && line < 0 { // a link to a record leads to its page
			if _, _, rank, there := beside32(g.places, int32(selected), by); there {
				line = lines + rank
			}
		}
		lines += len(g.places)
	}
	res.Pages = max(1, (lines+q.Size-1)/q.Size)
	if line >= 0 {
		q.Page = line/q.Size + 1
	}
	q.Page = min(max(q.Page, 1), res.Pages)
	from, to := (q.Page-1)*q.Size, min(q.Page*q.Size, lines)
	var shown []int32
	there := make(map[int32]bool) // a record with two tags stands in two groups
	for _, g := range lanes {
		n := len(g.places)
		places := window(g.places, min(max(from, 0), n), min(max(to, 0), n), by)
		from, to = from-n, to-n
		g.Rows = l.made(places)
		if q.Group != "" {
			res.Groups = append(res.Groups, g.Group)
		}
		for _, i := range places {
			if !there[i] {
				there[i], shown = true, append(shown, i)
			}
		}
	}
	res.Rows = l.made(shown)
}

func (l *look[T]) matrix(places []int32, rowKey, colKey string) *Matrix {
	rf, ri, ok1 := l.c.schema.Field(rowKey)
	cf, ci, ok2 := l.c.schema.Field(colKey)
	if !ok1 || !ok2 {
		return nil
	}
	down, across := l.read(places, ri), l.read(places, ci)
	m := &Matrix{RowField: rf, ColField: cf, Rows: rf.choices(&down.tally), Cols: cf.choices(&across.tally)}
	// of finds the lines of a value. The last one is for records without a value.
	of := func(t *reading, choices []Choice) [][]int {
		at := make([][]int, len(t.values)+1)
		for i, c := range choices {
			if v := t.find(c.Value); v >= 0 {
				at[v] = append(at[v], i)
			} else if c.Value == "" {
				at[len(t.values)] = append(at[len(t.values)], i)
			}
		}
		return at
	}
	rows, cols := of(down, m.Rows), of(across, m.Cols)
	m.RowTotals = make([]int, len(m.Rows))
	m.Counts = make([][]int, len(m.Rows))
	for i := range m.Counts {
		m.Counts[i] = make([]int, len(m.Cols))
	}
	none := func(values []int32, t *reading) []int32 {
		if len(values) == 0 {
			return []int32{int32(len(t.values))}
		}
		return values
	}
	for n := range places {
		b := none(across.of(n), across)
		for _, x := range none(down.of(n), down) {
			for _, r := range rows[x] {
				m.RowTotals[r]++
				for _, y := range b {
					for _, k := range cols[y] {
						m.Counts[r][k]++
						m.Max = max(m.Max, m.Counts[r][k])
					}
				}
			}
		}
	}
	return m
}

// linked follows the causes of the records that are shown, back to the first one and forward by one
// step, and returns those on the way that are not shown.
func (l *look[T]) linked(shown []int32, pins []string) (out []Row) {
	if len(shown) == len(l.items) {
		return nil
	}
	cause := func(int32) string { return "" }
	if l.c.cfg.Cause != nil {
		cause = func(i int32) string { return l.c.cfg.Cause(l.items[i]) }
	}
	seen, has := make(map[string]bool, len(shown)), make(map[string]bool, len(shown))
	for _, i := range shown {
		seen[l.ids[i]], has[l.ids[i]] = true, true
	}
	add := func(i int32) {
		seen[l.ids[i]] = true
		if !l.c.StartOf(l.items[i]).IsZero() {
			out = append(out, l.row(i))
		}
	}
	for _, i := range shown {
		for id := cause(i); id != "" && !seen[id]; {
			at, ok := l.at(id)
			if !ok {
				break
			}
			add(int32(at))
			id = cause(int32(at))
		}
	}
	for i := range l.items {
		if id := cause(int32(i)); id != "" && has[id] && !seen[l.ids[i]] {
			add(int32(i))
		}
	}
	for _, id := range pins {
		if !seen[id] {
			at, _ := l.at(id)
			add(int32(at))
		}
	}
	return out
}

// order compares records by their place. It is complete: two records are never equal.
type order func(a, b int32) int

// sortKey is one field of the records to sort, as numbers when the field allows it.
type sortKey struct {
	desc    bool
	missing []bool
	high    []uint64
	low     []uint32 // the part of a time below a second
	text    []string // where high is the same
}

func (k *sortKey) compare(a, b int32) int {
	if k.missing[a] != k.missing[b] { // what is not known comes last in both directions
		if k.missing[a] {
			return 1
		}
		return -1
	}
	n := cmp.Compare(k.high[a], k.high[b])
	if n == 0 && k.low != nil {
		n = cmp.Compare(k.low[a], k.low[b])
	}
	if n == 0 && k.text != nil {
		n = naturalCompare(k.text[a], k.text[b])
	}
	if k.desc {
		return -n
	}
	return n
}

// order sorts by the fields, then by the ID the way people read it. Without fields it keeps the
// application's order, and after a search the best answer comes first.
func (l *look[T]) order(places []int32, by []Sort) order {
	var keys []*sortKey
	for _, o := range by {
		if info, at, ok := l.c.schema.Field(o.Key); ok {
			keys = append(keys, l.sortKey(places, info, at, o.Desc))
		}
	}
	if len(by) == 0 {
		if l.score == nil {
			return func(a, b int32) int { return cmp.Compare(a, b) }
		}
		return func(a, b int32) int { return cmp.Or(cmp.Compare(l.score[b], l.score[a]), cmp.Compare(a, b)) }
	}
	names := prefixes(places, l.ids)
	return func(a, b int32) int {
		for _, k := range keys {
			if n := k.compare(a, b); n != 0 {
				return n
			}
		}
		if names != nil && names[a] != names[b] {
			return cmp.Compare(names[a], names[b])
		}
		return cmp.Or(naturalCompare(l.ids[a], l.ids[b]), cmp.Compare(a, b))
	}
}

func (l *look[T]) sortKey(places []int32, info FieldInfo, at int, desc bool) *sortKey {
	f := &l.c.cfg.Fields[at]
	k := &sortKey{desc: desc, missing: make([]bool, len(l.items)), high: make([]uint64, len(l.items))}
	switch info.Kind {
	case KindNumber:
		for _, i := range places {
			c := f.get(l.items[i])
			k.missing[i], k.high[i] = c.Missing, inOrder(c.Number)
		}
	case KindDays: // the worst days first in the order, so that the most trouble is the largest
		first, _ := f.window(l.c.now())
		book, was := f.daybook(), make([]int16, f.info.Last)
		for _, i := range places {
			f.read(l.items[i], &book, first, was)
			k.missing[i] = true
			for _, at := range was {
				if at < 0 {
					continue
				}
				k.missing[i] = false
				if bad := book.all[at].bad(); bad > 0 {
					k.high[i] += 1 << (20 * (bad - 1))
				}
			}
		}
	case KindTime:
		k.low = make([]uint32, len(l.items))
		for _, i := range places {
			t := f.get(l.items[i]).Time
			k.missing[i], k.high[i], k.low[i] = t.IsZero(), uint64(t.Unix())^(1<<63), uint32(t.Nanosecond())
		}
	case KindCategory:
		// The values are few, so their order is found once.
		t, which := tally{}, make([]int32, len(l.items))
		var into []string
		for _, i := range places {
			if into = f.appendValues(l.items[i], into[:0]); len(into) == 0 {
				k.missing[i] = true
				continue
			}
			n := t.place(into[0])
			which[i] = int32(n)
		}
		sorted := make([]int, len(t.values))
		for i := range sorted {
			sorted[i] = i
		}
		compare := func(a, b int) int {
			x, y := t.values[a], t.values[b]
			return cmp.Or(cmp.Compare(info.rank(x), info.rank(y)), naturalCompare(info.Choice(x).Label, info.Choice(y).Label))
		}
		slices.SortStableFunc(sorted, compare)
		ranks := make([]uint64, len(sorted))
		for n, i := range sorted {
			if n > 0 {
				ranks[i] = ranks[sorted[n-1]]
				if compare(sorted[n-1], i) != 0 {
					ranks[i]++
				}
			}
		}
		for _, i := range places {
			if !k.missing[i] {
				k.high[i] = ranks[which[i]]
			}
		}
	default:
		k.text = make([]string, len(l.items))
		var into []string
		for _, i := range places {
			c := f.cell(l.items[i])
			if k.missing[i] = c.Missing; c.Missing {
				continue
			}
			k.text[i] = c.Text
			if info.Kind == KindTags {
				if into = f.appendValues(l.items[i], into[:0]); len(into) == 0 {
					continue
				}
				k.high[i] = uint64(info.rank(into[0]))
			}
		}
		if info.Kind != KindTags {
			if names := prefixes(places, k.text); names != nil {
				k.high = names
			}
		}
	}
	return k
}

// inOrder turns a number into one without a sign that sorts the same way.
func inOrder(n float64) uint64 {
	bits := math.Float64bits(n + 0) // -0 is 0
	if bits>>63 != 0 {
		return ^bits
	}
	return bits | 1<<63
}

// prefixes are the first eight characters of the texts that differ, as numbers that sort as
// naturalCompare does. Two that are the same have to be compared as a whole. It is nil when the texts
// have something that eight characters cannot say, such as an accent or a very long number.
func prefixes(places []int32, texts []string) []uint64 {
	if len(places) < 32 {
		return nil
	}
	first := texts[places[0]]
	same := len(first)
	for _, i := range places {
		t := texts[i]
		same = min(same, len(t))
		for k := range same {
			if t[k] != first[k] {
				same = k
				break
			}
		}
	}
	for same > 0 && first[same-1] >= '0' && first[same-1] <= '9' { // a number is compared as a whole
		same--
	}
	out := make([]uint64, len(texts))
	for _, i := range places {
		n, ok := prefix(texts[i][same:])
		if !ok {
			return nil
		}
		out[i] = n
	}
	return out
}

func prefix(s string) (out uint64, ok bool) {
	room := 8
	put := func(b byte) {
		if room > 0 {
			room--
			out |= uint64(b) << (8 * room)
		}
	}
	for i := 0; i < len(s) && room > 0; {
		b := s[i]
		switch {
		case b == 0 || b >= 0x80:
			return 0, false
		case b >= '0' && b <= '9':
			n := digits(s[i:])
			number := strings.TrimLeft(s[i:i+n], "0")
			if len(number) > 9 {
				return 0, false
			}
			put('0' + byte(len(number))) // the longer number is the larger one
			for k := range len(number) {
				put(number[k])
			}
			i += n
		default:
			if b >= 'A' && b <= 'Z' {
				b += 'a' - 'A'
			}
			put(b)
			i++
		}
	}
	return out, true
}

// window puts the places from and up to to of a list in order where a full sort would have
// them, with everything before and after on its side. It takes about as long for the last page as for
// the first one.
func window(list []int32, from, to int, by order) []int32 {
	from, to = max(from, 0), min(to, len(list))
	if from >= to {
		return nil
	}
	low, high := 0, len(list)
	split := func(at int) { // everything before at is smaller than everything from there on
		lo, hi := low, high
		for tries := 0; hi-lo > 48; tries++ {
			if tries > 64 {
				slices.SortFunc(list[lo:hi], by)
				return
			}
			p := partition(list[lo:hi], by) + lo
			switch {
			case at == p || at == p+1:
				return
			case at < p:
				hi = p
			default:
				lo = p + 1
			}
		}
		slices.SortFunc(list[lo:hi], by)
	}
	if from > 0 {
		split(from)
		low = from
	}
	if to < len(list) {
		split(to)
	}
	slices.SortFunc(list[from:to], by)
	return list[from:to]
}

// partition moves what is smaller than one of the list before it, and says where that one is.
func partition(list []int32, by order) int {
	n := len(list)
	mid := median(list[n/4], list[n/2], list[n-1-n/4], by)
	at := slices.Index(list, mid)
	list[at], list[n-1] = list[n-1], list[at]
	to := 0
	for i := range n - 1 {
		if by(list[i], mid) < 0 {
			list[i], list[to] = list[to], list[i]
			to++
		}
	}
	list[to], list[n-1] = list[n-1], list[to]
	return to
}

func median(a, b, c int32, by order) int32 {
	if by(a, b) > 0 {
		a, b = b, a
	}
	if by(b, c) > 0 {
		if b = c; by(a, b) > 0 {
			b = a
		}
	}
	return b
}

// beside32 finds the records before and after one of a list, and how many come before it.
func beside32(list []int32, of int32, by order) (before, after int32, rank int, there bool) {
	before, after = -1, -1
	for _, i := range list {
		if i == of {
			there = true
			continue
		}
		if by(i, of) < 0 {
			rank++
			if before < 0 || by(i, before) > 0 {
				before = i
			}
		} else if after < 0 || by(i, after) < 0 {
			after = i
		}
	}
	return before, after, rank, there
}

func inDates(start, end time.Time, q Query) bool {
	if q.From.IsZero() && q.To.IsZero() {
		return true
	}
	if start.IsZero() {
		return false
	}
	last := end
	if q.Started {
		last = start
	}
	return (q.From.IsZero() || !last.Before(q.From)) && (q.To.IsZero() || !start.After(q.To))
}
