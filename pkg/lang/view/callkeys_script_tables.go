package view

import (
	"slices"
	"strings"
)

// The bindings of a caller's table: a name for a module, or for one member as module, space, name.
const (
	jsModule = "module "
	jsMember = "member "
)

// scriptModule drops the node: prefix, which names the same module.
func scriptModule(specifier string) string { return strings.TrimPrefix(specifier, "node:") }

func (f *jsFile) moduleValue(specifier *pyNode) string {
	module := scriptModule(f.literal(specifier).value)
	if f.wanted.modules[module] {
		return jsModule + module
	}
	return jsOther
}

// memberValue is what a name taken from a module value is.
func (f *jsFile) memberValue(value, name string) string {
	module, ok := strings.CutPrefix(value, jsModule)
	switch {
	case !ok:
	case name == "default":
		return value
	case f.wanted.members[module+"."+name]:
		return jsMember + module + " " + name
	}
	return jsOther
}

// loaded gives the module value of require or import() of a wanted module.
func (f *jsFile) loaded(n *pyNode) string {
	n = bare(n)
	if n.kind == "await_expression" && len(n.kids) == 1 {
		n = bare(n.kids[0])
	}
	if n.kind != "call_expression" || len(n.kids) < 2 {
		return jsOther
	}
	callee, args := n.kids[0], n.kids[len(n.kids)-1]
	if callee.kind != "import" && (callee.kind != "identifier" || f.text(callee) != "require") || len(args.kids) != 1 {
		return jsOther
	}
	return f.moduleValue(args.kids[0])
}

// requires declares the names a variable declarator binds.
func (f *jsFile) requires(name, value *pyNode, assigned bool, scope *jsScope) {
	module := jsOther
	if assigned {
		module = f.loaded(value)
	}
	switch {
	case module != jsOther && name.kind == "identifier":
		f.declare(name, scope, module)
	case module != jsOther && name.kind == "object_pattern":
		for _, kid := range name.kids {
			switch {
			case kid.kind == "shorthand_property_identifier_pattern":
				f.declare(kid, scope, f.memberValue(module, f.text(kid)))
			case kid.kind == "pair_pattern" && len(kid.kids) == 2 && kid.kids[1].kind == "identifier":
				f.declare(kid.kids[1], scope, f.memberValue(module, f.key(kid.kids[0]).value))
			default:
				f.pattern(kid, scope)
			}
		}
	default:
		f.pattern(name, scope)
	}
}

func (f *jsFile) callerImports(n *pyNode, scope *jsScope) {
	module := jsOther
	if at := slices.IndexFunc(n.kids, func(k *pyNode) bool { return k.kind == "string" }); at >= 0 {
		module = f.moduleValue(n.kids[at])
	}
	for _, clause := range n.kids {
		switch clause.kind {
		case "import_require_clause":
			if len(clause.kids) == 2 {
				f.declare(clause.kids[0], scope, f.moduleValue(clause.kids[1]))
			}
		case "import_clause":
			for _, kid := range clause.kids {
				switch kid.kind {
				case "identifier":
					f.declare(kid, scope, module)
				case "namespace_import":
					for _, name := range kid.kids {
						f.declare(name, scope, module)
					}
				case "named_imports":
					for _, spec := range kid.kids {
						if len(spec.kids) == 0 {
							continue
						}
						imported := strings.Trim(f.text(spec.kids[0]), `"'`)
						f.declare(spec.kids[len(spec.kids)-1], scope, f.memberValue(module, imported))
					}
				}
			}
		}
	}
}

// binding gives what a name is bound to. bound is false when a declaration of its scope gives the
// name another value.
func (f *jsFile) binding(n *pyNode, scope *jsScope) (value string, bound bool) {
	name := f.text(n)
	for s := scope; s != nil; s = s.parent {
		values := s.names[name]
		if len(values) == 0 {
			continue
		}
		at := slices.IndexFunc(values, func(v string) bool { return v != jsOther })
		if at < 0 {
			return jsOther, false
		}
		return values[at], !slices.ContainsFunc(values, func(v string) bool { return v != values[at] })
	}
	return jsOther, false
}

// wantedMember gives the member of a caller's table that an expression names.
func (f *jsFile) wantedMember(n *pyNode, scope *jsScope) (member string, bound, ok bool) {
	switch n = bare(n); n.kind {
	case "identifier", "shorthand_property_identifier":
		if f.declared[n] {
			break
		}
		value, bound := f.binding(n, scope)
		member, ok := strings.CutPrefix(value, jsMember)
		return member, bound, ok
	case "member_expression", "subscript_expression":
		object, key, ok := f.member(n)
		if !ok || !key.literal || bare(object).kind != "identifier" {
			break
		}
		value, bound := f.binding(bare(object), scope)
		module, ok := strings.CutPrefix(value, jsModule)
		return module + " " + key.value, bound, ok && f.wanted.members[module+"."+key.value]
	}
	return "", false, false
}

func (f *jsFile) useMember(n *pyNode, member string, bound, called bool, args []callArg) {
	module, name, _ := strings.Cut(member, " ")
	use := callUse{module: module, member: name, start: n.start, end: n.end, called: called, args: args}
	if !bound {
		use.module, use.receiver = "", module[strings.LastIndexByte(module, '/')+1:]
	}
	f.uses = append(f.uses, use)
}

// callArguments reads the arguments of a call. A tagged template has none that can be read.
func (f *jsFile) callArguments(list *pyNode) []callArg {
	if list.kind != "arguments" {
		return []callArg{{spread: true}}
	}
	var out []callArg
	for _, kid := range list.kids {
		arg := f.literal(kid)
		arg.spread = kid.kind == "spread_element"
		out = append(out, arg)
	}
	return out
}

// calls records the uses of a caller's callees: each call, and each other mention of one.
func (f *jsFile) calls(n *pyNode, scope *jsScope) {
	if inner := f.scopes[n]; inner != nil {
		scope = inner
	}
	if typeOnly(n.kind) || n.kind == "import_statement" || n.kind == "export_specifier" {
		return
	}
	kids := n.kids
	if n.kind == "call_expression" && len(n.kids) > 1 {
		if member, bound, ok := f.wantedMember(n.kids[0], scope); ok {
			f.useMember(n, member, bound, true, f.callArguments(n.kids[len(n.kids)-1]))
			kids = n.kids[1:]
		}
	} else if member, bound, ok := f.wantedMember(n, scope); ok {
		f.useMember(bare(n), member, bound, false, nil)
		return
	}
	for _, kid := range kids {
		f.calls(kid, scope)
	}
}
