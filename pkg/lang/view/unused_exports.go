package view

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Reasons a candidate could still be used.
const (
	UnusedPackageEntry   = "package-entry"
	UnusedDynamicImport  = "dynamic-import"
	UnusedTestOnly       = "test-only"
	UnusedUnreadImporter = "unread-importer"
	UnusedNoneFound      = "none-found"
	UnusedLastExport     = "last-export"
)

// UnusedExport is one exported name no read file imports. It is a candidate and never a verdict.
type UnusedExport struct {
	Path    string           `json:"path"`
	Name    string           `json:"name"`
	Range   lang.SourceRange `json:"range"`
	Reasons []string         `json:"reasons"`
	// UsedInFile says the file uses the name outside its declaration. False means the declaration
	// itself is dead. A re-export and a default expression declare nothing and read true.
	UsedInFile bool `json:"used_in_file"`
}

// UnusedExportsGap names a file whose names read unknown.
type UnusedExportsGap struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// UnusedExportsResult lists candidates in path and position order. Status is "unknown" when a bound
// or a directory stopped the read, or when no module was read. Then there are no candidates. Unknown
// names what was not read, the CommonJS modules and the star targets that are not listed. A file
// that was not read gives UnusedUnreadImporter to the exports it may import.
type UnusedExportsResult struct {
	Status     string             `json:"status"`
	Candidates []UnusedExport     `json:"candidates"`
	Unknown    []UnusedExportsGap `json:"unknown"`
	FilesRead  int                `json:"files_read"`
}

// esExport is one exported name. from is the specifier of a re-export. name is what from calls it,
// and "" stands for the whole namespace.
type esExport struct {
	as, name, from string
	start, end     int
	// local is the name the file binds. used says the export declares nothing here.
	local string
	used  bool
}

type esUse struct {
	from, name string // name "" uses every name
}

type esModule struct {
	exports           []esExport
	stars             []string
	uses              []esUse
	commonJS, dynamic bool
	// imports says the file names another module. global says it puts every export in a global name.
	imports, global bool
	// stays says the file is a module without its exports.
	stays   bool
	refs    map[string]bool
	src     []byte
	targets map[string]string
}

type esRead struct {
	module   *esModule
	manifest []byte
	// declaration says the module is a declaration file, which is no exporter.
	declaration bool
}

func scriptModuleExt(name string) bool {
	switch path.Ext(name) {
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts":
		return true
	}
	return false
}

func declarationFile(name string) bool {
	switch ext := path.Ext(name); ext {
	case ".ts", ".mts", ".cts":
		return strings.HasSuffix(strings.TrimSuffix(name, ext), ".d")
	}
	return false
}

// unreadImporter holds for a file that can import a module and is not read.
func unreadImporter(name string) bool {
	switch path.Ext(name) {
	case ".html", ".htm", ".vue", ".svelte", ".astro":
		return true
	}
	return false
}

// treeBoundReasons stop more than one file, so the whole answer reads unknown.
var treeBoundReasons = []string{"inventory-limit", "file-limit", "byte-limit", "time-limit", "invalid-limits", lang.SkipBusy}

// gapNoModule says the tree holds no module, so no export was looked at.
const gapNoModule = "no-javascript-module"

// gapStarTarget names a file a star re-exports whole, where no export has a use and no import keeps
// it a module. Removing them all breaks the star, so none is listed.
const gapStarTarget = "star-target"

// ModuleResolver gives, for each script file, the tree file each of its specifiers names.
type ModuleResolver func(ctx context.Context, files []string) (map[string]map[string]string, error)

// ReadUnusedExports lists the names the ES modules of a tree export and no file of the tree imports.
// A nil resolve follows relative specifiers only.
func ReadUnusedExports(ctx context.Context, fsys fs.FS, opts TreeOptions, resolve ModuleResolver) (UnusedExportsResult, error) {
	out := UnusedExportsResult{Status: "read", Candidates: []UnusedExport{}, Unknown: []UnusedExportsGap{}}
	scanned := scanTree(ctx, fsys, opts, func(name string) string {
		if scriptModuleExt(name) || path.Base(name) == "package.json" {
			return ""
		}
		return "not-script"
	}, func() (treeReader[esRead], func(), error) {
		return func(ctx context.Context, file lang.File) (*esRead, string) {
			if path.Base(file.Path) == "package.json" {
				return &esRead{manifest: file.Src}, ""
			}
			module, reason := readESModule(ctx, file)
			return &esRead{module: module, declaration: declarationFile(file.Path)}, reason
		}, func() {}, nil
	})
	out.FilesRead = scanned.filesRead
	gap := func(name, reason string) {
		out.Unknown = append(out.Unknown, UnusedExportsGap{Path: name, Reason: reason})
	}
	modules := map[string]*esModule{}
	manifests := map[string][]byte{}
	var inputs, configs []string
	var unreadFiles []unreadFile
	// unread says a file that was not read may import every file.
	unread := false
	limit := opts.limits().MaxFileBytes
	// keep holds the bytes of an unread file.
	keep := func(name string, src []byte) {
		unread = unread || computedImport(src)
		unreadFiles = append(unreadFiles, unreadFile{dir: path.Dir(name), src: src})
	}
	// missed takes one file the tree read did not give.
	missed := func(name, reason string) {
		switch base := path.Base(name); {
		case base == "package.json":
			// Its package's entries are not known, as with a manifest that does not decode.
			manifests[path.Dir(name)] = nil
		case scriptModuleExt(name) || unreadImporter(name):
			src, ok := []byte(nil), false
			if reason == "parse-error" || reason == "not-script" {
				src, ok = readBounded(fsys, name, limit)
			}
			if ok {
				keep(name, src)
			}
			unread = unread || !ok
		}
	}
	tree := map[string]bool{}
	for _, skip := range scanned.skipped {
		tree[skip.Path] = true
		switch {
		case skip.Reason == "vcs-metadata" || skip.Reason == lang.SkipFolder:
		case skip.Subtree || skip.Path == "." || slices.Contains(treeBoundReasons, skip.Reason):
			out.Status = "unknown"
			gap(skip.Path, skip.Reason)
		case skip.Reason == "not-script":
			if tsConfigName(skip.Path) {
				configs = append(configs, skip.Path)
			}
			missed(skip.Path, skip.Reason)
		case scriptModuleExt(skip.Path) || path.Base(skip.Path) == "package.json":
			gap(skip.Path, skip.Reason)
			missed(skip.Path, skip.Reason)
		default:
			missed(skip.Path, skip.Reason)
		}
	}
	for _, file := range scanned.files {
		tree[file.path] = true
		switch {
		case file.reason != "" || file.result == nil:
		case file.result.module == nil:
			manifests[path.Dir(file.path)] = file.result.manifest
		case file.result.declaration:
			if file.result.module.imports {
				keep(file.path, file.result.module.src)
			}
		default:
			modules[file.path] = file.result.module
			inputs = append(inputs, file.path)
		}
	}
	sortGaps := func() {
		slices.SortFunc(out.Unknown, func(a, b UnusedExportsGap) int {
			return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
		})
		out.Unknown = slices.Compact(out.Unknown)
	}
	// The roles come from a read of the whole tree. A bound that stops it leaves test, generated and
	// vendored files unnamed.
	roles := map[string]string{}
	if out.Status != "unknown" {
		classified := ClassifyFiles(ctx, fsys, opts)
		for _, row := range classified.Files {
			roles[row.Path] = row.Role
		}
		for _, skip := range classified.Skipped {
			if slices.Contains(treeBoundReasons, skip.Reason) {
				out.Status = "unknown"
				gap(skip.Path, skip.Reason)
			}
		}
	}
	if len(modules) == 0 {
		// An unread file is already a gap. Else nothing would say why the list is empty.
		if out.Status != "unknown" {
			gap(".", gapNoModule)
		}
		out.Status = "unknown"
	}
	if out.Status == "unknown" || len(inputs) == 0 {
		sortGaps()
		return out, ctx.Err()
	}

	if resolve != nil {
		targets, err := resolve(ctx, inputs)
		if err != nil {
			return out, err
		}
		for from, specs := range targets {
			for spec, to := range specs {
				if modules[from] != nil && modules[to] != nil {
					modules[from].targets[spec] = to
				}
			}
		}
	}

	// A configuration that was not read leaves its aliases unknown, which matters once a file is unread.
	packages := readPackageNames(manifests)
	aliases, configsRead := configAliases(fsys, configs, packages.names, limit)
	var alsoNamed []string // the further modules of a specifier that more than one alias matches
	for from, module := range modules {
		specs := slices.Clone(module.stars)
		for _, use := range module.uses {
			specs = append(specs, use.from)
		}
		for _, export := range module.exports {
			specs = append(specs, export.from)
		}
		for _, spec := range specs {
			if _, ok := module.targets[spec]; ok || spec == "" || strings.HasPrefix(spec, ".") {
				continue
			}
			switch targets, covered := aliased(modules, aliases, from, spec); {
			case len(targets) > 0:
				module.targets[spec] = targets[0]
				alsoNamed = append(alsoNamed, targets[1:]...)
			case covered:
				keep(from, []byte(spec))
			}
		}
	}

	// A module a star passes on must stay a module.
	starred := map[string]bool{}
	graph := esGraph{modules: modules, marks: map[esKey]map[string]bool{}, seen: map[esVisit]bool{}}
	dynamic := false
	for name, module := range modules {
		dynamic = dynamic || module.dynamic
		tag := ""
		if roles[name] == RoleTest {
			tag = UnusedTestOnly
		}
		// An alias or a root-absolute specifier that names no file may name any module.
		follow := func(spec string) (string, bool) {
			target, ok := graph.target(name, spec)
			unread = unread || !ok && (strings.HasPrefix(spec, "#") || strings.HasPrefix(spec, "/"))
			return target, ok
		}
		for _, use := range module.uses {
			if target, ok := follow(use.from); ok {
				graph.use(target, use.name, tag)
			}
		}
		for _, export := range module.exports {
			follow(export.from)
		}
		for _, star := range module.stars {
			if target, ok := follow(star); ok {
				starred[target] = true
			}
		}
		// These exports are never deleted, so what they re-export stays used.
		if module.commonJS || module.global || roles[name] == RoleGenerated || roles[name] == RoleVendored {
			graph.all(name, true, "")
		}
	}
	for _, name := range alsoNamed {
		graph.all(name, true, "")
	}
	for _, name := range packageEntries(manifests, modules, tree) {
		graph.all(name, true, UnusedPackageEntry)
	}
	if len(unreadFiles) > 0 && !unread {
		if !configsRead {
			unread = true
		} else {
			texts := specifierTexts(modules, tree, packages, append(aliases, packages.aliases...))
			for _, name := range importedBy(unreadFiles, texts) {
				graph.all(name, true, UnusedUnreadImporter)
			}
		}
	}

	for name, module := range modules {
		if module.commonJS {
			gap(name, "commonjs")
			continue
		}
		if roles[name] == RoleGenerated || roles[name] == RoleVendored {
			continue
		}
		index := lang.NewSourceIndex(module.src)
		// Without its last export and with no import, a file is no module and the star fails to compile.
		if starred[name] && !module.imports && !slices.ContainsFunc(module.exports, func(export esExport) bool {
			return graph.marks[esKey{name, export.as}][""]
		}) {
			if len(module.exports) > 0 {
				gap(name, gapStarTarget)
			}
			continue
		}
		// Without its imports and exports a file is a global script. A file whose exports all have no
		// use, or that has one export, can become one.
		names, marked := map[string]bool{}, false
		for _, export := range module.exports {
			names[export.as] = true
			marked = marked || len(graph.marks[esKey{name, export.as}]) > 0
		}
		last := !module.stays && (len(names) == 1 || !marked)
		// Declarations that merge are one export.
		listed := map[string]bool{}
		for _, export := range module.exports {
			if listed[export.as] {
				continue
			}
			listed[export.as] = true
			marks := graph.marks[esKey{name, export.as}]
			if marks[""] {
				continue
			}
			var reasons []string
			for reason := range marks {
				reasons = append(reasons, reason)
			}
			if dynamic {
				reasons = append(reasons, UnusedDynamicImport)
			}
			if unread && !marks[UnusedUnreadImporter] {
				reasons = append(reasons, UnusedUnreadImporter)
			}
			if last {
				reasons = append(reasons, UnusedLastExport)
			}
			if len(reasons) == 0 {
				reasons = []string{UnusedNoneFound}
			}
			slices.Sort(reasons)
			at, _ := index.Range(export.start, export.end)
			// A local that another used export names stays used.
			used := export.used || module.refs[export.local] || slices.ContainsFunc(module.exports, func(other esExport) bool {
				return export.local != "" && other.local == export.local && other.as != export.as && graph.marks[esKey{name, other.as}][""]
			})
			out.Candidates = append(out.Candidates, UnusedExport{Path: name, Name: export.as, Range: at, Reasons: reasons, UsedInFile: used})
		}
	}
	slices.SortFunc(out.Candidates, func(a, b UnusedExport) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Range.StartByte, b.Range.StartByte), cmp.Compare(a.Name, b.Name))
	})
	sortGaps()
	return out, ctx.Err()
}

type esKey struct{ module, name string }

type esVisit struct {
	module, name, tag string
	withDefault       bool
}

type esGraph struct {
	modules map[string]*esModule
	marks   map[esKey]map[string]bool
	seen    map[esVisit]bool
}

// target gives the module a specifier of a file names. A relative specifier the dependency read did
// not resolve is tried with the usual endings, which can only add uses.
func (g *esGraph) target(from, spec string) (string, bool) {
	if to, ok := g.modules[from].targets[spec]; ok {
		return to, true
	}
	if !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") && spec != "." && spec != ".." {
		return "", false
	}
	spec, _, _ = strings.Cut(spec, "?")
	return moduleFile(g.modules, path.Join(path.Dir(from), spec))
}

// moduleEndings are what a specifier can leave off.
var moduleEndings = []string{
	".ts", ".tsx", ".mts", ".cts", ".js", ".mjs", ".jsx", ".cjs",
	"/index.ts", "/index.tsx", "/index.mts", "/index.cts", "/index.js", "/index.mjs", "/index.jsx",
}

// sourceEndings are the sources a written JavaScript ending can name.
var sourceEndings = map[string][]string{
	".js": {".ts", ".tsx"}, ".jsx": {".tsx"}, ".mjs": {".mts"}, ".cjs": {".cts"},
}

func moduleFile(modules map[string]*esModule, base string) (string, bool) {
	if name := path.Clean(base); modules[name] != nil {
		return name, true
	}
	ext := path.Ext(base)
	for _, end := range sourceEndings[ext] {
		if name := path.Clean(strings.TrimSuffix(base, ext) + end); modules[name] != nil {
			return name, true
		}
	}
	for _, end := range moduleEndings {
		if name := path.Clean(base + end); modules[name] != nil {
			return name, true
		}
	}
	return "", false
}

func (g *esGraph) use(module, name, tag string) {
	if name == "" {
		g.all(module, true, tag)
		return
	}
	visit := esVisit{module: module, name: name, tag: tag}
	if g.seen[visit] {
		return
	}
	g.seen[visit] = true
	found := false
	for _, export := range g.modules[module].exports {
		if export.as != name {
			continue
		}
		found = true
		key := esKey{module, name}
		if g.marks[key] == nil {
			g.marks[key] = map[string]bool{}
		}
		g.marks[key][tag] = true
		if export.from != "" {
			if to, ok := g.target(module, export.from); ok {
				g.use(to, export.name, tag)
			}
		}
	}
	if found || name == "default" {
		return
	}
	for _, star := range g.modules[module].stars {
		if to, ok := g.target(module, star); ok {
			g.use(to, name, tag)
		}
	}
}

// all uses every name. A star re-export does not pass default on.
func (g *esGraph) all(module string, withDefault bool, tag string) {
	visit := esVisit{module: module, tag: tag, withDefault: withDefault}
	if g.seen[visit] {
		return
	}
	g.seen[visit] = true
	for _, export := range g.modules[module].exports {
		if withDefault || export.as != "default" {
			g.use(module, export.as, tag)
		}
	}
	for _, star := range g.modules[module].stars {
		if to, ok := g.target(module, star); ok {
			g.all(to, false, tag)
		}
	}
}

// packageEntries gives the modules that their nearest package.json names as an entry. Every module
// of a package is one when its manifest does not decode or names a file that is not in the tree.
func packageEntries(manifests map[string][]byte, modules map[string]*esModule, tree map[string]bool) []string {
	nearest := func(name string) string {
		for dir := path.Dir(name); ; dir = path.Dir(dir) {
			if _, ok := manifests[dir]; ok || dir == "." {
				return dir
			}
		}
	}
	var out []string
	for dir, src := range manifests {
		var doc struct {
			Main, Module, Browser, Bin, Exports, Types, Typings any
		}
		var patterns []string
		if json.Unmarshal(src, &doc) != nil {
			patterns = []string{"*"}
		} else {
			var add func(any)
			add = func(value any) {
				switch value := value.(type) {
				case string:
					patterns = append(patterns, value)
				case []any:
					for _, item := range value {
						add(item)
					}
				case map[string]any:
					for _, item := range value {
						add(item)
					}
				}
			}
			for _, value := range []any{doc.Main, doc.Module, doc.Bin, doc.Exports, doc.Types, doc.Typings} {
				add(value)
			}
			if slices.ContainsFunc(patterns, func(pattern string) bool { return !inTree(tree, path.Join(dir, pattern)) }) {
				patterns = append(patterns, "*")
			}
			add(doc.Browser)
			if doc.Main == nil && doc.Exports == nil {
				patterns = append(patterns, "index.js")
			}
		}
		for _, pattern := range patterns {
			joined := path.Join(dir, pattern)
			before, after, star := strings.Cut(joined, "*")
			if !star {
				if name, ok := moduleFile(modules, joined); ok && nearest(name) == dir {
					out = append(out, name)
				}
				continue
			}
			for name := range modules {
				if strings.HasPrefix(name, before) && strings.HasSuffix(name, after) && nearest(name) == dir {
					out = append(out, name)
				}
			}
		}
	}
	return out
}

// inTree reports whether a manifest path, or a pattern with one star, names a file of the tree.
func inTree(tree map[string]bool, name string) bool {
	before, after, star := strings.Cut(name, "*")
	if !star {
		return slices.ContainsFunc([]string{"", ".js", ".json", ".node", "/index.js", "/index.json", "/index.node"},
			func(end string) bool { return tree[path.Clean(name+end)] })
	}
	for file := range tree {
		if strings.HasPrefix(file, before) && strings.HasSuffix(file, after) {
			return true
		}
	}
	return false
}

type specifierName struct {
	text       string
	start, end int
}

var specifierParts = regexp.MustCompile(`/\*(?s:.*?)\*/|//[^\n]*|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[^\s/"']+`)

// specifier gives the two names of an import or export specifier. The grammar hides the word default,
// so they are read from the text. A string name loses its quotes.
func specifier(src []byte, spec *pyNode) (name, as specifierName) {
	var found []specifierName
	for _, at := range specifierParts.FindAllIndex(src[spec.start:spec.end], -1) {
		start, end := spec.start+at[0], spec.start+at[1]
		text := string(src[start:end])
		switch {
		case strings.HasPrefix(text, "//") || strings.HasPrefix(text, "/*"):
			continue
		case text[0] == '"' || text[0] == '\'':
			text = text[1 : len(text)-1]
		}
		found = append(found, specifierName{text, start, end})
	}
	// { type x } marks a type only import.
	if len(found) > 1 && found[0].text == "type" && !(len(found) == 3 && found[1].text == "as") {
		found = found[1:]
	}
	if len(found) == 0 {
		return name, as
	}
	return found[0], found[len(found)-1]
}

var exportDefault = regexp.MustCompile(`^export(\s|/\*(?s:.*?)\*/|//[^\n]*\n)*default\b`)
var exportKeyword = regexp.MustCompile(`\bexport(\s|/\*(?s:.*?)\*/|//[^\n]*\n)*default\b`)

func readESModule(ctx context.Context, file lang.File) (*esModule, string) {
	if !utf8.Valid(file.Src) || bytes.IndexByte(file.Src, 0) >= 0 {
		return nil, "unreadable"
	}
	root, broken, err := parseModule(ctx, path.Ext(file.Path), file.Src)
	switch {
	case err != nil:
		return nil, "unreadable"
	case broken:
		return nil, "parse-error"
	}
	out := &esModule{src: file.Src, targets: map[string]string{}, commonJS: path.Ext(file.Path) == ".cjs"}
	js := &jsFile{source: file.Src}
	out.refs = localUses(js, root)
	switch path.Ext(file.Path) {
	case ".mjs", ".mts", ".cts":
		out.stays = true
	}
	namespaces := map[string]string{} // local name to specifier
	moduleName := func(n *pyNode) string {
		if n.kind != "string" {
			return js.text(n)
		}
		return js.literal(n).value
	}
	var collect func(*pyNode)
	collect = func(n *pyNode) {
		if n.kind == "meta_property" && strings.HasPrefix(js.text(n), "import") {
			out.stays = true
		}
		if n.kind == "import_statement" {
			out.imports, out.stays = true, true
			var from string
			for _, kid := range n.kids {
				if kid.kind == "string" {
					from = moduleName(kid)
				}
			}
			for _, clause := range n.kids {
				// import x = require("s") can use every name.
				if clause.kind == "import_require_clause" {
					out.uses = append(out.uses, esUse{from: moduleName(clause.kids[len(clause.kids)-1])})
				}
				if clause.kind != "import_clause" {
					continue
				}
				for _, kid := range clause.kids {
					switch kid.kind {
					case "identifier":
						out.uses = append(out.uses, esUse{from, "default"})
					case "namespace_import":
						namespaces[js.text(kid.kids[0])] = from
					case "named_imports":
						for _, spec := range kid.kids {
							name, _ := specifier(file.Src, spec)
							out.uses = append(out.uses, esUse{from, name.text})
						}
					}
				}
			}
			return
		}
		for _, kid := range n.kids {
			collect(kid)
		}
	}
	collect(root)

	// bindings are the names a declaration or a pattern declares.
	var bindings func(*pyNode, func(*pyNode))
	bindings = func(n *pyNode, declare func(*pyNode)) {
		switch n.kind {
		case "identifier", "shorthand_property_identifier_pattern":
			declare(n)
		case "object_pattern", "array_pattern", "rest_pattern":
			for _, kid := range n.kids {
				bindings(kid, declare)
			}
		case "pair_pattern":
			bindings(n.kids[len(n.kids)-1], declare)
		case "assignment_pattern", "object_assignment_pattern", "variable_declarator":
			bindings(n.kids[0], declare)
		case "lexical_declaration", "variable_declaration":
			for _, kid := range n.kids {
				bindings(kid, declare)
			}
		case "function_declaration", "generator_function_declaration":
			for _, kid := range n.kids {
				if kid.kind == "identifier" {
					declare(kid)
					return
				}
			}
		case "ambient_declaration":
			for _, kid := range n.kids {
				bindings(kid, declare)
			}
		default:
			if name := readTSModuleSyntax(js, n, out); name != nil {
				declare(name)
			}
		}
	}
	export := func(n *pyNode) {
		text := file.Src[n.start:n.end]
		// A decorator can stand before the keyword.
		decorated := len(n.kids) > 0 && n.kids[0].kind == "decorator"
		if exportDefault.Match(text) || decorated && exportKeyword.Match(text) {
			at := n.start + max(0, bytes.Index(text, []byte("default")))
			made := esExport{as: "default", start: at, end: at + len("default"), used: true}
			for _, kid := range n.kids {
				switch kid.kind {
				case "decorator":
				case "function_declaration", "generator_function_declaration", "function_expression", "function_signature",
					"class_declaration", "abstract_class_declaration", "class", "interface_declaration":
					made.used = false
					if id := declaredName(kid); id != nil {
						made.local = js.text(id)
					}
				}
			}
			out.exports = append(out.exports, made)
			return
		}
		var from string
		for _, kid := range n.kids {
			if kid.kind == "string" {
				from = moduleName(kid)
			}
		}
		star := from != ""
		out.imports = out.imports || star
		add := func(node *pyNode, as, name, local string) {
			if from != "" {
				local = ""
			}
			out.exports = append(out.exports, esExport{as: as, name: name, from: from, start: node.start, end: node.end, local: local, used: from != ""})
		}
		clause := false
		for _, kid := range n.kids {
			switch kid.kind {
			case "export_clause":
				star, clause = false, true
				for _, spec := range kid.kids {
					name, as := specifier(file.Src, spec)
					add(&pyNode{start: as.start, end: as.end}, as.text, name.text, name.text)
				}
			case "namespace_export":
				star = false
				if len(kid.kids) > 0 {
					add(kid.kids[0], moduleName(kid.kids[0]), "", "")
				}
			case "string", "decorator":
			default:
				bindings(kid, func(id *pyNode) { add(id, js.text(id), "", js.text(id)) })
			}
		}
		if star {
			out.stars = append(out.stars, from)
		}
		// export * stays, and so does export {}.
		out.stays = out.stays || star || clause && !slices.ContainsFunc(n.kids, func(kid *pyNode) bool {
			return kid.kind == "export_clause" && len(kid.kids) > 0
		})
	}

	var walk func(n, parent *pyNode)
	walk = func(n, parent *pyNode) {
		switch n.kind {
		case "import_statement":
			return
		case "export_statement":
			// An export inside a namespace is no export of the file.
			if parent != nil && parent.kind == "program" && !tsExportForm.Match(file.Src[n.start:n.end]) {
				export(n)
			}
			out.stays = out.stays || tsExportForm.Match(file.Src[n.start:n.end])
			readTSModuleSyntax(js, n, out)
		case "module":
			readTSModuleSyntax(js, n, out)
		case "nested_type_identifier", "nested_identifier":
			// ns.T in a type position uses the one name.
			if len(n.kids) == 2 {
				if from, ok := namespaces[js.text(n.kids[0])]; ok {
					out.uses = append(out.uses, esUse{from, js.text(n.kids[1])})
					return
				}
			}
		case "identifier", "shorthand_property_identifier":
			from, ok := namespaces[js.text(n)]
			if !ok {
				break
			}
			name := "" // passed on
			if parent != nil && len(parent.kids) > 1 && parent.kids[0] == n {
				member := parts(parent)
				switch key := member[len(member)-1]; {
				case parent.kind == "member_expression" && key.kind == "property_identifier":
					name = js.text(key)
				case parent.kind == "subscript_expression":
					name = js.literal(key).value
				}
			}
			out.uses = append(out.uses, esUse{from, name})
		case "member_expression", "subscript_expression":
			if len(n.kids) == 0 {
				break
			}
			switch object := n.kids[0]; {
			case object.kind == "identifier" && js.text(object) == "exports":
				out.commonJS = true
			case object.kind == "identifier" && js.text(object) == "module" && js.text(n.kids[len(n.kids)-1]) == "exports":
				out.commonJS = true
			case object.kind == "meta_property" && strings.HasPrefix(js.text(n.kids[len(n.kids)-1]), "glob"):
				out.dynamic = true
			}
		case "call_expression":
			if len(n.kids) < 2 {
				break
			}
			callee := n.kids[0]
			if callee.kind != "import" && (callee.kind != "identifier" || js.text(callee) != "require") {
				break
			}
			args := n.kids[len(n.kids)-1]
			out.imports = true
			if args.kind == "arguments" && len(args.kids) > 0 {
				if value := js.literal(args.kids[0]); value.literal && args.kids[0].kind != "number" {
					out.uses = append(out.uses, esUse{from: value.value})
					break
				}
			}
			out.dynamic = true
		}
		for _, kid := range n.kids {
			walk(kid, n)
		}
	}
	walk(root, nil)
	return out, ""
}

// tsExportForm matches export = x and export as namespace x.
var tsExportForm = regexp.MustCompile(`^export\s*(=|as\s+namespace\b)`)

// readTSModuleSyntax reads the nodes only TypeScript has, and class declarations, which the two
// grammars name differently. It returns the name a declaration declares, or nil.
func readTSModuleSyntax(js *jsFile, n *pyNode, out *esModule) *pyNode {
	switch n.kind {
	case "export_statement":
		switch form := tsExportForm.FindSubmatch(js.source[n.start:n.end]); {
		case form == nil:
		case string(form[1]) == "=":
			out.commonJS = true
		default:
			out.global = true
		}
		return nil
	case "class_declaration", "abstract_class_declaration", "interface_declaration", "type_alias_declaration",
		"enum_declaration", "function_signature", "internal_module", "module", "import_alias":
	default:
		return nil
	}
	for _, kid := range n.kids {
		switch kid.kind {
		case "identifier", "type_identifier":
			return kid
		case "nested_identifier":
			return kid.kids[0]
		case "string":
			// declare module "s" can use every name of s.
			out.imports = true
			out.uses = append(out.uses, esUse{from: js.literal(kid).value})
			return nil
		}
	}
	return nil
}

// tsUnparsed are forms the grammar rejects that the extractor's repair leaves. The first group of each is blanked for a second parse,
// which keeps every position.
var tsUnparsed = []*regexp.Regexp{
	regexp.MustCompile(`\b(export)\s+import\s+[\w$]+\s*=\s*require\b`),
	regexp.MustCompile(`\bexport\s+default\s+(abstract)\s+class\b`),
	regexp.MustCompile(`\bimport\(\s*['"][^'"\n]*['"]\s*\)(?:\.[\w$]+)*(<(?:[^<>;]|<(?:[^<>;]|<[^<>;]*>)*>)*>)`),
}

// parseModule parses one script file with the grammar of its extension.
func parseModule(ctx context.Context, ext string, src []byte) (*pyNode, bool, error) {
	entry := scriptGrammar(ext)
	grammar := entry
	if entry == "tsx" {
		grammar = "typescript"
	}
	root, broken, err := parseCallNodes(ctx, grammar, "tree_sitter_"+entry, src)
	if err != nil || !broken || grammar != "typescript" {
		return root, broken, err
	}
	blanked := slices.Clone(src)
	if repair, ok := extractor.RepairTypeScript(src); ok {
		blanked = repair.Text
	}
	for _, form := range tsUnparsed {
		for _, at := range form.FindAllSubmatchIndex(src, -1) {
			for i := at[2]; i < at[3]; i++ {
				if blanked[i] != '\n' {
					blanked[i] = ' '
				}
			}
		}
	}
	separateSignatures(blanked)
	return parseCallNodes(ctx, grammar, "tree_sitter_"+entry, blanked)
}

// separateSignatures puts a ; before a line that starts a generic signature, over one space of its
// indent. The grammar reads such a line as type arguments of the line before.
func separateSignatures(src []byte) {
	ended := false // the last code line can end a member
	for start := 0; start < len(src); {
		end := start + bytes.IndexByte(src[start:], '\n')
		if end < start {
			end = len(src)
		}
		line := bytes.TrimSpace(src[start:end])
		switch {
		case len(line) == 0 || bytes.HasPrefix(line, []byte("//")) || bytes.HasPrefix(line, []byte("/*")) || line[0] == '*':
		default:
			if at := start + bytes.IndexByte(src[start:end], '<'); ended && line[0] == '<' && at > start && src[at-1] == ' ' {
				src[at-1] = ';'
			}
			last := line[len(line)-1]
			ended = !bytes.HasSuffix(line, []byte("=>")) && (last == ')' || last == '>' || last == ']' || last == '}' || identifierByte(last))
		}
		start = end + 1
	}
}

func identifierByte(c byte) bool {
	return c == '_' || c == '$' || '0' <= c && c <= '9' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}
