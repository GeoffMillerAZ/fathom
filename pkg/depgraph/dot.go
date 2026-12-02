package depgraph

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// dotQuote quotes s as a DOT string, injectively. Bytes of 0x80 and above pass
// through unchanged (invalid UTF-8 stays distinct). Newline becomes \n and
// every other C0 control byte becomes \xHH, which cannot collide with input
// because a literal backslash is always doubled.
func dotQuote(s string) string {
	const hex = "0123456789abcdef"
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c == '\n':
			b.WriteString(`\n`)
		case c < 0x20 || c == 0x7f:
			b.WriteString(`\x`)
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&15])
		default:
			b.WriteByte(c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// WriteDOT renders a Reach as Graphviz DOT, deterministically. A leading
// comment carries completeness and depth_cut so the lower bound survives in the picture.
// Seeds (depth 0) get a double border. Stoppers inside the node set are drawn
// dashed with their stop codes as tooltip. Arcs are labelled kind:line, with
// parallel arcs of one kind collapsed to the first. Stoppers outside the node
// set (reverse closures) are counted in the comment but not drawn.
func WriteDOT(w io.Writer, r Reach) error { return WriteDOTLabeled(w, r, nil) }

// WriteDOTLabeled is WriteDOT with display labels: labels maps a node ID to the
// text drawn for it (for example path, path#key or eco:name). IDs without an
// entry are drawn as themselves. Node identity in the DOT stays the ID.
func WriteDOTLabeled(w io.Writer, r Reach, labels map[string]string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "// complete=%t stoppers=%d depth_cut=%t\n", r.Complete, len(r.Stoppers), r.DepthCut)
	b.WriteString("digraph closure {\n")
	stops := make(map[string][]Stop, len(r.Stoppers))
	for _, s := range r.Stoppers {
		stops[s.ID] = s.Stops
	}
	nodes := append([]Reached(nil), r.Nodes...)
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	for _, n := range nodes {
		q := dotQuote(n.ID)
		text := n.ID
		if l, ok := labels[n.ID]; ok {
			text = l
		}
		attrs := []string{"label=" + dotQuote(text)}
		if n.Depth == 0 {
			attrs = append(attrs, "peripheries=2")
		}
		if st, ok := stops[n.ID]; ok {
			codes := make([]string, len(st))
			for i, s := range st {
				codes[i] = s.Code
			}
			attrs = append(attrs, "style=dashed", "tooltip="+dotQuote(strings.Join(codes, ",")))
		}
		fmt.Fprintf(&b, "  %s [%s];\n", q, strings.Join(attrs, ", "))
	}
	arcs := append([]Arc(nil), r.Arcs...)
	sort.Slice(arcs, func(i, j int) bool {
		x, y := arcs[i], arcs[j]
		if x.From != y.From {
			return x.From < y.From
		}
		if x.To != y.To {
			return x.To < y.To
		}
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		return x.Line < y.Line
	})
	for i, a := range arcs {
		if i > 0 && arcs[i-1].From == a.From && arcs[i-1].To == a.To && arcs[i-1].Kind == a.Kind {
			continue
		}
		label := a.Kind
		if a.Line > 0 {
			label = fmt.Sprintf("%s:%d", a.Kind, a.Line)
		}
		fmt.Fprintf(&b, "  %s -> %s [label=%s];\n", dotQuote(a.From), dotQuote(a.To), dotQuote(label))
	}
	b.WriteString("}\n")
	_, err := io.WriteString(w, b.String())
	return err
}
