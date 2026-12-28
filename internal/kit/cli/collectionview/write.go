// Copied from app-kit. Return a fix with: slipstock back app-kit

package collectionview

import (
	"cmp"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/kit/cli/listpart"
	"github.com/geoffmilleraz/fathom/internal/kit/cli/text"
	"github.com/geoffmilleraz/fathom/internal/kit/collection"
	"github.com/geoffmilleraz/fathom/internal/kit/evidence"
)

// Write renders res using the output and column flags. When a limit hides
// records, group and matrix counts still describe all matches.
func (f *Flags) Write(stdout, stderr io.Writer, environ []string, res collection.Result) error {
	if !slices.Contains(formats, f.output) {
		return invalid(fmt.Sprintf("Unknown output format %q", f.output), f.output, slices.Clone(formats))
	}
	if err := warnings(stderr, res); err != nil {
		return err
	}
	// A timeline names the most important records and counts the rest, and it shows what lies
	// before and after an empty period.
	timed := f.output == "table" && res.Selected == nil && res.Query.View == collection.ViewTimeline && len(res.Timeline)+len(res.Linked) > 0
	if timed && f.limit > 0 {
		if _, err := fmt.Fprintf(stderr, "A timeline shows all %s, so -limit changes nothing.\n", text.Clean(res.Schema.Many)); err != nil {
			return err
		}
	}
	if res.Selected == nil && res.Matched == 0 && (!timed || len(res.Timeline) == 0) {
		if _, err := fmt.Fprintf(stderr, "No %s match.%s\n", text.Clean(res.Schema.Many), text.Clean(wayOn(res))); err != nil {
			return err
		}
		if f.output == "table" && !timed { // what is pinned stays
			return nil
		}
	}
	if res.Selected != nil {
		res.Rows = []collection.Row{*res.Selected}
		res.Groups, res.Matrix = nil, nil
	} else if f.limit > 0 && len(res.Rows) > f.limit && !timed {
		if _, err := fmt.Fprintf(stderr, "Showing %d of %d matching %s (%d hidden).\n", f.limit, res.Matched, text.Clean(res.Schema.Many), len(res.Rows)-f.limit); err != nil {
			return err
		}
		res = limited(res, f.limit)
	}
	if a := res.Schema.Aside; a != nil && res.Aside > 0 && res.Selected == nil {
		// After the list, where the next question comes up.
		defer func() {
			if res.Aside == 1 {
				fmt.Fprintf(stderr, "One of the %s is left out. Add -all to see it.\n", text.Clean(a.Name))
				return
			}
			fmt.Fprintf(stderr, "%d %s are left out. Add -all to see them.\n", res.Aside, text.Clean(a.Name))
		}()
	}
	fields, err := f.fields(res)
	if err != nil {
		return err
	}
	switch f.output {
	case "json", "jsonl", "csv":
		return f.writeData(stdout, res, fields)
	case "table":
		if p, ok := listpart.Find(f.parts, listpart.Timeline); ok && p.Answer != nil {
			if write := p.Answer(listpart.Ask{Result: res, Options: text.Detect(stdout, environ), Window: window}); write != nil {
				return write(stdout)
			}
		}
		fallthrough
	default:
		view := display{w: stdout, parts: f.parts, options: text.Detect(stdout, environ), markdown: f.output == "markdown", looks: f.looks}
		return view.write(res, fields, f.columns != "")
	}
}

// wayOn says where to look when a search finds nothing.
func wayOn(res collection.Result) string {
	if res.Without > 0 {
		return fmt.Sprintf(" Without the filters, %d would.", res.Without)
	}
	if len(res.Near) == 0 {
		return ""
	}
	near := make([]string, len(res.Near))
	for i, r := range res.Near {
		near[i] = fmt.Sprintf("%s (%s)", r.Title, r.ID)
		if r.Title == r.ID {
			near[i] = r.ID
		}
	}
	return " The closest: " + strings.Join(near, ", ") + "."
}

func warnings(w io.Writer, res collection.Result) error {
	for _, p := range res.Problems {
		if _, err := fmt.Fprintf(w, "Warning: %s\n", text.Clean(p.Message)); err != nil {
			return err
		}
	}
	return nil
}

func (f *Flags) fields(res collection.Result) ([]int, error) {
	if f.columns != "" {
		var fields []int
		for _, key := range strings.Split(f.columns, ",") {
			_, i, ok := res.Schema.Field(res.Schema.Key(key))
			if !ok {
				return nil, invalid(fmt.Sprintf("Unknown field %q", key), key, f.keys(anything))
			}
			fields = append(fields, i)
		}
		return fields, nil
	}
	if res.Selected != nil || (f.output != "table" && f.output != "markdown") {
		fields := make([]int, len(res.Schema.Fields))
		for i := range fields {
			fields[i] = i
		}
		return fields, nil
	}
	fields := slices.Clone(res.Columns)
	if _, g, ok := res.Schema.Field(res.Query.Group); ok && res.Groups != nil && res.Schema.Fields[g].Kind == collection.KindCategory {
		fields = slices.DeleteFunc(fields, func(i int) bool { return i == g }) // the heading says it
	}
	return fields, nil
}

func limited(res collection.Result, limit int) collection.Result {
	res.Rows = res.Rows[:limit]
	// Groups reference the same cells as Rows. Cell identity distinguishes
	// records that share an ID or have no ID.
	visible := make(map[*collection.Cell]bool, limit)
	for _, row := range res.Rows {
		visible[&row.Cells[0]] = true
	}
	res.Groups = slices.Clone(res.Groups)
	for i, group := range res.Groups {
		var rows []collection.Row
		for _, row := range group.Rows {
			if visible[&row.Cells[0]] {
				rows = append(rows, row)
			}
		}
		res.Groups[i].Rows = rows
	}
	return res
}

func project(res collection.Result, fields []int) collection.Result {
	schema := res.Schema
	schema.Fields = make([]collection.FieldInfo, len(fields))
	for i, j := range fields {
		schema.Fields[i] = res.Schema.Fields[j]
	}
	res.Schema = schema
	res.Rows = slices.Clone(res.Rows)
	for i, row := range res.Rows {
		res.Rows[i].Cells = make([]collection.Cell, len(fields))
		for k, j := range fields {
			res.Rows[i].Cells[k] = row.Cells[j]
		}
	}
	return res
}

type coverageRow struct {
	Value  string         `json:"value"`
	Counts map[string]int `json:"counts"`
	Total  int            `json:"total"`
}

type groupCount struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Count int    `json:"count"`
}

func (f *Flags) writeData(w io.Writer, res collection.Result, fields []int) error {
	var coverage []coverageRow
	if m := res.Matrix; m != nil {
		coverage = make([]coverageRow, len(m.Rows))
		for i, row := range m.Rows {
			record := coverageRow{Value: row.Value, Total: m.RowTotals[i], Counts: make(map[string]int, len(m.Cols))}
			for j, col := range m.Cols {
				record.Counts[col.Value] = m.Counts[i][j]
			}
			coverage[i] = record
		}
	}
	var way any
	if p, ok := listpart.Find(f.parts, listpart.Connected); ok && p.Data != nil {
		way = p.Data(res)
	}
	res = project(res, fields)
	switch f.output {
	case "json":
		var groups []groupCount
		var matrix *[]coverageRow
		if res.Matrix != nil {
			matrix = &coverage
		}
		for _, group := range res.Groups {
			groups = append(groups, groupCount{group.Value, group.Label, group.Count})
		}
		return text.WriteJSON(w, struct {
			collection.Export
			Way      any            `json:"way,omitempty"`
			Groups   []groupCount   `json:"groups,omitempty"`
			Coverage *[]coverageRow `json:"coverage,omitempty"`
		}{Export: res.Export(), Way: way, Groups: groups, Coverage: matrix})
	case "jsonl":
		if res.Matrix != nil {
			return text.WriteLines(w, coverage)
		}
		return text.WriteLines(w, res.Export().Records)
	default:
		if res.Matrix != nil {
			return writeMatrixCSV(w, res.Matrix)
		}
		return collection.WriteCSV(w, res)
	}
}

func writeMatrixCSV(w io.Writer, m *collection.Matrix) error {
	table := matrixTable(m)
	cw := csv.NewWriter(w)
	header := make([]string, len(table.Columns))
	for i, col := range table.Columns {
		header[i] = inertCSV(col.Label)
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, row := range table.Rows {
		record := make([]string, len(row))
		for i, cell := range row {
			record[i] = inertCSV(cell.Text)
		}
		if err := cw.Write(record); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

func inertCSV(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

type display struct {
	w        io.Writer
	parts    []listpart.Part
	options  text.Options
	markdown bool
	looks    map[string]evidence.Look // what the sources of the open record say now
}

func (d display) write(res collection.Result, fields []int, explicit bool) error {
	if res.Selected != nil {
		row, drawn := *res.Selected, !d.markdown && (len(res.Schema.Relations) > 0 || res.Schema.Nested)
		if _, ok := listpart.Find(d.parts, listpart.Connected); ok && drawn { // the picture has the others
			row.Links = res.Loose(row.Links)
		}
		if err := d.detail(res, row, fields); err != nil || !drawn {
			return err
		}
		return d.connected(res)
	}
	if res.Matrix != nil {
		return d.table(matrixTable(res.Matrix))
	}
	if res.Query.View == collection.ViewTimeline && !d.markdown {
		p, _ := listpart.Find(d.parts, listpart.Timeline)
		return p.Draw(listpart.Ask{Result: res, Options: d.options, Window: window})(d.w)
	}
	if res.Groups != nil && !d.markdown {
		// One table for all groups, so that their columns are the same.
		var all []collection.Row
		for _, group := range res.Groups {
			all = append(all, group.Rows...)
		}
		t, marked := d.recordTable(res, all, fields, explicit)
		lines := t.Rows
		t.Rows = nil
		for _, group := range res.Groups {
			t.Rows = append(t.Rows, []text.Cell{{Text: fmt.Sprintf("%s (%d)", group.Label, group.Count), Tone: string(group.Tone), Heading: true}})
			t.Rows = append(t.Rows, lines[:len(group.Rows)]...)
			lines = lines[len(group.Rows):]
		}
		if err := d.table(t); err != nil {
			return err
		}
		return d.key(res, t, fields, marked)
	}
	if res.Groups == nil {
		if len(res.Rows) == 0 {
			return nil
		}
		t, marked := d.recordTable(res, res.Rows, fields, explicit)
		if err := d.table(t); err != nil {
			return err
		}
		return d.key(res, t, fields, marked)
	}
	for i, group := range res.Groups {
		if i > 0 {
			if _, err := fmt.Fprintln(d.w); err != nil {
				return err
			}
		}
		if err := d.heading(fmt.Sprintf("%s (%d)", group.Label, group.Count)); err != nil {
			return err
		}
		if len(group.Rows) > 0 {
			if err := d.table(recordTable(res.Schema, group.Rows, fields, explicit)); err != nil {
				return err
			}
		}
	}
	return nil
}

func recordTable(s collection.Schema, rows []collection.Row, fields []int, explicit bool) text.Table {
	var t text.Table
	// A record whose title is its ID, such as a line of a log, needs no second column.
	titled := slices.ContainsFunc(rows, func(r collection.Row) bool { return r.Title != r.ID })
	if !explicit {
		t.Columns = []text.Column{{Label: "ID"}}
		if titled {
			t.Columns = append(t.Columns, text.Column{Label: "Title"})
		}
	}
	for _, i := range fields {
		f := s.Fields[i]
		col := text.Column{Label: f.Label}
		if f.Kind == collection.KindNumber {
			col.Align = text.Right
		}
		// A cut number, date or category can read as another value, so a narrow
		// terminal shortens the text columns beside them.
		if f.Kind == collection.KindNumber || f.Kind == collection.KindTime || f.Kind == collection.KindCategory {
			for _, row := range rows {
				col.Min = max(col.Min, text.StringWidth(text.Clean(displayCell(row.Cells[i]).Text)))
			}
		}
		t.Columns = append(t.Columns, col)
	}
	for _, row := range rows {
		var line []text.Cell
		if !explicit {
			line = []text.Cell{{Text: row.ID}}
			if titled {
				line = append(line, text.Cell{Text: row.Title})
			}
		}
		for _, i := range fields {
			line = append(line, displayCell(row.Cells[i]))
		}
		t.Rows = append(t.Rows, line)
	}
	return t
}

func displayCell(c collection.Cell) text.Cell {
	if c.Missing {
		return text.Cell{Text: "–", Tone: string(collection.ToneMuted)}
	}
	cell := text.Cell{Text: c.Text}
	if len(c.Values) == 1 {
		cell.Tone = string(c.Values[0].Tone)
	}
	return cell
}

func matrixTable(m *collection.Matrix) text.Table {
	t := text.Table{Columns: []text.Column{{Label: m.RowField.Label}}}
	for _, col := range m.Cols {
		t.Columns = append(t.Columns, text.Column{Label: col.Label, Align: text.Right})
	}
	t.Columns = append(t.Columns, text.Column{Label: "Total", Align: text.Right})
	for i, row := range m.Rows {
		line := []text.Cell{{Text: row.Label, Tone: string(row.Tone)}}
		for _, count := range m.Counts[i] {
			line = append(line, text.Cell{Text: strconv.Itoa(count)})
		}
		t.Rows = append(t.Rows, append(line, text.Cell{Text: strconv.Itoa(m.RowTotals[i])}))
	}
	return t
}

// names reports whether a title has the ID in it as a word of its own. "Bake 10 loaves" does not name 1.
func names(title, id string) bool {
	in := func(s string, last bool) bool {
		r, _ := utf8.DecodeRuneInString(s)
		if last {
			r, _ = utf8.DecodeLastRuneInString(s)
		}
		return s != "" && (unicode.IsLetter(r) || unicode.IsDigit(r))
	}
	for rest, before := title, ""; ; {
		at := strings.Index(rest, id)
		if at < 0 || id == "" {
			return id == ""
		}
		before += rest[:at]
		if rest = rest[at+len(id):]; !in(before, true) && !in(rest, false) {
			return true
		}
		before += id
	}
}

func (d display) detail(res collection.Result, row collection.Row, fields []int) error {
	s := res.Schema
	title := row.Title
	if !names(title, row.ID) {
		title += " (" + row.ID + ")"
	}
	if err := d.heading(title); err != nil {
		return err
	}
	pairs := make([][2]string, 0, len(fields))
	var long []int // what needs lines of its own
	for _, i := range fields {
		if kind := s.Fields[i].Kind; kind == collection.KindPoints || kind == collection.KindCode {
			if !row.Cells[i].Missing {
				long = append(long, i)
			}
			continue
		}
		cell := displayCell(row.Cells[i])
		value := cell.Text
		if sign := text.Sign(cell.Tone); sign != "" && !d.markdown {
			value = sign + " " + value
		}
		if row.Cells[i].Missing {
			value = cmp.Or(s.Fields[i].Empty, "not recorded")
		}
		pairs = append(pairs, [2]string{s.Fields[i].Label, value})
	}
	if s.Sourced {
		pairs = append(pairs, [2]string{"Source", cmp.Or(row.Source.Label, "not recorded")})
	}
	if d.markdown {
		t := text.Table{Columns: []text.Column{{Label: "Field"}, {Label: "Value"}}}
		for _, p := range pairs {
			t.Rows = append(t.Rows, []text.Cell{{Text: p[0]}, {Text: p[1]}})
		}
		if err := d.table(t); err != nil {
			return err
		}
	} else if err := text.RenderFields(d.w, pairs, d.options); err != nil {
		return err
	}

	for _, i := range long {
		if err := d.lines(s.Fields[i], row.Cells[i]); err != nil {
			return err
		}
	}

	if err := d.proof(res); err != nil {
		return err
	}
	links := make(map[string][]collection.Link)
	var relations []string
	for _, link := range row.Links {
		if _, seen := links[link.Relation]; !seen {
			relations = append(relations, link.Relation)
		}
		links[link.Relation] = append(links[link.Relation], link)
	}
	for _, relation := range relations {
		if _, err := fmt.Fprintln(d.w); err != nil {
			return err
		}
		title := "Links"
		if first, rest := utf8.DecodeRuneInString(relation); rest > 0 {
			title = string(unicode.ToUpper(first)) + relation[rest:]
		}
		if err := d.heading(title); err != nil {
			return err
		}
		for _, link := range links[relation] {
			parts := make([]string, 0, 4)
			for _, part := range []string{link.Label, link.RecordID, link.Href, link.Note} {
				if part != "" {
					parts = append(parts, part)
				}
			}
			line := strings.Join(parts, "  ")
			if d.markdown {
				line = "- " + markdownText(line)
			} else {
				line = "  " + text.Clean(line)
			}
			if _, err := fmt.Fprintln(d.w, line); err != nil {
				return err
			}
		}
	}
	return nil
}

// lines writes a points or code field under a heading. Code keeps its own layout and
// is never cut, so that it can be copied.
func (d display) lines(f collection.FieldInfo, c collection.Cell) error {
	if _, err := fmt.Fprintln(d.w); err != nil {
		return err
	}
	if err := d.heading(f.Label); err != nil {
		return err
	}
	var b strings.Builder
	switch {
	case f.Kind == collection.KindCode && d.markdown:
		fence := "```"
		for strings.Contains(c.Text, fence) {
			fence += "`"
		}
		fmt.Fprintf(&b, "%s\n%s\n%s\n", fence, cleanLines(c.Text), fence)
	case f.Kind == collection.KindCode:
		for line := range strings.SplitSeq(cleanLines(c.Text), "\n") {
			b.WriteString(strings.TrimRight("  "+strings.ReplaceAll(line, "\t", "    "), " ") + "\n")
		}
	case d.markdown:
		for _, p := range c.Points {
			b.WriteString("- " + markdownText(p) + "\n")
		}
	default:
		for _, p := range c.Points {
			lines := []string{text.Clean(p)}
			if d.options.Width > 0 {
				lines = text.Wrap(p, d.options.Width-4)
			}
			for i, line := range lines {
				b.WriteString(map[bool]string{true: "  - ", false: "    "}[i == 0] + line + "\n")
			}
		}
	}
	_, err := io.WriteString(d.w, b.String())
	return err
}

// cleanLines is text.Clean for text whose lines and tabs matter.
func cleanLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		parts := strings.Split(line, "\t")
		for j, part := range parts {
			parts[j] = text.Clean(part)
		}
		lines[i] = strings.Join(parts, "\t")
	}
	return strings.Join(lines, "\n")
}

func (d display) heading(label string) error {
	if d.markdown {
		_, err := fmt.Fprintf(d.w, "## %s\n\n", markdownText(label))
		return err
	}
	_, err := fmt.Fprintln(d.w, text.Clean(label))
	return err
}

var markdownEscaper = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", "\\", "\\\\", "|", "\\|",
	"`", "\\`", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "~", "\\~",
)

func markdownText(s string) string { return markdownEscaper.Replace(text.Clean(s)) }

func (d display) table(t text.Table) error {
	if !d.markdown {
		return text.RenderTable(d.w, t, d.options)
	}
	var b strings.Builder
	b.WriteString("|")
	for _, col := range t.Columns {
		fmt.Fprintf(&b, " %s |", markdownText(col.Label))
	}
	b.WriteString("\n|")
	for _, col := range t.Columns {
		if col.Align == text.Right {
			b.WriteString(" ---: |")
		} else {
			b.WriteString(" --- |")
		}
	}
	b.WriteByte('\n')
	for _, row := range t.Rows {
		b.WriteString("|")
		for _, cell := range row {
			fmt.Fprintf(&b, " %s |", markdownText(cell.Text))
		}
		b.WriteByte('\n')
	}
	_, err := io.WriteString(d.w, b.String())
	return err
}
