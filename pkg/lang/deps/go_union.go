package deps

// LX-67 union read (docs/design/minimal-vendoring-needs-go.md, section Shape).
// Needs (needs.go) reads through it; it is not exported. It is the
// reader's own Go read with two switches, the union flag and an observer, and
// shares the reader's path checks, bounded reads, module configuration and
// import resolution. No public caller sets either switch, so the public
// reader's output does not change by one byte (bar B7).

import (
	"context"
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

// newGoUnion returns the Go reader's union read of the tree fsys for Needs.
// It reads under the reader's bounds, never follows a symlink and runs no
// tool. The public reader is unchanged by it.
func newGoUnion(ctx context.Context, fsys fs.FS) *goUnion {
	return &goUnion{ctx: ctx, repo: repositoryFS{view: fsys}, files: map[string]*needsGoFile{},
		configs: map[string]goConfig{}, packages: map[[2]string]bool{}, listing: map[string]string{}}
}

// goObserver records what the union read observes at the reader's unknown
// sites, and carries the union read's target rule.
type goObserver struct {
	union   *goUnion
	command bool // a tool line: a main package is a target
	codes   []string
	dir     string // the package directory an import resolved to
}

func (o *goObserver) unknown(code UnknownCode) { o.codes = append(o.codes, string(code)) }

// importTarget decides whether a module directory is an import target: the
// public rule (packageSources), or in union mode a directory holding any Go
// file the "any tag" rule admits.
func (g goRead) importTarget(dir string, pending *[]string) bool {
	if !g.union {
		return g.scanPackageSources(dir, "", "", false, pending)
	}
	if g.obs == nil {
		return g.packageSources(dir, "", "", false)
	}
	return g.obs.union.unionPackage(dir, !g.obs.command)
}

type goUnion struct {
	ctx      context.Context
	repo     repositoryFS
	files    map[string]*needsGoFile
	configs  map[string]goConfig
	packages map[[2]string]bool
	listing  map[string]string // directory -> packageEntries code
}

func (u *goUnion) Companion(name string) bool { return nativeCompanion(name) }

func (u *goUnion) ValidImport(p string) bool { return module.CheckImportPath(p) == nil }

func (u *goUnion) ValidFileName(name string) bool { return module.CheckFilePath(name) == nil }

func (u *goUnion) Stat(name string) (fs.FileInfo, error) { return u.repo.Stat(name) }

func (u *goUnion) Read(name string) ([]byte, string) {
	src, code := readSource(u.repo, name)
	return src, string(code)
}

func (u *goUnion) scratch(dir string, obs *goObserver) goRead {
	out := newResult(path.Join(dir, "x.go"), "go")
	return goRead{ctx: u.ctx, repo: u.repo, out: &out, union: true, obs: obs}
}

func (u *goUnion) unionConfig(dir string) goConfig {
	if c, ok := u.configs[dir]; ok {
		return c
	}
	g := u.scratch(dir, &goObserver{union: u})
	c := g.config(dir)
	u.configs[dir] = c
	return c
}

func (u *goUnion) Module(dir string) needsGoModule {
	cfg := u.unionConfig(dir)
	m := needsGoModule{Dir: cfg.dir, Ambiguous: cfg.ambiguous}
	if cfg.manifest == nil {
		if cfg.dir != "" {
			src, code := readSource(u.repo, path.Join(cfg.dir, "go.mod"))
			if code == "" {
				m.Path = modfile.ModulePath(src)
				m.Broken = "unparsable"
			} else {
				m.Broken = string(code)
			}
		}
		return m
	}
	m.Path = cfg.manifest.Module.Mod.Path
	for _, tool := range cfg.manifest.Tool {
		line := 0
		if tool.Syntax != nil {
			line = tool.Syntax.Start.Line
		}
		m.Tools = append(m.Tools, needsGoImport{Raw: tool.Path, Line: line})
	}
	for _, r := range cfg.manifest.Require {
		m.Requires = append(m.Requires, r.Mod.Path)
	}
	slices.Sort(m.Requires)
	for _, r := range cfg.manifest.Replace {
		line := 0
		if r.Syntax != nil {
			line = r.Syntax.Start.Line
		}
		m.Replaces = append(m.Replaces, needsReplace{
			module: r.Old.Path, version: r.Old.Version, target: r.New.Path, targetVersion: r.New.Version, line: line,
		})
	}
	return m
}

func (u *goUnion) Resolve(fromDir, raw string, line int, command bool) needsGoResolution {
	obs := &goObserver{union: u, command: command}
	g := u.scratch(fromDir, obs)
	cfg := u.unionConfig(fromDir)
	if module := cfg.manifest; module != nil {
		if _, local := importSuffix(raw, module.Module.Mod.Path); local && cfg.refusesImport(raw) {
			g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain, DecideConfigFile)
			return needsGoResolution{Codes: obs.codes}
		}
	}
	g.resolveImport(&cfg, fromDir, raw, line)
	return needsGoResolution{Dir: obs.dir, Codes: obs.codes}
}

// unionPackage reports whether dir holds a non-test Go file the union rule
// admits; an import target also needs it not to be a main package.
func (u *goUnion) unionPackage(dir string, importable bool) bool {
	found, _ := u.PackageState(dir, importable)
	return found
}

// PackageState is unionPackage with the reader's code when the directory
// cannot be listed whole ("" when it was).
func (u *goUnion) PackageState(dir string, importable bool) (bool, string) {
	key := [2]string{dir, strconv.FormatBool(importable)}
	if v, ok := u.packages[key]; ok {
		return v, u.listing[dir]
	}
	found := false
	entries, code := packageEntries(u.repo, dir)
	u.listing[dir] = string(code)
	if code == "" {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") ||
				strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				continue
			}
			f := u.File(path.Join(dir, name))
			// A file the reader could not read, or an admitted file whose
			// header does not parse, leaves the package undecided: the
			// directory is a target, and expanding it states the stopper
			// (U1, U6 or U7) instead of an unresolved import.
			if f.Skip != "" || (f.Admitted && !f.Header) {
				found = true
				break
			}
			if !f.Admitted || f.Package == "documentation" || (importable && f.Package == "main") {
				continue
			}
			found = true
			break
		}
	}
	u.packages[key] = found
	return found, string(code)
}

// File reads one Go file under the reader's bounds. Imports come from an
// import-only parse, as the toolchain reads them, so a syntax error after the
// imports changes nothing; directives come from a lexical scan.
func (u *goUnion) File(name string) needsGoFile {
	if f, ok := u.files[name]; ok {
		return *f
	}
	f := &needsGoFile{}
	u.files[name] = f
	base := path.Base(name)
	if strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") || !validTreePath(name) {
		f.Skip = string(UnknownUnsupportedConstruct)
		return *f
	}
	src, code := readSource(u.repo, name)
	if code != "" {
		f.Skip = string(code)
		return *f
	}
	// The header rule needs no parse, so a file whose package clause does
	// not parse is still admitted or not, and only a followed one is U1.
	f.Admitted, f.Ignore = goUnionAdmits(src)
	f.Conditional = goConditionalName(base)
	directives, constraintComment := goFileComments(name, src)
	f.targetConflict = f.Admitted && constraintComment && !goSomeBuild(base, src)
	if constraintComment && !f.Conditional {
		full, _ := parser.ParseFile(token.NewFileSet(), name, src, parser.ParseComments|parser.SkipObjectResolution)
		f.Conditional = full != nil && hasBuildConstraint(full)
	}
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, name, src, parser.ImportsOnly|parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		parsed, err = parser.ParseFile(token.NewFileSet(), name, src, parser.PackageClauseOnly|parser.ParseComments)
		if err != nil {
			return *f
		}
	} else {
		f.Header = true
		for _, spec := range parsed.Imports {
			raw, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				f.Header = false
				continue
			}
			line := fset.PositionFor(spec.Path.Pos(), false).Line
			f.Imports = append(f.Imports, needsGoImport{Raw: raw, Line: line})
			if raw == "C" {
				f.Conditional = true
				f.Cgo = append(f.Cgo, cgoPreamble(parsed, spec, fset)...)
			}
		}
		f.Directives = directives
	}
	f.Package = parsed.Name.Name
	return *f
}

func cgoPreamble(f *ast.File, spec *ast.ImportSpec, fset *token.FileSet) []needsGoComment {
	doc := spec.Doc
	if doc == nil {
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.IMPORT && g.Pos() <= spec.Pos() && spec.End() <= g.End() && !g.Lparen.IsValid() {
				doc = g.Doc
			}
		}
	}
	if doc == nil {
		return nil
	}
	var out []needsGoComment
	for _, c := range doc.List {
		start := fset.PositionFor(c.Pos(), false).Line
		text := c.Text
		if strings.HasPrefix(text, "//") {
			out = append(out, needsGoComment{Line: start, Text: text[2:]})
			continue
		}
		text = strings.TrimSuffix(strings.TrimPrefix(text, "/*"), "*/")
		for i, l := range strings.Split(text, "\n") {
			out = append(out, needsGoComment{Line: start + i, Text: l})
		}
	}
	return out
}

// goFileComments lists the //go: line comments and screens for build
// constraints. The full parse is only needed when a constraint is seen.
func goFileComments(name string, src []byte) (directives []needsGoComment, buildConstraint bool) {
	fset := token.NewFileSet()
	var s scanner.Scanner
	file := fset.AddFile(name, -1, len(src))
	s.Init(file, src, nil, scanner.ScanComments)
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			return directives, buildConstraint
		}
		if tok != token.COMMENT {
			continue
		}
		if strings.HasPrefix(lit, "//go:") {
			directives = append(directives, needsGoComment{Line: file.Line(pos), Text: lit})
		}
		buildConstraint = buildConstraint || constraint.IsGoBuild(lit) || constraint.IsPlusBuild(lit)
	}
}

// goUnionAdmits applies the toolchain's "any tag" rule (cmd/go's eval with
// the "*" tag set) to the file header, as cmd/go/internal/imports reads it:
// the leading comments up to the package clause. A //go:build line there,
// doc comment included, controls; where several are present the last one
// decides (the toolchain refuses such a package). Otherwise each +build line
// of the leading comment block that a blank line ends counts.
func goUnionAdmits(src []byte) (admitted, ignore bool) {
	goBuild, plus := goHeader(src)
	var exprs []constraint.Expr
	if goBuild != "" {
		x, err := constraint.Parse(goBuild)
		if err != nil {
			return false, false
		}
		exprs = append(exprs, x)
	} else {
		for _, line := range plus {
			if x, err := constraint.Parse(line); err == nil {
				exprs = append(exprs, x)
			}
		}
	}
	admitted = true
	for _, x := range exprs {
		ignore = ignore || goNamesTag(x, "ignore")
		admitted = admitted && goAnyTag(x, true)
	}
	return admitted, ignore
}

// goHeader follows cmd/go/internal/imports parseFileHeader: it returns the
// last //go:build line of the leading comments and the +build lines of the
// header up to the last blank line before the first non-comment text.
func goHeader(content []byte) (string, []string) {
	end := 0
	p := string(content)
	ended, inSlashStar := false, false
	goBuild := ""
Lines:
	for len(p) > 0 {
		line := p
		if i := strings.IndexByte(line, '\n'); i >= 0 {
			line, p = line[:i], p[i+1:]
		} else {
			p = ""
		}
		line = strings.TrimSpace(line)
		if len(line) == 0 && !ended {
			end = len(content) - len(p)
			continue
		}
		if !strings.HasPrefix(line, "//") {
			ended = true
		}
		if !inSlashStar && constraint.IsGoBuild(line) {
			goBuild = line
		}
		for len(line) > 0 {
			if inSlashStar {
				if i := strings.Index(line, "*/"); i >= 0 {
					inSlashStar = false
					line = strings.TrimSpace(line[i+2:])
					continue
				}
				continue Lines
			}
			if strings.HasPrefix(line, "//") {
				continue Lines
			}
			if strings.HasPrefix(line, "/*") {
				inSlashStar = true
				line = strings.TrimSpace(line[2:])
				continue
			}
			break Lines
		}
	}
	header := string(content[:end])
	var plus []string
	for _, line := range strings.Split(header, "\n") {
		line = strings.TrimSpace(line)
		if constraint.IsPlusBuild(line) {
			plus = append(plus, line)
		}
	}
	return goBuild, plus
}

func goNamesTag(x constraint.Expr, tag string) bool {
	switch x := x.(type) {
	case *constraint.TagExpr:
		return x.Tag == tag
	case *constraint.NotExpr:
		return goNamesTag(x.X, tag)
	case *constraint.AndExpr:
		return goNamesTag(x.X, tag) || goNamesTag(x.Y, tag)
	case *constraint.OrExpr:
		return goNamesTag(x.X, tag) || goNamesTag(x.Y, tag)
	}
	return false
}

// goAnyTag is cmd/go's eval with the "*" tag set: a tag other than ignore is
// satisfied in whichever polarity the place asks for.
func goAnyTag(x constraint.Expr, prefer bool) bool { return goTagHolds(x, prefer, nil) }

// goTagHolds is goAnyTag where known, if given, fixes the value of the tags it
// answers for.
func goTagHolds(x constraint.Expr, prefer bool, known func(string) (bool, bool)) bool {
	switch x := x.(type) {
	case *constraint.TagExpr:
		if known != nil {
			if holds, fixed := known(x.Tag); fixed {
				return holds
			}
		}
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
		return !goTagHolds(x.X, !prefer, known)
	case *constraint.AndExpr:
		return goTagHolds(x.X, prefer, known) && goTagHolds(x.Y, prefer, known)
	case *constraint.OrExpr:
		return goTagHolds(x.X, prefer, known) || goTagHolds(x.Y, prefer, known)
	}
	return false
}
