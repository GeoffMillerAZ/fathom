package view_test

import (
	"math"
	"math/rand"
	"reflect"
	"sort"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// LX-6 window: the reference below follows the design as plain loops over every symbol. It shares no code with
// the implementation.

func refListing(syms []lang.Symbol) []lang.Symbol {
	out := append([]lang.Symbol(nil), syms...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.EndLine != b.EndLine {
			return a.EndLine > b.EndLine
		}
		return a.Key < b.Key
	})
	return out
}

func refWindow(r lang.Result, line, size int) view.WindowPlan {
	if line < 1 || size < 1 {
		return view.WindowPlan{Line: line, Size: size, Status: view.StatusUnknown, Breadcrumb: []lang.Symbol{}}
	}
	p := view.WindowPlan{Line: line, Size: size, Breadcrumb: []lang.Symbol{}}
	_, p.Status = refEnclosing(r, line)
	var syms []lang.Symbol
	if r.Skipped == "" {
		syms = refListing(r.Symbols)
	}
	bestLen := 0
	var best *lang.Symbol
	for i := range syms {
		s := syms[i]
		if !refKnown(s) {
			continue
		}
		if s.Line <= line && line <= s.EndLine {
			p.Breadcrumb = append(p.Breadcrumb, s)
		}
		start := s.Line
		if s.DocLine > 0 && s.DocLine < start {
			start = s.DocLine
		}
		if start <= line && line <= s.EndLine && s.EndLine-start+1 <= size && s.EndLine-start+1 > bestLen {
			bestLen = s.EndLine - start + 1
			best = &syms[i]
			p.Start, p.End = start, s.EndLine
		}
	}
	if best != nil {
		p.Snap = "symbol"
		p.Snapped = best
		return p
	}
	p.Snap = "centered"
	p.Start = max(1, line-(size-1)/2)
	p.End = p.Start + size - 1
	return p
}

// genWindowResult builds nested, overlapping, equal-span and unknown-span symbols, some with doc spans.
func genWindowResult(rng *rand.Rand) lang.Result {
	r := genResult(rng)
	for i := range r.Symbols {
		s := &r.Symbols[i]
		if rng.Intn(3) == 0 && s.Line > 1 {
			s.DocEndLine = s.Line - 1
			s.DocLine = max(1, s.DocEndLine-rng.Intn(4))
		}
	}
	return r
}

func TestWindowProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(20261202))
	for i := 0; i < 300; i++ {
		r := genWindowResult(rng)
		ix := view.NewIndex(r)
		top := 3
		for _, s := range r.Symbols {
			top = max(top, s.Line+2, s.EndLine+2)
		}
		for line := 1; line <= top+20; line++ {
			for _, size := range []int{1, 2, 3, 5, 8, 13, 21, 40, 120, 1 + rng.Intn(120)} {
				got := view.Window(ix, line, size)
				want := refWindow(r, line, size)
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("gen#%d Window(%d,%d) = %+v, reference %+v", i, line, size, got, want)
				}
				if got.Start < 1 || got.Start > line || got.End < line || got.End-got.Start+1 > size {
					t.Fatalf("gen#%d Window(%d,%d) breaks the bounds: %+v", i, line, size, got)
				}
				if got.Breadcrumb == nil {
					t.Fatalf("gen#%d Window(%d,%d): breadcrumb is nil", i, line, size)
				}
				if (got.Snap == "symbol") != (got.Snapped != nil) {
					t.Fatalf("gen#%d Window(%d,%d): snap %q with snapped %v", i, line, size, got.Snap, got.Snapped)
				}
			}
		}
		// Input order must not matter.
		rng.Shuffle(len(r.Symbols), func(a, b int) { r.Symbols[a], r.Symbols[b] = r.Symbols[b], r.Symbols[a] })
		ix2 := view.NewIndex(r)
		for _, line := range []int{1, 4, 9, top} {
			if a, b := view.Window(ix, line, 17), view.Window(ix2, line, 17); !reflect.DeepEqual(a, b) {
				t.Fatalf("gen#%d: input order changed the plan at %d: %+v vs %+v", i, line, a, b)
			}
		}
	}
}

func symOf(key string, line, end, docLine, docEnd int) lang.Symbol {
	return lang.Symbol{Key: key, Name: key, Line: line, EndLine: end, DocLine: docLine, DocEndLine: docEnd}
}

// A line inside a doc block snaps to its symbol, and the snapped extent starts at the doc block.
func TestWindowDocBlockLine(t *testing.T) {
	ix := view.NewIndex(lang.Result{Symbols: []lang.Symbol{
		symOf("pkg.A", 10, 12, 0, 0),
		symOf("pkg.B", 20, 30, 15, 18),
	}})
	p := view.Window(ix, 16, 40)
	if p.Snap != "symbol" || p.Snapped == nil || p.Snapped.Key != "pkg.B" || p.Start != 15 || p.End != 30 {
		t.Fatalf("doc block line: %+v", p)
	}
	// The line is in the doc block, outside B's own span, so the breadcrumb is empty and the status none.
	if len(p.Breadcrumb) != 0 || p.Status != view.StatusNone {
		t.Errorf("breadcrumb %v status %q, want empty and none", p.Breadcrumb, p.Status)
	}
	// With a size that cannot hold doc plus body the window is centered.
	if c := view.Window(ix, 16, 5); c.Snap != "centered" || c.Start != 14 || c.End != 18 || c.Snapped != nil {
		t.Errorf("small size: %+v", c)
	}
	// The extent includes the doc block: a size of 11 holds B's body but not its extent, so the window centers.
	if c := view.Window(ix, 25, 11); c.Snap != "centered" || c.Start != 20 || c.End != 30 {
		t.Errorf("body only: %+v", c)
	}
}

func TestWindowLargestFitGrowsOutward(t *testing.T) {
	ix := view.NewIndex(lang.Result{Symbols: []lang.Symbol{
		symOf("T", 1, 40, 0, 0),
		symOf("T.f", 5, 5, 0, 0),
		symOf("T.m", 10, 20, 0, 0),
	}})
	for _, c := range []struct{ size, start, end int }{{1, 5, 5}, {10, 5, 5}, {11, 5, 5}, {39, 5, 5}, {40, 1, 40}, {100, 1, 40}} {
		p := view.Window(ix, 5, c.size)
		if p.Snap != "symbol" || p.Start != c.start || p.End != c.end {
			t.Errorf("size %d: %+v, want %d-%d", c.size, p, c.start, c.end)
		}
	}
	p := view.Window(ix, 12, 11)
	if p.Snapped == nil || p.Snapped.Key != "T.m" || len(p.Breadcrumb) != 2 || p.Breadcrumb[0].Key != "T" || p.Breadcrumb[1].Key != "T.m" || p.Status != view.StatusFound {
		t.Errorf("breadcrumb outermost first: %+v", p)
	}
}

func TestWindowCentersWhenNothingFits(t *testing.T) {
	ix := view.NewIndex(lang.Result{Symbols: []lang.Symbol{symOf("Big", 1, 500, 0, 0)}})
	p := view.Window(ix, 250, 11)
	if p.Snap != "centered" || p.Snapped != nil || p.Start != 245 || p.End != 255 {
		t.Errorf("nothing fits: %+v", p)
	}
	if len(p.Breadcrumb) != 1 || p.Breadcrumb[0].Key != "Big" || p.Status != view.StatusFound {
		t.Errorf("a centered plan still carries the breadcrumb and status: %+v", p)
	}
	// Near the top the start is 1 and the size is kept.
	if p := view.Window(ix, 2, 11); p.Start != 1 || p.End != 11 || p.Snap != "centered" {
		t.Errorf("near line 1: %+v", p)
	}
	// An even size puts the extra line after.
	if p := view.Window(ix, 100, 10); p.Start != 96 || p.End != 105 {
		t.Errorf("even size: %+v", p)
	}
	// No symbols at all, and a skipped read.
	if p := view.Window(view.NewIndex(lang.Result{}), 7, 3); p.Snap != "centered" || p.Start != 6 || p.End != 8 || p.Status != view.StatusNone {
		t.Errorf("no symbols: %+v", p)
	}
	if p := view.Window(view.NewIndex(lang.Result{Skipped: lang.SkipBinary}), 7, 3); p.Snap != "centered" || p.Status != view.StatusUnknown || p.Breadcrumb == nil || len(p.Breadcrumb) != 0 {
		t.Errorf("skipped: %+v", p)
	}
}

func TestWindowUnknownSpansAndIncompleteReads(t *testing.T) {
	r := lang.Result{Incomplete: true, Symbols: []lang.Symbol{symOf("A", 1, 10, 0, 0), symOf("U", 3, 0, 0, 0)}}
	p := view.Window(view.NewIndex(r), 5, 20)
	if p.Status != view.StatusUnknown || p.Snap != "symbol" || p.Start != 1 || p.End != 10 {
		t.Errorf("incomplete read: %+v", p)
	}
	for _, s := range p.Breadcrumb {
		if s.Key == "U" {
			t.Error("a symbol with an unknown span is not in the breadcrumb")
		}
	}
}

func TestWindowInvalidInput(t *testing.T) {
	ix := view.NewIndex(lang.Result{Symbols: []lang.Symbol{symOf("A", 1, 10, 0, 0)}})
	cases := []struct {
		name       string
		ix         *view.Index
		line, size int
	}{
		{"nil index", nil, 3, 5},
		{"line 0", ix, 0, 5},
		{"line negative", ix, -4, 5},
		{"size 0", ix, 3, 0},
		{"size negative", ix, 3, -1},
	}
	for _, c := range cases {
		p := view.Window(c.ix, c.line, c.size)
		if p.Snap != "" || p.Start != 0 || p.End != 0 || p.Snapped != nil || p.Status != view.StatusUnknown || p.Breadcrumb == nil || len(p.Breadcrumb) != 0 {
			t.Errorf("%s: %+v", c.name, p)
		}
		if _, ok := p.Clamp(100); ok {
			t.Errorf("%s: Clamp accepted a plan with no window", c.name)
		}
	}
	// The zero Index answers like any other index with no symbols.
	if p := view.Window(&view.Index{}, 3, 5); p.Snap != "centered" || p.Status != view.StatusUnknown {
		t.Errorf("zero index: %+v", p)
	}
}

func TestWindowClampProperties(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 200; i++ {
		r := genWindowResult(rng)
		ix := view.NewIndex(r)
		for n := 0; n < 30; n++ {
			line := 1 + rng.Intn(45)
			size := 1 + rng.Intn(30)
			lines := rng.Intn(50)
			p := view.Window(ix, line, size)
			c, ok := p.Clamp(lines)
			if ok != (line <= lines) {
				t.Fatalf("Clamp(%d) of line %d: ok %v", lines, line, ok)
			}
			if !ok {
				if !reflect.DeepEqual(c, p) {
					t.Fatalf("a refused clamp changed the plan: %+v vs %+v", c, p)
				}
				continue
			}
			if c.Start < 1 || c.Start > line || line > c.End || c.End > lines || c.End-c.Start+1 > size {
				t.Fatalf("Clamp(%d) of %+v breaks the bounds: %+v", lines, p, c)
			}
			if p.End <= lines && !reflect.DeepEqual(c, p) {
				t.Fatalf("a plan inside the file changed: %+v vs %+v", c, p)
			}
			if p.Snap == "centered" && p.End > lines && c.End != lines {
				t.Fatalf("a cut centered plan keeps the size: %+v from %+v at %d lines", c, p, lines)
			}
			if p.Snap == "centered" && p.End > lines && c.End-c.Start+1 != min(size, lines) {
				t.Fatalf("a cut centered plan fills the file end: %+v from %+v at %d lines", c, p, lines)
			}
			if p.Snap == "symbol" && c.Start != p.Start {
				t.Fatalf("a snapped plan keeps its start: %+v vs %+v", c, p)
			}
		}
	}
}

func FuzzWindow(f *testing.F) {
	f.Add(int64(1), 5, 10)
	f.Add(int64(2), 1, 1)
	f.Add(int64(3), 30, 120)
	f.Add(int64(4), 0, 5)
	f.Add(int64(5), 7, -2)
	f.Fuzz(func(t *testing.T, seed int64, line, size int) {
		r := genWindowResult(rand.New(rand.NewSource(seed)))
		ix := view.NewIndex(r)
		p := view.Window(ix, line, size)
		if line < 1 || size < 1 {
			if p.Snap != "" || p.Start != 0 || p.End != 0 {
				t.Fatalf("invalid input gave a window: %+v", p)
			}
			return
		}
		if p.Start < 1 || p.Start > line || p.End < line || p.End-p.Start+1 > size {
			t.Fatalf("Window(%d,%d) breaks the bounds: %+v", line, size, p)
		}
		if size > 1<<20 || line > 1<<20 {
			return // the reference below counts lines
		}
		if want := refWindow(r, line, size); !reflect.DeepEqual(p, want) {
			t.Fatalf("Window(%d,%d) = %+v, reference %+v", line, size, p, want)
		}
		if c, ok := p.Clamp(line + 3); !ok || c.End > line+3 || c.Start > line {
			t.Fatalf("Clamp: %+v %v", c, ok)
		}
	})
}

// A centered window near math.MaxInt must keep Start <= Line <= End: End = Start+size-1 may not wrap.
func TestWindowNearMaxIntKeepsBounds(t *testing.T) {
	ix := view.NewIndex(lang.Result{})
	for _, tc := range []struct{ line, size int }{{math.MaxInt, 100}, {math.MaxInt - 3, 100}, {math.MaxInt, math.MaxInt}, {1, math.MaxInt}} {
		p := view.Window(ix, tc.line, tc.size)
		if p.Start < 1 || p.Start > tc.line || p.End < tc.line || p.End-p.Start+1 > tc.size || p.End < p.Start {
			t.Errorf("Window(%d,%d) breaks the bounds: %+v", tc.line, tc.size, p)
		}
	}
}
