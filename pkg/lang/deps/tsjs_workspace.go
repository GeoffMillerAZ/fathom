package deps

import (
	"bytes"
	"encoding/json"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// workspaceMemberBase gives the folder of the workspace member an importer in importerDir gets for pkg, on a tree
// with nothing installed. ok is false with no code where no workspace root above the importer has a member of that
// name. A code says why a member of that name may be meant and cannot be named.
func (g *tsjsRead) workspaceMemberBase(importerDir, pkg string) (dir string, ok bool, code UnknownCode) {
	// A name no manifest carries is no member, and an inventory that failed is for the absence proof to report.
	inventory, code := g.packageInventory()
	if code != "" || !inventory.names[pkg] {
		return "", false, ""
	}
	for root := importerDir; ; root = path.Dir(root) {
		patterns, pnpm, code := g.workspacePatterns(root)
		if code != "" {
			return "", false, code
		}
		if patterns != nil {
			raw, err := json.Marshal(patterns)
			if err != nil {
				return "", false, UnknownParseError
			}
			key := func(d string) string {
				if root == "." {
					return d
				}
				return strings.TrimPrefix(d, root+"/")
			}
			// An importer the root does not list is not part of this workspace.
			if importerDir == root || tsjsWorkspaceCovers(raw, key(importerDir)) {
				return g.workspaceMember(inventory, pkg, pnpm, func(d string) bool {
					return d != root && tsjsWithin(root, d) && !slices.Contains(strings.Split(d, "/"), "node_modules") &&
						tsjsWorkspaceCovers(raw, key(d))
				})
			}
		}
		// pnpm takes the nearest pnpm-workspace.yaml and looks no further.
		if pnpm || root == "." {
			return "", false, ""
		}
	}
}

// workspacePatterns reads the member patterns a root declares, nil where dir is no root. pnpm reads
// pnpm-workspace.yaml and never the workspaces of package.json, so a file without packages declares no member.
func (g *tsjsRead) workspacePatterns(dir string) (patterns []string, pnpm bool, code UnknownCode) {
	data, pnpm, code := g.metadata(path.Join(dir, "pnpm-workspace.yaml"))
	if code != "" {
		return nil, false, code
	}
	if pnpm {
		var doc struct{ Packages []string }
		if yaml.Unmarshal(data, &doc) != nil {
			return nil, false, UnknownParseError
		}
		patterns = append([]string{}, doc.Packages...)
	} else {
		data, exists, code := g.metadata(path.Join(dir, "package.json"))
		var manifest struct{ Workspaces json.RawMessage }
		if code != "" || !exists {
			return nil, false, code
		}
		if json.Unmarshal(data, &manifest) != nil {
			return nil, false, UnknownParseError
		}
		if manifest.Workspaces == nil || string(manifest.Workspaces) == "null" {
			return nil, false, ""
		}
		if json.Unmarshal(manifest.Workspaces, &patterns) != nil {
			var object struct{ Packages []string }
			if json.Unmarshal(manifest.Workspaces, &object) != nil || object.Packages == nil {
				return nil, false, UnknownUnsupportedConstruct
			}
			patterns = object.Packages
		}
	}
	for _, pattern := range patterns {
		if _, err := path.Match(pattern, ""); err != nil || strings.ContainsAny(pattern, "{}()") {
			return nil, false, UnknownUnsupportedConstruct
		}
	}
	if pnpm {
		// A negated pattern of pnpm excludes wherever it stands.
		slices.SortStableFunc(patterns, func(a, b string) int {
			negated := func(s string) int {
				if strings.HasPrefix(s, "!") {
					return 1
				}
				return 0
			}
			return negated(a) - negated(b)
		})
	}
	return patterns, pnpm, ""
}

// workspaceMember picks the one member called pkg and checks that the importer asks for that member and not for a
// published package.
func (g *tsjsRead) workspaceMember(inventory *tsjsPackageInventory, pkg string, pnpm bool, member func(dir string) bool) (string, bool, UnknownCode) {
	var found []tsjsIdentity
	for _, identity := range inventory.identities[pkg] {
		if member(identity.dir) {
			found = append(found, identity)
		}
	}
	// A broken manifest could be a second member, or the only one.
	for _, data := range inventory.broken {
		if bytes.Contains(data, []byte(pkg)) || bytes.IndexByte(data, '\\') >= 0 {
			return "", false, UnknownParseError
		}
	}
	// A link to a folder is not followed. Where a pattern selects a member of
	// this name through one, the member is not named.
	for _, link := range inventory.links {
		for _, identity := range inventory.identities[pkg] {
			if link.target == "" || identity.dir != link.target && !tsjsWithin(link.target, identity.dir) {
				continue
			}
			if member(path.Join(link.dir, strings.TrimPrefix(identity.dir, link.target))) {
				return "", false, UnknownUnresolvedAlias
			}
		}
	}
	if len(found) == 0 {
		return "", false, ""
	}
	spec := tsjsDependencySpec(g.sourceManifest.raw, pkg)
	rest, protocol := strings.CutPrefix(spec, "workspace:")
	// workspace:name@range and workspace:path name another package. pnpm installs "*" and a version from the
	// registry unless it is told to link them.
	linked := protocol && rest != "" && !strings.ContainsAny(rest, "@/\\") && !strings.HasPrefix(rest, ".") ||
		!pnpm && (spec == "*" || spec == found[0].version && tsjsExactVersion.MatchString(spec))
	if len(found) != 1 || !linked {
		return "", false, UnknownUnresolvedAlias
	}
	return found[0].dir, true, ""
}

// memberImport resolves an import of the workspace member in base. An entry that is written and not in the tree is
// a build output, so nothing stands in for it.
func (g *tsjsRead) memberImport(r tsjsRequest, base, sub string, require bool) {
	p, code := g.manifest(base)
	if code == "" && sub == "" && (len(p.raw.Exports) == 0 || g.config.resolution == "node10") {
		entry := p.types
		if entry == "" {
			entry = p.main
		}
		if entry != "" && len(p.raw.TypesVersions) == 0 {
			name := tsjsJoin(base, entry)
			if name == "" || !tsjsWithin(base, name) {
				g.finishTarget(r, "", UnknownUnsupportedConstruct)
				return
			}
			to, code := g.localTarget(name, true, false)
			g.finishTarget(r, to, code)
			g.runtimeSibling(r, name, to)
			return
		}
	}
	// Node's ES module rules add no extension and no index to a subpath. tsc follows them.
	bare := code == "" && sub != "" && (len(p.raw.Exports) == 0 || g.config.resolution == "node10") &&
		len(p.raw.TypesVersions) == 0 && !require && g.config.resolution != "bundler" && g.config.resolution != "node10"
	if bare {
		to, code := g.localTarget(path.Join(base, sub), false, false)
		g.finishTarget(r, to, code)
		g.runtimeSibling(r, path.Join(base, sub), to)
		return
	}
	g.packageImport(r, base, sub, require)
}
