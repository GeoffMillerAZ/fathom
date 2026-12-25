package deps

import (
	"errors"
	"io/fs"
	"maps"
	"path"
	"strings"

	goversion "go/version"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

// A workspace is usable only when its entire module map is inspectable.
// A partial map would make an apparently unique import ambiguous.
type goWorkspace struct {
	modules   map[string]string
	manifests []string
	// What the used modules say about modules outside the workspace.
	requires map[string]string         // module path -> highest required version
	altered  map[string]bool           // module path named by a replace or exclude
	sums     map[module.Version]string // source pins
	graph    map[module.Version]string // /go.mod pins
	unread   bool                      // a checksum file exists but says nothing
	legacy   bool                      // a used module's requirements can omit part of its graph
}

func (g goRead) workspace(name string, cfg *goConfig) *goWorkspace {
	if cfg.manifest == nil {
		return nil
	}
	model := g.repo.goPackages.lookups().workspace(g, name)
	// The source module must be the one the workspace uses at its directory.
	if model == nil || model.modules[cfg.manifest.Module.Mod.Path] != cfg.dir {
		return nil
	}
	return model
}

// readWorkspace reads what go.work says for every module it uses.
func (g goRead) readWorkspace(name string) *goWorkspace {
	src, code := readSource(g.repo, name)
	if code != "" {
		return nil
	}
	work, err := modfile.ParseWork(name, src, nil)
	if err != nil || len(work.Replace) != 0 || len(work.Godebug) != 0 ||
		goModConfigurationIssue(&modfile.File{Go: work.Go, Toolchain: work.Toolchain}) != "" {
		return nil
	}
	workVersion := "go1.18"
	if work.Go != nil {
		workVersion = "go" + work.Go.Version
	}
	model := &goWorkspace{modules: make(map[string]string, len(work.Use)), requires: map[string]string{},
		altered: map[string]bool{}, sums: map[module.Version]string{},
		graph: map[module.Version]string{}}
	// config() already records go.work.sum as an input.
	model.addSums(g.repo, path.Join(path.Dir(name), "go.work.sum"))
	roots := make(map[string]bool, len(work.Use))
	replacements := make(map[module.Version]module.Version)
	for _, use := range work.Use {
		root, ok := g.workspaceUseDir(path.Dir(name), use.Path)
		if !ok || roots[root] {
			return nil
		}
		roots[root] = true
		modsrc, code := readSource(g.repo, path.Join(root, "go.mod"))
		if code != "" {
			return nil
		}
		manifest, err := modfile.Parse(path.Join(root, "go.mod"), modsrc, goModWrittenVersion)
		if err != nil || manifest.Module == nil || module.CheckImportPath(manifest.Module.Mod.Path) != nil ||
			goModConfigurationIssue(manifest) != "" {
			return nil
		}
		if manifest.Go != nil && goversion.Compare("go"+manifest.Go.Version, "go1.21") >= 0 &&
			goversion.Compare(workVersion, "go"+manifest.Go.Version) < 0 {
			return nil
		}
		identity := manifest.Module.Mod.Path
		if identity == "go" || identity == "toolchain" {
			// Go reserves these module identities for language and toolchain versions.
			return nil
		}
		if _, exists := model.modules[identity]; exists {
			return nil
		}
		model.modules[identity] = root
		model.manifests = append(model.manifests, path.Join(root, "go.mod"))
		if sum := path.Join(root, "go.sum"); model.addSums(g.repo, sum) {
			model.manifests = append(model.manifests, sum)
		}
		if len(manifest.Require) != 0 &&
			(manifest.Go == nil || goversion.Compare("go"+manifest.Go.Version, "go1.17") < 0) {
			model.legacy = true
		}
		for _, require := range manifest.Require {
			if semver.Compare(require.Mod.Version, model.requires[require.Mod.Path]) > 0 {
				model.requires[require.Mod.Path] = require.Mod.Version
			}
		}
		for _, exclude := range manifest.Exclude {
			model.altered[exclude.Mod.Path] = true
		}
		for _, replace := range manifest.Replace {
			target := replace.New
			if target.Version == "" {
				if strings.ContainsAny(target.Path, "\\:") {
					return nil
				}
				if path.IsAbs(target.Path) {
					target.Path = path.Clean(target.Path)
				} else {
					target.Path = path.Clean(path.Join(root, target.Path))
				}
			}
			if prior, exists := replacements[replace.Old]; exists && prior != target {
				return nil
			}
			replacements[replace.Old] = target
			model.altered[replace.Old.Path] = true
		}
	}
	// Workspace vendor mode is selected from the workspace root, independently
	// of the source module's own vendor directory.
	if _, err := g.repo.Stat(path.Join(path.Dir(name), "vendor")); !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return model
}

func (g goRead) workspaceUseDir(at, operand string) (string, bool) {
	if operand == "" || path.IsAbs(operand) || strings.ContainsAny(operand, "\\:") {
		return "", false
	}
	for _, part := range strings.Split(operand, "/") {
		if part == ".." && at == "." {
			return "", false
		}
		at = path.Join(at, part)
		info, err := g.repo.Stat(at)
		if err != nil || !info.IsDir() {
			return "", false
		}
	}
	return at, true
}

// addSums records the pins of one checksum file and reports whether it was
// read. A file that is present and unreadable leaves every version unknown.
func (w *goWorkspace) addSums(repo repositoryFS, name string) bool {
	if _, err := repo.Stat(name); errors.Is(err, fs.ErrNotExist) {
		return false
	}
	body, code := readSource(repo, name)
	payloads, manifests := goModuleSums(body)
	if code != "" || payloads == nil {
		w.unread = true
		return false
	}
	maps.Copy(w.sums, payloads)
	maps.Copy(w.graph, manifests)
	return true
}

func (g goRead) resolveWorkspaceImport(cfg *goConfig, work *goWorkspace, fromDir, raw string, line int) {
	refuse := func() { g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain, DecideConfigFile) }
	// The standard library wins over a dotless workspace module.
	if g.resolveRuntimeImport(cfg.manifest, raw, line) {
		return
	}
	if first, _, _ := strings.Cut(raw, "/"); !strings.Contains(first, ".") {
		refuse()
		return
	}
	var root, suffix string
	for identity, candidate := range work.modules {
		s, matches := importSuffix(raw, identity)
		if !matches {
			continue
		}
		if root != "" {
			refuse()
			return
		}
		root, suffix = candidate, s
	}
	if !goInternalImportVisible(cfg, fromDir, raw) {
		refuse()
		return
	}
	var required []module.Version
	for name, version := range work.requires {
		if _, used := work.modules[name]; used {
			continue
		}
		if _, covers := importSuffix(raw, name); covers {
			required = append(required, module.Version{Path: name, Version: version})
		}
	}
	target := path.Join(root, suffix)
	if root != "" && len(required) != 0 {
		// Both may hold the package, which Go rejects as ambiguous. A missing
		// directory leaves the requirement as the only supplier.
		if _, err := g.repo.Stat(target); !errors.Is(err, fs.ErrNotExist) {
			refuse()
			return
		}
		root = ""
	}
	if root == "" {
		if !work.pinned(required) {
			refuse()
			return
		}
		// With two covering modules the supplier is not known, so name neither.
		to, version := "go:"+raw, ""
		if len(required) == 1 {
			to, version = "go:"+required[0].Path+"+"+raw, required[0].Version
		}
		g.edge(KindImport, raw, to, ResolvedExternal, version, line)
		return
	}
	// The importer's own module binds as it does without the workspace, which
	// reports a conditional file as a stop and keeps the edge.
	if root == cfg.dir {
		if (target == fromDir && target != g.externalDir) || !g.withinPackage(root, target) || !g.bindImportTarget(target, raw, line) {
			refuse()
		}
		return
	}
	scratch := newResult(g.out.Path, "go")
	probe := goRead{ctx: g.ctx, repo: g.repo, out: &scratch, anyBuild: g.anyBuild}
	if target == fromDir || !probe.withinPackage(root, target) ||
		!probe.packageSources(target, "", "", true) || len(scratch.Unknowns) != 0 {
		refuse()
		return
	}
	tagged := false
	if g.anyBuild {
		_, always := probe.packagePresent(target, probe.targetPackage(target))
		tagged = !always
	}
	g.add(Edge{Kind: KindImport, Raw: raw, To: target, Resolution: ResolvedDirectory, Line: line, BuildTagged: tagged})
}

// pinned reports whether every covering module has a known selected version.
// A dependency's own manifest can still raise a version without a trace here.
func (w *goWorkspace) pinned(required []module.Version) bool {
	if len(required) == 0 || w.legacy || w.unread {
		return false
	}
	for _, m := range required {
		if _, pinned := w.sums[m]; !pinned || w.altered[m.Path] {
			return false
		}
		// A pin for a later version means the graph may select it.
		for _, pins := range []map[module.Version]string{w.sums, w.graph} {
			for other := range pins {
				if other.Path == m.Path && semver.Compare(other.Version, m.Version) > 0 {
					return false
				}
			}
		}
	}
	return true
}
