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
	"sync"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Reasons a candidate could still be used.
const (
	UnusedPackageEntry   = "package-entry"
	UnusedDynamicImport  = "dynamic-import"
	UnusedTestOnly       = "test-only"
	UnusedUnreadImporter = "unread-importer"
	UnusedNoneFound      = "none-found"
)

// UnusedExport is one exported name no read file imports. It is a candidate and never a verdict.
type UnusedExport struct {
	Path    string           `json:"path"`
	Name    string           `json:"name"`
	Range   lang.SourceRange `json:"range"`
	Reasons []string         `json:"reasons"`
}

// UnusedExportsGap names a file whose names read unknown.
type UnusedExportsGap struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// UnusedExportsResult lists candidates in path and position order. Status is "unknown" when a script
// file was not read or parsed, or when no module was read and the tree holds TypeScript. Then there
// are no candidates. Unknown names what was not read, the TypeScript files and the CommonJS modules.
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
}

type esUse struct {
	from, name string // name "" uses every name
}

type esModule struct {
	exports           []esExport
	stars             []string
	uses              []esUse
	commonJS, dynamic bool
	src               []byte
	targets           map[string]string
}

type esRead struct {
	module   *esModule
	manifest []byte
}

func scriptModuleExt(name string) bool {
	switch path.Ext(name) {
	case ".js", ".jsx", ".mjs", ".cjs":
		return true
	}
	return false
}

// unreadImporter holds for a file that can import a module and is not read.
func unreadImporter(name string) bool {
	switch path.Ext(name) {
	case ".html", ".htm", ".vue", ".svelte", ".astro", ".tsx":
		return true
	case ".ts", ".mts", ".cts":
		return !strings.HasSuffix(strings.TrimSuffix(name, path.Ext(name)), ".d")
	}
	return false
}

// gapNoJavaScript says the tree holds no JavaScript module, so no export was looked at.
const gapNoJavaScript = "no-javascript-module"

// typescriptGaps names the TypeScript files, which are never read.
func typescriptGaps(names []string) []UnusedExportsGap {
	gaps := make([]UnusedExportsGap, len(names))
	for i, name := range names {
		gaps[i] = UnusedExportsGap{Path: name, Reason: "typescript"}
	}
	return gaps
}

// ModuleResolver gives, for each script file, the tree file each of its specifiers names.
type ModuleResolver func(ctx context.Context, files []string) (map[string]map[string]string, error)

// ReadUnusedExports lists the names the ES modules of a tree export and no file of the tree imports.
// A nil resolve follows relative specifiers only.
func ReadUnusedExports(ctx context.Context, fsys fs.FS, opts TreeOptions, resolve ModuleResolver) (UnusedExportsResult, error) {
	out := UnusedExportsResult{Status: "read", Candidates: []UnusedExport{}, Unknown: []UnusedExportsGap{}}
	var mu sync.Mutex
	unread := false
	var typescript []string
	scanned := scanTree(ctx, fsys, opts, func(name string) string {
		if scriptModuleExt(name) || path.Base(name) == "package.json" {
			return ""
		}
		if unreadImporter(name) {
			mu.Lock()
			defer mu.Unlock()
			unread = true
			switch path.Ext(name) {
			case ".ts", ".tsx", ".mts", ".cts":
				// unreadImporter lets a .d.tsx through, which is not a declaration file.
				typescript = append(typescript, name)
			}
		}
		return "not-script"
	}, func() (treeReader[esRead], func(), error) {
		return func(ctx context.Context, file lang.File) (*esRead, string) {
			if path.Base(file.Path) == "package.json" {
				return &esRead{manifest: file.Src}, ""
			}
			module, reason := readESModule(ctx, file)
			return &esRead{module: module}, reason
		}, func() {}, nil
	})
	out.FilesRead = scanned.filesRead
	gap := func(name, reason string) {
		out.Unknown = append(out.Unknown, UnusedExportsGap{Path: name, Reason: reason})
	}
	for _, skip := range scanned.skipped {
		switch {
		case skip.Reason == "not-script" || skip.Reason == "vcs-metadata" || skip.Reason == lang.SkipFolder:
		case skip.Subtree || skip.Path == "." || scriptModuleExt(skip.Path) || path.Base(skip.Path) == "package.json":
			out.Status = "unknown"
			gap(skip.Path, skip.Reason)
		}
	}
	out.Unknown = append(out.Unknown, typescriptGaps(typescript)...)
	modules := map[string]*esModule{}
	manifests := map[string][]byte{}
	var inputs []string
	for _, file := range scanned.files {
		switch {
		case file.reason == "not-script" || file.reason == "vcs-metadata" || file.reason == lang.SkipFolder:
		case file.reason != "" || file.result == nil:
			out.Status = "unknown"
			gap(file.path, cmp.Or(file.reason, "unreadable"))
		case file.result.module == nil:
			manifests[path.Dir(file.path)] = file.result.manifest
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
			switch skip.Reason {
			case "inventory-limit", "file-limit", "byte-limit", "time-limit":
				out.Status = "unknown"
				gap(skip.Path, skip.Reason)
			}
		}
	}
	if len(modules) == 0 {
		// An unread file or a TypeScript one is already a gap. Else nothing would say why the list is empty.
		if out.Status != "unknown" && len(typescript) == 0 {
			gap(".", gapNoJavaScript)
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
			follow(star)
		}
		// These exports are never deleted, so what they re-export stays used.
		if module.commonJS || roles[name] == RoleGenerated || roles[name] == RoleVendored {
			graph.all(name, true, "")
		}
	}
	for _, name := range packageEntries(manifests, modules) {
		graph.all(name, true, UnusedPackageEntry)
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
		for _, export := range module.exports {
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
			if unread {
				reasons = append(reasons, UnusedUnreadImporter)
			}
			if len(reasons) == 0 {
				reasons = []string{UnusedNoneFound}
			}
			slices.Sort(reasons)
			at, _ := index.Range(export.start, export.end)
			out.Candidates = append(out.Candidates, UnusedExport{Path: name, Name: export.as, Range: at, Reasons: reasons})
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

func moduleFile(modules map[string]*esModule, base string) (string, bool) {
	for _, end := range []string{"", ".js", ".mjs", ".jsx", ".cjs", "/index.js", "/index.mjs", "/index.jsx"} {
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
// under a manifest that does not decode is one.
func packageEntries(manifests map[string][]byte, modules map[string]*esModule) []string {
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
			Main, Module, Browser, Bin, Exports any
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
			for _, value := range []any{doc.Main, doc.Module, doc.Browser, doc.Bin, doc.Exports} {
				add(value)
			}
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
	root, broken, err := parseCallNodes(ctx, "javascript", "tree_sitter_javascript", file.Src)
	switch {
	case err != nil:
		return nil, "unreadable"
	case broken:
		return nil, "parse-error"
	}
	out := &esModule{src: file.Src, targets: map[string]string{}, commonJS: path.Ext(file.Path) == ".cjs"}
	js := &jsFile{source: file.Src}
	namespaces := map[string]string{} // local name to specifier
	moduleName := func(n *pyNode) string {
		if n.kind != "string" {
			return js.text(n)
		}
		return js.literal(n).value
	}
	var collect func(*pyNode)
	collect = func(n *pyNode) {
		if n.kind == "import_statement" {
			var from string
			for _, kid := range n.kids {
				if kid.kind == "string" {
					from = moduleName(kid)
				}
			}
			for _, clause := range n.kids {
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
		case "function_declaration", "generator_function_declaration", "class_declaration":
			for _, kid := range n.kids {
				if kid.kind == "identifier" {
					declare(kid)
					return
				}
			}
		}
	}
	export := func(n *pyNode) {
		text := file.Src[n.start:n.end]
		// A decorator can stand before the keyword.
		decorated := len(n.kids) > 0 && n.kids[0].kind == "decorator"
		if exportDefault.Match(text) || decorated && exportKeyword.Match(text) {
			at := n.start + max(0, bytes.Index(text, []byte("default")))
			out.exports = append(out.exports, esExport{as: "default", start: at, end: at + len("default")})
			return
		}
		var from string
		for _, kid := range n.kids {
			if kid.kind == "string" {
				from = moduleName(kid)
			}
		}
		star := from != ""
		add := func(node *pyNode, as, name string) {
			out.exports = append(out.exports, esExport{as: as, name: name, from: from, start: node.start, end: node.end})
		}
		for _, kid := range n.kids {
			switch kid.kind {
			case "export_clause":
				star = false
				for _, spec := range kid.kids {
					name, as := specifier(file.Src, spec)
					add(&pyNode{start: as.start, end: as.end}, as.text, name.text)
				}
			case "namespace_export":
				star = false
				if len(kid.kids) > 0 {
					add(kid.kids[0], moduleName(kid.kids[0]), "")
				}
			case "string", "decorator":
			default:
				bindings(kid, func(id *pyNode) { add(id, js.text(id), "") })
			}
		}
		if star {
			out.stars = append(out.stars, from)
		}
	}

	var walk func(n, parent *pyNode)
	walk = func(n, parent *pyNode) {
		switch n.kind {
		case "import_statement":
			return
		case "export_statement":
			export(n)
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
