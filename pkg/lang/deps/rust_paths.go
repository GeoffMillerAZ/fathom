package deps

import (
	"context"
	"path"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/rustruntime"
)

// Path reading for the Rust exact core (LX-14 E3 to E6).

type rsTargetKind uint8

const (
	rsLocal    rsTargetKind = iota // an item, a generic, a prelude or primitive name: no edge
	rsModuleT                      // a module of this crate
	rsOther                        // another crate, already reported
	rsUnknownT                     // already reported as unknown
)

type rsTarget struct {
	kind   rsTargetKind
	module rsModule
}

type rsSeg struct {
	name string
	typ  string // identifier, crate, self, super, metavariable, bracketed_type, global
	node *rsNode
}

// rsLeaf is one leaf of a use tree: its full path and what it binds.
type rsLeaf struct {
	segs    []rsSeg
	binding string // "" for a glob or a `self`-less group
	glob    bool
	decl    *rsNode
	ok      bool
}

// flatten turns a path node into its segments. walkable is how many leading
// segments name modules at most: a generic argument list ends module walking.
func flatten(n *rsNode, src []byte) (segs []rsSeg, ok bool) {
	switch n.typ {
	case "identifier", "type_identifier":
		return []rsSeg{{name: rustName(n, src), typ: "identifier", node: n}}, true
	case "self", "super", "crate":
		return []rsSeg{{name: n.typ, typ: n.typ, node: n}}, true
	case "metavariable", "bracketed_type", "primitive_type":
		return []rsSeg{{name: n.text(src), typ: n.typ, node: n}}, true
	case "scoped_identifier", "scoped_type_identifier":
		if len(n.kids) == 0 {
			return nil, false
		}
		last := n.kids[len(n.kids)-1]
		var head []rsSeg
		if len(n.kids) == 1 {
			if !strings.HasPrefix(strings.TrimSpace(n.text(src)), "::") {
				return nil, false
			}
			head = []rsSeg{{name: "::", typ: "global", node: n}}
		} else {
			var ok bool
			if head, ok = flatten(n.kids[0], src); !ok {
				return nil, false
			}
		}
		tail, ok := flatten(last, src)
		if !ok || len(tail) != 1 {
			return nil, false
		}
		return append(head, tail...), true
	case "generic_type", "generic_type_with_turbofish":
		if len(n.kids) == 0 {
			return nil, false
		}
		segs, ok := flatten(n.kids[0], src)
		if !ok {
			return nil, false
		}
		// Segments after generic arguments name associated items, not modules.
		return append(segs, rsSeg{name: "<>", typ: "generic", node: n}), true
	}
	return nil, false
}

// chainNodes marks the nodes of one path chain so the visitor reads the path
// once, from its outermost node.
func chainNodes(n *rsNode, mark map[*rsNode]bool) {
	switch n.typ {
	case "scoped_identifier", "scoped_type_identifier", "generic_type_with_turbofish", "generic_type":
		mark[n] = true
		if len(n.kids) > 0 {
			chainNodes(n.kids[0], mark)
		}
		if n.typ == "scoped_identifier" || n.typ == "scoped_type_identifier" {
			if len(n.kids) > 1 {
				mark[n.kids[len(n.kids)-1]] = true
			}
		}
	default:
		mark[n] = true
	}
}

// useLeaves expands a use declaration into its leaves.
func useLeaves(decl *rsNode, src []byte) []rsLeaf {
	var out []rsLeaf
	var expand func(n *rsNode, prefix []rsSeg)
	bad := func(n *rsNode) { out = append(out, rsLeaf{decl: decl, segs: []rsSeg{{node: n}}}) }
	expand = func(n *rsNode, prefix []rsSeg) {
		switch n.typ {
		case "use_as_clause":
			if len(n.kids) != 2 {
				bad(n)
				return
			}
			segs, ok := flatten(n.kids[0], src)
			if !ok {
				bad(n)
				return
			}
			segs = append(append([]rsSeg{}, prefix...), segs...)
			out = append(out, rsLeaf{segs: segs, binding: rustName(n.kids[1], src), decl: decl, ok: true})
		case "use_wildcard":
			var segs []rsSeg
			if len(n.kids) > 0 {
				var ok bool
				if segs, ok = flatten(n.kids[0], src); !ok {
					bad(n)
					return
				}
			}
			segs = append(append([]rsSeg{}, prefix...), segs...)
			out = append(out, rsLeaf{segs: segs, glob: true, decl: decl, ok: true})
		case "use_list":
			for _, k := range n.kids {
				if k.typ == "line_comment" || k.typ == "block_comment" {
					continue
				}
				if k.typ == "self" {
					if len(prefix) == 0 {
						bad(k)
						continue
					}
					out = append(out, rsLeaf{segs: append([]rsSeg{}, prefix...), binding: prefix[len(prefix)-1].name, decl: decl, ok: true})
					continue
				}
				expand(k, prefix)
			}
		case "scoped_use_list":
			var segs []rsSeg
			var list *rsNode
			for _, k := range n.kids {
				if k.typ == "use_list" {
					list = k
				} else if segs == nil {
					var ok bool
					if segs, ok = flatten(k, src); !ok {
						bad(n)
						return
					}
				}
			}
			if list == nil {
				bad(n)
				return
			}
			expand(list, append(append([]rsSeg{}, prefix...), segs...))
		default:
			segs, ok := flatten(n, src)
			if !ok {
				bad(n)
				return
			}
			segs = append(append([]rsSeg{}, prefix...), segs...)
			last := segs[len(segs)-1]
			binding := last.name
			if last.typ == "self" || last.typ == "super" || last.typ == "crate" {
				binding = ""
			}
			out = append(out, rsLeaf{segs: segs, binding: binding, decl: decl, ok: true})
		}
	}
	for _, k := range decl.kids {
		if k.typ == "visibility_modifier" || k.typ == "line_comment" || k.typ == "block_comment" {
			continue
		}
		expand(k, nil)
	}
	return out
}

func (r *rustRead) useDecl(n *rsNode, module string) {
	for _, leaf := range useLeaves(n, r.self.src) {
		if !leaf.ok {
			r.unknown(UnknownUnsupportedConstruct, "", n.line)
			continue
		}
		if leaf.glob {
			r.unknown(UnknownUnboundedGlob, "", n.line, DecideToolchain)
			r.walk(leaf.segs, len(leaf.segs), n, module)
			continue
		}
		r.walk(leaf.segs, len(leaf.segs)-1, n, module)
	}
}

func (r *rustRead) path(n *rsNode, module string) {
	segs, ok := flatten(n, r.self.src)
	if !ok {
		r.unknown(UnknownUnsupportedConstruct, "", n.line)
		return
	}
	r.walk(segs, len(segs)-1, n, module)
}

// moduleOf is the inline module path of n within the file being read.
func moduleOf(n *rsNode, src []byte) string {
	var names []string
	for p := n.parent; p != nil; p = p.parent {
		if p.typ == "declaration_list" && p.parent != nil && p.parent.typ == "mod_item" {
			if id := p.parent.kid("identifier"); id != nil {
				names = append([]string{rustName(id, src)}, names...)
			}
		}
	}
	return strings.Join(names, "/")
}

// walk resolves segs[0] and walks the module tree through segs[1:upto]. Each
// module file entered is a file edge. The segment at upto adds nothing.
func (r *rustRead) walk(segs []rsSeg, upto int, at *rsNode, module string) rsTarget {
	if len(segs) == 0 {
		return rsTarget{kind: rsUnknownT}
	}
	t := r.head(segs[0], at, module)
	for i := 1; i < upto && i < len(segs) && t.kind == rsModuleT; i++ {
		s := segs[i]
		switch s.typ {
		case "identifier":
			t = r.child(t.module, s)
		case "super":
			t = r.parent(t.module, s)
		case "generic":
			return rsTarget{kind: rsLocal}
		default:
			r.unknown(UnknownUnsupportedConstruct, "", s.node.line)
			return rsTarget{kind: rsUnknownT}
		}
	}
	return t
}

// resolveFull resolves a use leaf through its final segment, for a binding.
func (r *rustRead) resolveFull(leaf rsLeaf) rsTarget {
	t := r.walk(leaf.segs, len(leaf.segs)-1, leaf.decl, moduleOf(leaf.decl, r.self.src))
	if t.kind != rsModuleT || len(leaf.segs) == 1 {
		return t // a one-segment leaf (`use x as y;`): its head is its final segment
	}
	last := leaf.segs[len(leaf.segs)-1]
	switch last.typ {
	case "identifier":
		return r.childQuiet(t.module, last.name)
	case "self":
		return t
	}
	return rsTarget{kind: rsUnknownT}
}

func (r *rustRead) fileEdge(to, raw string, line int) {
	if to != r.self.path {
		r.edge(Edge{Kind: KindImport, Raw: raw, To: to, Resolution: ResolvedFile}, line)
	}
}

func (r *rustRead) head(s rsSeg, at *rsNode, module string) rsTarget {
	line := s.node.line
	switch s.typ {
	case "crate":
		r.fileEdge(r.cx.root, "crate", line)
		return rsTarget{kind: rsModuleT, module: rsModule{file: r.cx.root}}
	case "self":
		return rsTarget{kind: rsModuleT, module: rsModule{file: r.self.path, inline: module}}
	case "super":
		return r.parent(rsModule{file: r.self.path, inline: module}, s)
	case "bracketed_type":
		return rsTarget{kind: rsLocal}
	case "primitive_type":
		return r.candidate(s, at, false, false)
	case "identifier":
	default: // metavariable, a leading `::`
		r.unknown(UnknownUnsupportedConstruct, "", line)
		return rsTarget{kind: rsUnknownT}
	}
	if s.name == "Self" {
		return rsTarget{kind: rsLocal}
	}
	b := r.lookup(s.name, at)
	switch b.kind {
	case "mod":
		if b.blockLevel {
			r.unknown(UnknownUnsupportedConstruct, s.name, line)
			return rsTarget{kind: rsUnknownT}
		}
		return r.child(rsModule{file: r.self.path, inline: b.module}, s)
	case "use":
		if r.active[b.leaf.decl] {
			r.unknown(UnknownUnsupportedConstruct, s.name, line)
			return rsTarget{kind: rsUnknownT}
		}
		if t, ok := r.resolved[b.leafKey]; ok {
			if t.kind == rsModuleT {
				r.fileEdge(t.module.file, s.name, line)
			}
			return t
		}
		r.active[b.leaf.decl] = true
		t := r.resolveFull(b.leaf)
		delete(r.active, b.leaf.decl)
		r.resolved[b.leafKey] = t
		if t.kind == rsModuleT {
			r.fileEdge(t.module.file, s.name, line)
		}
		return t
	case "item", "generic":
		return rsTarget{kind: rsLocal}
	case "ambiguous", "extern":
		r.unknown(UnknownUnsupportedConstruct, s.name, line)
		return rsTarget{kind: rsUnknownT}
	}
	return r.candidate(s, at, b.glob, b.macro)
}

// candidate reads a first segment bound by nothing in scope (E4 to E6).
func (r *rustRead) candidate(s rsSeg, at *rsNode, glob, macro bool) rsTarget {
	line := s.node.line
	name := s.name
	switch {
	case glob:
		r.unknown(UnknownUnboundedGlob, name, line)
		return rsTarget{kind: rsUnknownT}
	case macro:
		r.unknown(UnknownUnsupportedConstruct, name, line)
		return rsTarget{kind: rsUnknownT}
	}
	// D1: a sysroot crate reads runtime only when no dependency key, member
	// or extern crate rename has its name; an in-scope binding never reaches
	// here.
	if rustruntime.Contains(name) {
		_, member := r.ws.members[name]
		_, dep := r.pkg.deps[name]
		if member || dep || r.renamed {
			r.unknown(UnknownUnsupportedConstruct, name, line)
			return rsTarget{kind: rsUnknownT}
		}
		r.edge(Edge{Kind: KindImport, Raw: name, To: "rust:" + name, Resolution: ResolvedRuntime}, line)
		return rsTarget{kind: rsOther}
	}
	// E6 before E5: a workspace member's lib name.
	if m, ok := r.ws.members[name]; ok {
		if m == r.pkg && r.cx.isLib {
			r.unknown(UnknownUnsupportedConstruct, name, line)
			return rsTarget{kind: rsUnknownT}
		}
		if m.libRoot == "" || !rustExists(r.repo, m.libRoot) {
			r.unknown(UnknownUnsupportedConstruct, name, line)
			return rsTarget{kind: rsUnknownT}
		}
		// Another member's lib binds the name only through a dependency the
		// importing package lists (round 2 A4); its own lib binds it for its
		// non-lib targets.
		if m != r.pkg {
			if d, ok := r.pkg.deps[name]; !ok || d.gap || d.missing || d.path != m.dir || d.pkg != m.name {
				r.unknown(UnknownUnsupportedConstruct, name, line)
				return rsTarget{kind: rsUnknownT}
			}
		}
		r.fileEdge(m.libRoot, name, line)
		return rsTarget{kind: rsOther}
	}
	if d, ok := r.pkg.deps[name]; ok {
		return r.pin(name, d, line)
	}
	if rustPrimitives[name] || rustPreludeName(r.cx.edition, name) {
		return rsTarget{kind: rsLocal}
	}
	r.unknown(UnknownUnsupportedConstruct, name, line)
	return rsTarget{kind: rsUnknownT}
}

// pin reads a dependency key (E5).
func (r *rustRead) pin(name string, d *cargoDep, line int) rsTarget {
	switch {
	case d.gap || d.missing || r.ws.patched[d.pkg]:
		r.unknown(UnknownUnsupportedConstruct, name, line, DecideConfigFile)
		return rsTarget{kind: rsUnknownT}
	case d.path != "":
		m, code := rustReadTOML(r.repo, path.Join(d.path, "Cargo.toml"))
		if code != "" {
			r.unknown(code, name, line, DecideConfigFile)
			return rsTarget{kind: rsUnknownT}
		}
		if _, ok := m["package"].(map[string]any); !ok {
			r.unknown(UnknownUnsupportedConstruct, name, line, DecideConfigFile)
			return rsTarget{kind: rsUnknownT}
		}
		p := rustLoadPackage(r.repo, d.path, m)
		if p.gap || p.name != d.pkg || p.libRoot == "" || !rustExists(r.repo, p.libRoot) {
			r.unknown(UnknownUnsupportedConstruct, name, line, DecideConfigFile)
			return rsTarget{kind: rsUnknownT}
		}
		r.fileEdge(p.libRoot, name, line)
		return rsTarget{kind: rsOther}
	}
	to := "cargo:" + d.pkg
	if !validExternal(to) {
		r.unknown(UnknownUnsupportedConstruct, name, line, DecideConfigFile)
		return rsTarget{kind: rsUnknownT}
	}
	r.edge(Edge{Kind: KindImport, Raw: name, To: to, Resolution: ResolvedExternal, Version: r.ws.lockedVersion(d.pkg)}, line)
	return rsTarget{kind: rsOther}
}

// scopeOf returns the scope node of module m: the file's source_file or an
// inline module's declaration_list.
func (r *rustRead) scopeOf(m rsModule) (*rsFile, *rsNode, bool) {
	f := r.self
	if m.file != r.self.path {
		var err error
		if f, err = r.parse(m.file); err != nil || f.parseErr {
			return nil, nil, false
		}
	}
	scope := f.root
	if m.inline == "" {
		return f, scope, true
	}
	for _, name := range strings.Split(m.inline, "/") {
		decls := scopeMods(scope, f.src)[name]
		if len(decls) != 1 || !decls[0].inline {
			return nil, nil, false
		}
		scope = decls[0].node.kid("declaration_list")
	}
	return f, scope, true
}

// child walks from module m into its child module s (E2, E3).
func (r *rustRead) child(m rsModule, s rsSeg) rsTarget {
	return r.childAt(m, s.name, s.node.line, false)
}

func (r *rustRead) childQuiet(m rsModule, name string) rsTarget {
	return r.childAt(m, name, 0, true)
}

func (r *rustRead) childAt(m rsModule, name string, line int, final bool) rsTarget {
	f, scope, ok := r.scopeOf(m)
	if !ok {
		r.unknown(UnknownUnsupportedConstruct, name, line)
		return rsTarget{kind: rsUnknownT}
	}
	// Whatever m declares under name, a macro in item position could write a
	// binding of it, a `use` of that name or any glob could re-export one
	// whose file the walk would miss (round 2 A3), and an `extern crate`
	// binds a crate there (round 3 item 2). A cfg-gated `mod` can sit beside
	// any of them (round 4 item 1), so the scan runs before the declaration
	// count is read. tree-sitter-rust parses an item-level `m!(...);` as an
	// expression_statement, the only statement an item scope holds, so every
	// expression_statement counts as a macro invocation (round 4 item 2).
	// An attribute or derive outside the closed lists may be a procedural
	// macro that writes a binding of name, so it reads the walk unknown too
	// (round 4b).
	for _, k := range scope.kids {
		switch k.typ {
		case "attribute_item", "inner_attribute_item":
			if !rustAttrListed(k, f.src) {
				r.unknown(UnknownUnsupportedConstruct, name, line)
				return rsTarget{kind: rsUnknownT}
			}
		case "macro_invocation", "expression_statement", "extern_crate_declaration":
			r.unknown(UnknownUnsupportedConstruct, name, line)
			return rsTarget{kind: rsUnknownT}
		case "use_declaration":
			for _, leaf := range useLeaves(k, f.src) {
				if !leaf.ok || leaf.glob || leaf.binding == name {
					r.unknown(UnknownUnsupportedConstruct, name, line)
					return rsTarget{kind: rsUnknownT}
				}
			}
		}
	}
	decls := scopeMods(scope, f.src)[name]
	switch {
	case len(decls) == 0:
		return rsTarget{kind: rsLocal} // an item of m (adds nothing)
	case len(decls) != 1 || !decls[0].plain:
		r.unknown(UnknownUnsupportedConstruct, name, line)
		return rsTarget{kind: rsUnknownT}
	case decls[0].inline:
		inner := name
		if m.inline != "" {
			inner = m.inline + "/" + name
		}
		return rsTarget{kind: rsModuleT, module: rsModule{file: m.file, inline: inner}}
	case m.inline != "":
		r.unknown(UnknownUnsupportedConstruct, name, line) // L2
		return rsTarget{kind: rsUnknownT}
	}
	file := r.childFile(m.file, name)
	if file == "" {
		r.unknown(UnknownUnsupportedConstruct, name, line)
		return rsTarget{kind: rsUnknownT}
	}
	if !final {
		r.fileEdge(file, name, line)
	}
	return rsTarget{kind: rsModuleT, module: rsModule{file: file}}
}

// parent walks to m's parent module through the file's crate chain.
func (r *rustRead) parent(m rsModule, s rsSeg) rsTarget {
	if m.inline != "" {
		return rsTarget{kind: rsModuleT, module: rsModule{file: m.file, inline: path.Dir(m.inline)}.clean()}
	}
	for i, f := range r.cx.chain {
		if f == m.file && i > 0 {
			r.fileEdge(r.cx.chain[i-1], "super", s.node.line)
			return rsTarget{kind: rsModuleT, module: rsModule{file: r.cx.chain[i-1]}}
		}
	}
	r.unknown(UnknownUnsupportedConstruct, "super", s.node.line)
	return rsTarget{kind: rsUnknownT}
}

func (m rsModule) clean() rsModule {
	if m.inline == "." {
		m.inline = ""
	}
	return m
}

// rsBinding is what a name means at a point in the file being read.
type rsBinding struct {
	kind       string // "", mod, use, item, generic, extern, ambiguous
	module     string // the module scope of a mod binding
	blockLevel bool
	leaf       rsLeaf
	leafKey    *rsNode
	glob       bool // a glob import in a scope passed on the way
	macro      bool // a non-listed macro in a scope passed on the way
}

// rustItemTypes are the type-namespace items that bind a path head. A path
// prefix resolves in the type namespace, so a function, const or static of a
// crate's name leaves the crate visible (rustc 1.98.1, LX-14 round 2 A2).
var rustItemTypes = map[string]bool{"struct_item": true, "enum_item": true, "union_item": true, "trait_item": true,
	"type_item": true}

// lookup finds name from node at, scope by scope, up to its module scope.
func (r *rustRead) lookup(name string, at *rsNode) rsBinding {
	src := r.self.src
	var b rsBinding
	for p := at.parent; p != nil; p = p.parent {
		switch p.typ {
		case "block", "source_file":
		case "declaration_list":
			if p.parent == nil || p.parent.typ != "mod_item" {
				continue
			}
		case "function_item", "impl_item", "trait_item", "struct_item", "enum_item", "union_item", "type_item", "function_signature_item":
			if tp := p.kid("type_parameters"); tp != nil {
				for _, k := range tp.kids {
					id := k
					if k.typ != "type_identifier" {
						id = k.kid("type_identifier")
						if id == nil {
							id = k.kid("identifier")
						}
					}
					if id != nil && rustName(id, src) == name {
						b.kind = "generic"
						return b
					}
				}
			}
			continue
		default:
			continue
		}
		found := r.scopeBinding(name, p, at, &b)
		if found {
			return b
		}
		if p.typ == "source_file" || p.typ == "declaration_list" {
			return b // the module boundary
		}
	}
	return b
}

func (r *rustRead) scopeBinding(name string, scope, at *rsNode, b *rsBinding) bool {
	src := r.self.src
	var kinds []string
	for _, k := range scope.kids {
		switch {
		case k.typ == "mod_item":
			if id := k.kid("identifier"); id != nil && rustName(id, src) == name {
				kinds = append(kinds, "mod")
				b.module = moduleOf(k, src)
				b.blockLevel = scope.typ == "block"
			}
		case k.typ == "use_declaration":
			for _, leaf := range useLeaves(k, src) {
				if leaf.glob {
					b.glob = true
				} else if leaf.ok && leaf.binding == name && !containsNode(k, at) {
					kinds = append(kinds, "use")
					b.leaf, b.leafKey = leaf, leaf.segs[len(leaf.segs)-1].node
				} else if !leaf.ok {
					b.macro = true
				}
			}
		case k.typ == "extern_crate_declaration":
			if strings.Contains(k.text(src), name) {
				kinds = append(kinds, "extern")
			}
		case rustItemTypes[k.typ]:
			id := k.kid("type_identifier")
			if id == nil {
				id = k.kid("identifier")
			}
			if id != nil && rustName(id, src) == name {
				kinds = append(kinds, "item")
			}
		case k.typ == "macro_invocation", k.typ == "expression_statement" && len(k.kids) == 1 && k.kids[0].typ == "macro_invocation":
			mi := k
			if k.typ == "expression_statement" {
				mi = k.kids[0]
			}
			if len(mi.kids) == 0 || mi.kids[0].typ != "identifier" || !rustListedMacros[rustName(mi.kids[0], src)] {
				b.macro = true
			}
		}
	}
	switch {
	case len(kinds) == 0:
		return false
	case len(kinds) == 1:
		b.kind = kinds[0]
	default:
		b.kind = "ambiguous"
		// A module and a value of one name live in different namespaces.
		mods := 0
		for _, k := range kinds {
			if k == "mod" {
				mods++
			}
		}
		if mods == 1 && len(kinds) == 2 && (kinds[0] == "item" || kinds[1] == "item") {
			b.kind = "mod"
		}
	}
	return true
}

func containsNode(outer, n *rsNode) bool {
	for p := n; p != nil; p = p.parent {
		if p == outer {
			return true
		}
	}
	return false
}

// rustExtension hands each `mod` name and each use path's first segment to a
// replacement resolver. Code paths stay with the exact core's scope rules,
// which the resolver replaces, so a file with any such path reads unknown.
func rustExtension(ctx context.Context, repo repositoryFS, f *rsFile, resolver Resolver, out *result) {
	paths := false
	var visit func(n *rsNode)
	visit = func(n *rsNode) {
		switch n.typ {
		case "token_tree", "macro_definition":
			return
		case "mod_item":
			if n.kid("declaration_list") == nil {
				if id := n.kid("identifier"); id != nil {
					out.resolveExtension(ctx, resolver, ResolveRequest{Repo: repo, From: out.Path, Raw: rustName(id, f.src), Kind: KindImport, Line: n.line})
				}
				return
			}
		case "use_declaration":
			for _, leaf := range useLeaves(n, f.src) {
				if !leaf.ok || len(leaf.segs) == 0 {
					out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: n.line, DecidableBy: []DecidableBy{DecideToolchain}})
					continue
				}
				out.resolveExtension(ctx, resolver, ResolveRequest{Repo: repo, From: out.Path, Raw: leaf.segs[0].name, Kind: KindImport, Line: n.line})
			}
			return
		case "scoped_identifier", "scoped_type_identifier":
			paths = true
			return
		}
		for _, k := range n.kids {
			visit(k)
		}
	}
	visit(f.root)
	if paths {
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, DecidableBy: []DecidableBy{DecideToolchain}})
	}
}
