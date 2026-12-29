// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"fmt"
	"io"
	"math"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/kit/cli/text"
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
)

// recordTable is a table of records, with the columns that draw as pictures where they have room.
// marked is whether a day has room for its sign.
func (d display) recordTable(res collection.Result, rows []collection.Row, fields []int, explicit bool) (t text.Table, marked bool) {
	t = recordTable(res.Schema, rows, fields, explicit)
	if d.markdown || d.options.Width == 0 || len(res.Rulers)+len(res.Calendars) == 0 {
		return t, false
	}
	first := len(t.Columns) - len(fields)
	// The widest pictures that leave some room for the words beside them.
	for _, size := range []struct{ scale, day, word int }{{24, 2, 12}, {16, 1, 12}, {0, 1, 12}, {0, 1, 4}} {
		if size.day == 2 {
			for _, c := range res.Calendars {
				if c.Days > 16 {
					size.day = 1
				}
			}
		}
		if need(t, res, fields, first, size.scale, size.day, size.word) > d.options.Width {
			continue
		}
		for n, i := range fields {
			f, col := res.Schema.Fields[i], &t.Columns[first+n]
			if r, ok := res.Rulers[i]; ok && size.scale > 0 {
				number := col.Min
				col.Align, col.Below = text.Left, ticks(r, size.scale)
				for k, row := range rows {
					t.Rows[k][first+n].Picture = onRuler(f, r, row.Cells[i], size.scale, number)
				}
			}
			if c, ok := res.Calendars[i]; ok {
				from, to := c.First.Format("Jan 2"), c.First.AddDate(0, 0, c.Days-1).Format("Jan 2")
				wide := c.Days * size.day
				if col.Below = "today"; len(from)+1+len(to)+7 <= wide {
					to += ", today"
				}
				if len(from)+1+len(to) <= wide {
					col.Below = from + strings.Repeat(" ", wide-len(from)-len(to)) + to
				}
				for k, row := range rows {
					if !row.Cells[i].Missing {
						t.Rows[k][first+n].Picture = onDays(c, row.Cells[i], size.day)
					}
				}
			}
		}
		return t, size.day > 1
	}
	return t, false
}

// need is how wide a table is at least with its pictures.
func need(t text.Table, res collection.Result, fields []int, first, scale, day, word int) int {
	total := 2 * (len(t.Columns) - 1)
	for k, col := range t.Columns {
		wide := 0
		for _, row := range t.Rows {
			wide = max(wide, text.StringWidth(text.Clean(row[k].Text)))
		}
		wide = max(wide, text.StringWidth(col.Label))
		if k > 0 && col.Min == 0 {
			wide = min(wide, word)
		}
		if k >= first {
			if _, ok := res.Rulers[fields[k-first]]; ok && scale > 0 {
				wide = scale + 2 + col.Min
			}
			if c, ok := res.Calendars[fields[k-first]]; ok {
				wide = c.Days * day
			}
		}
		total += wide
	}
	return total
}

func column(at float64, wide int) int { return int(math.Round(at * float64(wide-1))) }

// ticks writes the numbers of a scale over it, the limit first and the others where there is room.
func ticks(r collection.Ruler, wide int) string {
	line := []rune(strings.Repeat(" ", wide+8))
	put := func(t collection.RulerTick) {
		word := []rune(t.Text)
		from := max(min(column(t.At, wide)-len(word)/2, len(line)-len(word)), 0) // a long unit is cut
		for i := max(from-1, 0); i < min(from+len(word)+1, len(line)); i++ {
			if line[i] != ' ' {
				return
			}
		}
		copy(line[from:], word)
	}
	for _, limit := range []bool{true, false} {
		for _, t := range r.Ticks {
			if t.Limit == limit {
				put(t)
			}
		}
	}
	return strings.TrimRight(string(line), " ")
}

// onRuler draws a number on the scale of its column, and writes it behind.
func onRuler(f collection.FieldInfo, r collection.Ruler, c collection.Cell, wide, number int) []text.Run {
	signs, tones := make([]string, wide), make([]string, wide)
	for i := range signs {
		signs[i] = " "
	}
	if u := c.Usual; u != nil {
		for i := column(r.Place(u.Low), wide); i <= column(r.Place(u.High), wide); i++ {
			signs[i], tones[i] = "━", string(collection.ToneMuted)
		}
	}
	if f.Limit != nil {
		i := column(r.Place(f.Limit.At), wide)
		signs[i], tones[i] = "│", string(collection.ToneMuted)
	}
	if !c.Missing {
		i := column(r.Place(c.Number), wide)
		if signs[i], tones[i] = "●", ""; f.Limit.Over(c.Number) {
			signs[i], tones[i] = text.Sign(string(collection.ToneCaution)), string(collection.ToneCaution)
		}
	}
	cell := displayCell(c)
	said := text.Clean(cell.Text)
	return append(joined(signs, tones), text.Run{Text: strings.Repeat(" ", max(2, 2+number-text.StringWidth(said))) + said, Tone: cell.Tone})
}

// onDays draws a sign for each day. With two columns for a day, a line before it says that something
// happened on it, such as a release.
func onDays(c collection.Calendar, cell collection.Cell, wide int) []text.Run {
	signs, tones := make([]string, c.Days*wide), make([]string, c.Days*wide)
	for i := range signs {
		if signs[i] = " "; i%wide == wide-1 {
			signs[i], tones[i] = notRecorded, string(collection.ToneMuted)
		}
	}
	for _, d := range cell.Days {
		n, ok := c.Place(d.On)
		if !ok {
			continue
		}
		at := n*wide + wide - 1
		if d.Marked && wide > 1 {
			signs[at-1] = "|"
		}
		if d.Was.Value != "" {
			signs[at], tones[at] = daySign(d.Was.Tone), string(d.Was.Tone)
		}
	}
	return joined(signs, tones)
}

// notRecorded is a day of which nobody knows what it was. The page draws a dot as well.
const notRecorded = "·"

// daySign is small for a day on which nothing was wrong, so that the others stand out.
func daySign(t collection.Tone) string {
	if t == collection.TonePositive {
		return "▂"
	}
	if s := text.Sign(string(t)); s != "" {
		return s
	}
	return "-"
}

func joined(signs, tones []string) []text.Run {
	var out []text.Run
	for i, s := range signs {
		if n := len(out); n > 0 && out[n-1].Tone == tones[i] {
			out[n-1].Text += s
			continue
		}
		out = append(out, text.Run{Text: s, Tone: tones[i]})
	}
	return out
}

// key says what the signs of the drawn columns mean, below the table.
func (d display) key(res collection.Result, t text.Table, fields []int, marked bool) error {
	first := len(t.Columns) - len(fields)
	for n, i := range fields {
		if t.Columns[first+n].Below == "" {
			continue
		}
		f := res.Schema.Fields[i]
		var said []string
		if r, ok := res.Rulers[i]; ok {
			if f.Limit != nil {
				said = append(said, fmt.Sprintf("│ %s: %d", f.LimitText(), r.Over))
			}
			if f.Usual {
				said = append(said, "━ where it usually is")
			}
		} else {
			for _, c := range f.Choices {
				said = append(said, daySign(c.Tone)+" "+c.Label)
			}
			if slices.ContainsFunc(res.Calendars[i].Told, func(d collection.DayTold) bool { return d.Unknown > 0 }) {
				said = append(said, notRecorded+" Not recorded")
			}
			if f.Mark != "" && marked {
				said = append(said, "| "+f.Mark)
			}
		}
		if len(said) == 0 {
			continue
		}
		line := text.Clean(f.Label + ": " + strings.Join(said, ", "))
		if _, err := io.WriteString(d.w, text.Paint(strings.Join(text.Wrap(line, d.options.Width), "\n"), string(collection.ToneMuted), d.options)+"\n"); err != nil {
			return err
		}
	}
	return nil
}
