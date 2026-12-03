package deps

import (
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// The Rust reader (LX-14). It carries the exact core only: rules true by
// construction over the written forms. Everything else reads unknown. Rust
// stays unmeasured until a reading passes its bars, so no init sets an
// admission here.

const (
	rustMaxModuleFiles = 512 // module files one read may parse
	rustMaxDepth       = 64
)

var (
	// E8: the closed expression-macro list.
	rustListedMacros = rustSet("println", "print", "eprintln", "eprint", "format", "write", "writeln", "assert",
		"assert_eq", "assert_ne", "debug_assert", "debug_assert_eq", "debug_assert_ne", "vec", "panic", "unreachable",
		"todo", "unimplemented", "matches", "dbg")
	// E8: the closed attribute list, and the derive list.
	rustListedAttributes = rustSet("allow", "warn", "deny", "forbid", "doc", "cfg", "inline", "must_use", "repr", "test",
		"non_exhaustive", "deprecated", "cold", "track_caller", "no_mangle", "expect")
	rustListedDerives = rustSet("Debug", "Clone", "Copy", "PartialEq", "Eq", "PartialOrd", "Ord", "Hash", "Default")
	// The primitive types: a first segment naming one, unbound, is the type.
	rustPrimitives = rustSet("bool", "char", "str", "u8", "u16", "u32", "u64", "u128", "usize", "i8", "i16", "i32",
		"i64", "i128", "isize", "f32", "f64")
	// E4(a): the std prelude by edition (rust_2018, rust_2021, rust_2024).
	rustPrelude2018 = rustSet("Copy", "Send", "Sized", "Sync", "Unpin", "Drop", "Fn", "FnMut", "FnOnce", "drop", "Box",
		"ToOwned", "Clone", "PartialEq", "PartialOrd", "Eq", "Ord", "AsRef", "AsMut", "Into", "From", "Default",
		"Iterator", "Extend", "IntoIterator", "DoubleEndedIterator", "ExactSizeIterator", "Option", "Some", "None",
		"Result", "Ok", "Err", "String", "ToString", "Vec")
	rustPrelude2021 = rustSet("TryFrom", "TryInto", "FromIterator")
	rustPrelude2024 = rustSet("Future", "IntoFuture")

	rustMacroUse = regexp.MustCompile(`#\s*!?\s*\[\s*macro_use\b`)
	rustPathAttr = regexp.MustCompile(`#\s*!?\s*\[\s*path\b`)
	rustInclude  = regexp.MustCompile(`\binclude(?:_str|_bytes)?\s*!`)
	// An `extern crate` renamed to a sysroot crate's name (D1).
	rustSysrootRename = regexp.MustCompile(`\bextern\s+crate\s+(?:r#)?[A-Za-z_][A-Za-z0-9_]*\s+as\s+(?:r#)?(?:std|core|alloc|proc_macro|test)\b`)
	rustMacroRules    = regexp.MustCompile(`macro_rules\s*!\s*(?:r#)?([A-Za-z_][A-Za-z0-9_]*)`)
	rustUseOfListed   = regexp.MustCompile(`\b(?:use|extern\s+crate)\b[^;]*\b(?:` + strings.Join(rustSortedKeys(rustListedMacros), "|") + `)\b`)
	rustNestedMacro   = regexp.MustCompile(`(?:r#)?([A-Za-z_][A-Za-z0-9_]*)\s*!\s*[\(\[\{]`)
	errRustTooLarge   = errors.New("rust module tree over its bound")
)

const rustQuery = `
(_) @n
[(ERROR) (MISSING)] @error
`

func rustSet(xs ...string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

func rustSortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func rustPreludeName(edition, name string) bool {
	return rustPrelude2018[name] || (edition >= "2021" && rustPrelude2021[name]) || (edition >= "2024" && rustPrelude2024[name])
}

// rsNode is a named syntax node rebuilt from a whole-tree capture.
type rsNode struct {
	typ        string
	start, end uint32
	line       int
	parent     *rsNode
	kids       []*rsNode
}

func (n *rsNode) text(src []byte) string {
	if n.end < n.start || int(n.end) > len(src) {
		return ""
	}
	return string(src[n.start:n.end])
}

func (n *rsNode) kid(typ string) *rsNode {
	for _, k := range n.kids {
		if k.typ == typ {
			return k
		}
	}
	return nil
}

func rustName(n *rsNode, src []byte) string { return strings.TrimPrefix(n.text(src), "r#") }

// rsFile is one parsed module file.
type rsFile struct {
	path     string
	src      []byte
	root     *rsNode
	parseErr bool
}

func rustParse(ctx context.Context, name string, src []byte) (*rsFile, error) {
	lease, err := tsengine.AcquireParser(ctx, "dependency-rust", "rust", "tree_sitter_rust")
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached("dependency-rust").(*tsengine.Query)
	if !ok {
		query, err = parser.CompileQuery(rustQuery)
		if err != nil {
			return nil, err
		}
		query.CaptureNodeTypes()
		parser.SetCached("dependency-rust", query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return nil, err
	}
	defer tree.Close()
	matches, err := query.Run(tree)
	if err != nil {
		return nil, err
	}
	f := &rsFile{path: name, src: src}
	nodes := make([]*rsNode, 0, len(matches))
	for _, m := range matches {
		c := m.Captures[0]
		if c.Name == "error" {
			f.parseErr = true
			continue
		}
		nodes = append(nodes, &rsNode{typ: c.Type, start: c.Node.StartByte, end: c.Node.EndByte, line: c.Node.Line()})
	}
	// Document order, outer before inner; ties keep the engine's order.
	slices.SortStableFunc(nodes, func(a, b *rsNode) int {
		if a.start != b.start {
			return int(int64(a.start) - int64(b.start))
		}
		return int(int64(b.end) - int64(a.end))
	})
	root := &rsNode{typ: "", end: ^uint32(0)}
	stack := []*rsNode{root}
	for _, n := range nodes {
		for {
			top := stack[len(stack)-1]
			if n.start >= top.start && n.end <= top.end && (top == root || n.start < top.end || n.start == top.start) {
				break
			}
			stack = stack[:len(stack)-1]
		}
		top := stack[len(stack)-1]
		n.parent = top
		top.kids = append(top.kids, n)
		stack = append(stack, n)
	}
	if len(root.kids) != 1 || root.kids[0].typ != "source_file" {
		f.parseErr = true
		f.root = &rsNode{typ: "source_file"}
		return f, nil
	}
	f.root = root.kids[0]
	f.root.parent = nil
	return f, nil
}

// rsModule names a module: a file and the inline modules within it.
type rsModule struct {
	file   string
	inline string // slash-joined inline module names, "" for the file module
}

// rsContext places the file being read in one crate.
type rsContext struct {
	root    string   // crate root file
	isLib   bool     // the root is the package's lib root
	chain   []string // module files from the root to the file
	pkg     *cargoPackage
	ws      *cargoWorkspace
	edition string
}

type rustRead struct {
	ctx      context.Context
	repo     repositoryFS
	out      *result
	files    map[string]*rsFile
	parsed   int
	pkg      *cargoPackage
	ws       *cargoWorkspace
	rebound  bool // E8: a listed macro name is rebound in the package
	renamed  bool // D1: the package renames an extern crate to a sysroot crate's name
	pathAttr bool // the package has #[path], include!, include_str! or include_bytes!: module ownership is open
	cx       *rsContext
	self     *rsFile
	resolved map[*rsNode]rsTarget
	active   map[*rsNode]bool
}

func (r *rustRead) unknown(code UnknownCode, raw string, line int, by ...DecidableBy) {
	if len(by) == 0 {
		by = []DecidableBy{DecideToolchain}
	}
	r.out.addUnknown(Unknown{Code: code, Raw: raw, Line: line, DecidableBy: by})
}

func (r *rustRead) parse(name string) (*rsFile, error) {
	if f, ok := r.files[name]; ok {
		return f, nil
	}
	if r.parsed >= rustMaxModuleFiles {
		return nil, errRustTooLarge
	}
	r.parsed++
	src, code := readSource(r.repo, name)
	if code != "" {
		return nil, errRustTooLarge
	}
	if !utf8.Valid(src) {
		return nil, errRustTooLarge
	}
	f, err := rustParse(r.ctx, name, src)
	if err != nil {
		return nil, err
	}
	r.files[name] = f
	return f, nil
}

func readRustDependencies(ctx context.Context, repo repositoryFS, src []byte, resolver Resolver, out *result) {
	if !utf8.Valid(src) {
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, DecidableBy: []DecidableBy{DecideToolchain}})
		return
	}
	self, err := rustParse(ctx, out.Path, src)
	if err != nil {
		code := UnknownParseError
		var budget *tsengine.BudgetError
		if errors.As(err, &budget) {
			code = UnknownReadLimit
		}
		out.addUnknown(Unknown{Code: code, DecidableBy: []DecidableBy{DecideToolchain}})
		return
	}
	if self.parseErr {
		out.addUnknown(Unknown{Code: UnknownParseError, DecidableBy: []DecidableBy{DecideToolchain}})
		return
	}
	if resolver != nil {
		// A replacement resolver receives every `mod`, `use` and path head.
		rustExtension(ctx, repo, self, resolver, out)
		return
	}
	r := &rustRead{ctx: ctx, repo: repo, out: out, files: map[string]*rsFile{out.Path: self}, self: self,
		resolved: map[*rsNode]rsTarget{}, active: map[*rsNode]bool{}}
	if !r.setup() {
		return
	}
	r.readFile()
}

// setup reads the package, the workspace and the file's place in its crate
// (E1, E6). It reports and returns false when the file's crate is not plain.
func (r *rustRead) setup() bool {
	dir, manifest, code := rustFindPackage(r.repo, path.Dir(r.out.Path))
	if code != "" {
		r.unknown(code, "Cargo.toml", 0, DecideConfigFile)
		return false
	}
	r.pkg = rustLoadPackage(r.repo, dir, manifest)
	if r.pkg.gap || !r.pkg.editionOK && !r.pkg.inherited {
		r.unknown(UnknownUnsupportedConstruct, "Cargo.toml", 0, DecideConfigFile)
		return false
	}
	r.ws = rustLoadWorkspace(r.repo, r.pkg, manifest)
	if r.ws.gap {
		r.unknown(UnknownUnsupportedConstruct, "Cargo.toml", 0, DecideConfigFile)
		return false
	}
	if r.pkg.inherited {
		// The root that lists this package in its literal members (or the
		// package's own [workspace]) supplies a literal edition, or the
		// package reads unknown.
		if r.ws.edition == "" {
			r.unknown(UnknownUnsupportedConstruct, "Cargo.toml", 0, DecideConfigFile)
			return false
		}
		r.pkg.edition, r.pkg.editionOK = r.ws.edition, true
	}
	if !r.scanPackage() {
		r.unknown(UnknownReadLimit, "", 0, DecideObservation)
		return false
	}
	if r.pathAttr {
		r.unknown(UnknownUnsupportedConstruct, "", 0)
		return false
	}
	contexts, ok := r.contexts(r.out.Path, 0)
	if !ok || len(contexts) != 1 {
		r.unknown(UnknownUnsupportedConstruct, "", 0)
		return false
	}
	if r.pkg.ownEdition[contexts[0].root] {
		// The target sets its own edition (round 2 A4): not read.
		r.unknown(UnknownUnsupportedConstruct, "Cargo.toml", 0, DecideConfigFile)
		return false
	}
	r.cx = &contexts[0]
	r.cx.pkg, r.cx.ws, r.cx.edition = r.pkg, r.ws, r.pkg.edition
	r.cx.isLib = r.cx.root == r.pkg.libRoot
	return true
}

// scanPackage reads every .rs file under the package directory as bytes for
// the package-wide conditions of E2 and E8. A match in a comment or string
// is read as a match: it can only add an unknown.
func (r *rustRead) scanPackage() bool {
	budget := 4 * rustMaxModuleFiles
	var walk func(dir string, depth int) bool
	walk = func(dir string, depth int) bool {
		if depth > rustMaxDepth {
			return false
		}
		entries, code := packageEntries(r.repo, dir)
		if code != "" {
			return false
		}
		for _, e := range entries {
			name := path.Join(dir, e.Name())
			if dir == "." {
				name = e.Name()
			}
			switch {
			case e.IsDir():
				if e.Name() == "target" || e.Name() == ".git" {
					continue
				}
				if name != r.pkg.dir && rustExists(r.repo, path.Join(name, "Cargo.toml")) {
					continue // another package
				}
				if !walk(name, depth+1) {
					return false
				}
			case e.Type().IsRegular() && strings.HasSuffix(e.Name(), ".rs"):
				if budget--; budget < 0 {
					return false
				}
				src, code := readSource(r.repo, name)
				if code != "" {
					return false
				}
				if rustMacroUse.Match(src) || rustUseOfListed.Match(src) {
					r.rebound = true
				}
				for _, m := range rustMacroRules.FindAllSubmatch(src, -1) {
					if rustListedMacros[string(m[1])] {
						r.rebound = true
					}
				}
				if rustSysrootRename.Match(src) {
					r.renamed = true
				}
				if rustPathAttr.Match(src) || rustInclude.Match(src) {
					r.pathAttr = true
				}
			case e.Type()&0o170000 != 0 || !e.Type().IsRegular():
				// Symlinks and other entries are not followed (T7).
			}
		}
		return true
	}
	return walk(r.pkg.dir, 0)
}

// ownedDir is the directory a module file owns (E2): a crate root or a mod.rs
// owns its own directory, any other file the directory named for its stem.
func (r *rustRead) ownedDir(file string) string {
	if path.Base(file) == "mod.rs" || r.pkg.roots[file] {
		return path.Dir(file)
	}
	return strings.TrimSuffix(file, ".rs")
}

// rsModDecl is one `mod` item found in a module scope.
type rsModDecl struct {
	node   *rsNode
	inline bool // has a body
	plain  bool // no attribute other than cfg
}

// scopeMods lists the `mod` items declared directly in a module scope node
// (source_file or an inline module's declaration_list).
func scopeMods(scope *rsNode, src []byte) map[string][]rsModDecl {
	mods := map[string][]rsModDecl{}
	for i, k := range scope.kids {
		if k.typ != "mod_item" {
			continue
		}
		id := k.kid("identifier")
		if id == nil {
			continue
		}
		d := rsModDecl{node: k, inline: k.kid("declaration_list") != nil, plain: true}
		for j := i - 1; j >= 0; j-- {
			s := scope.kids[j]
			if s.typ == "line_comment" || s.typ == "block_comment" {
				continue
			}
			if s.typ != "attribute_item" {
				break
			}
			if a := s.kid("attribute"); a == nil || rustAttrName(a, src) != "cfg" {
				d.plain = false
			}
		}
		name := rustName(id, src)
		mods[name] = append(mods[name], d)
	}
	return mods
}

func rustAttrName(a *rsNode, src []byte) string {
	if len(a.kids) == 0 || a.kids[0].typ != "identifier" {
		return ""
	}
	return rustName(a.kids[0], src)
}

// childFile resolves a plain bodiless `mod name` declared at the top level of
// file (E2). It returns "" when the child is not exactly one file.
func (r *rustRead) childFile(file, name string) string {
	dir := r.ownedDir(file)
	flat, nested := path.Join(dir, name+".rs"), path.Join(dir, name, "mod.rs")
	fe, ne := rustExists(r.repo, flat), rustExists(r.repo, nested)
	switch {
	case fe && !ne:
		return flat
	case ne && !fe:
		return nested
	}
	return ""
}

// contexts finds every crate that loads file through plain file modules.
func (r *rustRead) contexts(file string, depth int) ([]rsContext, bool) {
	if depth > rustMaxDepth {
		return nil, false
	}
	var out []rsContext
	if r.pkg.roots[file] {
		out = append(out, rsContext{root: file, chain: []string{file}})
	}
	var name, owner string
	if path.Base(file) == "mod.rs" {
		name, owner = path.Base(path.Dir(file)), path.Dir(path.Dir(file))
	} else {
		name, owner = strings.TrimSuffix(path.Base(file), ".rs"), path.Dir(file)
	}
	var parents []string
	if owner != "." || path.Dir(file) != "." {
		parents = append(parents, path.Join(owner, "mod.rs"))
		if owner != "." {
			parents = append(parents, owner+".rs")
		}
	}
	for root := range r.pkg.roots {
		if path.Dir(root) == owner && path.Base(root) != "mod.rs" {
			parents = append(parents, root)
		}
	}
	slices.Sort(parents)
	parents = slices.Compact(parents)
	for _, p := range parents {
		if p == file || !rustExists(r.repo, p) || !strings.HasPrefix(p, r.pkg.dir+"/") && r.pkg.dir != "." {
			continue
		}
		if r.ownedDir(p) != owner {
			continue
		}
		pf, err := r.parse(p)
		if err != nil {
			return nil, false
		}
		if pf.parseErr {
			return nil, false
		}
		decls := scopeMods(pf.root, pf.src)[name]
		if len(decls) == 0 {
			continue
		}
		if len(decls) != 1 || decls[0].inline || !decls[0].plain {
			return nil, false
		}
		if r.childFile(p, name) != file {
			continue
		}
		up, ok := r.contexts(p, depth+1)
		if !ok {
			return nil, false
		}
		for _, c := range up {
			c.chain = append(slices.Clone(c.chain), file)
			out = append(out, c)
		}
	}
	return out, true
}

// readFile reads every construct of the file being read.
func (r *rustRead) readFile() {
	f := r.self
	src := f.src
	// E7: the build script of a target root.
	if r.pkg.roots[f.path] {
		switch r.pkg.build {
		case "default":
			r.edge(Edge{Kind: KindBuildInput, Raw: "build.rs", To: path.Join(r.pkg.dir, "build.rs"),
				Resolution: ResolvedFile}, 0)
		case "gap":
			r.unknown(UnknownUnsupportedConstruct, "build", 0, DecideConfigFile)
		}
	}
	chain := map[*rsNode]bool{}
	var visit func(n *rsNode, module string)
	visit = func(n *rsNode, module string) {
		switch n.typ {
		case "macro_definition":
			return
		case "extern_crate_declaration":
			r.unknown(UnknownUnsupportedConstruct, "", n.line)
			return
		case "attribute_item", "inner_attribute_item":
			r.attribute(n)
			return
		case "macro_invocation":
			r.macro(n)
			return
		case "token_tree":
			return
		case "mod_item":
			id := n.kid("identifier")
			if id == nil {
				r.unknown(UnknownUnsupportedConstruct, "", n.line)
				return
			}
			name := rustName(id, src)
			if body := n.kid("declaration_list"); body != nil {
				inner := name
				if module != "" {
					inner = module + "/" + name
				}
				for _, k := range n.kids {
					visit(k, inner)
				}
				return
			}
			r.modItem(n, name, module)
			return
		case "use_declaration":
			r.useDecl(n, module)
			return
		case "scoped_identifier", "scoped_type_identifier", "generic_type_with_turbofish":
			if !chain[n] {
				chainNodes(n, chain)
				r.path(n, module)
			}
		}
		for _, k := range n.kids {
			visit(k, module)
		}
	}
	for _, k := range f.root.kids {
		visit(k, "")
	}
}

func (r *rustRead) attribute(n *rsNode) {
	if !rustAttrListed(n, r.self.src) {
		r.unknown(UnknownUnsupportedConstruct, "", n.line)
	}
}

// rustAttrListed reports whether the attribute item n is one the closed lists
// decide: a single identifier head with no `::` and no macro in its value,
// naming a listed attribute or deriving only listed derives. Anything else
// may be a procedural macro that writes items, so it is not listed.
func rustAttrListed(n *rsNode, src []byte) bool {
	a := n.kid("attribute")
	if a == nil {
		return false
	}
	code := rustCodeText(a, src)
	// A macro in an attribute value (`#![doc = include_str!(..)]`) can pull in
	// a file or expand to anything: unknown (round 2 A1).
	if strings.Contains(code, "::") || rustHasKind(a, "macro_invocation") || rustNestedMacro.MatchString(code) ||
		len(a.kids) == 0 || a.kids[0].typ != "identifier" {
		return false
	}
	name := rustAttrName(a, src)
	if name == "derive" {
		args := a.kid("token_tree")
		if args == nil {
			return false
		}
		inner := strings.TrimSpace(rustCodeText(args, src))
		inner = strings.TrimSuffix(strings.TrimPrefix(inner, "("), ")")
		for _, d := range strings.Split(inner, ",") {
			if d = strings.TrimSpace(d); d != "" && !rustListedDerives[d] {
				return false
			}
		}
		return true
	}
	return rustListedAttributes[name]
}

// rustHasKind reports whether n or a node under it has type typ.
func rustHasKind(n *rsNode, typ string) bool {
	if n.typ == typ {
		return true
	}
	for _, k := range n.kids {
		if rustHasKind(k, typ) {
			return true
		}
	}
	return false
}

// rustCodeText is n's text with string, character and comment bytes blanked.
func rustCodeText(n *rsNode, src []byte) string {
	b := []byte(n.text(src))
	var blank func(k *rsNode)
	blank = func(k *rsNode) {
		switch k.typ {
		case "string_literal", "raw_string_literal", "char_literal", "line_comment", "block_comment":
			for i := k.start; i < k.end && i >= n.start && int(i-n.start) < len(b); i++ {
				b[i-n.start] = ' '
			}
			return
		}
		for _, c := range k.kids {
			blank(c)
		}
	}
	blank(n)
	return string(b)
}

func (r *rustRead) macro(n *rsNode) {
	src := r.self.src
	if len(n.kids) == 0 || n.kids[0].typ != "identifier" {
		r.unknown(UnknownUnsupportedConstruct, "", n.line)
		return
	}
	name := rustName(n.kids[0], src)
	parent := ""
	if n.parent != nil {
		parent = n.parent.typ
	}
	if !rustListedMacros[name] || r.rebound || parent == "source_file" || parent == "declaration_list" {
		r.unknown(UnknownUnsupportedConstruct, "", n.line)
		return
	}
	if tt := n.kid("token_tree"); tt != nil {
		text := rustCodeText(tt, src)
		if strings.Contains(text, "::") {
			r.unknown(UnknownUnsupportedConstruct, "", n.line)
			return
		}
		for _, m := range rustNestedMacro.FindAllStringSubmatch(text, -1) {
			if !rustListedMacros[m[1]] {
				r.unknown(UnknownUnsupportedConstruct, "", n.line)
				return
			}
		}
	}
}

// modItem reads a bodiless `mod` (E2). Only a plain item declared directly in
// the file gives an edge.
func (r *rustRead) modItem(n *rsNode, name, module string) {
	scope := n.parent
	decls := scopeMods(scope, r.self.src)[name]
	if module != "" || n.parent.typ != "source_file" || len(decls) != 1 || !decls[0].plain {
		r.unknown(UnknownUnsupportedConstruct, name, n.line)
		return
	}
	child := r.childFile(r.self.path, name)
	if child == "" {
		r.unknown(UnknownUnsupportedConstruct, name, n.line)
		return
	}
	r.edge(Edge{Kind: KindImport, Raw: name, To: child, Resolution: ResolvedFile}, n.line)
}

func (r *rustRead) edge(e Edge, line int) {
	e.Line = line
	e.Provenance = ProvenanceBuiltin
	r.out.addEdge(e)
}
