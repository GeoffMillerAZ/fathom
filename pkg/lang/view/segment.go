package view

import (
	"bytes"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The Kind values of a Region.
const (
	// RegionHeader is what stands before the first symbol of the file.
	RegionHeader = "header"
	// RegionSymbol is the lines of a symbol that holds no other symbol, its doc block included.
	RegionSymbol = "symbol"
	// RegionGap is every other line: between symbols, or a container's own text around its members.
	RegionGap = "gap"
)

// The Status values of a Segmentation.
const (
	SegmentComplete = "complete"
	SegmentPartial  = "partial"
)

// segmentFileName names a region that belongs to no symbol.
const segmentFileName = "<file>"

// Region is one run of whole lines: the bytes Start to End, End excluded. Name is never empty: the symbol, the
// container a gap belongs to, or "<file>". Also lists the other symbols the lines may belong to, which whole
// lines or an unknown span cannot separate.
type Region struct {
	Kind  string   `json:"kind"`
	Name  string   `json:"name"`
	Also  []string `json:"also,omitempty"`
	Start int      `json:"start"`
	End   int      `json:"end"`
}

// Segmentation partitions one file. Regions are in order, touch each other and cover all Size bytes. Status is
// partial when Reasons is not empty, and a symbol may then be missing from the regions. Neither slice is nil.
type Segmentation struct {
	Path    string   `json:"path"`
	Dialect string   `json:"dialect"`
	Status  string   `json:"status"`
	Reasons []string `json:"reasons"`
	Size    int      `json:"size"`
	Regions []Region `json:"regions"`
	// Lexical is ReadLexicalSpans of the same bytes. SegmentFile leaves it nil.
	Lexical *Lexical `json:"lexical,omitempty"`
}

// SegmentAdmits reports whether SegmentFile partitions files of dialect by symbol.
func SegmentAdmits(dialect string) bool {
	switch dialect {
	case "go", "python", "typescript", "markdown":
		return true
	}
	return false
}

type segmentSpan struct {
	name       string
	line       int
	start, end int // lines, inclusive
	container  bool
}

// SegmentFile partitions src, the bytes r was read from, into header, symbol and gap regions built on the
// symbol spans Outline nests. It returns positions and names only. A module symbol is the file itself and makes
// no region. A skipped read and a dialect SegmentAdmits refuses give one gap. A symbol whose span is unknown or
// runs past the file gives a gap with its name, never a symbol region. One that starts on no line of the file
// is named in the reason "span-unplaced:NAME". Provisional.
func SegmentFile(path string, src []byte, r lang.Result) Segmentation {
	return segmentFile(path, src, r, SegmentAdmits(r.Dialect))
}

// segmentFile is SegmentFile with the caller deciding admission, for the
// JavaScript delta residue.
func segmentFile(path string, src []byte, r lang.Result, admitted bool) Segmentation {
	s := Segmentation{Path: path, Dialect: r.Dialect, Status: SegmentComplete, Reasons: []string{}, Size: len(src), Regions: []Region{}}
	partial := func(reason string) {
		s.Status = SegmentPartial
		if !slices.Contains(s.Reasons, reason) {
			s.Reasons = append(s.Reasons, reason)
		}
	}
	// starts[i] is the offset of line i+1.
	var starts []int
	for at := 0; at < len(src); {
		starts = append(starts, at)
		nl := bytes.IndexByte(src[at:], '\n')
		if nl < 0 {
			break
		}
		at += nl + 1
	}
	lines := len(starts)

	syms := slices.Clone(r.Symbols)
	switch {
	case r.Skipped != "":
		partial("skipped")
		syms = nil
	case !admitted:
		partial("unadmitted-dialect")
		syms = nil
	}
	if r.Incomplete {
		partial("incomplete")
	}
	if r.SyntaxErrorCount > 0 {
		partial("syntax-errors")
	}
	slices.SortFunc(syms, order)
	var spans, unknown []segmentSpan
	for _, sym := range syms {
		if sym.Kind == "PythonModule" || sym.Kind == "JSModule" {
			continue
		}
		p := segmentSpan{name: sym.Name, line: sym.Line, start: sym.Line, end: sym.EndLine}
		if p.name == "" || nameHasComment(r.Dialect, sym.Kind, p.name) {
			p.name = "<withheld>"
		}
		if sym.DocLine > 0 && sym.DocLine < p.start {
			p.start = sym.DocLine
		}
		if p.end == lines+1 && known(sym) {
			p.end = lines // a span that ends on the empty line after the last newline
		}
		if !known(sym) || p.end > lines || p.line > p.end {
			partial("span-unknown")
			if p.line < 1 || p.line > lines {
				partial("span-unplaced:" + p.name) // no line to put it on
			} else {
				unknown = append(unknown, p)
			}
			continue
		}
		spans = append(spans, p)
	}

	cover := make([][]int, lines)
	for i, p := range spans {
		for l := p.start; l <= p.end; l++ {
			cover[l-1] = append(cover[l-1], i)
		}
	}
	holds := func(a, b segmentSpan) bool {
		return a.start <= b.start && b.end <= a.end && (a.start != b.start || a.end != b.end)
	}
	first := lines + 1
	for i, p := range spans {
		first = min(first, p.start)
		spans[i].container = slices.ContainsFunc(spans, func(o segmentSpan) bool { return holds(p, o) })
	}
	for _, p := range unknown {
		first = min(first, p.line)
	}

	// owner is what a line belongs to. Lines with an equal owner make one region.
	type owner struct {
		kind  string
		ids   []int
		names []string
	}
	owners := make([]owner, lines)
	for l := range owners {
		var inner, leaves []int
		for _, i := range cover[l] {
			if !slices.ContainsFunc(cover[l], func(j int) bool { return holds(spans[i], spans[j]) }) {
				inner = append(inner, i)
				if !spans[i].container {
					leaves = append(leaves, i)
				}
			}
		}
		o := owner{kind: RegionSymbol, ids: leaves}
		switch {
		case len(inner) == 0:
			o = owner{kind: RegionGap, names: []string{segmentFileName}}
			if first <= lines && l+1 < first {
				o.kind = RegionHeader
			}
		case len(leaves) == 0:
			o = owner{kind: RegionGap, ids: inner[:1]}
		}
		for _, i := range o.ids {
			o.names = append(o.names, spans[i].name)
		}
		owners[l] = o
	}
	same := func(a, b owner) bool { return a.kind == b.kind && slices.Equal(a.ids, b.ids) }
	// From a symbol of unknown span to the end of its region, the lines may be its own: they are a gap named for
	// it, followed by the other unknown symbols of that line and the symbol or container the region had.
	for n := 0; n < len(unknown); {
		line := unknown[n].line
		was := owners[line-1]
		o := owner{kind: RegionGap, ids: []int{-1 - n}}
		for ; n < len(unknown) && unknown[n].line == line; n++ {
			o.names = append(o.names, unknown[n].name)
		}
		if len(was.ids) > 0 {
			o.names = append(o.names, was.names...)
		}
		for l := line - 1; l < lines && same(owners[l], was); l++ {
			owners[l] = o
		}
	}

	for l, o := range owners {
		end := len(src)
		if l+1 < lines {
			end = starts[l+1]
		}
		if l > 0 && same(owners[l-1], o) {
			s.Regions[len(s.Regions)-1].End = end
			continue
		}
		s.Regions = append(s.Regions, Region{Kind: o.kind, Name: o.names[0], Also: o.names[1:], Start: starts[l], End: end})
	}
	return s
}
