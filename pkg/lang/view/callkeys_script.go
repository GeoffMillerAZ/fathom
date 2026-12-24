package view

import (
	"bytes"
	"context"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// scriptGrammar names the grammar entry of a TypeScript or JavaScript extension.
func scriptGrammar(ext string) string {
	switch ext {
	case ".ts", ".mts", ".cts":
		return "typescript"
	case ".tsx":
		return "tsx"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	}
	return ""
}

// readScriptCallSites is the TypeScript and JavaScript adapter and its match. A file with a syntax
// error keeps the sites that were found and is also named as a skip.
func readScriptCallSites(ctx context.Context, rows []callRow, name string, source []byte) ([]CallKeySite, string) {
	if !utf8.Valid(source) || bytes.IndexByte(source, 0) >= 0 {
		return nil, "unreadable"
	}
	entry := scriptGrammar(path.Ext(name))
	grammar := entry
	if entry == "tsx" {
		grammar = "typescript"
	}
	root, broken, err := parseCallNodes(ctx, grammar, "tree_sitter_"+entry, source)
	if err != nil {
		return nil, "unreadable"
	}
	file := jsFile{source: source, scopes: map[*pyNode]*jsScope{}, declared: map[*pyNode]bool{}, wanted: callerCallees(rows, "script")}
	top := &jsScope{function: true, names: map[string][]string{}}
	file.bind(root, top)
	if file.wanted != nil {
		file.calls(root, top)
	} else {
		file.read(root, top)
	}
	reason := ""
	if broken {
		reason = "syntax-error"
	}
	return matchCallRows(rows, "script", source, file.uses), reason
}

// What a declared name is bound to. jsPulled is env destructured from the name process.
const (
	jsProcess = "process"
	jsEnv     = "env"
	jsPulled  = "process.env"
	jsOther   = ""
)

type jsScope struct {
	parent   *jsScope
	function bool
	names    map[string][]string
}

type jsFile struct {
	source []byte
	scopes map[*pyNode]*jsScope
	// declared marks the identifiers that declare a name, so they are not read as uses.
	declared map[*pyNode]bool
	uses     []callUse
	// wanted holds the callees of a caller's table. It is nil for the built-in env read.
	wanted *calleeSet
}

func (f *jsFile) text(n *pyNode) string { return string(f.source[n.start:n.end]) }

// parts are the named children without the optional chain mark.
func parts(n *pyNode) []*pyNode {
	return slices.DeleteFunc(slices.Clone(n.kids), func(k *pyNode) bool { return k.kind == "optional_chain" })
}

// bare removes the wrappers that do not change which value an expression names.
func bare(n *pyNode) *pyNode {
	for len(n.kids) > 0 {
		switch n.kind {
		case "parenthesized_expression", "non_null_expression", "as_expression", "satisfies_expression":
			n = n.kids[0]
		case "type_assertion":
			n = n.kids[len(n.kids)-1]
		default:
			return n
		}
	}
	return n
}

// literal gives the value of a string, a number or a template without substitutions.
func (f *jsFile) literal(n *pyNode) callArg {
	switch n = bare(n); n.kind {
	case "string", "template_string":
		if slices.ContainsFunc(n.kids, func(k *pyNode) bool { return k.kind == "template_substitution" }) {
			return callArg{}
		}
		return callArg{literal: true, value: string(f.source[n.start+1 : n.end-1])}
	case "number":
		return callArg{literal: true, value: f.text(n)}
	}
	return callArg{}
}

// key gives the value of a property name in a pattern or an access.
func (f *jsFile) key(n *pyNode) callArg {
	switch n.kind {
	case "property_identifier", "shorthand_property_identifier_pattern":
		return callArg{literal: true, value: f.text(n)}
	case "computed_property_name":
		if len(n.kids) == 1 {
			return f.literal(n.kids[0])
		}
		return callArg{}
	}
	return f.literal(n)
}

func (f *jsFile) processModule(n *pyNode) bool {
	arg := f.literal(n)
	return arg.value == "process" || arg.value == "node:process"
}

// loadsProcess reports require or import() of the process module.
func (f *jsFile) loadsProcess(n *pyNode) bool {
	n = bare(n)
	if n.kind == "await_expression" && len(n.kids) == 1 {
		n = bare(n.kids[0])
	}
	if n.kind != "call_expression" || len(n.kids) < 2 {
		return false
	}
	callee, args := n.kids[0], n.kids[len(n.kids)-1]
	if callee.kind != "import" && (callee.kind != "identifier" || f.text(callee) != "require") {
		return false
	}
	return len(args.kids) == 1 && f.processModule(args.kids[0])
}

func (f *jsFile) declare(n *pyNode, scope *jsScope, value string) {
	f.declared[n] = true
	scope.names[f.text(n)] = append(scope.names[f.text(n)], value)
}

// pattern declares every name a binding pattern introduces.
func (f *jsFile) pattern(n *pyNode, scope *jsScope) {
	switch n.kind {
	case "identifier", "shorthand_property_identifier_pattern":
		f.declare(n, scope, jsOther)
	case "object_pattern", "array_pattern", "rest_pattern":
		for _, kid := range n.kids {
			f.pattern(kid, scope)
		}
	case "assignment_pattern", "object_assignment_pattern":
		if len(n.kids) > 0 {
			f.pattern(n.kids[0], scope)
		}
	case "pair_pattern":
		if len(n.kids) == 2 {
			f.pattern(n.kids[1], scope)
		}
	case "required_parameter", "optional_parameter":
		for _, kid := range n.kids {
			switch kid.kind {
			case "identifier", "object_pattern", "array_pattern", "rest_pattern":
				f.pattern(kid, scope)
				return
			}
		}
	}
}

// envBinding declares the names that a destructuring of process or of its module gives to env.
func (f *jsFile) envBinding(pattern *pyNode, scope *jsScope, value string) {
	for _, kid := range pattern.kids {
		name := kid
		switch {
		case kid.kind == "shorthand_property_identifier_pattern" && f.text(kid) == "env":
		case kid.kind == "pair_pattern" && len(kid.kids) == 2 && f.key(kid.kids[0]).value == "env" && kid.kids[1].kind == "identifier":
			name = kid.kids[1]
		default:
			f.pattern(kid, scope)
			continue
		}
		f.declare(name, scope, value)
	}
}

var declaringLoop = regexp.MustCompile(`^for\s*(await\s*)?\(\s*(var|let|const)\b`)

// typeOnly reports a node that exists for the checker alone. Its parameter names bind nothing and
// are not uses.
func typeOnly(kind string) bool {
	switch kind {
	case "ambient_declaration", "type_annotation", "type_query", "type_arguments", "interface_declaration",
		"type_alias_declaration", "function_type", "constructor_type", "function_signature", "method_signature",
		"abstract_method_signature", "call_signature", "construct_signature":
		return true
	}
	return false
}

// bind records the declarations of every scope. A declaration holds for its whole scope.
func (f *jsFile) bind(n *pyNode, scope *jsScope) {
	enter := func(function bool) *jsScope {
		s := &jsScope{parent: scope, function: function, names: map[string][]string{}}
		f.scopes[n] = s
		return s
	}
	named := func(to *jsScope) {
		for _, kid := range n.kids {
			if kid.kind == "identifier" || kid.kind == "type_identifier" {
				f.declare(kid, to, jsOther)
				return
			}
		}
	}
	if typeOnly(n.kind) {
		return
	}
	switch n.kind {
	case "import_statement":
		f.imports(n, scope)
		return
	case "function_declaration", "generator_function_declaration", "class_declaration", "enum_declaration":
		named(scope)
		scope = enter(n.kind != "class_declaration" && n.kind != "enum_declaration")
	case "function_expression", "function", "generator_function", "class", "internal_module":
		scope = enter(true)
		named(scope)
	case "arrow_function":
		scope = enter(true)
		if len(n.kids) > 1 && n.kids[0].kind == "identifier" {
			f.declare(n.kids[0], scope, jsOther)
		}
	case "method_definition", "class_static_block":
		scope = enter(true)
	case "statement_block", "for_statement", "switch_body":
		scope = enter(false)
	case "catch_clause":
		scope = enter(false)
		if len(n.kids) > 1 {
			f.pattern(n.kids[0], scope)
		}
	case "for_in_statement":
		scope = enter(false)
		if len(n.kids) > 0 && declaringLoop.Match(f.source[n.start:n.end]) {
			f.pattern(n.kids[0], scope)
		}
	case "formal_parameters":
		for _, kid := range n.kids {
			f.pattern(kid, scope)
		}
	case "variable_declaration", "lexical_declaration":
		to := scope
		for n.kind == "variable_declaration" && !to.function {
			to = to.parent
		}
		for _, kid := range n.kids {
			if kid.kind == "variable_declarator" && len(kid.kids) > 0 {
				f.declarator(kid, to)
			}
		}
	}
	for _, kid := range n.kids {
		f.bind(kid, scope)
	}
}

func (f *jsFile) declarator(n *pyNode, scope *jsScope) {
	name, value := n.kids[0], n.kids[len(n.kids)-1]
	loads := len(n.kids) > 1 && f.loadsProcess(value)
	source := bare(value)
	if f.wanted != nil {
		f.requires(name, value, len(n.kids) > 1, scope)
		return
	}
	switch {
	case name.kind == "identifier" && loads:
		f.declare(name, scope, jsProcess)
	case name.kind == "object_pattern" && loads:
		f.envBinding(name, scope, jsEnv)
	case name.kind == "object_pattern" && len(n.kids) > 1 && source.kind == "identifier" && f.text(source) == jsProcess:
		f.envBinding(name, scope, jsPulled)
	default:
		f.pattern(name, scope)
	}
}

func (f *jsFile) imports(n *pyNode, scope *jsScope) {
	if f.wanted != nil {
		f.callerImports(n, scope)
		return
	}
	from := slices.ContainsFunc(n.kids, func(k *pyNode) bool { return k.kind == "string" && f.processModule(k) })
	bound := func(value string, ok bool) string {
		if from && ok {
			return value
		}
		return jsOther
	}
	for _, clause := range n.kids {
		switch clause.kind {
		case "import_require_clause":
			if len(clause.kids) == 2 {
				load := f.processModule(clause.kids[1])
				value := jsOther
				if load {
					value = jsProcess
				}
				f.declare(clause.kids[0], scope, value)
			}
		case "import_clause":
			for _, kid := range clause.kids {
				switch kid.kind {
				case "identifier":
					f.declare(kid, scope, bound(jsProcess, true))
				case "namespace_import":
					for _, name := range kid.kids {
						f.declare(name, scope, bound(jsProcess, true))
					}
				case "named_imports":
					for _, spec := range kid.kids {
						if len(spec.kids) == 0 {
							continue
						}
						imported := strings.Trim(f.text(spec.kids[0]), `"'`)
						value := bound(jsEnv, imported == "env")
						if imported == "default" {
							value = bound(jsProcess, true)
						}
						f.declare(spec.kids[len(spec.kids)-1], scope, value)
					}
				}
			}
		}
	}
}

// lookup gives what a name means in a scope. ok is false for a name that is some other thing.
// bound is false when the name may be the process or its env and the file does not prove it.
func (f *jsFile) lookup(scope *jsScope, name string) (value string, bound, ok bool) {
	for s := scope; s != nil; s = s.parent {
		values := s.names[name]
		if len(values) == 0 {
			continue
		}
		at := slices.IndexFunc(values, func(v string) bool { return v != jsOther })
		if at < 0 {
			return jsProcess, false, name == jsProcess
		}
		bound = !slices.ContainsFunc(values, func(v string) bool { return v != values[at] })
		if values[at] == jsPulled {
			_, proven, _ := f.lookup(s, jsProcess)
			return jsEnv, bound && proven, true
		}
		return values[at], bound, true
	}
	return jsProcess, true, name == jsProcess
}

// member splits a property or element access into its object and the key it names.
func (f *jsFile) member(n *pyNode) (object *pyNode, key callArg, ok bool) {
	kids := parts(n)
	if len(kids) != 2 || n.kind != "member_expression" && n.kind != "subscript_expression" {
		return nil, callArg{}, false
	}
	if n.kind == "member_expression" {
		return kids[0], f.key(kids[1]), true
	}
	return kids[0], f.literal(kids[1]), true
}

// process reports an expression that names the process. globalThis.process is never proven.
func (f *jsFile) process(n *pyNode, scope *jsScope) (bound, ok bool) {
	n = bare(n)
	if n.kind == "identifier" {
		value, bound, ok := f.lookup(scope, f.text(n))
		return bound, ok && value == jsProcess
	}
	if object, key, ok := f.member(n); ok && key.value == jsProcess {
		object = bare(object)
		if object.kind == "identifier" && (f.text(object) == "globalThis" || f.text(object) == "global") {
			return false, true
		}
	}
	return false, false
}

// escapes reports an expression whose value is the process. A name that only local declarations
// bind is some other thing.
func (f *jsFile) escapes(n *pyNode, scope *jsScope) bool {
	n = bare(n)
	if n.kind != "identifier" && n.kind != "shorthand_property_identifier" {
		_, ok := f.process(n, scope)
		return ok
	}
	if f.declared[n] {
		return false
	}
	name := f.text(n)
	for s := scope; s != nil; s = s.parent {
		if values := s.names[name]; len(values) > 0 {
			return slices.Contains(values, jsProcess)
		}
	}
	return name == jsProcess
}

// tested gives the operands of a node whose value is only examined, never passed on.
func (f *jsFile) tested(n *pyNode) []*pyNode {
	if len(n.kids) == 0 {
		return nil
	}
	switch n.kind {
	case "unary_expression":
		// delete writes its operand, which target reads.
		if strings.HasPrefix(f.text(n), "delete") {
			break
		}
		return n.kids[:1]
	case "if_statement", "while_statement", "ternary_expression":
		return n.kids[:1]
	case "do_statement":
		return n.kids[len(n.kids)-1:]
	case "binary_expression":
		if len(n.kids) != 2 {
			break
		}
		switch strings.TrimSpace(string(f.source[n.kids[0].end:n.kids[1].start])) {
		case "==", "===", "!=", "!==", "instanceof", "in":
			return n.kids
		case "&&":
			return n.kids[:1]
		}
	}
	return nil
}

// examine reads an operand that is only tested. Both sides of a tested && or || are tested too.
func (f *jsFile) examine(n *pyNode, scope *jsScope) {
	if f.escapes(n, scope) {
		return
	}
	if b := bare(n); b.kind == "binary_expression" && len(b.kids) == 2 {
		switch strings.TrimSpace(string(f.source[b.kids[0].end:b.kids[1].start])) {
		case "&&", "||":
			f.examine(b.kids[0], scope)
			f.examine(b.kids[1], scope)
			return
		}
	}
	f.read(n, scope)
}

// env reports an expression that names the whole environment.
func (f *jsFile) env(n *pyNode, scope *jsScope) (bound, ok bool) {
	n = bare(n)
	if (n.kind == "identifier" || n.kind == "shorthand_property_identifier") && !f.declared[n] {
		value, bound, ok := f.lookup(scope, f.text(n))
		return bound, ok && value == jsEnv
	}
	if object, key, ok := f.member(n); ok && key.value == jsEnv {
		return f.process(object, scope)
	}
	return false, false
}

func (f *jsFile) use(n *pyNode, member string, bound bool, args ...callArg) {
	use := callUse{module: jsProcess, member: member, start: n.start, end: n.end, called: true, args: args}
	if !bound {
		use.module, use.receiver = "", jsProcess
	}
	f.uses = append(f.uses, use)
}

// target reads what an assignment or deletion target evaluates. The target itself is not a read.
func (f *jsFile) target(n *pyNode, scope *jsScope) {
	n = bare(n)
	if _, ok := f.env(n, scope); ok {
		return
	}
	switch n.kind {
	case "member_expression", "subscript_expression":
		for i, kid := range parts(n) {
			// An item of env or a member of process is stored through, not read.
			if _, ok := f.env(kid, scope); !ok && (i > 0 || !f.escapes(kid, scope)) {
				f.read(kid, scope)
			}
		}
	case "object_pattern", "array_pattern", "object", "array", "rest_pattern", "spread_element":
		for _, kid := range n.kids {
			f.target(kid, scope)
		}
	case "pair_pattern", "pair":
		if len(n.kids) == 2 {
			f.read(n.kids[0], scope)
			f.target(n.kids[1], scope)
		}
	case "assignment_pattern", "object_assignment_pattern", "assignment_expression":
		if len(n.kids) == 2 {
			f.target(n.kids[0], scope)
			f.read(n.kids[1], scope)
		}
	}
}

// destructure records one site for each property a pattern takes from env.
func (f *jsFile) destructure(pattern *pyNode, bound bool, scope *jsScope) {
	for _, kid := range pattern.kids {
		switch kid.kind {
		case "shorthand_property_identifier_pattern":
			f.use(kid, "env[]", bound, f.key(kid))
		case "object_assignment_pattern":
			if len(kid.kids) == 2 {
				f.use(kid, "env[]", bound, f.key(kid.kids[0]))
				f.read(kid.kids[1], scope)
			}
		case "pair_pattern":
			if len(kid.kids) == 2 {
				f.use(kid, "env[]", bound, f.key(kid.kids[0]))
				f.read(kid.kids[0], scope)
				f.target(kid.kids[1], scope)
			}
		case "rest_pattern":
			f.use(kid, "env", bound)
		}
	}
}

// pull handles a pattern that takes its values from source. It reports false when source is
// neither env nor the process with a nested env pattern.
func (f *jsFile) pull(pattern, source *pyNode, scope *jsScope) bool {
	if pattern.kind != "object_pattern" {
		return false
	}
	if bound, ok := f.env(source, scope); ok {
		f.destructure(pattern, bound, scope)
		return true
	}
	bound, ok := f.process(source, scope)
	if !ok {
		return false
	}
	for _, kid := range pattern.kids {
		if kid.kind == "pair_pattern" && len(kid.kids) == 2 && f.key(kid.kids[0]).value == jsEnv && kid.kids[1].kind == "object_pattern" {
			f.destructure(kid.kids[1], bound, scope)
		} else {
			if f.escapes(source, scope) && f.losesEnv(kid, scope) {
				f.use(kid, "env", false)
			}
			f.read(kid, scope)
		}
	}
	return true
}

// losesEnv reports an entry of a pattern over process that may take env into a name the reader
// does not follow.
func (f *jsFile) losesEnv(kid *pyNode, scope *jsScope) bool {
	name := kid
	switch kid.kind {
	case "rest_pattern":
		return true
	case "pair_pattern":
		if len(kid.kids) != 2 {
			return false
		}
		if key := f.key(kid.kids[0]); key.literal && key.value != jsEnv {
			return false
		}
		name = kid.kids[1]
	case "object_assignment_pattern":
		if len(kid.kids) != 2 {
			return false
		}
		name = kid.kids[0]
		if f.text(name) != jsEnv {
			return false
		}
	case "shorthand_property_identifier_pattern":
		if f.text(name) != jsEnv {
			return false
		}
	default:
		return false
	}
	value, _, ok := f.lookup(scope, f.text(name))
	return !ok || value != jsEnv
}

// read records the uses of the environment under a node.
func (f *jsFile) read(n *pyNode, scope *jsScope) {
	if inner := f.scopes[n]; inner != nil {
		scope = inner
	}
	if bound, ok := f.env(n, scope); ok {
		f.use(bare(n), "env", bound)
		return
	}
	if typeOnly(n.kind) {
		return
	}
	if f.escapes(n, scope) {
		f.use(bare(n), "env", false)
		return
	}
	if tested := f.tested(n); tested != nil {
		for _, kid := range n.kids {
			if slices.Contains(tested, kid) {
				f.examine(kid, scope)
			} else {
				f.read(kid, scope)
			}
		}
		return
	}
	switch n.kind {
	case "import_statement", "export_specifier":
		return
	case "member_expression", "subscript_expression":
		if object, key, ok := f.member(n); ok {
			if bound, ok := f.env(object, scope); ok {
				f.use(n, "env[]", bound, key)
				if n.kind == "subscript_expression" {
					f.read(parts(n)[1], scope)
				}
				return
			}
			if f.escapes(object, scope) {
				// A computed member of process may be env. A named one is not.
				if !key.literal {
					f.use(n, "env", false)
				}
				if n.kind == "subscript_expression" {
					f.read(parts(n)[1], scope)
				}
				return
			}
		}
	case "call_expression":
		// A method called on env is one of the object's own, so env is read whole.
		if len(n.kids) > 1 {
			if callee := bare(n.kids[0]); callee.kind == "member_expression" {
				object, _, ok := f.member(callee)
				if ok {
					if bound, ok := f.env(object, scope); ok {
						f.use(bare(object), "env", bound)
						for _, kid := range n.kids[1:] {
							f.read(kid, scope)
						}
						return
					}
				}
			}
		}
	case "variable_declarator", "assignment_expression", "assignment_pattern", "object_assignment_pattern":
		if len(n.kids) > 1 && f.pull(n.kids[0], n.kids[len(n.kids)-1], scope) {
			return
		}
		if n.kind == "assignment_expression" && len(n.kids) == 2 {
			f.target(n.kids[0], scope)
			f.read(n.kids[1], scope)
			return
		}
	case "required_parameter", "optional_parameter":
		at := slices.IndexFunc(n.kids, func(k *pyNode) bool { return k.kind == "object_pattern" })
		if at >= 0 && at < len(n.kids)-1 && f.pull(n.kids[at], n.kids[len(n.kids)-1], scope) {
			return
		}
	case "unary_expression":
		if len(n.kids) == 1 && strings.HasPrefix(f.text(n), "delete") {
			f.target(n.kids[0], scope)
			return
		}
	case "for_in_statement":
		if len(n.kids) > 0 && !declaringLoop.Match(f.source[n.start:n.end]) {
			f.target(n.kids[0], scope)
			for _, kid := range n.kids[1:] {
				f.read(kid, scope)
			}
			return
		}
	}
	for _, kid := range n.kids {
		f.read(kid, scope)
	}
}
