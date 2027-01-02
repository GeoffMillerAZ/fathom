package compose

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
	toml "github.com/pelletier/go-toml/v2"
	"golang.org/x/mod/modfile"
)

// Root is one named tree of a multi-root graph: the files it was read from,
// what the read produced and the graph built from it.
type Root struct {
	Name  string
	FS    fs.FS
	Tree  Tree
	Graph *Graph
}

var rootName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// ValidRootName reports whether a name may name a root.
func ValidRootName(name string) bool { return rootName.MatchString(name) }

const maxManifestBytes = 1 << 20

// manifest is the identity and the declared dependencies of one go.mod,
// package.json or Cargo.toml.
type manifest struct {
	name     string
	requires []string // go.mod
	declared map[string]string
}

type rootManifests struct {
	byPath          map[string]manifest
	unread          bool
	workspace       rollupWorkspace
	workspaceUnread bool
}

// identity is a package name in one ecosystem, both as written.
type identity struct{ ecosystem, name string }

var manifestEcosystems = map[string]string{"go.mod": "go", "package.json": "npm", "Cargo.toml": "cargo"}

// admittedEcosystems are the ones LP2-49b measured against their native tools.
var admittedEcosystems = map[string]bool{"go": true, "npm": true}

type provider struct{ root, dir string }

// StitchRoots joins the graphs of named trees. Every node ID is the root name,
// a colon and the ID the node has in its own graph. An external import gains an
// arc into another root only where MatchRootPackages names one, and a stop on
// the importing file where it names a reason.
func StitchRoots(roots []Root) (*Graph, error) {
	roots = slices.Clone(roots)
	slices.SortFunc(roots, func(a, b Root) int { return strings.Compare(a.Name, b.Name) })
	out := newGraph()
	out.roots = map[string]*Graph{}
	for _, r := range roots {
		if !ValidRootName(r.Name) {
			return nil, InputError{fmt.Errorf("root name %q: want [a-z0-9][a-z0-9._-]*", r.Name)}
		}
		if out.roots[r.Name] != nil {
			return nil, InputError{fmt.Errorf("root name %q is declared twice", r.Name)}
		}
		out.roots[r.Name] = r.Graph
		out.kinds = r.Graph.kinds
		out.merge(r.Name, r.Graph)
	}
	for _, m := range MatchRootPackages(roots) {
		from := m.Root + ":f:" + m.File
		if m.Reason != "" {
			out.stop(from, string(deps.UnknownUnresolvedAlias), m.Line, m.Reason)
			continue
		}
		node := m.Target + ":" + out.roots[m.Target].dirRef(m.Dir)
		if _, ok := out.nodes[node]; !ok {
			info := out.roots[m.Target].info["d:"+m.Dir+"/"]
			info.Root = m.Target
			out.info[node] = info
			out.addStop(node, "directory-dependency", 0, "the dependency names a directory: the graph ends here and does not read the files in it", false)
		}
		out.arc(from, node, "deps", m.Line, string(m.Kind))
		a := depgraph.Arc{From: from, To: node, Kind: "deps", Line: m.Line}
		if old, ok := out.pins[a]; !ok || m.Pin < old {
			out.pins[a] = m.Pin
		}
	}
	out.finish()
	return out, nil
}

func (b *Graph) merge(name string, g *Graph) {
	at := func(id string) string { return name + ":" + id }
	for id, stops := range g.nodes {
		b.nodes[at(id)] = slices.Clone(stops)
		for _, s := range stops {
			from, to := stopKey(id, s.Code, s.Line), stopKey(at(id), s.Code, s.Line)
			if reason, ok := g.reasons[from]; ok {
				b.reasons[to] = reason
			}
			if explained, ok := g.treeExplained[from]; ok {
				b.treeExplained[to] = explained
			}
		}
	}
	for a := range g.arcs {
		b.arc(at(a.From), at(a.To), a.Kind, a.Line, g.details[a])
		b.markBuild(depgraph.Arc{From: at(a.From), To: at(a.To), Kind: a.Kind, Line: a.Line}, g.builds[a])
	}
	for id, info := range g.info {
		info.Root = name
		b.info[at(id)] = info
	}
	for id, set := range g.packages {
		b.packages[at(id)] = set
	}
	for id, refused := range g.treeRefused {
		b.treeRefused[at(id)] = refused
	}
	for _, p := range g.trusted {
		b.trusted = append(b.trusted, at(p))
	}
}

// seedRoot parses NAME:PATH[#KEY] of a multi-root graph.
func (b *Graph) seedRoot(arg string) (string, error) {
	name, rest, ok := strings.Cut(arg, ":")
	g := b.roots[name]
	if !ok || g == nil {
		return "", InputError{fmt.Errorf("invalid seed %q: want NAME:PATH with a declared root name", arg)}
	}
	id, err := g.Seed(rest)
	if err != nil {
		return "", err
	}
	info := g.info[id]
	info.Root = name
	b.info[name+":"+id] = info
	return name + ":" + id, nil
}

func readManifests(r Root) rootManifests {
	m := rootManifests{byPath: map[string]manifest{}}
	m.unread = slices.ContainsFunc(r.Tree.Skipped, func(s view.TreeSkip) bool { return s.Subtree && s.Reason != "not-regular" })
	inv := rollupInventory{Manifests: map[string]rollupManifest{}}
	for _, skip := range r.Tree.Skipped {
		if skip.Path == rollupNPMManifest || skip.Path == rollupPnpmFile {
			m.workspaceUnread = true
		}
	}
	for _, p := range r.Tree.Inventory {
		base := path.Base(p)
		if base != "go.mod" && base != "package.json" && base != "Cargo.toml" && p != rollupPnpmFile {
			continue
		}
		parts := strings.Split(path.Dir(p), "/")
		if slices.Contains(parts, "node_modules") || slices.Contains(parts, "vendor") || base == "go.mod" && slices.Contains(parts, "testdata") {
			continue
		}
		data, err := manifestBytes(r.FS, p)
		if p == rollupNPMManifest || p == rollupPnpmFile {
			inv.Manifests[p] = rollupManifest{Src: data, Unread: err != nil}
		}
		if p == rollupPnpmFile {
			continue
		}
		if err != nil {
			m.unread = true
			continue
		}
		found, err := parseRootManifest(p, data)
		if err != nil {
			if p == rollupNPMManifest {
				m.workspaceUnread = true
			}
			m.unread = true
			continue
		}
		m.byPath[p] = found
	}
	ws, skips := readRollupWorkspace(inv)
	m.workspace = ws
	m.workspaceUnread = m.workspaceUnread || len(skips) > 0 || ws.unsupported
	return m
}

func manifestBytes(fsys fs.FS, p string) ([]byte, error) {
	f, err := fsys.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxManifestBytes+1))
	if err != nil || len(data) > maxManifestBytes {
		return nil, errors.New("unreadable manifest")
	}
	return data, nil
}

func parseRootManifest(p string, data []byte) (manifest, error) {
	var out manifest
	switch path.Base(p) {
	case "go.mod":
		parsed, err := modfile.ParseLax(p, data, nil)
		if err != nil || parsed.Module == nil {
			return manifest{}, errors.New("unparsed go.mod")
		}
		out.name = parsed.Module.Mod.Path
		for _, req := range parsed.Require {
			out.requires = append(out.requires, req.Mod.Path)
		}
	case "package.json":
		var doc struct {
			Name                 string
			Dependencies         map[string]string
			DevDependencies      map[string]string
			PeerDependencies     map[string]string
			OptionalDependencies map[string]string
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			return manifest{}, err
		}
		out.name, out.declared = doc.Name, map[string]string{}
		for _, section := range []map[string]string{doc.Dependencies, doc.DevDependencies, doc.PeerDependencies, doc.OptionalDependencies} {
			for name, spec := range section {
				out.declared[name] = spec
			}
		}
	default:
		var doc struct{ Package struct{ Name string } }
		if err := toml.Unmarshal(data, &doc); err != nil {
			return manifest{}, err
		}
		out.name = doc.Package.Name
	}
	return out, nil
}

// A nested package.json can be a fixture with an arbitrary name.
// Publish it only when it belongs to the controlling workspace.
func (m rootManifests) publishes(p string) (member, known bool) {
	if p == rollupNPMManifest || path.Base(p) != rollupNPMManifest {
		return true, true
	}
	if m.workspaceUnread {
		return false, false
	}
	_, top := m.byPath[rollupNPMManifest]
	return !top && !m.workspace.pnpm || m.workspace.holds(path.Dir(p)), true
}

// nearest is the manifest of that base name at or above the file.
func (m rootManifests) nearest(file, base string) (manifest, bool) {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if found, ok := m.byPath[path.Join(dir, base)]; ok || dir == "." {
			return found, ok
		}
	}
}

// RootMatch is one external import of one root that names a package another
// root declares, or that could name one. An empty Reason is a join. Pin is the
// version the import is pinned to, empty when it is unpinned, and nothing says
// the in-tree package has that version. Provisional.
type RootMatch struct {
	Root, File string
	Line       int
	Kind       deps.Kind
	Package    string // the declared name, empty when none matched
	Target     string // the root that declares it
	Dir        string // the directory the import names in that root
	Pin        string
	Reason     string
}

// MatchRootPackages matches the external imports of each root against the
// package names the manifests of the others declare. The match needs the same
// ecosystem and the same name, byte for byte, both read from the written edge
// target. No package URL is compared, because its form may fold letter case. A
// Go import takes the longest declared module path at a slash boundary. A name
// two places declare, a manifest nobody could read, a missing Go package
// directory and an ecosystem that was not measured each carry a reason and no
// target. Provisional.
func MatchRootPackages(roots []Root) []RootMatch {
	if len(roots) < 2 {
		return nil
	}
	roots = slices.Clone(roots)
	slices.SortFunc(roots, func(a, b Root) int { return strings.Compare(a.Name, b.Name) })
	manifests := map[string]rootManifests{}
	inventory := map[string][]string{}
	providers := map[identity][]provider{}
	outsiders := map[identity][]string{} // roots whose non-members claim a name
	uncertain := map[identity]bool{}
	unread := false
	for _, r := range roots {
		m := readManifests(r)
		manifests[r.Name], inventory[r.Name] = m, r.Tree.Inventory
		unread = unread || m.unread
		for p, found := range m.byPath {
			if found.name != "" {
				id := identity{manifestEcosystems[path.Base(p)], found.name}
				member, known := m.publishes(p)
				if !known {
					uncertain[id] = true
					continue
				}
				if !member {
					outsiders[id] = append(outsiders[id], r.Name)
					continue
				}
				providers[id] = append(providers[id], provider{r.Name, path.Dir(p)})
			}
		}
	}
	var out []RootMatch
	for _, r := range roots {
		follows := r.Graph.kinds.depsKindFilter()
		for _, fd := range r.Tree.Deps {
			for _, e := range fd.Edges {
				if e.Resolution != deps.ResolvedExternal || !follows(e.Kind) {
					continue
				}
				m := RootMatch{Root: r.Name, File: fd.Path, Line: e.Line, Kind: e.Kind, Pin: e.Version}
				id, suffix, shadowed := manifests[r.Name].importIdentity(fd.Path, e.To, providers)
				found := providers[id]
				switch {
				case uncertain[id]:
					m.Reason = "identity-unread"
				case len(found) == 0:
					switch {
					case slices.ContainsFunc(outsiders[id], func(root string) bool { return root != r.Name }):
						m.Reason = "identity-not-member"
					case !unread:
						continue
					default:
						m.Reason = "identity-unread"
					}
				case len(found) == 1 && found[0].root == r.Name:
					continue
				case !admittedEcosystems[id.ecosystem]:
					m.Reason = "ecosystem-unmeasured"
				case len(found) > 1 || shadowed:
					m.Reason = "identity-ambiguous"
				default:
					to := found[0]
					dir := path.Join(to.dir, suffix)
					if id.ecosystem == "go" && !goPackageIn(inventory[to.root], to.dir, dir) {
						m.Reason = "cross-root-target-missing"
						break
					}
					m.Package, m.Target, m.Dir = id.name, to.root, dir
				}
				out = append(out, m)
			}
		}
	}
	return out
}

// goPackageIn reports whether dir holds a Go file of the module at module. A
// folder with its own go.mod below the module, and all below it, is not of it.
func goPackageIn(inventory []string, module, dir string) bool {
	holds := false
	for _, p := range inventory {
		at := path.Dir(p)
		if path.Base(p) == "go.mod" && at != module && (at == dir || strings.HasPrefix(dir, at+"/")) &&
			(module == "." || strings.HasPrefix(at, module+"/")) {
			return false
		}
		holds = holds || at == dir && strings.HasSuffix(p, ".go")
	}
	return holds
}

// importIdentity reads the ecosystem and package name an external target asks
// for. Both are empty when no root can provide the target. suffix is
// the Go package path under the module. shadowed says the importer's go.mod
// requires a longer module path that covers the import.
func (m rootManifests) importIdentity(file, to string, providers map[identity][]provider) (id identity, suffix string, shadowed bool) {
	ecosystem, operand, _ := strings.Cut(to, ":")
	switch ecosystem {
	case "go":
		mod, pkg, paired := strings.Cut(operand, "+")
		if !paired {
			pkg = operand
		}
		// A paired target names the required module. A root may declare a
		// longer one that holds the package.
		for mod = pkg; len(providers[identity{ecosystem, mod}]) == 0 && strings.Contains(mod, "/"); {
			mod = mod[:strings.LastIndexByte(mod, '/')]
		}
		own, _ := m.nearest(file, "go.mod")
		shadowed = slices.ContainsFunc(own.requires, func(req string) bool {
			return len(req) > len(mod) && (pkg == req || strings.HasPrefix(pkg, req+"/"))
		})
		return identity{ecosystem, mod}, strings.TrimPrefix(strings.TrimPrefix(pkg, mod), "/"), shadowed
	case "npm":
		own, _ := m.nearest(file, "package.json")
		parts := strings.Split(operand, "/")
		name := parts[0]
		if strings.HasPrefix(name, "@") && len(parts) > 1 {
			name += "/" + parts[1]
		}
		// An "npm:" spec installs another package under this name.
		if spec, ok := own.declared[name]; !ok || strings.HasPrefix(spec, "npm:") {
			return identity{}, "", false
		}
		return identity{ecosystem, name}, "", false
	case "cargo":
		// The reader mints this target only from a declared dependency.
		return identity{ecosystem, operand}, "", false
	}
	return identity{}, "", false
}
