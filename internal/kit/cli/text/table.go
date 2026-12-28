// Copied from app-kit. Return a fix with: slipstock back app-kit

package text

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
)

type Align uint8

const (
	Left Align = iota
	Right
)

type Column struct {
	Label string
	Align Align
	Min   int
	Below string // a second line of the head, such as the numbers of a scale
}

type Cell struct {
	Text string
	Tone string
	// Heading makes a row of one cell a title that spans the table.
	Heading bool
	// Picture is drawn in place of the text where the table has room for its columns. A picture is
	// never cut, and all of a column are equally wide.
	Picture []Run
}

// Run is a part of a picture in one color.
type Run struct{ Text, Tone string }

func pictureWidth(runs []Run) (wide int) {
	for _, r := range runs {
		wide += visibleWidth(r.Text)
	}
	return wide
}

type Table struct {
	Columns []Column
	Rows    [][]Cell
}

// RenderTable writes a clean, aligned table. Oversized tables fall back to
// labeled fields when the minimum column widths cannot fit.
func RenderTable(w io.Writer, t Table, o Options) error {
	if len(t.Columns) == 0 {
		return nil
	}
	head := make([]Cell, len(t.Columns))
	widths := make([]int, len(t.Columns))
	minimums := make([]int, len(t.Columns))
	for i, col := range t.Columns {
		head[i] = Cell{Text: Clean(col.Label), Tone: "muted"}
		widths[i] = visibleWidth(head[i].Text)
		minimums[i] = max(1, col.Min)
	}
	rows := make([][]Cell, len(t.Rows))
	for i, row := range t.Rows {
		if heading(row) {
			rows[i] = []Cell{{Text: Clean(row[0].Text), Tone: row[0].Tone, Heading: true}}
			continue
		}
		rows[i] = make([]Cell, len(t.Columns))
		for j, cell := range row[:min(len(row), len(t.Columns))] {
			cell.Text = Clean(cell.Text)
			rows[i][j] = cell
			if cell.Picture == nil {
				widths[j] = max(widths[j], visibleWidth(cell.Text))
				continue
			}
			minimums[j] = max(minimums[j], pictureWidth(cell.Picture))
		}
	}
	minimums[0] = max(minimums[0], widths[0])
	total := 2 * (len(widths) - 1)
	floor := total
	for i, minimum := range minimums {
		widths[i] = max(widths[i], minimum)
		total += widths[i]
		floor += minimum
	}

	var out strings.Builder
	if o.Width > 0 && floor > o.Width {
		if len(rows) == 0 {
			wrappedLine(&out, Clean(t.Columns[0].Label), "", o)
		}
		for i, row := range rows {
			if i > 0 {
				out.WriteByte('\n')
			}
			if heading(row) {
				headingLine(&out, row[0], o)
				continue
			}
			for j, cell := range row {
				line := strings.TrimRight(head[j].Text+": "+cell.Text, " ")
				wrappedLine(&out, line, cell.Tone, o)
			}
		}
	} else {
		if o.Width > 0 && total > o.Width {
			shrink(widths, minimums, total-o.Width)
		}
		tableLine(&out, t.Columns, head, widths, o)
		if slices.ContainsFunc(t.Columns, func(c Column) bool { return c.Below != "" }) {
			below := make([]Cell, len(t.Columns))
			for i, c := range t.Columns {
				below[i] = Cell{Text: Clean(c.Below), Tone: "muted"}
			}
			tableLine(&out, t.Columns, below, widths, o)
		}
		for _, row := range rows {
			if heading(row) {
				out.WriteByte('\n')
				headingLine(&out, row[0], o)
				continue
			}
			tableLine(&out, t.Columns, row, widths, o)
		}
	}
	_, err := io.WriteString(w, out.String())
	return err
}

func heading(row []Cell) bool { return len(row) == 1 && row[0].Heading }

func headingLine(out *strings.Builder, c Cell, o Options) {
	line := c.Text
	if o.Width > 0 {
		line = shorten(line, o.Width)
	}
	if o.Width > 0 && o.Color {
		out.WriteString("\x1b[1m")
		defer out.WriteString("\x1b[22m\n")
	} else {
		defer out.WriteByte('\n')
	}
	styled(out, line, c.Tone, o)
}

// Paint colors a value that the caller has already cleaned and measured.
func Paint(value, tone string, o Options) string {
	var out strings.Builder
	styled(&out, value, tone, o)
	return out.String()
}

// Fit pads or shortens a value to exactly width columns.
func Fit(value string, width int) string {
	value = shorten(Clean(value), width)
	return value + strings.Repeat(" ", max(0, width-visibleWidth(value)))
}

// Level widths above the cutoff in one step, then remove any remaining
// cells from the tied widest columns in column order.
func shrink(widths, minimums []int, excess int) {
	freedAt := func(cutoff int) int {
		freed := 0
		for i, width := range widths {
			freed += max(0, width-max(cutoff, minimums[i]))
		}
		return freed
	}
	highest := 0
	for _, width := range widths {
		highest = max(highest, width)
	}
	cutoff := sort.Search(highest, func(width int) bool { return freedAt(width) <= excess })
	excess -= freedAt(cutoff)
	for i, width := range widths {
		widths[i] = min(width, max(cutoff, minimums[i]))
		if excess > 0 && widths[i] == cutoff && minimums[i] < cutoff {
			widths[i]--
			excess--
		}
	}
}

func tableLine(out *strings.Builder, columns []Column, cells []Cell, widths []int, o Options) {
	for i, cell := range cells {
		if i > 0 {
			out.WriteString("  ")
		}
		value := shorten(cell.Text, widths[i])
		pad := strings.Repeat(" ", widths[i]-visibleWidth(value))
		if columns[i].Align == Right {
			out.WriteString(pad)
		}
		if cell.Picture != nil {
			pad = strings.Repeat(" ", max(0, widths[i]-pictureWidth(cell.Picture)))
			for _, r := range cell.Picture {
				styled(out, r.Text, r.Tone, o)
			}
		} else {
			styled(out, value, cell.Tone, o)
		}
		if columns[i].Align != Right && i != len(cells)-1 {
			out.WriteString(pad)
		}
	}
	out.WriteByte('\n')
}

// RenderFields aligns labels on the left. On narrow terminals it prints
// labeled lines with explicit breaks so long values remain visible.
func RenderFields(w io.Writer, pairs [][2]string, o Options) error {
	clean := make([][2]string, len(pairs))
	width := 0
	for i, pair := range pairs {
		clean[i] = [2]string{Clean(pair[0]), Clean(pair[1])}
		width = max(width, visibleWidth(clean[i][0]))
	}
	var out strings.Builder
	for _, pair := range clean {
		line := pair[0] + strings.Repeat(" ", width-visibleWidth(pair[0])+2) + pair[1]
		if o.Width > 0 && visibleWidth(line) > o.Width {
			line = pair[0] + ": " + pair[1]
		}
		wrappedLine(&out, strings.TrimRight(line, " "), "", o)
	}
	_, err := io.WriteString(w, out.String())
	return err
}

// wrappedLine breaks between words, and inside one only when it is wider than a line.
func wrappedLine(out *strings.Builder, line, tone string, o Options) {
	for o.Width > 0 {
		n := fittingPrefix(line, o.Width)
		if n == len(line) {
			break
		}
		if space := strings.LastIndexByte(line[:min(n+1, len(line))], ' '); space > 0 {
			styled(out, line[:space], tone, o)
			out.WriteByte('\n')
			line = strings.TrimLeft(line[space:], " ")
			continue
		}
		if n == 0 {
			n, _ = cluster(line)
			styled(out, "…", tone, o)
		} else {
			styled(out, line[:n], tone, o)
		}
		out.WriteByte('\n')
		line = line[n:]
	}
	styled(out, line, tone, o)
	out.WriteByte('\n')
}

// These foregrounds mirror the semantic roles in theme/palette_gen.go.
// Keeping the small subset here lets this package be copied on its own.
var tones = map[string][2]uint32{
	"accent":   {0x1e59cd, 0x6095fa},
	"positive": {0x007a44, 0x51b67a},
	"caution":  {0xcb9317, 0xddb049},
	"danger":   {0xc92f33, 0xef6661},
	"info":     {0x0086b1, 0x50b1dc},
	"muted":    {0x4f5661, 0x999fa8},
}

func styled(out *strings.Builder, value, tone string, o Options) {
	if tone == "unknown" { // it has a sign of its own, and the color of a warning
		tone = "caution"
	}
	if colors, ok := tones[tone]; ok && value != "" && o.Width > 0 && o.Color {
		rgb := colors[0]
		if o.Dark {
			rgb = colors[1]
		}
		fmt.Fprintf(out, "\x1b[38;2;%d;%d;%dm%s\x1b[39m", rgb>>16, rgb>>8&255, rgb&255, value)
		return
	}
	out.WriteString(value)
}
