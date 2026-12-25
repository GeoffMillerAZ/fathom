package change

import (
	"bytes"
	"cmp"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// packGradedLanguages names the languages whose anchors are planned: those
// with a grade that meets the bar. An anchor of another language that pack
// reads is refused as unmeasured. Only tests set it.
var packGradedLanguages = []string{"go", "python", "typescript", "javascript"}

// packLanguage is the language of a file pack reads, or empty.
func packLanguage(name string) string {
	switch path.Ext(name) {
	case ".go":
		return "go"
	case ".py", ".pyi":
		return "python"
	case ".ts", ".tsx", ".mts", ".cts":
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	}
	return ""
}

// Stops only a Python, TypeScript or JavaScript file gives, and the reason an
// anchor of a language without a grade has no spans.
const (
	packUnmeasured    = "unmeasured"
	packDynamicImport = "dynamic-import"
	packStarImport    = "star-import-unresolved"
)

// packScript is what a Python, TypeScript or JavaScript file adds to a
// packFile.
type packScript struct {
	python     bool
	partial    bool     // parsed around a syntax error
	names      [][2]int // identifier occurrences
	links      []packLink
	aliases    map[string]string // local name to the name its module gives it
	modules    map[string]bool   // local names of whole modules
	namedStops []PackGap
}

// packLink is one import or re-export statement. exposed and origin are empty
// for a star.
type packLink struct {
	line, endLine int
	reexport      bool
	star          bool
	names         [][2]string // exposed name, name in the target
}

func scriptExt(name string) (python, ok bool) {
	switch packLanguage(name) {
	case "python":
		return true, true
	case "typescript", "javascript":
		return false, true
	}
	return false, false
}

var importWord = regexp.MustCompile(`\bimport\b`)

const packPythonQuery = `
(function_definition name: (identifier) @name body: (_) @body) @func
(class_definition name: (identifier) @name body: (_) @body) @class
(decorated_definition definition: (_) @inner) @decorated
(expression_statement (assignment left: (identifier) @name)) @var
(comment) @comment
(import_statement) @import
(import_from_statement) @from
(call function: (identifier) @callee) @call
(call function: (attribute attribute: (identifier) @callee)) @call
`

const packScriptQuery = `
(function_declaration name: (_) @name body: (_) @body) @func
(generator_function_declaration name: (_) @name body: (_) @body) @func
(class_declaration name: (_) @name body: (_) @body) @class
(method_definition name: (_) @name body: (_) @body) @method
(lexical_declaration (variable_declarator name: (identifier) @name)) @var
(variable_declaration (variable_declarator name: (identifier) @name)) @var
(lexical_declaration (variable_declarator name: (identifier) @name value: [(arrow_function body: (_) @body) (function_expression body: (_) @body)])) @var
(lexical_declaration (variable_declarator name: (identifier) @name value: [(object) (array)] @body)) @var
(assignment_expression left: (member_expression property: (property_identifier) @name) right: [(arrow_function body: (_) @body) (function_expression body: (_) @body)]) @assign
(comment) @comment
(decorator) @comment
(import_statement) @import
(export_statement) @export
(call_expression function: (import) arguments: (arguments . (_) @argument)) @dynamic
(call_expression function: (identifier) @callee arguments: (arguments . (_) @argument)) @call
`

const packJavaScriptQuery = `
(field_definition property: (_) @name value: [(arrow_function body: (_) @body) (function_expression body: (_) @body)]) @method
`

const packTypedQuery = `
(public_field_definition name: (_) @name value: [(arrow_function body: (_) @body) (function_expression body: (_) @body)]) @method
(function_signature name: (_) @name) @func
(method_signature name: (_) @name) @method
(abstract_method_signature name: (_) @name) @method
(abstract_class_declaration name: (_) @name body: (_) @body) @class
(interface_declaration name: (_) @name body: (_) @body) @class
(type_alias_declaration name: (_) @name value: (object_type) @body) @var
(type_alias_declaration name: (_) @name) @var
(enum_declaration name: (_) @name body: (_) @body) @var
`

// packWordQuery and packTypeWordQuery find the identifiers of a tree that has
// a syntax error, where the lexical scan answers nothing.
const packWordQuery = `
(identifier) @name
(property_identifier) @name
(shorthand_property_identifier) @name
(private_property_identifier) @name
(comment) @comment
`

const packTypeWordQuery = `
(type_identifier) @name
`

// packNode is one declaration as the grammar gives it.
type packNode struct {
	kind              string
	start, end        int
	body              int // offset of the body field, or -1
	name              string
	outer             int // start of a decorated definition
	overload, anyBody bool
}

// loadScript parses one Python, TypeScript or JavaScript file into f. It
// returns the reason it could not.
func (p *packer) loadScript(f *packFile, python bool) string {
	var names [][2]int
	partial := false
	grammar, entry, query := "python", "tree_sitter_python", packPythonQuery
	if python {
		read, reason := extractor.ScanPythonLexical(p.ctx, f.src)
		if reason != "" {
			return packReason(reason)
		}
		names = read.Names
	} else {
		read, reason := extractor.ScanScriptLexical(p.ctx, f.path, f.src)
		if reason != "" && reason != extractor.ScriptSyntaxError {
			return packReason(reason)
		}
		names, partial = read.Names, reason != ""
		grammar, entry, query = "javascript", "tree_sitter_javascript", packScriptQuery+packJavaScriptQuery
		switch path.Ext(f.path) {
		case ".ts", ".mts", ".cts":
			grammar, entry, query = "typescript", "tree_sitter_typescript", packScriptQuery+packTypedQuery
		case ".tsx":
			grammar, entry, query = "typescript", "tree_sitter_tsx", packScriptQuery+packTypedQuery
		}
	}
	matches, err := p.query("pack", grammar, entry, query, f.src)
	if err != nil {
		return "unreadable"
	}
	if partial {
		// The parser recovers around an error, so the declarations it still
		// finds are used and the file is a stop.
		words := packWordQuery
		if grammar == "typescript" {
			words += packTypeWordQuery
		}
		found, err := p.query("pack-words", grammar, entry, words, f.src)
		if err != nil {
			return "unreadable"
		}
		for _, m := range found {
			for _, c := range m.Captures {
				if c.Name == "name" {
					names = append(names, [2]int{int(c.Node.StartByte), int(c.Node.EndByte)})
				}
			}
		}
		slices.SortFunc(names, func(a, b [2]int) int { return cmp.Compare(a[0], b[0]) })
	}
	s := &packScript{python: python, partial: partial, names: names, aliases: map[string]string{}, modules: map[string]bool{}}
	f.script = s
	nodes := map[[2]int]*packNode{}
	decorated := map[int]int{}
	var comments [][2]int
	var exports []tsengine.Node
	for _, m := range matches {
		at := map[string]tsengine.Node{}
		for _, c := range m.Captures {
			at[c.Name] = c.Node
		}
		text := func(name string) string { n := at[name]; return n.Text(f.src) }
		if n, ok := at["comment"]; ok {
			comments = append(comments, [2]int{int(n.StartByte), int(n.EndByte)})
		} else if n, ok := at["decorated"]; ok {
			decorated[int(at["inner"].StartByte)] = int(n.StartByte)
		} else if n, ok := at["from"]; ok {
			s.pythonFrom(f.src, n)
		} else if n, ok := at["import"]; ok {
			if python {
				s.pythonImport(f.src, n)
			} else {
				s.scriptImport(f.src, n, false)
			}
		} else if n, ok := at["export"]; ok {
			exports = append(exports, n)
			s.scriptImport(f.src, n, true)
		} else if n, ok := at["dynamic"]; ok {
			if a := at["argument"]; !quoted(a.Text(f.src)) {
				s.namedStops = append(s.namedStops, PackGap{Path: f.path, Line: n.Line(), Reason: packDynamicImport})
			}
		} else if n, ok := at["call"]; ok {
			callee := text("callee")
			switch {
			case python && (callee == "__import__" || callee == "import_module"),
				!python && callee == "require" && !quoted(text("argument")):
				s.namedStops = append(s.namedStops, PackGap{Path: f.path, Line: n.Line(), Reason: packDynamicImport})
			}
		} else {
			for _, kind := range []string{"func", "class", "method", "var", "assign"} {
				n, ok := at[kind]
				if !ok {
					continue
				}
				key := [2]int{int(n.StartByte), int(n.EndByte)}
				d := nodes[key]
				if d == nil {
					d = &packNode{kind: kind, start: key[0], end: key[1], body: -1, name: text("name")}
					nodes[key] = d
				}
				if body, ok := at["body"]; ok {
					d.body = int(body.StartByte)
				}
			}
		}
	}
	f.declare(nodes, decorated, comments, exports)
	return ""
}

func packReason(reason string) string {
	if reason == extractor.ScriptSyntaxError {
		return packSyntax
	}
	return reason
}

func quoted(s string) bool {
	return len(s) > 1 && strings.ContainsRune("'\"`", rune(s[0])) && !strings.Contains(s, "${")
}

func (p *packer) query(cache, grammar, entry, text string, src []byte) ([]tsengine.Match, error) {
	lease, err := tsengine.AcquireParser(p.ctx, "pack-"+entry, grammar, entry)
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached(cache).(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(text); err != nil {
			return nil, err
		}
		parser.SetCached(cache, query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return nil, err
	}
	defer tree.Close()
	return query.Run(tree)
}

// words splits an import clause into its comma separated entries, each a name
// and the name it is given.
func words(clause string) [][2]string {
	var out [][2]string
	for _, entry := range strings.Split(clause, ",") {
		fields := strings.Fields(entry)
		if len(fields) > 1 && fields[0] == "type" {
			fields = fields[1:]
		}
		switch {
		case len(fields) == 3 && fields[1] == "as":
			out = append(out, [2]string{fields[0], fields[2]})
		case len(fields) == 1:
			out = append(out, [2]string{fields[0], fields[0]})
		}
	}
	return out
}

// uncommented is the text of a statement without its line comments.
func uncommented(text, mark string) string {
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i], _, _ = strings.Cut(lines[i], mark)
	}
	return strings.Join(lines, "\n")
}

func (s *packScript) pythonFrom(src []byte, n tsengine.Node) {
	// The keyword, not the letters in a module's name.
	parts := importWord.Split(uncommented(n.Text(src), "#"), 2)
	if len(parts) != 2 {
		return
	}
	clause := parts[1]
	link := packLink{line: n.Line(), endLine: n.Line() + bytes.Count(src[n.StartByte:n.EndByte], []byte("\n")), reexport: true}
	clause = strings.NewReplacer("(", " ", ")", " ", "\\", " ").Replace(clause)
	if strings.TrimSpace(clause) == "*" {
		link.star = true
	}
	for _, w := range words(clause) {
		link.names = append(link.names, [2]string{w[1], w[0]})
		s.modules[w[1]] = true
		if w[0] != w[1] {
			s.aliases[w[1]] = w[0]
		}
	}
	s.links = append(s.links, link)
}

func (s *packScript) pythonImport(src []byte, n tsengine.Node) {
	clause := strings.TrimPrefix(uncommented(n.Text(src), "#"), "import")
	for _, w := range words(strings.ReplaceAll(clause, "\\", " ")) {
		// import a.b binds a, and a.b is then a module too.
		for name := w[1]; name != ""; name = name[:max(strings.LastIndexByte(name, '.'), 0)] {
			s.modules[name] = true
		}
	}
	s.links = append(s.links, packLink{line: n.Line(), endLine: n.Line()})
}

// scriptImport reads an import statement, or an export statement that names
// another module or lists local names.
func (s *packScript) scriptImport(src []byte, n tsengine.Node, export bool) {
	text := strings.TrimSpace(uncommented(n.Text(src), "//"))
	head := text
	if export {
		rest := strings.TrimSpace(strings.TrimPrefix(text, "export"))
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "type "))
		if !strings.HasPrefix(rest, "{") && !strings.HasPrefix(rest, "*") {
			return // a declaration
		}
		head = rest
	}
	link := packLink{line: n.Line(), endLine: n.Line() + bytes.Count(src[n.StartByte:n.EndByte], []byte("\n")), reexport: export}
	open, closing := strings.IndexByte(head, '{'), strings.IndexByte(head, '}')
	if open >= 0 && closing > open {
		for _, w := range words(head[open+1 : closing]) {
			local, origin := w[1], w[0]
			link.names = append(link.names, [2]string{local, origin})
			if local != origin && !export {
				s.aliases[local] = origin
			}
		}
		head = head[:open]
	} else if export {
		if strings.HasPrefix(head, "*") {
			fields := strings.Fields(head)
			if len(fields) > 2 && fields[1] == "as" {
				s.modules[fields[2]] = true
			}
			link.star = true
		}
		head = ""
	}
	if !export {
		head, _, _ = strings.Cut(strings.TrimPrefix(strings.TrimPrefix(head, "import"), " type "), " from ")
		for _, entry := range strings.Split(head, ",") {
			switch fields := strings.Fields(entry); {
			case len(fields) == 3 && fields[0] == "*":
				s.modules[fields[2]] = true
			case len(fields) == 1 && !strings.ContainsAny(fields[0], "'\"{"):
				s.aliases[fields[0]] = "default"
				link.names = append(link.names, [2]string{fields[0], "default"})
			}
		}
	}
	s.links = append(s.links, link)
}

// declare turns the grammar's declarations into those of the pack: the ones no
// function holds, and the methods of classes.
func (f *packFile) declare(nodes map[[2]int]*packNode, decorated map[int]int, comments [][2]int, exports []tsengine.Node) {
	all := make([]*packNode, 0, len(nodes))
	for _, n := range nodes {
		all = append(all, n)
	}
	slices.SortFunc(all, func(a, b *packNode) int { return cmp.Or(cmp.Compare(a.start, b.start), cmp.Compare(b.end, a.end)) })
	slices.SortFunc(comments, func(a, b [2]int) int { return cmp.Compare(a[1], b[1]) })
	python := f.script.python
	var open []*packNode // the declarations that hold the one at hand
	made := map[*packNode]*packDecl{}
	var last *packDecl
	var lastNode *packNode
	for _, n := range all {
		for len(open) > 0 && open[len(open)-1].end < n.end {
			open = open[:len(open)-1]
		}
		var parent *packNode
		inside := false
		for _, o := range open {
			if o.kind == "class" {
				parent = o
			} else {
				inside = true
			}
		}
		if len(open) > 0 {
			parent = open[len(open)-1]
		}
		open = append(open, n)
		if inside || n.name == "" || parent != nil && (parent.kind != "class" || n.kind == "var") {
			continue
		}
		first := n.start
		if outer, ok := decorated[n.start]; ok {
			first = outer
			n.overload = bytes.Contains(f.src[outer:n.start], []byte("overload"))
		}
		first = f.documented(first, comments)
		d := &packDecl{file: f, name: n.name, start: f.lineStart(first), end: f.lineEnd(n.end - 1)}
		if !python {
			d.code = f.uncommentedStart(d.start, n.start, comments)
		}
		d.header, d.bodyStart = d.end, d.end
		if parent != nil {
			d.parent = made[parent]
			if d.parent != nil {
				d.recv = d.parent.name
			}
		}
		for _, e := range exports {
			if int(e.StartByte) < n.start && int(e.EndByte) >= n.end && bytes.Contains(f.src[e.StartByte:n.start], []byte("default")) {
				d.isDefault = true
			}
		}
		if n.body >= 0 {
			f.splitScript(d, n.body)
		}
		// Overload signatures belong to the header of their symbol.
		if last != nil && last.name == d.name && last.recv == d.recv &&
			(python && lastNode.overload || !python && lastNode.body < 0 && (lastNode.kind == "func" || lastNode.kind == "method")) {
			if d.bodyStart == d.end {
				last.header = d.end
			} else {
				last.header = d.header
			}
			last.end, last.bodyStart = d.end, d.bodyStart
			last.isDefault = last.isDefault || d.isDefault
			lastNode = n
			f.measure(last)
			made[n] = last
			continue
		}
		f.measure(d)
		f.decls = append(f.decls, d)
		made[n], last, lastNode = d, d, n
	}
}

func (f *packFile) measure(d *packDecl) {
	from, _ := f.index.Range(d.start, d.end)
	d.line, d.endLine = int(from.Line), int(from.EndLine)
}

// documented moves first back over the comments and decorators on the lines
// directly above it.
func (f *packFile) documented(first int, comments [][2]int) int {
	for i := len(comments) - 1; i >= 0; i-- {
		c := comments[i]
		if c[1] > first {
			continue
		}
		between := strings.TrimSpace(string(f.src[c[1]:first]))
		if between != "" && between != "export" && between != "export default" ||
			bytes.Count(f.src[c[1]:first], []byte("\n")) > 1 {
			break
		}
		if len(bytes.TrimSpace(f.src[f.lineStart(c[0]):c[0]])) != 0 {
			break
		}
		first = c[0]
	}
	return first
}

// uncommentedStart is the first line from start that is past the comments
// before the declaration at node. Decorators stay.
func (f *packFile) uncommentedStart(start, node int, comments [][2]int) int {
	at := start
	for _, c := range comments {
		if c[0] >= at && c[1] <= node && f.src[c[0]] == '/' {
			next := c[1] + len(f.src[c[1]:node]) - len(bytes.TrimLeft(f.src[c[1]:node], " \t\r\n"))
			at = f.lineStart(next)
		}
	}
	return at
}

// splitScript ends the header where the body field starts: at the line of an
// opening bracket, or on the line before an indented block.
func (f *packFile) splitScript(d *packDecl, body int) {
	if !f.script.python && strings.IndexByte("{[(", f.src[body]) >= 0 {
		f.cut(d, f.lineEnd(body))
		return
	}
	line := f.lineStart(body)
	if line == 0 || len(bytes.TrimSpace(f.src[line:body])) != 0 {
		return
	}
	f.cut(d, len(bytes.TrimRight(f.src[:line], " \t\r\n")))
}

func (f *packFile) cut(d *packDecl, at int) {
	if at > d.start && at < d.end {
		d.header, d.bodyStart = at, f.lineEnd(at)+1
	}
}

// targets is the in-tree script files the statement of a link imports.
func (p *packer) targets(f *packFile, link packLink) []string {
	var out []string
	for _, e := range p.edges[f.path] {
		if e.Resolution != deps.ResolvedFile || e.Line < link.line || e.Line > link.endLine || e.To == f.path {
			continue
		}
		if _, ok := scriptExt(e.To); ok && p.listed(e.To) {
			out = append(out, e.To)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (p *packer) listed(name string) bool {
	_, ok := slices.BinarySearch(p.tree.Inventory, name)
	return ok
}

// imported is the in-tree files f imports or re-exports.
func (p *packer) imported(f *packFile) []string {
	var out []string
	for _, e := range p.edges[f.path] {
		if e.Resolution != deps.ResolvedFile || e.Line == 0 || e.To == f.path {
			continue
		}
		if _, ok := scriptExt(e.To); ok && p.listed(e.To) {
			out = append(out, e.To)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// exported is the top-level declarations name means in f, or in a file f
// re-exports it from. One re-export is followed.
func (p *packer) exported(f *packFile, name string) []*packDecl {
	own := func(f *packFile, name string) []*packDecl {
		var out []*packDecl
		for _, d := range f.decls {
			if d.recv == "" && (d.name == name || name == "default" && d.isDefault) {
				out = append(out, d)
			}
		}
		return out
	}
	out := own(f, name)
	for _, link := range f.script.links {
		if !link.reexport {
			continue
		}
		wanted := []string{}
		if link.star {
			wanted = append(wanted, name)
		}
		for _, n := range link.names {
			if n[0] == name {
				wanted = append(wanted, n[1])
			}
		}
		if len(wanted) == 0 {
			continue
		}
		for _, to := range p.targets(f, link) {
			if g := p.load(to); g != nil {
				for _, w := range wanted {
					out = append(out, own(g, w)...)
				}
			}
		}
	}
	return out
}

type packUse struct {
	name, qualifier string
	attribute       bool
}

// uses lists the names a declaration writes.
func (d *packDecl) uses() []packUse {
	f := d.file
	at, _ := slices.BinarySearchFunc(f.script.names, d.start, func(s [2]int, start int) int { return cmp.Compare(s[0], start) })
	seen := map[packUse]bool{}
	var out []packUse
	word := func(end int) string {
		start := end
		for start > 0 && (f.src[start-1] == '_' || f.src[start-1] == '$' || isAlnum(f.src[start-1])) {
			start--
		}
		return string(f.src[start:end])
	}
	// dotted is the chain of plain names that ends at end.
	dotted := func(end int) string {
		var chain []string
		for {
			name := word(end)
			chain = append(chain, name)
			before := bytes.TrimRight(f.src[:end-len(name)], " \t\r\n")
			if name == "" || len(before) < 2 || before[len(before)-1] != '.' || before[len(before)-2] == '.' {
				break
			}
			end = len(bytes.TrimRight(before[:len(before)-1], " \t\r\n?!"))
		}
		slices.Reverse(chain)
		return strings.Join(chain, ".")
	}
	for _, s := range f.script.names[at:] {
		if s[0] >= d.end {
			break
		}
		u := packUse{name: string(f.src[s[0]:s[1]])}
		before := bytes.TrimRight(f.src[:s[0]], " \t\r\n")
		if n := len(before); n > 1 && before[n-1] == '.' && before[n-2] != '.' {
			u.attribute = true
			u.qualifier = dotted(len(bytes.TrimRight(before[:n-1], " \t\r\n?!")))
		}
		if !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}
	return out
}

func isAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// packScriptCandidates is the declarations of Python, TypeScript and JavaScript
// files whose names the anchored ones write: first those written directly or
// through a module name, then the methods an attribute may mean, the least
// ambiguous and smallest first. They are searched in the same file and in the
// in-tree files it imports, through one re-export.
func (p *packer) packScriptCandidates(held []*packDecl) []*packDecl {
	type rank struct{ tier, ambiguity int }
	ranks := map[*packDecl]rank{}
	isHeld := map[*packDecl]bool{}
	for _, d := range held {
		isHeld[d] = true
	}
	note := func(found []*packDecl, tier int) {
		for _, d := range found {
			r := rank{tier, len(found)}
			old, ok := ranks[d]
			if !isHeld[d] && (!ok || cmp.Or(cmp.Compare(r.tier, old.tier), cmp.Compare(r.ambiguity, old.ambiguity)) < 0) {
				ranks[d] = r
			}
		}
	}
	for _, from := range held {
		f := from.file
		if f.script == nil {
			continue
		}
		files := []*packFile{f}
		for _, name := range p.imported(f) {
			if g := p.load(name); g != nil {
				files = append(files, g)
			}
		}
		// The methods are those of these files and of what they re-export.
		members := slices.Clone(files)
		for _, g := range files[1:] {
			for _, link := range g.script.links {
				if link.reexport {
					for _, to := range p.targets(g, link) {
						if h := p.load(to); h != nil && !slices.Contains(members, h) {
							members = append(members, h)
						}
					}
				}
			}
		}
		for _, u := range from.uses() {
			name := u.name
			if !u.attribute {
				if origin := f.script.aliases[name]; origin != "" {
					name = origin
				}
				var found []*packDecl
				for i, g := range files {
					if i == 0 {
						for _, d := range g.decls {
							if d.recv == "" && d.name == u.name {
								found = append(found, d)
							}
						}
						continue
					}
					found = append(found, p.exported(g, name)...)
				}
				note(distinct(found), 0)
				continue
			}
			if u.qualifier == "self" || u.qualifier == "cls" || u.qualifier == "this" {
				var own []*packDecl
				for _, d := range f.decls {
					if d.name == name && d.recv != "" && d.recv == from.recv {
						own = append(own, d)
					}
				}
				if len(own) > 0 {
					note(own, 0)
					continue
				}
			}
			if f.script.modules[u.qualifier] {
				var found []*packDecl
				for _, g := range files[1:] {
					found = append(found, p.exported(g, name)...)
				}
				note(distinct(found), 0)
			}
			var methods []*packDecl
			for _, g := range members {
				for _, d := range g.decls {
					if d.recv != "" && d.name == name {
						methods = append(methods, d)
					}
				}
			}
			note(methods, 1)
		}
	}
	out := make([]*packDecl, 0, len(ranks))
	for d := range ranks {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b *packDecl) int {
		return cmp.Or(cmp.Compare(ranks[a].tier, ranks[b].tier), cmp.Compare(ranks[a].ambiguity, ranks[b].ambiguity),
			cmp.Compare(a.header-a.start, b.header-b.start),
			cmp.Compare(a.file.path, b.file.path), cmp.Compare(a.start, b.start))
	})
	return out
}

func distinct(found []*packDecl) []*packDecl {
	seen := map[*packDecl]bool{}
	return slices.DeleteFunc(found, func(d *packDecl) bool {
		old := seen[d]
		seen[d] = true
		return old
	})
}

// scriptReferrers is the Python, TypeScript and JavaScript declarations that
// write the name of an anchored one, in path and line order. A file can name it
// when it is the same file, or imports it directly or through one re-export.
func (p *packer) scriptReferrers(held []*packDecl) []*packDecl {
	isHeld := map[*packDecl]bool{}
	wanted := map[string]bool{}
	for _, d := range held {
		isHeld[d] = true
		if d.file.script != nil {
			wanted[d.file.path] = true
		}
	}
	if len(wanted) == 0 {
		return nil
	}
	// The files that re-export a held one.
	through := map[string][]string{}
	for _, name := range p.tree.Inventory {
		if _, ok := scriptExt(name); !ok || !slices.ContainsFunc(p.edges[name], func(e deps.Edge) bool { return wanted[e.To] }) {
			continue
		}
		if f := p.load(name); f != nil {
			for _, link := range f.script.links {
				if link.reexport {
					for _, to := range p.targets(f, link) {
						if wanted[to] {
							through[name] = append(through[name], to)
						}
					}
				}
			}
		}
	}
	var out []*packDecl
	for _, name := range p.tree.Inventory {
		if _, ok := scriptExt(name); !ok {
			continue
		}
		near := map[string]bool{}
		if wanted[name] {
			near[name] = true
		}
		for _, e := range p.edges[name] {
			if wanted[e.To] {
				near[e.To] = true
			}
			for _, to := range through[e.To] {
				near[to] = true
			}
		}
		if len(near) == 0 {
			continue
		}
		f := p.load(name)
		if f == nil {
			continue
		}
		for _, d := range f.decls {
			if isHeld[d] {
				continue
			}
			written := d.uses()
			if slices.ContainsFunc(held, func(h *packDecl) bool {
				return near[h.file.path] && slices.ContainsFunc(written, func(u packUse) bool {
					if h.recv != "" {
						return u.attribute && u.name == h.name
					}
					local := u.name
					if origin := f.script.aliases[local]; origin != "" && !u.attribute {
						local = origin
					}
					return (local == h.name || local == "default" && h.isDefault) &&
						(!u.attribute || f.script.modules[u.qualifier])
				})
			}) {
				out = append(out, d)
			}
		}
	}
	return out
}

// scriptStops lists what the imports of the anchored files leave open.
func (p *packer) scriptStops(held []*packDecl) []PackGap {
	var out []PackGap
	if !slices.ContainsFunc(held, func(d *packDecl) bool { return d.file.script != nil }) {
		return nil
	}
	seen := map[*packFile]bool{}
	for _, d := range held {
		f := d.file
		if f.script == nil || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f.script.namedStops...)
		for _, link := range f.script.links {
			if link.star && len(p.targets(f, link)) == 0 {
				out = append(out, PackGap{Path: f.path, Line: link.line, Reason: packStarImport})
			}
		}
	}
	for name := range p.scriptTried {
		if f := p.files[name]; f != nil && f.script.partial {
			out = append(out, PackGap{Path: name, Reason: packSyntax})
		}
		if reason := p.unread[name]; reason != "" {
			out = append(out, PackGap{Path: name, Reason: reason})
		}
	}
	return out
}

// loadSource reads the source of one tree file into a packFile, or records why
// it is unread.
func (p *packer) loadSource(name string) *packFile {
	info, err := fs.Lstat(p.fsys, name)
	if err != nil || !info.Mode().IsRegular() {
		p.unread[name] = "unreadable"
		return nil
	}
	if info.Size() > lang.DefaultMaxFileBytes {
		p.unread[name] = "file-too-large"
		return nil
	}
	src, err := fs.ReadFile(p.fsys, name)
	if err != nil {
		p.unread[name] = "unreadable"
		return nil
	}
	return &packFile{path: name, dir: path.Dir(name), src: src, index: lang.NewSourceIndex(src)}
}
