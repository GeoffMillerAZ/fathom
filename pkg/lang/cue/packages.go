package cue

import (
	"context"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor/cuelang"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	maxPackages = 128 // per side
	moduleFile  = "cue.mod/module.cue"
)

var buildTag = regexp.MustCompile(`(?m)^[ \t]*@if\(`)

// ImportReader says which files each import path of one file reaches, and which paths are not resolved.
// deps.CUEImports is one. It is passed in because this package cannot import pkg/lang/deps without a cycle.
type ImportReader func(ctx context.Context, repo fs.FS, name string, src []byte) (targets map[string][]string, unresolved []string)

// DiffSchemaPackages is DiffSchema over the package written in two folders, each a slash path in its repository.
// Imports inside the module are read from the same repository through imports, and are unknown when it is nil.
// Nothing is read from the network.
func DiffSchemaPackages(ctx context.Context, before, after fs.FS, beforeDir, afterDir string, imports ImportReader) SchemaDiff {
	sides := [2]*cuelang.Package{}
	for i, side := range []struct {
		repo fs.FS
		dir  string
	}{{before, beforeDir}, {after, afterDir}} {
		l := &folderLoader{ctx: ctx, repo: side.repo, reader: imports, packages: map[string]*cuelang.Package{}}
		// Without a module the folder is read alone.
		stop, ok := l.moduleRoot(side.dir)
		if !ok {
			stop = side.dir
		}
		sides[i] = l.load("", stop, side.dir)
	}
	return cuelang.DiffSchemaPackages(ctx, sides[0], sides[1])
}

type folderLoader struct {
	ctx      context.Context
	repo     fs.FS
	reader   ImportReader
	packages map[string]*cuelang.Package
}

func (l *folderLoader) moduleRoot(dir string) (string, bool) {
	for ; fs.ValidPath(dir); dir = path.Dir(dir) {
		if info, err := fs.Stat(l.repo, path.Join(dir, moduleFile)); err == nil && info.Mode().IsRegular() {
			return dir, true
		}
		if dir == "." {
			break
		}
	}
	return "", false
}

// load reads package name from dirs and from the folders above each of them up to stop.
func (l *folderLoader) load(name, stop string, dirs ...string) *cuelang.Package {
	key := name + "\x00" + strings.Join(dirs, "\x00")
	if p := l.packages[key]; p != nil {
		return p
	}
	p := &cuelang.Package{Name: name, Imports: map[string]*cuelang.Package{}}
	if len(l.packages) >= maxPackages || l.ctx.Err() != nil {
		p.Unread = "read_limit"
		return p
	}
	l.packages[key] = p
	found := false
	for _, dir := range dirs {
		for at, ancestor := dir, false; fs.ValidPath(at); at, ancestor = path.Dir(at), true {
			entries, err := fs.ReadDir(l.repo, at)
			found = found || err == nil && !ancestor
			for _, e := range entries {
				n := e.Name()
				if e.IsDir() || path.Ext(n) != ".cue" || strings.HasPrefix(n, "_") || strings.HasPrefix(n, ".") ||
					strings.HasSuffix(n, "_test.cue") || strings.HasSuffix(n, "_tool.cue") {
					continue
				}
				p.Files = append(p.Files, l.file(path.Join(at, n), e.Type().IsRegular(), ancestor))
			}
			if at == stop || at == "." {
				break
			}
		}
	}
	if !found {
		p.Unread = "load_failed"
		return p
	}
	slices.SortFunc(p.Files, func(a, b cuelang.PackageFile) int { return strings.Compare(a.Path, b.Path) })
	size := 0
	for _, f := range p.Files {
		// The limit of the folder is checked before the imports of its files are followed.
		if size += len(f.Src); size > lang.DefaultMaxFileBytes || len(f.Src) == 0 {
			continue
		}
		l.imports(p, f)
	}
	return p
}

func (l *folderLoader) file(name string, regular, ancestor bool) cuelang.PackageFile {
	out := cuelang.PackageFile{Path: name, Ancestor: ancestor, Unread: "load_failed"}
	if !regular {
		return out
	}
	f, err := l.repo.Open(name)
	if err != nil {
		return out
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, lang.DefaultMaxFileBytes+1))
	switch {
	case err != nil:
		return out
	case len(src) > lang.DefaultMaxFileBytes:
		out.Unread = "read_limit"
		return out
	}
	out.Src, out.Unread = src, ""
	if buildTag.Match(src) {
		out.Unread = "build_tag"
	}
	return out
}

// imports loads the packages that the edges of one file reach.
func (l *folderLoader) imports(p *cuelang.Package, file cuelang.PackageFile) {
	if l.reader == nil {
		return
	}
	targets, unresolved := l.reader(l.ctx, l.repo, file.Path, file.Src)
	for _, raw := range unresolved {
		p.Imports[raw] = nil
		delete(targets, raw)
	}
	root, ok := l.moduleRoot(path.Dir(file.Path))
	for raw, files := range targets {
		var dirs []string
		for _, f := range files {
			dirs = append(dirs, path.Dir(f))
		}
		if _, done := p.Imports[raw]; done || !ok {
			continue
		}
		bare, name, qualified := strings.Cut(raw, ":")
		bare, _, _ = strings.Cut(bare, "@")
		if !qualified {
			name = path.Base(bare)
		}
		slices.Sort(dirs)
		dirs = slices.Compact(dirs)
		stop := root
		// A vendored package is read from every tree under cue.mod that holds it.
		if vendor := path.Join(root, "cue.mod"); strings.HasPrefix(dirs[0], vendor+"/") {
			dirs, stop = nil, vendor
			for _, tree := range []string{"gen", "pkg", "usr"} {
				dir := path.Join(vendor, tree, bare)
				if _, err := fs.Stat(l.repo, dir); err == nil {
					dirs = append(dirs, dir)
				}
			}
		} else {
			// The deepest folder reaches the others on its way up.
			dirs = dirs[len(dirs)-1:]
		}
		p.Imports[raw] = l.load(name, stop, dirs...)
	}
}
