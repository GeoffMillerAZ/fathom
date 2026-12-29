package deps

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
)

type tsjsProperty struct {
	key   string
	value json.RawMessage
}

func tsjsObject(raw json.RawMessage) ([]tsjsProperty, bool) {
	d := json.NewDecoder(bytes.NewReader(raw))
	first, err := d.Token()
	if err != nil || first != json.Delim('{') {
		return nil, false
	}
	var props []tsjsProperty
	seen := make(map[string]bool)
	for d.More() {
		key, err := d.Token()
		k, ok := key.(string)
		if err != nil || !ok || seen[k] || len(props) == maxPackageEntries {
			return nil, false
		}
		seen[k] = true
		var value json.RawMessage
		if d.Decode(&value) != nil {
			return nil, false
		}
		props = append(props, tsjsProperty{k, value})
	}
	return props, true
}

func (g *tsjsRead) packageExport(dir string, raw json.RawMessage, sub string, require, runtime bool) (string, UnknownCode) {
	wanted := "."
	if sub != "" {
		wanted = "./" + sub
	}
	props, object := tsjsObject(raw)
	if !object && len(raw) > 0 && raw[0] == '{' {
		return "", UnknownUnsupportedConstruct
	}
	subpaths, conditions := false, false
	for _, p := range props {
		if strings.HasPrefix(p.key, ".") {
			subpaths = true
		} else {
			conditions = true
		}
	}
	switch {
	case subpaths && conditions:
		return "", UnknownUnsupportedConstruct
	case subpaths:
		var pattern json.RawMessage
		wildcard := ""
		bestPrefix, bestLen := -1, -1
		for _, p := range props {
			if p.key == wanted {
				return g.exportBranch(dir, p.value, "", require, runtime, 0)
			}
			pre, post, has := strings.Cut(p.key, "*")
			if !has || len(wanted) <= len(pre)+len(post) ||
				!strings.HasPrefix(wanted, pre) || !strings.HasSuffix(wanted, post) {
				continue
			}
			if strings.Contains(post, "*") {
				return "", UnknownUnsupportedConstruct
			}
			if len(pre) > bestPrefix || len(pre) == bestPrefix && len(p.key) > bestLen {
				pattern, wildcard = p.value, wanted[len(pre):len(wanted)-len(post)]
				bestPrefix, bestLen = len(pre), len(p.key)
			}
		}
		if pattern != nil {
			return g.exportBranch(dir, pattern, wildcard, require, runtime, 0)
		}
		return "", UnknownUnresolvedAlias
	case sub == "":
		return g.exportBranch(dir, raw, "", require, runtime, 0)
	default:
		return "", UnknownUnresolvedAlias
	}
}

// exportBranch picks a target in the compiler's order, or with runtime set in
// Node's: no type conditions, an exact file, and a null or a missing file ends
// the search.
func (g *tsjsRead) exportBranch(dir string, raw json.RawMessage, wildcard string, require, runtime bool, depth int) (string, UnknownCode) {
	if depth >= 16 {
		return "", UnknownReadLimit
	}
	if string(raw) == "null" {
		if runtime {
			return "", UnknownUnresolvedAlias
		}
		return "", ""
	}
	var target string
	if json.Unmarshal(raw, &target) == nil {
		if !strings.HasPrefix(target, "./") || wildcard == "" && strings.Contains(target, "*") {
			return "", UnknownUnsupportedConstruct
		}
		operand := strings.ReplaceAll(strings.TrimPrefix(target, "./"), "*", wildcard)
		if !validPath(operand) || strings.HasSuffix(target, "/") {
			return "", UnknownUnsupportedConstruct
		}
		for _, part := range strings.Split(operand, "/") {
			if part == "node_modules" {
				return "", UnknownUnsupportedConstruct
			}
		}
		name := tsjsJoin(dir, operand)
		if !runtime {
			return g.localTarget(name, false, false)
		}
		found, code := g.firstFile(name)
		if found == "" && code == "" {
			code = UnknownUnresolvedAlias
		}
		return found, code
	}
	props, ok := tsjsObject(raw)
	if !ok {
		return "", UnknownUnsupportedConstruct
	}
	for _, p := range props {
		switch {
		case p.key == "default", p.key == "types" && !runtime, p.key == "require" && require, p.key == "import" && !require,
			p.key == "node" && (runtime || g.config.resolution != "bundler"),
			!runtime && slices.Contains(g.config.conditions, p.key):
			if found, code := g.exportBranch(dir, p.value, wildcard, require, runtime, depth+1); found != "" || code != "" {
				return found, code
			}
		case strings.HasPrefix(p.key, "types@") && !runtime:
			// Version-qualified compiler conditions need a compiler version.
			return "", UnknownUnsupportedConstruct
		}
	}
	return "", ""
}

// Node built-ins that accept a bare specifier. Prefix-only modules are
// handled by the node: branch without treating them as npm aliases.
var tsjsBareNodeBuiltins = func() map[string]bool {
	names := strings.Fields(`
assert assert/strict async_hooks buffer child_process cluster console constants
crypto dgram diagnostics_channel dns dns/promises domain events fs fs/promises
http http2 https inspector inspector/promises module net os path path/posix
path/win32 perf_hooks process punycode querystring readline readline/promises
repl stream stream/consumers stream/promises stream/web string_decoder sys
timers timers/promises tls trace_events tty url util util/types v8 vm wasi
worker_threads zlib
`)
	out := make(map[string]bool, len(names))
	for _, name := range names {
		out[name] = true
	}
	return out
}()

func (g *tsjsRead) external(r tsjsRequest, pkg, sub string, require bool) {
	types := strings.TrimPrefix(strings.Replace(pkg, "/", "__", 1), "@")
	for dir := path.Dir(g.out.Path); ; dir = path.Dir(dir) {
		if exists, code := g.probe(path.Join(dir, "node_modules", "@types", types), true); exists || code != "" {
			// A visible declaration package can change the selected file even
			// when the corresponding runtime package has an exact version.
			g.finishTarget(r, "", UnknownUnsupportedConstruct)
			return
		}
		base := path.Join(dir, "node_modules", pkg)
		if exists, code := g.probe(base, true); exists || code != "" {
			if code != "" {
				g.finishTarget(r, "", code)
				return
			}
			if g.out.Dialect == "typescript" && r.mode == tsjsRequireCall {
				g.finishTarget(r, "", UnknownUnsupportedConstruct)
				return
			}
			g.packageImport(r, base, sub, require)
			return
		}
		if dir == "." {
			break
		}
	}
	member, ok, code := g.workspaceMemberBase(path.Dir(g.sourceManifest.file), pkg)
	if code != "" {
		g.finishTarget(r, "", code)
		return
	}
	if ok {
		if g.out.Dialect == "typescript" && r.mode == tsjsRequireCall {
			g.finishTarget(r, "", UnknownUnresolvedAlias)
			return
		}
		g.memberImport(r, member, sub, require)
		return
	}
	// External is a definite statement in both dialects: it needs the
	// repository-wide proof that no tracked manifest carries the name.
	if code := g.provePackageAbsent(pkg); code != "" {
		g.finishTarget(r, "", code)
		return
	}
	if code := g.proveNotLocal(pkg); code != "" {
		g.finishTarget(r, "", code)
		return
	}
	name, pin := g.packagePin(pkg)
	to := r.raw
	if pin != "" && name != pkg {
		to = path.Join(name, sub)
	}
	g.edge(KindImport, r.raw, "npm:"+to, ResolvedExternal, pin, r.line)
	if sub != "" && pin != "" {
		g.unknown(UnknownUnresolvedAlias, r.raw, r.line, DecideToolchain, DecideConfigFile)
	}
}

// packageImport resolves an import of the package in the folder base.
func (g *tsjsRead) packageImport(r tsjsRequest, base, sub string, require bool) {
	p, code := g.manifest(base)
	if code != "" {
		g.finishTarget(r, "", code)
		return
	}
	if len(p.raw.Exports) != 0 && g.config.resolution != "node10" {
		to, code := g.packageExport(base, p.raw.Exports, sub, require, false)
		g.finishTarget(r, to, code)
		g.runtimeExport(r, base, p.raw.Exports, sub, require, to)
		return
	}
	if len(p.raw.TypesVersions) != 0 {
		g.finishTarget(r, "", UnknownUnsupportedConstruct)
		return
	}
	to, code := g.localTarget(path.Join(base, sub), true, true)
	g.finishTarget(r, to, code)
	g.runtimeSibling(r, path.Join(base, sub), to)
}

var tsjsExactVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[A-Za-z0-9.-]+)?(\+[A-Za-z0-9.-]+)?$`)

// npmPin is the version package-lock.json installs for spec, or spec itself
// where it is exact and no lockfile is written.
func (g *tsjsRead) npmPin(pkg, spec string) string {
	m := g.sourceManifest
	if strings.ContainsAny(spec, ":/\\") {
		return ""
	}
	file, member, ok := g.workspaceInstall(path.Dir(m.file))
	if !ok {
		return ""
	}
	data, exists, code := g.metadata(file)
	if code != "" {
		g.unknown(code, file, 0, DecideLockfile)
		return ""
	}
	if !exists {
		if tsjsExactVersion.MatchString(spec) {
			return spec
		}
		return ""
	}
	var lock struct {
		LockfileVersion int
		Packages        map[string]struct {
			tsjsPackageJSON
			Version, Resolved string
			Link              bool
		}
	}
	if json.Unmarshal(data, &lock) != nil {
		g.unknown(UnknownParseError, file, 0, DecideLockfile)
		return ""
	}
	root, hasRoot := lock.Packages[member]
	// npm installs for a folder in its own node_modules, or in that of the nearest folder above it.
	pin, hasPin := lock.Packages[path.Join(member, "node_modules", pkg)]
	for dir := member; !hasPin && dir != ""; {
		if dir = path.Dir(dir); dir == "." {
			dir = ""
		}
		pin, hasPin = lock.Packages[path.Join(dir, "node_modules", pkg)]
	}
	if lock.LockfileVersion != 2 && lock.LockfileVersion != 3 || !hasRoot ||
		tsjsDependencySpec(root.tsjsPackageJSON, pkg) != spec || !hasPin || pin.Link ||
		pin.Name != "" && pin.Name != pkg || !tsjsExactVersion.MatchString(pin.Version) ||
		pin.Resolved != "" && !strings.HasPrefix(pin.Resolved, "https://") ||
		tsjsExactVersion.MatchString(spec) && spec != pin.Version {
		return ""
	}
	return pin.Version
}

// workspaceInstall names the lockfile that installs the package in dir, and the key of dir in its packages object.
// A workspace member is installed by the lockfile of the workspace root above it, which lists the member by its
// folder, and a lockfile in the member is not read by npm. Any other package has the lockfile beside it and key "".
// It records why and returns false where a root covers dir and cannot say what is installed, or where a manifest
// above cannot be read to tell whether it is such a root.
func (g *tsjsRead) workspaceInstall(dir string) (file, member string, ok bool) {
	for above := dir; above != "."; {
		above = path.Dir(above)
		name := path.Join(above, "package.json")
		data, exists, code := g.metadata(name)
		var root struct{ Workspaces json.RawMessage }
		if code == "" && exists && json.Unmarshal(data, &root) != nil {
			code = UnknownParseError
		}
		if code != "" {
			g.unknown(code, name, 0, DecideConfigFile)
			return "", "", false
		}
		if !exists || root.Workspaces == nil || string(root.Workspaces) == "null" {
			continue
		}
		key := dir
		if above != "." {
			key = strings.TrimPrefix(dir, above+"/")
		}
		lockFile := path.Join(above, "package-lock.json")
		data, exists, code = g.metadata(lockFile)
		var lock struct{ Packages map[string]json.RawMessage }
		if code == "" && exists && json.Unmarshal(data, &lock) != nil {
			code = UnknownParseError
		}
		if code == "" && lock.Packages[key] != nil {
			return lockFile, key, true
		}
		if tsjsWorkspaceCovers(root.Workspaces, key) {
			if code == "" {
				code = UnknownMissingConfig
			}
			g.unknown(code, lockFile, 0, DecideLockfile)
			return "", "", false
		}
	}
	return path.Join(dir, "package-lock.json"), "", true
}

// tsjsWorkspaceCovers reports whether the workspaces value of a root manifest may name the folder key. A value or
// pattern that is not read covers it, so that the answer is unknown and not another lockfile's.
func tsjsWorkspaceCovers(raw json.RawMessage, key string) bool {
	var patterns []string
	if json.Unmarshal(raw, &patterns) != nil {
		var object struct{ Packages []string }
		if json.Unmarshal(raw, &object) != nil || object.Packages == nil {
			return true
		}
		patterns = object.Packages
	}
	var match func(pattern, name []string) bool
	match = func(pattern, name []string) bool {
		if len(pattern) == 0 {
			return len(name) == 0
		}
		if pattern[0] == "**" {
			return match(pattern[1:], name) || len(name) != 0 && match(pattern, name[1:])
		}
		if len(name) == 0 {
			return false
		}
		ok, err := path.Match(pattern[0], name[0])
		return (ok || err != nil) && match(pattern[1:], name[1:])
	}
	covered := false
	for _, pattern := range patterns {
		if strings.ContainsAny(pattern, "{}()") {
			return true
		}
		rest, negated := strings.CutPrefix(pattern, "!")
		if match(strings.Split(path.Clean(rest), "/"), strings.Split(key, "/")) {
			covered = !negated
		}
	}
	return covered
}

func tsjsDependencySpec(p tsjsPackageJSON, pkg string) string {
	for _, source := range []map[string]string{p.OptionalDependencies, p.Dependencies, p.DevDependencies, p.PeerDependencies} {
		if value := source[pkg]; value != "" {
			return value
		}
	}
	return ""
}
