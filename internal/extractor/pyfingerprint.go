package extractor

import (
	"bytes"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The pinned grammar supplies the declaration boundaries and atomic source
// tokens. Layout is scanned over the entire authored file so indentation
// tokens are relative to their lexical suite, not a dedented substring.
const pythonFingerprintQuery = `
[(ERROR) (MISSING)] @invalid
[(identifier) (integer) (float)] @atom
(string) @string
(comment) @comment
(line_continuation) @continuation
(function_definition name: (identifier) @name ":" @boundary body: (block) @suite) @function
(class_definition name: (identifier) @name ":" @boundary body: (block) @suite) @class
(module (expression_statement (assignment left: (identifier) "=" @boundary right: (_) @rhs) @definition))
(assignment right: (assignment)) @shared
(assignment left: (pattern_list)) @shared
(decorated_definition (decorator) @decorator definition: (_) @decorated)
(future_import_statement) @future
(module (_) @top)
`

type pythonToken struct {
	start, end int
	value      goToken
}

type pythonLexeme struct {
	end  int
	kind string
}

type pythonRegion struct {
	def      tsengine.Node
	boundary tsengine.Node
	suite    tsengine.Node
	rhs      tsengine.Node
	name     tsengine.Node
}

type pythonFacts struct {
	ranges     core.SourceIndex
	tokens     []pythonToken
	regions    map[uint32]pythonRegion
	shared     []tsengine.Node
	scopes     []pythonScope
	decorators map[uint32][]tsengine.Node
	future     []goToken
	contextOK  bool
}

type pythonScope struct {
	node   tsengine.Node
	parent int
	name   string
}

var pythonEncoding = regexp.MustCompile(`^[ \t\f]*#.*?coding[:=][ \t]*([-_.a-zA-Z0-9]+)`)

func plainPythonSource(src []byte) bool {
	if !utf8.Valid(src) || bytes.HasPrefix(src, []byte{0xef, 0xbb, 0xbf}) {
		return false
	}
	for i := 0; i < 2 && len(src) != 0; i++ {
		line := src
		if boundary := bytes.IndexAny(src, "\r\n"); boundary >= 0 {
			next := boundary + 1
			if src[boundary] == '\r' && next < len(src) && src[next] == '\n' {
				next++
			}
			line, src = src[:boundary], src[next:]
		} else {
			src = nil
		}
		if match := pythonEncoding.FindSubmatch(line); match != nil {
			coding := strings.ToLower(strings.ReplaceAll(string(match[1]), "_", "-"))
			return coding == "utf-8" || coding == "utf8" || strings.HasPrefix(coding, "utf-8-")
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 && trimmed[0] != '#' {
			break
		}
	}
	return true
}

// Python counts a bare carriage return as one physical line ending. Adapt
// only the coordinate index's input, preserving the exact offsets and leaving
// the parsed source and the authored bytes used for hashing untouched.
func pythonSourceIndex(src []byte) core.SourceIndex {
	var coordinates []byte
	for offset, b := range src {
		if b != '\r' || (offset+1 < len(src) && src[offset+1] == '\n') {
			continue
		}
		if coordinates == nil {
			coordinates = bytes.Clone(src)
		}
		coordinates[offset] = '\n'
	}
	if coordinates != nil {
		return core.NewSourceIndex(coordinates)
	}
	return core.NewSourceIndex(src)
}

func readPythonFacts(p *tsengine.Parser, tree *tsengine.Tree, src []byte) *pythonFacts {
	if !plainPythonSource(src) {
		return nil
	}
	q, ok := p.Cached("python-fingerprints").(*tsengine.Query)
	if !ok {
		var err error
		q, err = p.CompileQuery(pythonFingerprintQuery)
		if err != nil {
			return nil
		}
		p.SetCached("python-fingerprints", q)
	}
	matches, err := q.Run(tree)
	if err != nil {
		return nil
	}
	out := &pythonFacts{
		ranges:  pythonSourceIndex(src),
		regions: make(map[uint32]pythonRegion), decorators: make(map[uint32][]tsengine.Node),
	}
	atoms := make(map[int]pythonLexeme)
	futures := make(map[uint32]tsengine.Node)
	var tops []tsengine.Node
	for _, match := range matches {
		var region pythonRegion
		var decorator, decorated tsengine.Node
		var isScope, isClass bool
		for _, capture := range match.Captures {
			n := capture.Node
			switch capture.Name {
			case "invalid":
				return nil
			case "atom", "string", "comment", "continuation":
				if int(n.EndByte) > atoms[int(n.StartByte)].end {
					atoms[int(n.StartByte)] = pythonLexeme{int(n.EndByte), capture.Name}
				}
			case "definition", "function", "class":
				region.def = n
				isScope = capture.Name != "definition"
				isClass = capture.Name == "class"
			case "name":
				region.name = n
			case "boundary":
				region.boundary = n
			case "suite":
				region.suite = n
			case "rhs":
				region.rhs = n
			case "shared":
				out.shared = append(out.shared, n)
			case "future":
				futures[n.StartByte] = n
			case "top":
				tops = append(tops, n)
			case "decorator":
				decorator = n
			case "decorated":
				decorated = n
			}
		}
		if region.def.EndByte != 0 {
			out.regions[region.def.StartByte] = region
			if isScope {
				scope := pythonScope{node: region.def}
				if isClass {
					scope.name = region.name.Text(src)
				}
				out.scopes = append(out.scopes, scope)
			}
		}
		if decorator.EndByte != 0 && decorated.EndByte != 0 {
			out.decorators[decorated.StartByte] = append(out.decorators[decorated.StartByte], decorator)
		}
	}
	out.tokens, ok = scanPythonTokens(src, atoms)
	if !ok {
		return nil
	}
	slices.SortFunc(out.scopes, func(a, b pythonScope) int {
		return int(a.node.StartByte) - int(b.node.StartByte)
	})
	parent := -1
	for i := range out.scopes {
		scope := &out.scopes[i]
		for parent >= 0 && out.scopes[parent].node.EndByte < scope.node.EndByte {
			parent = out.scopes[parent].parent
		}
		scope.parent = parent
		parent = i
	}
	out.contextOK = out.readFuturePrefix(tops, futures, atoms)
	return out
}

// Accept only a possibly parenthesized expression of one or more ordinary
// text literals as the module's optional initial docstring.
func (f *pythonFacts) docstring(node tsengine.Node, atoms map[int]pythonLexeme) bool {
	tokens := f.inRegion(int(node.StartByte), int(node.EndByte))
	for len(tokens) > 1 && tokens[0].value.text == "(" && tokens[len(tokens)-1].value.text == ")" {
		tokens = tokens[1 : len(tokens)-1]
	}
	for _, t := range tokens {
		if atoms[t.start].kind != "string" {
			return false
		}
		switch pythonStringPrefix(t.value.text) {
		case "", "r", "u":
		default:
			return false
		}
	}
	return len(tokens) > 0
}

func (f *pythonFacts) readFuturePrefix(tops []tsengine.Node, futures map[uint32]tsengine.Node, atoms map[int]pythonLexeme) bool {
	sortPythonNodes(tops)
	first, seen := true, 0
	for _, top := range tops {
		if atoms[int(top.StartByte)].kind == "comment" {
			continue
		}
		if future, ok := futures[top.StartByte]; ok && future.EndByte == top.EndByte {
			f.future = append(f.future, goToken{kind: "future"})
			f.future = append(f.future, f.tokensIn(int(future.StartByte), int(future.EndByte))...)
			seen++
		} else if !first || !f.docstring(top, atoms) {
			break
		}
		first = false
	}
	return seen == len(futures)
}

func pythonStringPrefix(literal string) string {
	i := strings.IndexAny(literal, "\"'")
	if i < 0 {
		return ""
	}
	return strings.ToLower(literal[:i])
}

func sortPythonNodes(nodes []tsengine.Node) {
	slices.SortFunc(nodes, func(a, b tsengine.Node) int {
		return int(a.StartByte) - int(b.StartByte)
	})
}

func (f *pythonFacts) owner(def *tsDef) int {
	i := sort.Search(len(f.scopes), func(i int) bool {
		return f.scopes[i].node.StartByte >= def.start
	}) - 1
	for i >= 0 && f.scopes[i].node.EndByte < def.end {
		i = f.scopes[i].parent
	}
	return i
}

func (f *pythonFacts) fingerprint(def *tsDef) NodeFingerprint {
	if f == nil {
		return NodeFingerprint{Withheld: WithheldNoExactNode}
	}
	region, ok := f.regions[def.start]
	switch def.kind {
	case "PythonField":
		return NodeFingerprint{Withheld: WithheldField}
	case "PythonVar":
		if owner := f.owner(def); owner >= 0 && f.scopes[owner].name != "" {
			return NodeFingerprint{Withheld: WithheldField}
		}
		for _, node := range f.shared {
			if node.StartByte <= def.start && def.end <= node.EndByte {
				return NodeFingerprint{Withheld: WithheldSharedSpec}
			}
		}
		if region.rhs.EndByte == 0 {
			return NodeFingerprint{Withheld: WithheldNoExactNode}
		}
	case "PythonFunc", "PythonClass":
		if region.suite.EndByte == 0 {
			return NodeFingerprint{Withheld: WithheldNoExactNode}
		}
	default:
		return NodeFingerprint{Withheld: WithheldNoExactNode}
	}
	if !ok || region.boundary.EndByte == 0 {
		return NodeFingerprint{Withheld: WithheldNoExactNode}
	}

	start, end := int(region.def.StartByte), f.writtenEnd(region.def)
	sigEnd, bodyStart := int(region.boundary.EndByte), int(region.suite.StartByte)
	if region.rhs.EndByte != 0 {
		sigEnd = int(region.boundary.StartByte)
		bodyStart = int(region.boundary.EndByte)
	}
	bodyStart = f.firstWrittenToken(bodyStart, end)
	sig, body := f.tokensIn(start, sigEnd), f.tokensIn(bodyStart, end)
	rng, ok := f.ranges.Range(start, end)
	if !ok || len(sig) == 0 || len(body) == 0 {
		return NodeFingerprint{Withheld: WithheldNoExactNode}
	}

	fp := NodeFingerprint{Body: encodeTokens(body), BodyTokenCount: len(body), Signature: encodeTokens(sig), Node: &rng}
	if def.kind != "PythonVar" {
		fp.SignatureShape = maskDeclaredName(sig, f.tokenIndex(start, sigEnd, int(region.name.StartByte)), pythonLiteral)
	}
	if !f.contextOK {
		return fp
	}
	context := append([]goToken{{kind: "python-context-v1"}}, f.future...)
	for i := f.owner(def); i >= 0; i = f.scopes[i].parent {
		if name := f.scopes[i].name; name != "" {
			context = append(context, goToken{kind: "class", text: name})
			break
		}
	}
	decorators := f.decorators[def.start]
	sortPythonNodes(decorators)
	for _, decorator := range decorators {
		context = append(context, goToken{kind: "decorator"})
		context = append(context, f.tokensIn(int(decorator.StartByte)+1, int(decorator.EndByte))...)
	}
	fp.Context = encodeTokens(context)
	return fp
}

// tokenIndex is the index in tokensIn(start, end) of the token at byte offset
// at, -1 when none starts there.
func (f *pythonFacts) tokenIndex(start, end, at int) int {
	region := f.inRegion(start, end)
	skipped := len(region) - len(f.tokensIn(start, end))
	for i, t := range region {
		if t.start == at && t.value.kind == "token" {
			return i - skipped
		}
	}
	return -1
}

// pythonLiteral reports a string or number token.
func pythonLiteral(t goToken) bool {
	if t.kind != "token" || t.text == "" {
		return false
	}
	digits := strings.TrimPrefix(t.text, ".")
	return strings.ContainsAny(t.text, `"'`) || digits != "" && digits[0] >= '0' && digits[0] <= '9'
}

func (f *pythonFacts) firstWrittenToken(start, end int) int {
	for _, t := range f.inRegion(start, end) {
		if t.value.kind == "token" {
			return t.start
		}
	}
	return end
}

func (f *pythonFacts) writtenEnd(node tsengine.Node) int {
	tokens := f.inRegion(int(node.StartByte), int(node.EndByte))
	for i := len(tokens) - 1; i >= 0; i-- {
		if tokens[i].value.kind == "token" {
			return tokens[i].end
		}
	}
	return int(node.StartByte)
}

func (f *pythonFacts) inRegion(start, end int) []pythonToken {
	a := sort.Search(len(f.tokens), func(i int) bool { return f.tokens[i].start >= start })
	b := sort.Search(len(f.tokens), func(i int) bool { return f.tokens[i].start >= end })
	if a > b {
		return nil
	}
	return f.tokens[a:b]
}

func (f *pythonFacts) tokensIn(start, end int) []goToken {
	var stream []goToken
	for _, t := range f.inRegion(start, end) {
		if t.start == start && (t.value.kind == "indent" || t.value.kind == "dedent") {
			continue
		}
		if t.end > end {
			return nil
		}
		stream = append(stream, t.value)
	}
	return stream
}

// Longest spellings first. Delimiters and literal text retain their source
// spelling; logical layout has its own token kind and carries no coordinates.
var pythonOperators = []string{
	"**=", "//=", "<<=", ">>=", "...", "**", "//", "<<", ">>", "==", "!=", "<=", ">=",
	":=", "->", "+=", "-=", "*=", "/=", "%=", "@=", "&=", "|=", "^=",
}

func scanPythonTokens(src []byte, atoms map[int]pythonLexeme) ([]pythonToken, bool) {
	var out []pythonToken
	indent := []int{0}
	depth, column := 0, 0
	lineStart, logical := true, false
	emit := func(kind, text string, start, end int) {
		out = append(out, pythonToken{start, end, goToken{kind: kind, text: text}})
	}
	for i := 0; i < len(src); {
		atom, captured := atoms[i]
		if captured && (atom.end <= i || atom.end > len(src)) {
			return nil, false
		}
		if captured && (atom.kind == "comment" || atom.kind == "continuation") {
			if atom.kind == "continuation" {
				lineStart = false
			}
			i = atom.end
			continue
		}
		// The grammar sometimes consumes the continuation as string-token
		// trivia without capturing it. Captured strings and comments have
		// already claimed their bytes, so only an exposed line break joins here.
		if !captured && src[i] == '\\' && i+1 < len(src) {
			end := i + 1
			if src[end] == '\r' {
				end++
			}
			if end < len(src) && src[end] == '\n' {
				end++
			}
			if end > i+1 {
				i, lineStart = end, false
				continue
			}
		}
		switch src[i] {
		case ' ':
			column++
			i++
			continue
		case '\t':
			column = (column/8 + 1) * 8
			i++
			continue
		case '\f':
			column = 0
			i++
			continue
		case '\n', '\r':
			if depth == 0 && logical {
				emit("newline", "", i, i)
				logical = false
			}
			if src[i] == '\r' && i+1 < len(src) && src[i+1] == '\n' {
				i++
			}
			i++
			column, lineStart = 0, true
			continue
		}
		if lineStart && depth == 0 {
			if column > indent[len(indent)-1] {
				indent = append(indent, column)
				emit("indent", "", i, i)
			}
			for len(indent) > 1 && column < indent[len(indent)-1] {
				indent = indent[:len(indent)-1]
				emit("dedent", "", i, i)
			}
			if indent[len(indent)-1] != column {
				return nil, false
			}
		}
		lineStart, logical = false, true
		end := atom.end
		if !captured {
			end = i + 1
			switch src[i] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			default:
				start := src[i]
				switch {
				case (start >= 'a' && start <= 'z') || (start >= 'A' && start <= 'Z') || start == '_':
					for end < len(src) && ((src[end] >= 'a' && src[end] <= 'z') || (src[end] >= 'A' && src[end] <= 'Z') ||
						(src[end] >= '0' && src[end] <= '9') || src[end] == '_') {
						end++
					}
				case strings.IndexByte("+-*/%~@&|^<>=!:;,.", start) >= 0:
					for _, op := range pythonOperators {
						if bytes.HasPrefix(src[i:], []byte(op)) {
							end = i + len(op)
							break
						}
					}
				default:
					return nil, false
				}
			}
		}
		if depth < 0 {
			return nil, false
		}
		text := string(src[i:end])
		if atom.kind == "string" && strings.HasPrefix(pythonStringPrefix(text), "t") {
			return nil, false // outside the pinned Python 3.13 syntax
		}
		emit("token", text, i, end)
		i = end
	}
	return out, depth == 0
}
