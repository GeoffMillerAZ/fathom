package extractor

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// CSharpTest is one xUnit, NUnit or MSTest test method, read as JavaTest is.
type CSharpTest = JavaTest

// CSharpConditional refuses a file with conditional directives, because the
// build decides which tests exist.
const CSharpConditional = "conditional-directives"

const csharpTestsQuery = `
[(class_declaration name: (identifier) @name)
 (struct_declaration name: (identifier) @name)
 (interface_declaration name: (identifier) @name)
 (record_declaration name: (identifier) @name)] @type
(method_declaration name: (identifier) @name) @method
(method_declaration body: (_) @body)
(_ (attribute_list (attribute name: (_) @annotation) @attribute)) @owner
(attribute_argument) @argument
(comment) @comment
[(string_literal) (verbatim_string_literal) (raw_string_literal)
 (interpolated_string_expression) (character_literal)] @literal
(invocation_expression function: (member_access_expression expression: (_) @receiver name: (_) @call))
(invocation_expression function: [(identifier) (generic_name)] @call)
(invocation_expression function: (conditional_access_expression (member_binding_expression name: (_) @call)))
`

var (
	csharpTestAttributes = []string{"Fact", "Theory", "Test", "TestCase", "TestCaseSource", "TestMethod", "DataTestMethod"}
	// csharpTestWord gates the refusals: a file that never writes a test
	// attribute name holds no test, whether or not it can be read.
	csharpTestWord = regexp.MustCompile(`\b(Fact|Theory|Test|TestCase|TestCaseSource|TestMethod|DataTestMethod)(Attribute)?\b`)
	csharpSkipArg  = regexp.MustCompile(`^Skip\s*=`)
)

// ScanCSharpTests returns the tests of a whole file in source order, or the
// reason it could not read them: CSharpConditional, ScriptSyntaxError or
// ScriptUnreadable. A file that names no test attribute has no tests.
func ScanCSharpTests(ctx context.Context, src []byte) ([]CSharpTest, string) {
	if !csharpTestWord.Match(src) {
		return nil, ""
	}
	// The grammar and the compiler must end lines alike.
	if !plainCSharpSource(src) {
		return nil, ScriptUnreadable
	}
	if csharpConditionalTexts(src) != nil {
		return nil, CSharpConditional
	}
	lease, err := tsengine.AcquireParser(ctx, "csharp-tests", "csharp", "tree_sitter_c_sharp")
	if err != nil {
		return nil, ScriptUnreadable
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("csharp-tests").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(csharpTestsQuery); err != nil {
			return nil, ScriptUnreadable
		}
		parser.SetCached("csharp-tests", query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return nil, scriptFailure(err)
	}
	defer tree.Close()
	flagged, err := tree.RootErrorFlag()
	if err != nil {
		return nil, scriptFailure(err)
	}
	if flagged {
		return nil, ScriptSyntaxError
	}
	matches, err := query.Run(tree)
	if err != nil {
		return nil, scriptFailure(err)
	}

	type span = [2]uint32
	type declaration struct {
		span
		name   string
		line   int
		method bool
	}
	type attribute struct {
		span
		owner [2]uint32
		name  string
	}
	var declarations []declaration
	var attributes []attribute
	bodies, skipArgs, calls := map[span]span{}, []uint32{}, []uint32{}
	// The spans the body digest drops (comments) or keeps as written.
	comments, literals := map[uint32]uint32{}, map[uint32]uint32{}
	text := func(n tsengine.Node) string { return n.Text(src) }
	// last is a name without its namespace and type arguments.
	last := func(name string) string {
		name, _, _ = strings.Cut(name, "<")
		return strings.TrimSpace(name[strings.LastIndexAny(name, ".:")+1:])
	}
	for _, match := range matches {
		captured := map[string]tsengine.Node{}
		for _, c := range match.Captures {
			captured[c.Name] = c.Node
		}
		at := func(name string) span { return span{captured[name].StartByte, captured[name].EndByte} }
		switch {
		case captured["type"].EndByte != 0:
			declarations = append(declarations, declaration{at("type"), text(captured["name"]), captured["name"].Line(), false})
		case captured["method"].EndByte != 0:
			declarations = append(declarations, declaration{at("method"), text(captured["name"]), captured["name"].Line(), true})
		case captured["body"].EndByte != 0:
			// A method ends where its body does, or one semicolon later.
			bodies[at("body")] = at("body")
		case captured["owner"].EndByte != 0:
			name := strings.TrimSuffix(last(text(captured["annotation"])), "Attribute")
			attributes = append(attributes, attribute{at("attribute"), at("owner"), name})
		case captured["argument"].EndByte != 0:
			if csharpSkipArg.MatchString(text(captured["argument"])) {
				skipArgs = append(skipArgs, captured["argument"].StartByte)
			}
		case captured["comment"].EndByte != 0:
			comments[captured["comment"].StartByte] = captured["comment"].EndByte
		case captured["literal"].EndByte != 0:
			literals[captured["literal"].StartByte] = captured["literal"].EndByte
		case captured["call"].EndByte != 0:
			receiver := ""
			if r := captured["receiver"]; r.EndByte != 0 && !strings.ContainsRune(text(r), '(') {
				receiver = last(text(r))
			}
			name := text(captured["call"])
			if strings.HasPrefix(receiver, "Assert") || strings.HasSuffix(receiver, "Assert") ||
				strings.HasPrefix(name, "Should") || strings.HasPrefix(name, "Verify") {
				calls = append(calls, captured["call"].StartByte)
			}
		}
	}
	slices.SortFunc(declarations, func(a, b declaration) int { return cmp.Compare(a.span[0], b.span[0]) })
	slices.Sort(calls)

	tests, skipped := map[span]bool{}, map[span]bool{}
	for _, a := range attributes {
		if slices.Contains(csharpTestAttributes, a.name) {
			tests[a.owner] = true
		}
		skipArg := slices.ContainsFunc(skipArgs, func(at uint32) bool { return a.span[0] <= at && at < a.span[1] })
		if a.name == "Ignore" || a.name == "Explicit" || skipArg && (a.name == "Fact" || a.name == "Theory") {
			skipped[a.owner] = true
		}
	}
	ordered := make([]span, 0, len(bodies))
	for b := range bodies {
		ordered = append(ordered, b)
	}
	slices.SortFunc(ordered, func(a, b span) int { return cmp.Compare(a[0], b[0]) })

	var out []CSharpTest
	var enclosing []declaration // the types around the declaration in hand
	for _, d := range declarations {
		for len(enclosing) > 0 && enclosing[len(enclosing)-1].span[1] <= d.span[0] {
			enclosing = enclosing[:len(enclosing)-1]
		}
		if !d.method {
			enclosing = append(enclosing, d)
			continue
		}
		if !tests[d.span] {
			continue
		}
		test := CSharpTest{Line: d.line, Skipped: skipped[d.span]}
		for _, t := range enclosing {
			test.Name += t.name + "."
			test.Skipped = test.Skipped || skipped[t.span]
		}
		test.Name += d.name
		// The method's own body is the first one that starts inside it: a
		// local function is not a method_declaration.
		n, _ := slices.BinarySearchFunc(ordered, d.span[0], func(b span, at uint32) int { return cmp.Compare(b[0], at) })
		if n < len(ordered) && ordered[n][1] <= d.span[1] {
			body := ordered[n]
			from, _ := slices.BinarySearch(calls, body[0])
			to, _ := slices.BinarySearch(calls, body[1])
			test.Assertions, test.Body = to-from, csharpBodyDigest(src, body[0], body[1], comments, literals)
		}
		out = append(out, test)
	}
	return out, ""
}

// csharpBodyDigest digests src[from:to] without comments and with each run of
// space outside a literal read as one.
func csharpBodyDigest(src []byte, from, to uint32, comments, literals map[uint32]uint32) string {
	var out []byte
	gap := false
	word := func(c byte) bool {
		return c == '_' || c >= 0x80 || '0' <= c && c <= '9' || 'a' <= c|0x20 && c|0x20 <= 'z'
	}
	for i := from; i < to; i++ {
		if end, ok := comments[i]; ok {
			i, gap = end-1, true
			continue
		}
		if bytes.IndexByte([]byte(" \t\r\n\v\f"), src[i]) >= 0 {
			gap = true
			continue
		}
		if gap && len(out) > 0 && word(out[len(out)-1]) && word(src[i]) {
			out = append(out, ' ')
		}
		gap = false
		if end, ok := literals[i]; ok {
			out = append(out, src[i:end]...)
			i = end - 1
			continue
		}
		out = append(out, src[i])
	}
	sum := sha256.Sum256(out)
	return hex.EncodeToString(sum[:])
}
