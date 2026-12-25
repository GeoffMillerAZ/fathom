package view

import (
	"path"
	"slices"
	"strconv"
	"strings"
	"text/template/parse"

	"gopkg.in/yaml.v3"
)

// helmTruth is what the default values say about a condition.
type helmTruth int

const (
	helmUndecided helmTruth = iota
	helmTrue
	helmFalse
)

func helmBool(b bool) helmTruth {
	if b {
		return helmTrue
	}
	return helmFalse
}

func (t helmTruth) not() helmTruth {
	switch t {
	case helmTrue:
		return helmFalse
	case helmFalse:
		return helmTrue
	}
	return helmUndecided
}

// helmDefaults is the values one chart renders with when given no other.
type helmDefaults struct {
	root *yaml.Node
	// open are the paths below .Values that something else may set: global,
	// each dependency, and each path a template writes to.
	open [][]string
	// templated reports a default that holds template text.
	templated bool
}

// helmChartDefaults is nil where no condition of the chart can be decided.
func helmChartDefaults(chart string, files []FileResult, byPath map[string][]FileResult, defines map[string][]*parse.Tree, parsed map[string]map[string]*parse.Tree) *helmDefaults {
	// A parent overrides the values of its subchart. requirements.yaml names
	// dependencies this does not read.
	if len(helmParents(chart, byPath)) > 0 || len(byPath[path.Join(chart, "requirements.yaml")]) > 0 {
		return nil
	}
	values, charts := byPath[path.Join(chart, "values.yaml")], byPath[path.Join(chart, "Chart.yaml")]
	if len(values) != 1 || values[0].Src == nil || unreadableLinkFile(values[0]) || len(charts) != 1 || charts[0].Src == nil {
		return nil
	}
	var doc yaml.Node
	var meta struct {
		Dependencies []struct {
			Name    string `yaml:"name"`
			Alias   string `yaml:"alias"`
			Imports []any  `yaml:"import-values"`
		} `yaml:"dependencies"`
	}
	if yaml.Unmarshal(values[0].Src, &doc) != nil || len(doc.Content) != 1 || yaml.Unmarshal(charts[0].Src, &meta) != nil {
		return nil
	}
	d := &helmDefaults{root: doc.Content[0], open: [][]string{{"global"}}, templated: helmTemplated(&doc)}
	for _, dependency := range meta.Dependencies {
		// An imported value is a default this file does not show.
		if len(dependency.Imports) > 0 {
			return nil
		}
		d.open = append(d.open, []string{dependency.Name})
		if dependency.Alias != "" {
			d.open = append(d.open, []string{dependency.Alias})
		}
	}
	prefix := ""
	if chart != "." {
		prefix = chart + "/"
	}
	var trees []*parse.Tree
	for _, file := range files {
		rest, ok := strings.CutPrefix(file.Path, prefix)
		if !ok {
			continue
		}
		if below, sub := strings.CutPrefix(rest, "charts/"); sub {
			name, _, _ := strings.Cut(below, "/")
			d.open = append(d.open, []string{name})
		}
		if file.Src != nil && strings.HasPrefix(rest, "templates/") {
			for _, tree := range helmParse(file, parsed) {
				trees = append(trees, tree)
			}
		}
	}
	for _, bodies := range defines {
		trees = append(trees, bodies...)
	}
	for _, tree := range trees {
		if !d.writes(tree) {
			return nil
		}
	}
	return d
}

// lookup is the default at a path below .Values. A nil node with true is a
// key its map does not hold.
func (d *helmDefaults) lookup(to []string) (*yaml.Node, bool) {
	for _, open := range d.open {
		// Writing below a path also changes what the path holds.
		n := min(len(open), len(to))
		if n > 0 && slices.Equal(open[:n], to[:n]) {
			return nil, false
		}
	}
	node := d.root
	for i, key := range to {
		for hops := 0; node != nil && node.Kind == yaml.AliasNode && hops < helmIncludeLimit; hops++ {
			node = node.Alias
		}
		if node == nil || node.Kind != yaml.MappingNode {
			return nil, false
		}
		var next *yaml.Node
		for j := 0; j+1 < len(node.Content); j += 2 {
			switch node.Content[j].Value {
			case "<<":
				return nil, false
			case key:
				next = node.Content[j+1]
			}
		}
		if next == nil {
			return nil, i == len(to)-1
		}
		node = next
	}
	for hops := 0; node != nil && node.Kind == yaml.AliasNode && hops < helmIncludeLimit; hops++ {
		node = node.Alias
	}
	return node, node != nil && node.Kind != yaml.AliasNode
}

// helmScalar is a default as Helm reads it: nil, a bool, a string or a
// float64. Helm reads YAML 1.1, so a plain word such as no is not decided.
func helmScalar(node *yaml.Node) (any, bool) {
	if node == nil {
		return nil, true
	}
	if node.Kind != yaml.ScalarNode {
		return nil, false
	}
	switch node.ShortTag() {
	case "!!null":
		return nil, true
	case "!!bool":
		b, err := strconv.ParseBool(node.Value)
		return b, err == nil
	case "!!str":
		if node.Style == 0 {
			switch strings.ToLower(node.Value) {
			case "y", "n", "yes", "no", "on", "off":
				return nil, false
			}
		}
		return node.Value, true
	case "!!int", "!!float":
		f, err := strconv.ParseFloat(node.Value, 64)
		return f, err == nil
	}
	return nil, false
}

// truth is Helm's truth of a default: nil, false, zero and an empty string,
// list or map are false.
func (d *helmDefaults) truth(to []string) helmTruth {
	node, ok := d.lookup(to)
	if !ok {
		return helmUndecided
	}
	if node != nil && node.Kind == yaml.SequenceNode {
		return helmBool(len(node.Content) > 0)
	}
	if node != nil && node.Kind == yaml.MappingNode {
		// Helm may drop a null, so a map of only nulls is not decided.
		for i := 1; i < len(node.Content); i += 2 {
			if node.Content[i].ShortTag() != "!!null" {
				return helmTrue
			}
		}
		if len(node.Content) > 0 {
			return helmUndecided
		}
		return helmFalse
	}
	v, ok := helmScalar(node)
	if !ok {
		return helmUndecided
	}
	return helmBool(v != nil && v != false && v != "" && v != float64(0))
}

// named is the value a condition's operand names, without reading it.
func (w *helmWalk) named(node parse.Node, dot helmValue, scope *helmScope) helmValue {
	switch n := node.(type) {
	case *parse.DotNode:
		return dot
	case *parse.FieldNode:
		return dot.field(n.Ident)
	case *parse.VariableNode:
		if owner := scope.find(n.Ident[0]); owner != nil {
			return owner.vars[n.Ident[0]].field(n.Ident[1:])
		}
	case *parse.ChainNode:
		return w.named(n.Node, dot, scope).field(n.Field)
	case *parse.PipeNode:
		if len(n.Cmds) == 1 && len(n.Cmds[0].Args) == 1 {
			return w.named(n.Cmds[0].Args[0], dot, scope)
		}
	}
	return helmValue{}
}

// decide is the truth of one operand under the defaults.
func (w *helmWalk) decide(node parse.Node, dot helmValue, scope *helmScope) helmTruth {
	if w.defaults == nil || w.blind {
		return helmUndecided
	}
	switch n := node.(type) {
	case *parse.BoolNode:
		return helmBool(n.True)
	case *parse.StringNode:
		return helmBool(n.Text != "")
	case *parse.PipeNode:
		if len(n.Cmds) != 1 {
			return helmUndecided
		}
		args := n.Cmds[0].Args
		name, call := args[0].(*parse.IdentifierNode)
		switch {
		case !call && len(args) == 1:
			return w.decide(args[0], dot, scope)
		case !call:
			return helmUndecided
		}
		return w.decideCall(name.Ident, args[1:], dot, scope)
	}
	if v := w.named(node, dot, scope); v.kind == helmPath && !v.element {
		return w.defaults.truth(v.path)
	}
	return helmUndecided
}

func (w *helmWalk) decideCall(name string, args []parse.Node, dot helmValue, scope *helmScope) helmTruth {
	switch {
	case name == "not" && len(args) == 1:
		return w.decide(args[0], dot, scope).not()
	case (name == "and" || name == "or") && len(args) > 0:
		// One operand settles an or when true and an and when false.
		settles := helmBool(name == "or")
		out := settles.not()
		for _, a := range args {
			switch w.decide(a, dot, scope) {
			case settles:
				return settles
			case helmUndecided:
				out = helmUndecided
			}
		}
		return out
	case name == "eq" && len(args) > 1:
		out := helmFalse
		for _, a := range args[1:] {
			switch w.equal(args[0], a, dot, scope) {
			case helmTrue:
				return helmTrue
			case helmUndecided:
				out = helmUndecided
			}
		}
		return out
	case name == "ne" && len(args) == 2:
		return w.equal(args[0], args[1], dot, scope).not()
	}
	return helmUndecided
}

// equal compares two strings or two bools. Any other pair may fail the
// render, so it is not decided.
func (w *helmWalk) equal(a, b parse.Node, dot helmValue, scope *helmScope) helmTruth {
	operand := func(node parse.Node) (any, bool) {
		switch n := node.(type) {
		case *parse.BoolNode:
			return n.True, true
		case *parse.StringNode:
			return n.Text, true
		}
		v := w.named(node, dot, scope)
		if v.kind != helmPath || v.element {
			return nil, false
		}
		at, ok := w.defaults.lookup(v.path)
		if !ok {
			return nil, false
		}
		return helmScalar(at)
	}
	x, xok := operand(a)
	y, yok := operand(b)
	if !xok || !yok {
		return helmUndecided
	}
	switch x.(type) {
	case string:
		if _, ok := y.(string); ok {
			return helmBool(x == y)
		}
	case bool:
		if _, ok := y.(bool); ok {
			return helmBool(x == y)
		}
	}
	return helmUndecided
}

// under walks a body that the defaults turn off when off is true.
func (w *helmWalk) under(off bool, body func()) {
	before := w.off
	w.off = before || off
	body()
	w.off = before
}

// helmTemplated reports whether a scalar under node holds template text.
func helmTemplated(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && strings.Contains(node.Value, "{{") || slices.ContainsFunc(node.Content, helmTemplated)
}

// hide records each key that the define at name, or one it calls, may read. A
// name that is not written, or has no body here, may read any key.
func (w *helmWalk) hide(name string) {
	seen := map[string]bool{}
	var visit func(parse.Node)
	body := func(name string) {
		if len(w.defines[name]) == 0 {
			w.opaque = true
		}
		if !seen[name] {
			seen[name] = true
			for _, tree := range w.defines[name] {
				visit(tree.Root)
			}
		}
	}
	read := func(names []string) {
		if i := slices.Index(names, "Values"); i >= 0 && i+1 < len(names) {
			w.hidden = append(w.hidden, "values."+strings.Join(names[i+1:], "."))
		}
	}
	visit = func(node parse.Node) {
		switch n := node.(type) {
		case *parse.FieldNode:
			read(n.Ident)
		case *parse.VariableNode:
			read(n.Ident[1:])
		case *parse.ChainNode:
			read(n.Field)
		case *parse.TemplateNode:
			body(n.Name)
		case *parse.CommandNode:
			if id, ok := n.Args[0].(*parse.IdentifierNode); ok && id.Ident == "include" && len(n.Args) > 1 {
				if called, ok := n.Args[1].(*parse.StringNode); ok {
					body(called.Text)
				} else {
					w.opaque = true
				}
			}
		}
		for _, child := range helmChildren(node) {
			visit(child)
		}
	}
	body(name)
}

// helmChildren is the nodes directly under node.
func helmChildren(node parse.Node) []parse.Node {
	var out []parse.Node
	branch := func(b *parse.BranchNode) {
		out = []parse.Node{b.Pipe, b.List}
		if b.ElseList != nil {
			out = append(out, b.ElseList)
		}
	}
	switch n := node.(type) {
	case *parse.ListNode:
		out = n.Nodes
	case *parse.ActionNode:
		out = []parse.Node{n.Pipe}
	case *parse.IfNode:
		branch(&n.BranchNode)
	case *parse.WithNode:
		branch(&n.BranchNode)
	case *parse.RangeNode:
		branch(&n.BranchNode)
	case *parse.TemplateNode:
		if n.Pipe != nil {
			out = []parse.Node{n.Pipe}
		}
	case *parse.ChainNode:
		out = []parse.Node{n.Node}
	case *parse.PipeNode:
		for _, cmd := range n.Cmds {
			out = append(out, cmd)
		}
	case *parse.CommandNode:
		out = n.Args
	}
	return out
}

// helmGuardMarks marks each link of one file whose key has no site that the
// default values leave on, and that no body left unread may reach.
func helmGuardMarks(links []Link, live map[string]bool, hidden []string, opaque bool) []Link {
	within := func(a, b string) bool { return a == b || strings.HasPrefix(b, a+".") }
	for i := range links {
		key := links[i].From.Key
		links[i].OffByDefault = !opaque && !live[key] &&
			!slices.ContainsFunc(hidden, func(read string) bool { return within(read, key) || within(key, read) })
	}
	return links
}
