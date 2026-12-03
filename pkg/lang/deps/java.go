package deps

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/javaruntime"
)

// The Java reader binds only what holds by construction (LX-15 E0 to E8,
// LX-65): a single-type, nested or static single-member import, or a static
// or type-member wildcard bound on its type segment, whose type key one
// tracked Java file in the tree declares, graded against scip-java
// (docs/bench/readings/library-excellence/lx-65-java-unique-declaration.md).
// A package wildcard binds nothing. The root rule (D3) no longer gates the
// binding; it still makes a file no admitted root holds incomplete, and a
// rooted file whose binding's declarer lies in no admitted root stays
// incomplete too. Everything else is a disclosed unknown. Same-package and
// wildcard uses, which Java writes without naming a file, stop the file
// rather than widen it.

const javaFileQuery = `
[(ERROR) (MISSING)] @error
(package_declaration [(identifier) (scoped_identifier)] @package)
(program [
  (class_declaration name: (identifier) @type)
  (interface_declaration name: (identifier) @type)
  (enum_declaration name: (identifier) @type)
  (record_declaration name: (identifier) @type)
  (annotation_type_declaration name: (identifier) @type)
])
(module_declaration) @module
`

// Heads of qualified names, and the declarations that make a head a
// variable or type rather than a package (JLS 6.4.2). Any head not proven
// declared in an enclosing scope may name a package. A head in a type
// position (@thead) ignores variables (JLS 6.5.4.1): only a type clears it.
// Only the package name is skipped: package annotations sit inside the
// declaration and go through the same rules. Supertype clauses and
// anonymous bodies (@super, @anon) bound where an inherited member type
// can arrive with no token naming its file (L3). A type or field selected
// through an imported type (@thead, field_access @head: Base.Inner,
// GSub<String>.Member, Base.FIELD) and a qualified creation (@new:
// s.new Member()) may name a member inherited from a file no token names,
// so they stop the file too. A method call on an imported type (@callhead)
// names no type and keeps its pass.
const javaUseQuery = `
(import_declaration) @import
(package_declaration [(identifier) (scoped_identifier)] @skip)
(superclass) @super
(super_interfaces) @super
(extends_interfaces) @super
(object_creation_expression type: (_) @anontype (class_body)) @anon
(object_creation_expression type: (_) @newtype) @new
(identifier) @token
(type_identifier) @token
(scoped_type_identifier . (type_identifier) @thead)
(scoped_type_identifier . (generic_type . (type_identifier) @thead))
(scoped_identifier . (identifier) @thead)
(field_access object: (identifier) @head)
(method_invocation object: (identifier) @callhead)
(class_body (field_declaration declarator: (variable_declarator name: (identifier) @var))) @scope
(interface_body (constant_declaration declarator: (variable_declarator name: (identifier) @var))) @scope
(enum_body (enum_constant name: (identifier) @var)) @scope
(enum_body (enum_body_declarations (field_declaration declarator: (variable_declarator name: (identifier) @var)))) @scope
(block (local_variable_declaration declarator: (variable_declarator name: (identifier) @var)) @from) @scope
(method_declaration parameters: (formal_parameters (formal_parameter name: (identifier) @var))) @scope
(constructor_declaration parameters: (formal_parameters (formal_parameter name: (identifier) @var))) @scope
(method_declaration parameters: (formal_parameters (spread_parameter (variable_declarator name: (identifier) @var)))) @scope
(constructor_declaration parameters: (formal_parameters (spread_parameter (variable_declarator name: (identifier) @var)))) @scope
(record_declaration parameters: (formal_parameters (formal_parameter name: (identifier) @var))) @scope
(lambda_expression parameters: (identifier) @var) @scope
(lambda_expression parameters: (inferred_parameters (identifier) @var)) @scope
(lambda_expression parameters: (formal_parameters (formal_parameter name: (identifier) @var))) @scope
(catch_clause (catch_formal_parameter name: (identifier) @var)) @scope
(enhanced_for_statement name: (identifier) @var) @scope
(for_statement init: (local_variable_declaration declarator: (variable_declarator name: (identifier) @var))) @scope
(try_with_resources_statement resources: (resource_specification (resource name: (identifier) @var))) @scope
(class_body [
  (class_declaration name: (identifier) @type)
  (interface_declaration name: (identifier) @type)
  (enum_declaration name: (identifier) @type)
  (record_declaration name: (identifier) @type)
  (annotation_type_declaration name: (identifier) @type)
]) @scope
`

const javaImportQuery = `
(import_declaration "static" @static) @import
(import_declaration [(identifier) (scoped_identifier)] @name) @import
(import_declaration (asterisk) @wildcard) @import
`

type javaImport struct {
	name             string
	line             int
	static, wildcard bool
}

type javaScope struct {
	name       string
	start, end uint32
	isType     bool
}

func readJavaDependencies(ctx context.Context, repo repositoryFS, src []byte, resolver Resolver, out *result) {
	if !utf8.Valid(src) {
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, DecidableBy: []DecidableBy{DecideToolchain}})
		return
	}
	declared, err := javaDeclarations(ctx, src)
	if err != nil {
		javaParseGap(out, err)
		return
	}
	if declared.parseError > 0 {
		out.addUnknown(Unknown{Code: UnknownParseError, Line: declared.parseError, DecidableBy: []DecidableBy{DecideToolchain}})
	}
	if declared.module > 0 {
		// E8: requires names a module the inventory does not pin.
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: declared.module, DecidableBy: []DecidableBy{DecideToolchain}})
	}
	imports, err := javaImports(ctx, src)
	if err != nil {
		javaParseGap(out, err)
		return
	}
	tree := repo.javaTree(ctx)
	if ctx.Err() != nil {
		return
	}
	if tree.limit {
		out.addUnknown(Unknown{Code: UnknownReadLimit, DecidableBy: []DecidableBy{DecideObservation}})
		return
	}
	rooted := tree.inRoot(out.Path)
	if !rooted {
		// No declared build compiles this file, so no import of it binds.
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, DecidableBy: []DecidableBy{DecideConfigFile, DecideToolchain}})
	}
	// The compiler translates Unicode escapes before it tokenizes (JLS 3.3)
	// and the parser does not, so an escape can hide any construct.
	escaped := bytes.Index(src, []byte(`\u`))
	if escaped >= 0 {
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: 1 + bytes.Count(src[:escaped], []byte("\n")), DecidableBy: []DecidableBy{DecideToolchain}})
	}
	if tree.gapAll || tree.gapPackages[declared.pkg] {
		// The index misses declarations this file could use or import.
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, DecidableBy: []DecidableBy{DecideToolchain}})
	}
	imported := map[string]bool{}
	for _, imp := range imports {
		switch {
		case resolver != nil:
			out.resolveExtension(ctx, resolver, ResolveRequest{Repo: repo, From: out.Path, Raw: imp.name, Kind: KindImport, Line: imp.line})
		case escaped >= 0 || tree.gapAll:
			javaGap(out, imp, javaRootless(rooted, UnknownUnsupportedConstruct, DecideToolchain))
		default:
			tree.resolveImport(out, imp, rooted)
		}
		if !imp.static && !imp.wildcard {
			imported[imp.name[strings.LastIndexByte(imp.name, '.')+1:]] = true
		}
	}
	if err := javaStoppers(ctx, src, tree, declared, imported, out); err != nil {
		javaParseGap(out, err)
	}
}

func javaGap(out *result, imp javaImport, u Unknown) {
	out.addEdge(Edge{Kind: KindImport, Raw: imp.name, Line: imp.line, Resolution: ResolvedUnknown, Provenance: ProvenanceBuiltin})
	u.Raw, u.Line = imp.name, imp.line
	out.addUnknown(u)
}

// javaRootless is the unknown an import that binds no tree file states. In
// a file no admitted root holds (D3) it is the root rule's unknown, as
// before LX-65: no declared build is read, so only the build decides.
func javaRootless(rooted bool, code UnknownCode, sources ...DecidableBy) Unknown {
	if !rooted {
		return Unknown{Code: UnknownUnsupportedConstruct, DecidableBy: []DecidableBy{DecideConfigFile, DecideToolchain}}
	}
	return Unknown{Code: code, DecidableBy: sources}
}

// javaRuntimePrefix reports whether any prefix of the name is a package of
// the checked-in JDK inventory.
func javaRuntimePrefix(segments []string, upTo int) bool {
	for i := 1; i <= upTo; i++ {
		if javaruntime.Contains(strings.Join(segments[:i], ".")) {
			return true
		}
	}
	return false
}

// resolveImport applies E2 to E7 to one import declaration. The binding by
// unique declaration (LX-65) holds in any file; an import it does not bind
// states E4 to E7 in a rooted file and D3's unknown in any other.
func (t *javaTree) resolveImport(out *result, imp javaImport, rooted bool) {
	gap := func(code UnknownCode, sources ...DecidableBy) {
		javaGap(out, imp, javaRootless(rooted, code, sources...))
	}
	segments := strings.Split(imp.name, ".")
	for _, s := range segments {
		if !javaIdentifier(s) {
			gap(UnknownUnsupportedConstruct, DecideToolchain)
			return
		}
	}
	for i := 1; i <= len(segments); i++ {
		if t.gapPackages[strings.Join(segments[:i], ".")] {
			// A file of this package was not read whole.
			gap(UnknownUnsupportedConstruct, DecideToolchain)
			return
		}
	}
	// The type part of a static single-member import excludes the member.
	last := len(segments)
	if imp.static && !imp.wildcard {
		last--
	}
	var keys []string
	for i := 2; i <= last; i++ {
		if key := strings.Join(segments[:i], "."); len(t.keys[key]) > 0 {
			keys = append(keys, key)
		}
	}
	switch {
	case len(keys) > 1:
		gap(UnknownUnresolvedAlias, DecideToolchain)
		return
	case len(keys) == 1:
		files := t.keys[keys[0]]
		switch {
		case len(files) > 1:
			gap(UnknownUnresolvedAlias, DecideToolchain)
		case javaRuntimePrefix(segments, len(segments)):
			// The JDK may supply the type before the tree does.
			gap(UnknownUnsupportedConstruct, DecideToolchain)
		case t.outsideReadRoots(files[0]):
			// Its module's build is read and does not compile it.
			gap(UnknownUnsupportedConstruct, DecideConfigFile, DecideToolchain)
		default:
			if files[0] != out.Path {
				out.addEdge(Edge{Kind: KindImport, Raw: imp.name, Line: imp.line, Resolution: ResolvedFile, To: files[0], Provenance: ProvenanceBuiltin})
			}
			if rooted && !t.inRoot(files[0]) {
				// The importer's build compiles only its admitted roots and
				// may take the type from a jar (issue 403, round 2): the
				// edge stays and the file stays incomplete. An unrooted
				// importer already carries D3's unknown.
				out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Raw: imp.name, Line: imp.line, DecidableBy: []DecidableBy{DecideConfigFile, DecideToolchain}})
			}
			if imp.static || imp.wildcard {
				// E7, and for a single member too: an inherited member
				// can come from another file (L3).
				out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Raw: imp.name, Line: imp.line, DecidableBy: []DecidableBy{DecideToolchain}})
			}
		}
		return
	}
	if imp.wildcard && !imp.static && t.packages[imp.name] {
		// E6(a): an on-demand import of a tree package.
		gap(UnknownUnsupportedConstruct, DecideToolchain)
		return
	}
	for i := 1; i < len(segments) || (imp.wildcard && !imp.static && i == len(segments)); i++ {
		if javaruntime.Contains(strings.Join(segments[:i], ".")) {
			// E5: the pinned JDK supplies it, but runtime targets are
			// Go-only on the wire, so it stays disclosed.
			gap(UnknownUnsupportedConstruct, DecideToolchain)
			return
		}
	}
	if t.packages[imp.name] {
		// A package written where a type belongs.
		gap(UnknownUnsupportedConstruct, DecideToolchain)
		return
	}
	// No tracked Java file declares the name. That does not make it
	// external: a generator or another JVM language can supply it from
	// tree sources, so only the build can say.
	gap(UnknownMissingConfig, DecideConfigFile, DecideLockfile, DecideToolchain)
}

func javaStoppers(ctx context.Context, src []byte, tree *javaTree, declared javaDeclared, imported map[string]bool, out *result) error {
	matches, err := javaQueryMatches(ctx, src, "dependency-java-use", javaUseQuery)
	if err != nil {
		return err
	}
	samePackage := tree.typesIn(declared.pkg, out.Path)
	topLevel := map[string]bool{}
	for _, name := range declared.types {
		topLevel[name] = true
	}
	var skip, supers [][2]uint32
	var scopes []javaScope
	type head struct {
		name     string
		at       uint32
		line     int
		typeOnly bool
		// A type head or a field access selects a member of an imported
		// type, which may be inherited from a file no token names.
		member bool
	}
	var heads []head
	stop, sameUse := 0, false
	at := func(line int) {
		if stop == 0 || line < stop {
			stop = line
		}
	}
	for _, match := range matches {
		c := match.Captures[0]
		switch c.Name {
		case "super":
			supers = append(supers, [2]uint32{c.Node.StartByte, c.Node.EndByte})
			continue
		case "anon":
			anon, typ := c.Node, c.Node
			for _, capture := range match.Captures {
				if capture.Name == "anontype" {
					typ = capture.Node
				}
			}
			supers = append(supers, [2]uint32{anon.StartByte, typ.EndByte})
			if typ.StartByte < anon.StartByte || javaCompact(string(src[anon.StartByte:typ.StartByte])) != "new" {
				// A qualified creation (outer.new T() {...}) names a member
				// type of an expression's type: no token names its file.
				at(anon.Line())
			}
			continue
		case "new", "newtype":
			var creation, typ *tsengine.Node
			for i := range match.Captures {
				switch match.Captures[i].Name {
				case "new":
					creation = &match.Captures[i].Node
				case "newtype":
					typ = &match.Captures[i].Node
				}
			}
			if creation == nil || typ == nil || typ.StartByte < creation.StartByte || javaCompact(string(src[creation.StartByte:typ.StartByte])) != "new" {
				// A qualified creation (s.new Member()) names a member
				// type of an expression's type: no token names its file.
				at(c.Node.Line())
			}
			continue
		}
		switch c.Name {
		case "import", "skip":
			skip = append(skip, [2]uint32{c.Node.StartByte, c.Node.EndByte})
		case "token":
			if samePackage[c.Node.Text(src)] {
				sameUse = true
			}
		case "head", "thead", "callhead":
			heads = append(heads, head{c.Node.Text(src), c.Node.StartByte, c.Node.Line(), c.Name == "thead", c.Name != "callhead"})
		default:
			var name string
			isType := false
			start, end := uint32(0), uint32(0)
			for _, capture := range match.Captures {
				switch capture.Name {
				case "var", "type":
					name = capture.Node.Text(src)
					isType = capture.Name == "type"
				case "scope":
					end = capture.Node.EndByte
					if start == 0 {
						start = capture.Node.StartByte
					}
				case "from":
					start = capture.Node.StartByte
				}
			}
			if name != "" && end != 0 {
				scopes = append(scopes, javaScope{name, start, end, isType})
			}
		}
	}
	// Same-package tokens inside import declarations or the package name
	// name no same-package use, so they are checked against the skipped
	// ranges. L3 cut: a supertype or anonymous body naming an imported
	// type may inherit member types from files no token names. Any import
	// counts: one that binds no tree file already leaves the file unknown.
	for _, match := range matches {
		c := match.Captures[0]
		if c.Name != "token" {
			continue
		}
		name := c.Node.Text(src)
		if sameUse && samePackage[name] && !javaWithin(skip, c.Node.StartByte) {
			at(c.Node.Line())
		}
		if imported[name] && javaWithin(supers, c.Node.StartByte) {
			at(c.Node.Line())
		}
	}
	for _, h := range heads {
		if javaWithin(skip, h.at) {
			continue
		}
		if imported[h.name] {
			if h.member {
				at(h.line)
			}
			continue
		}
		if topLevel[h.name] {
			continue
		}
		known := false
		for _, s := range scopes {
			if s.name == h.name && s.start <= h.at && h.at < s.end && (s.isType || !h.typeOnly) {
				known = true
				break
			}
		}
		if !known && (stop == 0 || h.line < stop) {
			// A head no enclosing scope declares may name a package
			// (an inline qualified name) or a same-package type.
			stop = h.line
		}
	}
	if stop > 0 {
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: stop, DecidableBy: []DecidableBy{DecideToolchain}})
	}
	return nil
}

func javaWithin(ranges [][2]uint32, at uint32) bool {
	for _, r := range ranges {
		if r[0] <= at && at < r[1] {
			return true
		}
	}
	return false
}

type javaDeclared struct {
	pkg        string
	types      []string
	parseError int
	module     int
	// Byte offsets of the package name's end (0: no package line) and of
	// the first error node, so an index gap knows its package.
	pkgEnd, errorAt uint32
}

func javaDeclarations(ctx context.Context, src []byte) (javaDeclared, error) {
	matches, err := javaQueryMatches(ctx, src, "dependency-java-file", javaFileQuery)
	if err != nil {
		return javaDeclared{}, err
	}
	var d javaDeclared
	for _, match := range matches {
		c := match.Captures[0]
		switch c.Name {
		case "error":
			if d.parseError == 0 || c.Node.StartByte < d.errorAt {
				d.parseError = c.Node.Line()
				d.errorAt = c.Node.StartByte
			}
		case "package":
			d.pkg = javaCompact(c.Node.Text(src))
			d.pkgEnd = c.Node.EndByte
		case "type":
			d.types = append(d.types, c.Node.Text(src))
		case "module":
			if d.module == 0 {
				d.module = c.Node.Line()
			}
		}
	}
	return d, nil
}

func javaImports(ctx context.Context, src []byte) ([]javaImport, error) {
	matches, err := javaQueryMatches(ctx, src, "dependency-java-import", javaImportQuery)
	if err != nil {
		return nil, err
	}
	byStart := map[uint32]*javaImport{}
	var order []uint32
	for _, match := range matches {
		var stmt tsengine.Node
		for _, c := range match.Captures {
			if c.Name == "import" {
				stmt = c.Node
			}
		}
		imp := byStart[stmt.StartByte]
		if imp == nil {
			imp = &javaImport{line: stmt.Line()}
			byStart[stmt.StartByte] = imp
			order = append(order, stmt.StartByte)
		}
		for _, c := range match.Captures {
			switch c.Name {
			case "static":
				imp.static = true
			case "wildcard":
				imp.wildcard = true
			case "name":
				imp.name = javaCompact(c.Node.Text(src))
			}
		}
	}
	out := make([]javaImport, 0, len(order))
	for _, start := range order {
		out = append(out, *byStart[start])
	}
	return out, nil
}

// javaCompact drops the whitespace and comments a qualified name may hold
// between its tokens. Anything else leaves a name javaIdentifier refuses.
func javaCompact(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' || s[i] == '\f':
		case strings.HasPrefix(s[i:], "/*"):
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				return "*"
			}
			i += end + 3
		case strings.HasPrefix(s[i:], "//"):
			end := strings.IndexByte(s[i:], '\n')
			if end < 0 {
				return "*"
			}
			i += end
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// javaIdentifier admits an ASCII Java identifier that is no keyword or
// literal: a closed subset of JLS 3.8 (TestJavaIdentifierSubsetOfNative).
func javaIdentifier(s string) bool {
	if s == "" || len(s) > maxIdentityBytes || javaReserved[s] {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

var javaReserved = map[string]bool{}

func init() {
	for _, word := range strings.Fields(`_ abstract assert boolean break byte case catch char class const continue
		default do double else enum extends final finally float for goto if implements import instanceof int
		interface long native new package private protected public return short static strictfp super switch
		synchronized this throw throws transient try void volatile while true false null`) {
		javaReserved[word] = true
	}
}

func javaQueryMatches(ctx context.Context, src []byte, key, pattern string) ([]tsengine.Match, error) {
	lease, err := tsengine.AcquireParser(ctx, "dependency-java", "java", "tree_sitter_java")
	if err != nil {
		return nil, err
	}
	defer lease.Release()
	parser := lease.Parser()
	query, ok := parser.Cached(key).(*tsengine.Query)
	if !ok {
		query, err = parser.CompileQuery(pattern)
		if err != nil {
			return nil, err
		}
		parser.SetCached(key, query)
	}
	tree, err := parser.Parse(src)
	if err != nil {
		lease.Discard()
		return nil, err
	}
	defer tree.Close()
	return query.Run(tree)
}

func javaParseGap(out *result, err error) {
	code := UnknownParseError
	var budget *tsengine.BudgetError
	if errors.As(err, &budget) {
		code = UnknownReadLimit
	}
	out.addUnknown(Unknown{Code: code, DecidableBy: []DecidableBy{DecideToolchain}})
}

// javaUnescape translates Unicode escapes as the compiler does before it
// tokenizes (JLS 3.3): a backslash preceded by an even number of contiguous
// backslashes, one or more u, then four hex digits. A malformed escape
// reports false. An unpaired surrogate or an escaped control character,
// legal only inside a literal or a comment, becomes U+FFFD: there it
// changes no token, and elsewhere both are compile errors.
func javaUnescape(src []byte) ([]byte, bool) {
	out := make([]byte, 0, len(src))
	run := 0
	high := rune(-1)
	for i := 0; i < len(src); {
		if src[i] == '\\' && run%2 == 0 && i+1 < len(src) && src[i+1] == 'u' {
			j := i + 1
			for j < len(src) && src[j] == 'u' {
				j++
			}
			if j+4 > len(src) {
				return nil, false
			}
			v, err := strconv.ParseUint(string(src[j:j+4]), 16, 32)
			if err != nil {
				return nil, false
			}
			r := rune(v)
			if high >= 0 && r >= 0xDC00 && r < 0xE000 {
				out = utf8.AppendRune(out, utf16.DecodeRune(high, r))
				high = -1
			} else {
				if high >= 0 {
					out = utf8.AppendRune(out, utf8.RuneError)
					high = -1
				}
				switch {
				case r >= 0xD800 && r < 0xDC00:
					high = r
				case r < 0x20 && r != '\t' && r != '\n' && r != '\r' && r != '\f':
					// A control character is legal only inside a literal or
					// a comment, where U+FFFD changes no token either.
					out = utf8.AppendRune(out, utf8.RuneError)
				default:
					out = utf8.AppendRune(out, r) // a lone low surrogate appends U+FFFD
				}
			}
			i, run = j+4, 0
			continue
		}
		if high >= 0 {
			out = utf8.AppendRune(out, utf8.RuneError)
			high = -1
		}
		if src[i] == '\\' {
			run++
		} else {
			run = 0
		}
		out = append(out, src[i])
		i++
	}
	if high >= 0 {
		out = utf8.AppendRune(out, utf8.RuneError)
	}
	return out, true
}
