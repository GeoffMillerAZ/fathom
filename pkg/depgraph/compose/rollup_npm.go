package compose

import (
	"encoding/json"
	"os"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const (
	rollupNoWorkspaceMember = "no-workspace-member"
	rollupNPMPackage        = "npm-package"
	rollupDeclared          = "declared"
	rollupImportsUnread     = "imports-not-read"
	rollupPnpmFile          = "pnpm-workspace.yaml"
	rollupNPMManifest       = "package.json"
)

// rollupManifest is a package.json or pnpm-workspace.yaml as listed. Unread
// means it could not be read within the per-file bound.
type rollupManifest struct {
	Src    []byte
	Unread bool
}

type rollupPackageJSON struct {
	Name                 string                     `json:"name"`
	Workspaces           json.RawMessage            `json:"workspaces"`
	Dependencies         map[string]json.RawMessage `json:"dependencies"`
	DevDependencies      map[string]json.RawMessage `json:"devDependencies"`
	PeerDependencies     map[string]json.RawMessage `json:"peerDependencies"`
	OptionalDependencies map[string]json.RawMessage `json:"optionalDependencies"`
}

// rollupWorkspace is shared by unit rollup and package identity across roots.
type rollupWorkspace struct {
	include, exclude  [][]string
	pnpm, unsupported bool
}

func workspacePatterns(patterns []string, pnpm bool) rollupWorkspace {
	w := rollupWorkspace{pnpm: pnpm}
	for _, raw := range patterns {
		pattern, negative := strings.CutPrefix(raw, "!")
		if strings.ContainsAny(pattern, "{}()") {
			w.unsupported = true
		}
		parts := strings.Split(path.Clean(pattern), "/")
		for _, part := range parts {
			if _, err := path.Match(part, ""); err != nil {
				w.unsupported = true
			}
		}
		if negative {
			w.exclude = append(w.exclude, parts)
			continue
		}
		if !pnpm {
			// npm drops an earlier exclusion when the later pattern itself
			// falls under it. A broader wildcard does not undo an exclusion.
			w.exclude = slices.DeleteFunc(w.exclude, func(old []string) bool { return rollupGlob(old, parts) })
		}
		w.include = append(w.include, parts)
	}
	return w
}

func (w rollupWorkspace) holds(dir string) bool {
	parts := strings.Split(dir, "/")
	matches := func(pattern []string) bool { return rollupGlob(pattern, parts) }
	return slices.ContainsFunc(w.include, matches) && !slices.ContainsFunc(w.exclude, matches)
}

// ** spans zero or more non-hidden segments. Only the last ** needs
// another try, so adjacent wildcards cannot multiply the search tree.
func rollupGlob(pattern, name []string) bool {
	i, j, star, retry := 0, 0, -1, 0
	for j < len(name) {
		if i < len(pattern) {
			if pattern[i] == "**" {
				star, retry = i, j
				i++
				continue
			}
			if !strings.HasPrefix(name[j], ".") || strings.HasPrefix(pattern[i], ".") || name[j] == "." {
				if ok, err := path.Match(pattern[i], name[j]); err == nil && ok {
					i++
					j++
					continue
				}
			}
		}
		if star < 0 || retry >= len(name) || strings.HasPrefix(name[retry], ".") {
			return false
		}
		retry++
		i, j = star+1, retry
	}
	for i < len(pattern) && pattern[i] == "**" {
		i++
	}
	return i == len(pattern)
}

// readRollupWorkspace picks the root's member patterns. A root file that was
// not read is listed, and no other file is read in its place.
func readRollupWorkspace(inv rollupInventory) (rollupWorkspace, []RollupSkip) {
	for _, s := range inv.Skipped {
		// The walk already lists it.
		if s.Path == rollupPnpmFile || s.Path == rollupNPMManifest {
			return rollupWorkspace{}, nil
		}
	}
	bad := func(name, reason string) (rollupWorkspace, []RollupSkip) {
		return rollupWorkspace{}, []RollupSkip{{Path: name, Reason: reason}}
	}
	if m, ok := inv.Manifests[rollupPnpmFile]; ok {
		if m.Unread {
			return bad(rollupPnpmFile, "unreadable")
		}
		var file struct {
			Packages *[]string `yaml:"packages"`
		}
		if yaml.Unmarshal(m.Src, &file) != nil {
			return bad(rollupPnpmFile, "bad-yaml")
		}
		if file.Packages != nil {
			return workspacePatterns(*file.Packages, true), nil
		}
	}
	m, ok := inv.Manifests[rollupNPMManifest]
	if !ok {
		return rollupWorkspace{}, nil
	}
	if m.Unread {
		return bad(rollupNPMManifest, "unreadable")
	}
	var root rollupPackageJSON
	if json.Unmarshal(m.Src, &root) != nil {
		return bad(rollupNPMManifest, "bad-json")
	}
	if len(root.Workspaces) == 0 || string(root.Workspaces) == "null" {
		return rollupWorkspace{}, nil
	}
	var patterns []string
	if json.Unmarshal(root.Workspaces, &patterns) != nil {
		var object struct{ Packages []string }
		if json.Unmarshal(root.Workspaces, &object) != nil || object.Packages == nil {
			return bad(rollupNPMManifest, "bad-workspaces")
		}
		patterns = object.Packages
	}
	return workspacePatterns(patterns, false), nil
}

// rollupNPMUnits returns one unit per member package of the root workspace
// and one declared edge per member dependency. Imports are not read, so every
// unit reads incomplete. A member that cannot be told apart is listed.
func rollupNPMUnits(inv rollupInventory) ([]RollupUnit, []RollupEdge, []RollupSkip) {
	workspace, skips := readRollupWorkspace(inv)
	// A pattern with braces or an extended glob is not expanded here, so the
	// member set may be short or long.
	var causes []RollupCause
	if workspace.unsupported {
		file := rollupNPMManifest
		if workspace.pnpm {
			file = rollupPnpmFile
		}
		skips = append(skips, RollupSkip{Path: file, Reason: "unsupported-pattern"})
		causes = append(causes, RollupCause{Code: rollupSkippedManifest, Path: file})
	}
	causes = append(causes, RollupCause{Code: rollupImportsUnread})

	members := map[string]rollupPackageJSON{}
	dirs := map[string][]string{}
	for name, m := range inv.Manifests {
		dir := path.Dir(name)
		if dir == "." || path.Base(name) != rollupNPMManifest || !workspace.holds(dir) {
			continue
		}
		var p rollupPackageJSON
		switch {
		case m.Unread:
			skips = append(skips, RollupSkip{Path: name, Reason: "unreadable"})
		case json.Unmarshal(m.Src, &p) != nil:
			skips = append(skips, RollupSkip{Path: name, Reason: "bad-json"})
		case p.Name == "":
			skips = append(skips, RollupSkip{Path: name, Reason: "no-name"})
		default:
			members[p.Name] = p
			dirs[p.Name] = append(dirs[p.Name], dir)
		}
	}
	for name, at := range dirs {
		if len(at) > 1 {
			for _, dir := range at {
				skips = append(skips, RollupSkip{Path: path.Join(dir, rollupNPMManifest), Reason: "duplicate-name"})
			}
			delete(members, name)
		}
	}
	var units []RollupUnit
	var edges []RollupEdge
	for name, p := range members {
		id := rollupNPMPackage + ":" + name
		units = append(units, RollupUnit{ID: id, Kind: rollupNPMPackage, Key: name, Dir: dirs[name][0], Members: []string{}, Incomplete: slices.Clone(causes)})
		to := map[string]bool{}
		for _, set := range []map[string]json.RawMessage{p.Dependencies, p.DevDependencies, p.PeerDependencies, p.OptionalDependencies} {
			for dep := range set {
				if _, ok := members[dep]; ok && dep != name {
					to[dep] = true
				}
			}
		}
		for dep := range to {
			edges = append(edges, RollupEdge{From: id, To: rollupNPMPackage + ":" + dep, Kind: rollupDeclared})
		}
	}
	return units, edges, skips
}

// rollupScriptMembers assigns paths, independently of the source read budget.
// A closer package.json always stops the search, even when it was skipped,
// unreadable, nameless or outside the root workspace. A partial walk can miss
// such a boundary; an unsupported exclusion can remove a candidate member.
func rollupScriptMembers(inv rollupInventory, report *RollupReport) {
	boundaries := map[string]int{}
	targets := map[string]int{}
	uncertain := false
	for name := range inv.Manifests {
		if path.Base(name) == rollupNPMManifest {
			boundaries[path.Dir(name)] = -1
		}
	}
	for _, s := range report.Skipped {
		switch s.Reason {
		case "entry-limit", "unsupported-pattern":
			uncertain = true
		}
		if path.Base(s.Path) == rollupNPMManifest {
			boundaries[path.Dir(s.Path)] = -1
		}
	}
	for i, u := range report.Units {
		switch u.Kind {
		case rollupNPMPackage:
			boundaries[u.Dir] = i
		case rollupFile:
			targets[u.Key] = i
		}
	}
	for _, name := range inv.Files {
		if !slices.Contains(rollupSourceExts, path.Ext(name)) || slices.Contains(strings.Split(name, "/"), "node_modules") {
			continue
		}
		owner := -1
		if !uncertain {
			for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
				if i, ok := boundaries[dir]; ok {
					owner = i
					break
				}
			}
		}
		if owner >= 0 {
			u := &report.Units[owner]
			u.Members = append(u.Members, name)
		}
		if i, ok := targets[name]; ok {
			// Keep the file id for incoming Go embed edges. The script
			// belongs either to its package or to this target, never both.
			u := &report.Units[i]
			causes := []RollupCause{{Code: rollupImportsUnread}}
			if owner >= 0 {
				u.Members = []string{}
			} else {
				causes = append(causes, RollupCause{Code: rollupNoWorkspaceMember})
			}
			u.Incomplete = append(causes, u.Incomplete...)
		} else if owner < 0 {
			report.Units = append(report.Units, RollupUnit{
				ID: rollupFile + ":" + name, Kind: rollupFile, Key: name, Reason: rollupNoWorkspaceMember,
				Members: []string{name}, Incomplete: []RollupCause{{Code: rollupImportsUnread}},
			})
		}
	}
	for i := range report.Units {
		if report.Units[i].Kind == rollupNPMPackage {
			slices.Sort(report.Units[i].Members)
		}
	}
}

// rollupLockPeers reads the peers from the lockfile at the root: the pnpm one
// for a pnpm workspace, else the first of npm's and Yarn's. It is nil when
// that file is missing or was not read.
func rollupLockPeers(repo *os.Root, inv rollupInventory) map[string][]string {
	names := []string{"npm-shrinkwrap.json", "package-lock.json", "yarn.lock"}
	if _, pnpm := inv.Manifests[rollupPnpmFile]; pnpm {
		names = []string{"pnpm-lock.yaml"}
	}
	for _, name := range names {
		if !slices.Contains(inv.Files, name) {
			continue
		}
		src, err := readFile(repo, name, deps.MaxLockfileBytes)
		if err != nil {
			return nil
		}
		peers, _ := deps.ReadLockPeers(name, src)
		return peers
	}
	return nil
}
