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
	byPath map[string]manifest
	unread bool
}

// identity is a package name in the ecosystem of one manifest file name.
type identity struct{ manifest, name string }

type provider struct{ root, dir string }

// StitchRoots joins the graphs of named trees. Every node ID is the root name,
// a colon and the ID the node has in its own graph. An external import gains an
// arc into another root only where the importer's manifest declares a package
// name and a manifest of the same file name in that root declares the same
// name, byte for byte. A Go import that two require paths cover, a name that
// two places declare, a manifest nobody could read and a declared package
// with no directory are stops on the importing file, not arcs.
func StitchRoots(roots []Root) (*Graph, error) {
	roots = slices.Clone(roots)
	slices.SortFunc(roots, func(a, b Root) int { return strings.Compare(a.Name, b.Name) })
	out := newGraph()
	out.roots = map[string]*Graph{}
	inventory := map[string][]string{}
	for _, r := range roots {
		if !ValidRootName(r.Name) {
			return nil, InputError{fmt.Errorf("root name %q: want [a-z0-9][a-z0-9._-]*", r.Name)}
		}
		if out.roots[r.Name] != nil {
			return nil, InputError{fmt.Errorf("root name %q is declared twice", r.Name)}
		}
		out.roots[r.Name] = r.Graph
		inventory[r.Name] = r.Tree.Inventory
		out.kinds = r.Graph.kinds
		out.merge(r.Name, r.Graph)
	}
	manifests := map[string]rootManifests{}
	providers := map[identity][]provider{}
	unread := false
	for _, r := range roots {
		m := readManifests(r)
		manifests[r.Name] = m
		unread = unread || m.unread
		for p, found := range m.byPath {
			if found.name != "" {
				id := identity{path.Base(p), found.name}
				providers[id] = append(providers[id], provider{r.Name, path.Dir(p)})
			}
		}
	}
	if len(roots) > 1 {
		for _, r := range roots {
			out.crossRoots(r, manifests[r.Name], providers, inventory, unread)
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
	for _, p := range r.Tree.Inventory {
		base := path.Base(p)
		if base != "go.mod" && base != "package.json" && base != "Cargo.toml" {
			continue
		}
		parts := strings.Split(path.Dir(p), "/")
		if slices.Contains(parts, "node_modules") || slices.Contains(parts, "vendor") || base == "go.mod" && slices.Contains(parts, "testdata") {
			continue
		}
		found, err := readManifest(r.FS, p)
		if err != nil {
			m.unread = true
			continue
		}
		m.byPath[p] = found
	}
	return m
}

func readManifest(fsys fs.FS, p string) (manifest, error) {
	f, err := fsys.Open(p)
	if err != nil {
		return manifest{}, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxManifestBytes+1))
	if err != nil || len(data) > maxManifestBytes {
		return manifest{}, errors.New("unreadable manifest")
	}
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

// nearest is the manifest of that base name at or above the file.
func (m rootManifests) nearest(file, base string) (manifest, bool) {
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if found, ok := m.byPath[path.Join(dir, base)]; ok || dir == "." {
			return found, ok
		}
	}
}

// declaredImports are the identities an external edge of a file may ask for:
// none when the file's manifest declares no package for it, more than one when
// nested Go modules both cover the import. suffix is the Go package path under
// the module, set for a single identity.
func (m rootManifests) declaredImports(file string, e deps.Edge) (ids []identity, suffix string) {
	switch {
	case strings.HasPrefix(e.To, "go:"):
		found, _ := m.nearest(file, "go.mod")
		for _, req := range found.requires {
			if e.Raw == req || strings.HasPrefix(e.Raw, req+"/") {
				ids = append(ids, identity{"go.mod", req})
			}
		}
		if len(ids) == 1 {
			suffix = strings.TrimPrefix(strings.TrimPrefix(e.Raw, ids[0].name), "/")
		}
	case strings.HasPrefix(e.To, "npm:"):
		found, _ := m.nearest(file, "package.json")
		parts := strings.Split(strings.TrimPrefix(e.To, "npm:"), "/")
		name := parts[0]
		if strings.HasPrefix(name, "@") && len(parts) > 1 {
			name += "/" + parts[1]
		}
		// An "npm:" spec installs another package under this name.
		if spec, ok := found.declared[name]; ok && !strings.HasPrefix(spec, "npm:") {
			ids = []identity{{"package.json", name}}
		}
	case strings.HasPrefix(e.To, "cargo:"):
		// The reader mints this target only from a declared dependency.
		ids = []identity{{"Cargo.toml", strings.TrimPrefix(e.To, "cargo:")}}
	}
	return ids, suffix
}

func (b *Graph) crossRoots(r Root, own rootManifests, providers map[identity][]provider, inventory map[string][]string, unread bool) {
	follows := b.kinds.depsKindFilter()
	for _, fd := range r.Tree.Deps {
		from := r.Name + ":f:" + fd.Path
		for _, e := range fd.Edges {
			if e.Resolution != deps.ResolvedExternal || !follows(e.Kind) {
				continue
			}
			stop := func(reason string) {
				b.stop(from, string(deps.UnknownUnresolvedAlias), e.Line, reason)
			}
			ids, suffix := own.declaredImports(fd.Path, e)
			var found []provider
			for _, id := range ids {
				found = append(found, providers[id]...)
			}
			switch {
			case len(found) == 0:
				if unread {
					stop("identity-unread")
				}
			case len(found) > 1 || len(ids) > 1 && found[0].root != r.Name:
				stop("identity-ambiguous")
			case found[0].root != r.Name:
				to := found[0]
				dir := path.Join(to.dir, suffix)
				if ids[0].manifest == "go.mod" && !slices.ContainsFunc(inventory[to.root], func(p string) bool {
					return path.Dir(p) == dir && strings.HasSuffix(p, ".go")
				}) {
					stop("cross-root-target-missing")
					continue
				}
				node := to.root + ":" + b.roots[to.root].dirRef(dir)
				if _, ok := b.nodes[node]; !ok {
					info := b.roots[to.root].info["d:"+dir+"/"]
					info.Root = to.root
					b.info[node] = info
					b.addStop(node, "directory-dependency", 0, "the dependency names a directory: the graph ends here and does not read the files in it", false)
				}
				b.arc(from, node, "deps", e.Line, string(e.Kind))
			}
		}
	}
}
