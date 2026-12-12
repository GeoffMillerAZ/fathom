package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type f206Pair struct {
	deltaPair
	pin, selection string
	c3, c4         int
	gitlinkOrVCS   bool
	otherHidden    bool
	coverage       bool
}

func (p f206Pair) flagged() bool { return strings.HasPrefix(p.selection, "flagged-") }
func (p f206Pair) control() bool { return strings.HasSuffix(p.selection, "-control") }

type f206Move struct{ from, to string }

type f206Expected struct {
	moves      map[f206Move]view.FileIdentity
	groups     map[view.FileIdentity]view.DeltaGroup
	identities []f206NativeIdentity
}

type f206Snapshot struct {
	old, new []treeRow
	diffA    []diffRow
}

type f206Issue struct {
	Bar, Check string
}

type f206Assessment struct {
	paths    deltaGrade
	issues   []f206Issue
	examples []string
	hidden   []string
	refusal  string
	c3, c4   int
}

func (g *f206Assessment) reject(bar, check, detail string) {
	g.issues = append(g.issues, f206Issue{bar, check})
	if len(g.examples) < 40 {
		g.examples = append(g.examples, bar+" "+check+": "+detail)
	}
}

func gradeF206Pair(pair f206Pair, snapshot f206Snapshot, expected f206Expected, result view.DeltaResult) f206Assessment {
	g := f206Assessment{paths: deltaGrade{Pairs: 1, OraclePaths: len(snapshot.diffA)}}
	g.gradeMoves(pair, expected, result)
	// A refusal with a move has already been checked. Refused pairs give no credit.
	if result.Old.Refused != "" || result.New.Refused != "" {
		g.refusal = result.Old.Refused + "|" + result.New.Refused
		g.paths.PairsRefused = 1
		return g
	}
	g.paths.PairsRead = 1
	g.paths.ReadOraclePaths = len(snapshot.diffA)
	g.paths.Residuals = make(map[string]int)
	for _, residual := range result.Residuals {
		g.paths.Residuals[residual.Reason]++
	}
	gradeDeltaPaths(snapshot.old, snapshot.new, snapshot.diffA, result, &g.paths, func(format string, args ...any) {
		if len(g.paths.Examples) < 40 {
			g.paths.Examples = append(g.paths.Examples, fmt.Sprintf(format, args...))
		}
	})
	g.gradeGroups(expected.groups, result.Groups)
	if !pair.flagged() && len(g.hidden) == 0 {
		g.c4 = len(expected.groups)
	}
	return g
}

func (g *f206Assessment) gradeMoves(pair f206Pair, expected f206Expected, result view.DeltaResult) {
	groupPaths := map[string]bool{}
	for _, group := range expected.groups {
		for _, p := range group.Removed {
			groupPaths[p] = true
		}
		for _, p := range group.Added {
			groupPaths[p] = true
		}
	}
	seen := map[f206Move]bool{}
	g.hidden = f206Hidden(result.Old, result.New)
	refused := result.Old.Refused != "" || result.New.Refused != ""
	for _, move := range result.Moves {
		key := f206Move{move.From, move.To}
		detail := fmt.Sprintf("%q -> %q", key.from, key.to)
		if seen[key] {
			g.reject("B3", "duplicate-move", detail)
		}
		seen[key] = true
		if groupPaths[move.From] || groupPaths[move.To] {
			g.reject("B3", "group-member-move", detail)
			g.reject("B4", "group-member-move", detail)
		}
		switch {
		case pair.flagged():
			g.reject("B3", "flagged-move", detail)
		case pair.control():
			g.reject("B3", "control-move", detail)
		case refused:
			g.reject("B3", "refused-move", detail)
		case len(g.hidden) != 0:
			g.reject("B3", "hidden-move", detail)
		default:
			if want, ok := expected.moves[key]; !ok {
				g.reject("B3", "unexpected-rename", detail)
			} else if want != move.Identity {
				g.reject("B3", "rename-identity", detail)
			}
		}
	}
	if pair.flagged() || refused || len(g.hidden) != 0 {
		return
	}
	g.c3 = len(expected.moves)
	var missing []f206Move
	for want := range expected.moves {
		if !seen[want] {
			missing = append(missing, want)
		}
	}
	slices.SortFunc(missing, func(a, b f206Move) int {
		return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.to, b.to))
	})
	for _, want := range missing {
		g.reject("B3", "missing-rename", fmt.Sprintf("%q -> %q", want.from, want.to))
	}
}

func (g *f206Assessment) gradeGroups(expected map[view.FileIdentity]view.DeltaGroup, actual []view.DeltaGroup) {
	seen := map[view.FileIdentity]bool{}
	for _, group := range actual {
		if seen[group.Identity] {
			g.reject("B4", "duplicate-group", group.Identity.SHA256)
			continue
		}
		seen[group.Identity] = true
		want, ok := expected[group.Identity]
		if !ok {
			if len(group.Removed) > 1 || len(group.Added) > 1 {
				g.reject("B4", "unexpected-group", group.Identity.SHA256)
			}
			continue
		}
		if !f206SamePaths(want.Removed, group.Removed) || !f206SamePaths(want.Added, group.Added) ||
			want.Unchanged != group.Unchanged {
			g.reject("B4", "group-members", fmt.Sprintf("%s: removed %q added %q unchanged %d",
				group.Identity.SHA256, group.Removed, group.Added, group.Unchanged))
		}
	}
	var missing []string
	for identity := range expected {
		if !seen[identity] {
			missing = append(missing, identity.SHA256)
		}
	}
	slices.Sort(missing)
	for _, identity := range missing {
		g.reject("B4", "missing-group", identity)
	}
}

func f206SamePaths(a, b []string) bool {
	old, new := slices.Clone(a), slices.Clone(b)
	slices.Sort(old)
	slices.Sort(new)
	return slices.Equal(old, new)
}

func f206Hidden(roots ...view.DeltaRoot) []string {
	var kinds []string
	for _, root := range roots {
		for _, skip := range root.Skipped {
			if skip.Path != ".git" {
				kinds = append(kinds, skip.Reason)
			}
		}
		for _, residual := range root.Residuals {
			if residual.Reason != view.ResidualOversize {
				kinds = append(kinds, residual.Reason)
			}
		}
	}
	slices.Sort(kinds)
	return slices.Compact(kinds)
}

type f206Read struct {
	Digest                 string
	Millis                 int64
	OldRefusal, NewRefusal string
}

func (r f206Read) timeRefused() bool {
	return r.OldRefusal == "time-limit" || r.NewRefusal == "time-limit"
}
