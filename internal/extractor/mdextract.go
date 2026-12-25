package extractor

import (
	"bytes"
	"fmt"
	"html"
	"net/url"
	"path"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	goldast "github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// MarkdownExtractor implements Extractor and DocResulter for Markdown (.md,
// .mdx) files (LB-Q-markdown, the native markdown dialect). It uses
// goldmark to parse headings; because goldmark is code-fence-aware, a "#"
// inside a fenced code block is NOT treated as a heading (unlike the former
// regex approach). One KindDocChunk is emitted per heading. Tier is
// TierDocClaimed (documentation, not code).
type MarkdownExtractor struct{}

var (
	_ Extractor   = (*MarkdownExtractor)(nil)
	_ DocResulter = (*MarkdownExtractor)(nil)
)

const (
	// MarkdownAnchorStrategy resolves a link's fragment to the heading of the
	// target file whose slug it is (fusion's doc-xref pass, docxref.go).
	MarkdownAnchorStrategy = "md-anchor"
	// mdLinkEdge is a link to another Markdown file (a file-level reference,
	// strategy repo-path); mdAnchorEdge the same link's fragment, resolved to
	// a heading.
	mdLinkEdge   = "link"
	mdAnchorEdge = "link_anchor"
)

// NewMarkdownExtractor returns a new MarkdownExtractor.
func NewMarkdownExtractor() *MarkdownExtractor { return &MarkdownExtractor{} }

// Extract parses Markdown source bytes and returns one SymbolNode per
// heading. Each node's EndLine is the line immediately before the next
// heading (or EOF for the last heading in the file) — a real section
// extent, not a heading-relative guess (T5-5, docs/plans/trust-and-
// tokenomics.md: the T08 class was a downstream tool computing "line 20" by
// arithmetic off an L18 heading when the truth was L29; carrying the real
// end line here lets a caller — e.g. read_source over [Line, EndLine] — pin
// the section's actual line numbers instead).
func (m *MarkdownExtractor) Extract(service, relPath string, src []byte) ([]core.SymbolNode, error) {
	r, err := m.ExtractDoc(service, relPath, src)
	return r.Nodes, err
}

// ExtractDoc implements DocResulter: the headings Extract returns, the first
// heading as the file's root entity, and a cross-file reference for every
// relative link to another Markdown file (the section holding the link is the
// origin) and for its fragment.
func (m *MarkdownExtractor) ExtractDoc(service, relPath string, src []byte) (DocResult, error) {
	return extractMarkdownDoc(service, relPath, src, false)
}

// ExtractDoorDoc adds exact section spans and fingerprints for the standalone reader.
func (m *MarkdownExtractor) ExtractDoorDoc(service, relPath string, src []byte) (DocResult, error) {
	return extractMarkdownDoc(service, relPath, src, true)
}

func extractMarkdownDoc(service, relPath string, src []byte, door bool) (DocResult, error) {
	pkg := pkgFromPath(relPath)
	raw := src
	var fingerprintLines []markdownFingerprintLine
	if door {
		fingerprintLines = markdownFingerprintLines(relPath, raw)
	}
	var nodes []core.SymbolNode

	// LP2-156: the reference parser drops a leading byte order mark.
	if door {
		src = bytes.TrimPrefix(src, []byte("\ufeff"))
	}

	src = blankFrontMatter(src)
	// The parser goldmark.New builds, noting the lines a paragraph starts on
	// once the link reference definitions above it are gone.
	afterDefinition := map[int]bool{}
	doc := parser.NewParser(
		parser.WithBlockParsers(parser.DefaultBlockParsers()...),
		parser.WithInlineParsers(parser.DefaultInlineParsers()...),
		parser.WithParagraphTransformers(util.Prioritized(mdDefinitionRecorder{parser.LinkReferenceParagraphTransformer, afterDefinition}, 100)),
	).Parse(text.NewReader(src))

	var links []mdLink
	emptyHeading := false
	// For each setext heading, by its first line: the line of its underline.
	setextEnd := map[int]int{}
	// LX-74f: the lines of container headings and the marker lines of the
	// lists that hold a heading, for markdownContainerWithheld.
	containerLines := map[int]bool{}
	var headingLists []int
	goldast.Walk(doc, func(n goldast.Node, entering bool) (goldast.WalkStatus, error) {
		if !entering {
			return goldast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *goldast.Link:
			links = append(links, mdLink{dest: string(v.Destination), line: mdNodeLine(src, v)})
			return goldast.WalkContinue, nil
		case *goldast.HTMLBlock:
			inComment := false
			for i := 0; i < v.Lines().Len(); i++ {
				seg := v.Lines().At(i)
				var text []byte
				text, inComment = mdMaskComments(seg.Value(src), inComment)
				links = mdHTMLLinks(links, src, seg.Start, text)
			}
			return goldast.WalkContinue, nil
		case *goldast.RawHTML:
			inComment := false
			for i := 0; i < v.Segments.Len(); i++ {
				seg := v.Segments.At(i)
				var text []byte
				text, inComment = mdMaskComments(seg.Value(src), inComment)
				links = mdHTMLLinks(links, src, seg.Start, text)
			}
			return goldast.WalkContinue, nil
		}
		h, ok := n.(*goldast.Heading)
		if !ok {
			return goldast.WalkContinue, nil
		}

		// The heading's text as written (inline code, emphasis and link
		// markup kept, a setext heading's lines joined), the way ctags names
		// it: a Text-only walk dropped a code span and everything in it.
		var textParts []string
		for i := 0; i < h.Lines().Len(); i++ {
			seg := h.Lines().At(i)
			if t := strings.TrimSpace(string(seg.Value(src))); t != "" {
				textParts = append(textParts, t)
			}
		}
		headingText := strings.Join(textParts, " ")
		if headingText == "" {
			fingerprintLines = nil
			emptyHeading = true
			return goldast.WalkContinue, nil
		}

		// Compute 1-based line number from the byte offset of the first line
		// segment. h.Lines() holds the raw source lines for the heading.
		lineNo := 0
		if h.Lines().Len() > 0 {
			seg := h.Lines().At(0)
			lineNo = 1 + bytes.Count(src[:seg.Start], []byte{'\n'})
		}

		if seg := h.Lines().At(0); !mdATXBefore(src, seg.Start) {
			last := h.Lines().At(h.Lines().Len() - 1)
			setextEnd[lineNo] = 2 + bytes.Count(src[:last.Start], []byte{'\n'})
		}

		if fingerprintLines != nil && (lineNo < 1 || lineNo > len(fingerprintLines)) {
			fingerprintLines = nil
		}
		if fingerprintLines != nil {
			line := fingerprintLines[lineNo-1]
			if h.Parent().Kind() == goldast.KindDocument {
				if !markdownATXLine(line.text(raw)) {
					fingerprintLines = nil
				}
			} else if lists, ok := markdownHeadingContainers(h, src); !ok ||
				!markdownContainerATXLine(raw[line.start:line.end], h.Lines().At(0).Start-line.start) {
				fingerprintLines = nil
			} else {
				containerLines[lineNo] = true
				headingLists = append(headingLists, lists...)
			}
		}

		nodes = append(nodes, core.SymbolNode{
			Service:   service,
			Package:   pkg,
			Name:      headingText,
			Kind:      core.KindDocChunk,
			FilePath:  relPath,
			Line:      lineNo,
			Signature: fmt.Sprintf("h%d", h.Level),
			Tier:      core.TierDocClaimed,
		})
		return goldast.WalkContinue, nil
	}) //nolint:errcheck — Walk only returns errors from the walker func, which we never do

	// nodes is in true document order here — goldast.Walk visits headings as
	// flat, increasing-offset siblings, never nested — so each node's
	// immediate successor in this slice is its actual next heading. Compute
	// EndLine from that adjacency BEFORE the stable sort below, which only
	// exists to order same-line ties and must not change EndLine's meaning.
	totalLines := countLines(src)
	for i := range nodes {
		if i+1 < len(nodes) {
			nodes[i].EndLine = nodes[i+1].Line - 1
		} else {
			nodes[i].EndLine = totalLines
		}
	}

	sort.Slice(nodes, func(i, j int) bool {
		if nodes[i].Line != nodes[j].Line {
			return nodes[i].Line < nodes[j].Line
		}
		return nodes[i].Name < nodes[j].Name
	})
	incomplete := ""
	if door {
		if emptyHeading {
			incomplete = "markdown: a heading with no text is not listed"
		}
		// The reference starts such a heading on the definition's line, which is
		// no line of the heading, so neither line is answered.
		defined := func(n core.SymbolNode) bool { return setextEnd[n.Line] > 0 && afterDefinition[n.Line] }
		if slices.ContainsFunc(nodes, defined) {
			incomplete = "markdown: a setext heading after a link reference definition is not listed"
			nodes = slices.DeleteFunc(nodes, defined)
		}
		// A bare CR ends a line for the reference parser and not here. No later
		// section has a line to trust, and a setext heading that reaches the CR
		// line may be no heading there.
		if line := mdBareCRLine(src); line > 0 {
			incomplete = "markdown: a bare CR ends a line, so not every section is listed"
			nodes = slices.DeleteFunc(nodes, func(n core.SymbolNode) bool { return n.Line > line || setextEnd[n.Line] >= line })
		}
	}
	mdSectionCalls(nodes, links)
	res := DocResult{Nodes: nodes, Incomplete: incomplete}
	if door {
		var withheld []string
		if fingerprintLines != nil {
			withheld = markdownContainerWithheld(nodes, containerLines, headingLists)
		}
		res.Fingerprints = markdownFingerprints(raw, fingerprintLines, nodes, withheld)
	}
	if len(nodes) > 0 {
		res.Roots = []string{nodes[0].Name}
	}
	res.CrossFile = mdCrossFile(relPath, nodes, links)
	return res, nil
}

// mdDefinitionRecorder is goldmark's link reference transformer, noting the
// new first line of a paragraph it takes definitions from.
type mdDefinitionRecorder struct {
	parser.ParagraphTransformer
	lines map[int]bool
}

func (r mdDefinitionRecorder) Transform(node *goldast.Paragraph, reader text.Reader, pc parser.Context) {
	start := node.Lines().At(0).Start
	r.ParagraphTransformer.Transform(node, reader, pc)
	if node.Lines().Len() > 0 && node.Lines().At(0).Start != start {
		r.lines[1+bytes.Count(reader.Source()[:node.Lines().At(0).Start], []byte{'\n'})] = true
	}
}

// mdATXBefore reports whether the heading text at start follows the #s of an
// ATX heading on its own line.
func mdATXBefore(src []byte, start int) bool {
	line := src[bytes.LastIndexByte(src[:start], '\n')+1 : start]
	return bytes.HasSuffix(bytes.TrimRight(line, " \t\r\v\f"), []byte("#"))
}

// mdBareCRLine is the 1-based line of the first CR no LF follows, 0 for none.
func mdBareCRLine(src []byte) int {
	for i, c := range src {
		if c == '\r' && (i+1 == len(src) || src[i+1] != '\n') {
			return 1 + bytes.Count(src[:i], []byte{'\n'})
		}
	}
	return 0
}

// mdLink is one inline or reference link, with the line its text starts on.
type mdLink struct {
	dest string
	line int
}

var mdFrontKey = regexp.MustCompile(`^[A-Za-z0-9_.-]+\s*[:=]`)

// blankFrontMatter returns src with a leading YAML (---) or TOML (+++) front
// matter block replaced by spaces, newlines kept so line numbers hold: the
// block is metadata, and its closing --- would otherwise read as a setext
// underline making a heading of its last line. A block counts when it closes
// within 200 lines and holds a key line.
func blankFrontMatter(src []byte) []byte {
	var fence string
	switch {
	case bytes.HasPrefix(src, []byte("---")):
		fence = "---"
	case bytes.HasPrefix(src, []byte("+++")):
		fence = "+++"
	default:
		return src
	}
	lines := bytes.SplitAfter(src, []byte{'\n'})
	if strings.TrimSpace(string(lines[0])) != fence {
		return src
	}
	hasKey := false
	for i := 1; i < len(lines) && i <= 200; i++ {
		t := strings.TrimSpace(string(lines[i]))
		if t == fence || (fence == "---" && t == "...") {
			if !hasKey {
				return src
			}
			out := append([]byte(nil), src...)
			n := 0
			for j := 0; j <= i; j++ {
				for k := 0; k < len(lines[j]); k++ {
					if out[n+k] != '\n' && out[n+k] != '\r' {
						out[n+k] = ' '
					}
				}
				n += len(lines[j])
			}
			return out
		}
		if mdFrontKey.MatchString(t) {
			hasKey = true
		}
	}
	return src
}

// mdSectionCalls sets each heading's Calls to the other headings of the file
// that links within the heading's section name by fragment, sorted.
func mdSectionCalls(heads []core.SymbolNode, links []mdLink) {
	if len(heads) == 0 {
		return
	}
	slugs := MarkdownHeadingSlugs(heads)
	calls := make([]map[string]bool, len(heads))
	for _, l := range links {
		frag, ok := mdAnchorOnly(l.dest)
		if !ok {
			continue
		}
		to, ok := slugs[frag]
		if !ok {
			continue
		}
		owner := -1 // a link above the first heading belongs to no section
		for i, h := range heads {
			if h.Line > l.line {
				break
			}
			owner = i
		}
		if owner < 0 || heads[owner].Name == to {
			continue
		}
		if calls[owner] == nil {
			calls[owner] = map[string]bool{}
		}
		calls[owner][to] = true
	}
	for i, c := range calls {
		for name := range c {
			heads[i].Calls = append(heads[i].Calls, name)
		}
		sort.Strings(heads[i].Calls)
	}
}

// mdAnchorOnly is the lower-cased, unescaped fragment of a destination that
// is only a fragment ("#install-steps").
func mdAnchorOnly(dest string) (string, bool) {
	dest = strings.TrimSpace(dest)
	if !strings.HasPrefix(dest, "#") || len(dest) == 1 {
		return "", false
	}
	frag := dest[1:]
	if u, err := url.PathUnescape(frag); err == nil {
		frag = u
	}
	return strings.ToLower(frag), true
}

// mdNodeLine is the 1-based line an inline node starts on: the first text
// segment under it, else the first line of the block holding it.
func mdNodeLine(src []byte, n goldast.Node) int {
	var start = -1
	_ = goldast.Walk(n, func(c goldast.Node, entering bool) (goldast.WalkStatus, error) {
		if t, ok := c.(*goldast.Text); ok && entering {
			start = t.Segment.Start
			return goldast.WalkStop, nil
		}
		return goldast.WalkContinue, nil
	})
	if start < 0 {
		for p := n.Parent(); p != nil && start < 0; p = p.Parent() {
			if p.Type() == goldast.TypeBlock && p.Lines() != nil && p.Lines().Len() > 0 {
				start = p.Lines().At(0).Start
			}
		}
	}
	if start < 0 {
		return 0
	}
	return 1 + bytes.Count(src[:start], []byte{'\n'})
}

var mdHTMLHref = regexp.MustCompile(`(?i)<a\s[^>]*?\bhref\s*=\s*(?:"([^"]*)"|'([^']*)')`)

// mdMaskComments blanks every byte of seg inside an HTML comment (<!-- ... -->),
// keeping offsets, so an anchor a comment hides is no link: a browser renders
// nothing of it. inComment carries an unclosed comment across the lines of
// one block, and the result reports whether seg ends inside one.
func mdMaskComments(seg []byte, inComment bool) ([]byte, bool) {
	if !inComment && !bytes.Contains(seg, []byte("<!--")) {
		return seg, false
	}
	out := bytes.Clone(seg)
	for i := 0; i < len(out); {
		if !inComment {
			j := bytes.Index(out[i:], []byte("<!--"))
			if j < 0 {
				break
			}
			i += j
			inComment = true
			continue
		}
		end := len(out)
		if j := bytes.Index(out[i:], []byte("-->")); j >= 0 {
			end, inComment = i+j+3, false
		}
		for k := i; k < end; k++ {
			if out[k] != '\n' {
				out[k] = ' '
			}
		}
		i = end
	}
	return out, inComment
}

// mdHTMLLinks appends a link for each <a href> in one raw HTML segment that
// starts at byte offset start of src: READMEs put their badges and logos in
// anchors the Markdown link syntax never sees.
func mdHTMLLinks(links []mdLink, src []byte, start int, seg []byte) []mdLink {
	for _, m := range mdHTMLHref.FindAllSubmatchIndex(seg, -1) {
		var dest string
		if m[2] >= 0 {
			dest = string(seg[m[2]:m[3]])
		} else {
			dest = string(seg[m[4]:m[5]])
		}
		links = append(links, mdLink{dest: html.UnescapeString(dest), line: 1 + bytes.Count(src[:start+m[0]], []byte{'\n'})})
	}
	return links
}

// MarkdownLocalLink is one local link that is not an image: a destination
// with no scheme that names a path. Start and End are the byte offsets of the
// link as written. Target is repository-relative and unescaped, "" when
// Outside: the destination leaves the repository. Slash reports a written
// trailing slash, which names a directory.
type MarkdownLocalLink struct {
	Start, End               int
	Target                   string
	Fragment, Outside, Slash bool
	// FragmentText is the unescaped fragment. AnchorOnly marks a destination
	// that is only a fragment: Target is then the file itself.
	FragmentText string
	AnchorOnly   bool
	// Rooted marks a destination written with a leading slash.
	Rooted bool
}

var mdHTMLImg = regexp.MustCompile(`(?i)<img\s[^>]*?\bsrc\s*=`)

// mdEndRecorder is goldmark's link parser, noting where each link ends.
type mdEndRecorder struct {
	parser.InlineParser
	ends map[goldast.Node]int
}

func (r mdEndRecorder) Parse(parent goldast.Node, block text.Reader, pc parser.Context) goldast.Node {
	n := r.InlineParser.Parse(parent, block, pc)
	if link, ok := n.(*goldast.Link); ok {
		_, at := block.Position()
		r.ends[link] = at.Start
	}
	return n
}

// CloseBlock forwards to the wrapped parser, which drops its open labels.
func (r mdEndRecorder) CloseBlock(parent goldast.Node, block text.Reader, pc parser.Context) {
	if c, ok := r.InlineParser.(parser.CloseBlocker); ok {
		c.CloseBlock(parent, block, pc)
	}
}

// MarkdownLocalLinks is every local link of one Markdown file in source
// order, the file's anchors (heading slugs and HTML id and a name values,
// sorted, never nil), and the number of image destinations, which are not
// read.
func MarkdownLocalLinks(relPath string, src []byte) ([]MarkdownLocalLink, []string, int) {
	links, headings, ids, images := mdLinksAndAnchors(relPath, src)
	anchors := append(append([]string{}, headings...), ids...)
	slices.Sort(anchors)
	anchors = slices.Compact(anchors)
	// A heading of punctuation alone has no anchor to link to.
	if len(anchors) > 0 && anchors[0] == "" {
		anchors = anchors[1:]
	}
	return links, anchors, images
}

// mdLinksAndAnchors reads the links, the heading slugs in document order and
// the HTML ids of one parse.
func mdLinksAndAnchors(relPath string, src []byte) (links []MarkdownLocalLink, headings, ids []string, images int) {
	src = blankFrontMatter(src)
	ends := map[goldast.Node]int{}
	inline := parser.DefaultInlineParsers()
	linkType := reflect.TypeOf(parser.NewLinkParser())
	for i, p := range inline {
		if reflect.TypeOf(p.Value) == linkType {
			inline[i].Value = mdEndRecorder{p.Value.(parser.InlineParser), ends}
		}
	}
	doc := parser.NewParser(
		parser.WithBlockParsers(parser.DefaultBlockParsers()...),
		parser.WithInlineParsers(inline...),
		parser.WithParagraphTransformers(parser.DefaultParagraphTransformers()...),
	).Parse(text.NewReader(src))

	var out []MarkdownLocalLink
	slugs := mdSlugger{}
	add := func(dest string, start, end int) {
		if l, ok := markdownLocalTarget(relPath, dest); ok {
			l.Start, l.End = start, end
			out = append(out, l)
		}
	}
	readHTML := func(segments []text.Segment) {
		inComment := false
		var block []byte
		for _, seg := range segments {
			var masked []byte
			masked, inComment = mdMaskComments(seg.Value(src), inComment)
			images += len(mdHTMLImg.FindAll(masked, -1))
			for _, m := range mdHTMLHref.FindAllSubmatchIndex(masked, -1) {
				from, to := m[2], m[3]
				if from < 0 {
					from, to = m[4], m[5]
				}
				add(html.UnescapeString(string(masked[from:to])), seg.Start+m[0], seg.Start+m[1])
			}
			block = append(block, masked...)
		}
		// A tag may span lines, so ids are read from the whole block.
		for _, re := range []*regexp.Regexp{mdHTMLID, mdHTMLName} {
			for _, m := range re.FindAllSubmatch(block, -1) {
				if id := html.UnescapeString(string(m[1]) + string(m[2]) + string(m[3])); id != "" {
					ids = append(ids, id)
				}
			}
		}
	}
	goldast.Walk(doc, func(n goldast.Node, entering bool) (goldast.WalkStatus, error) {
		if !entering {
			return goldast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *goldast.Image:
			images++
		case *goldast.Link:
			add(markdownDestination(v.Destination), v.Pos(), ends[v])
		case *goldast.Heading:
			headings = append(headings, slugs.unique(mdSlug(mdRenderedText(v, src))))
		case *goldast.HTMLBlock:
			lines := v.Lines().Sliced(0, v.Lines().Len())
			if v.HasClosure() {
				lines = append(lines[:len(lines):len(lines)], v.ClosureLine)
			}
			readHTML(lines)
		case *goldast.RawHTML:
			readHTML(v.Segments.Sliced(0, v.Segments.Len()))
		}
		return goldast.WalkContinue, nil
	}) //nolint:errcheck — the walker func returns no error
	sort.SliceStable(out, func(i, j int) bool { return out[i].Start < out[j].Start })
	return out, headings, ids, images
}

var (
	mdHTMLID   = regexp.MustCompile("(?i)<[a-z][^<>]*?\\sid\\s*=\\s*(?:\"([^\"]*)\"|'([^']*)'|([^\\s\"'=<>`]+))")
	mdHTMLName = regexp.MustCompile("(?i)<a\\s(?:[^<>]*?\\s)?name\\s*=\\s*(?:\"([^\"]*)\"|'([^']*)'|([^\\s\"'=<>`]+))")
)

// mdRenderedText is a heading as a reader sees it: no image, no HTML tag,
// entities decoded.
func mdRenderedText(n goldast.Node, src []byte) string {
	var b bytes.Buffer
	if err := goldmark.DefaultRenderer().Render(&b, src, n); err != nil {
		return ""
	}
	return strings.TrimSuffix(html.UnescapeString(mdInlineMarkup.ReplaceAllString(b.String(), "")), "\n")
}

// mdSlug is GitHub's heading slug before repeats are numbered: lower case,
// with letters, marks, numbers, connectors and "-" kept and a space as "-".
func mdSlug(heading string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.ReplaceAll(heading, "\u0130", "i\u0307")) {
		switch {
		case r == ' ' || r == '-':
			b.WriteByte('-')
		case unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.Pc):
			b.WriteRune(r)
		}
	}
	return b.String()
}

// mdSlugger numbers repeats as github-slugger does: -1, -2, skipping a slug
// already taken.
type mdSlugger map[string]int

func (s mdSlugger) unique(slug string) string {
	out := slug
	for {
		if _, taken := s[out]; !taken {
			break
		}
		s[slug]++
		out = fmt.Sprintf("%s-%d", slug, s[slug])
	}
	s[out] = 0
	return out
}

// markdownDestination decodes the backslash escapes and character references
// of a Markdown link destination, as CommonMark applies them there. An HTML
// href is not decoded here: its backslashes are literal.
func markdownDestination(dest []byte) string {
	return string(util.ResolveEntityNames(util.ResolveNumericReferences(util.UnescapePunctuations(dest))))
}

// markdownLocalTarget reads one destination. ok is false for a destination
// with a scheme or a host, and for one that names neither a path nor a
// fragment.
func markdownLocalTarget(relPath, dest string) (MarkdownLocalLink, bool) {
	var l MarkdownLocalLink
	p := strings.TrimSpace(dest)
	if strings.HasPrefix(p, "//") || mdScheme.MatchString(p) {
		return l, false
	}
	p, fragment, hasFragment := strings.Cut(p, "#")
	l.Fragment, l.FragmentText = hasFragment, fragment
	if u, err := url.PathUnescape(fragment); err == nil {
		l.FragmentText = u
	}
	// A text fragment directive quotes words of the page: it is never read.
	l.FragmentText, _, _ = strings.Cut(l.FragmentText, ":~:")
	p, _, _ = strings.Cut(p, "?")
	if u, err := url.PathUnescape(p); err == nil {
		p = u
	}
	if p == "" {
		l.Target, l.AnchorOnly = relPath, true
		return l, l.FragmentText != ""
	}
	l.Slash = strings.HasSuffix(p, "/")
	if l.Rooted = strings.HasPrefix(p, "/"); l.Rooted {
		p = path.Clean(strings.TrimLeft(p, "/"))
	} else {
		p = path.Join(path.Dir(relPath), p)
	}
	if p == ".." || strings.HasPrefix(p, "../") {
		l.Outside = true
	} else {
		l.Target = p
	}
	return l, true
}

var mdScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

// markdownLinkTarget is the repository-relative Markdown file a link
// destination names (relative to relPath's directory, or to the repository
// root when it starts with "/") and its fragment, unescaped and lower-cased
// (a heading slug). ok is false for a destination with a scheme, one leaving
// the repository, an empty one, an anchor within the file itself and any that
// is not a .md or .mdx file.
func markdownLinkTarget(relPath, dest string) (target, frag string, ok bool) {
	dest = strings.TrimSpace(dest)
	if dest == "" || strings.HasPrefix(dest, "//") || mdScheme.MatchString(dest) {
		return "", "", false
	}
	p := dest
	if i := strings.IndexByte(p, '#'); i >= 0 {
		frag, p = p[i+1:], p[:i]
	}
	if i := strings.IndexByte(p, '?'); i >= 0 {
		p = p[:i]
	}
	if u, err := url.PathUnescape(p); err == nil {
		p = u
	}
	if u, err := url.PathUnescape(frag); err == nil {
		frag = u
	}
	frag = strings.ToLower(frag)
	switch {
	case p == "":
		return "", "", false // an anchor within the file: no cross-file reference
	case strings.HasPrefix(p, "/"):
		p = path.Clean(strings.TrimPrefix(p, "/"))
	default:
		p = path.Join(path.Dir(relPath), p)
	}
	if p == "." || p == ".." || strings.HasPrefix(p, "../") {
		return "", "", false
	}
	if ext := strings.ToLower(path.Ext(p)); ext != ".md" && ext != ".mdx" {
		return "", "", false
	}
	return p, frag, true
}

// mdCrossFile is the references of one file's links, sorted by line, edge and
// raw destination. A link before the first heading originates at the file's
// root ("").
func mdCrossFile(relPath string, heads []core.SymbolNode, links []mdLink) []DocCrossFileRef {
	var out []DocCrossFileRef
	for _, l := range links {
		target, frag, ok := markdownLinkTarget(relPath, l.dest)
		if !ok {
			continue
		}
		from := ""
		for _, h := range heads {
			if h.Line > l.line {
				break
			}
			from = h.Name
		}
		out = append(out, DocCrossFileRef{From: from, Edge: mdLinkEdge, Raw: l.dest, Target: target, Strategy: "repo-path", Line: l.line})
		if frag != "" {
			out = append(out, DocCrossFileRef{From: from, Edge: mdAnchorEdge, Raw: frag, Target: target, Strategy: MarkdownAnchorStrategy, Line: l.line})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Edge != b.Edge {
			return a.Edge < b.Edge
		}
		return a.Raw < b.Raw
	})
	return out
}

var (
	mdLinkText     = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	mdInlineMarkup = regexp.MustCompile(`<[^>]*>`)
)

// mdExplicitID is a heading's own id: {#id} (Docusaurus, pandoc) or the MDX
// comment form {/* #id */}.
var mdExplicitID = regexp.MustCompile(`\s*\{(?:#([^}\s]+)|/\*\s*#([^\s*]+)\s*\*/)\}\s*$`)

// MarkdownHeadingSlugs maps each heading's anchor to its name: the GitHub
// slug (lower-case, punctuation dropped, spaces to hyphens, a repeat suffixed
// -1, -2), or the explicit {#id} Docusaurus and MDX allow. nodes are one
// file's headings in document order; the first heading of a name wins a slug.
func MarkdownHeadingSlugs(nodes []core.SymbolNode) map[string]string {
	out := map[string]string{}
	seen := mdSlugger{}
	for _, n := range nodes {
		if n.Kind != core.KindDocChunk {
			continue
		}
		if m := mdExplicitID.FindStringSubmatch(n.Name); m != nil {
			id := strings.ToLower(m[1] + m[2])
			if _, dup := out[id]; !dup {
				out[id] = n.Name
			}
			continue
		}
		slug := seen.unique(mdSlug(mdInlineMarkup.ReplaceAllString(mdLinkText.ReplaceAllString(n.Name, "$1"), "")))
		if _, dup := out[slug]; !dup {
			out[slug] = n.Name
		}
	}
	return out
}

// countLines returns the 1-based number of lines in src: one more than the
// count of "\n" separators, unless src ends exactly on a "\n" (no partial
// line follows). Empty src is 0 lines.
func countLines(src []byte) int {
	if len(src) == 0 {
		return 0
	}
	n := bytes.Count(src, []byte{'\n'})
	if src[len(src)-1] != '\n' {
		n++
	}
	return n
}
