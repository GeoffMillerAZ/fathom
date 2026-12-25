package view

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// OutlineOptions bounds an outline.
type OutlineOptions struct {
	// MaxNodes is the most nodes the outline holds. 0 (or below) means no limit.
	MaxNodes int
	// DocSpan is the docspan fact state of the file's dialect in the capability matrix (proven, partial,
	// ceiling, unmeasured or not-applicable), or "" when the caller has none. Only SkeletonText prints it, so
	// a doc=- on an unmeasured dialect reads as "not known" and not as "no doc".
	DocSpan string
}

// OutlineDoc is the shape of one file: its symbols nested by span containment. Every string is a field of the
// Result it came from, or the path the caller passed. The counts are those of the whole Result, not of what
// MaxNodes kept. Omitted is the number of nodes MaxNodes dropped.
type OutlineDoc struct {
	Path     string `json:"path"`
	Dialect  string `json:"dialect"`
	Language string `json:"language"`
	Level    string `json:"level"`
	Skipped  string `json:"skipped"`
	// Reason says why a plain YAML file has no key paths (PlainYAML), else it is omitted.
	Reason     string `json:"reason,omitempty"`
	Incomplete bool   `json:"incomplete"`
	// SyntaxErrorCount is the Result's count of places the grammar could not
	// fit, for a file for which UnfitSyntax holds (TypeScript, TSX or
	// JavaScript), and 0, omitted, for every other file (LX-53b). Above zero,
	// the listing and the nesting are what the reader read: they are no
	// statement that the file holds nothing else, and no statement of which
	// symbol is innermost. Incomplete stays the Result's own.
	SyntaxErrorCount int           `json:"syntax_error_count,omitempty"`
	Nodes            []OutlineNode `json:"nodes"`
	docSpan          string
	Symbols          int `json:"symbols"`
	References       int `json:"references"`
	Unresolved       int `json:"unresolved"`
	Facts            int `json:"facts"`
	Notes            int `json:"notes"`
	Omitted          int `json:"omitted"`
}

// OutlineNode is one symbol. SpanKnown is false when the symbol has no known span (EndLine is then not an end).
// Children are the symbols its span strictly holds, never null.
type OutlineNode struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Canonical string `json:"canonical"`
	Signature string `json:"signature"`
	Line      int    `json:"line"`
	EndLine   int    `json:"end_line"`
	// DocLine and DocEndLine are the symbol's doc span, omitted when none or unknown.
	DocLine    int           `json:"doc_line,omitempty"`
	DocEndLine int           `json:"doc_end_line,omitempty"`
	SpanKnown  bool          `json:"span_known"`
	Children   []OutlineNode `json:"children"`
}

// Outline nests the Result's symbols by span containment: a node is a child of the innermost known-span symbol
// whose span strictly holds its own (the lines differ), or whose span is the same and that owns it (outlineOwns).
// Symbols of one equal span that do not own each other are siblings. This differs from contain.go on equal spans:
// Enclosing and Touched keep their rule. A symbol without a known span is a top-level node with SpanKnown false.
// The input order of r.Symbols does not matter and r is not changed. An Incomplete or Skipped read still produces
// a document that says so.
func Outline(path string, r lang.Result, o OutlineOptions) OutlineDoc {
	d := OutlineDoc{
		Path: path, Dialect: r.Dialect, Language: r.Language, Level: r.Level, Skipped: r.Skipped, Incomplete: r.Incomplete,
		Symbols: len(r.Symbols), References: len(r.References), Unresolved: len(r.Unresolved), Facts: len(r.Facts), Notes: len(r.Notes),
		docSpan: o.DocSpan,
	}
	if UnfitSyntax(r) {
		d.SyntaxErrorCount = r.SyntaxErrorCount
	}
	syms := slices.Clone(r.Symbols)
	slices.SortFunc(syms, order)
	parents := outlineParentsOf(syms)
	kids := make([][]int, len(syms))
	var top []int
	for i, p := range parents {
		if p >= 0 {
			kids[p] = append(kids[p], i)
		} else {
			top = append(top, i)
		}
	}
	var build func(idx []int) []OutlineNode
	build = func(idx []int) []OutlineNode {
		out := make([]OutlineNode, 0, len(idx))
		for _, i := range idx {
			s := syms[i]
			out = append(out, OutlineNode{Key: s.Key, Name: s.Name, Kind: s.Kind, Canonical: s.Canonical, Signature: s.Signature,
				Line: s.Line, EndLine: s.EndLine, DocLine: s.DocLine, DocEndLine: s.DocEndLine, SpanKnown: known(s), Children: build(kids[i])})
		}
		return out
	}
	d.Nodes = build(top)
	if o.MaxNodes > 0 {
		d.Nodes, d.Omitted = limit(d.Nodes, o.MaxNodes)
	}
	return d
}

// outlineParentsOf gives, for each of syms (in listing order), the index of its parent, or -1.
func outlineParentsOf(syms []lang.Symbol) []int {
	// Owners go first among equal spans, whatever their keys: a module, then a Go type before its fields.
	walk := make([]int, len(syms))
	for i := range walk {
		walk[i] = i
	}
	slices.SortStableFunc(walk, func(a, b int) int {
		x, y := syms[a], syms[b]
		return cmp.Or(cmp.Compare(x.Line, y.Line), cmp.Compare(y.EndLine, x.EndLine), cmp.Compare(outlineRank(x), outlineRank(y)))
	})
	parents := make([]int, len(syms))
	// The stack holds known-span symbols whose spans hold the current one, outermost first. Symbols of one
	// span that do not own it stay on it, for later symbols strictly inside them.
	var stack []int
	for _, i := range walk {
		s := syms[i]
		parents[i] = -1
		if !known(s) {
			continue
		}
		for len(stack) > 0 && !covers(syms[stack[len(stack)-1]], s.Line, s.EndLine) {
			stack = stack[:len(stack)-1]
		}
		for _, j := range slices.Backward(stack) {
			if p := syms[j]; p.Line != s.Line || p.EndLine != s.EndLine || outlineOwns(p, s) {
				parents[i] = j
				break
			}
		}
		stack = append(stack, i)
	}
	return parents
}

// outlineOwns reports that child is a member of parent by their names: a module holds its file's symbols, a
// member's key starts with its owner's key and a dot, and a Go field (key "T.T.F" under "p.T") is named after
// its owner.
func outlineOwns(parent, child lang.Symbol) bool {
	if parent.Kind == "module" || parent.Canonical == "module" || strings.HasPrefix(child.Key, parent.Key+".") {
		return true
	}
	return child.Kind == "GoField" && strings.HasPrefix(parent.Kind, "Go") && strings.HasPrefix(child.Name, parent.Name+".")
}

func outlineRank(s lang.Symbol) int {
	switch {
	case s.Kind == "module" || s.Canonical == "module":
		return -1
	case s.Kind == "GoField":
		return strings.Count(s.Name, ".")
	}
	return 0
}

func countNodes(ns []OutlineNode) int {
	n := len(ns)
	for _, c := range ns {
		n += countNodes(c.Children)
	}
	return n
}

func depth(ns []OutlineNode) int {
	max := 0
	for _, n := range ns {
		if d := 1 + depth(n.Children); d > max {
			max = d
		}
	}
	return max
}

// cut returns ns with every node deeper than keep levels removed (keep 1 leaves the top level).
func cut(ns []OutlineNode, keep int) []OutlineNode {
	out := make([]OutlineNode, len(ns))
	for i, n := range ns {
		out[i] = n
		if keep <= 1 {
			out[i].Children = []OutlineNode{}
		} else {
			out[i].Children = cut(n.Children, keep-1)
		}
	}
	return out
}

// limit drops the deepest level, then the next, until at most max nodes remain. If the top level alone is over
// max, the first max top-level nodes are kept. It returns the kept nodes and how many were dropped.
func limit(ns []OutlineNode, max int) ([]OutlineNode, int) {
	total := countNodes(ns)
	if total <= max {
		return ns, 0
	}
	kept := ns
	for levels := depth(ns) - 1; levels >= 1; levels-- {
		kept = cut(ns, levels)
		if countNodes(kept) <= max {
			return kept, total - countNodes(kept)
		}
	}
	kept = cut(ns, 1)
	if len(kept) > max {
		kept = kept[:max]
	}
	return kept, total - len(kept)
}

// Text is the line-oriented form: a header, one line per node, two spaces of indent per depth, and a footer.
//
//	# <path> dialect=<d> level=<l>[ incomplete][ syntax_error_count=<n>][ skipped=<reason>]
//	<indent><line>-<end or ?> <canonical or kind> <name>[  <signature>]
//	# symbols=<n> references=<n> unresolved=<n> facts=<n> notes=<n>[ omitted=<n>]
//
// Every line ends with a newline. A string of the Result can span lines (a Go Signature keeps its raw newlines
// and tabs), so the text form writes each run of whitespace that holds a newline or CR as one space and drops such
// a run at either end of a string. A run without a newline is written as it is. Only Text does this: the nodes and
// the JSON form keep every string unchanged, so a node is always exactly one line and the outline holds one more
// line per node than it has nodes besides the header and the footer. syntax_error_count appears only when
// SyntaxErrorCount is above zero. The footer counts are those of the whole Result and omitted appears only when
// MaxNodes dropped nodes, so a truncated outline always says so on its last line.
func (d OutlineDoc) Text() string { return d.write(false) }

// SkeletonText is Text with each node's doc span: the node line reads
//
//	<indent><line>-<end or ?> doc=<doc line>-<doc end line>|doc=- <canonical or kind> <name>[  <signature>]
//
// doc=- means the symbol has no doc span or it is not known. The header ends with " docspan=<state>", and
// " docspan=unknown" when the caller gave no DocSpan state, so a doc=- is never read as "no doc" by default. The header and footer are Text's, so it has one line per node plus two.
// The doc span is positions only, never the text of a comment. A signature the reader cannot separate from an
// embedded comment is withheld: that is a signature of any dialect but Go holding "//", "/*", "#" or "--", except a
// Markdown heading chunk's level; every other signature is printed as read.
func (d OutlineDoc) SkeletonText() string { return d.write(true) }

func (d OutlineDoc) write(skeleton bool) string {
	var b strings.Builder
	b.WriteString("# " + oneLine(d.Path) + " dialect=" + oneLine(d.Dialect) + " level=" + oneLine(d.Level))
	if d.Incomplete {
		b.WriteString(" incomplete")
	}
	if d.SyntaxErrorCount > 0 {
		b.WriteString(" syntax_error_count=" + strconv.Itoa(d.SyntaxErrorCount))
	}
	if d.Skipped != "" {
		b.WriteString(" skipped=" + oneLine(d.Skipped))
	}
	if skeleton {
		st := d.docSpan
		if st == "" {
			st = "unknown"
		}
		b.WriteString(" docspan=" + oneLine(st))
	}
	b.WriteByte('\n')
	var write func(ns []OutlineNode, depth int)
	write = func(ns []OutlineNode, depth int) {
		for _, n := range ns {
			b.WriteString(strings.Repeat("  ", depth))
			b.WriteString(strconv.Itoa(n.Line) + "-")
			if n.SpanKnown {
				b.WriteString(strconv.Itoa(n.EndLine))
			} else {
				b.WriteByte('?')
			}
			if skeleton {
				if n.DocLine > 0 && n.DocEndLine >= n.DocLine {
					b.WriteString(" doc=" + strconv.Itoa(n.DocLine) + "-" + strconv.Itoa(n.DocEndLine))
				} else {
					b.WriteString(" doc=-")
				}
			}
			label := n.Canonical
			if label == "" {
				label = n.Kind
			}
			name := n.Name
			if skeleton && nameHasComment(d.Dialect, n.Kind, name) {
				name = "" // positions only: a comment inside the name cannot be separated from it
			}
			b.WriteString(" " + oneLine(label) + " " + oneLine(name))
			sig := oneLine(n.Signature)
			if skeleton && signatureHasComment(d.Dialect, n.Kind, n.Signature) {
				sig = "" // positions only: a comment inside the signature cannot be separated from it
			}
			if sig != "" {
				b.WriteString("  " + sig)
			}
			b.WriteByte('\n')
			write(n.Children, depth+1)
		}
	}
	write(d.Nodes, 0)
	b.WriteString("# symbols=" + strconv.Itoa(d.Symbols) + " references=" + strconv.Itoa(d.References) +
		" unresolved=" + strconv.Itoa(d.Unresolved) + " facts=" + strconv.Itoa(d.Facts) + " notes=" + strconv.Itoa(d.Notes))
	if d.Omitted > 0 {
		b.WriteString(" omitted=" + strconv.Itoa(d.Omitted))
	}
	b.WriteByte('\n')
	return b.String()
}

// nameHasComment reports whether a symbol name of dialect may carry comment text the reader cannot separate from
// it. A Markdown heading is read as written, so an inline HTML comment ("## Title <!-- note -->") or an MDX one
// ("## Title {/* note */}") is part of the DocChunk's name. No other dialect's name is source text with a comment in it.
func nameHasComment(dialect, kind, name string) bool {
	return dialect == "markdown" && kind == "DocChunk" && (strings.Contains(name, "<!--") || strings.Contains(name, "/*"))
}

// signatureHasComment reports whether a signature of dialect may carry comment text the reader cannot separate
// from it. The Go reader rebuilds a signature from the syntax tree, so it never does. Every other dialect keeps the
// source text of the signature, so a comment between parameters comes with it: a signature holding a comment marker
// ("//", "/*", "#" or "--") is taken to carry one, and a marker inside a string literal is withheld too. A Markdown
// DocChunk is exempt: its signature is the heading level (h1..h6), not source text that can hold a comment.
func signatureHasComment(dialect, kind, sig string) bool {
	if dialect == "go" || (dialect == "markdown" && kind == "DocChunk") {
		return false
	}
	for _, m := range []string{"//", "/*", "#", "--"} {
		if strings.Contains(sig, m) {
			return true
		}
	}
	return false
}

// oneLine returns s with every run of whitespace that holds a newline or CR written as one space, and such a run
// at the start or end of s dropped. Other whitespace is unchanged.
func oneLine(s string) string {
	if !strings.ContainsAny(s, "\n\r") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		if !isSpace(s[i]) {
			b.WriteByte(s[i])
			i++
			continue
		}
		j, nl := i, false
		for j < len(s) && isSpace(s[j]) {
			nl = nl || s[j] == '\n' || s[j] == '\r'
			j++
		}
		switch {
		case !nl:
			b.WriteString(s[i:j])
		case i > 0 && j < len(s):
			b.WriteByte(' ')
		}
		i = j
	}
	return b.String()
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}
