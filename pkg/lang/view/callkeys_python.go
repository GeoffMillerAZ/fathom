package view

import (
	"context"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// readPythonCallSites is the Python adapter and its match. A file with a syntax error keeps the
// sites that were found and is also named as a skip.
func readPythonCallSites(ctx context.Context, rows []callRow, source []byte) ([]CallKeySite, string) {
	_, reason := extractor.ScanPythonLexical(ctx, source)
	if reason != "" && reason != extractor.PythonSyntaxError {
		return nil, reason
	}
	root, err := parsePythonNodes(ctx, source)
	if err != nil {
		return nil, "unreadable"
	}
	file := pyFile{source: source, scopes: map[*pyNode]*pyScope{}, wanted: callerCallees(rows, "python")}
	module := &pyScope{names: map[string][]string{}}
	file.bind(root, module, module)
	file.read(root, module, false)
	return matchCallRows(rows, "python", source, file.uses), reason
}

// pyNode is a named node of the syntax tree. Comments are left out. Python and script adapters share it.
type pyNode struct {
	kind       string
	start, end int
	kids       []*pyNode
}

func parsePythonNodes(ctx context.Context, source []byte) (*pyNode, error) {
	root, _, err := parseCallNodes(ctx, "python", "tree_sitter_python", source)
	return root, err
}

func parseCallNodes(ctx context.Context, grammar, entry string, source []byte) (root *pyNode, broken bool, err error) {
	lease, err := tsengine.AcquireParser(ctx, "callkeys:"+entry, grammar, entry)
	if err != nil {
		return nil, false, err
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("callkeys").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(`(_) @node [(ERROR) (MISSING)] @error`); err != nil {
			return nil, false, err
		}
		query.CaptureNodeTypes()
		parser.SetCached("callkeys", query)
	}
	tree, err := parser.Parse(source)
	if err != nil {
		lease.Discard()
		return nil, false, err
	}
	defer tree.Close()
	matches, err := query.Run(tree)
	if err != nil {
		return nil, false, err
	}
	// Matches come parent first, so containment gives the tree.
	root = &pyNode{end: len(source)}
	stack := []*pyNode{root}
	for _, match := range matches {
		capture := match.Captures[0]
		if capture.Name == "error" {
			broken = true
			continue
		}
		if capture.Type == "comment" {
			continue
		}
		node := &pyNode{kind: capture.Type, start: int(capture.Node.StartByte), end: int(capture.Node.EndByte)}
		for len(stack) > 1 && (node.start < stack[len(stack)-1].start || node.end > stack[len(stack)-1].end) {
			stack = stack[:len(stack)-1]
		}
		top := stack[len(stack)-1]
		top.kids = append(top.kids, node)
		stack = append(stack, node)
	}
	return root, broken, nil
}

// What a name is bound to. Anything else is pyOther.
const (
	pyOS      = "os"
	pyGetenv  = "getenv"
	pyEnviron = "environ"
	pyGet     = "environ.get"
	pyItem    = "environ[]"
	pyOther   = ""
	// The prefixes of a caller's module, and of a member as module, space, name.
	pyModule = "module "
	pyMember = "member "
)

type pyScope struct {
	parent *pyScope
	class  bool
	// comprehension scopes pass a walrus to their parent.
	comprehension bool
	names         map[string][]string
	globals       []string
}

// starRebinds marks each os name bound so far, which a later star import may replace.
func (s *pyScope) starRebinds() {
	for name, values := range s.names {
		if slices.ContainsFunc(values, func(v string) bool { return v != pyOther }) {
			s.names[name] = append(values, pyOther)
		}
	}
}

type pyFile struct {
	source []byte
	scopes map[*pyNode]*pyScope
	uses   []callUse
	// star records a star import of any module.
	star bool
	// wanted holds the callees of a caller's table. It is nil for the built-in env read.
	wanted *calleeSet
}

// moduleValue is what a name bound to the module is.
func (f *pyFile) moduleValue(module string) string {
	switch {
	case f.wanted != nil && f.wanted.modules[module]:
		return pyModule + module
	case f.wanted == nil && module == "os":
		return pyOS
	}
	return pyOther
}

// memberValue is what a name imported from a module is.
func (f *pyFile) memberValue(module, name string) string {
	switch {
	case f.wanted == nil:
		if module == "os" && (name == pyGetenv || name == pyEnviron) {
			return name
		}
	case f.wanted.modules[module+"."+name]:
		return pyModule + module + "." + name
	case f.wanted.members[module+"."+name]:
		return pyMember + module + " " + name
	}
	return pyOther
}

// starValue is what a name may be when a star import may have provided it.
func (f *pyFile) starValue(name string) (string, bool) {
	if f.wanted == nil {
		return name, name == pyGetenv || name == pyEnviron
	}
	modules := []string{}
	for callee := range f.wanted.members {
		if at := strings.LastIndexByte(callee, '.'); callee[at+1:] == name {
			modules = append(modules, callee[:at])
		}
	}
	if len(modules) == 0 {
		return "", false
	}
	return pyMember + slices.Min(modules) + " " + name, true
}

func (f *pyFile) text(n *pyNode) string { return string(f.source[n.start:n.end]) }

func (f *pyFile) add(scope *pyScope, name, value string) {
	if slices.Contains(scope.globals, name) {
		for scope.parent != nil {
			scope = scope.parent
		}
	}
	scope.names[name] = append(scope.names[name], value)
}

// target binds every name a store target writes. An attribute or subscript writes no name.
func (f *pyFile) target(n *pyNode, scope *pyScope) {
	switch n.kind {
	case "identifier":
		f.add(scope, f.text(n), pyOther)
	case "attribute", "subscript", "call":
	default:
		for _, kid := range n.kids {
			f.target(kid, scope)
		}
	}
}

// bind records the bindings of every scope.
func (f *pyFile) bind(n *pyNode, scope, module *pyScope) {
	inner := func(class, comprehension bool) *pyScope {
		s := &pyScope{parent: scope, class: class, comprehension: comprehension, names: map[string][]string{}}
		f.scopes[n] = s
		return s
	}
	switch n.kind {
	case "import_statement":
		for _, kid := range n.kids {
			switch {
			case kid.kind == "dotted_name" && len(kid.kids) > 0:
				name := f.text(kid.kids[0])
				f.add(scope, name, f.moduleValue(name))
			case kid.kind == "aliased_import" && len(kid.kids) == 2:
				f.add(scope, f.text(kid.kids[1]), f.moduleValue(f.text(kid.kids[0])))
			}
		}
		return
	case "import_from_statement":
		if len(n.kids) == 0 {
			return
		}
		from := f.text(n.kids[0])
		for _, kid := range n.kids[1:] {
			if kid.kind == "wildcard_import" {
				f.star = true
				if f.moduleValue(from) == pyOther {
					scope.starRebinds()
				}
				continue
			}
			name, alias := f.text(kid), f.text(kid)
			if kid.kind == "aliased_import" && len(kid.kids) == 2 {
				name, alias = f.text(kid.kids[0]), f.text(kid.kids[1])
			}
			f.add(scope, alias, f.memberValue(from, name))
		}
		return
	case "global_statement":
		for _, kid := range n.kids {
			scope.globals = append(scope.globals, f.text(kid))
		}
	case "function_definition", "class_definition":
		if len(n.kids) < 2 {
			break
		}
		f.add(scope, f.text(n.kids[0]), pyOther)
		body := inner(n.kind == "class_definition", false)
		for _, kid := range n.kids[1:] {
			if kid.kind == "parameters" {
				f.parameters(kid, body)
				f.bind(kid, scope, module)
			} else {
				f.bind(kid, body, module)
			}
		}
		return
	case "lambda":
		body := inner(false, false)
		for _, kid := range n.kids {
			if kid.kind == "lambda_parameters" {
				f.parameters(kid, body)
			}
			f.bind(kid, body, module)
		}
		return
	case "list_comprehension", "set_comprehension", "dictionary_comprehension", "generator_expression":
		scope = inner(false, true)
	case "assignment", "augmented_assignment", "for_statement", "for_in_clause":
		if len(n.kids) > 0 {
			f.target(n.kids[0], scope)
		}
	case "as_pattern_target", "splat_pattern":
		f.target(n, scope)
	case "case_pattern", "keyword_pattern", "union_pattern":
		// A name without a dot captures. A dotted one is a value pattern.
		for _, kid := range n.kids {
			if kid.kind == "dotted_name" && len(kid.kids) == 1 {
				f.target(kid, scope)
			}
		}
	case "as_pattern":
		// Only a match pattern names its capture with a bare identifier.
		if len(n.kids) > 0 && n.kids[len(n.kids)-1].kind == "identifier" {
			f.target(n.kids[len(n.kids)-1], scope)
		}
	case "named_expression":
		if len(n.kids) > 0 {
			to := scope
			for to.comprehension {
				to = to.parent
			}
			f.target(n.kids[0], to)
		}
	}
	for _, kid := range n.kids {
		f.bind(kid, scope, module)
	}
}

func (f *pyFile) parameters(n *pyNode, scope *pyScope) {
	for _, parameter := range n.kids {
		// The name is the first identifier. A type or a default follows it.
		name := parameter
		for name.kind != "identifier" && len(name.kids) > 0 {
			name = name.kids[0]
		}
		if name.kind == "identifier" {
			f.add(scope, f.text(name), pyOther)
		}
	}
}

// lookup gives what a name means in a scope. ok is false for a name that is some other thing.
// bound is false when the name may be an os name that the file does not prove.
func (f *pyFile) lookup(scope *pyScope, name string) (value string, bound, ok bool) {
	for s := scope; s != nil; s = s.parent {
		values := s.names[name]
		if len(values) == 0 || s.class && s != scope {
			continue
		}
		at := slices.IndexFunc(values, func(v string) bool { return v != pyOther })
		if at < 0 {
			return "", false, false
		}
		rebound := slices.ContainsFunc(values, func(v string) bool { return v != values[at] })
		return values[at], !rebound, true
	}
	if value := f.moduleValue(name); value != pyOther {
		return value, false, true
	}
	if value, ok := f.starValue(name); ok && f.star {
		return value, false, true
	}
	return "", false, false
}

// module gives the caller's module an expression names.
func (f *pyFile) module(n *pyNode, scope *pyScope) (module string, bound, ok bool) {
	switch {
	case n.kind == "parenthesized_expression" && len(n.kids) == 1:
		return f.module(n.kids[0], scope)
	case n.kind == "identifier":
		value, bound, ok := f.lookup(scope, f.text(n))
		module, isModule := strings.CutPrefix(value, pyModule)
		return module, bound, ok && isModule
	case n.kind == "attribute" && len(n.kids) == 2:
		if outer, bound, ok := f.module(n.kids[0], scope); ok {
			inner := outer + "." + f.text(n.kids[1])
			return inner, bound, f.wanted.modules[inner]
		}
	}
	return "", false, false
}

// callerMember gives the member of a caller's table that an expression names.
func (f *pyFile) callerMember(n *pyNode, scope *pyScope) (member string, bound, ok bool) {
	switch {
	case n.kind == "parenthesized_expression" && len(n.kids) == 1:
		return f.callerMember(n.kids[0], scope)
	case n.kind == "identifier":
		value, bound, ok := f.lookup(scope, f.text(n))
		return value, bound, ok && strings.HasPrefix(value, pyMember)
	case n.kind == "attribute" && len(n.kids) == 2:
		module, bound, ok := f.module(n.kids[0], scope)
		name := f.text(n.kids[1])
		return pyMember + module + " " + name, bound, ok && f.wanted.members[module+"."+name]
	}
	return "", false, false
}

// resolve gives the member an expression names: an os member, or one of a caller's table.
func (f *pyFile) resolve(n *pyNode, scope *pyScope) (member string, bound, ok bool) {
	if f.wanted != nil {
		return f.callerMember(n, scope)
	}
	switch n.kind {
	case "parenthesized_expression":
		if len(n.kids) == 1 {
			return f.resolve(n.kids[0], scope)
		}
	case "identifier":
		value, bound, ok := f.lookup(scope, f.text(n))
		return value, bound, ok && value != pyOS
	case "attribute":
		if len(n.kids) != 2 {
			break
		}
		object, name := n.kids[0], f.text(n.kids[1])
		if object.kind == "identifier" {
			if value, bound, ok := f.lookup(scope, f.text(object)); ok && value == pyOS {
				return name, bound, name == pyGetenv || name == pyEnviron
			}
		}
		if member, bound, ok := f.resolve(object, scope); ok && member == pyEnviron && name == "get" {
			return pyGet, bound, true
		}
	}
	return "", false, false
}

func (f *pyFile) use(n *pyNode, member string, bound, called bool, args []callArg) {
	module := pyOS
	if f.wanted != nil {
		module, member, _ = strings.Cut(strings.TrimPrefix(member, pyMember), " ")
	}
	use := callUse{module: module, member: member, start: n.start, end: n.end, called: called, args: args}
	if !bound {
		use.module, use.receiver = "", module
	}
	f.uses = append(f.uses, use)
}

// isOS reports an expression that names the os module itself.
func (f *pyFile) isOS(n *pyNode, scope *pyScope) (bound, ok bool) {
	for n.kind == "parenthesized_expression" && len(n.kids) == 1 {
		n = n.kids[0]
	}
	if n.kind != "identifier" {
		return false, false
	}
	value, bound, ok := f.lookup(scope, f.text(n))
	return bound, ok && value == pyOS
}

// read records the uses. store marks a target of an assignment or a deletion.
func (f *pyFile) read(n *pyNode, scope *pyScope, store bool) {
	if inner := f.scopes[n]; inner != nil && n.kind != "function_definition" && n.kind != "class_definition" {
		scope = inner
	}
	switch n.kind {
	case "import_statement", "import_from_statement", "future_import_statement", "global_statement", "nonlocal_statement":
		return
	case "function_definition", "class_definition":
		for _, kid := range n.kids[min(1, len(n.kids)):] {
			to := scope
			if inner := f.scopes[n]; inner != nil && kid.kind == "block" {
				to = inner
			}
			f.read(kid, to, false)
		}
		return
	case "parameters", "lambda_parameters":
		// A parameter name is no use. Its type and its default run in the enclosing scope.
		if n.kind == "lambda_parameters" {
			scope = scope.parent
		}
		for _, kid := range n.kids {
			switch kid.kind {
			case "default_parameter", "typed_default_parameter":
				f.read(kid, scope, false)
			case "typed_parameter":
				for _, part := range kid.kids[min(1, len(kid.kids)):] {
					f.read(part, scope, false)
				}
			}
		}
		return
	case "keyword_argument", "default_parameter", "typed_default_parameter":
		for _, kid := range n.kids[min(1, len(n.kids)):] {
			f.read(kid, scope, false)
		}
		return
	case "assignment", "for_statement", "for_in_clause":
		for i, kid := range n.kids {
			f.read(kid, scope, i == 0)
		}
		return
	case "splat_pattern":
		return
	case "keyword_pattern":
		for _, kid := range n.kids[min(1, len(n.kids)):] {
			f.read(kid, scope, false)
		}
		return
	case "as_pattern":
		if len(n.kids) > 0 && n.kids[len(n.kids)-1].kind == "identifier" {
			f.read(n.kids[0], scope, false)
			return
		}
		store = false
	case "dotted_name":
		if f.wanted != nil {
			return
		}
		// Outside an import it is in a match pattern, where only os.environ is a use of the environment.
		if len(n.kids) == 2 && f.text(n.kids[1]) == pyEnviron {
			if value, bound, ok := f.lookup(scope, f.text(n.kids[0])); ok && value == pyOS {
				f.use(n, pyEnviron, bound, false, nil)
			}
		}
		return
	case "named_expression":
		for i, kid := range n.kids {
			f.read(kid, scope, i == 0)
		}
		return
	case "delete_statement", "as_pattern_target":
		store = true
	case "pattern_list", "tuple_pattern", "list_pattern", "tuple", "list", "list_splat_pattern",
		"list_splat", "parenthesized_expression", "expression_list":
	case "call":
		if len(n.kids) == 2 {
			if member, bound, ok := f.resolve(n.kids[0], scope); ok && (f.wanted != nil || member == pyGetenv || member == pyGet) {
				arguments := f.arguments
				if f.wanted != nil {
					arguments = f.allArguments
				}
				f.use(n, member, bound, true, arguments(n.kids[1]))
				f.read(n.kids[1], scope, false)
				return
			}
		}
		store = false
	case "subscript":
		if len(n.kids) > 1 {
			if member, bound, ok := f.resolve(n.kids[0], scope); ok && member == pyEnviron {
				if !store {
					var key callArg
					// A comma makes the key a tuple.
					if len(n.kids) == 2 && !strings.Contains(string(f.source[n.kids[1].end:n.end]), ",") {
						key = f.argument(n.kids[1])
					}
					f.use(n, pyItem, bound, true, []callArg{key})
				}
				for _, kid := range n.kids[1:] {
					f.read(kid, scope, false)
				}
				return
			}
		}
		store = false
	case "identifier", "attribute":
		if member, bound, ok := f.resolve(n, scope); ok {
			if !store {
				f.use(n, member, bound, false, nil)
			}
			return
		}
		if n.kind == "attribute" && len(n.kids) == 2 {
			// A named member of os is not the environment.
			if _, ok := f.isOS(n.kids[0], scope); !ok {
				f.read(n.kids[0], scope, false)
			}
			return
		}
		// os passed on as a value may have its environ read where this reader does not follow.
		if _, ok := f.isOS(n, scope); ok && !store {
			f.use(n, pyEnviron, false, false, nil)
		}
		return
	default:
		store = false
	}
	for _, kid := range n.kids {
		f.read(kid, scope, store)
	}
}

// arguments gives the key argument of a call: the first positional one, else key=.
func (f *pyFile) arguments(list *pyNode) []callArg {
	if list.kind != "argument_list" {
		return []callArg{{}}
	}
	for _, arg := range list.kids {
		if arg.kind != "keyword_argument" {
			return []callArg{f.argument(arg)}
		}
	}
	for _, arg := range list.kids {
		if len(arg.kids) == 2 && f.text(arg.kids[0]) == "key" {
			return []callArg{f.argument(arg.kids[1])}
		}
	}
	return nil
}

// allArguments gives every argument of a call, keywords with their names.
func (f *pyFile) allArguments(list *pyNode) []callArg {
	if list.kind != "argument_list" {
		return []callArg{{spread: true}}
	}
	var out []callArg
	for _, arg := range list.kids {
		switch {
		case arg.kind == "list_splat" || arg.kind == "dictionary_splat":
			out = append(out, callArg{spread: true})
		case arg.kind == "keyword_argument" && len(arg.kids) == 2:
			value := f.argument(arg.kids[1])
			value.name = f.text(arg.kids[0])
			out = append(out, value)
		default:
			out = append(out, f.argument(arg))
		}
	}
	return out
}

// argument reads a plain string literal, or adjacent ones. A byte string or an f-string is computed.
// An escape stays as written, so a key that has one is withheld.
func (f *pyFile) argument(n *pyNode) callArg {
	switch n.kind {
	case "parenthesized_expression":
		if len(n.kids) == 1 {
			return f.argument(n.kids[0])
		}
	case "concatenated_string":
		out := callArg{literal: true}
		for _, kid := range n.kids {
			part := f.argument(kid)
			out.literal = out.literal && part.literal
			out.value += part.value
		}
		return out
	case "string":
		text := f.text(n)
		quote := strings.IndexAny(text, `"'`)
		if quote >= 0 && strings.ContainsAny(text[:quote], "bB") {
			return callArg{constant: true}
		}
		if quote < 0 || strings.ContainsAny(text[:quote], "fF") {
			break
		}
		body, mark := text[quote:], text[quote:quote+1]
		if strings.HasPrefix(body, mark+mark+mark) {
			mark += mark + mark
		}
		if len(body) < 2*len(mark) {
			break
		}
		return callArg{literal: true, value: body[len(mark) : len(body)-len(mark)]}
	case "integer":
		return callArg{number: f.text(n)}
	case "float", "none", "true", "false":
		return callArg{constant: true}
	}
	return callArg{}
}
