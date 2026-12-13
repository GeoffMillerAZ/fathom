package view

import (
	"cmp"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// LX-74f reads a Markdown side in part when the reader withheld its headings
// held in lists ("container-heading") and the sections around them, and
// answered the rest. A revision with no such side takes compareMarkdownPaths
// unchanged.

// markdownSidePartial reports whether a side is read in part (T146-R5): it
// holds at least one "container-heading" section and at least one exact
// section, every withheld section is a container heading or a section that
// meets a heading list and carries no node or fingerprint, and the sections,
// ordered by Line, tile the source by lines to its last line. An exact
// section's span must be exactly its lines.
func markdownSidePartial(result lang.Result, src []byte) bool {
	if len(src) == 0 {
		return false
	}
	chunks := markdownChunksByLine(result)
	starts, ends := markdownLineBounds(src)
	container, exact := false, false
	for i, symbol := range chunks {
		if symbol.Line < 1 || symbol.EndLine < symbol.Line || symbol.EndLine > len(starts) || markdownLevel(symbol.Signature) == 0 {
			return false
		}
		if i > 0 && symbol.Line != chunks[i-1].EndLine+1 {
			return false
		}
		switch symbol.FingerprintWithheld {
		case "":
			if !deltaReadMarkdownOccurrence(symbol, src).exact ||
				symbol.Node.StartByte != starts[symbol.Line-1] || symbol.Node.EndByte != ends[symbol.EndLine-1] {
				return false
			}
			exact = true
		case "container-heading", "no-exact-node":
			if symbol.Node != nil || symbol.SignatureFingerprint != "" || symbol.BodyFingerprint != "" {
				return false
			}
			container = container || symbol.FingerprintWithheld == "container-heading"
		default:
			return false
		}
	}
	return container && exact && len(chunks) > 0 && chunks[len(chunks)-1].EndLine == len(starts)
}

// markdownChunksByLine is the side's DocChunks ordered by Line, ties in result
// order (correction R2 a, line 1).
func markdownChunksByLine(result lang.Result) []lang.Symbol {
	var chunks []lang.Symbol
	for _, symbol := range result.Symbols {
		if symbol.Kind == "DocChunk" {
			chunks = append(chunks, symbol)
		}
	}
	slices.SortStableFunc(chunks, func(a, b lang.Symbol) int { return cmp.Compare(a.Line, b.Line) })
	return chunks
}

// markdownLineBounds gives each source line's first byte and the offset of
// its LF (or the end of the source), as the reader counts lines.
func markdownLineBounds(src []byte) (starts, ends []int) {
	start := 0
	for i, b := range src {
		if b == '\n' {
			starts, ends = append(starts, start), append(ends, i)
			start = i + 1
		}
	}
	if start < len(src) {
		starts, ends = append(starts, start), append(ends, len(src))
	}
	return starts, ends
}

// prepareMarkdownPartialSide builds a side read in part. Container headings
// join no name group and no path; a withheld document section joins its group
// and enters the path stack, not exact, at its Signature level; members are
// located by Line. Each exact section is classified (T148-R4, line 1 phase
// two): it is a candidate when its path or ancestors differ once container
// headings are put on the stack at their Signature level.
func prepareMarkdownPartialSide(result lang.Result, src []byte) (deltaMarkdownSide, []string) {
	side := deltaMarkdownSide{groups: map[deltaMarkdownBase][]deltaObservation{}, pathUsable: true}
	locations := map[int]deltaMarkdownLocation{}
	var containers []string
	for _, symbol := range result.Symbols {
		if result.Dialect == "" || symbol.Kind == "" || symbol.Name == "" || symbol.Package == "" || symbol.Key != symbol.Package+"."+symbol.Name {
			side.unknown++
			continue
		}
		if symbol.Kind == "DocChunk" && symbol.FingerprintWithheld == "container-heading" {
			containers = append(containers, symbol.Name)
			continue
		}
		observation := deltaReadMarkdownOccurrence(symbol, src)
		observation.writtenHeading = markdownWrittenHeading(symbol, src)
		base := deltaMarkdownBase{result.Dialect, symbol.Kind, symbol.Name, symbol.Package}
		side.groups[base] = append(side.groups[base], observation)
		if symbol.Kind == "DocChunk" {
			locations[symbol.Line] = deltaMarkdownLocation{base, len(side.groups[base]) - 1}
		}
	}
	type level struct {
		name  string
		level int
	}
	var stack []deltaMarkdownAncestor
	var all []level
	for _, symbol := range markdownChunksByLine(result) {
		depth := markdownLevel(symbol.Signature)
		for len(all) > 0 && all[len(all)-1].level >= depth {
			all = all[:len(all)-1]
		}
		if symbol.FingerprintWithheld == "container-heading" {
			all = append(all, level{symbol.Name, depth})
			continue
		}
		for len(stack) > 0 && stack[len(stack)-1].level >= depth {
			stack = stack[:len(stack)-1]
		}
		path := make([]string, 0, len(stack)+1)
		ancestors := make([]deltaMarkdownAncestor, len(stack))
		candidate := len(all) != len(stack)
		for i, ancestor := range stack {
			path = append(path, ancestor.name)
			ancestors[i] = ancestor
			if !candidate && (all[i].name != ancestor.name || all[i].level != ancestor.level) {
				candidate = true
			}
		}
		path = append(path, symbol.Name)
		observation := deltaReadMarkdownOccurrence(symbol, src)
		if location, ok := locations[symbol.Line]; ok {
			rows := side.groups[location.base]
			row := &rows[location.index]
			row.headingPath, row.pathKey, row.ancestors = path, newHeadingPath(path), ancestors
			row.candidate = candidate && observation.exact
		}
		stack = append(stack, deltaMarkdownAncestor{name: symbol.Name, signature: symbol.Signature, signatureFingerprint: symbol.SignatureFingerprint, writtenHeading: markdownWrittenHeading(symbol, src), level: depth, exact: observation.exact})
		all = append(all, level{symbol.Name, depth})
	}
	return side, containers
}

// compareMarkdownPartial answers a revision with a side read in part, by one
// rule order in which each member is counted once, on its own side, under the
// first rule that takes it (design note item a, corrected under T146-R2 and
// narrowed to the exact core under T148):
//  1. every container heading reads no-fingerprint, and so does every member
//     of a name group that shares a container heading's name on either side;
//  2. in the name tier, a unit with a withheld member reads no-fingerprint,
//     then a unit with a candidate reads unknown-identity;
//  3. in the path tier, a side that fails byte tiling reads no-fingerprint for
//     its withheld members and unknown-identity for the others;
//  4. for each path, a path with a withheld member reads no-fingerprint, then
//     a path with a candidate reads unknown-identity;
//  5. everything else as compareMarkdownPaths: occurrence, ancestors, values.
func (d *DeltaDoc) compareMarkdownPartial(before, after lang.Result, src Sources, oldPartial, newPartial bool) {
	prepare := func(result lang.Result, source []byte, partial bool) (deltaMarkdownSide, []string) {
		if partial {
			return prepareMarkdownPartialSide(result, source)
		}
		return prepareMarkdownSide(result, source), nil
	}
	oldSide, oldContainers := prepare(before, src.Before, oldPartial)
	newSide, newContainers := prepare(after, src.After, newPartial)
	d.residual("symbol", "unknown-identity", oldSide.unknown, newSide.unknown)
	residuals := map[string]deltaCounts{}
	add := func(reason string, b, a int) {
		c := residuals[reason]
		residuals[reason] = deltaCounts{c.before + b, c.after + a}
	}
	add("no-fingerprint", len(oldContainers), len(newContainers))
	suppressed := map[string]bool{}
	for _, name := range append(slices.Clone(oldContainers), newContainers...) {
		suppressed[name] = true
	}
	baseKeys := map[deltaMarkdownBase]bool{}
	for key := range oldSide.groups {
		baseKeys[key] = true
	}
	for key := range newSide.groups {
		baseKeys[key] = true
	}
	for base := range baseKeys {
		old, new := oldSide.groups[base], newSide.groups[base]
		if base.kind == "DocChunk" && suppressed[base.name] {
			add("no-fingerprint", len(old), len(new))
			continue
		}
		if len(old) < 2 && len(new) < 2 {
			switch {
			case markdownAnyWithheld(old, new):
				add("no-fingerprint", len(old), len(new))
			case markdownAnyCandidate(old, new):
				add("unknown-identity", len(old), len(new))
			default:
				id := DeltaIdentity{Dialect: base.dialect, Kind: base.kind, Name: base.name, Owner: base.owner, Occurrence: 1}
				entry, reason := compareDeltaOccurrence(id, firstMarkdown(old), firstMarkdown(new))
				if reason != "" {
					add(reason, boolCount(len(old) > 0), boolCount(len(new) > 0))
				} else if entry.Kind != "" {
					d.Entries = append(d.Entries, entry)
				}
			}
			continue
		}
		if (len(src.Before) != 0 && !oldSide.pathUsable) || (len(src.After) != 0 && !newSide.pathUsable) {
			held := func(rows []deltaObservation) int {
				n := 0
				for _, row := range rows {
					n += boolCount(!row.exact)
				}
				return n
			}
			add("no-fingerprint", held(old), held(new))
			add("unknown-identity", len(old)-held(old), len(new)-held(new))
			continue
		}
		oldPaths, newPaths := map[HeadingPath][]deltaObservation{}, map[HeadingPath][]deltaObservation{}
		for _, row := range old {
			oldPaths[row.pathKey] = append(oldPaths[row.pathKey], row)
		}
		for _, row := range new {
			newPaths[row.pathKey] = append(newPaths[row.pathKey], row)
		}
		pathKeys := map[HeadingPath]bool{}
		for key := range oldPaths {
			pathKeys[key] = true
		}
		for key := range newPaths {
			pathKeys[key] = true
		}
		for path := range pathKeys {
			x, y := oldPaths[path], newPaths[path]
			switch {
			case markdownAnyWithheld(x, y):
				add("no-fingerprint", len(x), len(y))
				continue
			case markdownAnyCandidate(x, y):
				add("unknown-identity", len(x), len(y))
				continue
			case len(x) > 1 || len(y) > 1:
				add("unknown-occurrence", len(x), len(y))
				continue
			case len(x) == 1 && len(y) == 1 && !markdownAncestorsMatch(x[0], y[0]):
				add("unknown-identity", 1, 1)
				continue
			}
			id := DeltaIdentity{Dialect: base.dialect, Kind: base.kind, Name: base.name, Owner: base.owner, Occurrence: 1}
			id.HeadingPath = path
			entry, reason := compareDeltaOccurrence(id, firstMarkdown(x), firstMarkdown(y))
			if reason != "" {
				add(reason, boolCount(len(x) > 0), boolCount(len(y) > 0))
			} else if entry.Kind != "" {
				d.Entries = append(d.Entries, entry)
			}
		}
	}
	for reason, counts := range residuals {
		d.residual("symbol", reason, counts.before, counts.after)
	}
}

func markdownAnyWithheld(sides ...[]deltaObservation) bool {
	for _, rows := range sides {
		for _, row := range rows {
			if !row.exact {
				return true
			}
		}
	}
	return false
}

func markdownAnyCandidate(sides ...[]deltaObservation) bool {
	for _, rows := range sides {
		for _, row := range rows {
			if row.candidate {
				return true
			}
		}
	}
	return false
}

func markdownHoldsContainerHeading(result lang.Result) bool {
	for _, symbol := range result.Symbols {
		if symbol.Kind == "DocChunk" && symbol.FingerprintWithheld == "container-heading" {
			return true
		}
	}
	return false
}
