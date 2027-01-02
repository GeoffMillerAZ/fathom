package compose

import (
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const rollupNotScriptSource = "not-script-source"

func rollupScriptSource(name string) bool {
	return slices.Contains(rollupSourceExts, path.Ext(name)) &&
		!slices.Contains(strings.Split(name, "/"), "node_modules")
}

func isScriptUnit(u RollupUnit) bool {
	return u.Kind == rollupNPMPackage || u.Kind == rollupFile &&
		(u.Reason == rollupNoWorkspaceMember || slices.Contains(u.Incomplete, RollupCause{Code: rollupImportsUnread}))
}

// Prepare membership before counting source edges. A nearer nonmember
// manifest ends membership even when its files still contribute to drift.
func scriptRollup(inv rollupInventory) RollupReport {
	units, declared, skipped := rollupNPMUnits(inv)
	r := RollupReport{ScriptEdges: true, Units: units, Edges: declared, Skipped: append(slices.Clone(inv.Skipped), skipped...)}
	rollupScriptMembers(inv, &r)
	return r
}

func (t *rollupTree) addScripts(r *RollupReport) {
	t.scripts = r
	for i := range r.Units {
		u := &r.Units[i]
		u.Incomplete = slices.DeleteFunc(u.Incomplete, func(c RollupCause) bool { return c.Code == rollupImportsUnread })
		if u.Kind == rollupFile {
			u.Incomplete = append(u.Incomplete, RollupCause{Code: rollupNoWorkspaceMember, Path: u.Key})
		}
		if u.Drift != nil {
			for _, gap := range u.Drift.Unread {
				if gap.Code == rollupSkippedSource || gap.Code == rollupUnreadLanguage {
					u.Incomplete = append(u.Incomplete, gap)
				}
			}
		}
		t.units[u.ID] = u
		for _, m := range u.Members {
			t.unitOf[m] = u.ID
		}
	}
}

// A config or data file names the actual endpoint. Reading it as a
// dependency does not make it an importer or attach it to a package.
func (t *rollupTree) scriptFileTarget(e deps.Edge) string {
	if id, ok := t.unitOf[e.To]; ok && isScriptUnit(*t.units[id]) {
		return id
	}
	id := rollupFile + ":" + e.To
	if t.units[id] == nil {
		t.units[id] = &RollupUnit{ID: id, Kind: rollupFile, Key: e.To, Reason: rollupNotScriptSource}
	}
	return id
}

func isScriptTarget(u RollupUnit) bool {
	return u.Reason == rollupNotScriptSource || u.Reason == rollupNotGoSource ||
		strings.HasPrefix(u.ID, "ext:npm:") || strings.HasPrefix(u.ID, "ext:node:")
}

func scriptReverseGaps(out *RollupDeps, target RollupUnit, skipped []RollupSkip) {
	// An embed endpoint has only the Go importers. The script importers
	// of the same source point at its package, not this file id.
	if target.Reason == rollupNotGoSource && rollupScriptSource(target.Key) && len(target.Members) == 0 {
		out.Incomplete = append(out.Incomplete, RollupCause{Code: "member-of-package", Path: target.Key})
	}
	for _, skip := range skipped {
		// File-limit skips already have an incomplete unit.
		if skip.Reason == rollupFileLimit || slices.Contains(strings.Split(skip.Path, "/"), "node_modules") {
			continue
		}
		file := path.Base(skip.Path)
		if skip.Subtree || skip.Reason == "symlink" || rollupScriptSource(skip.Path) || file == rollupNPMManifest || file == rollupPnpmFile {
			out.Incomplete = append(out.Incomplete, RollupCause{Code: rollupSkippedMember, Path: skip.Path})
		}
	}
	if len(out.Incomplete) != 0 {
		out.Complete = false
	}
}
