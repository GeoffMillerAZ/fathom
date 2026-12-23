package extractor

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The kinds of a written Python parameter.
const (
	PythonPositionalOnly = "positional-only"
	PythonPositional     = "positional-or-keyword"
	PythonVarPositional  = "var-positional"
	PythonKeywordOnly    = "keyword-only"
	PythonVarKeyword     = "var-keyword"
)

// Why a written signature may differ from the callable one.
const (
	PythonParametersOverload      = "overload"
	PythonParametersRebound       = "rebound"
	PythonParametersDecorator     = "decorator"
	PythonParametersGeneratedInit = "generated-init"
)

// PythonParameter is one written parameter. Default and Annotation are
// normalized source text for comparison and must never be printed.
type PythonParameter struct {
	Name       string
	Kind       string
	Line       int
	Default    string
	Annotation string
}

// Required reports a parameter a caller must pass.
func (p PythonParameter) Required() bool {
	return p.Default == "" && p.Kind != PythonVarPositional && p.Kind != PythonVarKeyword
}

// PythonCallable is a module function or a method, named by its class path.
// Unknown says why its parameters cannot be trusted. Decorator is the one
// descriptor decorator written on it.
type PythonCallable struct {
	Name       string
	Line       int
	Decorator  string
	Unknown    string
	Parameters []PythonParameter
}

const pythonParameterQuery = `
(function_definition name: (identifier) @name parameters: (parameters) @parameters) @function
(class_definition name: (identifier) @name) @class
(decorated_definition (decorator) @decorator definition: (_) @decorated)
(parameters (_) @parameter)
(default_parameter value: (_) @default) @valued
(typed_default_parameter type: (_) @annotation value: (_) @default) @valued
(typed_parameter type: (_) @annotation) @valued
(assignment left: (identifier) @bind right: (_))
(pattern_list (identifier) @bind)
(tuple_pattern (identifier) @bind)
(list_pattern (identifier) @bind)
(list_splat_pattern (identifier) @bind)
(as_pattern_target [(tuple) (list)] @target)
(global_statement (identifier) @global)
(augmented_assignment left: (identifier) @bind)
(for_statement left: (identifier) @bind)
(as_pattern alias: (as_pattern_target (identifier) @bind))
(named_expression name: (identifier) @bind)
(import_statement name: (dotted_name . (identifier) @bind))
(import_from_statement name: (dotted_name (identifier) @bind))
(aliased_import alias: (identifier) @bind)
(assignment left: (attribute) @member right: (_))
(augmented_assignment left: (attribute) @member)
(pattern_list (attribute) @member)
(tuple_pattern (attribute) @member)
(list_pattern (attribute) @member)
(import_from_statement (wildcard_import)) @star
(call function: (identifier) @call arguments: (argument_list . (subscript) @receiver . (string) @attribute))
`

type pythonDefinition struct {
	node, name, parameters tsengine.Node
	class                  bool
}

// ReadPythonParameters lists the module functions, classes' methods and
// dataclass initializers of one file, sorted by name then line. Functions
// nested in a function are not listed. A name bound more than once in its
// scope is one Unknown row. A non-empty reason means the file was not read.
func ReadPythonParameters(ctx context.Context, src []byte) ([]PythonCallable, string) {
	if _, reason := ScanPythonLexical(ctx, src); reason != "" {
		return nil, reason
	}
	lease, err := tsengine.AcquireParser(ctx, "python-parameters", "python", "tree_sitter_python")
	if err != nil {
		return nil, PythonUnreadable
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("python-parameters").(*tsengine.Query)
	if !ok {
		if query, err = parser.CompileQuery(pythonParameterQuery); err != nil {
			return nil, PythonUnreadable
		}
		parser.SetCached("python-parameters", query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return nil, PythonUnreadable
	}
	defer tree.Close()
	matches, err := query.Run(tree)
	if err != nil {
		return nil, PythonUnreadable
	}

	var definitions []pythonDefinition
	var binds, globals, targets, parameters, sets []tsengine.Node
	// members are the written attribute paths that are assigned, and lastStar
	// is the offset of the last star import.
	members, lastStar := map[string]bool{}, uint32(0)
	defaults, annotations := map[uint32]tsengine.Node{}, map[uint32]tsengine.Node{}
	decorators := map[uint32][]tsengine.Node{}
	for _, match := range matches {
		captures := map[string]tsengine.Node{}
		for _, capture := range match.Captures {
			captures[capture.Name] = capture.Node
		}
		switch {
		case captures["function"].EndByte != 0:
			definitions = append(definitions, pythonDefinition{node: captures["function"], name: captures["name"], parameters: captures["parameters"]})
		case captures["class"].EndByte != 0:
			definitions = append(definitions, pythonDefinition{node: captures["class"], name: captures["name"], class: true})
		case captures["decorator"].EndByte != 0:
			start := captures["decorated"].StartByte
			decorators[start] = append(decorators[start], captures["decorator"])
		case captures["parameter"].EndByte != 0:
			parameters = append(parameters, captures["parameter"])
		case captures["valued"].EndByte != 0:
			start := captures["valued"].StartByte
			if n, ok := captures["default"]; ok {
				defaults[start] = n
			}
			if n, ok := captures["annotation"]; ok {
				annotations[start] = n
			}
		case captures["bind"].EndByte != 0:
			binds = append(binds, captures["bind"])
		case captures["global"].EndByte != 0:
			globals = append(globals, captures["global"])
		case captures["target"].EndByte != 0:
			targets = append(targets, captures["target"])
		case captures["member"].EndByte != 0:
			members[strings.ReplaceAll(normalizePythonExpression(captures["member"].Text(src)), " ", "")] = true
		case captures["star"].EndByte != 0:
			lastStar = max(lastStar, captures["star"].StartByte)
		case captures["attribute"].EndByte != 0:
			if captures["call"].Text(src) == "setattr" &&
				normalizePythonExpression(captures["receiver"].Text(src)) == "sys . modules [ __name__ ]" {
				sets = append(sets, captures["attribute"])
			}
		}
	}
	slices.SortFunc(definitions, func(a, b pythonDefinition) int { return cmp.Compare(a.node.StartByte, b.node.StartByte) })
	sortPythonNodes(parameters)

	// owners[i] is the innermost definition around definitions[i], or -1.
	owners := make([]int, len(definitions))
	var open []int
	enclosing := func(offset uint32) int {
		best := -1
		for i, d := range definitions {
			if d.node.StartByte >= offset {
				break
			}
			if offset < d.node.EndByte {
				best = i
			}
		}
		return best
	}
	for i, d := range definitions {
		for len(open) > 0 && definitions[open[len(open)-1]].node.EndByte <= d.node.StartByte {
			open = open[:len(open)-1]
		}
		owners[i] = -1
		if len(open) > 0 {
			owners[i] = open[len(open)-1]
		}
		open = append(open, i)
	}

	type binding struct {
		owner int
		name  string
	}
	// A name declared global in a scope binds in the module.
	declared := map[binding]bool{}
	for _, n := range globals {
		declared[binding{enclosing(n.StartByte), n.Text(src)}] = true
	}
	bound := map[binding]int{}
	bind := func(owner int, name string) {
		if declared[binding{owner, name}] {
			owner = -1
		}
		bound[binding{owner, name}]++
	}
	for i, d := range definitions {
		bind(owners[i], d.name.Text(src))
	}
	for _, n := range binds {
		bind(enclosing(n.StartByte), n.Text(src))
	}
	// A with target is read as an expression, so every name in it counts.
	// That can only add unknown rows.
	for _, n := range targets {
		for _, name := range strings.FieldsFunc(n.Text(src), func(r rune) bool { return !isPythonNameRune(r, false) }) {
			bind(enclosing(n.StartByte), name)
		}
	}

	// setattr on the file's own module binds the name its literal writes.
	for _, n := range sets {
		bind(-1, strings.Trim(normalizePythonExpression(n.Text(src)), "'"))
	}

	index := pythonSourceIndex(src)
	line := func(n tsengine.Node) int {
		r, _ := index.Range(int(n.StartByte), int(n.EndByte))
		return int(r.Line)
	}
	decorate := func(d pythonDefinition) []string {
		nodes := decorators[d.node.StartByte]
		sortPythonNodes(nodes)
		var out []string
		for _, n := range nodes {
			out = append(out, strings.TrimPrefix(normalizePythonExpression(n.Text(src)), "@ "))
		}
		return out
	}
	// qualify returns the class path of a scope, whether it is reachable
	// through classes only, and whether any class on it is bound twice.
	qualify := func(owner int) (prefix string, ok, rebound bool) {
		for ; owner >= 0; owner = owners[owner] {
			d := definitions[owner]
			if !d.class {
				return "", false, false
			}
			name := d.name.Text(src)
			rebound = rebound || bound[binding{owners[owner], name}] > 1
			prefix = name + "." + prefix
		}
		return prefix, true, rebound
	}

	rows := map[string]PythonCallable{}
	var generated []PythonCallable
	for i, d := range definitions {
		prefix, ok, rebound := qualify(owners[i])
		if !ok {
			continue
		}
		name := d.name.Text(src)
		rebound = rebound || bound[binding{owners[i], name}] > 1
		if d.class {
			for _, decorator := range decorate(d) {
				head, _, _ := strings.Cut(decorator, " (")
				if head == "dataclass" || head == "dataclasses . dataclass" {
					generated = append(generated, PythonCallable{Name: prefix + name + ".__init__", Line: line(d.name), Unknown: PythonParametersGeneratedInit})
				}
			}
			continue
		}
		// A star import may replace any module name defined before it.
		outer := i
		for owners[outer] >= 0 {
			outer = owners[outer]
		}
		rebound = rebound || definitions[outer].node.StartByte < lastStar
		for path := prefix + name; path != ""; path = path[:max(strings.LastIndexByte(path, '.'), 0)] {
			rebound = rebound || members[path]
		}
		row := PythonCallable{Name: prefix + name, Line: line(d.name)}
		overload := false
		written := decorate(d)
		for _, decorator := range written {
			switch decorator {
			case "staticmethod", "classmethod", "property":
				row.Decorator = decorator
			case "abstractmethod", "abc . abstractmethod":
			case "overload":
				overload = true
			default:
				if strings.HasSuffix(decorator, " . overload") {
					overload = true
				} else {
					row.Unknown = PythonParametersDecorator
				}
			}
		}
		if rebound {
			row.Unknown = PythonParametersRebound
		}
		if previous, ok := rows[row.Name]; overload || ok && previous.Unknown == PythonParametersOverload {
			row.Unknown = PythonParametersOverload
		}
		row.Parameters = readPythonParameterList(src, d.parameters, parameters, defaults, annotations, line)
		rows[row.Name] = row
	}
	for _, row := range generated {
		if _, written := rows[row.Name]; !written {
			rows[row.Name] = row
		}
	}
	out := make([]PythonCallable, 0, len(rows))
	for _, row := range rows {
		out = append(out, row)
	}
	slices.SortFunc(out, func(a, b PythonCallable) int { return cmp.Compare(a.Name, b.Name) })
	return out, ""
}

// readPythonParameterList reads the parameters written directly in list.
// Nodes are sorted by offset and a nested list belongs to no direct child.
func readPythonParameterList(src []byte, list tsengine.Node, nodes []tsengine.Node,
	defaults, annotations map[uint32]tsengine.Node, line func(tsengine.Node) int,
) []PythonParameter {
	at, _ := slices.BinarySearchFunc(nodes, list.StartByte, func(n tsengine.Node, start uint32) int { return cmp.Compare(n.StartByte, start) })
	var out []PythonParameter
	kind, end := PythonPositional, list.StartByte
	for _, n := range nodes[at:] {
		if n.StartByte >= list.EndByte {
			break
		}
		// A lambda default holds no parameters node, but skip any node inside
		// the previous parameter.
		if n.StartByte < end {
			continue
		}
		end = n.EndByte
		text := n.Text(src)
		switch {
		case text == "/":
			for i := range out {
				out[i].Kind = PythonPositionalOnly
			}
			continue
		case text == "*":
			kind = PythonKeywordOnly
			continue
		case strings.HasPrefix(text, "#") || strings.HasPrefix(text, "\\"):
			continue
		}
		p := PythonParameter{Kind: kind, Line: line(n)}
		stars := len(text) - len(strings.TrimLeft(text, "*"))
		rest := strings.TrimLeft(text[stars:], " \t\r\n\\")
		stop := strings.IndexFunc(rest, func(r rune) bool { return !isPythonNameRune(r, false) })
		if stop < 0 {
			stop = len(rest)
		}
		p.Name = rest[:stop]
		switch stars {
		case 1:
			p.Kind, kind = PythonVarPositional, PythonKeywordOnly
		case 2:
			p.Kind = PythonVarKeyword
		}
		if d, ok := defaults[n.StartByte]; ok {
			p.Default = normalizePythonExpression(d.Text(src))
		}
		if a, ok := annotations[n.StartByte]; ok {
			p.Annotation = normalizePythonExpression(a.Text(src))
		}
		out = append(out, p)
	}
	return out
}

// normalizePythonExpression joins the tokens of an expression with single
// spaces. It drops comments, line continuations and a comma before ] or },
// and writes a plain string literal with one quote style.
func normalizePythonExpression(text string) string {
	var tokens []string
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == '\\':
			i++
		case c == '#':
			for i < len(text) && text[i] != '\n' && text[i] != '\r' {
				i++
			}
		case c == '"' || c == '\'':
			quote := text[i : i+1]
			if triple := strings.Repeat(quote, 3); strings.HasPrefix(text[i:], triple) {
				quote = triple
			}
			j := i + len(quote)
			for j < len(text) && !strings.HasPrefix(text[j:], quote) {
				if text[j] == '\\' {
					j++
				}
				j++
			}
			body := text[i+len(quote) : min(j, len(text))]
			i = min(j+len(quote), len(text))
			if !strings.ContainsAny(body, "'\"\\") {
				quote = "'"
			}
			tokens = append(tokens, quote+body+quote)
		default:
			j := i
			for j < len(text) {
				r, size := utf8.DecodeRuneInString(text[j:])
				if r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
					break
				}
				j += size
			}
			if j == i {
				j++
			}
			token := text[i:j]
			if (token == "]" || token == "}") && len(tokens) > 0 && tokens[len(tokens)-1] == "," {
				tokens = tokens[:len(tokens)-1]
			}
			tokens = append(tokens, token)
			i = j
		}
	}
	return strings.Join(tokens, " ")
}
