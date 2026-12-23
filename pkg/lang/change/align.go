package change

import (
	"bytes"
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The classes of an AlignEntry.
const (
	AlignUnchanged = "unchanged"
	AlignOurs      = "ours"
	AlignTheirs    = "theirs"
	AlignSame      = "same"    // both sides made one change
	AlignBoth      = "both"    // both sides changed it, differently
	AlignSymbol    = "symbol"  // Kind of a declaration
	AlignGap       = "gap"     // Kind of the lines that no declaration owns
	AlignUnknown   = "unknown" // Status of a file that could not be paired

	AlignRemovedChanged = "removed_changed" // one side removed it and the other changed it
	AlignComplete       = "complete"
)

// AlignRange is one run of whole lines: the bytes Start to End, End excluded.
type AlignRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// AlignEntry is one symbol or gap over the three sides. A side that does not
// hold it has no ranges. Definitions that share an address are one symbol with
// the ranges of every member.
type AlignEntry struct {
	Kind string `json:"kind"`
	// Address is the LP2-19 address of a symbol, with no disambiguator.
	Address string `json:"address,omitempty"`
	// After is the address of the symbol a gap follows, "" for the start of
	// the file.
	After string `json:"after,omitempty"`
	Class string `json:"class"`
	// FormatOnly names the sides, ours or theirs, whose bytes differ from the
	// base while the symbol's fingerprints do not: layout or comments only.
	FormatOnly []string     `json:"format_only,omitempty"`
	Base       []AlignRange `json:"base,omitempty"`
	Ours       []AlignRange `json:"ours,omitempty"`
	Theirs     []AlignRange `json:"theirs,omitempty"`
}

// Alignment is what two sides changed in one file. When Status is unknown,
// Reasons says why and Entries says nothing. Neither slice is nil.
type Alignment struct {
	Path    string       `json:"path"`
	Dialect string       `json:"dialect"`
	Status  string       `json:"status"`
	Reasons []string     `json:"reasons"`
	Entries []AlignEntry `json:"entries"`
}

// alignKey is a symbol's address, or the gap after it.
type alignKey struct {
	gap     bool
	address string
}

type alignPart struct {
	ranges []AlignRange
	text   []byte
	print  string // the fingerprints of the symbol, "" when it has none
}

// AlignFile classes each symbol and gap of one Go or Python file by what ours
// and theirs did to base. A nil side is an absent file. Symbols pair by
// address, so a rename is a removal and an addition. A declaration holds its
// fields and, in Python, what is nested in a function. A class holds its own
// lines without its methods, blank lines aside. Definitions that share an
// address, such as an overload set or several init functions, compare as one
// ordered list. Provisional.
func AlignFile(ctx context.Context, reader *lang.Reader, path string, base, ours, theirs []byte) (Alignment, error) {
	out := Alignment{Path: path, Status: AlignComplete, Reasons: []string{}, Entries: []AlignEntry{}}
	var sides [3]map[alignKey]*alignPart
	for i, src := range [][]byte{base, ours, theirs} {
		if len(src) == 0 {
			continue
		}
		result, err := reader.Extract(ctx, lang.File{Path: path, Src: src})
		if err != nil {
			return Alignment{}, err
		}
		parts, reasons := alignSide(path, src, result)
		for _, reason := range reasons {
			out.Reasons = append(out.Reasons, []string{"base", "ours", "theirs"}[i]+":"+reason)
		}
		out.Dialect = cmp.Or(out.Dialect, result.Dialect)
		sides[i] = parts
	}
	if base == nil && ours == nil && theirs == nil {
		out.Reasons = append(out.Reasons, "no-side")
	}
	if len(out.Reasons) != 0 {
		slices.Sort(out.Reasons)
		out.Status = AlignUnknown
		return out, nil
	}
	seen := map[alignKey]bool{}
	for _, side := range sides {
		for key := range side {
			if seen[key] {
				continue
			}
			seen[key] = true
			out.Entries = append(out.Entries, alignEntry(key, sides[0][key], sides[1][key], sides[2][key]))
		}
	}
	slices.SortFunc(out.Entries, func(a, b AlignEntry) int {
		return cmp.Or(cmp.Compare(b.Kind, a.Kind), cmp.Compare(a.Address, b.Address), cmp.Compare(a.After, b.After))
	})
	return out, nil
}

func alignEntry(key alignKey, base, ours, theirs *alignPart) AlignEntry {
	same := func(a, b *alignPart) bool {
		return (a == nil) == (b == nil) && (a == nil || bytes.Equal(a.text, b.text))
	}
	e := AlignEntry{Kind: AlignSymbol, Address: key.address}
	if key.gap {
		e = AlignEntry{Kind: AlignGap, After: key.address}
	}
	switch {
	case same(base, ours) && same(base, theirs):
		e.Class = AlignUnchanged
	case same(ours, theirs):
		e.Class = AlignSame
	case same(base, ours):
		e.Class = AlignTheirs
	case same(base, theirs):
		e.Class = AlignOurs
	case ours == nil || theirs == nil:
		e.Class = AlignRemovedChanged
	default:
		e.Class = AlignBoth
	}
	for _, side := range []struct {
		name string
		part *alignPart
		to   *[]AlignRange
	}{{"", base, &e.Base}, {"ours", ours, &e.Ours}, {"theirs", theirs, &e.Theirs}} {
		if side.part == nil {
			continue
		}
		*side.to = side.part.ranges
		if side.name != "" && base != nil && base.print != "" && base.print == side.part.print && !same(base, side.part) {
			e.FormatOnly = append(e.FormatOnly, side.name)
		}
	}
	return e
}

// alignSide cuts one side into its symbols and gaps, or says why it cannot.
func alignSide(path string, src []byte, result lang.Result) (map[alignKey]*alignPart, []string) {
	if result.Dialect != "go" && result.Dialect != "python" {
		return nil, []string{"unadmitted-dialect"}
	}
	result.Symbols = alignDeclarations(src, result)
	unread := false
	if result.Dialect == "python" {
		result.Symbols, unread = chainTargets(src, result.Symbols)
	}
	segments := view.SegmentFile(path, src, result)
	reasons := slices.Clone(segments.Reasons)
	// lines are the symbols' spans, to tell which symbol a region's name means.
	type span struct{ start, end int }
	spans := map[string][]span{}
	keys := map[string][]string{} // address by name, in the order of spans
	prints := map[string]string{}
	for _, s := range result.Symbols {
		address := lang.FormatSymbolAddress(path, s.Key, "")
		// Definitions that share an address are one group. It has no
		// fingerprint when any member has none.
		print := ""
		if s.SignatureFingerprint != "" || s.BodyFingerprint != "" {
			print = s.SignatureFingerprint + " " + s.BodyFingerprint + " " + s.ContextFingerprint
		}
		if before, twice := prints[address]; twice {
			if before == "" || print == "" {
				print = ""
			} else {
				print = before + "\n" + print
			}
		}
		prints[address] = print
		if s.Key == "" {
			reasons = append(reasons, "unaddressed-symbol")
		}
		start := s.Line
		if s.DocLine > 0 {
			start = min(start, s.DocLine)
		}
		spans[s.Name] = append(spans[s.Name], span{start, s.EndLine})
		keys[s.Name] = append(keys[s.Name], address)
	}
	if unread {
		reasons = append(reasons, "chained-assignment")
	}
	if len(reasons) != 0 {
		slices.Sort(reasons)
		return nil, slices.Compact(reasons)
	}
	parts := map[alignKey]*alignPart{}
	add := func(key alignKey, r view.Region, text []byte) {
		p := parts[key]
		if p == nil {
			p = &alignPart{print: prints[key.address]}
			if key.gap {
				p.print = ""
			}
			parts[key] = p
		}
		p.ranges = append(p.ranges, AlignRange{r.Start, r.End})
		p.text = append(p.text, text...)
	}
	last, line := "", 1
	for _, r := range segments.Regions {
		text := src[r.Start:r.End]
		end := line + bytes.Count(text, []byte("\n"))
		if bytes.HasSuffix(text, []byte("\n")) {
			end--
		}
		var owners []string
		for _, name := range append([]string{r.Name}, r.Also...) {
			for i, s := range spans[name] {
				if s.start <= end && line <= s.end && !slices.Contains(owners, keys[name][i]) {
					owners = append(owners, keys[name][i])
				}
			}
		}
		line = end + 1
		slices.Sort(owners)
		if len(owners) == 0 {
			add(alignKey{gap: true, address: last}, r, text)
			continue
		}
		// A class's own lines around its methods: a blank line between two
		// methods is the layout of the pair, not a change to the class.
		if r.Kind == view.RegionGap {
			var kept []byte
			for l := range bytes.Lines(text) {
				if len(bytes.TrimSpace(l)) != 0 {
					kept = append(kept, l...)
				}
			}
			text = kept
		}
		for _, owner := range owners {
			add(alignKey{address: owner}, r, text)
		}
		last = owners[0]
	}
	return parts, nil
}

// alignDeclarations is the symbols that pair on their own: not a field, and
// nothing inside a Python function. A Python declaration starts at its first
// decorator.
func alignDeclarations(src []byte, result lang.Result) []lang.Symbol {
	lines := strings.Split(string(src), "\n")
	var out []lang.Symbol
	for _, s := range result.Symbols {
		switch {
		case s.Kind == "PythonModule", s.Kind == "PythonField", s.Kind == "GoField", s.FingerprintWithheld == "field":
			continue
		case slices.ContainsFunc(result.Symbols, func(f lang.Symbol) bool {
			return f.Kind == "PythonFunc" && f.Line < s.Line && s.Line <= f.EndLine
		}):
			continue
		}
		if s.Kind == "PythonFunc" || s.Kind == "PythonClass" {
			if start := decoratorLine(lines, s.Line); start < s.Line && (s.DocLine == 0 || start < s.DocLine) {
				s.DocLine = start
			}
		}
		out = append(out, s)
	}
	return out
}

var (
	// chainNames matches the names of a line such as "A = B = x".
	chainNames = regexp.MustCompile(`^[ \t]*(?:[A-Za-z_]\w*[ \t]*=[ \t]*){2,}`)
	// chainOther matches a chain with a target that is not a name.
	chainOther = regexp.MustCompile(`^[ \t]*(?:[A-Za-z_]\w*[ \t]*=[ \t]*)*[A-Za-z_(\[][\w.\[\](), \t'"]*=[ \t]*[A-Za-z_]\w*[ \t]*=(?:[^=]|$)`)
)

// chainTargets adds the later names of each chain outside every function and
// class, which the extractor does not emit. A name is added only beside the
// symbol the extractor read for the first one, so a line of a string adds none.
// The names of a chain hold no fingerprint. It reports a chain it could not
// name: one with a target that is not a name, or with no such symbol.
func chainTargets(src []byte, symbols []lang.Symbol) ([]lang.Symbol, bool) {
	out, unread := slices.Clone(symbols), false
	line := 0
	for raw := range bytes.Lines(src) {
		line++
		text := string(bytes.TrimRight(raw, "\r\n"))
		head := chainNames.FindString(text)
		other := chainOther.MatchString(text)
		if head == "" && !other || slices.ContainsFunc(symbols, func(s lang.Symbol) bool {
			return (s.Kind == "PythonFunc" || s.Kind == "PythonClass") && s.Line <= line && line <= s.EndLine
		}) {
			continue
		}
		// "a = b == c" ends the names one "=" early.
		if strings.HasPrefix(text[len(head):], "=") {
			head = head[:strings.LastIndex(strings.TrimRight(head, " \t="), "=")+1]
		}
		names := strings.FieldsFunc(head, func(r rune) bool { return r == '=' || r == ' ' || r == '\t' })
		if len(names) < 2 {
			unread = unread || other
			continue
		}
		i := slices.IndexFunc(symbols, func(s lang.Symbol) bool { return s.Line == line && s.Name == names[0] })
		if i < 0 || chainOther.MatchString(text[len(head):]) {
			unread = true
			continue
		}
		first := symbols[i]
		first.SignatureFingerprint, first.BodyFingerprint, first.ContextFingerprint = "", "", ""
		out[i] = first
		for _, name := range names[1:] {
			next := first
			next.Name, next.Key = name, strings.TrimSuffix(first.Key, first.Name)+name
			out = append(out, next)
		}
	}
	return out, unread
}

// decoratorLine is the line of the first decorator above the definition on
// line, or line when it has none.
func decoratorLine(lines []string, line int) int {
	if line < 1 || line > len(lines) {
		return line
	}
	indent := func(s string) int { return len(s) - len(strings.TrimLeft(s, " \t")) }
	own, start := indent(lines[line-1]), line
	for i := line - 2; i >= 0; i-- {
		text := strings.TrimSpace(lines[i])
		switch {
		case text != "" && indent(lines[i]) == own && text[0] == '@':
			start = i + 1
		case text == "" || indent(lines[i]) > own || (indent(lines[i]) == own && strings.ContainsRune(")]}#", rune(text[0]))):
		default:
			return start
		}
	}
	return start
}
