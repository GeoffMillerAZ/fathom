package boundaries

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// ImportTree is the evidence a reachable rule walks. The caller supplies every
// arc: the evaluator reads nothing. Provisional.
type ImportTree struct {
	// Files are the dependency reads of the whole tree. A file that is absent
	// is unread. A record with an invalid path means part of the tree is
	// unknown.
	Files []deps.FileDeps
	// Members lists the files behind a directory that an import names. A
	// directory without an entry is not walked.
	Members map[string][]string
	// Starts limits the governed files to these paths. Nil means every
	// governed file in Files.
	Starts []string
}

// Step is one import of a chain: From imports To at Line. Line is zero for the
// package initializer that an import runs without naming it.
type Step struct {
	From string `json:"from"`
	Line int    `json:"line"`
	To   string `json:"to"`
}

// Chain is one shortest chain of imports from a governed file to a denied
// target. It is the shortest in the arcs read.
type Chain struct {
	File  string `json:"file"`
	Steps []Step `json:"steps"`
}

// Reachable reports whether any rule forbids reaching a target through a chain
// of imports. Provisional.
func (r Rules) Reachable() bool {
	return slices.ContainsFunc(r.rules, func(r rule) bool { return r.reachable })
}

type reachNode struct {
	record  UnverifiedFile
	vouched bool
	arcs    []Step
}

// reachNodes merges the records of each path. A second record never raises
// what the first one vouched.
func reachNodes(tree ImportTree) (map[string]*reachNode, bool) {
	checked, unknownScope := checkedFiles(vouchUnpinned(tree.Files))
	// checkedFiles drops implied edges. A chain runs them, so keep them.
	implied := map[string][]Step{}
	for _, file := range tree.Files {
		for _, edge := range file.Edges {
			if edge.Implied && edge.Resolution == deps.ResolvedFile && validImplied(edge, file.Path, file.Dialect) && validDependencyPath(file.Path) {
				implied[file.Path] = append(implied[file.Path], Step{From: file.Path, To: edge.To})
			}
		}
	}
	nodes := map[string]*reachNode{}
	for _, file := range checked {
		n := nodes[file.Path]
		if n == nil {
			n = &reachNode{vouched: true, arcs: implied[file.Path]}
			nodes[file.Path] = n
		}
		vouched := file.Complete || vouchedData(file)
		if !vouched || n.record.Path == "" {
			n.record = UnverifiedFile{
				Path: file.Path, Dialect: file.Dialect, Measured: file.Measured, Trusted: file.Trusted,
				Unknowns: file.Unknowns,
			}
		}
		n.vouched = n.vouched && vouched
		for _, edge := range file.Edges {
			// An external or runtime name carries its ecosystem, so it never
			// collides with a tree path.
			n.arcs = append(n.arcs, Step{From: file.Path, Line: edge.Line, To: edge.To})
		}
	}
	for _, n := range nodes {
		slices.SortFunc(n.arcs, compareSteps)
		n.arcs = slices.Compact(n.arcs)
	}
	return nodes, unknownScope
}

// vouchUnpinned returns a copy of files in which a read whose only unknowns are
// unpinned external packages is complete. Such a name is proven outside the
// tree, so it cannot hide a chain.
func vouchUnpinned(files []deps.FileDeps) []deps.FileDeps {
	out := slices.Clone(files)
	for i, f := range out {
		if !f.Complete && len(f.Unknowns) > 0 && !slices.ContainsFunc(f.Unknowns, func(u deps.Unknown) bool {
			return u.Code != deps.UnknownExternalUnpinned
		}) {
			out[i].Complete, out[i].Unknowns = true, nil
		}
	}
	return out
}

// vouchedData reports a data file whose reader certifies that it imports
// nothing without calling the whole read complete.
func vouchedData(file deps.FileDeps) bool {
	return file.Dialect == "json" && (file.Measured || file.Trusted) && len(file.Edges) == 0 &&
		slices.ContainsFunc(deps.ProjectFileCoverage(file), func(r coverage.Record) bool {
			return r.Family == coverage.Family(deps.KindImport) && r.State == coverage.Vouched
		})
}

func compareSteps(a, b Step) int {
	return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.To, b.To), cmp.Compare(a.From, b.From))
}

// EvaluateReachable evaluates the deny_reachable rules of a ruleset, sorted by
// rule ID. A governed file violates a rule when a chain of one or more imports
// leads to a denied target other than the file itself. An except entry applies to the pair of start and
// target, not to the steps between. A file with no chain is clean only when
// every file on its walk is vouched. A read whose only unknowns are unpinned
// external packages is vouched. Otherwise it is listed in Undecided and
// the files that stopped the walk are in Unverified. External and runtime
// targets end a chain, because their packages are not read. Provisional.
func EvaluateReachable(rules Rules, tree ImportTree) []Result {
	nodes, unknownScope := reachNodes(tree)
	starts := tree.Starts
	if starts == nil {
		starts = slices.Collect(maps.Keys(nodes))
	}
	starts = slices.Clone(starts)
	slices.Sort(starts)
	starts = slices.Compact(starts)
	results := []Result{}
	for _, r := range rules.rules {
		if !r.reachable {
			continue
		}
		res := Result{ID: r.id, Verdict: VerdictClean, Violations: []deps.Edge{}, Unverified: []UnverifiedFile{}}
		if unknownScope {
			res.Unverified = append(res.Unverified, UnverifiedFile{Path: withheld, Unknowns: []deps.Unknown{}})
		}
		stoppers := map[string]UnverifiedFile{}
		for _, start := range starts {
			if !validDependencyPath(start) || !matches(r.from, "", start) {
				continue
			}
			res.MatchedFiles++
			steps, stopped := r.walk(start, nodes, tree.Members)
			maps.Copy(stoppers, stopped)
			switch {
			case steps != nil:
				res.Chains = append(res.Chains, Chain{File: start, Steps: steps})
			case len(stopped) > 0:
				res.Undecided = append(res.Undecided, start)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(stoppers)) {
			res.Unverified = append(res.Unverified, stoppers[name])
		}
		switch {
		case len(res.Chains) > 0:
			res.Verdict = VerdictViolated
		case len(res.Unverified) > 0 || res.MatchedFiles == 0:
			res.Verdict = VerdictUnverified
		}
		slices.SortFunc(res.Unverified, compareUnverified)
		results = append(results, res)
	}
	return results
}

// walk is a breadth first walk from start. It returns the first chain to a
// denied target, and what on the walk may hide an import.
func (r rule) walk(start string, nodes map[string]*reachNode, members map[string][]string) ([]Step, map[string]UnverifiedFile) {
	stoppers := map[string]UnverifiedFile{}
	stop := func(name string) {
		stoppers[name] = UnverifiedFile{Path: name, Unknowns: []deps.Unknown{}}
	}
	// via holds the step that first reached each file.
	via := map[string]Step{}
	seen := map[string]bool{start: true}
	var found []Step
	chain := func(last Step) []Step {
		out := []Step{last}
		for at := last.From; at != start; at = via[at].From {
			out = append(out, via[at])
		}
		slices.Reverse(out)
		return out
	}
	for queue := []string{start}; len(queue) > 0; queue = queue[1:] {
		n := nodes[queue[0]]
		if n == nil {
			stop(queue[0])
			continue
		}
		if !n.vouched {
			stoppers[n.record.Path] = n.record
		}
		for _, arc := range n.arcs {
			if found == nil && r.denies(start, arc.To) {
				found = chain(arc)
			}
			if ecosystemOf(arc.To) != "" {
				continue
			}
			// A name without a file record may be a directory.
			next := []string{arc.To}
			if nodes[arc.To] == nil {
				listed, ok := members[arc.To]
				if ok {
					next = slices.Sorted(slices.Values(listed))
				}
			}
			for _, name := range next {
				if !validDependencyPath(name) && name != "." {
					stop(withheld)
					continue
				}
				step := Step{From: arc.From, Line: arc.Line, To: name}
				if found == nil && name != arc.To && r.denies(start, name) {
					found = chain(step)
				}
				if !seen[name] {
					seen[name], via[name] = true, step
					queue = append(queue, name)
				}
			}
		}
	}
	return found, stoppers
}

func ecosystemOf(target string) string {
	ecosystem, _, ok := strings.Cut(target, ":")
	if !ok {
		return ""
	}
	return ecosystem
}

// denies reports whether reaching target from start breaks the rule.
func (r rule) denies(start, target string) bool {
	// A cycle that leads a file back to itself is not a reach.
	if target == start {
		return false
	}
	ecosystem, name := "", target
	if e, rest, ok := strings.Cut(target, ":"); ok {
		ecosystem, name = e, rest
	}
	return matches(r.targets, ecosystem, name) && !slices.ContainsFunc(r.exceptions, func(e exception) bool {
		return matches(e.from, "", start) && matches(e.to, ecosystem, name)
	})
}
