// tsrefs.go — F-D reference edges (LB-F74, LB-F75; docs/design/
// language-breadth.md §6). TSExtractor.ExtractFileSpecs reads, in one parse,
// everything the file resolver (internal/fusion.ResolveFileEdges) takes from
// one file: its import specs (ExtractImports' own), the names it references
// outside a call's own text (a type annotation, `new X`, a superclass, a bare
// or qualified identifier) and the modules it re-exports. References and
// exports come from the dialect's references query (manifest
// queries.references), compiled and run apart from the tags query, so
// Extract's matches, and every symbol and call it yields, are unchanged.
//
// The capture vocabulary, for any references.scm:
//
//   - @ref.name: a referenced name, the node's text read as a name path
//     (whitespace and generic arguments dropped; segments joined by ".",
//     "::" or "\"; a leading "::" or "\" kept as written); a text that is no
//     name path (a call's result, a subscript) is not a reference;
//   - @ref.head with @ref.member: a qualified reference composed as
//     head.member, for a grammar that keeps the two apart (Java's
//     `Util.call()`, Dart's `p.Thing()`); the member is no reference of its
//     own;
//   - @ref.not: a node no @ref.name capture may read as a reference (a
//     member's name after a ".", an argument's label, the last segment of a
//     scoped path), so a broad pattern (every identifier) stays precise;
//   - @ref.scope with @ref.local: a scope (Python's function or lambda) and
//     a name bound in it (a parameter, a local's target); a name its
//     innermost scope or any scope around that binds is local wherever it is
//     written in them, so a @ref.name whose head it is is none;
//   - @export.stmt, @export.module: a re-export of module; with one or more
//     @export.name (each optionally @export.alias) the statement re-exports
//     those names, with @export.hide every name but those, with
//     @export.namespace the module as one name (not followed), and with
//     none of them every name (TypeScript's `export * from`, Dart's
//     `export 'src/x.dart';`);
//   - @export.prefix (optional, with @export.module): the module path of an
//     enclosing group (Rust's `pub use crate::{searcher::{A}}`), joined to the
//     module with "::";
//   - @export.default: a name the file itself exports as its default
//     (`export default X`, `module.exports = X`), an ExportSpec with no
//     Module, As "default".
//
// A reference is kept only where the resolver could bind it: its head names
// an import's local binding, or — in a file whose imports bring unnamed names
// into scope (a wildcard import, an include/require/Swift import, a package or
// namespace the language makes visible unqualified) — it starts with an upper
// case letter (a type, class, or constant). A name written at a definition's
// own @name, or inside an import statement, is never a reference. The rest
// (locals, parameters, members) never reaches the store.
package extractor

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// RefSpec is one name a file references outside a call's own text, and the
// lines (1-based, ascending, distinct) it is written on.
type RefSpec struct {
	Name  string `json:"n"`
	Lines []int  `json:"l"`
}

// ExportSpec is one re-export a file makes (LB-F75): the names of Module
// visible through this file as if it defined them.
type ExportSpec struct {
	// Module is the re-exported module spec, as an import of it is written;
	// "" for a name of the file's own (a default export).
	Module string `json:"m"`
	// Name is one re-exported name as Module defines it; "" re-exports every
	// name but Hide.
	Name string `json:"n,omitempty"`
	// As is the name Name is exported under, when it is renamed.
	As   string   `json:"a,omitempty"`
	Hide []string `json:"h,omitempty"`
	Line int      `json:"l"`
}

// FileSpecs is everything the file resolver reads from one file, stored as
// the file's file_imports row (internal/fusion owns the row).
type FileSpecs struct {
	Imports []ImportSpec `json:"imports"`
	Refs    []RefSpec    `json:"refs,omitempty"`
	Exports []ExportSpec `json:"exports,omitempty"`
}

// maxRefNames and maxRefLines bound one file's references (a generated or
// pathological file is gated before it gets here; these keep the stored row
// bounded regardless): the first names in sorted order, the first lines of
// each.
const (
	maxRefNames = 4096
	maxRefLines = 256
)

// ExtractFileSpecs parses relPath once and returns its imports (what
// ExtractImports returns), its references and its re-exports (the dialect's
// references query; none when the manifest names no such query).
func (e *TSExtractor) ExtractFileSpecs(relPath string, src []byte) (FileSpecs, error) {
	variant := e.variantFor(relPath, src)

	e.mu.Lock()
	defer e.mu.Unlock()

	if variant.rules.injectionHost {
		return e.hostedFileSpecsLocked(variant, relPath, src) // F2: its injected ranges' specs are the file's (tsextract_host.go)
	}
	l, q, err := e.leaseFor(context.Background(), variant)
	if err != nil {
		return FileSpecs{}, err
	}
	defer l.Release() // a no-op after noteFault's Discard
	e.countParse()
	tree, err := l.Parser().Parse(src)
	if err != nil {
		e.noteFault(l)
		return FileSpecs{}, fmt.Errorf("tsextract[%s] %s: parse: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
	}
	defer tree.Close()

	matches, err := q.Run(tree)
	if err != nil {
		e.noteFault(l)
		return FileSpecs{}, fmt.Errorf("tsextract[%s] %s: query: %w: %w", e.spec.name, relPath, err, ErrTSEngineFault)
	}
	return e.fileSpecsLocked(l, tree, variant.rules, relPath, src, matches)
}

// fileSpecsLocked is ExtractFileSpecs after its parse and tags query: the
// imports from the tags matches, then the references query over tree. It is
// shared with ExtractWithFileSpecs, which has the tree and matches already.
// Caller holds e.mu and l.
func (e *TSExtractor) fileSpecsLocked(l *tsengine.Lease, tree *tsengine.Tree, rules *tsDialectRules, relPath string, src []byte, matches []tsengine.Match) (FileSpecs, error) {
	out := FileSpecs{Imports: importSpecsFromCaptures(matches, src)}
	if rules.importStrategy == "global-name" {
		cutImportNames(out.Imports, rules.cutAt, func(s *ImportSpec) *ImportSpec { return s })
		out.Imports = distinctNamedImports(out.Imports, importSpecOf)
	}
	if rules.refsQuery == "" {
		return out, nil
	}
	p := l.Parser()
	rq, ok := p.Cached("refs").(*tsengine.Query)
	var err error
	if !ok {
		rq, err = p.CompileQuery(rules.refsQuery)
		if err != nil {
			return FileSpecs{}, fmt.Errorf("tsextract[%s]: compiling references of %s: %w", e.spec.name, rules.id, err)
		}
		p.SetCached("refs", rq)
	}
	rmatches, err := rq.Run(tree)
	if err != nil {
		e.noteFault(l)
		return FileSpecs{}, fmt.Errorf("tsextract[%s] %s: references query: %v: %w", e.spec.name, relPath, err, ErrTSEngineFault)
	}
	keep := refKeeper(out.Imports, rules)
	out.Refs = refSpecsFromCaptures(rmatches, src, definitionNames(matches), importRanges(matches), keep)
	if rules.preprocess == nil {
		// A dialect with a pre-parse step reads macros (C, C++, CUDA, HLSL,
		// Objective-C) or conditionals (C#): an unexpanded macro on the line
		// above a definition parses as the head of it (`NS_BEGIN` before a
		// function reads as its return type), so there a reference above a
		// name keeps the definition enclosing it.
		liftDeclarationRefs(out.Refs, definitionHeads(matches, src))
	}
	out.Exports = exportSpecsFromCaptures(rmatches, src)
	return out, nil
}

// distinctNamedImports keeps the first spec of each (kind, local name,
// exported name, module): under global-name every type reference is a spec
// whose name is its module, and a schema names one type many times; the
// strategy reads the name only, so the file's row keeps it once (LB-F580).
func distinctNamedImports[T any](xs []T, spec func(T) ImportSpec) []T {
	if len(xs) < 2 {
		return xs
	}
	type k struct {
		kind                  ImportKind
		local, exported, from string
	}
	seen := make(map[k]bool, len(xs))
	out := xs[:0]
	for _, x := range xs {
		s := spec(x)
		key := k{s.Kind, s.LocalName, s.ExportedName, s.Module}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, x)
	}
	return out
}

func importSpecOf(s ImportSpec) ImportSpec { return s }

// cutImportNames keeps, under global-name, only the text of a spec's names before the manifest's
// names.cut_at: a Conan requirement `zlib/1.3.1@user/chan` names the recipe `zlib` (LB-Q-conan), the
// same cut the tags query's own names take, so the spec binds the call it came from. A name that
// starts with the cut (no text before it) is kept whole. No-op for an empty cut.
func cutImportNames[T any](xs []T, cut string, spec func(*T) *ImportSpec) {
	if cut == "" {
		return
	}
	trim := func(s string) string {
		if i := strings.Index(s, cut); i > 0 {
			return s[:i]
		}
		return s
	}
	for i := range xs {
		s := spec(&xs[i])
		s.LocalName, s.ExportedName, s.Module = trim(s.LocalName), trim(s.ExportedName), trim(s.Module)
	}
}

// definitionNames is the byte range of every definition's own @name among
// the tags query's matches: a name written there declares, never references.
func definitionNames(matches []tsengine.Match) map[[2]uint32]bool {
	out := map[[2]uint32]bool{}
	for _, m := range matches {
		var name *tsengine.Node
		def := false
		for i := range m.Captures {
			c := &m.Captures[i]
			switch {
			case c.Name == "name":
				n := c.Node
				name = &n
			case strings.HasPrefix(c.Name, "definition."):
				def = true
			}
		}
		if def && name != nil {
			out[stmtKey(*name)] = true
		}
	}
	return out
}

// definitionHead is one definition among the tags query's matches: its
// node's line range and its own @name's line.
type definitionHead struct{ start, end, name int }

// definitionHeads is every definition whose @name sits below its node's
// first line (an annotation, a decorator or a return type written above the
// name), the innermost first.
func definitionHeads(matches []tsengine.Match, src []byte) []definitionHead {
	var out []definitionHead
	for _, m := range matches {
		var name, def *tsengine.Node
		for i := range m.Captures {
			c := &m.Captures[i]
			n := c.Node
			switch {
			case c.Name == "name":
				name = &n
			case strings.HasPrefix(c.Name, "definition."):
				def = &n
			}
		}
		if def != nil && name != nil && name.Line() > def.Line() {
			out = append(out, definitionHead{start: def.Line(), end: def.Line() + strings.Count(def.Text(src), "\n"), name: name.Line()})
		}
	}
	sort.SliceStable(out, func(a, b int) bool {
		return out[a].end-out[a].start < out[b].end-out[b].start
	})
	return out
}

// liftDeclarationRefs moves a reference written on a definition's own lines
// above its name (a Java annotation before a method, a return type on the
// line before the name: modifiers of that declaration, JLS 9.7.4) to the
// name's line, where the symbol starts, so the reference originates from the
// declaration it is part of rather than from the definition enclosing it.
// The innermost definition holding the line decides; a line in the body
// (at or below the name) stays.
func liftDeclarationRefs(refs []RefSpec, heads []definitionHead) {
	if len(heads) == 0 {
		return
	}
	for i := range refs {
		ls := refs[i].Lines
		moved := false
		for j, l := range ls {
			for _, h := range heads {
				if l >= h.start && l <= h.end {
					if l < h.name {
						ls[j], moved = h.name, true
					}
					break
				}
			}
		}
		if moved {
			sort.Ints(ls)
			refs[i].Lines = compactInts(ls)
		}
	}
}

// compactInts drops adjacent duplicates of a sorted slice.
func compactInts(xs []int) []int {
	out := xs[:0]
	for i, x := range xs {
		if i == 0 || x != xs[i-1] {
			out = append(out, x)
		}
	}
	return out
}

// importRanges is the byte range of every import statement among the tags
// query's matches (a capture named import.*stmt): a name written in an
// import binds, it never references.
func importRanges(matches []tsengine.Match) [][2]uint32 {
	var rs [][2]uint32
	for _, m := range matches {
		for _, c := range m.Captures {
			if strings.HasPrefix(c.Name, "import.") && strings.HasSuffix(c.Name, "stmt") {
				rs = append(rs, stmtKey(c.Node))
			}
		}
	}
	return rs
}

// mergeRanges sorts byte ranges by start and merges overlapping ones.
func mergeRanges(rs [][2]uint32) [][2]uint32 {
	sort.Slice(rs, func(i, j int) bool { return rs[i][0] < rs[j][0] })
	var out [][2]uint32
	for _, r := range rs {
		if n := len(out); n > 0 && r[0] < out[n-1][1] {
			out[n-1][1] = max(out[n-1][1], r[1])
			continue
		}
		out = append(out, r)
	}
	return out
}

// inRanges reports whether n starts inside one of ranges (merged, sorted).
func inRanges(ranges [][2]uint32, n tsengine.Node) bool {
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i][0] > n.StartByte })
	return i > 0 && n.StartByte < ranges[i-1][1]
}

// refKeeper is the filter described in the package doc: a reference whose
// head an import binds, or, where unnamed names are in scope, one starting
// with an upper case letter.
func refKeeper(imports []ImportSpec, rules *tsDialectRules) func(head string) bool {
	bound := map[string]bool{}
	upper := rules.packageStrategy == "capture"
	// include-path (C, C++; LB-F196): a #include brings a header's names into
	// scope unnamed and a C type is lower case (uv_loop_t), so the dialect's
	// references query is the filter, not the case of the head.
	all := rules.keepAllRefs || rules.importStrategy == "include-path"
	switch rules.importStrategy {
	case "include-path", "file-symbol", "swift-module":
		upper = true
	}
	for _, s := range imports {
		if s.Kind == ImportWildcard {
			upper = true
		}
		if s.LocalName != "" && s.LocalName != "*" {
			bound[s.LocalName] = true
			bound[refHead(s.LocalName)] = true
		}
	}
	return func(head string) bool {
		if bound[head] || all {
			return true
		}
		if !upper {
			return false
		}
		r, _ := utf8.DecodeRuneInString(head)
		return unicode.IsUpper(r)
	}
}

// refSpecsFromCaptures reads the @ref.* captures (package doc), grouped by
// name, sorted by name, each name's lines ascending and distinct. A node a
// match captures as @ref.member or @ref.not is never a reference of its own
// (a member's name, an argument's label), and neither is one inside an
// import or a re-export statement (stmts: the tags query's import
// statements; the @export.stmt captures are added here).
func refSpecsFromCaptures(matches []tsengine.Match, src []byte, defNames map[[2]uint32]bool, stmts [][2]uint32, keep func(string) bool) []RefSpec {
	not := map[[2]uint32]bool{}
	for _, m := range matches {
		for _, c := range m.Captures {
			switch c.Name {
			case "ref.member", "ref.not":
				not[stmtKey(c.Node)] = true
			case "export.stmt":
				stmts = append(stmts, stmtKey(c.Node))
			}
		}
	}
	stmts = mergeRanges(stmts)
	shadowed := localShadows(matches, src)
	skip := func(n tsengine.Node) bool {
		k := stmtKey(n)
		return defNames[k] || not[k] || inRanges(stmts, n)
	}
	lines := map[string]map[int]bool{}
	add := func(name string, line int) {
		if name == "" || !keep(refHead(name)) {
			return
		}
		ls := lines[name]
		if ls == nil {
			ls = map[int]bool{}
			lines[name] = ls
		}
		ls[line] = true
	}
	for _, m := range matches {
		var name, head, member *tsengine.Node
		for i := range m.Captures {
			c := &m.Captures[i]
			n := c.Node
			switch c.Name {
			case "ref.name":
				name = &n
			case "ref.head":
				head = &n
			case "ref.member":
				member = &n
			}
		}
		switch {
		case head != nil && member != nil:
			if defNames[stmtKey(*head)] || inRanges(stmts, *head) {
				continue
			}
			h, ok1 := refPath(head.Text(src))
			mb, ok2 := refPath(member.Text(src))
			if ok1 && ok2 && !strings.HasPrefix(mb, "::") && !strings.HasPrefix(mb, `\`) {
				add(h+"."+mb, head.Line())
			}
		case name != nil:
			if skip(*name) {
				continue
			}
			if p, ok := refPath(name.Text(src)); ok && !shadowed(*name, refHead(p)) {
				add(p, name.Line())
			}
		}
	}
	if len(lines) == 0 {
		return nil
	}
	names := make([]string, 0, len(lines))
	for n := range lines {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) > maxRefNames {
		names = names[:maxRefNames]
	}
	out := make([]RefSpec, 0, len(names))
	for _, n := range names {
		ls := make([]int, 0, len(lines[n]))
		for l := range lines[n] {
			ls = append(ls, l)
		}
		sort.Ints(ls)
		if len(ls) > maxRefLines {
			ls = ls[:maxRefLines]
		}
		out = append(out, RefSpec{Name: n, Lines: ls})
	}
	return out
}

// localShadows reads the @ref.scope and @ref.local captures: each local
// binds its name in its innermost scope. The result reports whether a node
// lies in a scope that binds head (its innermost or any around it).
func localShadows(matches []tsengine.Match, src []byte) func(n tsengine.Node, head string) bool {
	var scopes [][2]uint32
	var locals []tsengine.Node
	for _, m := range matches {
		for _, c := range m.Captures {
			switch c.Name {
			case "ref.scope":
				scopes = append(scopes, stmtKey(c.Node))
			case "ref.local":
				locals = append(locals, c.Node)
			}
		}
	}
	if len(scopes) == 0 || len(locals) == 0 {
		return func(tsengine.Node, string) bool { return false }
	}
	within := func(s [2]uint32, n tsengine.Node) bool { return n.StartByte >= s[0] && n.EndByte <= s[1] }
	bound := map[[2]uint32]map[string]bool{}
	for _, l := range locals {
		best := -1
		for i, s := range scopes {
			if within(s, l) && (best < 0 || s[1]-s[0] < scopes[best][1]-scopes[best][0]) {
				best = i
			}
		}
		if best < 0 {
			continue
		}
		k := scopes[best]
		if bound[k] == nil {
			bound[k] = map[string]bool{}
		}
		bound[k][l.Text(src)] = true
	}
	return func(n tsengine.Node, head string) bool {
		for k, names := range bound {
			if names[head] && within(k, n) {
				return true
			}
		}
		return false
	}
}

// refPath reads text as a name path: whitespace and every <...> group
// (generic arguments) dropped, then one or more identifiers joined by ".",
// "::" or "\", with an optional leading "::", "\" or "." (an absolute path).
// ok is false for anything else.
func refPath(text string) (string, bool) {
	var b strings.Builder
	depth := 0
	for _, r := range text {
		switch {
		case r == '<':
			depth++
		case r == '>':
			if depth == 0 {
				return "", false
			}
			depth--
		case depth > 0, unicode.IsSpace(r):
		default:
			b.WriteRune(r)
		}
	}
	if depth != 0 {
		return "", false
	}
	s := b.String()
	rest := s
	switch {
	case strings.HasPrefix(rest, "::"):
		rest = rest[2:]
	case strings.HasPrefix(rest, `\`), strings.HasPrefix(rest, "."):
		rest = rest[1:]
	}
	if rest == "" {
		return "", false
	}
	for rest != "" {
		i := 0
		for i < len(rest) {
			r, w := utf8.DecodeRuneInString(rest[i:])
			if !(r == '_' || r == '$' || unicode.IsLetter(r) || (i > 0 && unicode.IsDigit(r))) {
				break
			}
			i += w
		}
		if i == 0 {
			return "", false
		}
		rest = rest[i:]
		switch {
		case rest == "":
		case strings.HasPrefix(rest, "::") && len(rest) > 2:
			rest = rest[2:]
		case (rest[0] == '.' || rest[0] == '\\') && len(rest) > 1:
			rest = rest[1:]
		default:
			return "", false
		}
	}
	return s, true
}

// refHead is a name path's first identifier.
func refHead(name string) string {
	name = strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(name, "::"), `\`), ".")
	if i := strings.IndexAny(name, `.:\`); i >= 0 {
		return name[:i]
	}
	return name
}

// exportSpecsFromCaptures reads the @export.* captures (package doc), one
// statement at a time in source order.
func exportSpecsFromCaptures(matches []tsengine.Match, src []byte) []ExportSpec {
	type stmt struct {
		module    string
		line      int
		names     [][2]string // (name, alias)
		hide      []string
		namespace bool
	}
	// One statement may re-export several modules (a nested group), so a
	// statement is keyed by its span and the module it names.
	type skey struct {
		span   [2]uint32
		module string
	}
	var order []skey
	byStmt := map[skey]*stmt{}
	for _, m := range matches {
		caps := capMap(m)
		st, ok := caps["export.stmt"]
		mod, okm := caps["export.module"]
		if !ok || !okm {
			continue
		}
		module := unquoteJS(mod.Text(src))
		if pre, ok := caps["export.prefix"]; ok {
			module = pre.Text(src) + "::" + module
		}
		k := skey{stmtKey(st), module}
		s := byStmt[k]
		if s == nil {
			s = &stmt{module: module, line: st.Line()}
			byStmt[k] = s
			order = append(order, k)
		}
		if n, ok := caps["export.name"]; ok {
			pair := [2]string{n.Text(src), ""}
			if a, ok := caps["export.alias"]; ok {
				pair[1] = a.Text(src)
			}
			if !containsPair(s.names, pair) {
				s.names = append(s.names, pair)
			}
		}
		if h, ok := caps["export.hide"]; ok {
			s.hide = append(s.hide, h.Text(src))
		}
		if has(caps, "export.namespace") {
			s.namespace = true
		}
	}
	var out []ExportSpec
	for _, m := range matches {
		for _, c := range m.Captures {
			if c.Name == "export.default" {
				out = append(out, ExportSpec{Name: c.Node.Text(src), As: "default", Line: c.Node.Line()})
			}
		}
	}
	for _, k := range order {
		s := byStmt[k]
		switch {
		case s.module == "" || s.namespace:
		case len(s.names) > 0:
			for _, p := range s.names {
				es := ExportSpec{Module: s.module, Name: p[0], Line: s.line}
				if p[1] != "" && p[1] != p[0] {
					es.As = p[1]
				}
				out = append(out, es)
			}
		default:
			hide := append([]string(nil), s.hide...)
			sort.Strings(hide)
			out = append(out, ExportSpec{Module: s.module, Hide: compactStrings(hide), Line: s.line})
		}
	}
	return out
}

func containsPair(xs [][2]string, p [2]string) bool {
	for _, x := range xs {
		if x == p {
			return true
		}
	}
	return false
}

func compactStrings(xs []string) []string {
	if len(xs) == 0 {
		return nil
	}
	out := xs[:1]
	for _, x := range xs[1:] {
		if x != out[len(out)-1] {
			out = append(out, x)
		}
	}
	return out
}

// PackageScoped reports whether lang's code sees its own package's names
// unqualified (LB-F74): a namespace-dir dialect whose package comes from a
// clause (package.strategy "capture": Java, Kotlin, C#, PHP). lang is a
// tags dialect id or an extractor group (whose members must all agree).
func PackageScoped(lang string) bool {
	ds, err := LoadDialects()
	if err != nil {
		return false
	}
	members := tsExtractorGroups[lang]
	if members == nil {
		members = []string{lang}
	}
	any := false
	for _, d := range ds {
		for _, m := range members {
			if d.ID != m {
				continue
			}
			if d.Imports == nil || d.Imports.Strategy != "namespace-dir" || d.Package.Strategy != "capture" {
				return false
			}
			any = true
		}
	}
	return any
}
