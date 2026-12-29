// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"cmp"
	"math"
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/ui/codeview"
	"github.com/geoffmilleraz/fathom/internal/kit/ui/explainview"
	"github.com/geoffmilleraz/fathom/internal/kit/ui/listpart"
)

func (v *view) table() {
	cols := slices.Clone(v.res.Columns)
	if v.q.Group != "" { // the heading already says it
		if _, g, ok := v.s.Field(v.q.Group); ok && v.s.Fields[g].Kind == collection.KindCategory {
			cols = slices.DeleteFunc(cols, func(i int) bool { return i == g })
		}
	}
	v.F(`<table class="akc-table%s"><caption class="akc-sr">%s</caption><thead><tr><th scope="col">%s</th>`, when(v.drawn(), " is-drawn"), v.s.Many, upperFirst(v.s.One))
	cols = slices.DeleteFunc(cols, func(i int) bool { return v.s.Fields[i].Under })
	for _, i := range cols {
		f := v.s.Fields[i]
		dir, arrow := "none", ""
		if len(v.q.Sort) > 0 && v.q.Sort[0].Key == f.Key {
			if dir, arrow = "ascending", "↑"; v.q.Sort[0].Desc {
				dir, arrow = "descending", "↓"
			}
		}
		calendar, days := v.res.Calendars[i]
		named := raw("") // or its name would be every day of the head
		if days {
			named = made(` aria-label="%s"`, f.Label)
		}
		v.F(`<th scope="col"%s aria-sort="%s"%s><a href="%s" id="%s"%s>%s<i aria-hidden="true">%s</i></a>`,
			named, raw(dir), v.class(i), v.href(v.q.WithSort(f.Key).WithSelected("")), v.id("sort-"+f.Key), v.ask(f.Key, ""), f.Label, arrow)
		if r, ok := v.res.Rulers[i]; ok {
			v.rulerHead(r)
		}
		if days {
			v.daysHead(f.Key, calendar)
		}
		v.F(`</th>`)
	}
	v.F(`</tr></thead>`)
	if v.res.Groups == nil {
		v.F(`<tbody>`)
		for _, r := range v.res.Rows {
			v.row(r, cols)
		}
		v.F(`</tbody>`)
	}
	for _, g := range v.res.Groups {
		if len(g.Rows) == 0 && g.Count > 0 {
			continue // on another page
		}
		v.F(`<tbody><tr class="akc-group"><th scope="rowgroup" colspan="%d"><span%s>%s%s</span> <b>%s</b></th></tr>`, len(cols)+1, v.ask(v.q.Group, g.Value), dot(g.Tone), g.Label, count(g.Count))
		for _, r := range g.Rows {
			v.row(r, cols)
		}
		v.F(`</tbody>`)
	}
	v.F(`</table>`)
	v.key(cols)
	v.pager()
}

// class says how a column of the table is set.
func (v *view) class(i int) raw {
	f := v.s.Fields[i]
	class := map[collection.Kind]string{collection.KindNumber: "is-num", collection.KindTime: "is-time", collection.KindDays: "is-days"}[f.Kind]
	if _, ok := v.res.Rulers[i]; ok {
		class += " is-scaled"
	}
	return whenMade(class != "", made(` class="%s"`, class))
}

// isOpen reports whether this is the record that is open. Another one with the same ID is not.
func (v *view) isOpen(r collection.Row) bool {
	return v.res.Selected != nil && r.ID != "" && v.res.Selected.ID == r.ID && v.res.Selected.At == r.At
}

func (v *view) row(r collection.Row, cols []int) {
	sel := v.isOpen(r) && !v.opened // a record with two tags stands in two groups, and opens in the first
	v.opened = v.opened || sel
	v.F(`<tr%s data-akc-row><th scope="row">`, when(sel, ` class="is-open"`))
	v.titleLink(r, sel)
	for _, i := range v.res.Columns {
		if f := v.s.Fields[i]; f.Under && !r.Cells[i].Missing {
			v.F(`<span class="akc-under">%s</span>`, r.Cells[i].Text)
		}
	}
	v.F(`</th>`)
	for _, i := range cols {
		f, c := v.s.Fields[i], r.Cells[i]
		v.F(`<td data-label="%s"%s>`, f.Label, v.class(i))
		ruler, scaled := v.res.Rulers[i]
		calendar, daily := v.res.Calendars[i]
		switch {
		case scaled:
			v.onRuler(f, ruler, c)
			v.F(`<span>%s</span>`, v.cell(f, c))
			if says := f.ScaleText(c); says != "" {
				v.F(`<span class="akc-sr">. %s</span>`, says)
			}
		case daily && !c.Missing:
			v.F(`%s<span class="akc-sr">%s</span>`, v.strip(calendar, c), c.Text)
		default:
			v.F(`%s`, v.cell(f, c))
		}
		v.F(`</td>`)
	}
	v.F(`</tr>`)
	if sel {
		v.F(`<tr class="akc-inline"><td colspan="%d">`, len(cols)+1)
		v.record(r, false, v.id("open"))
		v.F(`</td></tr>`)
	}
}

func (v *view) titleLink(r collection.Row, open bool) {
	if r.ID == "" {
		v.F(`<span class="akc-title">%s</span>`, r.Title)
		return
	}
	switch {
	case v.o.Href != nil:
		v.F(`<a class="akc-title" href="%s" id="%s" data-akc-plain>%s</a>`, v.o.Href(r), v.id("r-"+r.ID), r.Title)
	case v.o.FullPage || v.q.View == collection.ViewBoard:
		v.F(`<a class="akc-title" href="%s" id="%s">%s</a>`, v.href(v.q.WithFull(r.ID)), v.id("r-"+r.ID), r.Title)
	case open:
		v.F(`<a class="akc-title" href="%s" id="%s" aria-expanded="true">%s</a>`, v.href(v.q.WithSelected("")), v.id("r-"+r.ID), r.Title)
	default:
		v.F(`<a class="akc-title" href="%s" id="%s" aria-expanded="false">%s</a>`, v.open(r.ID), v.id("r-"+r.ID), r.Title)
	}
	if r.ID != r.Title && !v.s.QuietID {
		v.F(`<span class="akc-id">%s</span>`, r.ID)
	}
}

func (v *view) pager() {
	if v.res.Pages < 2 || v.o.Piece != "" { // which says above how many there are, and leads to them
		return
	}
	v.F(`<nav class="akc-pager" aria-label="Pages">`)
	if v.q.Page > 1 {
		v.F(`<a href="%s" rel="prev" data-ak-in-app>Previous</a>`, v.href(v.q.WithPage(v.q.Page-1)))
	}
	v.F(`<span>Page %d of %d</span>`, v.q.Page, v.res.Pages)
	if v.q.Page < v.res.Pages {
		v.F(`<a href="%s" rel="next" data-ak-in-app>Next</a>`, v.href(v.q.WithPage(v.q.Page+1)))
	}
	v.F(`</nav>`)
}

func (v *view) board() {
	var fields []int
	for _, i := range v.s.Visible() {
		if v.s.Fields[i].Key != v.q.Group && len(fields) < 3 {
			fields = append(fields, i)
		}
	}
	v.F(`<div class="akc-board">`)
	for _, g := range v.res.Groups {
		v.F(`<section class="akc-col" data-tone="%s"><h3><span%s>%s%s</span> <b>%s</b></h3><i class="akc-share" style="--n:%.3f" aria-hidden="true"></i>`,
			string(g.Tone), v.ask(v.q.Group, g.Value), dot(g.Tone), g.Label, count(g.Count), float64(g.Count)/float64(max(v.res.Matched, 1)))
		if g.Count == 0 {
			v.F(`<p class="akc-none">None</p>`)
		}
		v.F(`<ul>`)
		for _, r := range g.Rows[:min(len(g.Rows), collection.MaxCards)] {
			v.F(`<li data-akc-row%s>`, when(v.isOpen(r), ` class="is-open"`))
			v.titleLink(r, false)
			v.F(`<dl>`)
			for _, i := range fields {
				if !r.Cells[i].Missing {
					v.F(`<div><dt class="akc-sr">%s</dt><dd>%s</dd></div>`, v.s.Fields[i].Label, v.cell(v.s.Fields[i], r.Cells[i]))
				}
			}
			v.F(`</dl></li>`)
		}
		v.F(`</ul>`)
		if g.Count > collection.MaxCards {
			v.F(`<a class="akc-all" href="%s" data-ak-in-app>Show all %s</a>`, v.href(v.q.Only(v.q.Group, g.Value).WithView(collection.ViewTable)), count(g.Count))
		}
		v.F(`</section>`)
	}
	v.F(`</div>`)
}

func (v *view) matrix() {
	m := v.res.Matrix
	if m == nil {
		v.empty()
		return
	}
	gaps := 0
	for i := range m.Rows {
		for j := range m.Cols {
			if m.Counts[i][j] == 0 {
				gaps++
			}
		}
	}
	v.F(`<p class="akc-lede"><b>%s</b> of %s combinations have no %s.</p>`, count(gaps), count(len(m.Rows)*len(m.Cols)), v.s.Many)
	v.F(`<table class="akc-matrix"><caption class="akc-sr">%s by %s and %s</caption><thead><tr><th scope="col">%s</th>`,
		upperFirst(v.s.Many), m.RowField.Label, m.ColField.Label, m.RowField.Label)
	for _, c := range m.Cols {
		v.F(`<th scope="col"><span%s>%s%s</span></th>`, v.ask(m.ColField.Key, c.Value), dot(c.Tone), c.Label)
	}
	v.F(`<th scope="col">All</th></tr></thead><tbody>`)
	for i, a := range m.Rows {
		v.F(`<tr><th scope="row"><span%s>%s%s</span></th>`, v.ask(m.RowField.Key, a.Value), dot(a.Tone), a.Label)
		for j, b := range m.Cols {
			n := m.Counts[i][j]
			if n == 0 {
				v.F(`<td class="is-gap" data-label="%s"><span>0</span></td>`, b.Label)
				continue
			}
			q := v.q.Only(m.RowField.Key, a.Value).Only(m.ColField.Key, b.Value)
			v.F(`<td data-label="%s" style="--n:%.3f"><a href="%s" aria-label="%s, %s: %d">%s</a></td>`, b.Label,
				math.Sqrt(float64(n)/float64(max(m.Max, 1))), v.href(q.WithView(collection.ViewTable).WithSelected("")), a.Label, b.Label, n, count(n))
		}
		v.F(`<td class="is-total" data-label="All">%s</td></tr>`, count(m.RowTotals[i]))
	}
	v.F(`</tbody></table>`)
}

// record draws one record. full is its own page; otherwise it opens in place. at is its id in
// the page, to which the links to a neighbor also lead.
func (v *view) record(r collection.Row, full bool, at string) {
	list := v.q.WithSelected("")
	v.F(`<article class="akc-record%s" id="%s" aria-label="%s">`, when(full, " is-full"), at, r.Title)
	alone := full && v.o.Piece != "" // in another page, where there is no list around it
	if full && !alone {
		v.F(`<a class="akc-back" data-ak-in-app href="%s">← All %s</a>`, v.href(list), v.s.Many)
	}
	v.F(`<header>`)
	if full {
		v.F(`<%[1]s>%[2]s</%[1]s>`, map[bool]raw{false: "h1", true: "h3"}[alone], r.Title)
		if r.ID != r.Title && r.ID != "" {
			v.F(`<span class="akc-id">%s</span>`, r.ID)
		}
	} else if v.res.SelectedHidden || v.q.View == collection.ViewBoard {
		v.F(`<h3>%s</h3>`, r.Title)
	}
	if v.res.SelectedHidden {
		v.F(`<p class="akc-note">Your filters hide this %s.</p>`, v.s.One)
	}
	v.F(`<nav aria-label="%s">`, "This "+v.s.One)
	step := func(id, label, key string) {
		if id != "" {
			q := v.q.WithSelected(id)
			q.Full = full
			v.F(`<a href="%s" data-akc-key="%s" data-ak-in-app>%s</a>`, v.href(q)+"#"+at, key, label)
		}
	}
	if !alone {
		step(v.res.Prev, "Previous", "prev")
		step(v.res.Next, "Next", "next")
	}
	if !full {
		v.F(`<a href="%s"%s data-ak-in-app>Full page</a><a href="%s" data-akc-key="close" data-ak-in-app>Close</a>`, v.href(v.q.WithFull(r.ID)), when(v.o.Piece != "", " data-akc-plain"), v.href(list))
	}
	if full && explainview.Any(v.words) {
		v.F(`%s`, explainview.Button(v.id("words")))
	}
	v.F(`</nav></header>`)
	lead, body := "", ""
	if v.o.Lead != nil {
		lead = v.o.Lead(r)
	}
	if v.o.Body != nil {
		body = v.o.Body(r)
	}
	if lead != "" {
		v.F(`<div class="akc-first">%s</div>`, raw(lead))
	}
	beside := !full && !v.res.SelectedHidden && (v.q.View == collection.ViewTable || v.q.View == collection.ViewTimeline)
	// The open row already shows the columns, so they are left out, unless the record has
	// nothing else: an open record is never an empty box.
	columns := !beside || v.q.View != collection.ViewTable || lead == "" && body == "" && len(r.Links) == 0 && !v.further(r)
	v.F(`<dl class="akc-fields">`)
	if r.ID != r.Title && r.ID != "" && !beside && !full {
		v.F(`<div><dt>ID</dt><dd class="akc-id">%s</dd></div>`, r.ID)
	}
	switch {
	case r.Ending == collection.Going || r.Lasts() && !r.End.After(r.Start):
		v.F(`<div><dt>When</dt><dd>From %s <span class="akc-none">(%s)</span></dd></div>`, r.Start.Format("Jan 2, 2006, 15:04"), r.Lasted())
	case r.Lasts():
		v.F(`<div><dt>When</dt><dd>%s <span class="akc-none">(%s)</span></dd></div>`, collection.Between(r.Start, r.End), r.Lasted())
	}
	for i, f := range v.s.Fields {
		if f.Kind == collection.KindPoints || f.Kind == collection.KindCode {
			continue // below, where there is room to read
		}
		if !f.DetailOnly && !columns {
			continue
		}
		value := v.cell(f, r.Cells[i])
		if c, ok := v.res.Calendars[i]; ok && !r.Cells[i].Missing {
			value = v.strip(c, r.Cells[i]) + value
		}
		if r.Cells[i].Missing { // here is room to say it in words
			value = raw(`<span class="akc-none">` + escape(cmp.Or(f.Empty, "Not recorded")) + `</span>`)
		}
		v.F(`<div%s><dt><span%s>%s</span></dt><dd>%s</dd></div>`, when(f.Kind == collection.KindText && len(r.Cells[i].Text) > 24 || f.Kind == collection.KindDays, ` class="is-long"`), v.ask(f.Key, ""), f.Label, value)
	}
	if v.s.Sourced {
		v.F(`<div><dt>Source</dt><dd>`)
		switch href, ok := safeHref(v.o.Base, r.Source.Href); {
		case r.Source.Label == "":
			v.F(`<span class="akc-none">Not recorded</span>`)
		case ok:
			v.F(`<a href="%s" data-akc-plain>%s</a>`, href, r.Source.Label)
		default:
			v.F(`%s`, r.Source.Label)
		}
		if r.Source.Note != "" {
			v.F(` <span class="akc-none">%s</span>`, r.Source.Note)
		}
		v.F(`</dd></div>`)
	}
	v.F(`</dl>`)
	if body != "" {
		v.F(`<div class="akc-body">%s</div>`, raw(body))
	}
	h := "h4"
	if full {
		h = "h2"
	}
	v.F(`%s`, raw(v.part(listpart.Proof, "evidence", int(h[1]-'0'))))
	for i, f := range v.s.Fields {
		switch c := r.Cells[i]; {
		case c.Missing:
		case f.Kind == collection.KindPoints:
			v.F(`<section class="akc-points"><%s>%s</%s><ul>`, raw(h), f.Label, raw(h))
			for _, p := range c.Points {
				v.F(`<li>%s</li>`, p)
			}
			v.F(`</ul></section>`)
		case f.Kind == collection.KindCode:
			v.F(`<section class="akc-code"><%s>%s</%s>%s</section>`, raw(h), f.Label, raw(h), raw(codeview.Render(c.Text, codeview.Options{Copy: true})))
		}
	}
	level := int(h[1] - '0')
	v.inside(r, level)
	v.links(v.connected(r, level), h)
	if v.o.Mentions != nil {
		v.F(`%s`, explainview.Mentions(r.Title, v.o.Mentions(r), level))
	}
	v.F(`</article>`)
}

// further reports whether a record says more than its row in the table.
func (v *view) further(r collection.Row) bool {
	for i, f := range v.s.Fields {
		if f.DetailOnly && !r.Cells[i].Missing {
			return true
		}
	}
	return r.Lasts() || v.s.Sourced || len(r.Evidence) > 0
}

func (v *view) links(links []collection.Link, h string) {
	var order []string
	by := map[string][]collection.Link{}
	for _, l := range links {
		if _, ok := by[l.Relation]; !ok {
			order = append(order, l.Relation)
		}
		by[l.Relation] = append(by[l.Relation], l)
	}
	for _, rel := range order {
		name := upperFirst(rel)
		if name == "" {
			name = "Related"
		}
		v.F(`<section class="akc-links"><%s>%s <b>%d</b></%s><ul>`, raw(h), name, len(by[rel]), raw(h))
		for _, l := range by[rel] {
			switch href, ok := safeHref(v.o.Base, l.Href); {
			case l.RecordID != "" && v.res.All != nil && !slices.ContainsFunc(v.res.All, func(r collection.Row) bool { return r.ID == l.RecordID }):
				v.F(`<li>%s <span class="akc-none">(not here)</span>`, l.Label)
			case l.RecordID != "":
				v.F(`<li><a href="%s">%s</a>`, v.href(v.q.WithPage(0).WithSelected(l.RecordID))+"#"+v.id("open"), l.Label)
			case ok:
				v.F(`<li><a href="%s" data-akc-plain>%s</a>`, href, l.Label)
			case l.Href != "":
				v.F(`<li>%s <span class="akc-none">(link not allowed)</span>`, l.Label)
			default:
				v.F(`<li>%s`, l.Label)
			}
			if l.Note != "" {
				v.F(`<p>%s</p>`, l.Note)
			}
			v.F(`</li>`)
		}
		v.F(`</ul></section>`)
	}
}

func upperFirst(s string) string {
	first, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(first)) + s[n:]
}
