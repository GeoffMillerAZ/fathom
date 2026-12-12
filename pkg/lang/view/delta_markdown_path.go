package view

import (
	"bytes"
	"cmp"
	"regexp"
	"slices"
	"strconv"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type deltaMarkdownBase struct{ dialect, kind, name, owner string }
type deltaMarkdownSide struct {
	groups     map[deltaMarkdownBase][]deltaObservation
	unknown    int
	pathUsable bool
}
type deltaMarkdownLocation struct {
	base  deltaMarkdownBase
	index int
}

var markdownUserinfo = regexp.MustCompile(`(?i)([a-z][a-z0-9+.-]*://)[^/\\?#\s@]+@`)

func markdownPathName(name string) string { return markdownUserinfo.ReplaceAllString(name, "$1") }

func markdownLevel(signature string) int {
	if len(signature) != 2 || signature[0] != 'h' || signature[1] < '1' || signature[1] > '6' {
		return 0
	}
	n, _ := strconv.Atoi(signature[1:])
	return n
}

func markdownWrittenHeading(symbol lang.Symbol, src []byte) []byte {
	if symbol.Node == nil {
		return nil
	}
	start, end := symbol.Node.StartByte, symbol.Node.EndByte
	if start < 0 || end <= start || end > len(src) {
		return nil
	}
	first, _, _ := bytes.Cut(src[start:end], []byte{'\n'})
	first = bytes.TrimSuffix(first, []byte{'\r'})
	first = bytes.TrimLeft(first, " ")
	if len(first) == 0 || first[0] != '#' {
		return nil
	}
	return bytes.TrimLeft(first, "#")
}

func prepareMarkdownSide(result lang.Result, src []byte) deltaMarkdownSide {
	side := deltaMarkdownSide{groups: map[deltaMarkdownBase][]deltaObservation{}, pathUsable: len(src) == 0}
	locations := map[deltaSpan]deltaMarkdownLocation{}
	for _, symbol := range result.Symbols {
		if result.Dialect == "" || symbol.Kind == "" || symbol.Name == "" || symbol.Package == "" || symbol.Key != symbol.Package+"."+symbol.Name {
			side.unknown++
			continue
		}
		observation := deltaReadMarkdownOccurrence(symbol, src)
		observation.writtenHeading = markdownWrittenHeading(symbol, src)
		base := deltaMarkdownBase{result.Dialect, symbol.Kind, symbol.Name, symbol.Package}
		side.groups[base] = append(side.groups[base], observation)
		if symbol.Node != nil {
			locations[deltaSpan{symbol.Node.StartByte, symbol.Node.EndByte}] = deltaMarkdownLocation{base, len(side.groups[base]) - 1}
		}
	}
	if len(src) == 0 {
		return side
	}
	indices := make([]int, 0, len(result.Symbols))
	for i, symbol := range result.Symbols {
		if symbol.Kind == "DocChunk" {
			indices = append(indices, i)
		}
	}
	slices.SortFunc(indices, func(i, j int) int {
		var a, b int
		if result.Symbols[i].Node != nil {
			a = result.Symbols[i].Node.StartByte
		} else {
			a = -1
		}
		if result.Symbols[j].Node != nil {
			b = result.Symbols[j].Node.StartByte
		} else {
			b = -1
		}
		return cmp.Compare(a, b)
	})
	tiled := len(indices) > 0
	stack := []deltaMarkdownAncestor{}
	for pos, index := range indices {
		symbol := result.Symbols[index]
		if symbol.Node == nil {
			tiled = false
			continue
		}
		start, end := symbol.Node.StartByte, symbol.Node.EndByte
		if start < 0 || end <= start || end > len(src) {
			tiled = false
			continue
		}
		if pos == 0 && start != 0 {
			tiled = false
		}
		if pos+1 < len(indices) {
			next := result.Symbols[indices[pos+1]].Node
			if next == nil || end >= len(src) || src[end] != '\n' || next.StartByte != end+1 {
				tiled = false
			}
		} else if end != len(src) && !(end+1 == len(src) && src[end] == '\n') {
			tiled = false
		}
		level := markdownLevel(symbol.Signature)
		if level == 0 {
			tiled = false
		}
		for len(stack) > 0 && stack[len(stack)-1].level >= level {
			stack = stack[:len(stack)-1]
		}
		path := make([]string, 0, len(stack)+1)
		ancestors := make([]deltaMarkdownAncestor, len(stack))
		for i, ancestor := range stack {
			path = append(path, ancestor.name)
			ancestors[i] = ancestor
		}
		path = append(path, symbol.Name)
		obs := deltaReadMarkdownOccurrence(symbol, src)
		obs.headingPath, obs.pathKey, obs.ancestors = path, newHeadingPath(func() []string {
			keys := make([]string, len(path))
			for i, part := range path {
				keys[i] = markdownPathName(part)
			}
			return keys
		}()), ancestors
		if location, ok := locations[deltaSpan{start, end}]; ok {
			rows := side.groups[location.base]
			rows[location.index].headingPath, rows[location.index].pathKey, rows[location.index].ancestors = obs.headingPath, obs.pathKey, obs.ancestors
			rows[location.index].writtenHeading = markdownWrittenHeading(symbol, src)
			side.groups[location.base] = rows
		}
		stack = append(stack, deltaMarkdownAncestor{name: symbol.Name, signature: symbol.Signature, signatureFingerprint: symbol.SignatureFingerprint, writtenHeading: markdownWrittenHeading(symbol, src), level: level, exact: deltaReadMarkdownOccurrence(symbol, src).exact})
	}
	side.pathUsable = tiled
	return side
}

// markdownPathTestWitness exposes the computed path to the LX-74d test replay;
// callers outside tests use only DeltaIdentity.HeadingPath.
func markdownPathTestWitness(result lang.Result, src []byte) (map[deltaSpan][]string, bool) {
	side := prepareMarkdownSide(result, src)
	paths := make(map[deltaSpan][]string)
	for _, rows := range side.groups {
		for _, row := range rows {
			if row.symbol.Node != nil && row.headingPath != nil {
				paths[deltaSpan{row.symbol.Node.StartByte, row.symbol.Node.EndByte}] = slices.Clone(row.headingPath)
			}
		}
	}
	return paths, side.pathUsable
}

func (d *DeltaDoc) compareMarkdownPaths(before, after lang.Result, src Sources) {
	oldSide, newSide := prepareMarkdownSide(before, src.Before), prepareMarkdownSide(after, src.After)
	d.residual("symbol", "unknown-identity", oldSide.unknown, newSide.unknown)
	residuals := map[string]deltaCounts{}
	add := func(reason string, b, a int) {
		c := residuals[reason]
		residuals[reason] = deltaCounts{c.before + b, c.after + a}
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
		pathTier := len(old) >= 2 || len(new) >= 2
		if !pathTier {
			id := DeltaIdentity{Dialect: base.dialect, Kind: base.kind, Name: base.name, Owner: base.owner, Occurrence: 1}
			if len(old) == 0 {
				old = nil
			}
			if len(new) == 0 {
				new = nil
			}
			entry, reason := compareDeltaOccurrence(id, firstMarkdown(old), firstMarkdown(new))
			if reason != "" {
				add(reason, boolCount(len(old) > 0), boolCount(len(new) > 0))
			} else if entry.Kind != "" {
				d.Entries = append(d.Entries, entry)
			}
			continue
		}
		if (len(src.Before) != 0 && !oldSide.pathUsable) || (len(src.After) != 0 && !newSide.pathUsable) {
			add("unknown-identity", len(old), len(new))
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
			id := DeltaIdentity{Dialect: base.dialect, Kind: base.kind, Name: base.name, Owner: base.owner, Occurrence: 1}
			if len(x) > 0 {
				id.HeadingPath = newHeadingPath(x[0].headingPath)
			} else if len(y) > 0 {
				id.HeadingPath = newHeadingPath(y[0].headingPath)
			}
			if len(x) > 1 || len(y) > 1 {
				add("unknown-occurrence", len(x), len(y))
				continue
			}
			if len(x) == 1 && len(y) == 1 && !markdownAncestorsMatch(x[0], y[0]) {
				add("unknown-identity", 1, 1)
				continue
			}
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

func firstMarkdown(rows []deltaObservation) *deltaObservation {
	if len(rows) == 0 {
		return nil
	}
	return &rows[0]
}
func boolCount(value bool) int {
	if value {
		return 1
	}
	return 0
}

func markdownAncestorsMatch(before, after deltaObservation) bool {
	if len(before.ancestors) != len(after.ancestors) {
		return false
	}
	for i := range before.ancestors {
		a, b := before.ancestors[i], after.ancestors[i]
		if !a.exact || !b.exact {
			return false
		}
		if a.signature == b.signature {
			if a.name != b.name || a.signatureFingerprint != b.signatureFingerprint {
				return false
			}
			continue
		}
		if a.writtenHeading == nil || b.writtenHeading == nil || !bytes.Equal(a.writtenHeading, b.writtenHeading) {
			return false
		}
	}
	return true
}
