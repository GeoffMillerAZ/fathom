package view

import (
	"bytes"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"text/template/parse"
)

// BuiltName stands for a part of markup that only a run of the program knows.
const BuiltName = "\x00"

// TemplAttr is one attribute of a templ element. Value holds BuiltName for each
// part that the source does not spell.
type TemplAttr struct{ Name, Value string }

// TemplTag is one element of a templ file, in the shape the HTML reader gives.
type TemplTag struct {
	Tag      string
	Attrs    []TemplAttr
	Line     int
	Body     []byte
	BodyLine int
}

// TemplReader reads the markup of a .templ file.
type TemplReader interface {
	ReadTempl(src []byte) ([]TemplTag, error)
}

var templReader TemplReader

// RegisterTemplReader links the reader of .templ files. Call it from an init.
// Without one a .templ file is an unread source.
func RegisterTemplReader(r TemplReader) { templReader = r }

func templFile(name string) bool { return strings.EqualFold(path.Ext(name), ".templ") }

// templateSource reports a .templ file or a Go template. An .html file is one
// only when its dialect says so.
func templateSource(file FileResult) bool {
	if templFile(file.Path) || file.Result.Dialect == goTemplateFamily {
		return true
	}
	return goTemplateExt(file.Path) && !htmlPage(file.Path)
}

// serverMarkup is the elements of a template source. It reports false when the
// source cannot be read: no reader is linked or the parser rejects it.
func serverMarkup(file FileResult) ([]markupElement, bool) {
	if templFile(file.Path) {
		return templMarkup(file.Src)
	}
	return goTemplateMarkup(file.Src)
}

func templMarkup(src []byte) ([]markupElement, bool) {
	if templReader == nil {
		return nil, false
	}
	tags, err := templReader.ReadTempl(src)
	if err != nil {
		return nil, false
	}
	out := make([]markupElement, 0, len(tags))
	for _, tag := range tags {
		e := markupElement{Tag: tag.Tag, Line: tag.Line, Body: tag.Body, BodyLine: tag.BodyLine}
		for _, a := range tag.Attrs {
			e.Attrs = append(e.Attrs, markupAttr(a))
		}
		out = append(out, e)
	}
	return out, true
}

// actionHole stands in the HTML of a Go template for what an action writes. It
// starts with a letter, so the tokenizer keeps a tag or attribute name.
const actionHole = "q\uE000"

// The tokenizer keeps the first attribute of a name, and the branches of a
// template may each write a class or a style. So each one in the text gets a
// number that holed takes away again.
var (
	repeatable = regexp.MustCompile(`(?i)(class|style)(\s*=)`)
	numbered   = regexp.MustCompile("\uE001[0-9]+")
)

// goTemplateMarkup reads each template of src as HTML with its actions cut out.
func goTemplateMarkup(src []byte) ([]markupElement, bool) {
	trees := map[string]*parse.Tree{}
	tree := parse.New("")
	tree.Mode = parse.SkipFuncCheck
	if _, err := tree.Parse(string(src), "", "", trees); err != nil {
		return nil, false
	}
	var out []markupElement
	for _, name := range slices.Sorted(maps.Keys(trees)) {
		if trees[name].Root == nil {
			continue
		}
		text := templateText{src: src, line: 1}
		text.list(trees[name].Root, false, false)
		for _, e := range readMarkup(text.out.Bytes()) {
			out = append(out, holed(e))
		}
	}
	return out, true
}

// holed writes BuiltName for each action hole of e. An attribute whose name is
// built may be a class or a style.
func holed(e markupElement) markupElement {
	e.Body = bytes.ReplaceAll(numbered.ReplaceAll(e.Body, nil), []byte(actionHole), []byte(BuiltName))
	var attrs []markupAttr
	for _, a := range e.Attrs {
		a.Name, a.Value = numbered.ReplaceAllString(a.Name, ""), numbered.ReplaceAllString(a.Value, "")
		if head, _, built := strings.Cut(a.Name, actionHole); built {
			for _, name := range []string{"class", "style"} {
				if strings.HasPrefix(name, head) {
					attrs = append(attrs, markupAttr{name, BuiltName})
				}
			}
			continue
		}
		attrs = append(attrs, markupAttr{a.Name, strings.ReplaceAll(a.Value, actionHole, BuiltName)})
	}
	e.Attrs = attrs
	return e
}

// templateText is the text of one template tree, on the lines of its source.
type templateText struct {
	src []byte
	out bytes.Buffer
	// counted and line are the source offset and line reached, written the
	// line of the output.
	counted, line, written int
	// attributes counts the numbers given to repeatable.
	attributes int
}

// nameEdge reports that c may be part of a name that a neighbor continues.
func nameEdge(c byte) bool { return !strings.ContainsRune(htmlSpace+`"'<>=`, rune(c)) }

// edgeOf reports whether the first or last byte of n may be part of a name.
// What an action writes is not known, so it may.
func edgeOf(n parse.Node, last bool) bool {
	text, ok := n.(*parse.TextNode)
	if !ok || len(text.Text) == 0 {
		return true
	}
	if last {
		return nameEdge(text.Text[len(text.Text)-1])
	}
	return nameEdge(text.Text[0])
}

func (w *templateText) text(at int, b []byte) {
	w.line += bytes.Count(w.src[w.counted:at], []byte{'\n'})
	w.counted = at
	// A line end is added only where it splits no name.
	out := w.out.Bytes()
	if len(out) == 0 || !nameEdge(out[len(out)-1]) || (len(b) > 0 && !nameEdge(b[0])) {
		for ; w.written < w.line-1; w.written++ {
			w.out.WriteByte('\n')
		}
	}
	w.out.Write(repeatable.ReplaceAllFunc(b, func(match []byte) []byte {
		w.attributes++
		parts := repeatable.FindSubmatch(match)
		return fmt.Appendf(nil, "%s\uE001%d%s", parts[1], w.attributes, parts[2])
	}))
	w.written += bytes.Count(b, []byte{'\n'})
}

// list writes the nodes of l. left and right report that the text around the
// list may continue a name.
func (w *templateText) list(l *parse.ListNode, left, right bool) {
	for i, node := range l.Nodes {
		before, after := left, right
		if i > 0 {
			before = edgeOf(l.Nodes[i-1], true)
		}
		if i+1 < len(l.Nodes) {
			after = edgeOf(l.Nodes[i+1], false)
		}
		switch n := node.(type) {
		case *parse.TextNode:
			w.text(int(n.Pos), n.Text)
		case *parse.ActionNode:
			// A declaration or an assignment writes nothing.
			if len(n.Pipe.Decl) == 0 {
				w.out.WriteString(actionHole)
			}
		case *parse.TemplateNode:
			w.out.WriteString(actionHole)
		case *parse.IfNode:
			w.branch(&n.BranchNode, before, after, false)
		case *parse.WithNode:
			w.branch(&n.BranchNode, before, after, false)
		case *parse.RangeNode:
			w.branch(&n.BranchNode, before, after, true)
		}
	}
}

// branch writes every branch of a condition or a loop. Where a branch may join
// a name around it, each boundary is a hole, so the whole name is built. Else
// each boundary is a space and the names of every branch are literal.
func (w *templateText) branch(n *parse.BranchNode, left, right, repeats bool) {
	lists := []*parse.ListNode{n.List, n.ElseList}
	start, end, empty := false, false, false
	for _, l := range lists {
		if l == nil || len(l.Nodes) == 0 {
			empty = true
			continue
		}
		start = start || edgeOf(l.Nodes[0], false)
		end = end || edgeOf(l.Nodes[len(l.Nodes)-1], true)
	}
	boundary := " "
	if empty && left && right || left && start || right && end || repeats && start && end {
		boundary = actionHole
	}
	w.out.WriteString(boundary)
	for _, l := range lists {
		if l != nil {
			w.list(l, left, right)
			w.out.WriteString(boundary)
		}
	}
}
