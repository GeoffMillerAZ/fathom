package compose

import (
	"context"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func (tree *Tree) expandGoImports(ctx context.Context, repo *os.Root, fsys fs.FS, kinds Kinds) {
	follows := kinds.depsKindFilter()
	candidates := map[string]bool{}
	manifests := map[string]bool{}
	for _, file := range tree.Deps {
		builtin := file.Dialect == "go" && !file.SuppliedResolver
		var checked, plainModule bool
		for _, edge := range file.Edges {
			if edge.Resolution != deps.ResolvedDirectory || !follows(edge.Kind) {
				continue
			}
			allowed := builtin && edge.Kind == deps.KindImport && edge.Provenance == deps.ProvenanceBuiltin
			if allowed && !checked {
				plainModule = goImporterWithoutLocalReplace(repo, file, manifests)
				checked = true
			}
			previous, seen := candidates[edge.To]
			candidates[edge.To] = allowed && plainModule && (!seen || previous)
		}
	}
	tree.GoPackageMembers = map[string][]string{}
	for _, dir := range slices.Sorted(maps.Keys(candidates)) {
		if ctx.Err() != nil {
			break
		}
		if !candidates[dir] {
			continue
		}
		listing := deps.GoDirectoryMembers(ctx, fsys, dir)
		if ctx.Err() == nil && listing.Package != "main" {
			tree.recordGoMembers(dir, listing)
		}
	}
}

// Imported and explicitly named packages share the same membership rule.
// Only an any-build graph has a map for recording conditional member arcs.
func (tree *Tree) recordGoMembers(dir string, listing deps.GoDirectoryMembership) {
	if !listing.Listed || listing.Package == "" || listing.Package == "documentation" {
		return
	}
	if tree.goTaggedMembers == nil && (len(listing.Conditional) > 0 || len(listing.Excluded) > 0) {
		return
	}
	if len(listing.Excluded) > 0 {
		tree.goPartialMembers[dir] = listing.Members
	} else {
		tree.GoPackageMembers[dir] = listing.Members
	}
	for _, name := range listing.Conditional {
		tree.goTaggedMembers[name] = true
	}
}

// The closest ancestor go.mod witnessed by the built-in reader governs this
// import. Workspace config edges can also name other manifests in the tree.
func goImporterWithoutLocalReplace(repo *os.Root, file deps.FileDeps, cache map[string]bool) bool {
	var manifest string
	for _, edge := range file.Edges {
		if edge.Kind != deps.KindConfigRef || edge.Provenance != deps.ProvenanceBuiltin ||
			edge.Resolution != deps.ResolvedFile || path.Base(edge.To) != "go.mod" {
			continue
		}
		dir := path.Dir(edge.To)
		if (dir == "." || strings.HasPrefix(file.Path, dir+"/")) && len(edge.To) > len(manifest) {
			manifest = edge.To
		}
	}
	if manifest == "" {
		return false
	}
	if plain, ok := cache[manifest]; ok {
		return plain
	}
	cache[manifest] = false
	data, err := readFile(repo, manifest, lang.DefaultMaxFileBytes)
	if err != nil {
		return false
	}
	mod, err := modfile.Parse(manifest, data, nil)
	if err != nil || mod.Module == nil {
		return false
	}
	plain := !slices.ContainsFunc(mod.Replace, func(r *modfile.Replace) bool { return r.New.Version == "" })
	cache[manifest] = plain
	return plain
}

func (b *Graph) addGoPackageMembers(tree Tree) {
	add := func(id string, members []string) {
		for _, member := range members {
			// A member absent from the read stays an undeclared arc endpoint.
			to := b.fileRef(member)
			b.arc(id, to, "deps", 0, "package-member")
			b.markBuild(depgraph.Arc{From: id, To: to, Kind: "deps"}, tree.goTaggedMembers[member])
		}
	}
	for dir, members := range tree.GoPackageMembers {
		id := b.dirRef(dir)
		b.nodes[id] = nil
		delete(b.reasons, stopKey(id, "directory-dependency", 0))
		add(id, members)
	}
	for dir, members := range tree.goPartialMembers {
		id := b.dirNode(dir)
		b.reasons[stopKey(id, "directory-dependency", 0)] = "the Go package has excluded files: only admitted members have arcs"
		add(id, members)
	}
}

// configuredGoFiles keeps source outside the named build out of the walk.
// A caller may still choose such a file as a seed and see its original stops.
type configuredGoFiles struct {
	in      map[string]bool
	refused map[string][]deps.Unknown
}

func selectConfiguredGoFiles(ctx context.Context, fsys fs.FS, tree *Tree) *configuredGoFiles {
	result := &configuredGoFiles{in: make(map[string]bool), refused: make(map[string][]deps.Unknown)}
	listed := make(map[string]bool)
	tree.Deps = slices.DeleteFunc(tree.Deps, func(f deps.FileDeps) bool {
		if !strings.HasSuffix(f.Path, ".go") {
			return false
		}
		dir := path.Dir(f.Path)
		if !listed[dir] {
			listed[dir] = true
			for _, name := range deps.GoDirectoryMembers(ctx, fsys, dir).Members {
				result.in[name] = true
			}
		}
		if result.in[f.Path] {
			return false
		}
		result.refused[f.Path] = f.Unknowns
		return true
	})
	return result
}

func (f *configuredGoFiles) stopSeeds(b *Graph, seeds []string) {
	for _, seed := range seeds {
		info := b.info[seed]
		if info.Kind != "file" || !strings.HasSuffix(info.Path, ".go") || f.in[info.Path] {
			continue
		}
		b.stop(seed, "unsupported-construct", 0, "")
		for _, unknown := range f.refused[info.Path] {
			b.stop(seed, string(unknown.Code), unknown.Line, "")
		}
	}
}

// StopSeeds keeps the stops of a seed that lies outside the named Go build. It
// does nothing when no build was named.
func (t Tree) StopSeeds(b *Graph, seeds []string) {
	if t.configuredGo != nil {
		t.configuredGo.stopSeeds(b, seeds)
		b.finish()
	}
}
