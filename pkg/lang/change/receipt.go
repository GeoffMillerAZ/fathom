package change

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The Answer values of a Receipt.
const (
	ReceiptInside  = "inside"
	ReceiptOutside = "outside"
	ReceiptUnknown = "unknown"
)

// The Kind values of a ReceiptRegion.
const (
	ReceiptSymbol = "symbol"
	ReceiptGap    = "gap"
	// ReceiptFile is the file itself: its mode, its kind, or bytes no region stands for.
	ReceiptFile = "file"
)

// The Change values of a ReceiptRegion, with view.DeltaAdded, view.DeltaRemoved and view.DeltaChanged.
const (
	ReceiptMode  = "mode"
	ReceiptMoved = "moved"
)

// ReceiptSpan is the bytes Start to End of one side of a file, End excluded.
type ReceiptSpan struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// ReceiptRegion is one region whose bytes differ, or one that moved. Addresses names it: PATH#KEY for a symbol,
// PATH##NAME for a gap and PATH for a file. Several addresses share one region when whole lines cannot separate
// them, and each must be declared.
type ReceiptRegion struct {
	Path      string        `json:"path"`
	Kind      string        `json:"kind"`
	Addresses []string      `json:"addresses"`
	Change    string        `json:"change"`
	Declared  bool          `json:"declared"`
	OldBytes  int           `json:"old_bytes"`
	NewBytes  int           `json:"new_bytes"`
	Old       []ReceiptSpan `json:"old"`
	New       []ReceiptSpan `json:"new"`
}

// ReceiptGapReason is something the answer could not read. Path is "." for a whole tree.
type ReceiptGapReason struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Receipt says whether an edit stayed inside what it declared. Regions holds every region whose bytes differ,
// Moved the regions whose equal bytes changed their order in their file. Neither changes order between reruns and
// no list is nil.
type Receipt struct {
	Answer  string             `json:"answer"`
	Unknown []ReceiptGapReason `json:"unknown"`
	Regions []ReceiptRegion    `json:"regions"`
	Moved   []ReceiptRegion    `json:"moved"`
}

// UnreadReceipt is the receipt of an edit whose new side was never built.
func UnreadReceipt(reason string) Receipt {
	return Receipt{Answer: ReceiptUnknown, Unknown: []ReceiptGapReason{{Path: ".", Reason: reason}}, Regions: []ReceiptRegion{}, Moved: []ReceiptRegion{}}
}

type receiptDeclared struct {
	files, symbols, gaps map[string]bool
}

func parseDeclared(addresses []string) (receiptDeclared, error) {
	d := receiptDeclared{files: map[string]bool{}, symbols: map[string]bool{}, gaps: map[string]bool{}}
	unescape := strings.NewReplacer("%25", "%", "%23", "#")
	for i, a := range addresses {
		file, rest, hashed := strings.Cut(a, "#")
		ok := fs.ValidPath(unescape.Replace(file)) && unescape.Replace(file) != "."
		switch {
		case !hashed:
			d.files[unescape.Replace(file)] = true
		case strings.HasPrefix(rest, "#"):
			ok = ok && len(rest) > 1 && !strings.Contains(rest[1:], "#")
			d.gaps[a] = true
		default:
			_, err := view.AddressPath(a)
			ok = ok && err == nil
			d.symbols[a] = true
		}
		if !ok {
			return d, fmt.Errorf("declared address %d is not PATH, PATH#KEY or PATH##GAP", i+1)
		}
	}
	return d, nil
}

// receiptChunk is one region of one side. ids holds, for each name of the region, the addresses that declare it.
type receiptChunk struct {
	kind  string
	span  ReceiptSpan
	bytes []byte
	ids   [][]string
}

func (c receiptChunk) addresses() []string {
	out := make([]string, len(c.ids))
	for i, id := range c.ids {
		out[i] = id[0]
	}
	return out
}

func gapAddress(path, name string) string {
	esc := strings.NewReplacer("%", "%25", "#", "%23")
	return esc.Replace(path) + "##" + esc.Replace(name)
}

// receiptLanguages holds the segment dialects a receipt answers for. Python and TypeScript missed the bar of
// LP2-53c, so their changed files read unknown.
var receiptLanguages = map[string]bool{"go": true, "markdown": true}

// receiptSide is the regions of one side of one file: symbol regions by the names they hold, gaps by name.
type receiptSide struct {
	symbols, gaps map[string][]receiptChunk
}

// readReceiptSide segments src. The reason is why it could not.
func readReceiptSide(ctx context.Context, reader *lang.Reader, name string, src []byte) (receiptSide, string) {
	side := receiptSide{symbols: map[string][]receiptChunk{}, gaps: map[string][]receiptChunk{}}
	result, err := reader.Extract(ctx, lang.File{Path: name, Src: src})
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return side, "time-limit"
	}
	if err != nil || !view.SegmentAdmits(result.Dialect) {
		return side, "no-segment-reader"
	}
	if !receiptLanguages[result.Dialect] {
		return side, "language-not-admitted"
	}
	seg := view.SegmentFile(name, src, result)
	if seg.Status != view.SegmentComplete {
		return side, "segment-" + seg.Reasons[0]
	}
	full := lang.SymbolAddresses(name, result.Symbols)
	keys := map[string]int{}
	for _, s := range result.Symbols {
		keys[s.Key]++
	}
	line, at := 1, 0
	for _, r := range seg.Regions {
		first := line + bytes.Count(src[at:r.Start], []byte("\n"))
		last := first + bytes.Count(src[r.Start:r.End], []byte("\n")) - 1
		if src[r.End-1] != '\n' {
			last++
		}
		line, at = first, r.Start
		c := receiptChunk{kind: ReceiptGap, span: ReceiptSpan{r.Start, r.End}, bytes: src[r.Start:r.End]}
		if r.Kind == view.RegionSymbol {
			c.kind = ReceiptSymbol
		}
		names := append([]string{r.Name}, r.Also...)
		for _, n := range names {
			if c.kind == ReceiptGap {
				// A container's own text is declared by the gap or by the container.
				id := []string{gapAddress(name, n)}
				for i, s := range result.Symbols {
					if s.Name == n {
						id = append(id, lang.FormatSymbolAddress(name, s.Key, ""), full[i])
					}
				}
				c.ids = append(c.ids, id)
				continue
			}
			for i, s := range result.Symbols {
				begin := s.Line
				if s.DocLine > 0 && s.DocLine < begin {
					begin = s.DocLine
				}
				if s.Name != n || begin > last || max(s.EndLine, s.Line) < first {
					continue
				}
				id := []string{lang.FormatSymbolAddress(name, s.Key, ""), full[i]}
				if keys[s.Key] > 1 {
					id[0], id[1] = id[1], id[0]
				}
				c.ids = append(c.ids, id)
			}
		}
		if len(c.ids) == 0 {
			return side, "unaddressed-region"
		}
		units := side.symbols
		if c.kind == ReceiptGap {
			units = side.gaps
		}
		key := strings.Join(names, "\x00")
		units[key] = append(units[key], c)
	}
	return side, ""
}

func (d receiptDeclared) covers(file string, c receiptChunk) bool {
	if d.files[file] {
		return true
	}
	for _, id := range c.ids {
		if !slices.ContainsFunc(id, func(a string) bool { return d.symbols[a] || d.gaps[a] }) {
			return false
		}
	}
	return true
}

func receiptRegion(file, change string, d receiptDeclared, old, new []receiptChunk) ReceiptRegion {
	out := ReceiptRegion{Path: file, Change: change, Declared: true, Old: []ReceiptSpan{}, New: []ReceiptSpan{}, Addresses: []string{}}
	for _, c := range old {
		out.Old, out.OldBytes = append(out.Old, c.span), out.OldBytes+len(c.bytes)
	}
	for _, c := range new {
		out.New, out.NewBytes = append(out.New, c.span), out.NewBytes+len(c.bytes)
	}
	for _, c := range slices.Concat(old, new) {
		out.Kind = c.kind
		out.Declared = out.Declared && d.covers(file, c)
		out.Addresses = append(out.Addresses, c.addresses()...)
	}
	slices.Sort(out.Addresses)
	out.Addresses = slices.Compact(out.Addresses)
	return out
}

// crossed marks the pairs, given in old order, whose order against another pair differs on the two sides. Of two
// symbols that swapped, neither is the one that moved, so both are marked.
func crossed(pairs [][2]receiptChunk) []bool {
	out := make([]bool, len(pairs))
	latest := -1
	for i, p := range pairs {
		out[i] = p[1].span.Start < latest
		latest = max(latest, p[1].span.Start)
	}
	earliest := math.MaxInt
	for i := len(pairs) - 1; i >= 0; i-- {
		out[i] = out[i] || pairs[i][1].span.Start > earliest
		earliest = min(earliest, pairs[i][1].span.Start)
	}
	return out
}

// maxAligned bounds the table of inFileOrder. A larger middle keeps only its equal ends.
const maxAligned = 4 << 20

// inFileOrder aligns the regions of two sides of a file, names and bytes equal, by their longest common
// subsequence. It maps the start of an old region to the start of its new one.
func inFileOrder(old, new receiptSide) map[int]int {
	type unit struct {
		key   string
		start int
	}
	list := func(side receiptSide) (out []unit) {
		for _, units := range []map[string][]receiptChunk{side.symbols, side.gaps} {
			// Addresses count copies, so the names stand for a region here.
			for names, chunks := range units {
				for _, c := range chunks {
					out = append(out, unit{c.kind + "\x00" + names + "\x00" + string(c.bytes), c.span.Start})
				}
			}
		}
		slices.SortFunc(out, func(a, b unit) int { return cmp.Compare(a.start, b.start) })
		return out
	}
	a, b := list(old), list(new)
	// A region only one side holds matches nothing, and left in place it would sway a tie.
	only := func(units, other []unit) []unit {
		held := map[string]bool{}
		for _, u := range other {
			held[u.key] = true
		}
		return slices.DeleteFunc(slices.Clone(units), func(u unit) bool { return !held[u.key] })
	}
	a, b = only(a, b), only(b, a)
	out := map[int]int{}
	for len(a) > 0 && len(b) > 0 && a[0].key == b[0].key {
		out[a[0].start] = b[0].start
		a, b = a[1:], b[1:]
	}
	for len(a) > 0 && len(b) > 0 && a[len(a)-1].key == b[len(b)-1].key {
		out[a[len(a)-1].start] = b[len(b)-1].start
		a, b = a[:len(a)-1], b[:len(b)-1]
	}
	width := len(b) + 1
	if (len(a)+1)*width > maxAligned {
		return out
	}
	// best[i*width+j] is the length of the longest common subsequence of a[i:] and b[j:].
	best := make([]int32, (len(a)+1)*width)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			best[i*width+j] = max(best[(i+1)*width+j], best[i*width+j+1])
			if a[i].key == b[j].key {
				best[i*width+j] = max(best[i*width+j], best[(i+1)*width+j+1]+1)
			}
		}
	}
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i].key == b[j].key && best[i*width+j] == best[(i+1)*width+j+1]+1:
			out[a[i].start] = b[j].start
			i, j = i+1, j+1
		case best[(i+1)*width+j] >= best[i*width+j+1]:
			i++
		default:
			j++
		}
	}
	return out
}

// compareSides reports the regions of one file that differ and those that moved.
func (out *Receipt) compareSides(file string, d receiptDeclared, old, new receiptSide) {
	keys := func(a, b map[string][]receiptChunk) []string {
		var all []string
		for k := range a {
			all = append(all, k)
		}
		for k := range b {
			all = append(all, k)
		}
		slices.Sort(all)
		return slices.Compact(all)
	}
	var equal [][2]receiptChunk
	var gone, come []receiptChunk // chunks with no equal chunk of the same names
	kept := inFileOrder(old, new)
	for _, k := range keys(old.symbols, new.symbols) {
		left, right := []receiptChunk{}, slices.Clone(new.symbols[k])
		// Equal symbols pair along the file first, so that of two copies the one that left is reported.
		var rest []receiptChunk
		for _, c := range old.symbols[k] {
			to, ok := kept[c.span.Start]
			i := slices.IndexFunc(right, func(n receiptChunk) bool { return ok && n.span.Start == to })
			if i < 0 {
				rest = append(rest, c)
				continue
			}
			equal = append(equal, [2]receiptChunk{c, right[i]})
			right = slices.Delete(right, i, i+1)
		}
		for _, c := range rest {
			i := slices.IndexFunc(right, func(n receiptChunk) bool { return bytes.Equal(n.bytes, c.bytes) })
			if i < 0 {
				left = append(left, c)
				continue
			}
			equal = append(equal, [2]receiptChunk{c, right[i]})
			right = slices.Delete(right, i, i+1)
		}
		gone, come = append(gone, left...), append(come, right...)
		for i := range max(len(left), len(right)) {
			switch {
			case i >= len(left):
				out.Regions = append(out.Regions, receiptRegion(file, view.DeltaAdded, d, nil, right[i:i+1]))
			case i >= len(right):
				out.Regions = append(out.Regions, receiptRegion(file, view.DeltaRemoved, d, left[i:i+1], nil))
			default:
				out.Regions = append(out.Regions, receiptRegion(file, view.DeltaChanged, d, left[i:i+1], right[i:i+1]))
			}
		}
	}
	// Equal bytes under another name, as a renamed type leaves its fields, hold their place too. A symbol that
	// crossed them moved. Their own regions are already listed.
	anchors := map[int]bool{}
	for _, c := range gone {
		if i := slices.IndexFunc(come, func(n receiptChunk) bool { return bytes.Equal(n.bytes, c.bytes) }); i >= 0 {
			anchors[c.span.Start] = true
			equal = append(equal, [2]receiptChunk{c, come[i]})
			come = slices.Delete(slices.Clone(come), i, i+1)
		}
	}
	slices.SortFunc(equal, func(a, b [2]receiptChunk) int { return cmp.Compare(a[0].span.Start, b[0].span.Start) })
	for i, move := range crossed(equal) {
		if move && !anchors[equal[i][0].span.Start] {
			out.Moved = append(out.Moved, receiptRegion(file, ReceiptMoved, d, []receiptChunk{equal[i][0]}, []receiptChunk{equal[i][1]}))
		}
	}
	joined := func(chunks []receiptChunk) []byte {
		var all []byte
		for _, c := range chunks {
			all = append(all, c.bytes...)
		}
		return all
	}
	// before counts the paired symbols that stand ahead of a gap on one side. A swap of two keeps the count of
	// the gaps around it.
	before := func(side int, c receiptChunk) (n int) {
		for _, p := range equal {
			if p[side].span.Start < c.span.Start {
				n++
			}
		}
		return n
	}
	for _, k := range keys(old.gaps, new.gaps) {
		a, b := old.gaps[k], new.gaps[k]
		switch {
		case len(a) == 0:
			out.Regions = append(out.Regions, receiptRegion(file, view.DeltaAdded, d, nil, b))
		case len(b) == 0:
			out.Regions = append(out.Regions, receiptRegion(file, view.DeltaRemoved, d, a, nil))
		case !bytes.Equal(joined(a), joined(b)):
			out.Regions = append(out.Regions, receiptRegion(file, view.DeltaChanged, d, a, b))
		case !slices.EqualFunc(a, b, func(x, y receiptChunk) bool { return bytes.Equal(x.bytes, y.bytes) }):
			out.Moved = append(out.Moved, receiptRegion(file, ReceiptMoved, d, a, b))
		default:
			var from, to []receiptChunk
			for i := range a {
				if before(0, a[i]) != before(1, b[i]) {
					from, to = append(from, a[i]), append(to, b[i])
				}
			}
			if len(from) > 0 {
				out.Moved = append(out.Moved, receiptRegion(file, ReceiptMoved, d, from, to))
			}
		}
	}
}

// file reads one path the trees differ in. An identity is nil on the side that does not hold the path.
func (out *Receipt) file(ctx context.Context, reader *lang.Reader, d receiptDeclared, name string, oldFS, newFS fs.FS, oldID, newID *view.FileIdentity) {
	address := strings.NewReplacer("%", "%25", "#", "%23").Replace(name)
	whole := func(change string, declared bool) {
		out.Regions = append(out.Regions, ReceiptRegion{Path: name, Kind: ReceiptFile, Addresses: []string{address}, Change: change, Declared: declared, Old: []ReceiptSpan{}, New: []ReceiptSpan{}})
	}
	unread := func(reason string) {
		if d.files[name] {
			change := view.DeltaChanged
			switch {
			case oldID == nil:
				change = view.DeltaAdded
			case newID == nil:
				change = view.DeltaRemoved
			}
			whole(change, true)
			return
		}
		out.Unknown = append(out.Unknown, ReceiptGapReason{Path: name, Reason: reason})
	}
	if oldID != nil && newID != nil {
		if oldID.Executable != newID.Executable {
			whole(ReceiptMode, d.files[name])
		}
		if oldID.Kind == newID.Kind && oldID.SHA256 == newID.SHA256 {
			return
		}
	}
	var sides [2]receiptSide
	for i, side := range []struct {
		id   *view.FileIdentity
		fsys fs.FS
	}{{oldID, oldFS}, {newID, newFS}} {
		if side.id == nil {
			continue
		}
		if side.id.Kind == "link" {
			unread("no-segment-reader")
			return
		}
		src, err := fs.ReadFile(side.fsys, name)
		if err != nil {
			unread("unreadable")
			return
		}
		var reason string
		if sides[i], reason = readReceiptSide(ctx, reader, name, src); reason != "" {
			unread(reason)
			return
		}
	}
	before := len(out.Regions) + len(out.Moved)
	out.compareSides(name, d, sides[0], sides[1])
	switch {
	case len(out.Regions)+len(out.Moved) > before:
	case oldID == nil:
		whole(view.DeltaAdded, d.files[name])
	case newID == nil:
		whole(view.DeltaRemoved, d.files[name])
	}
}

// receiptMaxCompare bounds the bytes of one file sameBytes reads.
const receiptMaxCompare = 1 << 30

// sameBytes reports that a file too large for the delta has the same mode and bytes on both sides. False also
// means it could not tell.
func sameBytes(ctx context.Context, oldFS, newFS fs.FS, name string) bool {
	var sums [2][sha256.Size]byte
	var modes [2]fs.FileMode
	for i, fsys := range []fs.FS{oldFS, newFS} {
		info, err := fs.Lstat(fsys, name)
		if err != nil || !info.Mode().IsRegular() || info.Size() > receiptMaxCompare || ctx.Err() != nil {
			return false
		}
		f, err := fsys.Open(name)
		if err != nil {
			return false
		}
		hash := sha256.New()
		n, err := io.Copy(hash, io.LimitReader(f, receiptMaxCompare+1))
		f.Close()
		if err != nil || n != info.Size() {
			return false
		}
		sums[i], modes[i] = [sha256.Size]byte(hash.Sum(nil)), info.Mode()&0o111
	}
	return sums[0] == sums[1] && (modes[0] == 0) == (modes[1] == 0)
}

// ReadReceipt compares two trees and says whether every byte that differs stands in a declared address, provisional.
// An address is PATH for a whole file, PATH#KEY[~DISAMBIGUATOR] for a symbol and PATH##NAME for a gap, spelled as
// lang.FormatSymbolAddress spells them. PATH#KEY names every symbol of that key in the file. Regions are
// view.SegmentFile of each side, paired by symbol and by gap name. An undeclared region makes the answer outside.
// With none, anything unread makes it unknown. A changed file with no segment reader is unread unless it is
// declared whole, and only a whole file declaration covers a mode change. A Python or TypeScript file is read the
// same way: unknown unless it is declared whole. The error is a malformed address.
func ReadReceipt(ctx context.Context, reader *lang.Reader, oldFS, newFS fs.FS, declared []string, opts view.TreeOptions) (Receipt, error) {
	d, err := parseDeclared(declared)
	if err != nil {
		return Receipt{}, err
	}
	out := Receipt{Unknown: []ReceiptGapReason{}, Regions: []ReceiptRegion{}, Moved: []ReceiptRegion{}}
	delta := view.TreeDelta(ctx, oldFS, newFS, view.DeltaOptions{Tree: opts})
	for _, root := range []view.DeltaRoot{delta.Old, delta.New} {
		if root.Refused != "" {
			out.Unknown = append(out.Unknown, ReceiptGapReason{Path: ".", Reason: root.Refused})
		}
		for _, s := range root.Skipped {
			// A .git directly under the root is not tree content.
			if s.Path != ".git" {
				out.Unknown = append(out.Unknown, ReceiptGapReason{Path: s.Path, Reason: s.Reason})
			}
		}
	}
	for _, r := range delta.Residuals {
		if r.Reason == view.ResidualOversize && r.Side == "both" && sameBytes(ctx, oldFS, newFS, r.Path) {
			continue
		}
		out.Unknown = append(out.Unknown, ReceiptGapReason{Path: r.Path, Reason: r.Reason})
	}
	for _, e := range delta.Entries {
		out.file(ctx, reader, d, e.Path, oldFS, newFS, e.Old, e.New)
	}
	for _, m := range delta.Moves {
		out.file(ctx, reader, d, m.From, oldFS, newFS, &m.Identity, nil)
		out.file(ctx, reader, d, m.To, oldFS, newFS, nil, &m.Identity)
	}
	order := func(a, b ReceiptRegion) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Kind, b.Kind), slices.Compare(a.Addresses, b.Addresses))
	}
	slices.SortStableFunc(out.Regions, order)
	slices.SortStableFunc(out.Moved, order)
	slices.SortFunc(out.Unknown, func(a, b ReceiptGapReason) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	out.Unknown = slices.Compact(out.Unknown)
	out.Answer = ReceiptInside
	if len(out.Unknown) > 0 {
		out.Answer = ReceiptUnknown
	}
	if slices.ContainsFunc(out.Regions, func(r ReceiptRegion) bool { return !r.Declared }) {
		out.Answer = ReceiptOutside
	}
	return out, nil
}
