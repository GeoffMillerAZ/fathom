// Copied from app-kit. Return a fix with: slipstock back app-kit

package collection

import (
	"cmp"
	"encoding/csv"
	"encoding/json"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/kit/evidence"
)

// WriteCSV writes the result's rows with raw values: full-precision numbers and
// RFC 3339 times. Text that a spreadsheet would run as a formula is quoted.
func WriteCSV(w io.Writer, res Result) error {
	cw := csv.NewWriter(w)
	head := []string{"id", "title"}
	for _, f := range res.Schema.Fields {
		label := f.Label
		if f.Unit != "" {
			label += " (" + f.Unit + ")"
		}
		head = append(head, label)
	}
	if err := cw.Write(head); err != nil {
		return err
	}
	for _, r := range res.Rows {
		rec := []string{inert(r.ID), inert(r.Title)}
		for i, c := range r.Cells {
			rec = append(rec, rawText(res.Schema.Fields[i].Kind, c))
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func rawText(k Kind, c Cell) string {
	if c.Missing {
		return ""
	}
	switch k {
	case KindNumber:
		return strconv.FormatFloat(c.Number, 'f', -1, 64)
	case KindTime:
		return c.Time.Format(time.RFC3339Nano)
	case KindCategory, KindTags:
		return inert(strings.Join(c.values(), "; "))
	case KindPoints:
		return inert(strings.Join(c.Points, "\n"))
	case KindDays:
		var out []string
		for _, d := range c.Days {
			if d.Was.Value != "" {
				out = append(out, d.On.Format(time.DateOnly)+":"+d.Was.Value)
			}
		}
		return inert(strings.Join(out, "; "))
	}
	return inert(c.Text)
}

func inert(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func (c Cell) values() []string {
	out := make([]string, len(c.Values))
	for i, v := range c.Values {
		out[i] = v.Value
	}
	return out
}

// ExportDay is one day of a days field.
type ExportDay struct {
	Day  string `json:"day"`
	Was  string `json:"was,omitempty"`  // left out when nobody recorded it
	Mark string `json:"mark,omitempty"` // what happened on it, such as "Released"
}

// Export is the JSON form of a result. Field values are keyed by field key, and a
// missing value is null.
type Export struct {
	Collection string      `json:"collection"`
	Total      int         `json:"total"`
	Matched    int         `json:"matched"`
	Aside      int         `json:"set_aside,omitempty"` // records that match and are left out
	Now        *time.Time  `json:"now,omitempty"`       // the last moment that the records can speak of
	Skew       float64     `json:"clocks_differ_by_seconds,omitempty"`
	Gaps       []ExportGap `json:"not_recorded,omitempty"`
	// Units has the unit of each number that has one, by its field. Without it a program that reads
	// 612 cannot say 612 what.
	Units   map[string]string `json:"units,omitempty"`
	Records []ExportRecord    `json:"records"`
}

// ExportGap is a stretch of time that the records cannot speak of. A missing side is open.
type ExportGap struct {
	From  *time.Time `json:"from,omitempty"`
	To    *time.Time `json:"to,omitempty"`
	Field string     `json:"field,omitempty"`
	Value string     `json:"value,omitempty"`
	Why   string     `json:"why,omitempty"`
}

type ExportRecord struct {
	ID     string                `json:"id"`
	Title  string                `json:"title"`
	Start  *time.Time            `json:"start,omitempty"`
	End    *time.Time            `json:"end,omitempty"`
	Ending string                `json:"ending,omitempty"` // "going", without an end, or "last seen" at the end
	Fields map[string]any        `json:"fields"`
	Usual  map[string][2]float64 `json:"usual,omitempty"`   // from where to where a number usually is, by its field
	Cause  string                `json:"cause,omitempty"`   // the ID of the record that led to this one
	Known  *time.Time            `json:"known,omitempty"`   // when somebody learned of it
	Same   string                `json:"same_as,omitempty"` // what it is an occurrence of, when the title says more
	Source *ExportLink           `json:"source,omitempty"`  // who or what wrote it down
	Parent string                `json:"parent,omitempty"`  // the ID of the record that it is a part of
	Links  []ExportLink          `json:"links,omitempty"`
	// Evidence has each verdict as it stood when this was written, so an old pass is not one here.
	Evidence []evidence.Piece `json:"evidence,omitempty"`
}

type ExportLink struct {
	Relation string `json:"relation,omitempty"`
	Label    string `json:"label"`
	Href     string `json:"href,omitempty"`
	RecordID string `json:"record_id,omitempty"`
	Note     string `json:"note,omitempty"`
}

// Export converts a result for JSON output.
func (res Result) Export() Export {
	out := Export{Collection: res.Schema.Name, Total: res.Total, Matched: res.Matched, Aside: res.Aside, Records: make([]ExportRecord, 0, len(res.Rows))}
	if out.Skew = res.Schema.Skew.Seconds(); res.Schema.told && !res.Now.IsZero() {
		out.Now = &res.Now
	}
	for _, i := range res.Columns {
		if f := res.Schema.Fields[i]; f.Unit != "" {
			if out.Units == nil {
				out.Units = map[string]string{}
			}
			out.Units[f.Key] = f.Unit
		}
	}
	bound := func(t time.Time) *time.Time {
		if t.IsZero() {
			return nil
		}
		return &t
	}
	for _, g := range res.Gaps {
		out.Gaps = append(out.Gaps, ExportGap{bound(g.From), bound(g.To), g.Field, g.Value, g.Why})
	}
	for _, r := range res.Rows {
		rec := ExportRecord{ID: r.ID, Title: r.Title, Fields: make(map[string]any, len(r.Cells))}
		if !r.Start.IsZero() {
			start := r.Start
			rec.Start = &start
			if r.Ending != Going && !r.End.Equal(r.Start) {
				end := r.End
				rec.End = &end
			}
			rec.Ending = map[Ending]string{Going: "going", LastSeen: "last seen"}[r.Ending]
		}
		for i, c := range r.Cells {
			f := res.Schema.Fields[i]
			var v any
			switch {
			case f.Kind == KindDays:
				days := []ExportDay{}
				for _, d := range c.Days {
					e := ExportDay{Day: d.On.Format(time.DateOnly), Was: d.Was.Value}
					if d.Marked {
						e.Mark = f.Mark
					}
					days = append(days, e)
				}
				v = days
			case c.Missing && (f.Kind == KindTags || f.Kind == KindPoints):
				v = []string{}
			case c.Missing:
			case f.Kind == KindNumber:
				v = c.Number
			case f.Kind == KindTime:
				v = c.Time
			case f.Kind == KindTags:
				v = c.values()
			case f.Kind == KindPoints:
				v = c.Points
			case f.Kind == KindCategory:
				v = c.Values[0].Value
			default:
				v = c.Text
			}
			rec.Fields[f.Key] = v
			if c.Usual != nil {
				if rec.Usual == nil {
					rec.Usual = map[string][2]float64{}
				}
				rec.Usual[f.Key] = [2]float64{c.Usual.Low, c.Usual.High}
			}
		}
		rec.Parent, rec.Cause = r.Parent, r.Cause
		if !r.Known.IsZero() {
			rec.Known = &r.Known
		}
		if r.Same != r.Title {
			rec.Same = r.Same
		}
		if r.Source.Label != "" {
			source := ExportLink(r.Source)
			rec.Source = &source
		}
		for _, l := range r.Links {
			rec.Links = append(rec.Links, ExportLink(l))
		}
		rec.Evidence = slices.Clone(r.Evidence)
		for i, e := range rec.Evidence {
			if e.Verdict != nil { // an old pass is not one any more
				v := e.Verdict.AsOf(cmp.Or(res.Now, time.Now()))
				rec.Evidence[i].Verdict = &v
			}
		}
		out.Records = append(out.Records, rec)
	}
	return out
}

// WriteJSON writes the result as one indented JSON document.
func WriteJSON(w io.Writer, res Result) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(res.Export())
}

// Visible lists the fields that belong in a table.
func (s Schema) Visible() []int {
	var out []int
	for i, f := range s.Fields {
		if !f.DetailOnly {
			out = append(out, i)
		}
	}
	return slices.Clip(out)
}
