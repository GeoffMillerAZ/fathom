package extractor

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// JavaTest is one JUnit 4 or 5 test method. Name is the chain of enclosing type
// names and the method name, joined by dots. Body digests the tokens of the
// method body and is empty for a method without one.
type JavaTest struct {
	Name       string
	Line       int
	Skipped    bool
	Assertions int
	Body       string
}

const (
	// JavaJUnit3 refuses a file where a test may be a name and no annotation:
	// a class extends a TestCase, or a class with a superclass has a public void
	// test method without a parameter or a test annotation.
	JavaJUnit3 = "junit3"
	// JavaOtherRunner refuses a TestNG file, whose Test annotation can disable
	// a test by an argument.
	JavaOtherRunner = "runner-unread"
)

const javaTestsQuery = `
[(class_declaration name: (identifier) @name)
 (interface_declaration name: (identifier) @name)
 (enum_declaration name: (identifier) @name)
 (record_declaration name: (identifier) @name)] @type
(method_declaration name: (identifier) @name) @method
(method_declaration body: (block) @body)
(_ (modifiers [(marker_annotation name: (_) @annotation)
               (annotation name: (_) @annotation)])) @owner
(class_declaration superclass: (superclass (_) @super)) @sub
(method_declaration (modifiers) @modifiers type: (void_type) parameters: (formal_parameters) @parameters) @void
(method_invocation name: (identifier) @call)
(import_declaration (scoped_identifier) @import)
`

var javaTestAnnotations = []string{"Test", "ParameterizedTest", "RepeatedTest", "TestFactory", "TestTemplate"}

// ScanJavaTests returns the tests of a whole file in source order, or the
// reason it could not read them. The reasons are those of ScanJavaLexical,
// JavaJUnit3 and JavaOtherRunner.
func ScanJavaTests(ctx context.Context, src []byte) ([]JavaTest, string) {
	if javaEscapedCode(src) {
		return nil, JavaUnicodeEscape
	}
	lease, err := tsengine.AcquireParser(ctx, "java-tests", "java", "tree_sitter_java")
	if err != nil {
		return nil, ScriptUnreadable
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("java-tests").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(javaTestsQuery); err != nil {
			return nil, ScriptUnreadable
		}
		parser.SetCached("java-tests", query)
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
	var declarations []declaration
	// The classes with a superclass, and the public void methods without a
	// parameter.
	subclasses, plain := map[span]bool{}, map[span]bool{}
	bodies, annotations, calls := map[uint32]span{}, map[span][]string{}, []uint32{}
	text := func(n tsengine.Node) string { return n.Text(src) }
	last := func(name string) string { return strings.TrimSpace(name[strings.LastIndexByte(name, '.')+1:]) }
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
			// A method ends where its body does.
			bodies[captured["body"].EndByte] = at("body")
		case captured["owner"].EndByte != 0:
			annotations[at("owner")] = append(annotations[at("owner")], last(text(captured["annotation"])))
		case captured["super"].EndByte != 0:
			subclasses[at("sub")] = true
			name, _, _ := strings.Cut(text(captured["super"]), "<")
			if strings.HasSuffix(last(name), "TestCase") {
				return nil, JavaJUnit3
			}
		case captured["void"].EndByte != 0:
			parameters := text(captured["parameters"])
			plain[at("void")] = slices.Contains(strings.Fields(text(captured["modifiers"])), "public") &&
				strings.TrimSpace(parameters[1:len(parameters)-1]) == ""
		case captured["call"].EndByte != 0:
			name := text(captured["call"])
			if strings.HasPrefix(name, "assert") || strings.HasPrefix(name, "verify") || name == "fail" {
				calls = append(calls, captured["call"].StartByte)
			}
		case captured["import"].EndByte != 0:
			if strings.HasPrefix(text(captured["import"]), "org.testng") {
				return nil, JavaOtherRunner
			}
		}
	}
	slices.SortFunc(declarations, func(a, b declaration) int { return cmp.Compare(a.span[0], b.span[0]) })
	slices.Sort(calls)
	skips := func(at span) bool {
		return slices.Contains(annotations[at], "Disabled") || slices.Contains(annotations[at], "Ignore")
	}

	var out []JavaTest
	var enclosing []declaration // the types around the declaration in hand
	for _, d := range declarations {
		for len(enclosing) > 0 && enclosing[len(enclosing)-1].span[1] <= d.span[0] {
			enclosing = enclosing[:len(enclosing)-1]
		}
		if !d.method {
			enclosing = append(enclosing, d)
			continue
		}
		if !slices.ContainsFunc(annotations[d.span], func(a string) bool { return slices.Contains(javaTestAnnotations, a) }) {
			// A base class that was not read may be a TestCase.
			if n := len(enclosing); n > 0 && subclasses[enclosing[n-1].span] && plain[d.span] && strings.HasPrefix(d.name, "test") {
				return nil, JavaJUnit3
			}
			continue
		}
		test := JavaTest{Line: d.line, Skipped: skips(d.span)}
		for _, t := range enclosing {
			test.Name += t.name + "."
			test.Skipped = test.Skipped || skips(t.span)
		}
		test.Name += d.name
		if body, ok := bodies[d.span[1]]; ok {
			from, _ := slices.BinarySearch(calls, body[0])
			to, _ := slices.BinarySearch(calls, body[1])
			test.Assertions, test.Body = to-from, javaTokenDigest(src[body[0]:body[1]])
		}
		out = append(out, test)
	}
	return out, ""
}

// javaTokenDigest digests code without its space and comments. A literal is
// kept as written.
func javaTokenDigest(code []byte) string {
	var out []byte
	word := func(c byte) bool {
		return c == '_' || c == '$' || c >= 0x80 || '0' <= c && c <= '9' || 'a' <= c|0x20 && c|0x20 <= 'z'
	}
	gap := false
	for i := 0; i < len(code); i++ {
		c, rest := code[i], string(code[i:])
		end := i + 1
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f':
			gap = true
			continue
		case strings.HasPrefix(rest, "//"):
			if n := strings.IndexAny(rest, "\r\n"); n >= 0 {
				i += n - 1
			} else {
				i = len(code)
			}
			gap = true
			continue
		case strings.HasPrefix(rest, "/*"):
			if n := strings.Index(rest[2:], "*/"); n >= 0 {
				i += n + 3
			} else {
				i = len(code)
			}
			gap = true
			continue
		case c == '"' || c == '\'':
			quote := string(c)
			if strings.HasPrefix(rest, `"""`) {
				quote = `"""`
			}
			for end = i + len(quote); end < len(code) && !strings.HasPrefix(string(code[end:]), quote); end++ {
				if code[end] == '\\' {
					end++
				}
			}
			end = min(end+len(quote), len(code))
		}
		if gap && len(out) > 0 && word(out[len(out)-1]) && word(c) {
			out = append(out, ' ')
		}
		gap = false
		out = append(out, code[i:end]...)
		i = end - 1
	}
	sum := sha256.Sum256(out)
	return hex.EncodeToString(sum[:])
}
