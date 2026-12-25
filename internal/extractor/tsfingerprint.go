package extractor

import (
	"bytes"
	"cmp"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// This pass asks for the written tree, including anonymous punctuation.
// It runs only on the library door and never changes the tags captures.
const scriptFingerprintQuery = `
(_ _ @child) @parent
(_ name: (_) @name) @owner
(_ body: (_) @body) @owner
(_ value: (_) @value) @owner
(_ declaration: (_) @declaration) @owner
`

const tsFingerprintQuery = scriptFingerprintQuery + `(_ type: (_) @type) @owner`

type tsFingerprintSpan struct{ start, end uint32 }

type tsFingerprintSyntax struct {
	tsFingerprintSpan
	kind                                string
	parent                              *tsFingerprintSyntax
	children                            []*tsFingerprintSyntax
	name, body, value, typ, declaration *tsFingerprintSyntax
	left, receiver                      *tsFingerprintSyntax
}

func (n *tsFingerprintSyntax) text(src []byte) string {
	return string(src[n.start:n.end])
}

type tsFingerprintLexeme struct {
	tsFingerprintSpan
	value  goToken
	marker *tsFingerprintSyntax
}

type tsFingerprintStream struct {
	tokens  []tsFingerprintLexeme
	hazards []tsFingerprintSpan
}

type tsFingerprintFile struct {
	src       []byte
	ranges    core.SourceIndex
	ext       string
	root      *tsFingerprintSyntax
	nodes     []*tsFingerprintSyntax
	defs      map[tsFingerprintSpan][]*tsFingerprintSyntax
	outer     tsFingerprintStream
	templates map[*tsFingerprintSyntax]*tsFingerprintStream
	split     map[*tsFingerprintSyntax]bool
	module    bool
	prologue  []goToken
}

func typescriptFingerprintExtension(relPath string) string {
	for _, ext := range []string{".ts", ".mts", ".cts"} {
		if path.Ext(relPath) == ext && !strings.HasSuffix(relPath, ".d"+ext) {
			return strings.TrimPrefix(ext, ".")
		}
	}
	return ""
}

func validTypeScriptFingerprintSource(src []byte) bool {
	if !utf8.Valid(src) || bytes.Contains(src, []byte("\u2028")) || bytes.Contains(src, []byte("\u2029")) {
		return false
	}
	for i, b := range src {
		if b == '\r' && (i+1 == len(src) || src[i+1] != '\n') {
			return false
		}
	}
	return true
}

// readTypeScriptFingerprints reads the file's fingerprint syntax. errCount
// gives the tree's error count from the read's one run of the error query
// (LX-53b N-D2a); a tree with any error, or no count, has no fingerprints.
func readTypeScriptFingerprints(p *tsengine.Parser, tree *tsengine.Tree, relPath string, src []byte, errCount func() (int, bool)) *tsFingerprintFile {
	return readScriptFingerprintSyntax(p, tree, typescriptFingerprintExtension(relPath), src, tsFingerprintQuery, errCount)
}

func readScriptFingerprintSyntax(p *tsengine.Parser, tree *tsengine.Tree, ext string, src []byte, query string, errCount func() (int, bool)) *tsFingerprintFile {
	if ext == "" || !validTypeScriptFingerprintSource(src) {
		return nil
	}
	if n, ok := errCount(); n != 0 || !ok {
		return nil
	}
	q, ok := p.Cached(query).(*tsengine.Query)
	if !ok {
		var err error
		q, err = p.CompileQuery(query)
		if err != nil {
			return nil
		}
		q.CaptureNodeTypes()
		p.SetCached(query, q)
	}
	matches, err := q.Run(tree)
	if err != nil {
		return nil
	}
	f := &tsFingerprintFile{src: src, ext: ext, ranges: core.NewSourceIndex(src),
		defs: make(map[tsFingerprintSpan][]*tsFingerprintSyntax), split: make(map[*tsFingerprintSyntax]bool)}
	f.collectSyntax(matches)
	if f.root == nil {
		return nil
	}
	f.readSyntax()
	return f
}

func (f *tsFingerprintFile) collectSyntax(matches []tsengine.Match) {
	type nodeKey struct {
		tsFingerprintSpan
		kind string
	}
	nodes := make(map[nodeKey]*tsFingerprintSyntax)
	for _, m := range matches {
		var owner, child *tsFingerprintSyntax
		var role string
		for _, c := range m.Captures {
			key := nodeKey{tsFingerprintSpan{c.Node.StartByte, c.Node.EndByte}, c.Type}
			n := nodes[key]
			if n == nil {
				n = &tsFingerprintSyntax{tsFingerprintSpan: key.tsFingerprintSpan, kind: key.kind}
				nodes[key] = n
				f.nodes = append(f.nodes, n)
			}
			if c.Name == "parent" || c.Name == "owner" {
				owner = n
			} else {
				child, role = n, c.Name
			}
		}
		if owner == nil || child == nil || owner == child {
			continue
		}
		switch role {
		case "child":
			if child.parent == nil {
				child.parent = owner
				owner.children = append(owner.children, child)
			}
		case "name":
			owner.name = child
		case "body":
			owner.body = child
		case "value":
			owner.value = child
		case "type":
			owner.typ = child
		case "declaration":
			owner.declaration = child
		case "left":
			owner.left = child
		case "receiver":
			owner.receiver = child
		}
	}
	for _, n := range f.nodes {
		slices.SortStableFunc(n.children, func(a, b *tsFingerprintSyntax) int {
			return cmp.Compare(a.start, b.start)
		})
		if n.parent == nil && n.kind == "program" {
			f.root = n
		}
	}
}

func (f *tsFingerprintFile) readSyntax() {
	f.readTokens()
	for _, n := range f.nodes {
		switch n.kind {
		case "class_body":
			f.readSplitMembers(n)
		case "meta_property":
			if len(n.children) > 0 && n.children[0].kind == "import" {
				f.module = true
			}
		case "expression_statement":
			if n.text(f.src) == "let" {
				// The native parser can join this recovered expression with the
				// following line as a lexical declaration.
				stream := f.streamFor(n)
				if next := stream.nextToken(n.end); next != nil && next.start > n.end &&
					bytes.ContainsRune(f.src[n.end:next.start], '\n') &&
					(next.value.kind == "identifier" || next.value.text == "[" || next.value.text == "{") {
					stream.hazards = append(stream.hazards, tsFingerprintSpan{n.start, next.end})
				}
			}
		}
		if n.parent == f.root && typeScriptModuleIndicator(n) {
			f.module = true
		}
		if isTypeScriptDefinition(n) {
			f.defs[n.tsFingerprintSpan] = append(f.defs[n.tsFingerprintSpan], n)
		}
	}
	f.prologue = f.directivePrologue(f.root)
}

// A plain TypeScript source file treats external import assignments as
// imports. The grammar uses import_alias for internal name aliases. Its
// export_statement also covers the UMD namespace declaration.
func typeScriptModuleIndicator(n *tsFingerprintSyntax) bool {
	switch n.kind {
	case "import_statement":
		return true
	case "export_statement":
		for _, child := range n.children {
			if child.kind != "export" && child.kind != "comment" {
				return child.kind != "as"
			}
		}
	}
	return false
}

func isTypeScriptDefinition(n *tsFingerprintSyntax) bool {
	switch n.kind {
	case "function_declaration", "generator_function_declaration", "function_signature",
		"class_declaration", "abstract_class_declaration", "interface_declaration", "enum_declaration",
		"type_alias_declaration", "variable_declarator", "method_definition", "method_signature", "abstract_method_signature":
		return n.name != nil
	default:
		return false
	}
}

func (f *tsFingerprintFile) readSplitMembers(classBody *tsFingerprintSyntax) {
	var previous *tsFingerprintSyntax
	for _, member := range classBody.children {
		switch member.kind {
		case "comment", "decorator":
			continue
		}
		if previous != nil && isScriptClassField(previous.kind) &&
			previous.name != nil && previous.typ == nil && previous.value == nil &&
			!slices.ContainsFunc(previous.children, func(n *tsFingerprintSyntax) bool { return n.kind == ";" }) &&
			isTypeScriptSplitKeyword(previous.name.text(f.src)) {
			switch member.kind {
			case "method_definition", "method_signature", "abstract_method_signature", "public_field_definition", "field_definition", "class_static_block":
				f.split[previous] = true
				f.split[member] = true
				switch previous.name.text(f.src) {
				case "get", "set", "static":
					// The recovered field can add a semicolon boundary
					// that the native member does not have. A containing
					// declaration cannot prove that token stream either.
					stream := f.streamFor(previous)
					stream.hazards = append(stream.hazards, tsFingerprintSpan{previous.start, member.end})
				}
			}
		}
		previous = member
	}
}

func isTypeScriptSplitKeyword(name string) bool {
	switch name {
	case "get", "set", "static", "async", "accessor", "declare", "readonly", "abstract",
		"override", "public", "private", "protected":
		return true
	default:
		return false
	}
}

func (f *tsFingerprintFile) streamFor(n *tsFingerprintSyntax) *tsFingerprintStream {
	for parent := n.parent; parent != nil; parent = parent.parent {
		if parent.kind == "template_string" {
			return f.templates[parent]
		}
	}
	return &f.outer
}

func (s *tsFingerprintStream) nextToken(at uint32) *tsFingerprintLexeme {
	i := sort.Search(len(s.tokens), func(i int) bool { return s.tokens[i].start >= at })
	for ; i < len(s.tokens); i++ {
		if s.tokens[i].start < s.tokens[i].end {
			return &s.tokens[i]
		}
	}
	return nil
}

func (s *tsFingerprintStream) tokensIn(span tsFingerprintSpan) []tsFingerprintLexeme {
	begin := sort.Search(len(s.tokens), func(i int) bool { return s.tokens[i].start >= span.start })
	end := begin
	for end < len(s.tokens) && s.tokens[end].end <= span.end {
		end++
	}
	return s.tokens[begin:end]
}

func (f *tsFingerprintFile) readTokens() {
	// An enclosing declaration sees the template as one atom. A declaration
	// within an interpolation sees its own syntax in a separate stream,
	// which still treats templates nested inside it as atoms.
	f.templates = make(map[*tsFingerprintSyntax]*tsFingerprintStream)
	streams := []*tsFingerprintStream{&f.outer}
	var visit func(*tsFingerprintSyntax, *tsFingerprintStream)
	visit = func(n *tsFingerprintSyntax, stream *tsFingerprintStream) {
		tok := tsFingerprintLexeme{
			tsFingerprintSpan: n.tsFingerprintSpan,
			value:             goToken{n.kind, ""},
		}
		switch n.kind {
		case "template_string":
			tok.value.text = n.text(f.src)
			stream.tokens = append(stream.tokens, tok)
			stream = new(tsFingerprintStream)
			f.templates[n] = stream
			streams = append(streams, stream)
		case "string", "regex", "number":
			tok.value.text = n.text(f.src)
			stream.tokens = append(stream.tokens, tok)
			return
		default:
			if len(n.children) == 0 && n.start < n.end {
				tok.value.text = n.text(f.src)
				stream.tokens = append(stream.tokens, tok)
				return
			}
		}
		for _, child := range n.children {
			visit(child, stream)
		}
	}
	visit(f.root, &f.outer)
	for _, stream := range streams {
		stream.readBridgingComments(f.src)
		stream.tokens = slices.DeleteFunc(stream.tokens, func(t tsFingerprintLexeme) bool {
			return t.value.kind == "comment" || t.value.kind == "hash_bang_line"
		})
	}

	// Look up statement ends before inserting any statement-end markers.
	markers := make(map[*tsFingerprintStream][]tsFingerprintLexeme)
	for _, n := range f.nodes {
		if !typeScriptSemicolonGrammar(n) {
			continue
		}
		stream := f.streamFor(n)
		end := f.syntaxEnd(n)
		authored := stream.tokensIn(tsFingerprintSpan{n.start, end})
		if len(authored) == 0 {
			continue
		}
		last := authored[len(authored)-1]
		if last.value.text == ";" || typeScriptCommaEnd(n) && last.value.text == "," {
			continue
		}
		markers[stream] = append(markers[stream], tsFingerprintLexeme{
			tsFingerprintSpan: tsFingerprintSpan{last.end, last.end},
			value:             goToken{kind: "statement-end"},
			marker:            n,
		})
	}
	for _, stream := range streams {
		stream.tokens = append(stream.tokens, markers[stream]...)
		slices.SortStableFunc(stream.tokens, func(a, b tsFingerprintLexeme) int {
			if c := cmp.Compare(a.start, b.start); c != 0 {
				return c
			}
			return cmp.Compare(a.end, b.end)
		})
	}
}

// addBlanked reads the words a repair blanked back into the token stream, so
// adding or removing one changes the fingerprint.
func (f *tsFingerprintFile) addBlanked(spans [][2]int) {
	if f == nil || len(spans) == 0 {
		return
	}
	for _, at := range spans {
		f.outer.tokens = append(f.outer.tokens, tsFingerprintLexeme{
			tsFingerprintSpan: tsFingerprintSpan{uint32(at[0]), uint32(at[1])},
			value:             goToken{kind: "blanked", text: strings.Join(strings.Fields(string(f.src[at[0]:at[1]])), " ")},
		})
	}
	slices.SortStableFunc(f.outer.tokens, func(a, b tsFingerprintLexeme) int { return cmp.Compare(a.start, b.start) })
}

func (s *tsFingerprintStream) readBridgingComments(src []byte) {
	var previous *tsFingerprintLexeme
	for i := range s.tokens {
		t := &s.tokens[i]
		if t.value.kind != "comment" {
			previous = t
			continue
		}
		if previous == nil || !strings.HasPrefix(t.value.text, "/*") ||
			!strings.ContainsRune(t.value.text, '\n') ||
			bytes.ContainsRune(src[previous.end:t.start], '\n') {
			continue
		}
		for _, next := range s.tokens[i+1:] {
			if next.value.kind == "comment" {
				continue
			}
			if !bytes.ContainsRune(src[t.end:next.start], '\n') {
				s.hazards = append(s.hazards, t.tsFingerprintSpan)
			}
			break
		}
	}
}

func typeScriptSemicolonGrammar(n *tsFingerprintSyntax) bool {
	switch n.kind {
	case "expression_statement":
		return len(n.children) > 0 && !typeScriptNamespace(n.children[0])
	case "export_statement":
		return n.declaration == nil
	case "lexical_declaration", "variable_declaration", "return_statement", "throw_statement",
		"break_statement", "continue_statement", "debugger_statement", "do_statement", "import_statement",
		"import_alias", "type_alias_declaration", "function_signature", "method_signature", "abstract_method_signature",
		"public_field_definition", "field_definition", "property_signature", "call_signature", "construct_signature", "index_signature":
		return true
	default:
		return false
	}
}

func typeScriptNamespace(n *tsFingerprintSyntax) bool {
	return n.kind == "internal_module" || n.kind == "module"
}

func typeScriptCommaEnd(n *tsFingerprintSyntax) bool {
	return n.parent != nil && (n.parent.kind == "interface_body" || n.parent.kind == "object_type")
}

func isScriptClassField(kind string) bool {
	return kind == "public_field_definition" || kind == "field_definition"
}

func (f *tsFingerprintFile) syntaxEnd(n *tsFingerprintSyntax) uint32 {
	end := n.end
	// tree-sitter-typescript can extend a declaration node through a
	// same-line trailing comment when automatic semicolon insertion ends a
	// block-bodied statement. The fingerprint span is the authored syntax
	// node, so recover its end from the last lexical token in the capture.
	// readTokens has already removed comment tokens while retaining tokens
	// inside strings, templates and regular expressions as single leaves.
	if stream := f.streamFor(n); stream != nil {
		tokens := stream.tokensIn(tsFingerprintSpan{start: n.start, end: n.end})
		for i := len(tokens) - 1; i >= 0; i-- {
			if tokens[i].start < tokens[i].end {
				end = tokens[i].end
				break
			}
		}
	}
	if n.kind == "method_signature" || n.kind == "abstract_method_signature" ||
		n.kind == "property_signature" || isScriptClassField(n.kind) ||
		n.kind == "call_signature" || n.kind == "construct_signature" || n.kind == "index_signature" {
		if tok := f.streamFor(n).nextToken(end); tok != nil && n.parent != nil && tok.end <= n.parent.end &&
			(tok.value.text == ";" || typeScriptCommaEnd(n) && tok.value.text == ",") {
			end = tok.end
		}
	}
	return end
}

func (f *tsFingerprintFile) directivePrologue(block *tsFingerprintSyntax) []goToken {
	var out []goToken
	for _, n := range block.children {
		switch n.kind {
		case "{", "}", "comment", "hash_bang_line":
			continue
		case "expression_statement":
			if len(n.children) != 0 && n.children[0].kind == "string" {
				out = append(out, goToken{kind: "directive", text: n.children[0].text(f.src)})
				for _, tok := range f.streamFor(n).tokensIn(n.tsFingerprintSpan) {
					if tok.value.text == ";" || tok.value.kind == "statement-end" {
						out = append(out, tok.value)
					}
				}
				continue
			}
		}
		break
	}
	return out
}

func (f *tsFingerprintFile) fingerprint(def *tsDef) NodeFingerprint {
	unknown := NodeFingerprint{Withheld: WithheldNoExactNode}
	if f == nil {
		return unknown
	}
	switch def.kind {
	case "JSField", "JSProp":
		return NodeFingerprint{Withheld: WithheldField}
	case "JSModule", "JSTest":
		return unknown
	}
	entries := f.defs[tsFingerprintSpan{def.start, def.end}]
	if len(entries) > 1 {
		return NodeFingerprint{Withheld: WithheldSharedSpec}
	}
	if len(entries) == 0 {
		return unknown
	}
	n := entries[0]
	if n.kind == "variable_declarator" && (n.name.kind == "array_pattern" || n.name.kind == "object_pattern") {
		return NodeFingerprint{Withheld: WithheldSharedSpec}
	}
	if !isTypeScriptFingerprintName(n.name.kind) || f.split[n] || f.isAmbient(n) {
		return unknown
	}
	body, binding, eligible := f.ownedRegions(n)
	if !eligible {
		return unknown
	}

	return f.fingerprintNode(n, body, binding, "typescript-context-v1")
}

func (f *tsFingerprintFile) fingerprintNode(n *tsFingerprintSyntax, body tsFingerprintSpan, binding *tsFingerprintSyntax, domain string) NodeFingerprint {
	unknown := NodeFingerprint{Withheld: WithheldNoExactNode}
	span := tsFingerprintSpan{n.start, f.syntaxEnd(n)}
	if n.parent != nil && n.parent.kind == "export_statement" && n.parent.declaration == n {
		span.start = n.parent.start
	}
	decorators := f.leadingDecorators(n)
	if len(decorators) > 0 && decorators[0].start < span.start {
		span.start = decorators[0].start
	}
	stream := f.streamFor(n)
	for _, hazard := range stream.hazards {
		if span.start <= hazard.start && hazard.end <= span.end {
			return unknown
		}
	}
	var signature, bodyTokens, writtenContext []goToken
	for _, tok := range stream.tokensIn(span) {
		if tok.marker != nil && (tok.marker.start < span.start ||
			n.kind == "assignment_expression" && tok.marker == n.parent) {
			continue
		}
		switch {
		case typeScriptContextToken(tok, n.start, decorators):
			writtenContext = append(writtenContext, tok.value)
		case body.start < body.end && body.start <= tok.start && tok.end <= body.end:
			bodyTokens = append(bodyTokens, tok.value)
		default:
			signature = append(signature, tok.value)
		}
	}
	rng, ok := f.ranges.Range(int(span.start), int(span.end))
	if !ok || len(signature) == 0 || body.start < body.end && len(bodyTokens) == 0 {
		return unknown
	}
	fp := NodeFingerprint{Signature: encodeTokens(signature), Node: &rng,
		Context: encodeTokens(f.contextTokens(n, binding, writtenContext, domain))}
	if len(bodyTokens) != 0 {
		fp.Body = encodeTokens(bodyTokens)
	}
	return fp
}

func isTypeScriptFingerprintName(kind string) bool {
	switch kind {
	case "identifier", "property_identifier", "private_property_identifier", "type_identifier":
		return true
	default:
		return false
	}
}

func (f *tsFingerprintFile) isAmbient(n *tsFingerprintSyntax) bool {
	for ; n != nil; n = n.parent {
		if n.kind == "ambient_declaration" {
			return true
		}
	}
	return false
}

func (f *tsFingerprintFile) ownedRegions(n *tsFingerprintSyntax) (body tsFingerprintSpan, binding *tsFingerprintSyntax, ok bool) {
	switch n.kind {
	case "method_definition", "method_signature", "abstract_method_signature":
		owner := n.parent
		if owner == nil {
			return body, nil, false
		}
		switch owner.kind {
		case "class_body":
			cls := owner.parent
			if cls == nil || cls.name == nil || (cls.kind != "class_declaration" && cls.kind != "abstract_class_declaration") {
				return body, nil, false
			}
		case "interface_body":
			// The grammar also calls interface accessor signatures methods.
			// A method literally named get or set has an identifier name
			// child, not an accessor keyword child.
			if slices.ContainsFunc(n.children, func(child *tsFingerprintSyntax) bool {
				return child.kind == "get" || child.kind == "set"
			}) {
				return body, nil, false
			}
		default:
			return body, nil, false
		}
	case "variable_declarator":
		binding = n.parent
		if binding == nil || (binding.kind != "lexical_declaration" && binding.kind != "variable_declaration") || n.value == nil {
			return body, nil, false
		}
		scope := binding.parent
		if scope != nil && scope.kind == "export_statement" {
			scope = scope.parent
		}
		if scope == nil || (scope.kind != "program" &&
			(scope.kind != "statement_block" || scope.parent == nil || !typeScriptNamespace(scope.parent))) {
			return body, nil, false
		}
		value := n.value
		switch value.kind {
		case "arrow_function", "function_expression", "generator_function":
			if value.body == nil {
				return body, nil, false
			}
			value = value.body
		}
		return value.tsFingerprintSpan, binding, true
	case "type_alias_declaration":
		if n.value == nil {
			return body, nil, false
		}
		return tsFingerprintSpan{n.value.start, n.end}, nil, true
	}
	if n.body != nil {
		body = n.body.tsFingerprintSpan
	}
	return body, nil, true
}

func (f *tsFingerprintFile) leadingDecorators(n *tsFingerprintSyntax) []*tsFingerprintSyntax {
	var out []*tsFingerprintSyntax
	if n.parent == nil {
		return out
	}
	parent := n.parent
	switch parent.kind {
	case "export_statement":
		for _, child := range parent.children {
			if child == n {
				break
			}
			if child.kind == "decorator" {
				out = append(out, child)
			}
		}
	case "class_body":
		i := slices.Index(parent.children, n)
		for i--; i >= 0; i-- {
			child := parent.children[i]
			if child.kind == "comment" {
				continue
			}
			if child.kind != "decorator" {
				break
			}
			out = append(out, child)
		}
		slices.Reverse(out)
	}
	for _, child := range n.children {
		if child.kind == "decorator" {
			out = append(out, child)
		}
	}
	return out
}

func typeScriptContextToken(tok tsFingerprintLexeme, innerStart uint32, decorators []*tsFingerprintSyntax) bool {
	if tok.start < innerStart && (tok.value.text == "export" || tok.value.text == "default") {
		return true
	}
	for _, decor := range decorators {
		if decor.start <= tok.start && tok.end <= decor.end {
			return true
		}
	}
	return false
}

func (f *tsFingerprintFile) contextTokens(n, binding *tsFingerprintSyntax, written []goToken, domain string) []goToken {
	context := []goToken{{kind: domain}, {kind: "extension", text: f.ext}}
	if f.module {
		context = append(context, goToken{kind: "module"})
	} else {
		context = append(context, goToken{kind: "script"})
	}
	context = append(context, goToken{kind: "file-prologue"})
	context = append(context, f.prologue...)
	if binding != nil && len(binding.children) != 0 {
		context = append(context, goToken{kind: "binding", text: binding.children[0].text(f.src)})
		if outer := binding.parent; outer != nil && outer.kind == "export_statement" {
			context = append(context, goToken{kind: "statement-export"})
		}
	}

	var ancestors []*tsFingerprintSyntax
	var owners, prologues []goToken
	for p := n.parent; p != nil; p = p.parent {
		ancestors = append(ancestors, p)
	}
	for i := len(ancestors) - 1; i >= 0; i-- {
		p := ancestors[i]
		switch p.kind {
		case "class", "class_declaration", "abstract_class_declaration":
			if p.name != nil {
				owners = append(owners, goToken{kind: "owner", text: p.name.text(f.src)})
			} else if domain == jsFingerprintDomain {
				name := "<anonymous>"
				if bound := p.parent; bound != nil && bound.kind == "variable_declarator" && bound.name != nil {
					name = bound.name.text(f.src)
				}
				owners = append(owners, goToken{kind: "owner", text: name})
			}
		case "internal_module", "module":
			if p.name != nil {
				for _, token := range f.streamFor(p.name).tokensIn(p.name.tsFingerprintSpan) {
					if isTypeScriptFingerprintName(token.value.kind) {
						owners = append(owners, goToken{kind: "owner", text: token.value.text})
					}
				}
			}
		case "arrow_function", "function_expression", "generator_function", "function_declaration",
			"generator_function_declaration", "method_definition":
			if p.body != nil && p.body.kind == "statement_block" {
				prologues = append(prologues, goToken{kind: "enclosing-prologue"})
				prologues = append(prologues, f.directivePrologue(p.body)...)
			}
		}
	}
	context = append(context, goToken{kind: "owners"})
	context = append(context, owners...)
	context = append(context, prologues...)
	context = append(context, goToken{kind: "declaration-context"})
	return append(context, written...)
}
