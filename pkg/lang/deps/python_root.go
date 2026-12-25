package deps

import (
	"path"
	"strings"
)

// pythonSourceRoot is the one folder a declaration may name.
const pythonSourceRoot = "src"

// pythonDeclaredRoot returns the package root that the nearest pyproject.toml
// at or above dir declares, or "" when names bind as with no declaration: no
// manifest, one that cannot be read, no declaration, two that disagree, a
// root other than src, or a src that is not a plain folder without an
// initializer. setup.py is code and is not read.
func (p *pythonPaths) pythonDeclaredRoot(dir string) string {
	if root, ok := p.roots[dir]; ok {
		return root
	}
	root := ""
	if entry := p.directory(dir).entries["pyproject.toml"]; entry != nil {
		if entry.Type().IsRegular() {
			root = p.pythonManifestRoot(dir)
		}
	} else if dir != "." && !p.directory(dir).gap {
		root = p.pythonDeclaredRoot(path.Dir(dir))
	}
	p.roots[dir] = root
	return root
}

func (p *pythonPaths) pythonManifestRoot(project string) string {
	manifest, code := rustReadTOML(p.repo, path.Join(project, "pyproject.toml"))
	if code != "" {
		return ""
	}
	declared := p.pythonDeclarationsOfRoot(project, manifest)
	if len(declared) != 1 || !declared[pythonSourceRoot] {
		return ""
	}
	entry := p.directory(project).entries[pythonSourceRoot]
	if entry == nil || !entry.IsDir() {
		return ""
	}
	root := path.Join(project, pythonSourceRoot)
	contents := p.directory(root)
	if !contents.complete {
		return ""
	}
	for name := range contents.entries {
		stem, _, _ := strings.Cut(name, ".")
		if strings.EqualFold(stem, "__init__") && pythonAbsenceSuffixes[strings.ToLower(path.Ext(name))] {
			return ""
		}
	}
	return root
}

// pythonDeclarationsOfRoot collects every root the build tools' tables name,
// relative to the project. A shape that names no single folder reads "?", so
// that it disagrees with src.
func (p *pythonPaths) pythonDeclarationsOfRoot(project string, manifest map[string]any) map[string]bool {
	roots := map[string]bool{}
	add := func(value any) {
		s, ok := value.(string)
		if !ok {
			s = "?"
		}
		roots[path.Clean(s)] = true
	}
	// within adds the folder that holds a package written as a path.
	within := func(value any) {
		if s, ok := value.(string); ok {
			add(path.Dir(path.Clean(s)))
		} else {
			add(nil)
		}
	}
	at := func(keys ...string) any {
		var value any = manifest
		for _, key := range keys {
			table, _ := value.(map[string]any)
			value = table[key]
		}
		return value
	}

	if find, ok := at("tool", "setuptools", "packages", "find").(map[string]any); ok {
		where, _ := find["where"].([]any)
		if len(where) == 0 {
			add(".")
		}
		for _, w := range where {
			add(w)
		}
	}
	dirs, _ := at("tool", "setuptools", "package-dir").(map[string]any)
	for name, value := range dirs {
		s, _ := value.(string)
		suffix := strings.ReplaceAll(name, ".", "/")
		switch {
		case name == "":
			add(value)
		case path.Clean(s) == suffix:
			add(".")
		case strings.HasSuffix(path.Clean(s), "/"+suffix):
			add(strings.TrimSuffix(path.Clean(s), "/"+suffix))
		default:
			add(nil)
		}
	}
	for _, build := range []any{at("tool", "hatch", "build"), at("tool", "hatch", "build", "targets", "wheel")} {
		table, _ := build.(map[string]any)
		switch sources := table["sources"].(type) {
		case []any:
			for _, s := range sources {
				add(s)
			}
		case map[string]any:
			for from, to := range sources {
				if to == "" {
					add(from)
				} else {
					add(nil)
				}
			}
		}
		packages, _ := table["packages"].([]any)
		for _, pkg := range packages {
			within(pkg)
		}
	}
	packages, _ := at("tool", "poetry", "packages").([]any)
	for _, pkg := range packages {
		table, _ := pkg.(map[string]any)
		if from, ok := table["from"]; ok {
			add(from)
		} else {
			add(".")
		}
	}
	for _, dir := range []any{at("tool", "pdm", "package-dir"), at("tool", "pdm", "build", "package-dir")} {
		if dir != nil {
			add(dir)
		}
	}

	// flit and uv name a module, and the tree says where it is.
	module := func(name string) {
		if !pythonIdentifier(name) {
			add(nil)
			return
		}
		src := path.Join(project, pythonSourceRoot, name)
		if p.directory(path.Join(project, pythonSourceRoot)).entries[name] != nil {
			if regular, gap := p.initializer(src, false); regular && !gap {
				add(pythonSourceRoot)
			}
		}
		flat := p.directory(project).entries
		if flat[name] != nil || flat[name+".py"] != nil {
			add(".")
		}
	}
	if name, ok := at("tool", "flit", "module", "name").(string); ok {
		module(name)
	}
	if backend, _ := at("build-system", "build-backend").(string); backend == "uv_build" {
		if root := at("tool", "uv", "build-backend", "module-root"); root != nil && root != pythonSourceRoot {
			add(root)
		} else if name, ok := at("tool", "uv", "build-backend", "module-name").(string); ok {
			module(name)
		} else {
			project, _ := at("project", "name").(string)
			module(strings.ToLower(strings.NewReplacer("-", "_", ".", "_").Replace(project)))
		}
	}
	return roots
}
