package view

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Reasons a TypeScript or JavaScript test file is unknown to test
// conservation, beside those of a Go or Python file.
const (
	// TestsTitleComputed is a test or group whose title is not written out: a
	// computed title, an each table, or a call inside a function that is not a
	// describe callback.
	TestsTitleComputed = "title-computed"
	// TestsTitleRepeated is a title used twice in one block, so the two sides
	// cannot be paired.
	TestsTitleRepeated = "title-repeated"
	// TestsBindingUnread is a test, it or describe that the file declares or
	// imports from a module that is not Jest's or Vitest's.
	TestsBindingUnread = "binding-unread"
	// TestsDeclaredElsewhere is a call of a function imported from a file
	// beside this one, outside any test, which may declare tests.
	TestsDeclaredElsewhere = "declared-elsewhere"
	// TestsDeclaredConditionally is a test under an if that is gone, which may
	// never have been declared.
	TestsDeclaredConditionally = "declared-conditionally"
	// TestsCallbackUnread is a test or group whose callback is not written as
	// a function: a wrapper call or, for a group, a name.
	TestsCallbackUnread = "callback-unread"
)

var (
	scriptTestName   = regexp.MustCompile(`([._-](test|spec)\.|(^|/)(__tests__|tests?|specs?)/)`)
	scriptSuffixName = regexp.MustCompile(`([._-](test|spec)\.|(^|/)__tests__/)`)
	scriptTestCall   = regexp.MustCompile("\\b(it|test)\\b\\s*[.(`]")
	scriptRunners    = map[string]bool{"vitest": true, "@jest/globals": true, "bun:test": true}
)

// ScriptTestFile says whether the path is named as Jest or Vitest tests
// usually are.
func ScriptTestFile(name string) bool {
	return scriptGrammar(path.Ext(name)) != "" && !strings.HasSuffix(name, ".d.ts") && scriptTestName.MatchString(name)
}

// scriptCall is what a test or group callee says about running it.
type scriptCall struct {
	group, skip, only, cond, table, odd, guarded bool
}

var scriptCallees = map[string]scriptCall{
	"test": {}, "it": {}, "fit": {only: true}, "xit": {skip: true}, "xtest": {skip: true},
	"describe": {group: true}, "suite": {group: true}, "fdescribe": {group: true, only: true},
	"xdescribe": {group: true, skip: true},
}

// scriptTest is one test written with a literal title.
type scriptTest struct {
	// group is the titles of the describe calls around it, and key adds its
	// own. Neither leaves the process.
	group, key                string
	line, assertions          int
	skip, only, cond, guarded bool
	// body is a digest of the callback's tokens, "" when it has no statement.
	body string
}

type scriptTestFile struct {
	tests []scriptTest
	// groups are the written describe blocks, each with what it holds that
	// was not read: the callee and title of a test or group, or a helper call.
	groups map[string][]string
	// unread are the reasons the list of this file is not complete.
	unread map[string]bool
}

type scriptTestReader struct {
	jsFile
	// alias are the names bound to a runner's test or group, such as a
	// conditional it.
	alias map[string]bool
	// foreign are the callee names the file binds to something else.
	foreign map[string]bool
	// local are the names imported by a relative path.
	local map[string]bool
	lines []int
	out   *scriptTestFile
	only  bool
}

// readScriptTests lists the tests of a file. ok is false when it does not
// parse.
func readScriptTests(ctx context.Context, name string, source []byte) (scriptTestFile, bool) {
	out := scriptTestFile{groups: map[string][]string{"": nil}, unread: map[string]bool{}}
	if !utf8.Valid(source) || bytes.IndexByte(source, 0) >= 0 {
		return out, false
	}
	entry := scriptGrammar(path.Ext(name))
	grammar := entry
	if entry == "tsx" {
		grammar = "typescript"
	}
	root, broken, err := parseCallNodes(ctx, grammar, "tree_sitter_"+entry, source)
	if err != nil || broken {
		return out, false
	}
	r := &scriptTestReader{jsFile: jsFile{source: source}, foreign: map[string]bool{}, alias: map[string]bool{}, local: map[string]bool{}, lines: []int{0}, out: &out}
	for i, b := range source {
		if b == '\n' {
			r.lines = append(r.lines, i+1)
		}
	}
	r.bindings(root)
	r.walk(root, "", scriptCall{}, false)
	// Jest and Vitest run only the focused tests of a file that has any.
	if r.only {
		for i := range out.tests {
			out.tests[i].skip = out.tests[i].skip || !out.tests[i].only
		}
	}
	return out, true
}

// bindings marks the callee names declared here or imported from a module that
// is not a runner's.
func (r *scriptTestReader) bindings(n *pyNode) {
	mark := func(id *pyNode) {
		if _, ok := scriptCallees[r.text(id)]; ok {
			r.foreign[r.text(id)] = true
		}
	}
	var names func(*pyNode)
	names = func(k *pyNode) {
		switch k.kind {
		case "identifier", "shorthand_property_identifier_pattern":
			mark(k)
		case "object_pattern", "array_pattern", "pair_pattern", "rest_pattern", "required_parameter", "formal_parameters":
			for _, kid := range k.kids {
				names(kid)
			}
		}
	}
	switch n.kind {
	case "import_statement":
		from := ""
		for _, kid := range n.kids {
			if kid.kind == "string" {
				from = r.literal(kid).value
			}
		}
		if scriptRunners[from] {
			return
		}
		var imported func(*pyNode)
		bound := func(id *pyNode) {
			mark(id)
			r.local[r.text(id)] = r.local[r.text(id)] || strings.HasPrefix(from, ".")
		}
		imported = func(k *pyNode) {
			switch k.kind {
			case "identifier":
				bound(k)
			case "import_specifier":
				bound(k.kids[len(k.kids)-1])
			default:
				for _, kid := range k.kids {
					imported(kid)
				}
			}
		}
		for _, kid := range n.kids {
			if kid.kind == "import_clause" {
				imported(kid)
			}
		}
		return
	case "variable_declarator":
		// const { it } = require("vitest") is the runner's own.
		if len(n.kids) > 1 {
			if value := n.kids[len(n.kids)-1]; value.kind == "call_expression" && len(value.kids) == 2 &&
				r.text(value.kids[0]) == "require" && len(value.kids[1].kids) == 1 && scriptRunners[r.literal(value.kids[1].kids[0]).value] {
				return
			}
		}
		if len(n.kids) > 1 && n.kids[0].kind == "identifier" && r.isAlias(n.kids[len(n.kids)-1]) {
			r.alias[r.text(n.kids[0])], r.foreign[r.text(n.kids[0])] = true, true
		}
		if len(n.kids) > 0 {
			names(n.kids[0])
		}
	case "function_declaration":
		if len(n.kids) > 0 {
			mark(n.kids[0])
		}
	case "formal_parameters":
		names(n)
	case "arrow_function":
		if len(n.kids) == 2 && n.kids[0].kind == "identifier" {
			mark(n.kids[0])
		}
	}
	for _, kid := range n.kids {
		r.bindings(kid)
	}
}

// isAlias says whether a value is a test or group callee, or a choice of them.
func (r *scriptTestReader) isAlias(n *pyNode) bool {
	switch n.kind {
	case "identifier", "member_expression":
		for n.kind == "member_expression" {
			n = parts(n)[0]
		}
		_, ok := scriptCallees[r.text(n)]
		return n.kind == "identifier" && ok
	case "ternary_expression", "binary_expression", "parenthesized_expression":
		return slices.ContainsFunc(n.kids, r.isAlias)
	}
	return false
}

// callee reads the function of a call as a test or group callee with its
// modifiers. name is "" for any other expression.
func (r *scriptTestReader) callee(n *pyNode) (name string, c scriptCall) {
	var modifiers []string
	for {
		switch {
		case n.kind == "member_expression" && len(parts(n)) == 2:
			modifiers = append(modifiers, r.text(parts(n)[1]))
			n = parts(n)[0]
		case n.kind == "call_expression" && len(parts(n)) >= 2:
			// each(table), for(table), skipIf(x) and runIf(x) give the callee.
			n = parts(n)[0]
		case n.kind == "identifier":
			name = r.text(n)
			c, ok := scriptCallees[name]
			if !ok && !r.alias[name] {
				return "", scriptCall{}
			}
			for _, m := range modifiers {
				switch m {
				case "skip", "todo":
					c.skip = true
				case "only":
					c.only = true
				case "skipIf", "runIf":
					c.cond = true
				case "each", "for":
					c.table = true
				case "concurrent", "sequential", "failing", "fails", "shuffle":
				default:
					c.odd = true
				}
			}
			return name, c
		default:
			return "", scriptCall{}
		}
	}
}

func isScriptFunction(n *pyNode) bool {
	switch n.kind {
	case "arrow_function", "function_expression", "function", "generator_function":
		return true
	}
	return false
}

// options reads skip, todo and only of a test's options object.
func (r *scriptTestReader) options(n *pyNode, c *scriptCall) {
	for _, pair := range n.kids {
		if pair.kind != "pair" || len(pair.kids) != 2 {
			continue
		}
		key, value := r.text(pair.kids[0]), r.text(pair.kids[1])
		switch {
		case key != "skip" && key != "todo" && key != "only" || value == "false":
		case value != "true":
			c.cond = true
		case key == "only":
			c.only = true
		default:
			c.skip = true
		}
	}
}

// walk reads the calls under n. above holds what the groups around say, and
// inner is true inside a function that is not a describe callback.
func (r *scriptTestReader) walk(n *pyNode, group string, above scriptCall, inner bool) {
	if n.kind == "call_expression" {
		if r.call(n, group, above, inner) || r.hook(n) {
			return
		}
	}
	above.guarded = above.guarded || n.kind == "if_statement"
	if n.kind == "expression_statement" && len(n.kids) == 1 && r.helper(n.kids[0]) {
		r.miss(group, TestsDeclaredElsewhere, r.source[n.start:n.end])
	}
	inner = inner || isScriptFunction(n) || n.kind == "function_declaration" || n.kind == "method_definition"
	for _, kid := range n.kids {
		r.walk(kid, group, above, inner)
	}
}

// hook says whether a call sets up or tears down tests, so what it calls runs
// with them and declares none.
func (r *scriptTestReader) hook(n *pyNode) bool {
	kids := parts(n)
	switch r.text(kids[0]) {
	case "beforeAll", "beforeEach", "afterAll", "afterEach":
		return true
	}
	return false
}

// helper says whether n calls a name imported by a relative path.
func (r *scriptTestReader) helper(n *pyNode) bool {
	if n.kind == "await_expression" && len(n.kids) == 1 {
		n = n.kids[0]
	}
	if n.kind != "call_expression" {
		return false
	}
	head := parts(n)[0]
	for head.kind == "member_expression" {
		head = parts(head)[0]
	}
	return head.kind == "identifier" && r.local[r.text(head)]
}

// miss records what a group holds that was not read.
func (r *scriptTestReader) miss(group, reason string, text []byte) {
	r.out.unread[reason] = true
	r.out.groups[group] = append(r.out.groups[group], string(text))
}

// gained says whether now holds an unread entry that was does not, so that a
// literal test gone from the group may have become it.
func gained(was, now []string) bool {
	left := map[string]int{}
	for _, e := range was {
		left[e]++
	}
	for _, e := range now {
		if left[e]--; left[e] < 0 {
			return true
		}
	}
	return false
}

// call reads n when it declares a test or a group.
func (r *scriptTestReader) call(n *pyNode, group string, above scriptCall, inner bool) bool {
	kids := parts(n)
	if len(kids) < 2 || kids[len(kids)-1].kind != "arguments" {
		return false
	}
	name, c := r.callee(kids[0])
	args := parts(kids[len(kids)-1])
	if len(args) == 0 {
		return false
	}
	if name == "" {
		// (slow ? it : it.skip)('title', fn) runs by its condition.
		if kids[0].kind != "parenthesized_expression" || !r.isAlias(kids[0]) {
			return false
		}
		r.miss(group, TestsBindingUnread, r.source[kids[0].start:args[0].end])
		return true
	}
	var body *pyNode
	for _, a := range args[1:] {
		switch {
		case isScriptFunction(a):
			body = a
		case a.kind == "object":
			r.options(a, &c)
		}
	}
	title := r.literal(args[0])
	text := args[0].kind == "string" || args[0].kind == "template_string"
	referred := len(args) > 1 && (args[1].kind == "identifier" || args[1].kind == "member_expression")
	// The callback may be an argument that is no function literal. A test
	// that names one is read, without its body.
	wrapped := body == nil && slices.ContainsFunc(args[1:], func(a *pyNode) bool {
		return a.kind != "object" && a.kind != "number" && (c.group || a.kind != "identifier" && a.kind != "member_expression")
	})
	// Any other call of the name, such as extend(fixtures), declares nothing.
	if !(text || body != nil || wrapped || referred) || c.table && kids[0].kind != "call_expression" {
		return false
	}
	if r.foreign[name] {
		r.miss(group, TestsBindingUnread, r.source[kids[0].start:args[0].end])
		return true
	}
	c.skip, c.only, c.cond = c.skip || above.skip, c.only || above.only, c.cond || above.cond
	c.guarded = above.guarded
	r.only = r.only || c.only
	if !text || !title.literal || c.table || c.odd || inner {
		r.miss(group, TestsTitleComputed, r.source[kids[0].start:args[0].end])
		return true
	}
	if wrapped {
		r.miss(group, TestsCallbackUnread, r.source[kids[0].start:args[0].end])
		return true
	}
	key := group + "\x00" + title.value
	if c.group {
		r.out.groups[key] = r.out.groups[key]
		if body != nil && len(body.kids) > 0 {
			for _, kid := range body.kids[len(body.kids)-1].kids {
				r.walk(kid, key, c, false)
			}
		}
		return true
	}
	line, found := slices.BinarySearch(r.lines, n.start)
	if found {
		line++
	}
	t := scriptTest{group: group, key: key, line: line, skip: c.skip || body == nil && !referred, only: c.only, cond: c.cond, guarded: c.guarded}
	if body != nil {
		t.assertions = r.expects(body)
		if last := body.kids[len(body.kids)-1]; last.kind != "statement_block" || len(last.kids) > 0 {
			var tokens bytes.Buffer
			r.tokens(&tokens, body)
			sum := sha256.Sum256(tokens.Bytes())
			t.body = hex.EncodeToString(sum[:])
		}
	}
	r.out.tests = append(r.out.tests, t)
	return true
}

var scriptGapComment = regexp.MustCompile(`(?s)//[^\n]*|/\*.*?\*/`)

// tokens writes n without layout and comments. A string or other leaf is kept
// as written, and only the text between named nodes can hold a comment.
func (r *scriptTestReader) tokens(out *bytes.Buffer, n *pyNode) {
	if len(n.kids) == 0 || n.kind == "string" || n.kind == "regex" {
		out.Write(r.source[n.start:n.end])
		out.WriteByte(0)
		return
	}
	at := n.start
	gap := func(end int) {
		for _, f := range bytes.Fields(scriptGapComment.ReplaceAll(r.source[at:end], []byte(" "))) {
			out.Write(f)
			out.WriteByte(0)
		}
	}
	for _, kid := range n.kids {
		gap(kid.start)
		r.tokens(out, kid)
		at = kid.end
	}
	gap(n.end)
}

// expects counts the expect chains that end in a call.
func (r *scriptTestReader) expects(n *pyNode) int {
	count := 0
	if n.kind == "call_expression" && r.chained(n) {
		// The calls inside the chain are part of it. Their arguments are not.
		count++
		for n.kind == "call_expression" || n.kind == "member_expression" {
			for _, kid := range parts(n)[1:] {
				count += r.expects(kid)
			}
			n = parts(n)[0]
		}
		return count
	}
	for _, kid := range n.kids {
		count += r.expects(kid)
	}
	return count
}

// chained says whether a call is made on the result of an expect call.
func (r *scriptTestReader) chained(n *pyNode) bool {
	n, members := parts(n)[0], 0
	for {
		switch n.kind {
		case "member_expression":
			members++
			n = parts(n)[0]
		case "non_null_expression", "parenthesized_expression":
			n = n.kids[0]
		case "call_expression":
			head := parts(n)[0]
			if head.kind == "member_expression" {
				// expect.soft(x) and expect.poll(f) start a chain too.
				if object := parts(head)[0]; object.kind == "identifier" && r.text(object) == "expect" {
					property := r.text(parts(head)[1])
					return members > 0 && (property == "soft" || property == "poll")
				}
			}
			if head.kind == "identifier" && r.text(head) == "expect" {
				return members > 0
			}
			n = head
		default:
			return false
		}
	}
}

// AddReviewScriptTests adds to the tests section what the change in did to the
// TypeScript and JavaScript tests written with test and it. unchanged holds the
// new tree's test files that the change does not touch, where a removed test's
// body may be. The positions carry no name, because a test's title is a string
// of the source.
func AddReviewScriptTests(ctx context.Context, doc *ReviewDoc, in ReviewInput, unchanged []TestSource) {
	script := readScriptTestConservation(ctx, reviewPythonSources(in), unchanged)
	out := &doc.Tests
	out.Removed = append(out.Removed, script.Removed...)
	out.Renamed = append(out.Renamed, script.Renamed...)
	out.Skipped = append(out.Skipped, script.Skipped...)
	out.Weakened = append(out.Weakened, script.Weakened...)
	out.Unknown = append(out.Unknown, script.Unknown...)
	sortPythonTests(out)
	out.Unknown = slices.Compact(out.Unknown)
}

// readScriptTestConservation is ReadTestConservation for TypeScript and
// JavaScript tests. Titles pair the two sides and are not returned.
func readScriptTestConservation(ctx context.Context, sources, unchanged []TestSource) TestConservation {
	out := TestConservation{Removed: []TestPosition{}, Renamed: []TestMove{}, Skipped: []TestPosition{},
		Weakened: []TestAssertions{}, Unknown: []ReviewSectionUnknown{}}
	sources = slices.Clone(sources)
	slices.SortStableFunc(sources, func(a, b TestSource) int { return strings.Compare(a.Path, b.Path) })
	unknown := func(name, side, reason string) {
		out.Unknown = append(out.Unknown, ReviewSectionUnknown{Path: name, Side: side, Reason: reason})
	}

	newUnread := false
	read := func(name, side string, src []byte, unread string) *scriptTestFile {
		if unread == "" && src == nil {
			return nil
		}
		named := ScriptTestFile(name)
		if unread == "" {
			file, ok := readScriptTests(ctx, name, src)
			switch {
			// A broken file of a test directory with no test call, such as a
			// fixture, holds no test.
			case !ok && named && (scriptSuffixName.MatchString(name) || scriptTestCall.Match(src)):
				unread = TestsUnparsed
			case !ok:
				return nil
			case !named:
				// A config may collect it, which was not read.
				if len(file.tests) > 0 {
					unknown(name, side, TestsCollectionRules)
				}
				return nil
			default:
				for reason := range file.unread {
					unknown(name, side, reason)
				}
				return &file
			}
		} else if !named {
			return nil
		}
		newUnread = newUnread || side == "new"
		unknown(name, side, unread)
		return nil
	}

	olds, news := make([]*scriptTestFile, len(sources)), make([]*scriptTestFile, len(sources))
	for i, s := range sources {
		if scriptGrammar(path.Ext(s.Path)) == "" {
			switch s.NewUnread {
			case ResidualNestedRepo, ResidualUnreadable, ResidualNameInvalid:
				newUnread = true
			}
			continue
		}
		olds[i] = read(s.Path, "old", s.Old, s.OldUnread)
		news[i] = read(s.Path, "new", s.New, s.NewUnread)
	}

	bodies := map[string]TestPosition{}
	home := func(name string, file *scriptTestFile) {
		for _, t := range file.tests {
			if _, ok := bodies[t.body]; !ok && t.body != "" {
				bodies[t.body] = TestPosition{Path: name, Line: t.line}
			}
		}
	}
	for i, file := range news {
		if file != nil {
			home(sources[i].Path, file)
		}
	}
	homesRead := false
	readHomes := func() {
		if homesRead {
			return
		}
		homesRead = true
		for _, s := range unchanged {
			if ScriptTestFile(s.Path) {
				if file := read(s.Path, "new", s.New, s.NewUnread); file != nil {
					home(s.Path, file)
				}
			}
		}
	}

	for i, old := range olds {
		s := sources[i]
		// An unread new side of this path says nothing about its old tests.
		if old == nil || news[i] == nil && (s.New != nil || s.NewUnread != "") {
			continue
		}
		now := &scriptTestFile{groups: map[string][]string{"": nil}}
		if news[i] != nil {
			now = news[i]
		}
		kept, before := map[string][]scriptTest{}, map[string]int{}
		for _, t := range now.tests {
			kept[t.key] = append(kept[t.key], t)
		}
		for _, t := range old.tests {
			before[t.key]++
		}
		for _, was := range old.tests {
			from := TestPosition{Path: s.Path, Line: was.line}
			if same := kept[was.key]; len(same) > 0 {
				if len(same) > 1 || before[was.key] > 1 {
					unknown(s.Path, "old", TestsTitleRepeated)
					continue
				}
				t := same[0]
				at := TestPosition{Path: s.Path, Line: t.line}
				if t.skip && !was.skip {
					out.Skipped = append(out.Skipped, at)
				} else if t.cond && !was.cond && !was.skip {
					unknown(s.Path, "new", TestsSkipUnread)
				}
				if t.assertions < was.assertions {
					out.Weakened = append(out.Weakened, TestAssertions{at, was.assertions, t.assertions})
				}
				continue
			}
			to, ok := bodies[was.body]
			if !ok && was.body != "" {
				readHomes()
				to, ok = bodies[was.body]
			}
			// The nearest group of the old test that the new side still writes.
			group := was.group
			for _, written := now.groups[group]; !written; _, written = now.groups[group] {
				group = group[:max(strings.LastIndexByte(group, 0), 0)]
			}
			switch {
			case was.guarded:
				unknown(s.Path, "old", TestsDeclaredConditionally)
			case ok:
				out.Renamed = append(out.Renamed, TestMove{Old: from, New: to})
			case gained(old.groups[group], now.groups[group]):
				// It may be one of the titles that were not read.
			case newUnread:
				unknown(s.Path, "old", TestsMoveUnread)
			default:
				out.Removed = append(out.Removed, from)
			}
		}
	}
	sortPythonTests(&out)
	out.Unknown = slices.Compact(out.Unknown)
	return out
}
