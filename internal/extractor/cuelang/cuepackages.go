package cuelang

import (
	"context"
	"maps"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/literal"
	"cuelang.org/go/cue/token"
)

// Package is the files a caller read for one CUE package. Nothing here reads a file system.
type Package struct {
	Name    string // the package an import asks for, or "" for the only one the folder declares
	Files   []PackageFile
	Imports map[string]*Package // by import path as written; nil is a package outside the tree
	Unread  string              // why the package was not read at all
}

// PackageFile is one file of a Package. With Unread set and Src present, the names Src declares are not judged.
type PackageFile struct {
	Path     string
	Src      []byte
	Unread   string
	Ancestor bool // from a folder above: it belongs only to a package the folder declares
}

// DiffSchemaPackages is DiffSchema over two packages of several files.
func DiffSchemaPackages(ctx context.Context, before, after *Package) SchemaDiff {
	cc := cuecontext.New()
	var unread []SchemaUnread
	var sides [2]deltaSide
	for i, p := range []*Package{before, after} {
		l := &packageLoader{cc: cc, side: []string{"before", "after"}[i], sides: map[*Package]*deltaSide{}}
		side := l.read(p)
		side.value = l.build(cc, p, side)
		sides[i] = *side
		unread = append(unread, l.unread...)
	}
	slices.SortFunc(unread, func(a, b SchemaUnread) int {
		return strings.Compare(a.Side+"\x00"+a.File+"\x00"+a.Reason, b.Side+"\x00"+b.File+"\x00"+b.Reason)
	})
	unread = slices.Compact(unread)
	d := compareSides(ctx, cc, sides[0], sides[1])
	d.Unread = unread
	if len(unread) > 0 && len(d.Changes) == 0 {
		d.State, d.Changes = SchemaUnknown, nil
	}
	return d
}

type packageLoader struct {
	cc        *cue.Context
	side      string
	sides     map[*Package]*deltaSide
	unread    []SchemaUnread
	instances map[*Package]*build.Instance
}

func (l *packageLoader) gap(file, reason string) {
	l.unread = append(l.unread, SchemaUnread{Side: l.side, File: file, Reason: reason})
}

func (l *packageLoader) read(p *Package) *deltaSide {
	if s := l.sides[p]; s != nil {
		return s // an import cycle reads the side while it is still unread
	}
	side := &deltaSide{defs: map[string][]ast.Decl{}, decls: map[string][]ast.Decl{}, free: map[*ast.Ident]bool{},
		imports: map[*ast.ImportSpec]*deltaSide{}, file: map[ast.Decl]string{}, unreadNames: map[string]bool{},
		merge: true, unreadAll: true}
	l.sides[p] = side
	if p.Unread != "" {
		l.gap("", p.Unread)
		return side
	}
	all := false
	type parsed struct {
		PackageFile
		f *ast.File
	}
	var files []parsed
	size := 0
	own := map[string]bool{}
	for _, in := range p.Files {
		if size += len(in.Src); size > deltaMaxBytes {
			l.gap(in.Path, "read_limit")
			return side
		}
		if in.Src == nil && in.Unread != "" {
			l.gap(in.Path, in.Unread)
			all = true
			continue
		}
		f, refused, err := parseCUE(in.Path, in.Src)
		if refused != "" || err != nil {
			reason := "syntax_error"
			if refused != "" {
				reason = "read_limit"
			}
			l.gap(in.Path, reason)
			all = true
			continue
		}
		if name := f.PackageName(); name != "" && name != "_" && !in.Ancestor {
			own[name] = true
		}
		files = append(files, parsed{in, f})
	}
	name := p.Name
	switch {
	case name != "":
	case len(own) == 1:
		name = slices.Collect(maps.Keys(own))[0]
	case len(own) > 1:
		// Without a choice every definition of every package stays unknown.
		l.gap("", "package_choice")
		all = true
	}
	kept := files[:0]
	for _, f := range files {
		n := f.f.PackageName()
		if len(own) > 1 && p.Name == "" && n != "" || n == name || name == "" && !f.Ancestor {
			kept = append(kept, f)
		}
	}
	if len(kept) == 0 && !all {
		l.gap("", "load_failed")
		return side
	}
	stdlib := map[string]bool{}
	for _, in := range kept {
		for spec := range in.f.ImportSpecs() {
			path, err := literal.Unquote(spec.Path.Value)
			if err != nil {
				side.imports[spec] = &deltaSide{unreadAll: true}
				continue
			}
			target, known := p.Imports[path]
			first, _, _ := strings.Cut(path, "/")
			switch {
			case target != nil:
				side.imports[spec] = l.read(target)
			case known || strings.Contains(first, ".") ||
				l.cc.CompileString("import "+spec.Path.Value+"\n_x: "+path[strings.LastIndex(path, "/")+1:]).Err() != nil:
				l.gap(in.Path, "load_failed")
				side.imports[spec] = &deltaSide{unreadAll: true}
			case !stdlib[importName(spec, path)+"\x00"+path]:
				n := importName(spec, path)
				stdlib[n+"\x00"+path] = true
				side.decls[n] = append(side.decls[n], &ast.ImportDecl{Specs: []*ast.ImportSpec{spec}})
			}
		}
		if in.Unread != "" {
			l.gap(in.Path, in.Unread)
			names := &deltaSide{defs: map[string][]ast.Decl{}, decls: map[string][]ast.Decl{}}
			for _, d := range in.f.Decls {
				names.add(d)
			}
			for n := range maps.Keys(names.defs) {
				side.unreadNames[n] = true
			}
			for n := range maps.Keys(names.decls) {
				side.unreadNames[n] = true
			}
			all = all || len(names.loose) > 0
			continue
		}
		side.files = append(side.files, in.f)
		for _, d := range in.f.Decls {
			side.file[d] = in.Path
			side.add(d)
		}
	}
	for _, f := range side.files {
		for _, id := range f.Unresolved {
			// A name another file of the package declares is not the predeclared one.
			if side.defs[id.Name] == nil && side.decls[id.Name] == nil || side.imported(id.Name) {
				side.free[id] = true
			}
		}
	}
	side.unreadAll = all
	return side
}

func importName(spec *ast.ImportSpec, path string) string {
	if spec.Name != nil {
		return spec.Name.Name
	}
	return path[strings.LastIndexAny(path, "/:")+1:]
}

// imported says that name is declared by standard library imports only.
func (s *deltaSide) imported(name string) bool {
	decls := s.decls[name]
	if len(decls) == 0 {
		return false
	}
	_, ok := decls[0].(*ast.ImportDecl)
	return ok
}

// build compiles the declarations that could be read. A declaration that reaches an unread one is left out, so it
// does not spoil the others.
func (l *packageLoader) build(cc *cue.Context, root *Package, side *deltaSide) cue.Value {
	ctxt := build.NewContext()
	l.instances = map[*Package]*build.Instance{}
	var instance func(p *Package) *build.Instance
	instance = func(p *Package) *build.Instance {
		if i := l.instances[p]; i != nil {
			return i
		}
		s := l.sides[p]
		i := ctxt.NewInstance("", func(_ token.Pos, path string) *build.Instance {
			if target := p.Imports[path]; target != nil {
				return instance(target)
			}
			return nil
		})
		l.instances[p] = i
		for _, f := range s.files {
			var decls []ast.Decl
			used := map[*ast.ImportSpec]bool{}
			for _, d := range f.Decls {
				switch d.(type) {
				case *ast.ImportDecl:
					continue
				case *ast.Package:
				default:
					if s.reachesUnread(d) {
						continue
					}
				}
				ast.Walk(d, func(n ast.Node) bool {
					if id, ok := n.(*ast.Ident); ok {
						if spec, ok := id.Node.(*ast.ImportSpec); ok {
							used[spec] = true
						}
					}
					return true
				}, nil)
				decls = append(decls, d)
			}
			var specs []*ast.ImportSpec
			for spec := range f.ImportSpecs() {
				if used[spec] {
					specs = append(specs, spec)
				}
			}
			if len(specs) > 0 {
				at := 0
				if len(decls) > 0 {
					if _, ok := decls[0].(*ast.Package); ok {
						at = 1
					}
				}
				decls = slices.Insert(decls, at, ast.Decl(&ast.ImportDecl{Specs: specs}))
			}
			// A file the builder refuses leaves its definitions without a value, which reads unknown.
			_ = i.AddSyntax(&ast.File{Filename: f.Filename, Decls: decls})
		}
		_ = i.Complete()
		return i
	}
	return cc.BuildInstance(instance(root))
}
