// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package collectionview draws a collection.Result as a web page section: a
// searchable, filterable table, board, timeline, coverage matrix or record.
//
// The quickest use is [Handler], which serves a whole collection from one
// declaration. [Render] returns only the markup for an app that owns its page.
//
// Design rules this package keeps:
//   - The page is the only thing that scrolls.
//   - A record opens in place or on its own page, never in an overlay.
//   - Every state is a link, so Back, reload and sharing always work.
//   - It is complete without JavaScript. The script only removes page reloads and
//     adds keys: / to search, j and k to move, Enter to open, Escape to close.
//
// Load CSS once per page after the kit's token stylesheet, and Script if wanted.
// Tailwind is not needed. The package uses only the standard library.
package collectionview

import (
	"cmp"
	"context"
	_ "embed"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/evidence"
	"github.com/geoffmilleraz/fathom/internal/kit/internal/bring"
	"github.com/geoffmilleraz/fathom/internal/kit/internal/piece"
	"github.com/geoffmilleraz/fathom/internal/kit/internal/refuse"
	"github.com/geoffmilleraz/fathom/internal/kit/ui/explainview"
	"github.com/geoffmilleraz/fathom/internal/kit/ui/listpart"
)

//go:embed collection.css
var css string

//go:embed collection.js
var script string

// CSS is the stylesheet, with those of the parts that the list is given. It uses only the kit's semantic
// color tokens.
func CSS(parts ...listpart.Part) string { return listpart.CSS(css, parts) }

// Script is the optional enhancement, safe to inline or serve as a file, with those of the parts.
func Script(parts ...listpart.Part) string { return bring.Before(listpart.Script(script, parts)) }

// Options are the app's choices for one render.
type Options struct {
	Path    string // page address without parameters; "" means the current page
	Base    string // where the app lives, such as "/ledger"; links declared with a leading slash go below it
	Title   string // screen heading; an open record's own page replaces it
	Lede    string // one or two sentences that answer the reader's first question
	Exports bool   // offer CSV and JSON links, which Handler serves
	// Piece is the name of the place that shows this list inside another page, such as "a1". The list
	// then comes without its heading, search and filters, and every ID begins with it. Handler sets it.
	Piece string
	// Fit is listpart.Fit(r), for a page that is drawn for one request. Handler sets it. Without it a
	// timeline has a layout for every width in it.
	Fit func(id string) string
	// Href is the address of a record's own page, for an app that draws that page
	// itself. A row then links there instead of opening in place.
	Href func(collection.Row) string
	// FullPage opens a record on a page of its own from the list, not in place. Use it
	// when a record holds more than a person wants to see between two rows.
	FullPage bool
	// Lead and Body add app-owned HTML to an open record: Lead above its fields, such as
	// a picture of the thing, and Body below them. The app must escape it.
	Lead, Body func(collection.Row) string
	// Mentions are the other things of the app that name an open record. They stand at its end.
	Mentions func(collection.Row) []explainview.Thing
	// Above is app-owned HTML between the heading and the list, such as a picture of all of it. It
	// is not on the page of one record. The app must escape it.
	Above string
	// Parts are what the list shows besides itself: timelineview.List for the timeline, treeview.List for
	// what a record is made of, and linksview.List for the records around it. A list alone brings none of
	// them into the program. CSS and Script take the same ones.
	Parts []listpart.Part
	// Sources reads what the source of quoted words says now. Handler then offers to look whether the evidence of an
	// open record is still what its sources say.
	Sources evidence.Sources

	looks map[string]evidence.Look
	again bool
}

// complete panics when the list offers a view that nothing here can draw, as [collection.MustNew] does
// for a declaration that makes no sense.
func (o Options) complete(s collection.Schema) {
	if _, ok := listpart.Find(o.Parts, listpart.Timeline); !ok && slices.Contains(s.Views, collection.ViewTimeline) {
		panic(fmt.Sprintf("collectionview: the list %q offers a timeline, and Options.Parts has none. Add timelineview.List() there and to CSS and Script, or leave the timeline out of Config.Views", s.Name))
	}
}

type view struct {
	page
	res collection.Result
	s   collection.Schema
	q   collection.Query
	o   Options

	words  []explainview.Group // what the fields and their values mean
	opened bool                // the open record is on the page
}

func (v *view) href(q collection.Query) string {
	h := v.s.Href(v.o.Path, q)
	if h == "" {
		return "?"
	}
	return h
}

// open links to a record in place; the fragment lets a browser without the
// script land on it.
func (v *view) open(id string) string { return v.href(v.q.WithSelected(id)) + "#" + v.id("open") }

func (v *view) id(part string) string { return piece.ID(v.o.Piece, "akc-"+v.s.Name+"-"+part) }

// Render returns the section's HTML. It panics when the list offers a timeline and Options.Parts has none.
func Render(res collection.Result, o Options) string {
	o.complete(res.Schema)
	v := &view{res: res, s: res.Schema, q: res.Query, o: o, words: words(res.Schema)}
	v.F(`<section class="akc%s" id="%s" data-akc data-view="%s" aria-label="%s">`, when(o.Piece != "", " is-piece"), v.id("root"), string(v.q.View), v.s.Many)
	if v.q.Full && res.Selected != nil {
		v.record(*res.Selected, true, v.id("open"))
		v.card()
		v.F(`</section>`)
		return v.String()
	}
	if o.Piece != "" {
		v.brief()
		v.notices()
		v.results()
		v.card()
		v.F(`</section>`)
		return v.String()
	}
	if o.Title != "" {
		v.F(`<header class="akc-head"><h1>%s</h1>`, o.Title)
		if o.Lede != "" {
			v.F(`<p>%s</p>`, o.Lede)
		}
		v.F(`</header>`)
	}
	v.F(`%s`, raw(v.o.Above))
	v.toolbar()
	v.notices()
	// Where nothing matches, a column of zeros is no help.
	facets := v.hasFacets() && (res.Matched > 0 || v.q.Search == "")
	// So few things need no filter beside them, and their picture needs the width.
	few := (v.q.View == collection.ViewTimeline || v.drawn()) && res.Total <= 24
	v.F(`<div class="akc-main%s">`, when(facets && !few, " has-facets"))
	if facets && !v.line(few) {
		v.facets()
	}
	v.F(`<div class="akc-results">`)
	v.chips()
	v.results()
	v.aside()
	v.F(`</div></div>`)
	v.card()
	v.F(`</section>`)
	return v.String()
}

// results is what was asked for, as the chosen view shows it.
func (v *view) results() {
	res := v.res
	if res.Selected != nil && (res.SelectedHidden || v.q.View == collection.ViewBoard || v.q.View == collection.ViewMatrix) {
		v.record(*res.Selected, false, v.id("open"))
	}
	switch {
	case res.Matched == 0 && v.q.View != collection.ViewMatrix && len(res.Timeline) == 0:
		if v.empty(); v.q.View == collection.ViewTimeline && len(v.res.Linked) > 0 {
			v.timeline() // what is pinned stays
		}
	case v.q.View == collection.ViewBoard:
		v.board()
	case v.q.View == collection.ViewTimeline:
		v.timeline()
	case v.q.View == collection.ViewMatrix:
		v.matrix()
	default:
		v.table()
	}
}

// pieceRows is how many records a table shows inside another page.
const pieceRows = 6

// some leaves n rows of a page: the first, or those around the record that is open.
func some(res *collection.Result, n int) {
	pages := []*[]collection.Row{&res.Rows}
	if res.Groups != nil {
		res.Groups, pages = slices.Clone(res.Groups), nil
		for i := range res.Groups {
			pages = append(pages, &res.Groups[i].Rows)
		}
	}
	lines, open := 0, -1
	for _, rows := range pages {
		for _, r := range *rows {
			if open < 0 && res.Selected != nil && r.ID != "" && r.ID == res.Selected.ID {
				open = lines
			}
			lines++
		}
	}
	from := max(open, 0) / n * n
	to := from + n
	for _, rows := range pages {
		has := len(*rows)
		*rows = (*rows)[min(max(from, 0), has):min(max(to, 0), has)]
		from, to = from-has, to-has
	}
}

// brief says in place of the search and the filters what the list has, and leads to all of it.
func (v *view) brief() {
	all, n := v.q.WithSelected("").WithPage(0), v.res.Matched
	drawn, narrow := v.q.View == collection.ViewTimeline, v.narrowed()
	if drawn { // it says itself how many there are, and when
		if narrow = slices.DeleteFunc(narrow, func(x narrowing) bool { return x.dates }); len(narrow) == 0 {
			return
		}
	}
	v.F(`<header class="akc-brief">`)
	if !drawn {
		v.F(`<h3>%s %s</h3>`, count(n), plural(n, v.s.One, v.s.Many))
	}
	if len(narrow) > 0 {
		v.F(`<p>`)
		for i, x := range narrow {
			v.F(`%s<span>%s</span> %s`, when(i > 0, ", "), x.label, x.value)
		}
		v.F(`</p>`)
	}
	shown := len(v.res.Rows)
	if v.res.Groups != nil {
		shown = 0
		for _, g := range v.res.Groups {
			shown += len(g.Rows)
		}
	}
	if v.res.Pages > 1 && v.q.Page > 1 && v.res.Selected == nil && v.q.View == collection.ViewTable {
		v.F(`<p>From page %d of %d</p>`, v.q.Page, v.res.Pages)
	}
	if v.q.View == collection.ViewTable && n > shown {
		v.F(`<a class="akc-all" href="%s" data-akc-plain data-ak-in-app>See all %s</a>`, v.href(all), count(n))
	}
	v.F(`</header>`)
}

var viewNames = map[collection.View]string{
	collection.ViewTable: "Table", collection.ViewBoard: "Board",
	collection.ViewTimeline: "Timeline", collection.ViewMatrix: "Coverage",
}

func (v *view) toolbar() {
	v.F(`<div class="akc-bar"><p class="akc-count" role="status" aria-live="polite">`)
	if v.res.Matched != v.res.Total {
		v.F(`<b>%s</b> of %s %s`, count(v.res.Matched), count(v.res.Total), v.s.Many)
	} else {
		v.F(`<b>%s</b> %s`, count(v.res.Total), plural(v.res.Total, v.s.One, v.s.Many))
	}
	v.F(`</p>`)
	if len(v.s.Views) > 1 {
		v.F(`<nav class="akc-views" aria-label="View">`)
		for _, name := range v.s.Views {
			v.F(`<a href="%s"%s id="%s">%s</a>`, v.href(v.q.WithView(name).WithSelected("")),
				when(name == v.q.View, ` aria-current="page"`), v.id("view-"+string(name)), viewNames[name])
		}
		v.F(`</nav>`)
	}
	v.F(`<form class="akc-form" method="get" action="%s" role="search">`, v.o.Path)
	v.hidden(v.q, "q", "group", "split", "page", "sel", "full")
	v.F(`<label class="akc-search"><span class="akc-sr">Search %s</span><input type="search" name="%sq" value="%s" placeholder="Search %s" id="%s" autocomplete="off" maxlength="200"></label>`,
		v.s.Many, v.s.Prefix, v.q.Search, v.s.Many, v.id("q"))
	v.pick("group", "Group by", v.q.Group, v.q.View == collection.ViewTable || v.q.View == collection.ViewTimeline)
	if v.q.View == collection.ViewMatrix {
		v.pick("split", "Against", v.q.Split, false)
	}
	v.F(`<button type="submit" class="akc-apply">Apply</button></form>`)
	explained := explainview.Any(v.words)
	if explained || v.o.Exports {
		v.F(`<div class="akc-exports">`)
	}
	if explained {
		v.F(`%s`, explainview.Button(v.id("words")))
	}
	if v.o.Exports {
		for _, x := range [][2]string{{"csv", "CSV"}, {"json", "JSON"}} {
			h := v.href(v.q.WithSelected(""))
			sep := "&"
			if !strings.Contains(h, "?") {
				sep = "?"
			} else if strings.HasSuffix(h, "?") {
				sep = ""
			}
			v.F(`<a href="%s" data-akc-plain download>%s</a>`, h+sep+v.s.Prefix+"format="+x[0], x[1])
		}
	}
	if explained || v.o.Exports {
		v.F(`</div>`)
	}
	v.F(`</div>`)
}

// hidden keeps the rest of a question in a form that asks for a part of it.
func (v *view) hidden(q collection.Query, except ...string) {
	vals := v.s.Values(q)
	for _, k := range slices.Sorted(maps.Keys(vals)) {
		if slices.Contains(except, strings.TrimPrefix(k, v.s.Prefix)) {
			continue
		}
		for _, x := range vals[k] {
			v.F(`<input type="hidden" name="%s" value="%s">`, k, x)
		}
	}
}

func (v *view) pick(name, label, current string, none bool) {
	var fields []collection.FieldInfo
	for _, f := range v.s.Fields {
		if f.Kind.Groupable() {
			fields = append(fields, f)
		}
	}
	if len(fields) == 0 {
		return
	}
	v.F(`<label class="akc-pick"><span>%s</span><select name="%s" id="%s">`, label, v.s.Prefix+name, v.id(name))
	if none {
		v.F(`<option value="">Nothing</option>`)
	}
	for _, f := range fields {
		v.F(`<option value="%s"%s>%s</option>`, f.Key, when(f.Key == current, " selected"), f.Label)
	}
	v.F(`</select></label>`)
}

func (v *view) notices() {
	if len(v.res.Problems) == 0 {
		return
	}
	v.F(`<ul class="akc-notices" role="status">`)
	for _, p := range v.res.Problems {
		v.F(`<li>%s</li>`, p.Message)
	}
	v.F(`</ul>`)
}

func (v *view) hasFacets() bool {
	for _, f := range v.res.Facets {
		if len(f.Values) > 1 {
			return true
		}
	}
	return false
}

// line writes the filters above the list, when all their values have room there.
func (v *view) line(few bool) bool {
	values := 0
	for _, f := range v.res.Facets {
		if len(f.Values) > 1 {
			values += len(f.Values)
		}
	}
	if !few || !v.drawn() || values > 12 {
		return false
	}
	v.F(`<div class="akc-line" role="group" aria-label="Filters">`)
	for _, f := range v.res.Facets {
		if len(f.Values) < 2 {
			continue
		}
		v.F(`<fieldset><legend><span%s>%s</span></legend>`, v.ask(f.Field.Key, ""), f.Field.Label)
		for _, x := range f.Values {
			v.facet(f, x, "")
		}
		v.F(`</fieldset>`)
	}
	v.F(`</div>`)
	return true
}

func (v *view) facet(f collection.Facet, x collection.FacetValue, share raw) {
	v.F(`<a class="akc-facet%s"%s href="%s" id="%s"%s data-tone="%s"%s>%s<span>%s</span><b>%s</b></a>`,
		when(x.Count == 0 && !x.Active, " is-empty"), v.ask(f.Field.Key, x.Value), v.href(v.q.Toggle(f.Field.Key, x.Value).WithSelected("")),
		v.id("f-"+f.Field.Key+"-"+x.Value), when(x.Active, ` aria-current="true"`), string(x.Tone), share, dot(x.Tone), x.Label, count(x.Count))
}

func (v *view) facets() {
	active := 0
	for _, f := range v.q.Filters {
		active += len(f.Values)
	}
	// It is closed here, and the styles open it where there is room beside the list, so that
	// nothing on the page moves after it has appeared.
	v.F(`<details class="akc-facets" id="%s"><summary>Filters%s</summary>`, v.id("facets"), whenMade(active > 0, made(" <b>%s</b>", count(active))))
	for _, f := range v.res.Facets {
		if len(f.Values) < 2 {
			continue
		}
		top := 1
		for _, x := range f.Values {
			top = max(top, x.Count)
		}
		v.F(`<fieldset><legend><span%s>%s</span></legend>`, v.ask(f.Field.Key, ""), f.Field.Label)
		const shown = 6
		for i, x := range f.Values {
			if i == shown && len(f.Values) > shown+2 {
				v.F(`<details class="akc-more" id="%s"><summary>%d more</summary>`, v.id("more-"+f.Field.Key), len(f.Values)-shown)
			}
			v.facet(f, x, raw(fmt.Sprintf(` style="--n:%.3f"`, float64(x.Count)/float64(top))))
		}
		if len(f.Values) > shown+2 {
			v.F(`</details>`)
		}
		v.F(`</fieldset>`)
	}
	v.F(`</details>`)
}

func (v *view) chips() {
	if !v.q.Narrowed() {
		return
	}
	v.F(`<div class="akc-chips">`)
	for _, x := range v.narrowed() {
		v.F(`<a href="%s"><span>%s</span> %s<i aria-hidden="true">×</i><span class="akc-sr">, remove</span></a>`, v.href(x.without), x.label, x.value)
	}
	if v.res.Matched > 0 { // otherwise the offer stands where the list would be
		v.F(`<a class="akc-clear" href="%s">Clear all</a>`, v.href(v.q.Cleared()))
	}
	v.F(`</div>`)
}

// narrowing is one thing that the list was narrowed to.
type narrowing struct {
	label, value string
	without      collection.Query
	dates        bool
}

func (v *view) narrowed() (all []narrowing) {
	chip := func(label, value string, q collection.Query) {
		all = append(all, narrowing{label: label, value: value, without: q})
	}
	if v.q.Search != "" {
		chip("Search", "“"+v.q.Search+"”", v.q.WithSearch(""))
	}
	if !v.q.From.IsZero() || !v.q.To.IsZero() {
		// Dates may be about when records were running or about when they started, and the
		// two list different records.
		label := "Dates"
		if v.q.Started {
			label = "Started"
		}
		chip(label, collection.Between(v.q.From, v.q.To), v.q.Between(noTime, noTime))
		all[len(all)-1].dates = true
	}
	// One chip for each filter, so that letting go of one that leaves records out does
	// not turn it around.
	for i, f := range v.q.Filters {
		info, _, _ := v.s.Field(f.Key)
		without := v.q.WithSearch(v.q.Search) // a copy, back on the first page
		without.Filters = slices.Delete(without.Filters, i, i+1)
		chip(info.Label, v.s.FilterText(f), without)
	}
	for _, a := range v.res.Around {
		chip(a.Label, a.Title, a.Without)
	}
	return all
}

// aside offers what the collection keeps out of the list.
func (v *view) aside() {
	switch a := v.s.Aside; {
	case a == nil:
	case v.res.Aside == 1:
		v.F(`<a class="akc-aside" href="%s">Show one of the %s</a>`, v.href(v.q.WithAll(true)), a.Name)
	case v.res.Aside > 0:
		v.F(`<a class="akc-aside" href="%s">Show %s %s</a>`, v.href(v.q.WithAll(true)), count(v.res.Aside), a.Name)
	case v.q.All:
		v.F(`<a class="akc-aside" href="%s">Leave out the %s</a>`, v.href(v.q.WithAll(false)), a.Name)
	}
}

func (v *view) empty() {
	// An app may load only what the dates ask for, so nothing loaded does not mean that
	// there is nothing when something narrows the list.
	if v.res.Total == 0 && !v.q.Narrowed() {
		v.F(`<div class="akc-empty"><h3>No %s yet</h3></div>`, v.s.Many)
		return
	}
	v.F(`<div class="akc-empty"><h3>No %s match%s</h3>`, v.s.Many, whenSaid(v.q.Search != "", " “"+v.q.Search+"”"))
	switch n := v.res.Without; {
	case n > 0:
		q := v.q.Cleared().WithSearch(v.q.Search)
		v.F(`<p>%s %s without the filters.</p><a class="akc-button" href="%s">Search all %s</a></div>`, count(n), plural(n, "does", "do"), v.href(q), v.s.Many)
		return
	case len(v.res.Near) > 0:
		v.F(`<p>Did you mean one of these?</p><ul class="akc-near">`)
		for _, r := range v.res.Near {
			v.F(`<li><a href="%s">%s</a>`, v.href(v.q.Cleared().WithFull(r.ID)), r.Title)
			if about := r.About(v.s); about != "" {
				v.F(`<span>%s</span>`, about)
			}
			v.F(`</li>`)
		}
		v.F(`</ul>`)
	case v.q.Search == "" && v.res.Total > 0:
		v.F(`<p>The filters hide all %s.</p>`, count(v.res.Total))
	}
	v.F(`<a class="akc-button" href="%s">Show all %s</a></div>`, v.href(v.q.Cleared()), v.s.Many)
}

// dot is a shape as well as a color: each tone has its own outline.
func dot(t collection.Tone) raw {
	if t == collection.ToneNone {
		return ""
	}
	return raw(`<i class="akc-dot" data-tone="` + escape(string(t)) + `" aria-hidden="true"></i>`)
}

func (v *view) cell(f collection.FieldInfo, c collection.Cell) raw {
	var p page
	switch {
	case c.Missing:
		p.F(`<span class="akc-none"><span aria-hidden="true">–</span><span class="akc-sr">%s</span></span>`, cmp.Or(f.Empty, "Not recorded"))
	case f.Kind == collection.KindTags:
		p.F(`<span class="akc-tags" data-ake-off>`)
		for _, x := range c.Values {
			p.F(`<span%s>%s%s</span>`, v.ask(f.Key, x.Value), dot(x.Tone), x.Label)
		}
		p.F(`</span>`)
	case f.Kind == collection.KindCategory:
		p.F(`<span class="akc-cat" data-ake-off%s>%s%s</span>`, v.ask(f.Key, c.Values[0].Value), dot(c.Values[0].Tone), c.Text)
	case f.Kind == collection.KindTime:
		p.F(`<time datetime="%s" title="%s">%s</time>`, c.Time.Format("2006-01-02T15:04:05Z07:00"), c.Time.Format("Monday, January 2, 2006 at 15:04 MST"), c.Text)
	default:
		p.F(`%s`, c.Text)
	}
	return raw(p.String())
}

// Handler serves a collection as a page, plus CSV and JSON of exactly what the
// page's filters select. load returns the records this request may see. wrap puts
// the section inside the app's own page. It panics when the list offers a timeline and Options.Parts has
// none.
func Handler[T any](c *collection.Collection[T], load func(context.Context) ([]T, error), wrap func(w http.ResponseWriter, r *http.Request, section string), o Options) http.Handler {
	return HandlerBeside(c, func(ctx context.Context) (items, beside []T, err error) {
		items, err = load(ctx)
		return items, nil, err
	}, wrap, o)
}

// HandlerBeside is Handler for a list that loads only the records in the dates of the address. load
// also returns those that the address names and that lie outside them. See [collection.Query.Names].
func HandlerBeside[T any](c *collection.Collection[T], load func(context.Context) (items, beside []T, err error), wrap func(w http.ResponseWriter, r *http.Request, section string), o Options) http.Handler {
	o.Exports = true
	o.complete(c.Schema())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s := c.Schema()
		address, unread := refuse.Read(r)
		format := address.Get(s.Prefix + "format")
		if refuse.Format(w, s.Prefix+"format", format) {
			return
		}
		items, beside, err := load(r.Context())
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			wrap(w, r, failed(c.Schema(), r))
			return
		}
		q, problems := s.ParseQuery(address)
		problems = append(unread, problems...)
		here := o
		here.Piece = piece.Of(r)
		switch format {
		case "csv", "json":
			q.View = collection.ViewTable
			res := c.ApplyBeside(items, beside, q.Unpaged())
			// A program would take the answer to another question for the one that it asked.
			if no := res.Refused(slices.Concat(problems, s.Strays(address, false))...); no != nil {
				refuse.Write(w, format, no)
				return
			}
			kind, write := "text/csv; charset=utf-8", collection.WriteCSV
			if format == "json" {
				kind, write = "application/json", collection.WriteJSON
			}
			w.Header().Set("Content-Type", kind)
			w.Header().Set("Content-Disposition", `attachment; filename="`+s.Name+"."+format+`"`)
			_ = write(w, res) // the client went away; there is nobody to tell
			return
		}
		res := c.ApplyBeside(items, beside, q)
		if here.Piece != "" && !address.Has(s.Prefix+"size") && res.Query.View != collection.ViewTimeline {
			some(&res, pieceRows)
		}
		res.Problems = slices.Concat(problems, s.Strays(address, true), res.Problems)
		if here.Path == "" {
			here.Path = r.URL.Path
		}
		here.Fit = listpart.Fit(r)
		here.again = here.Sources != nil && here.Piece == ""
		if res.Selected != nil { // what this app can read, because another one can show the same table
			res.Selected.Evidence = evidence.Mark(here.Sources, res.Selected.Evidence)
		}
		if key := s.Prefix + checkParam; here.again && address.Has(key) && res.Selected != nil {
			here.looks = map[string]evidence.Look{}
			for id, l := range here.Sources.Look(r.Context(), res.Selected.Evidence, address.Get(key)) {
				if l.Err != nil {
					slog.WarnContext(r.Context(), "the source of evidence could not be read", "path", r.URL.Path, "record", res.Selected.ID, "evidence", id, "error", l.Err)
					l.Err = evidence.ErrPrivate // this package cannot tell who reads the page
				}
				here.looks[id] = l
			}
		}
		wrap(w, r, Render(res, here))
	})
}

// checkParam asks to read the sources of the open record again: of the piece with this ID, or of all when it is empty. It
// changes nothing, so it is a link.
const checkParam = "check"

func failed(s collection.Schema, r *http.Request) string {
	var p page
	p.F(`<section class="akc" id="akc-%s-root" data-akc><div class="akc-empty" role="alert"><h1>The %s could not be loaded</h1><p>Nothing was changed. Your filters are kept in this page's address.</p><a class="akc-button" href="%s" data-akc-plain>Try again</a></div></section>`,
		s.Name, s.Many, r.URL.RequestURI())
	return p.String()
}
