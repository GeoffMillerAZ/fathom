package deps

import (
	"path"
	"slices"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
)

// The Rust reader's manifest side (LX-14 E1, E5 to E7). Manifests are read as
// data: no cargo, no network, no toolchain. Every shape outside the plain forms
// below is reported, never guessed.

const (
	rustCratesIO       = "registry+https://github.com/rust-lang/crates.io-index"
	rustCratesIOSparse = "sparse+https://index.crates.io/"
	rustMaxMembers     = 256
)

// cargoDep is one dependency key's reading across every table of a manifest.
type cargoDep struct {
	pkg     string // package name (the key, or `package =`)
	path    string // repository path of a `path =` dependency's directory
	gap     bool   // a source or shape outside the exact core
	missing bool   // a path outside the root
}

type cargoPackage struct {
	dir        string // repository-relative directory ("." for the root)
	name       string
	libName    string
	libRoot    string // repository path of the lib root, "" when the package has none
	edition    string
	editionOK  bool
	inherited  bool   // `edition.workspace = true`: the workspace root supplies it (round 2 item 7)
	build      string // "", "default", "none" or "gap"
	roots      map[string]bool
	ownEdition map[string]bool // target roots whose table sets its own edition (round 2 A4)
	deps       map[string]*cargoDep
	gap        bool // the manifest has a shape the core does not read
}

type cargoWorkspace struct {
	dir     string
	edition string                   // the literal edition of [workspace.package], "" otherwise
	members map[string]*cargoPackage // lib name -> member
	lock    map[string][]cargoLockEntry
	lockOK  bool
	patched map[string]bool
	gap     bool
}

type cargoLockEntry struct{ version, source string }

// rustEdition admits the editions the core reads (2015 scoping is L8).
func rustEdition(e string) (string, bool) {
	switch e {
	case "2018", "2021", "2024":
		return e, true
	}
	return "", false
}

func rustReadTOML(repo repositoryFS, name string) (map[string]any, UnknownCode) {
	src, code := readSource(repo, name)
	if code != "" {
		return nil, code
	}
	var m map[string]any
	if toml.Unmarshal(src, &m) != nil {
		return nil, UnknownMissingConfig
	}
	return m, ""
}

func rustExists(repo repositoryFS, name string) bool {
	if !validPath(name) {
		return false
	}
	info, err := repo.Stat(name)
	return err == nil && info.Mode().IsRegular()
}

func rustDirExists(repo repositoryFS, name string) bool {
	if name == "." {
		return true
	}
	if !validPath(name) {
		return false
	}
	info, err := repo.Stat(name)
	return err == nil && info.IsDir()
}

// rustJoin joins a manifest-relative path. It refuses absolute paths and any
// result outside the root (T7).
func rustJoin(dir, rel string) (string, bool) {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, "\\") {
		return "", false
	}
	p := path.Clean(path.Join(dir, rel))
	if p == ".." || strings.HasPrefix(p, "../") || p == "/" {
		return "", false
	}
	return p, true
}

// rustFindPackage returns the nearest directory at or above dir holding a
// Cargo.toml with a [package] table.
func rustFindPackage(repo repositoryFS, dir string) (string, map[string]any, UnknownCode) {
	for d := dir; ; d = path.Dir(d) {
		name := path.Join(d, "Cargo.toml")
		if rustExists(repo, name) {
			m, code := rustReadTOML(repo, name)
			if code != "" {
				return "", nil, code
			}
			if _, ok := m["package"].(map[string]any); ok {
				return d, m, ""
			}
		}
		if d == "." {
			return "", nil, UnknownMissingConfig
		}
	}
}

func rustLoadPackage(repo repositoryFS, dir string, m map[string]any) *cargoPackage {
	p := &cargoPackage{dir: dir, roots: map[string]bool{}, ownEdition: map[string]bool{}, deps: map[string]*cargoDep{}}
	pt := m["package"].(map[string]any)
	p.name, _ = pt["name"].(string)
	if p.name == "" {
		p.gap = true
	}
	if _, ok := pt["workspace"]; ok {
		p.gap = true // an explicit workspace pointer
	}
	switch e := pt["edition"].(type) {
	case string:
		p.edition, p.editionOK = rustEdition(e)
	case map[string]any:
		p.inherited = len(e) == 1 && e["workspace"] == true
	}
	p.libName = strings.ReplaceAll(p.name, "-", "_")

	auto := func(key string) bool {
		v, ok := pt[key]
		if !ok {
			return true
		}
		b, isBool := v.(bool)
		if !isBool {
			p.gap = true
		}
		return b
	}
	targetPath := func(t map[string]any) string {
		v, ok := t["path"]
		if !ok {
			return ""
		}
		s, isString := v.(string)
		root, inside := rustJoin(dir, s)
		if !isString || !inside || !strings.HasSuffix(root, ".rs") {
			p.gap = true
			return ""
		}
		p.roots[root] = true
		return root
	}
	// A target table's own `edition` key: its files read unknown.
	ownEdition := func(t map[string]any, root string) {
		if _, ok := t["edition"]; ok && root != "" {
			p.ownEdition[root] = true
		}
	}
	// [lib]
	p.libRoot = ""
	if lib, ok := m["lib"]; ok {
		lt, isTable := lib.(map[string]any)
		if !isTable {
			p.gap = true
		} else {
			if n, ok := lt["name"]; ok {
				s, isString := n.(string)
				if !isString || s == "" {
					p.gap = true
				}
				p.libName = s
			}
			if v, ok := lt["path"].(string); ok {
				if root, inside := rustJoin(dir, v); inside {
					p.libRoot = root
				}
			}
			targetPath(lt)
		}
	}
	if p.libRoot == "" {
		if def := path.Join(dir, "src/lib.rs"); rustExists(repo, def) {
			p.libRoot = def
			p.roots[def] = true
		}
	}
	if lt, ok := m["lib"].(map[string]any); ok {
		if _, has := lt["edition"]; has && p.libRoot == "" {
			p.gap = true
		}
		ownEdition(lt, p.libRoot)
	}
	if def := path.Join(dir, "src/main.rs"); auto("autobins") && rustExists(repo, def) {
		p.roots[def] = true
	}
	for _, kind := range []string{"bin", "test", "example", "bench"} {
		v, ok := m[kind]
		if !ok {
			continue
		}
		arr, isArray := v.([]any)
		if !isArray {
			p.gap = true
			continue
		}
		for _, t := range arr {
			tt, isTable := t.(map[string]any)
			if !isTable {
				p.gap = true
				continue
			}
			if _, ok := tt["path"]; ok {
				root := targetPath(tt)
				ownEdition(tt, root)
				continue
			}
			// A table without `path` names a default location (rule h).
			name, _ := tt["name"].(string)
			if name == "" || strings.ContainsAny(name, "/\\") {
				p.gap = true
				continue
			}
			dirFor := map[string]string{"bin": "src/bin", "test": "tests", "example": "examples", "bench": "benches"}[kind]
			flat, nested := path.Join(dir, dirFor, name+".rs"), path.Join(dir, dirFor, name, "main.rs")
			switch fe, ne := rustExists(repo, flat), rustExists(repo, nested); {
			case fe && !ne:
				p.roots[flat] = true
				ownEdition(tt, flat)
			case ne && !fe:
				p.roots[nested] = true
				ownEdition(tt, nested)
			default:
				if !(kind == "bin" && (name == p.name) && rustExists(repo, path.Join(dir, "src/main.rs"))) {
					p.gap = true
				} else {
					ownEdition(tt, path.Join(dir, "src/main.rs"))
				}
			}
		}
	}
	for dirFor, key := range map[string]string{"src/bin": "autobins", "tests": "autotests", "examples": "autoexamples", "benches": "autobenches"} {
		if !auto(key) {
			continue
		}
		base := path.Join(dir, dirFor)
		if !rustDirExists(repo, base) {
			continue
		}
		entries, code := packageEntries(repo, base)
		if code != "" {
			p.gap = true
			continue
		}
		for _, e := range entries {
			name := e.Name()
			switch {
			case e.Type().IsRegular() && strings.HasSuffix(name, ".rs"):
				p.roots[path.Join(base, name)] = true
			case e.IsDir() && rustExists(repo, path.Join(base, name, "main.rs")):
				p.roots[path.Join(base, name, "main.rs")] = true
			}
		}
	}
	// E7: build scripts.
	switch v, ok := pt["build"]; {
	case !ok:
		if rustExists(repo, path.Join(dir, "build.rs")) {
			p.build = "default"
		}
	case v == false:
		p.build = "none"
	default:
		p.build = "gap"
	}
	// E5: dependency tables.
	addTables := func(t map[string]any) {
		for _, table := range []string{"dependencies", "dev-dependencies", "build-dependencies"} {
			v, ok := t[table]
			if !ok {
				continue
			}
			deps, isTable := v.(map[string]any)
			if !isTable {
				p.gap = true
				continue
			}
			for key, spec := range deps {
				p.addDep(dir, key, spec)
			}
		}
		for _, legacy := range []string{"dev_dependencies", "build_dependencies"} {
			if _, ok := t[legacy]; ok {
				p.gap = true
			}
		}
	}
	addTables(m)
	if tg, ok := m["target"]; ok {
		tt, isTable := tg.(map[string]any)
		if !isTable {
			p.gap = true
		}
		for _, v := range tt {
			vt, isTable := v.(map[string]any)
			if !isTable {
				p.gap = true
				continue
			}
			addTables(vt)
		}
	}
	return p
}

func (p *cargoPackage) addDep(dir, key string, spec any) {
	code := strings.ReplaceAll(key, "-", "_")
	d := &cargoDep{pkg: key}
	switch s := spec.(type) {
	case string:
	case map[string]any:
		for k, v := range s {
			switch k {
			case "version", "features", "optional", "default-features", "default_features", "public", "artifact", "lib", "target":
			case "package":
				name, ok := v.(string)
				if !ok || name == "" {
					d.gap = true
				}
				d.pkg = name
			case "path":
				rel, ok := v.(string)
				if !ok {
					d.gap = true
					continue
				}
				if p, inside := rustJoin(dir, rel); inside {
					d.path = p
				} else {
					d.missing = true
				}
			default: // git, registry, registry-index, workspace, branch, tag, rev, ...
				d.gap = true
			}
		}
	default:
		d.gap = true
	}
	if prev, ok := p.deps[code]; ok {
		if prev.pkg != d.pkg || prev.path != d.path || prev.gap != d.gap || prev.missing != d.missing {
			// One code name, two readings (E5a): read as a conflict.
			prev.gap = true
		}
		return
	}
	p.deps[code] = d
}

// rustLoadWorkspace reads the workspace that owns pkg: its literal members,
// its lock, and its [patch] and [replace] tables (E5, E6).
func rustLoadWorkspace(repo repositoryFS, pkg *cargoPackage, pkgManifest map[string]any) *cargoWorkspace {
	ws := &cargoWorkspace{members: map[string]*cargoPackage{}, patched: map[string]bool{}}
	wsDir, wsManifest := "", map[string]any(nil)
	for d := pkg.dir; ; d = path.Dir(d) {
		name := path.Join(d, "Cargo.toml")
		if rustExists(repo, name) {
			m := pkgManifest
			if d != pkg.dir {
				var code UnknownCode
				if m, code = rustReadTOML(repo, name); code != "" {
					ws.gap = true
					return ws
				}
			}
			if _, ok := m["workspace"]; ok {
				wsDir, wsManifest = d, m
				break
			}
		}
		if d == "." {
			break
		}
	}
	if wsDir == "" {
		ws.dir = pkg.dir
		ws.members[pkg.libName] = pkg
	} else {
		ws.dir = wsDir
		wt, isTable := wsManifest["workspace"].(map[string]any)
		if !isTable {
			ws.gap = true
			return ws
		}
		if wp, ok := wt["package"].(map[string]any); ok {
			if e, ok := wp["edition"].(string); ok {
				ws.edition, _ = rustEdition(e)
			}
		}
		if _, ok := wt["exclude"]; ok {
			ws.gap = true
		}
		var dirs []string
		if _, ok := wsManifest["package"]; ok {
			dirs = append(dirs, wsDir)
		}
		if v, ok := wt["members"]; ok {
			arr, isArray := v.([]any)
			if !isArray || len(arr) > rustMaxMembers {
				ws.gap = true
				return ws
			}
			for _, x := range arr {
				s, isString := x.(string)
				if !isString || strings.ContainsAny(s, "*?[]{}") {
					ws.gap = true // L6: member globs
					return ws
				}
				d, inside := rustJoin(wsDir, s)
				if !inside {
					ws.gap = true
					return ws
				}
				dirs = append(dirs, d)
			}
		}
		if !slices.Contains(dirs, pkg.dir) {
			ws.gap = true
			return ws
		}
		for _, d := range dirs {
			m := pkgManifest
			if d != pkg.dir {
				var code UnknownCode
				if m, code = rustReadTOML(repo, path.Join(d, "Cargo.toml")); code != "" {
					ws.gap = true
					return ws
				}
			}
			if _, ok := m["package"].(map[string]any); !ok {
				ws.gap = true
				return ws
			}
			member := pkg
			if d != pkg.dir {
				member = rustLoadPackage(repo, d, m)
			}
			if _, dup := ws.members[member.libName]; dup || member.libName == "" {
				ws.gap = true
				return ws
			}
			ws.members[member.libName] = member
		}
	}
	rootManifest := wsManifest
	if wsDir == "" {
		rootManifest = pkgManifest
	} else if wsDir != pkg.dir {
		for _, table := range []string{"patch", "replace"} {
			if _, ok := pkgManifest[table]; ok {
				ws.gap = true // ignored by cargo outside the root: not a plain form
			}
		}
	}
	for _, table := range []string{"patch", "replace"} {
		v, ok := rootManifest[table]
		if !ok {
			continue
		}
		t, isTable := v.(map[string]any)
		if !isTable {
			ws.gap = true
			continue
		}
		for _, src := range t {
			if st, ok := src.(map[string]any); ok && table == "patch" {
				for name := range st {
					ws.patched[name] = true
				}
			} else {
				ws.gap = true
			}
		}
	}
	// .cargo/config files at the workspace root and above can patch or
	// replace sources. Any such file outside the plain set is a gap.
	for d := ws.dir; ; d = path.Dir(d) {
		for _, name := range []string{".cargo/config.toml", ".cargo/config"} {
			full := path.Join(d, name)
			if !rustExists(repo, full) {
				continue
			}
			m, code := rustReadTOML(repo, full)
			if code != "" {
				ws.gap = true
				continue
			}
			for k := range m {
				switch k {
				case "target", "build", "resolver", "alias", "term", "profile", "env", "net", "http", "doc", "cargo-new", "future-incompat-report":
				default: // patch, source, paths, registries, ...
					ws.gap = true
				}
			}
		}
		if d == "." {
			break
		}
	}
	// The lock (E5e).
	lockName := path.Join(ws.dir, "Cargo.lock")
	if rustExists(repo, lockName) {
		m, code := rustReadTOML(repo, lockName)
		if code == "" {
			ws.lockOK = true
			ws.lock = map[string][]cargoLockEntry{}
			arr, _ := m["package"].([]any)
			for _, x := range arr {
				e, ok := x.(map[string]any)
				if !ok {
					ws.lockOK = false
					break
				}
				name, _ := e["name"].(string)
				version, _ := e["version"].(string)
				source, _ := e["source"].(string)
				ws.lock[name] = append(ws.lock[name], cargoLockEntry{version: version, source: source})
			}
		}
	}
	return ws
}

// lockedVersion returns the single crates.io entry the lock holds for pkg.
func (ws *cargoWorkspace) lockedVersion(pkg string) string {
	if !ws.lockOK {
		return ""
	}
	entries := ws.lock[pkg]
	if len(entries) != 1 {
		return ""
	}
	e := entries[0]
	if (e.source != rustCratesIO && e.source != rustCratesIOSparse) || !versionToken.MatchString(e.version) {
		return ""
	}
	return e.version
}
