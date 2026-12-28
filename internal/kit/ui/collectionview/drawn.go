// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/kit/collection"
)

// drawn is whether a column of the table is a picture, which needs the width.
func (v *view) drawn() bool { return len(v.res.Rulers)+len(v.res.Calendars) > 0 }

// The sizes of a strip of days, in its own units, which are pixels on a wide screen.
const (
	stripHigh = 36
	barsHigh  = 18
)

// step is how wide a day is drawn, with the gap after it.
func step(days int) (wide, gap int) {
	switch {
	case days <= 16:
		return 17, 2
	case days <= 31:
		return 10, 2
	case days <= 62:
		return 5, 1
	}
	return 4, 1
}

// rulerHead writes the numbers of a scale over its column. The limit always has its number, and another
// one only where there is room, for a wide column and for a narrow one.
func (v *view) rulerHead(r collection.Ruler) {
	v.F(`<svg class="akc-ruler" aria-hidden="true">`)
	type box struct{ from, to float64 }
	fits := func(taken *[]box, x, text, width float64) bool {
		from := min(max(x*width-text/2, 0), width-text)
		b := box{from - 2, from + text + 2}
		if slices.ContainsFunc(*taken, func(o box) bool { return b.from < o.to && o.from < b.to }) {
			return false
		}
		*taken = append(*taken, b)
		return true
	}
	ticks := slices.Clone(r.Ticks)
	weight := func(t collection.RulerTick) int { // the limit, then the ends
		switch {
		case t.Limit:
			return 0
		case t.At <= 0 || t.At >= 1:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(ticks, func(a, b collection.RulerTick) int { return cmp.Compare(weight(a), weight(b)) })
	var wide, narrow []box
	for _, t := range ticks {
		text := float64(utf8.RuneCountInString(t.Text)) * 6.7
		inNarrow := fits(&narrow, t.At, text, 128)
		if !fits(&wide, t.At, text, 200) {
			continue
		}
		anchor, at := "middle", 100*t.At
		if t.At*128 < text/2 {
			anchor, at = "start", 0
		} else if (1-t.At)*128 < text/2 {
			anchor, at = "end", 100
		}
		class := map[bool]string{true: "is-limit"}[t.Limit]
		if !inNarrow {
			class = "is-wide"
		}
		v.F(`<text x="%.2f%%" y="11" text-anchor="%s"%s>%s</text>`, at, raw(anchor), whenMade(class != "", made(` class="%s"`, class)), t.Text)
	}
	v.F(`</svg>`)
}

// onRuler draws a number where it stands on the scale of its column.
func (v *view) onRuler(f collection.FieldInfo, r collection.Ruler, c collection.Cell) {
	v.F(`<svg class="akc-rule" aria-hidden="true">`)
	if l := f.Limit; l != nil {
		at := 100 * r.Place(l.At)
		from, wide := at, 100-at
		if l.Below {
			from, wide = 0, at
		}
		v.F(`<rect class="is-zone" x="%.2f%%" width="%.2f%%" height="100%%"/><line class="is-limit" x1="%.2f%%" x2="%.2f%%" y2="100%%"/>`, from, wide, at, at)
	}
	if u := c.Usual; u != nil {
		v.F(`<line class="is-usual" x1="%.2f%%" x2="%.2f%%" y1="50%%" y2="50%%"/>`, 100*r.Place(u.Low), 100*r.Place(u.High))
	}
	if !c.Missing {
		v.F(`<circle%s cx="%.2f%%" cy="50%%" r="6"/>`, when(f.Limit.Over(c.Number), ` class="is-over"`), 100*r.Place(c.Number))
	}
	v.F(`</svg>`)
}

// daysHead counts for each day how many records had trouble, as a bar that leads to them, and says from
// when to when the strips below it go.
func (v *view) daysHead(key string, c collection.Calendar) {
	size, gap := step(c.Days)
	wide, most, worst := size*c.Days-gap, 1, -1
	says := make([]string, len(c.Told))
	for i, d := range c.Told {
		if d.Trouble >= most {
			most, worst = d.Trouble, i
		}
		says[i] = d.Says()
	}
	said, _ := json.Marshal(says)
	v.F(`<div class="akc-span">`)
	if worst >= 0 { // what the bars count, above the highest one
		at, anchor := 100*(float64(worst)+.5)/float64(c.Days), "middle"
		if at < 40 {
			at, anchor = 0, "start"
		} else if at > 60 {
			at, anchor = 100*float64(worst+1)/float64(c.Days), "end"
		}
		v.F(`<svg class="akc-most" aria-hidden="true"><text x="%.1f%%" y="11" text-anchor="%s">%s with trouble</text></svg>`, at, raw(anchor), count(most))
	}
	v.F(`<svg class="akc-days is-head" viewBox="0 0 %d %d" width="%d" role="group" aria-label="Days with trouble" data-akc-days="%s" data-akc-step="%d">`, wide, barsHigh, wide, string(said), size)
	for i, d := range c.Told {
		if d.Trouble == 0 {
			continue
		}
		high := max(2, barsHigh*float64(d.Trouble)/float64(most))
		v.F(`<a id="%s" href="%s" aria-label="%s"><rect class="is-hit" x="%d" width="%d" height="%d"/><rect x="%d" y="%.1f" width="%d" height="%.1f"/></a>`,
			v.id("day-"+key+"-"+d.On.Format(time.DateOnly)), v.href(v.q.Keep(d.Filter).WithSelected("")), d.Says()+". Show "+map[bool]string{true: "the one with trouble", false: fmt.Sprintf("the %d with trouble", d.Trouble)}[d.Trouble == 1],
			i*size, size, barsHigh, i*size, barsHigh-high, size-gap, high)
	}
	last := "today"
	if wide > 120 {
		last = c.First.AddDate(0, 0, c.Days-1).Format("Jan 2") + ", today"
	}
	v.F(`</svg><p aria-hidden="true">`)
	if wide > 90 { // there is room for both
		v.F(`<span>%s</span>`, c.First.Format("Jan 2"))
	}
	v.F(`<span>%s</span></p></div>`, last)
}

// strip draws what a record was on each day of the calendar. A day that nobody recorded is a dot, so that it is not
// taken for a good one.
func (v *view) strip(c collection.Calendar, cell collection.Cell) raw {
	var p page
	size, gap := step(c.Days)
	paths := map[collection.Tone]*strings.Builder{}
	var tones []collection.Tone
	var marks, feet, none strings.Builder
	recorded := make([]bool, c.Days)
	for _, d := range cell.Days {
		at, ok := c.Place(d.On)
		if !ok {
			continue
		}
		x, w := at*size, size-gap
		if d.Marked {
			half := max(2, min(w/2, 5))
			fmt.Fprintf(&marks, "M%d %dl%d %dh%dz", x+w/2, stripHigh-half-1, half, half, -2*half)
		}
		if d.Was.Value == "" {
			continue
		}
		recorded[at] = true
		path := paths[d.Was.Tone]
		if path == nil {
			path = &strings.Builder{}
			paths[d.Was.Tone], tones = path, append(tones, d.Was.Tone)
		}
		top, high := 4, 20
		switch d.Was.Tone {
		case collection.ToneDanger:
			top, high = 0, 28
		case collection.ToneCaution, collection.ToneUnknown:
			top, high = 7, 14
		case collection.TonePositive: // the bar is pale, so that trouble stands out, and its foot is not
			fmt.Fprintf(&feet, "M%d 22h%dv2h%dz", x, w, -w)
		}
		fmt.Fprintf(path, "M%d %dh%dv%dh%dz", x, top, w, high, -w)
	}
	wide := size*c.Days - gap
	p.F(`<svg class="akc-days" viewBox="0 0 %d %d" width="%d" aria-hidden="true">`, wide, stripHigh, wide)
	for _, t := range tones {
		p.F(`<path data-tone="%s" d="%s"/>`, string(t), raw(paths[t].String()))
	}
	for at, is := range recorded {
		if !is {
			fmt.Fprintf(&none, "M%d 13h2v2h-2z", at*size+(size-gap)/2-1)
		}
	}
	if feet.Len() > 0 {
		p.F(`<path class="is-foot" d="%s"/>`, raw(feet.String()))
	}
	if none.Len() > 0 {
		p.F(`<path class="is-none" d="%s"/>`, raw(none.String()))
	}
	if marks.Len() > 0 {
		p.F(`<path class="is-mark" d="%s"/>`, raw(marks.String()))
	}
	p.F(`</svg>`)
	return raw(p.String())
}

// key says what the signs of the drawn columns mean.
func (v *view) key(cols []int) {
	if !v.drawn() {
		return
	}
	v.F(`<div class="akc-key">`)
	for _, i := range cols {
		f := v.s.Fields[i]
		if r, ok := v.res.Rulers[i]; ok && (f.Limit != nil || f.Usual) {
			v.F(`<p><b>%s</b>`, f.Label)
			if f.Limit != nil {
				sign := raw(`<svg class="akc-sign is-ruler" viewBox="0 0 16 16" aria-hidden="true"><rect class="is-zone" x="3" width="13" height="16"/><path class="is-limit" d="M3 0V16"/></svg>`)
				if r.Over > 0 {
					v.F(`<a href="%s">%s%s: %s</a>`, v.href(v.q.Keep(r.Filter).WithSelected("")), sign, f.LimitText(), count(r.Over))
				} else {
					v.F(`<span>%s%s: none</span>`, sign, f.LimitText())
				}
			}
			if f.Usual {
				v.F(`<span><svg class="akc-sign is-ruler" viewBox="0 0 16 16" aria-hidden="true"><path class="is-usual" d="M3 8H13"/></svg>Where it usually is</span>`)
			}
			v.F(`</p>`)
		}
		if c, ok := v.res.Calendars[i]; ok {
			v.F(`<p><b>%s</b><span>The worst of each day</span>`, f.Label)
			for _, c := range f.Choices {
				v.F(`<span%s><svg class="akc-sign" viewBox="0 0 16 28" aria-hidden="true"><path data-tone="%s" d="%s"/>%s</svg>%s</span>`, v.ask(f.Key, c.Value), string(c.Tone), raw(signOf(c.Tone)),
					when(c.Tone == collection.TonePositive, `<path class="is-foot" d="M1 21h14v3h-14z"/>`), c.Label)
			}
			if slices.ContainsFunc(c.Told, func(d collection.DayTold) bool { return d.Unknown > 0 }) {
				v.F(`<span><svg class="akc-sign" viewBox="0 0 16 28" aria-hidden="true"><path class="is-none" d="M6 12h4v4h-4z"/></svg>Not recorded</span>`)
			}
			if f.Mark != "" {
				v.F(`<span><svg class="akc-sign" viewBox="0 0 16 28" aria-hidden="true"><path class="is-mark" d="M8 11l5 5h-10z"/></svg>%s</span>`, f.Mark)
			}
			v.F(`</p>`)
		}
	}
	v.F(`</div>`)
}

func signOf(t collection.Tone) string {
	switch t {
	case collection.ToneDanger:
		return "M1 0h14v28h-14z"
	case collection.ToneCaution, collection.ToneUnknown:
		return "M1 7h14v14h-14z"
	}
	return "M1 4h14v20h-14z"
}
