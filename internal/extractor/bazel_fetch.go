package extractor

import (
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// What a Bazel workspace downloads. Only positions, rule names, literal
// repository names and closed classes are recorded: no URL and no digest
// leaves this file.

// bazelFetchRules maps each rule to whether it is a module override.
var bazelFetchRules = map[string]bool{
	"http_archive": false, "http_file": false, "http_jar": false, "git_repository": false,
	"new_git_repository": false, "archive_override": true, "git_override": true,
}

var (
	bazelName   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._+~-]{0,127}$`)
	bazelCommit = regexp.MustCompile(`^[0-9a-fA-F]{7,64}$`)
)

// ReadBazelFetches reads the download calls of one Starlark file. An
// unresolved entry says that part of the file was not read.
func ReadBazelFetches(file string, src []byte) ([]DocFact, []DocUnresolved) {
	return readBazelFetches(file, src)
}

type bazelNode struct {
	kind       string
	start, end int
	line       int
	children   []int
}

type bazelTree struct {
	src     []byte
	nodes   []bazelNode
	invalid int // line of the first syntax error, or 0
}

const bazelFetchQuery = `
(_) @node
[(ERROR) (MISSING)] @invalid
`

func parseBazel(src []byte) (bazelTree, error) {
	out := bazelTree{src: src}
	lease, err := tsengine.AcquireParser(context.Background(), "bazel-fetch", "starlark", "tree_sitter_starlark")
	if err != nil {
		return out, err
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("bazel-fetch").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(bazelFetchQuery); err != nil {
			return out, err
		}
		query.CaptureNodeTypes()
		parser.SetCached("bazel-fetch", query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return out, err
	}
	defer tree.Close()
	matches, err := query.Run(tree)
	if err != nil {
		return out, err
	}
	for _, match := range matches {
		for _, c := range match.Captures {
			line := c.Node.Line()
			if c.Name == "invalid" {
				if out.invalid == 0 || line < out.invalid {
					out.invalid = line
				}
				continue
			}
			if c.Type != "comment" {
				out.nodes = append(out.nodes, bazelNode{kind: c.Type, start: int(c.Node.StartByte), end: int(c.Node.EndByte), line: line})
			}
		}
	}
	// Outermost first, so the nearest open node is the parent.
	slices.SortStableFunc(out.nodes, func(a, b bazelNode) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return b.end - a.end
	})
	var open []int
	for i, n := range out.nodes {
		for len(open) > 0 && out.nodes[open[len(open)-1]].end < n.end {
			open = open[:len(open)-1]
		}
		if len(open) > 0 {
			parent := &out.nodes[open[len(open)-1]]
			parent.children = append(parent.children, i)
		}
		open = append(open, i)
	}
	return out, nil
}

func (t bazelTree) text(i int) string { return string(t.src[t.nodes[i].start:t.nodes[i].end]) }

func (t bazelTree) unwrap(i int) int {
	for t.nodes[i].kind == "parenthesized_expression" && len(t.nodes[i].children) == 1 {
		i = t.nodes[i].children[0]
	}
	return i
}

// literal is the content of a plain string. None reads as the empty string.
func (t bazelTree) literal(i int) (string, bool) {
	i = t.unwrap(i)
	switch t.nodes[i].kind {
	case "none":
		return "", true
	case "string":
	default:
		return "", false
	}
	s := strings.TrimLeft(t.text(i), "rRbB")
	for _, quote := range []string{`"""`, "'''", `"`, "'"} {
		if len(s) >= 2*len(quote) && strings.HasPrefix(s, quote) && strings.HasSuffix(s, quote) {
			return s[len(quote) : len(s)-len(quote)], true
		}
	}
	return "", false
}

type bazelCall struct {
	function   int
	positional []int
	keywords   map[string]int
	splat      bool
}

func (t bazelTree) call(i int) (bazelCall, bool) {
	n := t.nodes[i]
	if n.kind != "call" || len(n.children) < 2 {
		return bazelCall{}, false
	}
	call := bazelCall{function: n.children[0], keywords: map[string]int{}}
	args := t.nodes[n.children[len(n.children)-1]]
	if args.kind != "argument_list" {
		return bazelCall{}, false
	}
	for _, a := range args.children {
		switch arg := t.nodes[a]; {
		case arg.kind == "keyword_argument" && len(arg.children) == 2:
			call.keywords[t.text(arg.children[0])] = arg.children[1]
		case arg.kind == "dictionary_splat" || arg.kind == "list_splat":
			call.splat = true
		default:
			call.positional = append(call.positional, a)
		}
	}
	return call, true
}

// bazelAliases are the names this file binds by load, use_repo_rule and def. An
// empty value is a rule's name bound to something else.
func (t bazelTree) bazelAliases() (map[string]string, map[string]bool) {
	aliases := map[string]string{}
	bind := func(local, original string) {
		if _, rule := bazelFetchRules[original]; rule {
			aliases[local] = original
		} else if _, shadows := bazelFetchRules[local]; shadows {
			aliases[local] = ""
		}
	}
	// A top-level def is the file's own function, whatever its name.
	if len(t.nodes) > 0 {
		for _, c := range t.nodes[0].children {
			if def := t.nodes[c]; def.kind == "function_definition" && len(def.children) > 0 {
				bind(t.text(def.children[0]), "")
			}
		}
	}
	// An assignment binds a rule only when it is the file's one assignment to
	// that name and is not nested: any other value depends on what runs.
	assigned := map[string]int{}
	for _, n := range t.nodes {
		if n.kind == "assignment" && len(n.children) == 2 {
			assigned[t.text(n.children[0])]++
		}
	}
	for i, n := range t.nodes {
		if n.kind == "assignment" && len(n.children) == 2 {
			call, ok := t.call(n.children[1])
			if ok && t.text(call.function) == "use_repo_rule" && len(call.positional) == 2 {
				if original, ok := t.literal(call.positional[1]); ok {
					bind(t.text(n.children[0]), original)
				}
			} else if name := t.text(n.children[0]); assigned[name] == 1 && (n.start == 0 || t.src[n.start-1] == '\n') {
				if original := t.rule(n.children[1], aliases); original != "" {
					bind(name, original)
				}
			}
			continue
		}
		call, ok := t.call(i)
		if !ok || t.text(call.function) != "load" || len(call.positional) == 0 {
			continue
		}
		for _, p := range call.positional[1:] {
			if name, ok := t.literal(p); ok {
				bind(name, name)
			}
		}
		for local, value := range call.keywords {
			if original, ok := t.literal(value); ok {
				bind(local, original)
			}
		}
	}
	return aliases, t.bazelMaybeAliases(aliases)
}

// bazelMaybeAliases are the unbound names that some assignment may bind to a
// download rule, so a call through one cannot be read.
func (t bazelTree) bazelMaybeAliases(aliases map[string]string) map[string]bool {
	maybe := map[string]bool{}
	var may func(int) bool
	may = func(i int) bool {
		switch t.nodes[i].kind {
		case "conditional_expression", "parenthesized_expression", "boolean_operator":
			return slices.ContainsFunc(t.nodes[i].children, may)
		}
		return t.rule(i, aliases) != "" || maybe[t.text(i)]
	}
	for grown := true; grown; {
		grown = false
		for _, n := range t.nodes {
			if n.kind != "assignment" || len(n.children) != 2 {
				continue
			}
			name := t.text(n.children[0])
			if _, bound := aliases[name]; !bound && !maybe[name] && may(n.children[1]) {
				maybe[name], grown = true, true
			}
		}
	}
	return maybe
}

// rule is the download rule an expression names, or "".
func (t bazelTree) rule(i int, aliases map[string]string) string {
	name := ""
	switch t.nodes[i].kind {
	case "identifier":
		name = t.text(i)
		if original, bound := aliases[name]; bound {
			return original
		}
	case "attribute":
		kids := t.nodes[i].children
		if len(kids) != 2 || t.text(kids[0]) != "native" {
			return ""
		}
		name = t.text(kids[1])
	}
	if _, ok := bazelFetchRules[name]; ok {
		return name
	}
	return ""
}

// integrity classes the pin a call writes. A written pin wins over a computed
// one, and a computed one over what **kwargs may carry.
func (t bazelTree) integrity(rule string, call bazelCall) string {
	var attrs []string
	switch rule {
	case "git_repository", "new_git_repository", "git_override":
		attrs = []string{"commit"}
	case "archive_override":
		attrs = []string{"integrity"}
	default:
		attrs = []string{"integrity", "sha256"}
	}
	computed, odd := false, false
	for _, attr := range attrs {
		value, ok := call.keywords[attr]
		if !ok {
			continue
		}
		text, literal := t.literal(value)
		switch {
		case !literal:
			computed = true
		case text == "":
		case attr == "commit" && !bazelCommit.MatchString(text):
			odd = true
		default:
			return attr
		}
	}
	switch {
	case computed:
		return "expression"
	case odd || call.splat:
		return "unknown"
	}
	return "none"
}

func readBazelFetches(file string, src []byte) ([]DocFact, []DocUnresolved) {
	gap := func(reason string, line int) DocUnresolved {
		return DocUnresolved{Edge: "bazel.fetch", Reason: reason, Line: line}
	}
	tree, err := parseBazel(src)
	if err != nil {
		var budget *tsengine.BudgetError
		if errors.As(err, &budget) {
			return nil, []DocUnresolved{gap("parse-budget", 1)}
		}
		return nil, []DocUnresolved{gap("parse-error", 1)}
	}
	var unresolved []DocUnresolved
	if tree.invalid != 0 {
		unresolved = append(unresolved, gap("parse-error", tree.invalid))
	}
	base := path.Base(file)
	module := base == "MODULE.bazel" || strings.HasSuffix(base, ".MODULE.bazel")
	aliases, maybe := tree.bazelAliases()
	var facts []DocFact
	found := 0
	for i := range tree.nodes {
		call, ok := tree.call(i)
		if !ok {
			continue
		}
		rule := tree.rule(call.function, aliases)
		through := maybe[tree.text(call.function)]
		if rule == "" {
			// maybe(http_archive, name = ...) calls the rule it is given.
			given, keyword := call.keywords["repo_rule"]
			if !keyword && len(call.positional) > 0 {
				given = call.positional[0]
			}
			_, named := call.keywords["name"]
			if (keyword || len(call.positional) > 0) && (named || call.splat || strings.HasSuffix(tree.text(call.function), "maybe")) {
				rule = tree.rule(given, aliases)
				through = through || rule == "" && maybe[tree.text(given)]
			}
		}
		if rule == "" && through {
			unresolved = append(unresolved, gap("expression", tree.nodes[i].line))
		}
		override := bazelFetchRules[rule]
		if rule == "" || override && !module {
			continue
		}
		line := tree.nodes[i].line
		key := "bazel.fetch." + strconv.Itoa(found) + "."
		found++
		integrity := tree.integrity(rule, call)
		// Recovery may have dropped an argument.
		if tree.invalid != 0 {
			integrity = "unknown"
		}
		facts = append(facts, DocFact{Key: key + "rule", Value: rule, Line: line})
		attr := "name"
		if override {
			attr = "module_name"
		}
		if value, ok := call.keywords[attr]; ok {
			if name, literal := tree.literal(value); literal && bazelName.MatchString(name) {
				facts = append(facts, DocFact{Key: key + "name", Value: name, Line: line})
			}
		}
		facts = append(facts, DocFact{Key: key + "integrity", Value: integrity, Line: line})
	}
	return facts, unresolved
}
