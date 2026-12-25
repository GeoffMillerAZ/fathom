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
	rollupNPMPackage    = "npm-package"
	rollupDeclared      = "declared"
	rollupImportsUnread = "imports-not-read"
	rollupPnpmFile      = "pnpm-workspace.yaml"
	rollupNPMManifest   = "package.json"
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

// rollupWorkspace is the root's member patterns. In a pnpm file a negation
// always excludes; in package.json the last matching pattern wins.
type rollupWorkspace struct {
	patterns []string
	pnpm     bool
}

func (w rollupWorkspace) holds(dir string) bool {
	held := false
	for _, pattern := range w.patterns {
		rest, negated := strings.CutPrefix(pattern, "!")
		if rollupGlob(strings.Split(path.Clean(rest), "/"), strings.Split(dir, "/")) {
			if negated && w.pnpm {
				return false
			}
			held = !negated
		}
	}
	return held
}

// rollupGlob matches path segments. A wildcard never matches a dot name.
func rollupGlob(pattern, name []string) bool {
	if len(pattern) == 0 {
		return len(name) == 0
	}
	if pattern[0] == "**" {
		return rollupGlob(pattern[1:], name) || len(name) != 0 && !strings.HasPrefix(name[0], ".") && rollupGlob(pattern, name[1:])
	}
	if len(name) == 0 || strings.HasPrefix(name[0], ".") && !strings.HasPrefix(pattern[0], ".") && name[0] != "." {
		return false
	}
	ok, err := path.Match(pattern[0], name[0])
	return err == nil && ok && rollupGlob(pattern[1:], name[1:])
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
			return rollupWorkspace{patterns: *file.Packages, pnpm: true}, nil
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
	return rollupWorkspace{patterns: patterns}, nil
}

// rollupNPMUnits returns one unit per member package of the root workspace
// and one declared edge per member dependency. Imports are not read, so every
// unit reads incomplete. A member that cannot be told apart is listed.
func rollupNPMUnits(inv rollupInventory) ([]RollupUnit, []RollupEdge, []RollupSkip) {
	workspace, skips := readRollupWorkspace(inv)
	// A pattern with braces or an extended glob is not expanded here, so the
	// member set may be short or long.
	var causes []RollupCause
	if slices.ContainsFunc(workspace.patterns, func(p string) bool { return strings.ContainsAny(p, "{}()") }) {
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
