package deps

import (
	"errors"
	"io/fs"
	"path"
	"strings"

	goversion "go/version"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// A workspace is usable only when its entire module map is inspectable.
// A partial map would make an apparently unique import ambiguous.
type goWorkspace struct {
	modules   map[string]string
	manifests []string
}

func (g goRead) workspace(name string, cfg *goConfig) *goWorkspace {
	if cfg.manifest == nil {
		return nil
	}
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
	model := &goWorkspace{modules: make(map[string]string, len(work.Use))}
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
		}
	}
	if !roots[cfg.dir] || model.modules[cfg.manifest.Module.Mod.Path] != cfg.dir {
		return nil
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

func (g goRead) resolveWorkspaceImport(cfg *goConfig, work *goWorkspace, fromDir, raw string, line int) {
	refuse := func() { g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain, DecideConfigFile) }
	first, _, _ := strings.Cut(raw, "/")
	if !strings.Contains(first, ".") {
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
	if root == "" || !goInternalImportVisible(cfg, fromDir, raw) {
		refuse()
		return
	}
	target := path.Join(root, suffix)
	scratch := newResult(g.out.Path, "go")
	probe := goRead{ctx: g.ctx, repo: g.repo, out: &scratch}
	if target == fromDir || !probe.withinPackage(root, target) ||
		!probe.packageSources(target, "", "", true) || len(scratch.Unknowns) != 0 {
		refuse()
		return
	}
	g.edge(KindImport, raw, target, ResolvedDirectory, "", line)
}
