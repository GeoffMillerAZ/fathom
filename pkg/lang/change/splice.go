package change

import (
	"bytes"
	"cmp"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// The Status values of a Splice.
const (
	SpliceMerged  = "merged"
	SpliceRefused = "refused"
)

// The reasons a splice is refused.
const (
	SpliceNotGo          = "not-go"                // the file is no Go or Python file
	SpliceAbsent         = "absent-side"           // a side does not hold the file
	SpliceUnread         = "unread"                // a side could not be read, or a Python match may bind names
	SplicePackage        = "package-changed"       // a side changed the package name
	SpliceRemovedChanged = "removed-and-changed"   // one side removed a symbol or import, the other changed it
	SpliceChangedTwice   = "changed-twice"         // both sides changed a symbol or import, differently
	SpliceAddedTwice     = "added-twice"           // both sides added one name, differently
	SpliceGap            = "gap-changed"           // both sides changed the lines between two symbols
	SpliceOrder          = "order-changed"         // a side moved symbols past each other
	SpliceImport         = "import-conflict"       // the merged imports do not fit each other or the code
	SpliceRemovedUsed    = "removed-and-used"      // one side removed or replaced a name that the other side's code uses
	SpliceSignature      = "signature-changed"     // one side changed a signature, the other added a use of it
	SpliceRenamedTwice   = "renamed-twice"         // both sides put a different symbol in the place of one
	SpliceConstOrder     = "constant-order"        // both sides added a constant at one place under iota
	SpliceUnparsed       = "result-does-not-parse" // the merged bytes do not parse
	SpliceBoundTwice     = "bound-twice"           // a Python scope binds one name twice
	SpliceIndent         = "indent-differs"        // Python sides indent differently, or one mixes tabs and spaces
)

// SpliceReasons is the closed list of reasons.
func SpliceReasons() []string {
	return []string{
		SpliceNotGo, SpliceAbsent, SpliceUnread, SplicePackage, SpliceRemovedChanged, SpliceChangedTwice,
		SpliceAddedTwice, SpliceOrder, SpliceGap, SpliceUnparsed, SpliceImport, SpliceRemovedUsed, SpliceConstOrder,
		SpliceSignature, SpliceRenamedTwice, SpliceBoundTwice, SpliceIndent,
	}
}

// Splice is the merge of one file, or the reason there is none.
type Splice struct {
	Path   string
	Status string
	// Reason is one of SpliceReasons, "" when merged.
	Reason string
	// At names what the reason is about: a symbol address, an import path or
	// a declared name. It is "" when the reason is about the file. For
	// gap-changed it is the symbol before the gap.
	At string
	// Merged is the merged file, nil when refused.
	Merged []byte
}

// splicePart is one symbol or import with its whole lines, or, with no key,
// the gap between two of them. A side alternates gap, part, gap.
type splicePart struct {
	key  string
	text string
}

const spliceImportKey = "import "

// SpliceFile merges what ours and theirs did to base in one Go or Python file, symbol by
// symbol. Each symbol, import and gap comes from the side that changed it. New
// symbols stand after the neighbor they were written after, ours before
// theirs. New imports of one place are sorted by path. A change both sides made
// alike is written once. Anything else is refused. It checks names inside this
// file only: a name removed, or a signature changed, in another file is not
// seen. In a Python file the symbols are functions and classes, and every other
// statement is part of a gap. Experimental.
func SpliceFile(ctx context.Context, reader *lang.Reader, path string, base, ours, theirs []byte) (Splice, error) {
	refuse := func(reason, at string) (Splice, error) {
		return Splice{Path: path, Status: SpliceRefused, Reason: reason, At: at}, nil
	}
	python := strings.HasSuffix(path, ".py")
	if !python && !strings.HasSuffix(path, ".go") {
		return refuse(SpliceNotGo, "")
	}
	if base == nil || ours == nil || theirs == nil {
		return refuse(SpliceAbsent, "")
	}
	src, eol, final := spliceLines([3][]byte{base, ours, theirs})
	// restore gives the merged text the line ending and final newline it had.
	restore := func(text []byte) Splice {
		if !final {
			text = bytes.TrimSuffix(text, []byte("\n"))
			text = bytes.TrimSuffix(text, []byte("\r"))
		}
		if eol == "\r\n" {
			text = bytes.ReplaceAll(text, []byte("\n"), []byte(eol))
		}
		return Splice{Path: path, Status: SpliceMerged, Merged: text}
	}
	if python {
		text, reason, at, err := splicePythonFile(ctx, reader, path, src)
		if err != nil {
			return Splice{}, err
		}
		if reason != "" {
			return refuse(reason, at)
		}
		return restore(text), nil
	}
	aligned, err := AlignFile(ctx, reader, path, src[0], src[1], src[2])
	if err != nil {
		return Splice{}, err
	}
	if aligned.Status != AlignComplete {
		return refuse(SpliceUnread, "")
	}
	var files [3]*spliceNames
	var sides [3][]splicePart
	for i := range src {
		if files[i] = readSpliceNames(src[i]); files[i] == nil {
			return refuse(SpliceUnread, "")
		}
		var ok bool
		if sides[i], ok = spliceParts(src[i], files[i], aligned.Entries, i); !ok {
			return refuse(SpliceUnread, "")
		}
	}
	for _, f := range files[1:] {
		if f.file.Name.Name != files[0].file.Name.Name {
			return refuse(SplicePackage, "")
		}
	}
	var contested [2][]string
	// A file only one side changed is that side, moves included.
	whole, ok := pick(string(src[0]), string(src[1]), string(src[2]))
	if !ok {
		var reason, at string
		if whole, contested, reason, at = spliceMerge(aligned.Entries, sides, nil); reason != "" {
			return refuse(reason, at)
		}
	}
	text := []byte(whole)
	result := readSpliceNames(text)
	if result == nil {
		return refuse(SpliceUnparsed, "")
	}
	if path, bad := spliceImports(files, result); bad {
		return refuse(SpliceImport, path)
	}
	if name, bad := spliceRemoved(files, result); bad {
		return refuse(SpliceRemovedUsed, name)
	}
	if name, bad := spliceSignature(files, result); bad {
		return refuse(SpliceSignature, name)
	}
	if name, bad := result.constantOrder(contested); bad {
		return refuse(SpliceConstOrder, name)
	}
	return restore(text), nil
}

// pick is the value of the side that changed it. ok is false when both did,
// differently.
func pick[T comparable](base, ours, theirs T) (T, bool) {
	if ours == base {
		return theirs, true
	}
	return ours, theirs == base || theirs == ours
}

// spliceLines gives the three sides one line ending and a final newline, so
// that neither counts as a change of a symbol. It returns the ending and the
// final newline of the merged file. A side that mixes endings keeps every side
// as it is, and the ending is then "".
func spliceLines(sides [3][]byte) ([3][]byte, string, bool) {
	var ends [3]string
	var final [3]bool
	mixed := false
	for i, src := range sides {
		ends[i] = "\n"
		if crlf := bytes.Count(src, []byte("\r\n")); crlf > 0 {
			ends[i] = "\r\n"
			mixed = mixed || crlf != bytes.Count(src, []byte("\n"))
		}
		final[i] = bytes.HasSuffix(src, []byte("\n"))
	}
	var out [3][]byte
	for i, src := range sides {
		out[i] = slices.Clone(src)
		if !final[i] {
			out[i] = append(out[i], ends[i]...)
		}
		if !mixed {
			out[i] = bytes.ReplaceAll(out[i], []byte("\r\n"), []byte("\n"))
		}
	}
	// Of two values, one side that differs from the base always wins.
	end, _ := pick(ends[0], ends[1], ends[2])
	last, _ := pick(final[0], final[1], final[2])
	if mixed {
		end = ""
	}
	return out, end, last
}

// spliceParts cuts side i into its symbols, imports and gaps. ok is false when
// two of them share a line without being one region.
func spliceParts(src []byte, names *spliceNames, entries []AlignEntry, i int) ([]splicePart, bool) {
	type piece struct {
		start, end int
		key        string
	}
	var pieces []piece
	for _, e := range entries {
		if e.Kind != AlignSymbol {
			continue
		}
		for _, r := range [][]AlignRange{e.Base, e.Ours, e.Theirs}[i] {
			// Names of one line, such as "var a, b = 1, 2", are one part.
			if at := slices.IndexFunc(pieces, func(p piece) bool { return p.start == r.Start && p.end == r.End }); at >= 0 {
				pieces[at].key += " " + e.Address
				continue
			}
			pieces = append(pieces, piece{r.Start, r.End, e.Address})
		}
	}
	for _, r := range names.imports {
		pieces = append(pieces, piece{r.start, r.end, spliceImportKey + r.path + " " + r.name})
	}
	slices.SortFunc(pieces, func(a, b piece) int { return cmp.Compare(a.start, b.start) })
	var out []splicePart
	count, last := map[string]int{}, 0
	for _, p := range pieces {
		if p.start < last {
			return nil, false
		}
		// Parts with one key, such as init functions, pair by their order. align
		// has refused the group when both sides changed it.
		count[p.key]++
		key := p.key + strings.Repeat("\x00", count[p.key]-1)
		out = append(out, splicePart{"", string(src[last:p.start])}, splicePart{key, string(src[p.start:p.end])})
		last = p.end
	}
	return append(out, splicePart{"", string(src[last:])}), true
}

func spliceIndex(parts []splicePart) map[string]string {
	out := map[string]string{}
	for i := 1; i < len(parts); i += 2 {
		out[parts[i].key] = parts[i].text
	}
	return out
}

// spliceAt is what a key names in a refusal.
func spliceAt(key string) string {
	key = strings.TrimRight(strings.TrimPrefix(key, spliceImportKey), "\x00")
	at, _, _ := strings.Cut(key, " ")
	return at
}

// spliceMerge returns the text of the merged file, or a reason and what it is
// about. contested holds, per side, the keys both sides added at one place.
func spliceMerge(entries []AlignEntry, sides [3][]splicePart, joinGap func(base, ours, theirs string) (string, bool)) (merged string, contested [2][]string, reason, at string) {
	refuse := func(reason, at string) (string, [2][]string, string, string) {
		return "", [2][]string{}, reason, at
	}
	for _, e := range entries {
		switch {
		case e.Kind != AlignSymbol:
		case e.Class == AlignRemovedChanged:
			return refuse(SpliceRemovedChanged, e.Address)
		case e.Class == AlignBoth && len(e.Base) == 0:
			return refuse(SpliceAddedTwice, e.Address)
		case e.Class == AlignBoth:
			return refuse(SpliceChangedTwice, e.Address)
		}
	}
	var held [3]map[string]string
	keys := map[string]bool{}
	for i, side := range sides {
		held[i] = spliceIndex(side)
		for key := range held[i] {
			keys[key] = true
		}
	}
	var out strings.Builder
	texts := map[string]string{}
	anchor, gone, twice := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		b, inBase := held[0][key]
		o, inOurs := held[1][key]
		t, inTheirs := held[2][key]
		text, ok := pick(b, o, t)
		switch {
		case !ok && !inBase:
			return refuse(SpliceAddedTwice, spliceAt(key))
		case !ok && inOurs && inTheirs:
			return refuse(SpliceChangedTwice, spliceAt(key))
		case !ok:
			return refuse(SpliceRemovedChanged, spliceAt(key))
		}
		texts[key] = text
		anchor[key] = inBase && inOurs && inTheirs
		gone[key] = inBase && !anchor[key]
		twice[key] = !inBase && inOurs && inTheirs
	}
	for i := 1; i < 3; i++ {
		if !slices.Equal(spliceOrder(sides[0], held[i]), spliceOrder(sides[i], held[0])) {
			return refuse(SpliceOrder, "")
		}
	}
	var slots [3][][]splicePart
	var anchors []string
	for i, side := range sides {
		start := 0
		for at := 1; at < len(side); at += 2 {
			if anchor[side[at].key] {
				if i == 0 {
					anchors = append(anchors, side[at].key)
				}
				slots[i] = append(slots[i], side[start:at])
				start = at + 1
			}
		}
		slots[i] = append(slots[i], side[start:])
	}
	last := ""
	for i := range slots[0] {
		if key, twice := spliceRenamed(slots[0][i], slots[1][i], slots[2][i], held); twice {
			return refuse(SpliceRenamedTwice, spliceAt(key))
		}
		slot, both, ok := spliceSlot(slots[0][i], slots[1][i], slots[2][i], gone, twice)
		if !ok && joinGap != nil && len(slots[0][i]) == 1 && len(slots[1][i]) == 1 && len(slots[2][i]) == 1 {
			var text string
			text, ok = joinGap(slots[0][i][0].text, slots[1][i][0].text, slots[2][i][0].text)
			slot = []splicePart{{"", text}}
		}
		if !ok {
			return refuse(SpliceGap, spliceAt(last))
		}
		for _, p := range slot {
			out.WriteString(p.text)
		}
		contested[0] = append(contested[0], both[0]...)
		contested[1] = append(contested[1], both[1]...)
		if i < len(anchors) {
			last = anchors[i]
			out.WriteString(texts[last])
		}
	}
	return out.String(), contested, "", ""
}

// spliceRenamed finds a symbol of base that both sides removed where each side
// wrote a new one the other does not hold. Two replaced imports are no rename.
func spliceRenamed(base, ours, theirs []splicePart, held [3]map[string]string) (string, bool) {
	misses := func(parts []splicePart, sides ...int) (string, bool) {
		for i := 1; i < len(parts); i += 2 {
			key := parts[i].key
			if !strings.HasPrefix(key, spliceImportKey) && !slices.ContainsFunc(sides, func(side int) bool {
				_, ok := held[side][key]
				return ok
			}) {
				return key, true
			}
		}
		return "", false
	}
	key, removed := misses(base, 1, 2)
	_, inOurs := misses(ours, 0, 2)
	_, inTheirs := misses(theirs, 0, 1)
	return key, removed && inOurs && inTheirs
}

// spliceOrder is the keys of parts that other holds, in order.
func spliceOrder(parts []splicePart, other map[string]string) []string {
	var out []string
	for i := 1; i < len(parts); i += 2 {
		if _, ok := other[parts[i].key]; ok {
			out = append(out, parts[i].key)
		}
	}
	return out
}

// spliceSlot merges the parts between two symbols that all three sides hold.
// Each run is a gap, or a gap, parts and gaps. gone are the keys a side removed
// and twice the new ones both sides hold. ok is false when both sides changed
// one gap.
func spliceSlot(base, ours, theirs []splicePart, gone, twice map[string]bool) (out []splicePart, both [2][]string, ok bool) {
	if slices.Equal(ours, theirs) {
		return ours, both, true
	}
	if spliceLostGap(base, ours, theirs, gone) {
		return nil, both, false
	}
	// A symbol leaves with the gap before it or the gap after it. The side that
	// removed it shows which gap it left.
	for _, before := range []bool{false, true} {
		b, dropped := spliceDrop(base, gone, before)
		o, droppedOurs := spliceDrop(ours, gone, before)
		t, droppedTheirs := spliceDrop(theirs, gone, before)
		t, droppedTwice := spliceDrop(t, twice, before)
		// A dropped gap that a side changed, or that holds a comment beside a new
		// symbol, would be lost.
		lost := false
		for _, side := range []map[string]string{droppedOurs, droppedTheirs} {
			for key, gap := range side {
				lost = lost || gap != dropped[key]
			}
		}
		for _, gap := range droppedTwice {
			lost = lost || strings.TrimSpace(gap) != ""
		}
		if lost {
			continue
		}
		switch {
		case slices.Equal(o, b):
			return t, both, true
		case slices.Equal(t, b), slices.Equal(o, t):
			return o, both, true
		case len(b) != 1 || len(o) == 1 || len(t) == 1:
			continue
		}
		// Both sides wrote new symbols into one gap. It stays before them or
		// after them.
		gap := b[0].text
		oursFirst, theirsFirst := o[len(o)-1].text == gap, t[len(t)-1].text == gap
		oursLast, theirsLast := o[0].text == gap, t[0].text == gap
		switch {
		case oursFirst && (theirsFirst || theirsLast):
			out = slices.Concat(o[:len(o)-1], t)
			if !theirsFirst {
				out = slices.Concat(o, t[1:])
			}
		case oursLast && theirsFirst:
			out = slices.Concat(t, o[1:])
		case oursLast && theirsLast:
			out = slices.Concat(o, t[1:])
		default:
			continue
		}
		for i, side := range [][]splicePart{o, t} {
			for at := 1; at < len(side); at += 2 {
				both[i] = append(both[i], side[at].key)
			}
		}
		return sortImports(out), both, true
	}
	return nil, both, false
}

// spliceLostGap says that both sides removed one symbol beside a comment and do
// not hold the same comments now. No side shows then which gap the symbol left.
func spliceLostGap(base, ours, theirs []splicePart, gone map[string]bool) bool {
	holds := func(parts []splicePart, key string) bool {
		return slices.ContainsFunc(parts, func(p splicePart) bool { return p.key == key })
	}
	comments := func(parts []splicePart) (out []string) {
		for i := 0; i < len(parts); i += 2 {
			if text := strings.TrimSpace(parts[i].text); text != "" {
				out = append(out, text)
			}
		}
		return out
	}
	return len(comments(base)) > 0 && !slices.Equal(comments(ours), comments(theirs)) &&
		slices.ContainsFunc(base, func(p splicePart) bool {
			return gone[p.key] && !holds(ours, p.key) && !holds(theirs, p.key)
		})
}

// spliceDrop is parts without the keys, each with the gap before it or after
// it. It also returns the gap it dropped with each key.
func spliceDrop(parts []splicePart, keys map[string]bool, before bool) ([]splicePart, map[string]string) {
	out, dropped := slices.Clone(parts), map[string]string{}
	for i := 1; i < len(out); {
		if !keys[out[i].key] {
			i += 2
			continue
		}
		gap, from := out[i+1].text, i
		if before {
			gap, from = out[i-1].text, i-1
		}
		dropped[out[i].key] = gap
		out = slices.Delete(out, from, from+2)
	}
	return out, dropped
}

// sortImports sorts the imports that touch each other by path.
func sortImports(parts []splicePart) []splicePart {
	isImport := func(p splicePart) bool { return strings.HasPrefix(p.key, spliceImportKey) }
	for i := 1; i < len(parts); i += 2 {
		for at := i; at >= 3 && isImport(parts[at]) && isImport(parts[at-2]) && parts[at-1].text == "" && parts[at].key < parts[at-2].key; at -= 2 {
			parts[at], parts[at-2] = parts[at-2], parts[at]
		}
	}
	return parts
}

// spliceImport is one import with the bytes of its lines. name is "" when the
// import gives none.
type spliceImport struct {
	path, name string
	start, end int
}

// provides is the name the import most likely brings in: its own, or the last
// element of the path without a version or a go affix.
func (i spliceImport) provides() string {
	if i.name != "" {
		return i.name
	}
	elements := strings.Split(i.path, "/")
	name := elements[len(elements)-1]
	if module, version := i.module(); version == name && module != "" {
		name = elements[len(elements)-2]
	}
	name, _, _ = strings.Cut(name, ".")
	return strings.TrimSuffix(strings.TrimPrefix(name, "go-"), "-go")
}

// module is the path up to its major version, and that version. An import of a
// path without one gives "".
func (i spliceImport) module() (string, string) {
	elements := strings.Split(i.path, "/")
	for at, e := range elements {
		if at > 0 && len(e) > 1 && e[0] == 'v' && strings.Trim(e[1:], "0123456789") == "" {
			return strings.Join(elements[:at], "/"), e
		}
	}
	return "", ""
}

// spliceNames is what the checks on names read from one side.
type spliceNames struct {
	file    *ast.File
	imports []spliceImport
	// declared are the package level names, and Type.Method for a method.
	declared map[string]bool
	// free are the names no scope of this file declares, qualifiers those of
	// them used as X in X.Sel, and selected the names used as Sel.
	free, qualifiers, selected map[string]bool
	// signatures are the parameter and result types of each function and
	// Type.Method. uses counts, per declared name, the names its declaration
	// uses: a free one or a function of this file as itself, X.Sel as ".Sel".
	signatures map[string]string
	uses       map[string]map[string]int
}

// used counts the uses of a name in the whole file.
func (n *spliceNames) used(name string) (count int) {
	for _, uses := range n.uses {
		count += uses[name]
	}
	return count
}

// readSpliceNames returns nil when go/parser refuses src.
func readSpliceNames(src []byte) *spliceNames {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil
	}
	n := &spliceNames{file: file, declared: map[string]bool{}, free: map[string]bool{}, qualifiers: map[string]bool{}, selected: map[string]bool{}, signatures: map[string]string{}, uses: map[string]map[string]int{}}
	unresolved := map[*ast.Ident]bool{}
	for _, id := range file.Unresolved {
		unresolved[id] = true
		n.free[id.Name] = true
	}
	ast.Inspect(file, func(node ast.Node) bool {
		if s, ok := node.(*ast.SelectorExpr); ok {
			n.selected[s.Sel.Name] = true
			if x, ok := s.X.(*ast.Ident); ok && unresolved[x] {
				n.qualifiers[x.Name] = true
			}
		}
		return true
	})
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			name := d.Name.Name
			if d.Recv != nil && len(d.Recv.List) > 0 {
				name = receiverName(d.Recv.List[0].Type) + "." + name
			}
			n.declared[name] = true
			n.signatures[name] = spliceTypes(d.Type)
			n.countUses(name, d, unresolved)
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					n.declared[s.Name.Name] = true
					n.countUses(s.Name.Name, s, unresolved)
				case *ast.ValueSpec:
					for _, name := range s.Names {
						n.declared[name.Name] = true
					}
					n.countUses(s.Names[0].Name, s, unresolved)
				case *ast.ImportSpec:
					start, end := s.Pos(), s.End()
					if !d.Lparen.IsValid() {
						start = d.Pos()
						if d.Doc != nil {
							start = d.Doc.Pos()
						}
					} else if s.Doc != nil {
						start = s.Doc.Pos()
					}
					if s.Comment != nil {
						end = s.Comment.End()
					}
					i := spliceImport{path: strings.Trim(s.Path.Value, "\"`")}
					if s.Name != nil {
						i.name = s.Name.Name
					}
					i.start = bytes.LastIndexByte(src[:fset.Position(start).Offset], '\n') + 1
					i.end = len(src)
					if nl := bytes.IndexByte(src[fset.Position(end).Offset:], '\n'); nl >= 0 {
						i.end = fset.Position(end).Offset + nl + 1
					}
					n.imports = append(n.imports, i)
				}
			}
		}
	}
	return n
}

// countUses adds the names that node uses to the counts of the declaration in.
func (n *spliceNames) countUses(in string, node ast.Node, unresolved map[*ast.Ident]bool) {
	if n.uses[in] == nil {
		n.uses[in] = map[string]int{}
	}
	ast.Inspect(node, func(node ast.Node) bool {
		switch x := node.(type) {
		case *ast.SelectorExpr:
			n.uses[in]["."+x.Sel.Name]++
		case *ast.Ident:
			if unresolved[x] {
				n.uses[in][x.Name]++
			} else if x.Obj != nil && x.Obj.Kind == ast.Fun {
				if d, ok := x.Obj.Decl.(*ast.FuncDecl); !ok || d.Name != x {
					n.uses[in][x.Name]++
				}
			}
		}
		return true
	})
}

// spliceTypes is a signature without the names of its parameters.
func spliceTypes(f *ast.FuncType) string {
	var out strings.Builder
	for _, list := range []*ast.FieldList{f.TypeParams, f.Params, f.Results} {
		out.WriteString("(")
		if list != nil {
			for _, field := range list.List {
				for range max(1, len(field.Names)) {
					out.WriteString(types.ExprString(field.Type) + ",")
				}
			}
		}
		out.WriteString(")")
	}
	return out.String()
}

// spliceSignature finds a function whose signature one side changed where the
// result holds more uses of it than that side does.
func spliceSignature(files [3]*spliceNames, result *spliceNames) (string, bool) {
	for _, name := range slices.Sorted(maps.Keys(files[0].signatures)) {
		use := name
		if _, method, ok := strings.Cut(name, "."); ok {
			use = "." + method
		}
		for _, side := range files[1:] {
			signature, ok := side.signatures[name]
			if ok && signature != files[0].signatures[name] && result.used(use) > side.used(use) {
				return name, true
			}
		}
	}
	return "", false
}

// spliceImports finds an import of the result that the code or another import
// contradicts, where no side had that conflict itself.
func spliceImports(files [3]*spliceNames, result *spliceNames) (string, bool) {
	clash := func(n *spliceNames, a, b spliceImport) bool {
		return slices.ContainsFunc(n.imports, func(i spliceImport) bool { return i.path == a.path && i.name == a.name }) &&
			slices.ContainsFunc(n.imports, func(i spliceImport) bool { return i.path == b.path && i.name == b.name })
	}
	// One path under two names, two paths under one name, or one module at two
	// major versions.
	unfit := func(a, b spliceImport) bool {
		module, version := a.module()
		other, otherVersion := b.module()
		return (a.path == b.path) != (a.provides() == b.provides()) || module != "" && module == other && version != otherVersion
	}
	blank := func(i spliceImport) bool { return i.name == "_" || i.name == "." || i.path == "C" }
	provided := map[string]bool{}
	for at, i := range result.imports {
		if blank(i) {
			continue
		}
		name := i.provides()
		provided[name] = true
		for _, other := range result.imports[:at] {
			if !blank(other) && unfit(other, i) &&
				!slices.ContainsFunc(files[:], func(n *spliceNames) bool { return clash(n, other, i) }) {
				return i.path, true
			}
		}
		// Each side dropped another use of it, so nobody dropped the import.
		if !result.qualifiers[name] && slices.ContainsFunc(files[:], func(n *spliceNames) bool { return n.qualifiers[name] }) {
			return i.path, true
		}
	}
	for _, n := range files {
		for _, i := range n.imports {
			if name := i.provides(); !blank(i) && result.qualifiers[name] && !provided[name] && !result.declared[name] {
				return i.path, true
			}
		}
	}
	return "", false
}

// spliceRemoved finds a name one side removed that the other side's code in the
// result still uses, or a new method of a type the other side removed.
func spliceRemoved(files [3]*spliceNames, result *spliceNames) (string, bool) {
	for _, name := range slices.Sorted(maps.Keys(files[0].declared)) {
		if result.declared[name] {
			continue
		}
		_, method, isMethod := strings.Cut(name, ".")
		for _, side := range files[1:] {
			if side.declared[name] {
				continue
			}
			if isMethod {
				if result.selected[method] && !side.selected[method] {
					return name, true
				}
				continue
			}
			if result.free[name] && !side.free[name] {
				return name, true
			}
			for other := range result.declared {
				if strings.HasPrefix(other, name+".") && !side.declared[other] {
					return name, true
				}
			}
		}
	}
	// A name another file declares, which one side no longer uses though it kept
	// a declaration that did: most likely it has a new name.
	for _, name := range slices.Sorted(maps.Keys(files[0].free)) {
		if !result.free[name] || files[0].qualifiers[name] || types.Universe.Lookup(name) != nil {
			continue
		}
		for _, side := range files[1:] {
			if side.used(name) > 0 || side.free[name] {
				continue
			}
			for in, uses := range files[0].uses {
				if uses[name] > 0 && side.declared[in] {
					return name, true
				}
			}
		}
	}
	return "", false
}

// constantOrder finds a constant group that counts its members, by iota or by a
// repeated value, and holds one that each side added at one place.
func (n *spliceNames) constantOrder(contested [2][]string) (string, bool) {
	added := [2]map[string]bool{{}, {}}
	for i, keys := range contested {
		for _, key := range keys {
			for address := range strings.FieldsSeq(strings.TrimRight(key, "\x00")) {
				added[i][address[strings.LastIndex(address, ".")+1:]] = true
			}
		}
	}
	for _, decl := range n.file.Decls {
		d, ok := decl.(*ast.GenDecl)
		if !ok || d.Tok != token.CONST {
			continue
		}
		counts, first := false, [2]string{}
		for _, spec := range d.Specs {
			s := spec.(*ast.ValueSpec)
			counts = counts || len(s.Values) == 0
			for _, v := range s.Values {
				ast.Inspect(v, func(node ast.Node) bool {
					id, ok := node.(*ast.Ident)
					counts = counts || ok && id.Name == "iota"
					return true
				})
			}
			for i := range added {
				if first[i] == "" && added[i][s.Names[0].Name] {
					first[i] = s.Names[0].Name
				}
			}
		}
		if counts && first[0] != "" && first[1] != "" {
			return first[0], true
		}
	}
	return "", false
}
