package deps

// LX-67 count before build (docs/design/minimal-vendoring-needs-go.md). A
// prototype of the union need set, in test code only: no product file
// changes. It reuses the Go reader's own path checks, reads, module
// configuration and resolution helpers (repositoryFS, readSource, config,
// importSuffix, withinPackage, packageEntries, goConditionalName,
// nativeCompanion) and adds the union constraint rule beside them. The
// fixture test below runs always; the subject count in
// lx67_needs_count_test.go is opt-in.

import (
	"context"
	"errors"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/scanner"
	"go/token"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// Stopper causes, U1 to U7 of the definition.
const (
	lx67U1Parse    = "U1-unparsable-followed-file"
	lx67U2Unres    = "U2-unresolved-provider-import"
	lx67U3Nested   = "U3-nested-module-in-provider"
	lx67U4Embed    = "U4-embed-unknown"
	lx67U5Cgo      = "U5-cgo-reach-outside-directory"
	lx67U6Unread   = "U6-unread-go-or-native-file"
	lx67U7Limit    = "U7-walk-limit"
	lx67NoModule   = "no-module-file"
	lx67LabelSel   = "selected"
	lx67LabelNone  = "no build selects"
	lx67KindImport = "import"
	lx67KindUnit   = "unit member"
	lx67KindEmbed  = "embed"
	lx67KindComp   = "compiled companion"
	lx67KindTool   = "tool line"
	lx67KindLink   = "linkname"
	lx67KindPGO    = "default.pgo"
)

type lx67Options struct {
	// Consumer and Provider classify module directories (slash paths
	// relative to the root, "." for the root).
	Consumer func(dir string) bool
	Provider func(dir string) bool
	NoTests  bool
	MaxFiles int // walk limit (U7)
}

type lx67Step struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Kind string `json:"kind"`
}

type lx67Kept struct {
	Path   string     `json:"path"`
	Unit   string     `json:"unit"`
	Label  string     `json:"label,omitempty"`
	Reason string     `json:"reason"`
	Chain  []lx67Step `json:"chain"`
}

type lx67Stopper struct {
	Cause string `json:"cause"`
	File  string `json:"file"`
	Line  int    `json:"line,omitempty"`
	Raw   string `json:"raw,omitempty"`
}

// lx67Edge is one reach into a provider directory, kept for the C2
// explanation of extras.
type lx67Edge struct {
	From, To, Kind string
	Line           int
}

type lx67Sizes struct {
	EmbedByForm      map[string]int `json:"embed_patterns_by_form"`
	CgoByForm        map[string]int `json:"cgo_preamble_lines_by_form"`
	NestedInProvider int            `json:"nested_modules_inside_provider"`
	ToolLines        int            `json:"tool_lines"`
	ToolInModule     int            `json:"tool_lines_in_module"`
	LinknameProvider int            `json:"linkname_lines_naming_a_provider_package"`
}

type lx67Result struct {
	Module        string          `json:"module"`
	Complete      bool            `json:"complete"`
	Needed        []string        `json:"needed_directories"`
	Kept          []lx67Kept      `json:"kept"`
	Stoppers      []lx67Stopper   `json:"stoppers"`
	Unresolved    []lx67Stopper   `json:"unresolved_listed"`
	ConsumerFiles int             `json:"consumer_files"`
	ProviderFiles int             `json:"provider_files"`
	ConsumerDirs  []string        `json:"consumer_directories"`
	Skipped       []string        `json:"skipped"`
	Limits        map[string]int  `json:"limits"`
	Sizes         lx67Sizes       `json:"sizes"`
	Edges         []lx67Edge      `json:"-"`
	admitted      map[string]bool // Go file -> the union rule admits it
}

type lx67Proto struct {
	ctx      context.Context
	repo     repositoryFS
	opt      lx67Options
	res      *lx67Result
	cfgs     map[string]goConfig
	nested   []string            // directories holding a go.mod below the root
	goFiles  map[string][]string // package directory -> Go file names (walk)
	parsed   map[string]*lx67File
	chain    map[string][]lx67Step // needed dir -> chain
	needed   map[string]bool
	kept     map[string]lx67Kept
	stopSeen map[lx67Stopper]bool
	files    int
}

type lx67File struct {
	ok       bool      // the header (package clause and imports) parsed
	f        *ast.File // the header only, as the toolchain reads imports
	fset     *token.FileSet
	dirs     []*ast.Comment // every //go: comment of the whole file
	admitted bool
	ignore   bool // the header names the ignore tag
}

// lx67Need computes the union need set of one tree. root is an fs.FS whose
// root is the module root.
func lx67Need(ctx context.Context, root fs.FS, opt lx67Options) *lx67Result {
	if opt.MaxFiles == 0 {
		opt.MaxFiles = 400000
	}
	p := &lx67Proto{
		ctx: ctx, repo: repositoryFS{view: root}, opt: opt,
		res:     &lx67Result{Limits: map[string]int{"max_files": opt.MaxFiles, "max_file_bytes": maxReadBytes, "max_directory_entries": maxPackageEntries}, admitted: map[string]bool{}},
		cfgs:    map[string]goConfig{},
		goFiles: map[string][]string{}, parsed: map[string]*lx67File{},
		chain: map[string][]lx67Step{}, needed: map[string]bool{}, kept: map[string]lx67Kept{},
		stopSeen: map[lx67Stopper]bool{},
	}
	p.res.Sizes.EmbedByForm = map[string]int{}
	p.res.Sizes.CgoByForm = map[string]int{}
	p.lx67Walk()
	cfg := p.lx67Config(".")
	if cfg.manifest == nil && !cfg.ambiguous {
		p.lx67Stop(lx67NoModule, "go.mod", 0, "")
		return p.lx67Finish()
	}
	if cfg.manifest != nil {
		p.res.Module = cfg.manifest.Module.Mod.Path
	} else {
		p.res.Module = p.lx67RootModulePath()
	}
	for _, n := range p.nested {
		if p.opt.Provider(n) {
			p.res.Sizes.NestedInProvider++
		}
	}
	type item struct {
		dir   string
		chain []lx67Step
	}
	var queue []item
	reach := func(from lx67Step, to string, base []lx67Step) {
		p.res.Edges = append(p.res.Edges, lx67Edge{From: from.File, To: to, Kind: from.Kind, Line: from.Line})
		if p.needed[to] {
			return
		}
		p.needed[to] = true
		c := append(slices.Clone(base), from)
		p.chain[to] = c
		queue = append(queue, item{to, c})
	}
	// Roots: consumer Go files, then the module file's tool lines.
	dirs := slices.Sorted(func(yield func(string) bool) {
		for d := range p.goFiles {
			if !yield(d) {
				return
			}
		}
	})
	for _, dir := range dirs {
		if !p.opt.Consumer(dir) || p.opt.Provider(dir) {
			continue
		}
		consumerPkg := false
		for _, name := range p.goFiles[dir] {
			if p.opt.NoTests && strings.HasSuffix(name, "_test.go") {
				continue
			}
			full := path.Join(dir, name)
			pf := p.lx67Parse(full)
			if pf.f == nil {
				// No package clause: whether a build admits the file is
				// unknown, so it may be followed.
				p.lx67Stop(lx67U1Parse, full, 0, "")
				continue
			}
			if !pf.admitted {
				continue
			}
			consumerPkg = true
			p.res.ConsumerFiles++
			p.lx67Follow(full, pf, nil, reach, true)
		}
		if consumerPkg {
			p.res.ConsumerDirs = append(p.res.ConsumerDirs, dir)
		}
	}
	if cfg.manifest != nil {
		p.res.Sizes.ToolLines = len(cfg.manifest.Tool)
		for _, tool := range cfg.manifest.Tool {
			line := 0
			if tool.Syntax != nil {
				line = tool.Syntax.Start.Line
			}
			if _, local := importSuffix(tool.Path, p.res.Module); !local {
				continue
			}
			p.res.Sizes.ToolInModule++
			to, ok := p.lx67Resolve(&cfg, ".", tool.Path, "go.mod", line, true)
			if ok && p.opt.Provider(to) {
				reach(lx67Step{File: "go.mod", Line: line, Kind: lx67KindTool}, to, nil)
			}
		}
	}
	for len(queue) > 0 {
		if ctx.Err() != nil {
			p.lx67Stop(lx67U7Limit, "", 0, "deadline")
			break
		}
		it := queue[0]
		queue = queue[1:]
		p.lx67Expand(it.dir, it.chain, reach)
	}
	return p.lx67Finish()
}

func (p *lx67Proto) lx67RootModulePath() string {
	src, code := readSource(p.repo, "go.mod")
	if code != "" {
		return ""
	}
	return modfile.ModulePath(src)
}

func (p *lx67Proto) lx67Stop(cause, file string, line int, raw string) {
	s := lx67Stopper{Cause: cause, File: file, Line: line, Raw: raw}
	if !p.stopSeen[s] {
		p.stopSeen[s] = true
		p.res.Stoppers = append(p.res.Stoppers, s)
	}
}

func (p *lx67Proto) lx67Config(dir string) goConfig {
	if c, ok := p.cfgs[dir]; ok {
		return c
	}
	scratch := newResult(path.Join(dir, "x.go"), "go")
	g := goRead{p.ctx, p.repo, &scratch}
	c := g.config(dir)
	p.cfgs[dir] = c
	return c
}

// walk lists Go files per package directory as go list ./... sees them:
// no testdata, no directory starting with "." or "_", no nested module.
// Nothing is followed through a symlink.
func (p *lx67Proto) lx67Walk() {
	err := fs.WalkDir(p.repo.view, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			p.lx67Stop(lx67U6Unread, name, 0, "walk")
			return nil
		}
		if p.files >= p.opt.MaxFiles {
			p.lx67Stop(lx67U7Limit, name, 0, "max_files")
			return fs.SkipAll
		}
		base := d.Name()
		if d.IsDir() {
			if name == "." {
				return nil
			}
			if base == "testdata" || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
				return fs.SkipDir
			}
			if _, err := fs.Stat(p.repo.view, path.Join(name, "go.mod")); err == nil {
				p.nested = append(p.nested, name)
				return fs.SkipDir
			}
			return nil
		}
		p.files++
		if !strings.HasSuffix(base, ".go") || strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") {
			return nil
		}
		dir := path.Dir(name)
		if !d.Type().IsRegular() {
			if p.opt.Consumer(dir) || p.opt.Provider(dir) {
				p.res.Skipped = append(p.res.Skipped, name)
				p.lx67Stop(lx67U6Unread, name, 0, "irregular")
			}
			return nil
		}
		p.goFiles[dir] = append(p.goFiles[dir], base)
		return nil
	})
	if err != nil {
		p.lx67Stop(lx67U6Unread, ".", 0, "walk")
	}
	p.res.Limits["files_walked"] = p.files
}

// parse reads one Go file under the reader's bounds and applies the union
// rule to its header. Imports come from a header parse with import-only
// semantics, as the toolchain reads them, so a syntax error after the
// imports changes nothing; directives come from a scan of the file's
// comments. No stopper is recorded here: U1 belongs to the follow site,
// whichever call parsed the file first.
func (p *lx67Proto) lx67Parse(name string) *lx67File {
	if pf, ok := p.parsed[name]; ok {
		return pf
	}
	pf := &lx67File{}
	p.parsed[name] = pf
	src, code := readSource(p.repo, name)
	if code != "" {
		p.res.Skipped = append(p.res.Skipped, name)
		p.lx67Stop(lx67U6Unread, name, 0, string(code))
		return pf
	}
	pf.fset = token.NewFileSet()
	f, err := parser.ParseFile(pf.fset, name, src, parser.ImportsOnly|parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		// The package clause alone decides admission for a file whose
		// imports do not parse.
		f, err = parser.ParseFile(token.NewFileSet(), name, src, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			return pf
		}
	} else {
		pf.ok = true
		pf.dirs = lx67Directives(pf.fset, name, src)
	}
	pf.f = f
	pf.admitted, pf.ignore = lx67Admit(f)
	p.res.admitted[name] = pf.admitted
	return pf
}

// lx67Directives lists every //go: line comment of a file by a lexical scan,
// which a syntax error does not stop.
func lx67Directives(fset *token.FileSet, name string, src []byte) []*ast.Comment {
	var s scanner.Scanner
	s.Init(fset.AddFile(name, -1, len(src)), src, nil, scanner.ScanComments)
	var out []*ast.Comment
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return out
		}
		if tok == token.COMMENT && strings.HasPrefix(lit, "//go:") {
			out = append(out, &ast.Comment{Slash: pos, Text: lit})
		}
	}
}

// lx67Admit applies the toolchain's "any tag" rule to the header before the
// package clause: //go:build when present, otherwise every +build line.
func lx67Admit(f *ast.File) (admitted, ignore bool) {
	var goBuild string
	var plus []string
	for _, group := range f.Comments {
		if group.Pos() >= f.Package {
			break
		}
		for _, c := range group.List {
			switch {
			case constraint.IsGoBuild(c.Text):
				goBuild = c.Text
			case constraint.IsPlusBuild(c.Text) && group != f.Doc:
				plus = append(plus, c.Text)
			}
		}
	}
	var exprs []constraint.Expr
	if goBuild != "" {
		x, err := constraint.Parse(goBuild)
		if err != nil {
			return false, false
		}
		exprs = append(exprs, x)
	} else {
		for _, line := range plus {
			x, err := constraint.Parse(line)
			if err != nil {
				return false, false
			}
			exprs = append(exprs, x)
		}
	}
	admitted = true
	for _, x := range exprs {
		ignore = ignore || lx67Names(x, "ignore")
		admitted = admitted && lx67Eval(x, true)
	}
	return admitted, ignore
}

func lx67Names(x constraint.Expr, tag string) bool {
	switch x := x.(type) {
	case *constraint.TagExpr:
		return x.Tag == tag
	case *constraint.NotExpr:
		return lx67Names(x.X, tag)
	case *constraint.AndExpr:
		return lx67Names(x.X, tag) || lx67Names(x.Y, tag)
	case *constraint.OrExpr:
		return lx67Names(x.X, tag) || lx67Names(x.Y, tag)
	}
	return false
}

// lx67Eval is cmd/go's eval with the "*" tag set: a tag other than ignore is
// satisfied in whichever polarity the place asks for.
func lx67Eval(x constraint.Expr, prefer bool) bool {
	switch x := x.(type) {
	case *constraint.TagExpr:
		for _, c := range x.Tag {
			if !unicode.IsLetter(c) && !unicode.IsDigit(c) && c != '_' && c != '.' {
				return false
			}
		}
		if x.Tag != "" && x.Tag != "ignore" {
			return prefer
		}
		return false
	case *constraint.NotExpr:
		return !lx67Eval(x.X, !prefer)
	case *constraint.AndExpr:
		return lx67Eval(x.X, prefer) && lx67Eval(x.Y, prefer)
	case *constraint.OrExpr:
		return lx67Eval(x.X, prefer) || lx67Eval(x.Y, prefer)
	}
	return false
}

// unionPackage reports whether dir holds an admitted non-test Go file; an
// import also needs a non-main one.
func (p *lx67Proto) lx67UnionPackage(dir string, importable bool) bool {
	for _, name := range p.goFiles[dir] {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		pf := p.lx67Parse(path.Join(dir, name))
		if pf.f == nil || !pf.admitted || pf.f.Name.Name == "documentation" {
			continue
		}
		if importable && pf.f.Name.Name == "main" {
			continue
		}
		return true
	}
	return false
}

func (p *lx67Proto) lx67InNested(dir string) string {
	for _, n := range p.nested {
		if dir == n || strings.HasPrefix(dir, n+"/") {
			return n
		}
	}
	return ""
}

// resolve maps an import (or tool path) to a module directory. ok is false
// for every import outside the module; a stopper or listing is recorded for
// a module-internal import that does not resolve.
func (p *lx67Proto) lx67Resolve(cfg *goConfig, fromDir, raw, file string, line int, tool bool) (string, bool) {
	mod := p.res.Module
	suffix, local := importSuffix(raw, mod)
	if !local {
		if cfg.manifest != nil {
			for _, r := range cfg.manifest.Replace {
				if _, covers := importSuffix(raw, r.Old.Path); covers && modfile.IsDirectoryPath(r.New.Path) {
					p.lx67Stop(lx67U2Unres, file, line, raw)
					return "", false
				}
			}
		}
		return "", false
	}
	target := path.Join(".", suffix)
	if target == "" {
		target = "."
	}
	providerSide := p.opt.Provider(target) || p.lx67InNested(target) != ""
	unres := func() (string, bool) {
		if n := p.lx67InNested(target); n != "" && p.opt.Provider(n) {
			p.lx67Stop(lx67U3Nested, file, line, raw)
		} else if providerSide {
			p.lx67Stop(lx67U2Unres, file, line, raw)
		} else {
			p.res.Unresolved = append(p.res.Unresolved, lx67Stopper{Cause: "unresolved", File: file, Line: line, Raw: raw})
		}
		return "", false
	}
	if cfg.ambiguous || cfg.manifest == nil {
		return unres()
	}
	first, _, _ := strings.Cut(raw, "/")
	if !strings.Contains(first, ".") {
		return unres()
	}
	for _, req := range cfg.manifest.Require {
		if _, overlap := importSuffix(raw, req.Mod.Path); overlap {
			return unres()
		}
	}
	g := goRead{p.ctx, p.repo, nil}
	if !g.withinPackage(cfg.dir, target) || !p.lx67UnionPackage(target, !tool) {
		return unres()
	}
	return target, true
}

// follow reads the imports, embeds, linkname lines and cgo preamble of one
// admitted Go file.
func (p *lx67Proto) lx67Follow(name string, pf *lx67File, base []lx67Step, reach func(lx67Step, string, []lx67Step), root bool) {
	if !pf.ok {
		p.lx67Stop(lx67U1Parse, name, 0, "")
		return
	}
	dir := path.Dir(name)
	cfg := p.lx67Config(dir)
	hasEmbed := false
	for _, spec := range pf.f.Imports {
		line := pf.fset.PositionFor(spec.Path.Pos(), false).Line
		raw, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			p.lx67Stop(lx67U1Parse, name, line, "")
			continue
		}
		hasEmbed = hasEmbed || raw == "embed"
		if raw == "C" {
			p.lx67CgoPreamble(name, dir, spec, pf)
			continue
		}
		if module.CheckImportPath(raw) != nil {
			continue
		}
		if to, ok := p.lx67Resolve(&cfg, dir, raw, name, line, false); ok && p.opt.Provider(to) && to != dir {
			reach(lx67Step{File: name, Line: line, Kind: lx67KindImport}, to, base)
		}
	}
	if pf.f.Name.Name == "main" && p.opt.Provider(dir) {
		if info, err := p.repo.Stat(path.Join(dir, "default.pgo")); err == nil && info.Mode().IsRegular() {
			p.lx67Keep(path.Join(dir, "default.pgo"), dir, "", lx67KindPGO, base)
		}
	}
	for _, c := range pf.dirs {
		line := pf.fset.PositionFor(c.Pos(), false).Line
		d, ok := ast.ParseDirective(c.Pos(), c.Text)
		if !ok || d.Tool != "go" {
			continue
		}
		switch d.Name {
		case "embed":
			if strings.HasSuffix(name, "_test.go") && !root {
				continue
			}
			args, err := d.ParseArgs()
			if err != nil || len(args) == 0 || !hasEmbed {
				p.lx67Stop(lx67U4Embed, name, line, "directive")
				continue
			}
			for _, a := range args {
				p.lx67Embed(name, dir, a.Arg, line, base, root)
			}
		case "linkname":
			fields := strings.Fields(d.Args)
			if len(fields) != 2 {
				continue
			}
			target := fields[1]
			slash := strings.LastIndexByte(target, '/')
			dot := strings.IndexByte(target[slash+1:], '.')
			if dot < 0 {
				continue
			}
			pkg := target[:slash+1+dot]
			if _, local := importSuffix(pkg, p.res.Module); !local {
				continue
			}
			if to, ok := p.lx67Resolve(&cfg, dir, pkg, name, line, false); ok && p.opt.Provider(to) {
				p.res.Sizes.LinknameProvider++
				if to != dir {
					reach(lx67Step{File: name, Line: line, Kind: lx67KindLink}, to, base)
				}
			}
		}
	}
}

func (p *lx67Proto) lx67Keep(name, unit, label, kind string, chain []lx67Step) {
	if _, ok := p.kept[name]; ok {
		return
	}
	p.kept[name] = lx67Kept{Path: name, Unit: unit, Label: label, Reason: kind, Chain: chain}
}

// expand keeps a needed directory as one unit (E3) and follows its
// admitted non-test Go files (E4).
func (p *lx67Proto) lx67Expand(dir string, chain []lx67Step, reach func(lx67Step, string, []lx67Step)) {
	entries, code := packageEntries(p.repo, dir)
	if code != "" {
		p.lx67Stop(lx67U6Unread, dir, 0, string(code))
		return
	}
	for _, e := range entries {
		name := e.Name()
		full := path.Join(dir, name)
		if e.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
			continue
		}
		if strings.HasSuffix(name, ".go") {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			if !e.Type().IsRegular() {
				p.lx67Stop(lx67U6Unread, full, 0, "irregular")
				continue
			}
			p.res.ProviderFiles++
			pf := p.lx67Parse(full)
			if pf.f == nil {
				// No package clause: admission is unknown, so the file
				// may be followed.
				p.lx67Stop(lx67U1Parse, full, 0, "")
				continue
			}
			label := lx67LabelNone
			if pf.admitted {
				label = lx67LabelSel
			}
			p.lx67Keep(full, dir, label, lx67KindUnit, chain)
			if pf.admitted {
				p.lx67Follow(full, pf, chain, reach, false)
			}
			continue
		}
		if nativeCompanion(name) {
			if !e.Type().IsRegular() {
				p.lx67Stop(lx67U6Unread, full, 0, "irregular")
				continue
			}
			p.lx67Keep(full, dir, "", lx67KindComp, chain)
			p.lx67NativeIncludes(full, dir)
		}
	}
}

// embed expands one pattern as cmd/go's resolveEmbed does (E5).
func (p *lx67Proto) lx67Embed(file, dir, pattern string, line int, chain []lx67Step, root bool) {
	glob, all := strings.CutPrefix(pattern, "all:")
	form := "literal file"
	switch {
	case strings.ContainsAny(glob, "*?[\\"):
		form = "glob"
	case all:
		form = "all: literal"
	}
	unknown := func(why string) { p.lx67Stop(lx67U4Embed, file, line, pattern+" ("+why+")") }
	if glob == "." || !fs.ValidPath(glob) {
		unknown("invalid pattern")
		return
	}
	if _, err := path.Match(glob, ""); err != nil {
		unknown("invalid pattern")
		return
	}
	if strings.ContainsAny(dir, "*?[\\") {
		unknown("directory name has glob characters")
		return
	}
	var matches []string
	if form == "glob" {
		m, err := fs.Glob(p.repo.view, path.Join(dir, glob))
		if err != nil {
			unknown("glob")
			return
		}
		matches = m
	} else {
		matches = []string{path.Join(dir, glob)}
	}
	var list []string
	for _, m := range matches {
		info, err := p.repo.Stat(m)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			unknown("symlink or irregular path")
			return
		}
		for d := m; len(d) > len(dir) && d != dir; d = path.Dir(d) {
			if _, err := p.repo.Stat(path.Join(d, "go.mod")); err == nil {
				unknown("in a nested module")
				return
			}
			switch path.Base(d) {
			case ".bzr", ".hg", ".git", ".svn":
				unknown("invalid name")
				return
			}
		}
		switch {
		case info.Mode().IsRegular():
			list = append(list, m)
		case info.IsDir():
			if form == "literal file" {
				form = "directory"
			} else if form == "all: literal" {
				form = "all: directory"
			}
			count := 0
			_ = fs.WalkDir(p.repo.view, m, func(q string, d fs.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				n := d.Name()
				if q != m {
					bad := n == ".bzr" || n == ".hg" || n == ".git" || n == ".svn" || module.CheckFilePath(n) != nil
					if bad || ((n[0] == '.' || n[0] == '_') && !all) {
						if d.IsDir() {
							return fs.SkipDir
						}
						return nil
					}
				}
				if d.IsDir() {
					if _, err := fs.Stat(p.repo.view, path.Join(q, "go.mod")); err == nil && q != m {
						return fs.SkipDir
					}
					return nil
				}
				if !d.Type().IsRegular() {
					return nil
				}
				count++
				list = append(list, q)
				return nil
			})
			if count == 0 {
				unknown("empty directory")
				return
			}
		default:
			unknown("irregular file")
			return
		}
	}
	p.res.Sizes.EmbedByForm[form]++
	if len(list) == 0 {
		unknown("matches nothing")
		return
	}
	for _, f := range list {
		if root && !p.lx67UnderProvider(f) {
			continue // an embed target of a root file is kept only inside the provider
		}
		p.lx67Keep(f, dir, "", lx67KindEmbed, append(slices.Clone(chain), lx67Step{File: file, Line: line, Kind: lx67KindEmbed}))
	}
}

// underProvider: a file lies inside the provider when its directory does.
func (p *lx67Proto) lx67UnderProvider(name string) bool { return p.opt.Provider(path.Dir(name)) }

// cgoPreamble checks the preamble of an import "C" for reach outside the
// package directory (U5) and sizes its forms (C4).
func (p *lx67Proto) lx67CgoPreamble(name, dir string, spec *ast.ImportSpec, pf *lx67File) {
	doc := spec.Doc
	if doc == nil {
		for _, d := range pf.f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.IMPORT && g.Pos() <= spec.Pos() && spec.End() <= g.End() && !g.Lparen.IsValid() {
				doc = g.Doc
			}
		}
	}
	if doc == nil {
		p.res.Sizes.CgoByForm["empty preamble"]++
		return
	}
	for _, c := range doc.List {
		text := c.Text
		if strings.HasPrefix(text, "//") {
			text = text[2:]
		} else {
			text = strings.TrimSuffix(strings.TrimPrefix(text, "/*"), "*/")
		}
		for _, l := range strings.Split(text, "\n") {
			p.lx67CLine(name, dir, strings.TrimSpace(l), pf.fset.PositionFor(c.Pos(), false).Line, true)
		}
	}
}

func (p *lx67Proto) lx67CLine(name, dir, l string, line int, preamble bool) {
	switch {
	case strings.HasPrefix(l, "#include") || strings.HasPrefix(l, "# include"):
		rest := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(l, "#")), "include"))
		if strings.HasPrefix(rest, "<") {
			if preamble {
				p.res.Sizes.CgoByForm["#include <system>"]++
			}
			return
		}
		if !strings.HasPrefix(rest, "\"") {
			return
		}
		inc, _, _ := strings.Cut(rest[1:], "\"")
		if preamble {
			p.res.Sizes.CgoByForm["#include \"quoted\""]++
		}
		target := path.Join(dir, inc)
		if strings.HasPrefix(inc, "/") || path.Dir(target) == dir && !strings.Contains(inc, "/") {
			return
		}
		if strings.HasPrefix(target, "../") || target == ".." {
			return // outside the tree
		}
		if _, err := p.repo.Stat(target); err == nil {
			p.lx67Stop(lx67U5Cgo, name, line, "#include \""+inc+"\"")
		}
	case preamble && strings.HasPrefix(l, "#cgo"):
		p.res.Sizes.CgoByForm["#cgo flags"]++
		for _, f := range strings.Fields(l) {
			var arg string
			switch {
			case strings.HasPrefix(f, "-I"):
				arg = f[2:]
			case strings.HasPrefix(f, "-L"):
				arg = f[2:]
			default:
				continue
			}
			if strings.Contains(arg, "${SRCDIR}") {
				p.res.Sizes.CgoByForm["#cgo -I/-L ${SRCDIR}"]++
				rel := strings.TrimPrefix(strings.TrimPrefix(arg, "${SRCDIR}"), "/")
				if rel == ".." || strings.HasPrefix(rel, "../") || strings.Contains(rel, "/..") {
					p.lx67Stop(lx67U5Cgo, name, line, f)
				}
				continue
			}
			if arg != "" && !strings.HasPrefix(arg, "/") {
				if _, err := p.repo.Stat(path.Join(dir, arg)); err == nil && path.Join(dir, arg) != dir {
					p.lx67Stop(lx67U5Cgo, name, line, f)
				}
			}
		}
	}
}

// nativeIncludes scans a kept C, header or assembly file for quoted
// includes that reach outside its directory.
func (p *lx67Proto) lx67NativeIncludes(name, dir string) {
	switch strings.ToLower(path.Ext(name)) {
	case ".c", ".h", ".s":
	default:
		return
	}
	src, code := readSource(p.repo, name)
	if code != "" {
		p.res.Skipped = append(p.res.Skipped, name)
		p.lx67Stop(lx67U6Unread, name, 0, string(code))
		return
	}
	for i, l := range strings.Split(string(src), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "#") {
			p.lx67CLine(name, dir, l, i+1, false)
		}
	}
}

func (p *lx67Proto) lx67Finish() *lx67Result {
	r := p.res
	r.Needed = slices.Sorted(func(yield func(string) bool) {
		for d := range p.needed {
			if !yield(d) {
				return
			}
		}
	})
	for _, k := range p.kept {
		r.Kept = append(r.Kept, k)
	}
	slices.SortFunc(r.Kept, func(a, b lx67Kept) int { return strings.Compare(a.Path, b.Path) })
	cmpStop := func(a, b lx67Stopper) int {
		return strings.Compare(a.Cause+"\x00"+a.File+"\x00"+strconv.Itoa(a.Line)+"\x00"+a.Raw, b.Cause+"\x00"+b.File+"\x00"+strconv.Itoa(b.Line)+"\x00"+b.Raw)
	}
	slices.SortFunc(r.Stoppers, cmpStop)
	slices.SortFunc(r.Unresolved, cmpStop)
	slices.Sort(r.Skipped)
	r.Skipped = slices.Compact(r.Skipped)
	slices.Sort(r.ConsumerDirs)
	r.Complete = len(r.Stoppers) == 0
	return r
}
