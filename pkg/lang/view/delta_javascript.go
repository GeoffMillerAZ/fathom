package view

import (
	"bytes"
	"cmp"
	"slices"
	"strings"

	pathpkg "path"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// DeltaCarry is a symbol span whose bytes are the same on both sides.
type DeltaCarry struct {
	BeforeStart int `json:"before_start"`
	BeforeEnd   int `json:"before_end"`
	AfterStart  int `json:"after_start"`
	AfterEnd    int `json:"after_end"`
}

// DeltaResidue is a byte span of one side that no entry and no carried span
// accounts for, named by the segment region it falls in.
type DeltaResidue struct {
	Side  string `json:"side"`
	Kind  string `json:"kind"`
	Name  string `json:"name"`
	Start int    `json:"start"`
	End   int    `json:"end"`
}

func javaScriptDeltaDocument(path, before, after string) bool {
	switch {
	case before == "javascript":
		return after == "javascript" || after == ""
	case after == "javascript":
		return before == ""
	default:
		return before == "" && after == "" && javaScriptDeltaPath(path)
	}
}

func javaScriptDeltaPath(path string) bool {
	switch strings.ToLower(pathpkg.Ext(path)) {
	case ".js", ".cjs", ".mjs", ".jsx":
		return true
	}
	return false
}

// compareJavaScript compares unique symbols. A side with a syntax error is not
// compared, since a symbol the parser lost would read as removed. The module
// symbol is the file itself and is left to the residue.
func (doc *DeltaDoc) compareJavaScript(before, after lang.Result, src Sources) {
	module := func(s lang.Symbol) bool { return s.Kind == "JSModule" }
	before.Symbols = slices.DeleteFunc(slices.Clone(before.Symbols), module)
	after.Symbols = slices.DeleteFunc(slices.Clone(after.Symbols), module)
	switch {
	case UnfitSyntax(before) || UnfitSyntax(after):
		doc.residual("symbol", "syntax-errors", len(before.Symbols), len(after.Symbols))
	case deltaOwnersDiffer(before, after):
		doc.residual("symbol", "unknown-identity", len(before.Symbols), len(after.Symbols))
	default:
		doc.compare(deltaRead(before, src.Before), deltaRead(after, src.After), src)
	}
}

// deltaReadJavaScriptOccurrence admits an exact node with all three LX-54f
// fingerprints. JSX and every other withheld shape stays without evidence.
func deltaReadJavaScriptOccurrence(s lang.Symbol) deltaObservation {
	// The exact-node shape is Python's.
	return deltaReadPythonOccurrence(s)
}

// disjointCarries drops each carry that overlaps an entry on either side, then
// each one inside a wider carry, so no byte is both copied and reported. The
// bytes of a dropped carry are residue or lie in the wider one.
func disjointCarries(carries []DeltaCarry, entries [2][]deltaSpan) []DeltaCarry {
	overlaps := func(spans []deltaSpan, start, end int) bool {
		return slices.ContainsFunc(spans, func(s deltaSpan) bool { return s.start < end && start < s.end })
	}
	// Widest first among equal starts, so an outer carry is kept before an inner.
	slices.SortFunc(carries, func(a, b DeltaCarry) int {
		return cmp.Or(cmp.Compare(a.AfterStart, b.AfterStart), cmp.Compare(b.AfterEnd, a.AfterEnd), cmp.Compare(a.BeforeStart, b.BeforeStart))
	})
	var kept []DeltaCarry
	var held [2][]deltaSpan
	for _, c := range carries {
		if overlaps(entries[0], c.BeforeStart, c.BeforeEnd) || overlaps(entries[1], c.AfterStart, c.AfterEnd) ||
			overlaps(held[0], c.BeforeStart, c.BeforeEnd) || overlaps(held[1], c.AfterStart, c.AfterEnd) {
			continue
		}
		kept = append(kept, c)
		held[0] = append(held[0], deltaSpan{c.BeforeStart, c.BeforeEnd})
		held[1] = append(held[1], deltaSpan{c.AfterStart, c.AfterEnd})
	}
	return kept
}

// carry records an unchanged pair when its bytes are also unchanged.
func (doc *DeltaDoc) carry(before, after deltaSpan, src Sources) {
	if before.end <= len(src.Before) && after.end <= len(src.After) &&
		bytes.Equal(src.Before[before.start:before.end], src.After[after.start:after.end]) {
		doc.Carried = append(doc.Carried, DeltaCarry{before.start, before.end, after.start, after.end})
	}
}

// residue names every byte of each side that the entries and carried spans
// leave over. It reads the segment regions of the side.
func (doc *DeltaDoc) residue(before, after lang.Result, src Sources) {
	var held [2][]deltaSpan
	for _, e := range doc.Entries {
		for i, s := range [2]*lang.Symbol{e.Before, e.After} {
			if s != nil && s.Node != nil {
				held[i] = append(held[i], deltaSpan{s.Node.StartByte, s.Node.EndByte})
			}
		}
	}
	doc.Carried = disjointCarries(doc.Carried, held)
	for _, c := range doc.Carried {
		held[0] = append(held[0], deltaSpan{c.BeforeStart, c.BeforeEnd})
		held[1] = append(held[1], deltaSpan{c.AfterStart, c.AfterEnd})
	}
	for i, side := range [2]struct {
		name   string
		result lang.Result
		src    []byte
	}{{"before", before, src.Before}, {"after", after, src.After}} {
		slices.SortFunc(held[i], func(a, b deltaSpan) int { return cmp.Compare(a.start, b.start) })
		for _, r := range segmentFile(doc.Path, side.src, side.result, side.result.Dialect == "javascript").Regions {
			at := r.Start
			add := func(end int) {
				if end > at {
					doc.Residue = append(doc.Residue, DeltaResidue{side.name, r.Kind, r.Name, at, end})
				}
			}
			for _, h := range held[i] {
				if h.end > at && h.start < r.End {
					add(h.start)
					at = h.end
				}
			}
			add(r.End)
		}
	}
}

// JavaScriptTreeDelta runs Delta on each differing .js, .cjs, .mjs and .jsx path of
// tree, sorted as the entries are. A side the tree lacks is empty. A side that
// was not read is incomplete, never empty. A moved file has equal bytes and is
// left to the tree's moves. It returns nil when no such path differs.
func JavaScriptTreeDelta(tree DeltaResult, oldFiles, newFiles []FileResult) []DeltaDoc {
	var read [2]map[string]FileResult
	for i, files := range [2][]FileResult{oldFiles, newFiles} {
		read[i] = map[string]FileResult{}
		for _, f := range files {
			read[i][f.Path] = f
		}
	}
	var out []DeltaDoc
	for _, e := range tree.Entries {
		if !javaScriptDeltaPath(e.Path) {
			continue
		}
		var results [2]lang.Result
		var src [2][]byte
		for i, identity := range [2]*FileIdentity{e.Old, e.New} {
			f, ok := read[i][e.Path]
			switch {
			case identity == nil:
				src[i] = []byte{}
			case !ok || f.Err != "" || f.Src == nil:
				results[i] = lang.Result{Incomplete: true}
			default:
				results[i], src[i] = f.Result, f.Src
			}
		}
		out = append(out, Delta(e.Path, results[0], results[1], Sources{Before: src[0], After: src[1]}))
	}
	return out
}
