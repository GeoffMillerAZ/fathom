package view

import (
	"math"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The Snap values of a WindowPlan.
const (
	// SnapSymbol: the window is the extent of one symbol, its doc block included.
	SnapSymbol = "symbol"
	// SnapCentered: no symbol extent that holds the line fits the size, so the window is centered on the line.
	SnapCentered = "centered"
)

// WindowPlan is the line range to show around one line: positions only, never text. A plan with no window
// (invalid input) has Snap "" and Start and End 0.
type WindowPlan struct {
	// Line and Size are the request.
	Line int `json:"line"`
	Size int `json:"size"`
	// Start and End are the first and last line of the window, inclusive, with 1 <= Start <= Line <= End and
	// End-Start+1 <= Size. The library does not know the length of the file, so End may lie past it; Clamp
	// fits the plan to a file.
	Start int `json:"start"`
	End   int `json:"end"`
	// Snap is "symbol" or "centered", and "" when there is no plan.
	Snap string `json:"snap"`
	// Snapped is the symbol whose extent the window is. It is nil unless Snap is "symbol".
	Snapped *lang.Symbol `json:"snapped"`
	// Status is the status of Enclosing(Line). A plan is always valid, whatever the status.
	Status Status `json:"status"`
	// Breadcrumb is every symbol with a known span that holds Line, outermost first, in listing order. It is
	// never nil.
	Breadcrumb []lang.Symbol `json:"breadcrumb"`
}

// Window plans the lines to show around line, at most size of them.
//
// The extent of a symbol with a known span is its lines Line to EndLine, widened to start at DocLine when the
// symbol has a doc span above it. Among the symbols whose extent holds line and is at most size lines long,
// the plan takes the largest extent (the first in listing order on a tie): it grows outward through the
// enclosing boundaries while the budget lasts. When no extent fits, or none holds the line, the window is
// size lines centered on line (the extra line of an even size comes last), starting no earlier than line 1.
//
// A nil Index, line below 1 and size below 1 give the plan with no window: Snap "", Start and End 0, status
// unknown and an empty breadcrumb. An incomplete or skipped read, or a symbol with an unknown span, still
// gives a valid plan, and the status says it is unknown.
func Window(ix *Index, line, size int) WindowPlan {
	p := WindowPlan{Line: line, Size: size, Status: StatusUnknown, Breadcrumb: []lang.Symbol{}}
	if ix == nil || line < 1 || size < 1 {
		return p
	}
	_, p.Status = ix.Enclosing(line)
	// A window is positions only: every symbol in it is listed with an empty signature, because a signature can
	// carry a comment the reader cannot separate.
	bestLen := 0
	best := -1
	for i, s := range ix.syms {
		if !known(s) {
			continue
		}
		if covers(s, line, line) {
			p.Breadcrumb = append(p.Breadcrumb, positionsOnly(ix.dialect, s))
		}
		start := s.Line
		if s.DocLine > 0 && s.DocLine < start {
			start = s.DocLine
		}
		if start > line || line > s.EndLine {
			continue
		}
		if n := s.EndLine - start + 1; n <= size && n > bestLen {
			bestLen, best = n, i
			p.Start, p.End = start, s.EndLine
		}
	}
	if best >= 0 {
		snapped := positionsOnly(ix.dialect, ix.syms[best])
		p.Snap, p.Snapped = SnapSymbol, &snapped
		return p
	}
	p.Snap = SnapCentered
	// The cap keeps End = Start+size-1 from overflowing for a line near math.MaxInt.
	p.Start = max(1, min(line-(size-1)/2, math.MaxInt-size+1))
	p.End = p.Start + size - 1
	return p
}

// Clamp fits the plan to a file of lines lines. It returns false, and the plan unchanged, when the plan has no
// window or Line is past the end of the file. Otherwise End is at most lines. A centered plan whose End was cut
// moves Start up so the window keeps its size where the file allows; a symbol plan keeps its Start.
func (p WindowPlan) Clamp(lines int) (WindowPlan, bool) {
	if p.Snap == "" || p.Line > lines {
		return p, false
	}
	if p.End <= lines {
		return p, true
	}
	p.End = lines
	if p.Snap == SnapCentered {
		p.Start = max(1, lines-p.Size+1)
	}
	return p, true
}

// positionsOnly returns s as a window prints it: an empty Signature, and, for a name that carries source text the
// reader cannot separate from it (a Markdown heading with an inline HTML comment), an empty Name and a Key that is
// the Package alone. Kind, Line and EndLine stay, so the plan still says where the symbol is.
func positionsOnly(dialect string, s lang.Symbol) lang.Symbol {
	s.Signature = ""
	s.BodyFingerprint = ""
	s.SignatureFingerprint = ""
	s.ContextFingerprint = ""
	s.ByteFingerprint = ""
	s.Node = nil
	s.FingerprintWithheld = ""
	if nameHasComment(dialect, s.Kind, s.Name) {
		s.Name, s.Key = "", s.Package
	}
	return s
}
