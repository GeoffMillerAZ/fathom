package extractor

import (
	"bytes"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"text/template/parse"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// GoTemplateExtractor reads a Go template (the go-template dialect) with the
// standard library parser, default delimiters and no function check. A define
// or block is a symbol and a template call is a reference. In an .html file the
// HTML reader's symbols are kept too.
type GoTemplateExtractor struct{ html Extractor }

var _ ReportingExtractor = (*GoTemplateExtractor)(nil)

// NewGoTemplateExtractor returns a GoTemplateExtractor that reads the HTML of
// an .html file with html.
func NewGoTemplateExtractor(html Extractor) *GoTemplateExtractor {
	return &GoTemplateExtractor{html: html}
}

// goActionRe matches an action only a Go template writes. Handlebars opens and
// closes its blocks with {{# and {{/, which none of these match.
var goActionRe = regexp.MustCompile("\\{\\{-?\\s*(?:(?:define|template|block)\\s*[\"`]|end\\s*-?\\}\\}|(?:if|range|with)\\s+[.$])")

// HasGoAction reports whether src holds a Go template action: the sniff for
// the extensions other template languages share.
func HasGoAction(src []byte) bool { return goActionRe.Match(src) }

var goDefineRe = regexp.MustCompile("\\{\\{-?\\s*(?:define|block)\\s*(\"(?:[^\"\\\\\n]|\\\\.)*\"|`[^`]*`)")

// goTemplateRoot names the file's own template. No define can spell it in a
// parse error, and it is never a symbol.
const goTemplateRoot = "\x00"

// goTemplateTrees parses src into its templates by name.
func goTemplateTrees(src []byte) (map[string]*parse.Tree, error) {
	trees := map[string]*parse.Tree{}
	tree := parse.New(goTemplateRoot)
	tree.Mode = parse.SkipFuncCheck
	_, err := tree.Parse(string(src), "", "", trees)
	return trees, err
}

type goDefine struct {
	name  string
	start int // byte offset of the action
}

func goDefines(src []byte) []goDefine {
	var out []goDefine
	for _, m := range goDefineRe.FindAllSubmatchIndex(src, -1) {
		if name, err := strconv.Unquote(string(src[m[2]:m[3]])); err == nil {
			out = append(out, goDefine{name, m[0]})
		}
	}
	return out
}

// goTemplateDefineEnd maps the offset of each define and block action to the
// offset after the end action that closes it. The parser keeps no end position.
func goTemplateDefineEnd(src []byte) map[int]int {
	ends := map[int]int{}
	var open []int // offset of each open define or block, -1 for another opener
	for at := 0; ; {
		i := bytes.Index(src[at:], []byte("{{"))
		if i < 0 {
			return ends
		}
		start := at + i
		word, next := goAction(src, start+2)
		switch word {
		case "define", "block":
			open = append(open, start)
		case "if", "range", "with":
			open = append(open, -1)
		case "end":
			if n := len(open) - 1; n >= 0 {
				if open[n] >= 0 {
					ends[open[n]] = next
				}
				open = open[:n]
			}
		}
		at = next
	}
}

// goAction reads the action whose left delimiter ends at p. It returns the
// action's first word and the offset after its right delimiter. A comment has
// no word, and a brace inside a comment or a literal closes nothing.
func goAction(src []byte, p int) (string, int) {
	space := func(i int) bool { return i < len(src) && bytes.IndexByte([]byte(" \t\r\n"), src[i]) >= 0 }
	if p < len(src) && src[p] == '-' && space(p+1) {
		p += 2
	}
	word := ""
	if bytes.HasPrefix(src[p:], []byte("/*")) {
		n := bytes.Index(src[p+2:], []byte("*/"))
		if n < 0 {
			return "", len(src)
		}
		p += n + 4
	} else {
		for space(p) {
			p++
		}
		q := p
		for q < len(src) {
			r, n := utf8.DecodeRune(src[q:])
			if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				break
			}
			q += n
		}
		word = string(src[p:q])
	}
	for ; p < len(src); p++ {
		switch quote := src[p]; quote {
		case '"', '\'', '`':
			for p++; p < len(src) && src[p] != quote; p++ {
				if src[p] == '\\' && quote != '`' {
					p++
				}
			}
		case '}':
			if p+1 < len(src) && src[p+1] == '}' {
				return word, p + 2
			}
		}
	}
	return word, len(src)
}

func lineAt(src []byte, offset int) int {
	return 1 + bytes.Count(src[:min(max(offset, 0), len(src))], []byte("\n"))
}

// goTemplateCalls appends every template call under n.
func goTemplateCalls(n parse.Node, out []*parse.TemplateNode) []*parse.TemplateNode {
	var branch *parse.BranchNode
	switch x := n.(type) {
	case *parse.TemplateNode:
		return append(out, x)
	case *parse.ListNode:
		if x != nil {
			for _, c := range x.Nodes {
				out = goTemplateCalls(c, out)
			}
		}
	case *parse.IfNode:
		branch = &x.BranchNode
	case *parse.RangeNode:
		branch = &x.BranchNode
	case *parse.WithNode:
		branch = &x.BranchNode
	}
	if branch != nil {
		out = goTemplateCalls(branch.List, out)
		out = goTemplateCalls(branch.ElseList, out)
	}
	return out
}

// ExtractDoorDoc reads the symbols, the template calls and, for a file the
// parser refuses, the defines a regexp finds with the read marked incomplete.
func (x *GoTemplateExtractor) ExtractDoorDoc(service, relPath string, src []byte) (DocResult, error) {
	var res DocResult
	calls := map[string][]string{}
	lines, endLines := map[string]int{}, map[string]int{}
	tier := core.TierVerified
	defines := goDefines(src)
	trees, perr := goTemplateTrees(src)
	if perr != nil {
		tier, res.Incomplete = core.TierPreScan, "template syntax error"
		for _, d := range defines {
			if _, seen := lines[d.name]; !seen {
				lines[d.name] = lineAt(src, d.start)
			}
		}
	} else {
		names := make([]string, 0, len(trees))
		for name := range trees {
			names = append(names, name)
		}
		sort.Strings(names)
		ends := goTemplateDefineEnd(src)
		for _, name := range names {
			tree, from := trees[name], name
			if name == goTemplateRoot {
				from = ""
			} else {
				// The tree keeps its body's offset. Its action is the last one
				// naming it before the body.
				at, end := int(tree.Root.Pos), 0
				for _, d := range defines {
					if d.name == name && d.start < int(tree.Root.Pos) && ends[d.start] > 0 {
						at, end = d.start, ends[d.start]
					}
				}
				lines[name] = lineAt(src, at)
				if end > 0 {
					endLines[name] = lineAt(src, end-1)
				}
			}
			for _, c := range goTemplateCalls(tree.Root, nil) {
				if from == "" {
					res.CrossFile = append(res.CrossFile, DocCrossFileRef{Edge: "reference", Raw: c.Name, Target: c.Name, Line: c.Line})
					continue
				}
				calls[from] = append(calls[from], c.Name)
				res.Refs = append(res.Refs, DocLocalRef{From: from, To: c.Name, Edge: "reference", Line: c.Line})
			}
		}
	}
	for name, line := range lines {
		to := calls[name]
		slices.Sort(to)
		res.Nodes = append(res.Nodes, core.SymbolNode{
			Service: service, Package: pkgFromPath(relPath), Name: name, Kind: core.KindGoTemplate,
			FilePath: relPath, Line: line, EndLine: endLines[name], Tier: tier, Calls: slices.Compact(to),
		})
	}
	if x.html != nil && filepath.Ext(relPath) == ".html" {
		var nodes []core.SymbolNode
		var incomplete string
		var err error
		if re, ok := x.html.(ReportingExtractor); ok {
			nodes, incomplete, err = re.ExtractReport(service, relPath, src)
		} else {
			nodes, err = x.html.Extract(service, relPath, src)
		}
		if err != nil {
			return res, err
		}
		res.Nodes = append(res.Nodes, nodes...)
		if res.Incomplete == "" {
			res.Incomplete = incomplete
		}
	}
	sort.SliceStable(res.Nodes, func(i, j int) bool {
		if res.Nodes[i].Line != res.Nodes[j].Line {
			return res.Nodes[i].Line < res.Nodes[j].Line
		}
		return res.Nodes[i].Name < res.Nodes[j].Name
	})
	return res, nil
}

// ExtractReport returns the file's symbols and why the read is incomplete, or
// "". A parse error is never an error.
func (x *GoTemplateExtractor) ExtractReport(service, relPath string, src []byte) ([]core.SymbolNode, string, error) {
	res, err := x.ExtractDoorDoc(service, relPath, src)
	return res.Nodes, res.Incomplete, err
}

// Extract returns the file's symbols.
func (x *GoTemplateExtractor) Extract(service, relPath string, src []byte) ([]core.SymbolNode, error) {
	nodes, _, err := x.ExtractReport(service, relPath, src)
	return nodes, err
}

var goTemplateErrorLine = regexp.MustCompile(`^template: [^:]*:([0-9]+):`)

// goTemplateSyntax is the parser's verdict. Only the line of its message is
// read, since the rest can quote the source.
func goTemplateSyntax(src []byte) SyntaxReport {
	r := cleanSyntax()
	if _, err := goTemplateTrees(src); err != nil {
		line := 0
		if m := goTemplateErrorLine.FindStringSubmatch(err.Error()); m != nil {
			line, _ = strconv.Atoi(m[1])
		}
		r.addError(line, 0, line)
	}
	return r
}

// documentSyntax is how ReadNativeSyntax asks this reader for its verdict.
func (*GoTemplateExtractor) documentSyntax(_ string, src []byte) SyntaxReport {
	return goTemplateSyntax(src)
}
