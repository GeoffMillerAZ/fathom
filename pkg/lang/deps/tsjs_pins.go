package deps

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// proveNotLocal refuses an external answer for a dependency that the manifest
// takes from a folder of the tree, which the compiler would resolve to a file.
func (g *tsjsRead) proveNotLocal(pkg string) UnknownCode {
	spec := tsjsDependencySpec(g.sourceManifest.raw, pkg)
	protocol, rest, _ := strings.Cut(spec, ":")
	switch protocol {
	case "workspace":
		// An alias or a path names another manifest, and a link whose folder is
		// not known could hold this one.
		if strings.ContainsAny(rest, "@/") || strings.HasPrefix(rest, ".") ||
			g.repo.tsPackages != nil && slices.ContainsFunc(g.repo.tsPackages.links, func(l tsjsLink) bool { return l.target == "" }) {
			return UnknownUnresolvedAlias
		}
	case "link", "file", "portal":
		name := path.Join(path.Dir(g.sourceManifest.file), rest)
		if path.IsAbs(rest) || !validTreePath(name) && name != "." {
			return ""
		}
		if folder, code := g.probe(name, true); folder || code != "" {
			return UnknownUnresolvedAlias
		}
	}
	return ""
}

// packagePin gives the package that is installed for the dependency pkg of the
// nearest manifest, which an alias renames, and its version. The version is
// empty where it is not proven.
func (g *tsjsRead) packagePin(pkg string) (name, version string) {
	m := g.sourceManifest
	if m.file == "" {
		return pkg, ""
	}
	spec := tsjsDependencySpec(m.raw, pkg)
	if spec == "" {
		return pkg, ""
	}
	dir := path.Dir(m.file)
	root, ok := g.installRoot(dir)
	if !ok {
		return pkg, ""
	}
	manager, ok := g.lockManager(root)
	if !ok {
		return pkg, ""
	}
	switch manager {
	case "pnpm", "yarn":
		file := path.Join(root, "yarn.lock")
		if manager == "pnpm" {
			file = path.Join(root, "pnpm-lock.yaml")
		}
		lock := g.lockfile(file)
		if lock == nil {
			return pkg, ""
		}
		importer := dir
		if root != "." {
			importer = strings.TrimPrefix(strings.TrimPrefix(dir, root), "/")
		}
		if importer == "" {
			importer = "."
		}
		var got tsjsInstalled
		if manager == "pnpm" {
			got = g.pnpmPin(lock, root, importer, pkg, spec)
		} else {
			got = g.yarnPin(lock, root, importer, pkg, spec)
		}
		alias := strings.HasPrefix(spec, "npm:") || strings.HasPrefix(spec, "catalog:")
		if !tsjsExactVersion.MatchString(got.version) || !lockName.MatchString(got.name) ||
			got.name != pkg && !alias || tsjsExactVersion.MatchString(spec) && spec != got.version {
			return pkg, ""
		}
		return got.name, got.version
	}
	return pkg, g.npmPin(pkg, spec)
}

// installRoot is the folder whose lockfile installs the package in dir: the
// workspace root above that lists it, and dir itself otherwise.
func (g *tsjsRead) installRoot(dir string) (string, bool) {
	if _, pnpm, code := g.metadata(path.Join(dir, "pnpm-workspace.yaml")); pnpm || code != "" {
		return dir, code == ""
	}
	for above := dir; above != "."; {
		above = path.Dir(above)
		patterns, pnpm, code := g.workspacePatterns(above)
		if code != "" {
			return "", false
		}
		key := dir
		if above != "." {
			key = strings.TrimPrefix(dir, above+"/")
		}
		if patterns != nil {
			raw, err := json.Marshal(patterns)
			if err != nil {
				return "", false
			}
			if tsjsWorkspaceCovers(raw, key) {
				return above, true
			}
		}
		// pnpm takes the nearest pnpm-workspace.yaml and looks no further.
		if pnpm {
			break
		}
	}
	return dir, true
}

// lockManager is the package manager whose lockfile is in root, or empty where
// there is none. packageManager decides between two, and false says it did not.
func (g *tsjsRead) lockManager(root string) (string, bool) {
	var found []string
	for _, lock := range [][2]string{{"npm", "package-lock.json"}, {"pnpm", "pnpm-lock.yaml"}, {"yarn", "yarn.lock"}, {"bun", "bun.lock"}, {"bun", "bun.lockb"}} {
		exists, code := g.probe(path.Join(root, lock[1]), false)
		if code != "" {
			return "", false
		}
		if exists && !slices.Contains(found, lock[0]) {
			found = append(found, lock[0])
		}
	}
	switch len(found) {
	case 0:
		return "", true
	case 1:
		return found[0], true
	}
	data, _, code := g.metadata(path.Join(root, "package.json"))
	var manifest struct{ PackageManager string }
	if code != "" || json.Unmarshal(data, &manifest) != nil {
		return "", false
	}
	manager, _, _ := strings.Cut(manifest.PackageManager, "@")
	return manager, slices.Contains(found, manager)
}

type tsjsInstalled struct{ name, version string }

// A tsjsLock is what one lockfile says is installed. It is nil where the file
// was not read.
type tsjsLock struct {
	code UnknownCode
	// pnpm
	documents []pnpmDocument
	// yarn: entries by descriptor, and the workspace entries of Berry by path.
	entries    map[string]tsjsInstalled
	workspaces map[string]map[string]string
	berry      bool
}

// lockfile reads the lockfile at name once, and records why it could not.
func (g *tsjsRead) lockfile(name string) *tsjsLock {
	inventory := g.repo.tsPackages
	if inventory == nil {
		return nil
	}
	g.edge(KindConfigRef, name, name, ResolvedFile, "", 0)
	lock := inventory.locks[name]
	if lock == nil {
		lock = &tsjsLock{}
		data, code := tsjsBytes(g.repo, name, MaxLockfileBytes)
		switch {
		case code != "":
			lock.code = code
		case path.Base(name) == "pnpm-lock.yaml":
			lock.readPnpm(data)
		default:
			lock.readYarn(data)
		}
		if inventory.locks == nil {
			inventory.locks = map[string]*tsjsLock{}
		}
		inventory.locks[name] = lock
	}
	if lock.code != "" {
		g.unknown(lock.code, name, 0, DecideLockfile)
		return nil
	}
	return lock
}

type pnpmImporter struct {
	Specifiers           map[string]string    `yaml:"specifiers"`
	Dependencies         map[string]yaml.Node `yaml:"dependencies"`
	DevDependencies      map[string]yaml.Node `yaml:"devDependencies"`
	OptionalDependencies map[string]yaml.Node `yaml:"optionalDependencies"`
}

type pnpmDocument struct {
	LockfileVersion string                  `yaml:"lockfileVersion"`
	Importers       map[string]pnpmImporter `yaml:"importers"`
	Catalogs        map[string]map[string]struct {
		Specifier string `yaml:"specifier"`
	} `yaml:"catalogs"`
	// A lockfile of one project before version 9 has no importers.
	Root pnpmImporter `yaml:",inline"`
}

// readPnpm reads every document: pnpm may write more than one.
func (l *tsjsLock) readPnpm(data []byte) {
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	for {
		var doc pnpmDocument
		if err := decoder.Decode(&doc); errors.Is(err, io.EOF) {
			return
		} else if err != nil {
			l.code = UnknownParseError
			return
		}
		if doc.Importers == nil {
			doc.Importers = map[string]pnpmImporter{".": doc.Root}
		}
		l.documents = append(l.documents, doc)
	}
}

func (g *tsjsRead) pnpmPin(lock *tsjsLock, root, importer, pkg, spec string) tsjsInstalled {
	var found []tsjsInstalled
	for _, doc := range lock.documents {
		listed := doc.Importers[importer]
		for _, section := range []map[string]yaml.Node{listed.OptionalDependencies, listed.Dependencies, listed.DevDependencies} {
			node, ok := section[pkg]
			if !ok {
				continue
			}
			var entry struct{ Specifier, Version string }
			if node.Kind == yaml.ScalarNode {
				entry.Specifier, entry.Version = listed.Specifiers[pkg], node.Value
			} else if node.Decode(&entry) != nil {
				return tsjsInstalled{}
			}
			if entry.Specifier != spec || !g.catalogHolds(doc, root, pkg, spec) {
				return tsjsInstalled{}
			}
			found = append(found, pnpmVersion(pkg, entry.Version, strings.HasPrefix(doc.LockfileVersion, "5")))
			break
		}
	}
	if len(found) != 1 {
		return tsjsInstalled{}
	}
	return found[0]
}

// pnpmVersion reads version, /name@version, name@version or, in lockfile
// version 5, /name/version, without the peers the version was installed with.
func pnpmVersion(pkg, written string, old bool) tsjsInstalled {
	written, _, _ = strings.Cut(written, "(")
	if old {
		written, _, _ = strings.Cut(written, "_")
		if rest, alias := strings.CutPrefix(written, "/"); alias {
			return tsjsInstalled{path.Dir(rest), path.Base(rest)}
		}
	}
	written = strings.TrimPrefix(written, "/")
	if at := strings.LastIndex(written, "@"); at > 0 {
		return tsjsInstalled{written[:at], written[at+1:]}
	}
	return tsjsInstalled{pkg, written}
}

// catalogHolds reports whether the lockfile was written from the range the
// catalog now gives, for a spec that names a catalog.
func (g *tsjsRead) catalogHolds(doc pnpmDocument, root, pkg, spec string) bool {
	name, ok := strings.CutPrefix(spec, "catalog:")
	if !ok {
		return true
	}
	if name == "" {
		name = "default"
	}
	data, exists, code := g.metadata(path.Join(root, "pnpm-workspace.yaml"))
	var written struct {
		Catalog  map[string]string
		Catalogs map[string]map[string]string
	}
	if !exists || code != "" || yaml.Unmarshal(data, &written) != nil {
		return false
	}
	want := written.Catalogs[name][pkg]
	if want == "" && name == "default" {
		want = written.Catalog[pkg]
	}
	return want != "" && doc.Catalogs[name][pkg].Specifier == want
}

func (l *tsjsLock) readYarn(data []byte) {
	l.entries, l.workspaces = map[string]tsjsInstalled{}, map[string]map[string]string{}
	if bytes.Contains(data, []byte("\n__metadata:")) || bytes.HasPrefix(data, []byte("__metadata:")) {
		l.readBerry(data)
		return
	}
	var keys []string
	var version string
	var registry bool
	hold := func() {
		for _, key := range keys {
			// An alias is listed as name@npm:real@range.
			name := ""
			if at := strings.Index(key[min(1, len(key)):], "@"); at >= 0 {
				name = key[:at+1]
				if real, ok := strings.CutPrefix(key[at+2:], "npm:"); ok {
					if end := strings.LastIndex(real, "@"); end > 0 {
						name = real[:end]
					} else {
						name = real
					}
				}
			}
			if registry {
				l.entries[key] = tsjsInstalled{name, version}
			}
		}
	}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(nil, len(data)+1)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case !strings.HasPrefix(line, " "):
			hold()
			head, ok := strings.CutSuffix(line, ":")
			if !ok {
				l.code = UnknownParseError
				return
			}
			keys, version, registry = strings.Split(head, ", "), "", true
			for i := range keys {
				keys[i] = strings.Trim(keys[i], `"`)
			}
		case strings.HasPrefix(line, "  version "):
			version = strings.Trim(strings.TrimPrefix(line, "  version "), `"`)
		case strings.HasPrefix(line, "  resolved "):
			registry = strings.HasPrefix(strings.Trim(strings.TrimPrefix(line, "  resolved "), `"`), "https://")
		}
	}
	hold()
}

func (l *tsjsLock) readBerry(data []byte) {
	l.berry = true
	var doc map[string]struct {
		Version      string            `yaml:"version"`
		Resolution   string            `yaml:"resolution"`
		Dependencies map[string]string `yaml:"dependencies"`
	}
	if yaml.Unmarshal(data, &doc) != nil {
		l.code = UnknownParseError
		return
	}
	for key, entry := range doc {
		if _, at, ok := strings.Cut(entry.Resolution, "@workspace:"); ok {
			l.workspaces[at] = entry.Dependencies
			continue
		}
		at := strings.LastIndex(entry.Resolution, "@npm:")
		if at <= 0 {
			continue
		}
		written, _, _ := strings.Cut(entry.Resolution[at+len("@npm:"):], "::")
		if written != entry.Version {
			continue
		}
		for _, descriptor := range strings.Split(key, ", ") {
			l.entries[descriptor] = tsjsInstalled{entry.Resolution[:at], entry.Version}
		}
	}
}

func (g *tsjsRead) yarnPin(lock *tsjsLock, root, importer, pkg, spec string) tsjsInstalled {
	protocol, _, written := strings.Cut(spec, ":")
	if written && protocol != "npm" || !written && strings.ContainsAny(spec, `/\`) {
		return tsjsInstalled{}
	}
	// A resolution of the root can give the importer another version than the
	// one other packages get for the same range.
	data, _, code := g.metadata(path.Join(root, "package.json"))
	var manifest struct{ Resolutions map[string]json.RawMessage }
	if code != "" || len(data) != 0 && json.Unmarshal(data, &manifest) != nil {
		return tsjsInstalled{}
	}
	for key := range manifest.Resolutions {
		if strings.Contains(key, pkg) {
			return tsjsInstalled{}
		}
	}
	if !lock.berry {
		return lock.entries[pkg+"@"+spec]
	}
	wanted := spec
	if !written {
		wanted = "npm:" + spec
	}
	if listed := lock.workspaces[importer][pkg]; listed != wanted && listed != spec {
		return tsjsInstalled{}
	}
	return lock.entries[pkg+"@"+wanted]
}
