package view

import (
	"slices"
	"text/template/parse"
)

// helmHeld is what an expression may hand to a call that writes.
type helmHeld struct {
	self    [][]string // paths below .Values that it is
	inner   [][]string // paths below .Values that it may hold
	root    bool       // the chart's top object
	unknown bool       // it may be any part of the values
	within  bool       // it may hold any part of the values
}

func (h helmHeld) union(other helmHeld) helmHeld {
	add := func(a, b [][]string) [][]string {
		for _, path := range b {
			if !slices.ContainsFunc(a, func(have []string) bool { return slices.Equal(have, path) }) {
				a = append(slices.Clip(a), path)
			}
		}
		return a
	}
	return helmHeld{add(h.self, other.self), add(h.inner, other.inner), h.root || other.root, h.unknown || other.unknown, h.within || other.within}
}

// field is what a chain of names reaches from h. A Values in it names the
// values, whatever holds it.
func (h helmHeld) field(names []string) helmHeld {
	if len(names) == 0 {
		return h
	}
	if i := slices.Index(names, "Values"); i >= 0 && len(names) <= helmPathLimit {
		return helmHeld{self: [][]string{names[i+1:]}}
	}
	// Helm's own objects hold no values. A define is taken to read them from
	// the top object, as it is by convention.
	if len(h.self)+len(h.inner) == 0 {
		switch names[0] {
		case "Chart", "Release", "Capabilities", "Template", "Files":
			return helmHeld{}
		}
	}
	// Another field of an unknown value may be any part of the values.
	out := helmHeld{unknown: h.unknown || h.within, within: h.within}
	for _, path := range h.self {
		if len(path)+len(names) > helmPathLimit {
			return helmHeld{unknown: true, within: true}
		}
		out.self = append(out.self, append(slices.Clip(path), names...))
	}
	// How deep a container holds a path is not tracked, so all of it is taken.
	return out.union(helmHeld{self: h.inner})
}

// inside is what a container of h holds.
func (h helmHeld) inside() helmHeld {
	return helmHeld{inner: helmHeld{inner: h.self}.union(helmHeld{inner: h.inner}).inner, within: h.unknown || h.within || h.root}
}

// element is what a range over h visits. Writing one changes what h is.
func (h helmHeld) element() helmHeld {
	h.self = helmHeld{self: h.self}.union(helmHeld{self: h.inner}).self
	h.unknown = h.unknown || h.within || h.root
	return h
}

// helmWriter follows one template body for the values that its calls change.
type helmWriter struct {
	top  helmHeld // what the body is called with
	dot  helmHeld
	vars map[string]helmHeld // every value each variable may take
	open [][]string
	lost bool // a call may change any value
}

// writes adds to open each path below .Values that a call of tree changes. It
// is false where a call may change any of them.
func (d *helmDefaults) writes(tree *parse.Tree) bool {
	// A file is called with the top object. What a define is called with is
	// not known.
	top := helmHeld{unknown: true, within: true}
	if tree.Name == "" {
		top = helmHeld{root: true}
	}
	w := &helmWriter{top: top, dot: top, vars: map[string]helmHeld{}}
	// A loop may use what it assigns further down, so the body is read twice.
	w.walk(tree.Root)
	w.walk(tree.Root)
	d.open = append(d.open, w.open...)
	return !w.lost
}

func (w *helmWriter) walk(node parse.Node) {
	switch n := node.(type) {
	case *parse.WithNode:
		w.walk(n.Pipe)
		w.body(w.held(n.Pipe), n.List)
		w.body(w.dot, n.ElseList)
		return
	case *parse.RangeNode:
		w.walk(n.Pipe)
		element := w.held(n.Pipe).element()
		for _, decl := range n.Pipe.Decl {
			w.bind(decl.Ident[0], element)
		}
		w.body(element, n.List)
		w.body(w.dot, n.ElseList)
		return
	case *parse.PipeNode:
		for _, cmd := range n.Cmds {
			w.walk(cmd)
		}
		for _, decl := range n.Decl {
			w.bind(decl.Ident[0], w.held(&parse.PipeNode{NodeType: parse.NodePipe, Cmds: n.Cmds}))
		}
		return
	case *parse.CommandNode:
		w.command(n)
	}
	for _, child := range helmChildren(node) {
		w.walk(child)
	}
}

func (w *helmWriter) body(dot helmHeld, list *parse.ListNode) {
	if list == nil {
		return
	}
	before := w.dot
	w.dot = dot
	w.walk(list)
	w.dot = before
}

func (w *helmWriter) bind(name string, held helmHeld) {
	w.vars[name] = w.vars[name].union(held)
}

// command records the write of one call. set and unset change the map they
// name, and a merge also changes the maps that it holds.
func (w *helmWriter) command(cmd *parse.CommandNode) {
	name, ok := cmd.Args[0].(*parse.IdentifierNode)
	if !ok || len(cmd.Args) < 2 {
		return
	}
	deep := false
	switch name.Ident {
	case "set", "unset":
	case "merge", "mergeOverwrite", "mustMerge", "mustMergeOverwrite":
		deep = true
	default:
		return
	}
	target := w.held(cmd.Args[1])
	paths := target.self
	if deep {
		paths = helmHeld{self: paths}.union(helmHeld{self: target.inner}).self
	}
	// The top object holds the values.
	w.lost = w.lost || target.root || target.unknown || deep && target.within
	for _, path := range paths {
		w.lost = w.lost || len(path) == 0
		w.open = helmHeld{self: w.open}.union(helmHeld{self: [][]string{path}}).self
	}
	// What is written into a variable is then held by it.
	if v, ok := cmd.Args[1].(*parse.VariableNode); ok && v.Ident[0] != "$" {
		for _, source := range cmd.Args[2:] {
			w.bind(v.Ident[0], w.held(source).inside())
		}
	}
}

// held is what node evaluates to.
func (w *helmWriter) held(node parse.Node) helmHeld {
	switch n := node.(type) {
	case *parse.DotNode:
		return w.dot
	case *parse.FieldNode:
		return w.dot.field(n.Ident)
	case *parse.VariableNode:
		if n.Ident[0] == "$" {
			return w.top.field(n.Ident[1:])
		}
		return w.vars[n.Ident[0]].field(n.Ident[1:])
	case *parse.ChainNode:
		return w.held(n.Node).field(n.Field)
	case *parse.PipeNode:
		var out helmHeld
		for i, cmd := range n.Cmds {
			out = w.result(cmd, out, i > 0)
		}
		return out
	case *parse.IdentifierNode:
		return w.result(&parse.CommandNode{NodeType: parse.NodeCommand, Args: []parse.Node{n}}, helmHeld{}, false)
	case *parse.StringNode, *parse.NumberNode, *parse.BoolNode, *parse.NilNode:
		return helmHeld{}
	}
	return helmHeld{unknown: true, within: true}
}

// result is what one command of a pipeline evaluates to.
func (w *helmWriter) result(cmd *parse.CommandNode, piped helmHeld, hasPiped bool) helmHeld {
	name, call := cmd.Args[0].(*parse.IdentifierNode)
	if !call {
		if len(cmd.Args) == 1 && !hasPiped {
			return w.held(cmd.Args[0])
		}
		return helmHeld{unknown: true, within: true}
	}
	var args []helmHeld
	for _, a := range cmd.Args[1:] {
		args = append(args, w.held(a))
	}
	if hasPiped {
		args = append(args, piped)
	}
	var all helmHeld
	for _, a := range args {
		all = all.union(a)
	}
	switch name.Ident {
	// These build a value that shares no map with the values.
	case "include", "fromYaml", "fromYamlArray", "fromJson", "fromJsonArray", "deepCopy", "mustDeepCopy",
		"toYaml", "toJson", "toString", "printf", "print", "quote", "int", "int64", "len":
		return helmHeld{}
	// These build a new container of what they are given.
	case "dict", "list", "concat", "omit", "pick", "append", "prepend":
		return all.inside()
	// These return one of their arguments.
	case "default", "coalesce", "required", "set", "unset", "merge", "mergeOverwrite", "mustMerge", "mustMergeOverwrite":
		if (name.Ident == "set" || name.Ident == "unset") && len(args) > 0 {
			return args[0]
		}
		return all
	}
	return helmHeld{unknown: true, within: true}
}
