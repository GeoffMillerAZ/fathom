package extractor

import (
	"bytes"
	"cmp"
	"math"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync/atomic"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The doc-span binder (LX-6 Phase 2, the F15-R4 rule) runs only for the
// standalone door's DocSpans want, never on the product path (F52-R2). It
// reads, per definition, the run of own-line comments that ends on the line
// directly above the definition's lead, in the dialect's doc form:
//
//   - R1 a run is own-line comments (a comment before one on its line is not
//     code) with no blank line inside;
//   - R2 its last line is the line directly above the lead, the earliest start
//     of the definition and its wrappers: a template, attributes, annotations,
//     decorators, export/default and the const/let/var keyword;
//   - R3 a comment of another form ends the run, and nothing binds when it is
//     the one directly above the lead;
//   - R4 a comment after code on its line ends the run, and one on the lead
//     line before the lead makes the definition read 0;
//   - R5 a doc-form own-line comment in the prefix, after the lead line and up
//     to the name, outside any (...) or {...}, makes it read 0, and so does
//     one the compiler reports there (prefix_doc_line): for csharp any doc
//     trivia after the first token that leads a token before the name, for
//     rust any outer doc comment after the lead at the item's level (not in
//     an attribute's tokens), on the lead line too, own-line or not;
//   - R6 one run binds one definition, the first by lead line, lead column,
//     name line, name column, then name.
//
// Kotlin, PHP and Ruby follow their own documentation readers instead of
// R1-R6 (bindCommentDocs).
//
// Bash has its own comment lines and lead (bindBashDocs).
//
// Python binds its docstring instead: the string that is the first statement
// of a module, class or def body. A module symbol the engine mints for
// javascript, typescript or cpp, and every definition of an injected range,
// reads 0 (design A cases 7 and 8).

// tsDocSpanQueryRuns counts the doc-span query runs in this process and
// tsDocSpanReads the binder runs (a dialect whose rule needs no query still
// reads the text). The product path runs neither (F52-R2); a test reads both.
var (
	tsDocSpanQueryRuns atomic.Int64
	tsDocSpanReads     atomic.Int64
)

// tsDocRule is one dialect's doc-span rule: the doc form (nil reads the
// docstring) and the query of its lead wrappers, prefix nodes and docstrings
// ("" runs none).
//
// The query's captures: @doc.lead with @doc.of in one match is a wrapper whose
// start leads the node it wraps (the chain walk of tsSignatureLeads, keyed by
// start byte); a lone @doc.prefix is a node (an attribute, a decorator) that
// leads the node after it when only white space and comments lie between;
// @doc.owner with @doc.body is a python body, @doc.stmt with @doc.string (and
// each @doc.part of a concatenated string) a statement that may be its
// docstring; a lone @doc.comment is a comment R5's native half reads.
type tsDocRule struct {
	form  func(text []byte) bool
	query string
	walk  bool // bound by bindCommentDocs, over the tree's comment nodes
}

const tsDocJSQuery = `
(export_statement declaration: (_) @doc.of) @doc.lead
(export_statement value: (_) @doc.of) @doc.lead
(lexical_declaration (variable_declarator) @doc.of) @doc.lead
(variable_declaration (variable_declarator) @doc.of) @doc.lead
(decorator) @doc.prefix
`

var tsDocRules = map[string]*tsDocRule{
	"c":          {form: docFormAny},
	"cpp":        {form: docFormAny, query: `(template_declaration (_) @doc.of) @doc.lead`},
	"java":       {form: docFormJavadoc},
	"csharp":     {form: docFormSlashOrStar, query: tsDocCSharpQuery},
	"javascript": {form: docFormJavadoc, query: tsDocJSQuery},
	"typescript": {form: docFormJavadoc, query: tsDocJSQuery + `(ambient_declaration (_) @doc.of) @doc.lead`},
	"rust":       {form: docFormSlashOrStar, query: `(attribute_item) @doc.prefix (line_comment) @doc.comment (block_comment) @doc.comment`},
	"python":     {query: tsDocPythonQuery},
	"bash":       bashDocRule,
	"kotlin":     {form: docFormJavadoc, walk: true},
	"php":        {form: docFormJavadoc, query: tsDocPHPQuery, walk: true},
	"ruby":       {form: docFormHashBlock, query: tsDocRubyQuery, walk: true},
}

const tsDocPHPQuery = `
(property_declaration (property_element) @doc.of) @doc.lead
(const_declaration (const_element) @doc.of) @doc.lead
`

const tsDocRubyQuery = `
(call arguments: (argument_list [(method) (singleton_method) (simple_symbol)] @doc.of)) @doc.lead
(superclass (call receiver: (_)) @doc.eater)
`

const tsDocCSharpQuery = `
(comment) @doc.comment
(field_declaration (variable_declaration (variable_declarator) @doc.of)) @doc.lead
(event_field_declaration (variable_declaration (variable_declarator) @doc.of)) @doc.lead
`

const tsDocPythonQuery = `
(function_definition body: (block) @doc.body) @doc.owner
(class_definition body: (block) @doc.body) @doc.owner
(expression_statement (string) @doc.string) @doc.stmt
(expression_statement (concatenated_string (string) @doc.part) @doc.string) @doc.stmt
(expression_statement (parenthesized_expression (string) @doc.string)) @doc.stmt
(expression_statement (parenthesized_expression (concatenated_string (string) @doc.part) @doc.string)) @doc.stmt
`

// tsDocSpanDialect reports whether the dialect has a doc-span rule: the tree-sitter
// dialects of LX-6 Phase 2 and bash. Go binds in pkg/lang (Phase 1).
func tsDocSpanDialect(id string) bool { return tsDocRules[id] != nil }

// docFormAny is c and cpp: every comment is a doc form.
func docFormAny([]byte) bool { return true }

// docFormJavadoc is java, javascript and typescript: /** */, not /**/ (I6: /***
// is a doc form).
func docFormJavadoc(t []byte) bool {
	return bytes.HasPrefix(t, []byte("/**")) && !bytes.HasPrefix(t, []byte("/**/"))
}

// docFormSlashOrStar is csharp and rust: /// (not ////) and /** */ (not /***,
// not /**/). Rust's inner //! and /*! */ are neither.
func docFormSlashOrStar(t []byte) bool {
	if bytes.HasPrefix(t, []byte("///")) {
		return !bytes.HasPrefix(t, []byte("////"))
	}
	return bytes.HasPrefix(t, []byte("/**")) && !bytes.HasPrefix(t, []byte("/***")) && !bytes.HasPrefix(t, []byte("/**/"))
}

// docFormHashBlock is ruby: a # line comment or an =begin block that is not a
// magic comment or a line that only holds an RDoc on/off directive.
func docFormHashBlock(t []byte) bool {
	if bytes.HasPrefix(t, []byte("=begin")) {
		return true
	}
	return bytes.HasPrefix(t, []byte("#")) && !rubyMagicComment.Match(t) && !rubyDocSwitch.Match(t)
}

var rubyDocSwitch = regexp.MustCompile(`^#+\s*(--|\+\+|:(stopdoc|startdoc|nodoc|doc|enddoc):(\s*all)?)\s*$`)

// rubyVisibilityLines is a line that holds only a visibility keyword.
var rubyVisibilityLines = regexp.MustCompile(`(?m)^[ \t]*(private|protected|public|module_function)[ \t\r]*$`)

// rubyConstantAlias is a line that names one constant after another: RDoc
// documents the alias with its target's comment, not the one above it.
var rubyConstantAlias = regexp.MustCompile(`^\s*[A-Z]\w*\s*=\s*(::)?[A-Z]\w*(::[A-Z]\w*)*\s*(#.*)?$`)

var rubyMagicComment = regexp.MustCompile(`(?i)^#(!|\s*-\*-.*-\*-|\s*(frozen[-_]string[-_]literal|(en)?coding|warn[-_]indent|shareable[-_]constant[-_]value)\s*:)`)

// rubyDocWrappers are the calls whose lead is the lead of a method or symbol
// they take, as RDoc reads them. Any other call (memoize def) is code.
var rubyDocWrappers = []string{"private", "protected", "public", "module_function", "private_class_method", "public_class_method", "attr", "attr_reader", "attr_writer", "attr_accessor"}

// kotlinComments lexes src for its comments, in order. The tree cannot answer:
// the grammar's scanner drops some comments (before `enum class`, above a //
// line). Block comments nest. Strings, their ${} templates, character literals
// and backquoted names are code. ok is false when a comment or a literal does
// not end, so nothing binds.
func kotlinComments(src []byte) (out []tsengine.Node, ok bool) {
	var stack []byte // '"' a string, 'R' a raw string, '{' a brace of code
	top := func() byte {
		if len(stack) == 0 {
			return 0
		}
		return stack[len(stack)-1]
	}
	for i := 0; i < len(src); {
		rest := src[i:]
		if t := top(); t == '"' || t == 'R' {
			switch {
			case t == '"' && rest[0] == '\\':
				i += 2
			case t == '"' && rest[0] == '"':
				stack, i = stack[:len(stack)-1], i+1
			case t == 'R' && bytes.HasPrefix(rest, []byte(`"""`)) && (len(rest) == 3 || rest[3] != '"'):
				stack, i = stack[:len(stack)-1], i+3
			case bytes.HasPrefix(rest, []byte("${")):
				stack, i = append(stack, '{'), i+2
			default:
				i++
			}
			continue
		}
		start := i
		switch {
		case bytes.HasPrefix(rest, []byte("//")):
			if e := bytes.IndexByte(rest, '\n'); e >= 0 {
				i += e
			} else {
				i = len(src)
			}
			out = append(out, tsengine.Node{StartByte: uint32(start), EndByte: uint32(i)})
		case bytes.HasPrefix(rest, []byte("/*")):
			depth := 0
			for i < len(src) {
				if bytes.HasPrefix(src[i:], []byte("/*")) {
					depth, i = depth+1, i+2
				} else if bytes.HasPrefix(src[i:], []byte("*/")) {
					depth, i = depth-1, i+2
					if depth == 0 {
						break
					}
				} else {
					i++
				}
			}
			if depth != 0 {
				return nil, false
			}
			out = append(out, tsengine.Node{StartByte: uint32(start), EndByte: uint32(i)})
		case bytes.HasPrefix(rest, []byte(`"""`)):
			stack, i = append(stack, 'R'), i+3
		case rest[0] == '"':
			stack, i = append(stack, '"'), i+1
		case rest[0] == '\'' || rest[0] == '`':
			j := 1
			for j < len(rest) && rest[j] != rest[0] && rest[j] != '\n' {
				if rest[j] == '\\' && rest[0] == '\'' {
					j++
				}
				j++
			}
			if j >= len(rest) || rest[j] != rest[0] {
				return nil, false
			}
			i += j + 1
		case rest[0] == '{':
			stack, i = append(stack, '{'), i+1
		case rest[0] == '}':
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			i++
		default:
			i++
		}
	}
	return out, len(stack) == 0 || top() == '{'
}

// bindCommentDocs binds kotlin, php and ruby over the tree's comment nodes, so
// a ?>, a string or a heredoc between a comment and a declaration is code and
// ends the walk. From the lead it goes back over comments and white space.
// kotlin (the PSI parser) and php (php-parser) take the nearest /** */, across
// blank lines and other comments, a comment after code included; kotlin also
// takes, when there is none, one between the declaration's start and its name,
// outside any (...) (after an annotation or a modifier). ruby (RDoc) takes the nearest unbroken block of own-line
// comments, magic comments left out, across blank lines before the lead.
func bindCommentDocs(spans []DocSpan, defs []*tsDef, matches []tsengine.Match, comments []tsengine.Node, src []byte, text docText, rules *tsDialectRules, form func([]byte) bool) {
	wrapper := map[uint32]uint32{} // wrapped node's start -> wrapper's start
	eaten := map[int]bool{}        // ruby: comment lines RDoc takes with a class line
	for _, m := range matches {
		if c, ok := tsCaptureOf(m, "doc.eater"); ok {
			line, col := text.pos(c.EndByte)
			if len(bytes.TrimSpace(text.lines[line-1][min(col-1, len(text.lines[line-1])):])) == 0 {
				eaten[line+1] = true
			}
			continue
		}
		lead, okLead := tsCaptureOf(m, "doc.lead")
		of, okOf := tsCaptureOf(m, "doc.of")
		if !okLead || !okOf || lead.StartByte >= of.StartByte {
			continue
		}
		if rules.id == "ruby" {
			word := src[lead.StartByte:of.StartByte]
			if i := bytes.IndexAny(word, " \t("); i >= 0 {
				word = word[:i]
			}
			if !slices.Contains(rubyDocWrappers, string(word)) {
				continue
			}
		}
		wrapper[of.StartByte] = lead.StartByte
	}
	ownLine := func(c tsengine.Node) bool {
		line, col := text.pos(c.StartByte)
		return len(bytes.TrimSpace(text.lines[line-1][:min(col-1, len(text.lines[line-1]))])) == 0
	}
	// before is the index of the comment that only white space separates from at, or -1.
	before := func(at uint32) int {
		k := sort.Search(len(comments), func(i int) bool { return comments[i].StartByte >= at }) - 1
		if k < 0 || comments[k].EndByte > at {
			return -1
		}
		gap := src[comments[k].EndByte:at]
		if rules.id == "ruby" {
			gap = rubyVisibilityLines.ReplaceAll(gap, nil) // RDoc reads across them
		}
		if len(bytes.TrimSpace(gap)) != 0 {
			return -1
		}
		return k
	}
	// lastLine is the line of c's last byte that is not white space.
	lastLine := func(c tsengine.Node) int {
		end := c.StartByte + uint32(len(bytes.TrimRight(src[c.StartByte:c.EndByte], " \t\r\n")))
		return text.line(end - 1)
	}
	above := func(at uint32) (DocSpan, uint32) {
		for k := before(at); k >= 0; k = before(comments[k].StartByte) {
			c := comments[k]
			if rules.id != "ruby" {
				if form(src[c.StartByte:c.EndByte]) {
					return DocSpan{Line: text.line(c.StartByte), EndLine: lastLine(c)}, c.StartByte
				}
				continue
			}
			var span DocSpan
			var key uint32
			for ; k >= 0 && ownLine(comments[k]); k-- {
				c = comments[k]
				if form(src[c.StartByte:c.EndByte]) {
					if span.EndLine == 0 {
						span.EndLine, key = lastLine(c), c.StartByte
					}
					span.Line = text.line(c.StartByte)
				}
				if k == 0 || before(c.StartByte) != k-1 || text.line(c.StartByte)-lastLine(comments[k-1]) > 1 {
					break
				}
			}
			// RDoc loses the line under a superclass such as Struct.new(:a), so the block reads none.
			if eaten[span.Line] {
				return DocSpan{}, 0
			}
			return span, key
		}
		return DocSpan{}, 0
	}
	type cand struct {
		i         int
		lead, key uint32
		span      DocSpan
	}
	var bound []cand
	for i, d := range defs {
		if isMintedModule(d, rules) {
			continue
		}
		if rules.id == "ruby" {
			// RDoc documents a constant alias with its target's comment, which is not read here.
			if rubyConstantAlias.Match(text.lines[text.line(d.nameStart)-1]) {
				continue
			}
		}
		span, key := above(d.start)
		lead := d.start
		if w, ok := wrapper[d.start]; ok && span.Line == 0 {
			lead = w
			span, key = above(w)
		}
		if span.Line == 0 && rules.id == "kotlin" {
			k := sort.Search(len(comments), func(i int) bool { return comments[i].StartByte >= d.start })
			depth, at := 0, d.start
			for ; k < len(comments) && comments[k].StartByte < d.nameStart; k++ {
				c := comments[k]
				gap := src[at:c.StartByte]
				depth, at = depth+bytes.Count(gap, []byte("("))-bytes.Count(gap, []byte(")")), c.EndByte
				if depth == 0 && form(src[c.StartByte:c.EndByte]) {
					span, key = DocSpan{Line: text.line(c.StartByte), EndLine: lastLine(c)}, c.StartByte
					break
				}
			}
		}
		if span.Line != 0 {
			bound = append(bound, cand{i, lead, key, span})
		}
	}
	// One comment binds one lead: the first. ruby's attr_accessor :a, :b is one
	// lead with two declarations, and both have the comment.
	slices.SortStableFunc(bound, func(a, b cand) int {
		return cmp.Or(cmp.Compare(a.key, b.key), cmp.Compare(a.lead, b.lead), cmp.Compare(defs[a.i].nameStart, defs[b.i].nameStart))
	})
	first := 0
	for k, c := range bound {
		if c.key != bound[first].key {
			first = k
		}
		if k == first || (rules.id == "ruby" && c.lead == bound[first].lead) {
			spans[c.i] = c.span
		}
	}
}

// readTSDocSpans is the doc span of each definition, indexed like defs, read
// from the parse text src and its tree. Caller holds e.mu.
func readTSDocSpans(p *tsengine.Parser, tree *tsengine.Tree, rules *tsDialectRules, src []byte, defs []*tsDef) ([]DocSpan, error) {
	tsDocSpanReads.Add(1)
	spans := make([]DocSpan, len(defs))
	rule := tsDocRules[rules.id]
	if rule == nil || len(defs) == 0 {
		return spans, nil
	}
	var matches []tsengine.Match
	if rule.query != "" {
		key := "doc-spans:" + rules.id
		q, ok := p.Cached(key).(*tsengine.Query)
		if !ok {
			var err error
			if q, err = p.CompileQuery(rule.query); err != nil {
				return nil, err
			}
			p.SetCached(key, q)
		}
		tsDocSpanQueryRuns.Add(1)
		var err error
		if matches, err = q.Run(tree); err != nil {
			return nil, err
		}
	}
	text := newDocText(src)
	if rule.walk {
		var comments []tsengine.Node
		if rules.id == "kotlin" {
			var ok bool
			if comments, ok = kotlinComments(src); !ok {
				return spans, nil
			}
		} else {
			var err error
			if comments, err = tsComments(p, tree); err != nil {
				return nil, err
			}
		}
		bindCommentDocs(spans, defs, matches, comments, src, text, rules, rule.form)
		return spans, nil
	}
	if rules.id == "bash" {
		bindBashDocs(spans, defs, src, text)
		return spans, nil
	}
	if rule.form == nil {
		bindPythonDocstrings(spans, defs, matches, src, text, rules)
		return spans, nil
	}
	leads := newDocLeads(matches, src)
	type cand struct {
		i                 int
		leadLine, leadCol int
		nameLine, nameCol int
		first, last       int
		name              string
	}
	var bound []cand
	var macros macroEvents // c, cpp: built on the first folded macro line
	for i, d := range defs {
		// I4: the minted module symbol starts at byte 0, so nothing is above
		// its lead and it reads 0 by the rule itself (K494: no skip needed).
		lead := leads.leadOf(d.start)
		leadLine, leadCol := text.pos(lead)
		nameLine, nameCol := text.pos(d.nameStart)
		first, last := text.rule(rule.form, leadLine, leadCol, nameLine, nameCol)
		if first == 0 || leads.nativePrefixDoc(rules.id, rule.form, lead, d) ||
			text.preprocessorBreak(rules.id, leadLine, leadCol, nameLine, nameCol, nameToken(src, d.nameStart), &macros) {
			continue
		}
		bound = append(bound, cand{i, leadLine, leadCol, nameLine, nameCol, first, last, d.name})
	}
	// R6: of the definitions one run binds, the first by start keeps it.
	slices.SortFunc(bound, func(a, b cand) int {
		return cmp.Or(cmp.Compare(a.first, b.first), cmp.Compare(a.last, b.last),
			cmp.Compare(a.leadLine, b.leadLine), cmp.Compare(a.leadCol, b.leadCol),
			cmp.Compare(a.nameLine, b.nameLine), cmp.Compare(a.nameCol, b.nameCol),
			cmp.Compare(a.name, b.name), cmp.Compare(a.i, b.i))
	})
	for k, c := range bound {
		if k > 0 && bound[k-1].first == c.first && bound[k-1].last == c.last {
			continue
		}
		spans[c.i] = DocSpan{Line: c.first, EndLine: c.last}
	}
	return spans, nil
}

// isMintedModule reports whether d is the module symbol mintTSModule made.
func isMintedModule(d *tsDef, rules *tsDialectRules) bool {
	return rules.moduleKind != nil && d.kind == rules.moduleKind.Kind && d.name == core.ModuleSymbolName && d.start == 0
}

// docLeads is a dialect's lead wrappers (by the start byte of the node each
// wraps) and its prefix nodes (sorted by end).
type docLeads struct {
	wrapperOf map[uint32]uint32
	prefixes  []tsengine.Node
	comments  []tsengine.Node // sorted by start
	src       []byte
}

func newDocLeads(matches []tsengine.Match, src []byte) docLeads {
	l := docLeads{src: src}
	for _, m := range matches {
		if p, ok := tsCaptureOf(m, "doc.prefix"); ok {
			l.prefixes = append(l.prefixes, p)
			continue
		}
		if c, ok := tsCaptureOf(m, "doc.comment"); ok {
			l.comments = append(l.comments, c)
			continue
		}
		lead, okLead := tsCaptureOf(m, "doc.lead")
		of, okOf := tsCaptureOf(m, "doc.of")
		if !okLead || !okOf || lead.StartByte >= of.StartByte {
			continue
		}
		if l.wrapperOf == nil {
			l.wrapperOf = map[uint32]uint32{}
		}
		if w, seen := l.wrapperOf[of.StartByte]; !seen || lead.StartByte < w {
			l.wrapperOf[of.StartByte] = lead.StartByte
		}
	}
	slices.SortFunc(l.prefixes, func(a, b tsengine.Node) int {
		return cmp.Or(cmp.Compare(a.EndByte, b.EndByte), cmp.Compare(a.StartByte, b.StartByte))
	})
	slices.SortFunc(l.comments, func(a, b tsengine.Node) int {
		return cmp.Or(cmp.Compare(a.StartByte, b.StartByte), cmp.Compare(a.EndByte, b.EndByte))
	})
	return l
}

// nativePrefixDoc is R5's native half (K491): whether the dialect's compiler
// reports a doc comment inside d's prefix (the filter's prefix_doc_line).
// Roslyn (csharp) reports the first doc trivia in the leading trivia of a
// token after the declaration's first token and before its name: a doc
// comment after the lead whose next token is not the name, on any line, at
// any depth, own-line or not. rustc reports an outer doc comment that starts
// after the lead and belongs to the item's attributes: one between the lead
// and the item's own start that no attribute's tokens hold.
func (l docLeads) nativePrefixDoc(dialect string, form func([]byte) bool, lead uint32, d *tsDef) bool {
	var end uint32
	switch dialect {
	case "csharp":
		end = d.nameStart
	case "rust":
		end = d.start
	default:
		return false
	}
	k := sort.Search(len(l.comments), func(i int) bool { return l.comments[i].StartByte > lead })
	for ; k < len(l.comments) && l.comments[k].StartByte < end; k++ {
		c := l.comments[k]
		if c.EndByte > uint32(len(l.src)) || !form(l.src[c.StartByte:c.EndByte]) {
			continue
		}
		if dialect == "csharp" && nextTokenAt(l.src, c.EndByte) < d.nameStart {
			return true // the name's own leading trivia is not the prefix
		}
		if dialect == "rust" && !l.inPrefixNode(c) {
			return true
		}
	}
	return false
}

// inPrefixNode reports whether a prefix node (a rust attribute) holds c.
func (l docLeads) inPrefixNode(c tsengine.Node) bool {
	k := sort.Search(len(l.prefixes), func(i int) bool { return l.prefixes[i].EndByte >= c.EndByte })
	return k < len(l.prefixes) && l.prefixes[k].StartByte <= c.StartByte
}

// nextTokenAt is the offset of the first byte at or after from that is not
// white space or a comment: the start of the next token.
func nextTokenAt(src []byte, from uint32) uint32 {
	i := int(from)
	for i < len(src) {
		switch {
		case src[i] == ' ' || src[i] == '\t' || src[i] == '\n' || src[i] == '\r' || src[i] == '\f' || src[i] == '\v':
			i++
		case bytes.HasPrefix(src[i:], []byte("//")):
			e := bytes.IndexByte(src[i:], '\n')
			if e < 0 {
				return uint32(len(src))
			}
			i += e + 1
		case bytes.HasPrefix(src[i:], []byte("/*")):
			e := bytes.Index(src[i+2:], []byte("*/"))
			if e < 0 {
				return uint32(len(src))
			}
			i += 2 + e + 2
		default:
			return uint32(i)
		}
	}
	return uint32(i)
}

// leadOf is the earliest start of the chain of wrappers and prefix nodes that
// ends at start.
func (l docLeads) leadOf(start uint32) uint32 {
	s := start
	for {
		if w, ok := l.wrapperOf[s]; ok && w < s {
			s = w
			continue
		}
		// the prefix node nearest before s, when only white space and comments lie between
		k := sort.Search(len(l.prefixes), func(i int) bool { return l.prefixes[i].EndByte > s }) - 1
		if k >= 0 && l.prefixes[k].StartByte < s && onlySpaceOrComments(l.src[l.prefixes[k].EndByte:s]) {
			s = l.prefixes[k].StartByte
			continue
		}
		return s
	}
}

// onlySpaceOrComments reports whether b holds nothing but white space, //
// comments and closed /* */ comments.
func onlySpaceOrComments(b []byte) bool {
	for i := 0; i < len(b); {
		switch {
		case b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r' || b[i] == '\f' || b[i] == '\v':
			i++
		case bytes.HasPrefix(b[i:], []byte("//")):
			e := bytes.IndexByte(b[i:], '\n')
			if e < 0 {
				return true
			}
			i += e + 1
		case bytes.HasPrefix(b[i:], []byte("/*")):
			e := bytes.Index(b[i+2:], []byte("*/"))
			if e < 0 {
				return false
			}
			i += 2 + e + 2
		default:
			return false
		}
	}
	return true
}

// docText is a source's lines (split on \n, one trailing \r dropped from each),
// the byte offset of each line's start, and the raw source.
type docText struct {
	lines  [][]byte
	starts []int
	src    []byte
}

func newDocText(src []byte) docText {
	t := docText{src: src}
	start := 0
	for {
		t.starts = append(t.starts, start)
		e := bytes.IndexByte(src[start:], '\n')
		if e < 0 {
			t.lines = append(t.lines, bytes.TrimSuffix(src[start:], []byte("\r")))
			return t
		}
		t.lines = append(t.lines, bytes.TrimSuffix(src[start:start+e], []byte("\r")))
		start += e + 1
	}
}

// pos is the 1-based line and byte column of offset b.
func (t docText) pos(b uint32) (line, col int) {
	k := sort.Search(len(t.starts), func(i int) bool { return t.starts[i] > int(b) })
	return k, int(b) - t.starts[k-1] + 1
}

// line is the 1-based line of offset b.
func (t docText) line(b uint32) int {
	l, _ := t.pos(b)
	return l
}

// isPySpace is Python's str.isspace, the white space the filter's strip()
// drops: ASCII white space, the four separator controls, U+0085, U+00A0 and
// the Unicode space and line separators.
func isPySpace(r rune) bool {
	switch {
	case r == ' ' || (r >= '\t' && r <= '\r') || (r >= 0x1c && r <= 0x1f):
		return true
	case r < utf8.RuneSelf:
		return false
	}
	switch r {
	case 0x85, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// pyStrip and pyRStrip trim white space as Python's str.strip() and
// str.rstrip() do.
func pyStrip(b []byte) []byte  { return bytes.TrimFunc(b, isPySpace) }
func pyRStrip(b []byte) []byte { return bytes.TrimRightFunc(b, isPySpace) }

// rule is the R1-R5 run of one definition: its first and last line, 0, 0 when
// nothing binds.
func (t docText) rule(form func([]byte) bool, leadLine, leadCol, nameLine, nameCol int) (first, last int) {
	if leadLine < 1 || leadLine > len(t.lines) {
		return 0, 0
	}
	leadText := t.lines[leadLine-1]
	before := leadText[:min(max(0, leadCol-1), len(leadText))]
	if bytes.Contains(before, []byte("/*")) || bytes.Contains(before, []byte("//")) {
		return 0, 0 // R4: a comment on the lead line before the lead
	}
	if t.prefixDocComment(form, leadLine, leadCol, nameLine, nameCol) {
		return 0, 0 // R5
	}
	if leadLine-1 < 1 {
		return 0, 0
	}
	for _, u := range t.unitsAbove(leadLine - 1) {
		if !u.own || !form(u.text) {
			break // R3, R4: the run ends; directly above the lead, nothing binds
		}
		first = u.first
		if last == 0 {
			last = u.last
		}
	}
	return first, last
}

// docUnit is one comment above a lead: its first and last line, its text from
// the opener, and whether no code is before it on its first line.
type docUnit struct {
	first, last int
	text        []byte
	own         bool
}

// unitsAbove is the comments that end at or above line L, bottom first, up to
// a blank line, a line of code or a directive, or the top of the file.
func (t docText) unitsAbove(L int) []docUnit {
	var units []docUnit
	j := L
	for j >= 1 {
		st := pyStrip(t.lines[j-1])
		switch {
		case len(st) == 0:
			return units
		case bytes.HasPrefix(st, []byte("//")):
			units = append(units, docUnit{j, j, st, true})
			j--
			continue
		case bytes.HasSuffix(st, []byte("*/")):
			end := bytes.LastIndex(pyRStrip(t.lines[j-1]), []byte("*/"))
			last := j
			for {
				k, col, ok := t.blockOpen(last, end)
				if !ok {
					return units // an unterminated block: stop
				}
				line := t.lines[k-1]
				text := line[col:]
				prefix := pyRStrip(line[:col])
				if len(prefix) == 0 {
					units = append(units, docUnit{k, j, text, true})
					j = k - 1
					break
				}
				if bytes.HasSuffix(prefix, []byte("*/")) {
					// another block on the same line, before this one: this one is own-line
					units = append(units, docUnit{k, j, text, true})
					j, last, end = k, k, bytes.LastIndex(prefix, []byte("*/"))
					continue
				}
				return append(units, docUnit{k, j, text, false}) // code before it
			}
			continue
		case bytes.HasPrefix(st, []byte("/*")):
			line := t.lines[j-1]
			if parts := ownLineComments(line); len(parts) > 0 {
				// `/* a */ // b`: every comment on the line is own-line; bottom first
				for k := len(parts) - 1; k >= 0; k-- {
					units = append(units, docUnit{j, j, line[parts[k]:], true})
				}
				j--
				continue
			}
		}
		return units // code or a directive
	}
	return units
}

// blockOpen is the line and column of the /* that opens the block comment
// whose */ starts at column end of line j (1-based line, 0-based column): the
// first /* after the last earlier */, looking upward line by line (at most
// 5000 lines). Once an opener is found, a line above it that holds a /* no */
// closes is the same comment's earlier part (C comments do not nest), so the
// search goes on; otherwise it stops.
func (t docText) blockOpen(j, end int) (line, col int, ok bool) {
	for k := j; k >= 1 && j-k <= 5000; k-- {
		text := t.lines[k-1]
		if k == j {
			text = text[:min(max(0, end), len(text))]
		}
		q := bytes.LastIndex(text, []byte("*/"))
		from := 0
		if q >= 0 {
			from = q + 2
		}
		if o := bytes.Index(text[from:], []byte("/*")); o >= 0 {
			line, col, ok = k, from+o, true
		}
		if q >= 0 {
			break
		}
		if ok {
			var above []byte
			if k > 1 {
				above = t.lines[k-2]
			}
			if unclosedOpen(above) < 0 {
				break
			}
		}
	}
	return line, col, ok
}

// unclosedOpen is the column of a /* in text that no */ on the line closes,
// left to right (a // before it makes the rest a line comment); -1 when none.
func unclosedOpen(text []byte) int {
	for i := 0; i < len(text); {
		if bytes.HasPrefix(text[i:], []byte("//")) {
			return -1
		}
		if bytes.HasPrefix(text[i:], []byte("/*")) {
			e := bytes.Index(text[i+2:], []byte("*/"))
			if e < 0 {
				return i
			}
			i += 2 + e + 2
			continue
		}
		i++
	}
	return -1
}

// ownLineComments is the opening column of each comment of a line made only of
// closed block comments ending in a // comment (`/* a */ // b`), left to
// right; nil when the line holds anything else.
func ownLineComments(text []byte) []int {
	var out []int
	i := 0
	for {
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
		if bytes.HasPrefix(text[i:], []byte("//")) {
			return append(out, i)
		}
		if bytes.HasPrefix(text[i:], []byte("/*")) {
			e := bytes.Index(text[i+2:], []byte("*/"))
			if e < 0 {
				return nil
			}
			out = append(out, i)
			i += 2 + e + 2
			continue
		}
		return nil
	}
}

// prefixDocComment is R5: whether an own-line doc-form comment sits in the
// prefix, from the lead to the name, below the lead line, outside any (...)
// or {...}. White space is not code, so indentation never hides a comment. A
// body and an argument list are not the prefix (I12); a template parameter
// list is (I14).
func (t docText) prefixDocComment(form func([]byte) bool, leadLine, leadCol, nameLine, nameCol int) bool {
	last := min(nameLine, len(t.lines))
	depth, inBlock := 0, false
	for k := leadLine; k <= last; k++ {
		line := t.lines[k-1]
		i := 0
		if k == leadLine {
			i = max(0, leadCol-1)
		}
		end := len(line)
		if k == nameLine {
			end = min(max(0, nameCol-1), len(line))
		}
		code := false
		for i < end {
			if inBlock {
				e := bytes.Index(line[i:], []byte("*/"))
				if e < 0 {
					break
				}
				i, inBlock = i+e+2, false
				continue
			}
			if bytes.HasPrefix(line[i:], []byte("//")) {
				if depth == 0 && k > leadLine && !code && form(line[i:]) {
					return true
				}
				break
			}
			if bytes.HasPrefix(line[i:], []byte("/*")) {
				if depth == 0 && k > leadLine && !code && form(line[i:]) {
					return true
				}
				inBlock, i = true, i+2
				continue
			}
			c := line[i]
			if c == ' ' || c == '\t' || c == '\f' || c == '\v' {
				i++
				continue
			}
			code = true
			switch c {
			case '"':
				i++
				for i < end && line[i] != '"' {
					if line[i] == '\\' {
						i += 2
					} else {
						i++
					}
				}
			case '\'':
				if e := charLitEnd(line, i); e >= 0 {
					i = e
				}
			case '(', '{':
				depth++
			case ')', '}':
				depth = max(0, depth-1)
			}
			i++
		}
	}
	return false
}

// charLitEnd is the index of the closing quote of a character literal opening
// at t[i] ('x' or '\...'), -1 when none: the filter's '(?:\\.[^']*|[^\\'])'.
func charLitEnd(t []byte, i int) int {
	j := i + 1
	if j >= len(t) {
		return -1
	}
	if t[j] == '\\' {
		j++
		if j >= len(t) {
			return -1
		}
		_, n := utf8.DecodeRune(t[j:])
		j += n
		if k := bytes.IndexByte(t[j:], '\''); k >= 0 {
			return j + k
		}
		return -1
	}
	if t[j] == '\'' {
		return -1
	}
	_, n := utf8.DecodeRune(t[j:])
	j += n
	if j < len(t) && t[j] == '\'' {
		return j
	}
	return -1
}

// bindPythonDocstrings sets each module, class and def's span to its
// docstring's lines: the str constant (not an f-string, not bytes) that is the
// first statement of its body, comments and blank lines aside, as CPython's
// ast reads it.
func bindPythonDocstrings(spans []DocSpan, defs []*tsDef, matches []tsengine.Match, src []byte, text docText, rules *tsDialectRules) {
	bodyOf := map[uint32]uint32{}
	type docstring struct {
		str   tsengine.Node
		parts []tsengine.Node
		ok    bool
	}
	stmts := map[uint32]*docstring{}
	for _, m := range matches {
		if owner, ok := tsCaptureOf(m, "doc.owner"); ok {
			if body, ok := tsCaptureOf(m, "doc.body"); ok {
				bodyOf[owner.StartByte] = body.StartByte
			}
			continue
		}
		stmt, okStmt := tsCaptureOf(m, "doc.stmt")
		str, okStr := tsCaptureOf(m, "doc.string")
		if !okStmt || !okStr {
			continue
		}
		ds := stmts[stmt.StartByte]
		if ds == nil {
			ds = &docstring{str: str, ok: pyStatementIsOne(src, stmt, str)}
			stmts[stmt.StartByte] = ds
		} else if ds.str != str {
			ds.ok = false // two expressions in one statement: a tuple
		}
		if part, ok := tsCaptureOf(m, "doc.part"); ok {
			ds.parts = append(ds.parts, part)
		}
	}
	for i, d := range defs {
		var body uint32
		switch {
		case isMintedModule(d, rules):
			body = 0
		case d.kind == "PythonClass" || d.kind == "PythonFunc":
			b, ok := bodyOf[d.start]
			if !ok {
				continue
			}
			body = b
		default:
			continue // a variable, a field, a type alias: the rule never binds
		}
		ds := stmts[pyFirstCode(src, body)]
		if ds == nil || !ds.ok {
			continue
		}
		strs := ds.parts
		if len(strs) == 0 {
			strs = []tsengine.Node{ds.str}
		}
		if !slices.ContainsFunc(strs, func(n tsengine.Node) bool { return !pyStrConstant(n.Text(src)) }) {
			spans[i] = DocSpan{Line: text.line(ds.str.StartByte), EndLine: text.line(ds.str.EndByte - 1)}
		}
	}
}

// pyStatementIsOne reports whether the expression statement is the string
// alone: its bytes run from the string (or the parentheses around it) to its
// end, with nothing after but white space.
func pyStatementIsOne(src []byte, stmt, str tsengine.Node) bool {
	if stmt.EndByte <= stmt.StartByte || int(stmt.EndByte) > len(src) {
		return false
	}
	inner := src[stmt.StartByte:stmt.EndByte]
	if str.StartByte == stmt.StartByte && str.EndByte == stmt.EndByte {
		return true
	}
	// (string): the statement is the parentheses, white space and the string
	lo, hi := int(str.StartByte-stmt.StartByte), int(str.EndByte-stmt.StartByte)
	if lo < 0 || hi > len(inner) {
		return false
	}
	head := bytes.TrimSpace(inner[:lo])
	tail := bytes.TrimSpace(inner[hi:])
	return string(head) == "(" && string(tail) == ")"
}

// pyStrConstant reports whether a string literal is a str constant: its prefix
// names no f (an f-string is JoinedStr), no t and no b (bytes).
func pyStrConstant(lit string) bool {
	for i := 0; i < len(lit); i++ {
		switch lit[i] {
		case '"', '\'':
			return true
		case 'f', 'F', 'b', 'B', 't', 'T':
			return false
		}
	}
	return false
}

// pyFirstCode is the offset of the first byte at or after from that is not
// white space, a line continuation or a # comment.
func pyFirstCode(src []byte, from uint32) uint32 {
	i := int(from)
	for i < len(src) {
		switch c := src[i]; {
		case c == ' ' || c == '\t' || c == '\f' || c == '\r' || c == '\n':
			i++
		case c == '\\' && i+1 < len(src) && (src[i+1] == '\n' || src[i+1] == '\r'):
			i += 2
		case c == '#':
			e := bytes.IndexByte(src[i:], '\n')
			if e < 0 {
				return uint32(len(src))
			}
			i += e + 1
		default:
			return uint32(i)
		}
	}
	return uint32(i)
}

// preprocessorBreak is the LX-6 W2b reader-only correction for c, cpp and
// csharp. The native tools read the source after the preprocessor (Clang
// under the census flags, Roslyn under its defined symbols), and their lead
// is the first token they keep. The reader cannot run the preprocessor, so
// where the tree-sitter start may hold text the native tool drops it reads 0
// rather than bind across it (a shortfall; the limit of that guarantee is in
// macroEvents.stateAt):
//
//   - a directive line (#if, #ifdef, #else, #endif, #define, #pragma, ...)
//     from the lead down to the line above the name makes the definition read
//     0. tree-sitter-c-sharp puts an #if that wraps an attribute list inside
//     the declaration, so its start is the #if line, and tree-sitter-c may
//     fold an #endif into a function_definition as an ERROR. The scan runs to
//     the name, not only to the first token, so that #endif is seen; it never
//     reaches a directive in a body past the name, nor one inside a (...) or
//     {...} before it (I12: a typedef'd enum body is not the prefix). A
//     directive that wraps the whole definition starts above the lead, and the
//     run ends at it as before (R1-R2);
//   - in c and cpp an own-line macro-like line (an identifier, or a call,
//     alone on its line; the identifier read as Clang reads one, with $,
//     non-ASCII bytes and universal character names, macroIdentLen) that the parse folds into the start, ahead of the
//     type or specifiers, makes the definition read 0 unless the macro's
//     state at that line is attribute (macroEvents.stateAt): I9, an export
//     macro joins the lead only when Clang sees it expand to an attribute,
//     and tree shape alone cannot tell such a macro from an empty one. The
//     state comes from the file's directives in source order up to the use
//     (LX-6 W2 FIX 1): a #define after the use, one undone by #undef, one
//     inside a conditional block, one followed by an #include before the
//     use, and one whose expansion names an identifier the file #defines or
//     #undefs is no evidence, and a file that is not lexically plain
//     (docLexicallyPlain) keeps no folded macro's doc at all. A macro
//     defined only in a header (an export macro such as UV_EXTERN or
//     CURL_EXTERN) is unknown and therefore a shortfall. A type alone on the
//     line above the name (size_t, a typedef'd return type), a specifier
//     keyword and an own-line [[nodiscard]] are not macro lines and still
//     bind.
//
// macros caches the file's #define and #undef events and its reset lines.
func (t docText) preprocessorBreak(dialect string, leadLine, leadCol, nameLine, nameCol int, name []byte, macros *macroEvents) bool {
	cfamily := dialect == "c" || dialect == "cpp"
	if !cfamily && dialect != "csharp" {
		return false
	}
	lines := t.prefixCode(leadLine, leadCol, nameLine, nameCol)
	for k, pl := range lines[:max(0, len(lines)-1)] { // the name's own line is not scanned
		if pl.inComment || pl.depth != 0 {
			continue // I12: a body or an argument list is not the prefix
		}
		if bytes.HasPrefix(pl.code, []byte("#")) {
			return true
		}
		if !cfamily {
			continue
		}
		macro := macroLine(pl.code)
		if macro == "" || cKeywords[macro] {
			continue
		}
		var rest []byte
		for _, r := range lines[k+1:] {
			rest = append(append(rest, ' '), r.code...)
		}
		if typeLineBefore(rest, name) {
			continue // the type of the definition, alone on the line above its declarator
		}
		if macros.names == nil {
			*macros = t.macroEvents()
		}
		if macros.stateAt(macro, pl.code[len(macro):], leadLine+k) != macroAttribute {
			return true
		}
	}
	return false
}

// prefixLine is one line of a definition's prefix: its code with comments
// removed and trimmed (from the lead on the lead line, up to the name on the
// name line), the (...) and {...} depth at its start, and whether it starts
// inside a block comment.
type prefixLine struct {
	code      []byte
	depth     int
	inComment bool
}

// prefixCode is the prefix from the lead line to the name line, one entry per
// line.
func (t docText) prefixCode(leadLine, leadCol, nameLine, nameCol int) []prefixLine {
	var out []prefixLine
	depth, inBlock := 0, false
	for k := leadLine; k >= 1 && k <= min(nameLine, len(t.lines)); k++ {
		line := t.lines[k-1]
		i, end := 0, len(line)
		if k == leadLine {
			i = min(max(0, leadCol-1), len(line))
		}
		if k == nameLine {
			end = min(max(i, nameCol-1), len(line))
		}
		pl := prefixLine{depth: depth, inComment: inBlock}
		var code []byte
		for i < end {
			if inBlock {
				e := bytes.Index(line[i:end], []byte("*/"))
				if e < 0 {
					i = end
					break
				}
				i, inBlock = i+e+2, false
				code = append(code, ' ')
				continue
			}
			if bytes.HasPrefix(line[i:end], []byte("//")) {
				break
			}
			if bytes.HasPrefix(line[i:end], []byte("/*")) {
				inBlock, i = true, i+2
				continue
			}
			c := line[i]
			j := i + 1
			switch c {
			case '"':
				for j < end && line[j] != '"' {
					if line[j] == '\\' {
						j++
					}
					j++
				}
				j = min(j+1, end)
			case '\'':
				if e := charLitEnd(line[:end], i); e >= 0 {
					j = e + 1
				}
			case '(', '{':
				depth++
			case ')', '}':
				depth = max(0, depth-1)
			}
			code = append(code, line[i:j]...)
			i = j
		}
		pl.code = bytes.TrimSpace(code)
		out = append(out, pl)
	}
	return out
}

// macroLine is the name of a macro-like line: an identifier, or an
// identifier and one balanced (...), alone; "" for anything else. The name is
// read as Clang reads an identifier (macroIdentLen), so a name holding $, a
// non-ASCII byte or a universal character name is a macro line too (K581).
// Such a name never has attribute evidence: macroEvents reads #define and
// #undef names as ASCII identifiers (identLen), so none matches it, and the
// line reads 0.
func macroLine(code []byte) string {
	n := macroIdentLen(code)
	if n == 0 {
		return ""
	}
	rest := bytes.TrimSpace(code[n:])
	if len(rest) > 0 {
		if rest[0] != '(' || balancedEnd(rest, '(', ')') != len(rest) {
			return ""
		}
	}
	return string(code[:n])
}

// identLen is the length of the C identifier that starts b, 0 when none.
func identLen(b []byte) int {
	i := 0
	for i < len(b) && (b[i] == '_' || b[i] >= 'a' && b[i] <= 'z' || b[i] >= 'A' && b[i] <= 'Z' || i > 0 && b[i] >= '0' && b[i] <= '9') {
		i++
	}
	return i
}

// macroIdentLen is the length of the identifier that starts b as Clang reads
// one, 0 when none: ASCII letters, digits (not first) and _, plus $, any byte
// >= 0x80, and a universal character name (\u or \U followed by hex digits,
// \u{...} or \N{...}). Only macroLine uses it; identLen's callers keep ASCII.
func macroIdentLen(b []byte) int {
	i := 0
	for i < len(b) {
		c := b[i]
		switch {
		case c == '_' || c == '$' || c >= 0x80 || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9':
			i++
		case c == '\\' && i+2 < len(b) && (b[i+1] == 'u' || b[i+1] == 'N') && b[i+2] == '{':
			e := bytes.IndexByte(b[i+3:], '}')
			if e <= 0 {
				return i
			}
			i += 3 + e + 1
		case c == '\\' && i+2 < len(b) && (b[i+1] == 'u' || b[i+1] == 'U') && isHexDigit(b[i+2]):
			i += 3
		default:
			return i
		}
	}
	return i
}

func isHexDigit(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// balancedEnd is the offset just past the close that balances the open at
// b[0], -1 when it is not closed.
func balancedEnd(b []byte, open, close byte) int {
	depth := 0
	for i, c := range b {
		switch c {
		case open:
			depth++
		case close:
			if depth--; depth == 0 {
				return i + 1
			}
		}
	}
	return -1
}

// cKeywords are the c and cpp keywords (and compiler keywords) a definition's
// prefix may hold alone on a line: specifiers, qualifiers, type keywords and
// attribute keywords. None is a macro.
var cKeywords = func() map[string]bool {
	m := map[string]bool{}
	for _, k := range bytes.Fields([]byte(`static extern inline __inline __inline__ __forceinline const volatile
		restrict __restrict __restrict__ register auto signed unsigned __signed__ short long int char float
		double void bool _Bool _Complex wchar_t char8_t char16_t char32_t struct union enum class typename
		typedef template virtual explicit friend constexpr consteval constinit mutable thread_local
		_Thread_local __thread _Noreturn noexcept export __attribute__ __attribute __declspec alignas
		_Alignas asm __asm __asm__ __extension__ decltype __cdecl __stdcall __fastcall __vectorcall
		__thiscall operator`)) {
		m[string(k)] = true
	}
	return m
}()

// typeLineBefore reports whether the code between a line and the name is only
// declarator glue (*, &, (, cv-qualifiers, name qualifiers such as A:: or
// A<T>::), so that the line is the definition's type. A constructor or
// destructor has no type, so a line above one is never its type.
func typeLineBefore(rest, name []byte) bool {
	var quals []string
	for i := 0; i < len(rest); {
		c := rest[i]
		switch {
		case c == ' ' || c == '\t' || c == '*' || c == '&' || c == '(':
			i++
		case c == '~':
			return false // a destructor
		case c == ':' && i+1 < len(rest) && rest[i+1] == ':':
			i += 2
		case identLen(rest[i:]) > 0:
			n := identLen(rest[i:])
			w := string(rest[i : i+n])
			j := i + n
			for j < len(rest) && (rest[j] == ' ' || rest[j] == '\t') {
				j++
			}
			if j < len(rest) && rest[j] == '<' {
				e := balancedEnd(rest[j:], '<', '>')
				if e < 0 {
					return false
				}
				for j += e; j < len(rest) && (rest[j] == ' ' || rest[j] == '\t'); j++ {
				}
			}
			switch {
			case w == "const" || w == "volatile" || w == "restrict" || w == "__restrict" || w == "__restrict__":
			case bytes.HasPrefix(rest[j:], []byte("::")):
				quals = append(quals, w)
			default:
				return false // another specifier or type: the line is not the type
			}
			i = j
		default:
			return false
		}
	}
	segs := append(quals, strings.Split(string(name), "::")...)
	if n := len(segs); n >= 2 && (segs[n-1] == segs[n-2] || strings.HasPrefix(segs[n-1], "~")) {
		return false // a constructor or destructor
	}
	return true
}

// nameToken is the qualified name at b: identifier characters, :: and ~.
func nameToken(src []byte, b uint32) []byte {
	i := int(b)
	j := i
	for j < len(src) && (src[j] == '_' || src[j] == ':' || src[j] == '~' || src[j] >= 'a' && src[j] <= 'z' || src[j] >= 'A' && src[j] <= 'Z' || src[j] >= '0' && src[j] <= '9') {
		j++
	}
	return src[min(i, len(src)):j]
}

// macroState is a c or cpp macro name's state at a line, from the file's
// directives in source order.
type macroState uint8

const (
	macroUnknown   macroState = iota // no directive yet: a header may define it
	macroAttribute                   // an unconditional #define of attributes only
	macroOther                       // any other unconditional #define
	macroUndefined                   // an unconditional #undef
	macroAmbiguous                   // a #define or #undef inside a conditional block
	macroNotPlain                    // the file is not lexically plain (docLexicallyPlain)
)

// macroEvent is one #define or #undef of a name: its line, the state it
// sets and, for an attribute #define, the identifiers of its expansion.
type macroEvent struct {
	line   int
	state  macroState
	idents []string
}

// macroEvents is each macro name's #define and #undef events in source
// order, the file's reset lines in source order (each #include,
// #include_next and #import), and whether the file is not lexically plain
// (docLexicallyPlain), in which case it holds no events.
type macroEvents struct {
	names    map[string][]macroEvent
	resets   []int
	notPlain bool
}

// stateAt is the name's state at the use on line L, args being the use's text
// after the name (LX-6 W2 FIX 1 and its rounds). In a file that is not
// lexically plain (docLexicallyPlain) it is macroNotPlain at every use.
// Otherwise it starts unknown, because a header may define the name; walking the events above L in source order,
// an unconditional #define of attributes only (__attribute__((...)),
// __declspec(...), [[...]]) makes it attribute, any other unconditional
// #define makes it other, #undef makes it undefined, and a #define or #undef
// inside a conditional block (#if, #ifdef, #ifndef, #elif or #else, up to the
// matching #endif) makes it ambiguous until a later unconditional #define or
// #undef. Then, in round 2:
//
//   - a reset line after the name's latest event and before L makes it
//     unknown: the header an #include, #include_next or #import reads may
//     redefine it (a push_macro or pop_macro, which round 2 also reset at,
//     makes the file not plain);
//   - an attribute state becomes ambiguous when any identifier of the
//     expansion (the attribute keyword, an attribute name or argument, one
//     inside [[...]], a function-like macro's parameter) or of args is the
//     subject of a #define or #undef anywhere in the file above L.
//
// Only attribute keeps a folded macro's doc; every other state reads 0, a
// shortfall. The guarantee is docLexicallyPlain's. A header read after the
// attribute #define is caught only through the #include line that reads it
// (the reset above). A header read before the use that #defines the
// attribute keyword or an attribute name or argument (one an earlier
// #include reads, or one the build forces in) is not seen, so a kept doc can
// still be wrong there.
func (m *macroEvents) stateAt(name string, args []byte, L int) macroState {
	if m.notPlain {
		return macroNotPlain
	}
	s, last := macroUnknown, 0
	var idents []string
	for _, e := range m.names[name] {
		if e.line >= L {
			break
		}
		s, last, idents = e.state, e.line, e.idents
	}
	for _, r := range m.resets {
		if r > last && r < L {
			return macroUnknown
		}
	}
	if s != macroAttribute {
		return s
	}
	for _, id := range slices.Concat(idents, expansionIdents(args)) {
		if ev := m.names[id]; len(ev) > 0 && ev[0].line < L {
			return macroAmbiguous
		}
	}
	return s
}

// expansionIdents is the identifiers of a macro expansion or of a use's
// arguments, skipping string and character literals and numbers.
func expansionIdents(b []byte) []string {
	var out []string
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c == '"' || c == '\'':
			j := i + 1
			for j < len(b) && b[j] != c {
				if b[j] == '\\' {
					j++
				}
				j++
			}
			i = j + 1
		case c >= '0' && c <= '9':
			j := i + 1
			for j < len(b) && (b[j] == '_' || b[j] == '.' || b[j] >= '0' && b[j] <= '9' || b[j] >= 'a' && b[j] <= 'z' || b[j] >= 'A' && b[j] <= 'Z') {
				j++
			}
			i = j
		default:
			n := identLen(b[i:])
			if n == 0 {
				i++
				continue
			}
			out = append(out, string(b[i:i+n]))
			i += n
		}
	}
	return out
}

// ppDirective is one logical line of code: its first line and, for a
// directive, its keyword and the text after it, with comments removed and
// continuations joined.
type ppDirective struct {
	line     int
	kw, rest []byte
}

// macroEvents walks the file's directives in source order. A strict
// file-wide include guard (the first code is #ifndef X, the next #define X,
// and the #endif that closes that #ifndef, with no #else or #elif of its
// own, is the last code in the file) is not a conditional block.
func (t docText) macroEvents() macroEvents {
	if !docLexicallyPlain(t.src) {
		return macroEvents{names: map[string][]macroEvent{}, notPlain: true}
	}
	code := t.prefixCode(1, 1, len(t.lines), math.MaxInt)
	var dirs []ppDirective
	for k := 0; k < len(code); k++ {
		c := code[k].code
		if len(c) == 0 {
			continue
		}
		line := k + 1
		for bytes.HasSuffix(c, []byte(`\`)) && k+1 < len(code) { // a continued line
			k++
			c = slices.Concat(bytes.TrimSuffix(c, []byte(`\`)), []byte(" "), code[k].code)
		}
		if !bytes.HasPrefix(c, []byte("#")) {
			dirs = append(dirs, ppDirective{line: line})
			continue
		}
		c = bytes.TrimSpace(c[1:])
		n := identLen(c)
		dirs = append(dirs, ppDirective{line: line, kw: c[:n], rest: bytes.TrimSpace(c[n:])})
	}
	guard := includeGuard(dirs)
	out := macroEvents{names: map[string][]macroEvent{}}
	depth := 0 // conditional blocks open, the include guard's excluded
	for i, d := range dirs {
		switch string(d.kw) {
		case "if", "ifdef", "ifndef":
			if !(guard && i == 0) {
				depth++
			}
		case "endif":
			if !(guard && i == len(dirs)-1) {
				depth = max(0, depth-1)
			}
		case "include", "include_next", "import":
			out.resets = append(out.resets, d.line)
		case "define", "undef":
			n := identLen(d.rest)
			if n == 0 {
				continue
			}
			name, body := string(d.rest[:n]), d.rest[n:]
			st := macroUndefined
			var idents []string
			if string(d.kw) == "define" {
				st = macroOther
				if len(body) > 0 && body[0] == '(' { // a function-like macro's parameters
					if e := balancedEnd(body, '(', ')'); e >= 0 {
						body = body[e:]
					} else {
						body = nil
					}
				}
				if attributesOnly(body) {
					st, idents = macroAttribute, expansionIdents(body)
				}
			}
			if depth > 0 {
				st = macroAmbiguous
			}
			out.names[name] = append(out.names[name], macroEvent{d.line, st, idents})
		}
	}
	return out
}

// docLexicallyPlain is the one gate of the folded-macro attribute exception
// in c and cpp (LX-6 W2 FIX 1 final round, F85-R5): R-a, R-b and the
// source-order rule (macroEvents.stateAt) read evidence only in a lexically
// plain file; in any other file every folded own-line macro reads 0, a
// shortfall. It reads the raw bytes, comments and string literals included.
// A file is plain only if all of these hold:
//
//  1. no UTF-8 BOM;
//  2. every CR byte is immediately followed by LF (CRLF line ends are plain,
//     a lone CR is not);
//  3. no line ends in a backslash, before LF, CRLF, a lone CR or the end of
//     the file, blanks between the backslash and the line end included (Clang
//     and GCC splice those too);
//  4. no ##;
//  5. no %:;
//  6. no ?? (every trigraph);
//  7. none of _Pragma, __pragma, push_macro, pop_macro;
//  8. no NUL byte.
//
// The guarantee: the exception fires only in lexically plain files, as
// listed, and there binds only on in-file #define/#undef/#include/#pragma
// evidence read in source order. Header contents, forced includes and
// command-line macros are invisible. Constructs outside this model may still
// bind wrongly; none occurs in the frozen pool, where the exception fires on
// no use.
func docLexicallyPlain(src []byte) bool {
	if bytes.HasPrefix(src, []byte("\xef\xbb\xbf")) {
		return false // 1
	}
	for i, c := range src {
		switch c {
		case '\r':
			if i+1 == len(src) || src[i+1] != '\n' {
				return false // 2
			}
		case '\\':
			j := i + 1
			for j < len(src) && (src[j] == ' ' || src[j] == '\t' || src[j] == '\f' || src[j] == '\v') {
				j++
			}
			if j == len(src) || src[j] == '\n' || src[j] == '\r' {
				return false // 3
			}
		case 0:
			return false // 8
		}
	}
	for _, w := range []string{"##", "%:", "??", "_Pragma", "__pragma", "push_macro", "pop_macro"} {
		if bytes.Contains(src, []byte(w)) {
			return false // 4-7
		}
	}
	return true
}

// includeGuard reports whether the logical lines are wrapped by a strict
// include guard: #ifndef X, then #define X (object-like), and the #endif
// that closes that #ifndef, with no #else or #elif at its level, last.
func includeGuard(dirs []ppDirective) bool {
	if len(dirs) < 3 || string(dirs[0].kw) != "ifndef" || string(dirs[1].kw) != "define" {
		return false
	}
	x := dirs[0].rest
	n := identLen(x)
	if n == 0 || n != len(x) {
		return false
	}
	def := dirs[1].rest
	if identLen(def) != n || !bytes.Equal(def[:n], x) || len(def) > n && def[n] != ' ' && def[n] != '\t' {
		return false
	}
	depth := 0
	for i, d := range dirs {
		switch string(d.kw) {
		case "if", "ifdef", "ifndef":
			depth++
		case "else", "elif", "elifdef", "elifndef":
			if depth == 1 {
				return false
			}
		case "endif":
			if depth--; depth == 0 {
				return i == len(dirs)-1
			}
		}
	}
	return false
}

// attributesOnly reports whether b is one or more attribute forms and white
// space: __attribute__((...)), __attribute((...)), __declspec(...), [[...]].
func attributesOnly(b []byte) bool {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return false
	}
	for len(b) > 0 {
		var e int
		switch {
		case bytes.HasPrefix(b, []byte("[[")):
			e = balancedEnd(b, '[', ']')
		default:
			n := identLen(b)
			switch string(b[:n]) {
			case "__attribute__", "__attribute", "__declspec":
			default:
				return false
			}
			p := bytes.TrimLeft(b[n:], " \t")
			if len(p) == 0 || p[0] != '(' {
				return false
			}
			if e = balancedEnd(p, '(', ')'); e >= 0 {
				e += len(b) - len(p)
			}
		}
		if e < 0 {
			return false
		}
		b = bytes.TrimSpace(b[e:])
	}
	return true
}
