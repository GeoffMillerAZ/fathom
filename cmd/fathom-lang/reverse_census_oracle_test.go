package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// The LX-43b C2 census (S0). Opt-in: FATHOM_LX43B_REPOS names a directory of
// bare repositories <repo>.git outside this repository that hold, for every
// pair of the registered LX-43a pool, the OLD and the NEW commit with their
// full trees. History is not read: a depth-1 fetch of each commit suffices,
// and the preflight refuses a repository that lacks either commit, the OLD
// tree or any blob of the NEW tree (a blob-filtered fetch). For every pair it
// materializes the NEW tree from git ls-tree and git cat-file, reads it once
// with the graph verbs' tree limits, and builds one graph per kinds selection.
//
// Seeds. The seeds of an oracle language are the pair's added, modified and
// type-changed files read on NEW whose dependency dialect is that language;
// removed files are not seeds. A changed row is routed to a language by its
// dependency dialect on NEW, or by extension when NEW has no read of it (a
// removed or skipped path). Every pair is classified per language: eligible
// (at least one seed), or excluded with a typed reason: no-changed-file,
// removed-only, seed-unread:<skip reason>, tree-read-error.
//
// Counts. Each seed gets an unbounded, untrusted reverse closure, and the
// seeds get one joint closure; tree_complete and each stopper's class are read
// from compose.Graph directly:
//
//   - A: the load arcs (the verbs' default deps kinds). Official.
//   - B: the load arcs plus config-ref, run separately.
//   - trust: A over a re-read with -trust-unmeasured go (counterfactual, no bar).
//   - non-code: A with every file that has no dependency reader classed cannot
//     (counterfactual, no bar, computed here only: the stopper table is not
//     changed).
//
// The official C2 numerator (ruling Q2) is the eligible pairs where every seed
// reads tree_complete; a pair that also changes a file of the language the
// read skipped fails closed. The joint closure is reported beside it. The C3
// denominator is the eligible pairs. C3 holds at C2-A >= 20% of them, C4 at
// C2-A >= 30 pairs.
//
// FATHOM_LX43B_OUT receives the per-pair records and the summary as JSON.
// FATHOM_LX43B_ONLY, a comma list of repositories, restricts the run, and the
// report then says PARTIAL and carries no verdict.

// lx43PoolSHA256 is the digest the LX-43a reading records for the pool.
const lx43PoolSHA256 = "76ac10a343dc459312617aa8e47a1fbea02072873f95c6b4095a894c410e22f6"

// The oracle languages, by dependency dialect.
var lx43bLanguages = []string{"go", "javascript", "python", "typescript"}

// Stopper groups. code: a file whose dialect has a dependency reader. non-code:
// a file read with no dependency reader (README, LICENSE, YAML, images). unread:
// a tree file the read skipped. directory: a directory node a dependency names.
const (
	lx43bCode      = "code"
	lx43bNonCode   = "non-code"
	lx43bUnread    = "unread"
	lx43bDirectory = "directory"
	lx43bOther     = "other"
)

// Pair statuses per language.
const (
	lx43bEligible     = "eligible"
	lx43bNoFile       = "no-changed-file"
	lx43bRemovedOnly  = "removed-only"
	lx43bSeedUnread   = "seed-unread"
	lx43bTreeReadFail = "tree-read-error"
)

// lx43bStop is one may stopper: its node, group, dialect and the codes that make
// it may (tree-refused when a tree refusal is all that makes it may, K401).
type lx43bStop struct {
	ID      string   `json:"id"`
	Group   string   `json:"group"`
	Dialect string   `json:"dialect,omitempty"`
	Codes   []string `json:"codes"`
}

// lx43bClosure is one reverse closure as the counter reads it.
type lx43bClosure struct {
	Tree     bool        `json:"tree_complete"`
	Complete bool        `json:"complete"`
	Reached  int         `json:"reached"`
	Stoppers int         `json:"stoppers"`
	May      []lx43bStop `json:"may"`
	ids      []string    // every stopper, may or cannot, sorted
	nodes    []string    // the reached set, sorted
}

// lx43bKinds is one kinds selection over one seed set.
type lx43bKinds struct {
	PerSeed []lx43bClosure
	Joint   lx43bClosure
}

// PerSeedComplete is the C2 gate: every seed's closure reads tree_complete.
func (k lx43bKinds) PerSeedComplete() bool {
	return !slices.ContainsFunc(k.PerSeed, func(c lx43bClosure) bool { return !c.Tree })
}

// lx43bCount is the counter's answer for one seed set in one tree.
type lx43bCount struct {
	A, B    lx43bKinds
	Counter lx43bKinds // A with non-code files classed cannot
}

// lx43bBOverA checks the one relation B has to A, closure by closure, and
// returns the first violation. B follows a superset of A's arcs, so its reached
// set holds A's. B's stops on a node hold A's: the unknowns are the same, the
// kinds a read's complete_kinds misses only grow with the followed kinds, so
// the unmeasured-reader stop and the tree refusal only grow (graph.go addDeps),
// and a followed config-ref arc can declare directory nodes A lacks. So an A may
// stopper outside B's reached set is a B may stopper. B can read complete above
// A only by reaching A's stoppers, and below A by those added stops; neither
// count bounds the other.
func lx43bBOverA(a, b lx43bClosure) string {
	for _, id := range a.nodes {
		if _, ok := slices.BinarySearch(b.nodes, id); !ok {
			return "A reaches " + id + " and B does not"
		}
	}
	bMay := map[string]bool{}
	for _, s := range b.May {
		bMay[s.ID] = true
	}
	for _, s := range a.May {
		if _, in := slices.BinarySearch(b.nodes, s.ID); !in && !bMay[s.ID] {
			return "A may stopper " + s.ID + " is outside B's set and not a B may stopper"
		}
	}
	return ""
}

var lx43bKindsA = compose.Kinds{Deps: true}

var lx43bKindsB = compose.Kinds{Deps: true, DepsKinds: []string{"build-input", "config-ref", "embed", "import"}}

// lx43bReadTree reads a tree with the graph verbs' limits, untrusted unless
// trust names a dialect, with no deadline (a wall clock would make the count
// depend on the machine). It returns the tree and the dialects that have a
// dependency reader.
func lx43bReadTree(t *testing.T, repo *os.Root, trust string) (compose.Tree, map[string]bool, error) {
	t.Helper()
	var opts []deps.Option
	if trust != "" {
		opts = append(opts, deps.TrustUnmeasured(trust))
	}
	reader, err := deps.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	readers := map[string]bool{}
	for _, d := range reader.Dialects() {
		readers[d.ID] = true
	}
	tree, err := readGraphTree(context.Background(), repo, compose.Kinds{Deps: true}, defaultTreeLimits(), 0, reader)
	return tree, readers, err
}

// lx43bSeeds is the seed set of one language: added, modified and
// type-changed paths whose dependency dialect is lang, as sorted file IDs.
func lx43bSeeds(rows []diffRow, dialects map[string]string, lang string) []string {
	var out []string
	for _, r := range rows {
		if r.status != "A" && r.status != "M" && r.status != "T" {
			continue
		}
		if dialects[r.from] == lang {
			out = append(out, "f:"+r.from)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func lx43bDialects(tree compose.Tree) map[string]string {
	m := make(map[string]string, len(tree.Deps))
	for _, fd := range tree.Deps {
		m[fd.Path] = fd.Dialect
	}
	return m
}

// lx43bCountTree runs the counter over one tree and one seed set. It fails the
// test when a relation it relies on breaks: the class it derives must equal
// stopperClass, tree_complete must equal "no may stopper", the joint stoppers
// must be the intersection of the per-seed stoppers, and B must stand to A as
// lx43bBOverA says.
func lx43bCountTree(t *testing.T, tree compose.Tree, readers map[string]bool, seeds []string) lx43bCount {
	t.Helper()
	dialects := lx43bDialects(tree)
	group := func(id string) (string, string) {
		switch {
		case strings.HasPrefix(id, "f:"):
			d, read := dialects[strings.TrimPrefix(id, "f:")]
			switch {
			case !read:
				return lx43bUnread, ""
			case readers[d]:
				return lx43bCode, d
			}
			return lx43bNonCode, d
		case strings.HasPrefix(id, "d:"):
			return lx43bDirectory, ""
		}
		return lx43bOther, ""
	}
	run := func(b *compose.Graph, ss []string) lx43bClosure {
		r, err := depgraph.Closure(b.Digraph(), ss, depgraph.WalkOptions{Reverse: true})
		if err != nil {
			t.Fatal(err)
		}
		c := lx43bClosure{Tree: b.TreeComplete(r.Stoppers), Complete: r.Complete, Reached: len(r.Nodes), Stoppers: len(r.Stoppers), May: []lx43bStop{}}
		for _, n := range r.Nodes {
			c.nodes = append(c.nodes, n.ID)
		}
		slices.Sort(c.nodes)
		for _, s := range r.Stoppers {
			c.ids = append(c.ids, s.ID)
			out := b.StoppersOut([]depgraph.Stopper{s})[0]
			if out.Class != "may" {
				continue
			}
			// An inward stop is a may code, except outside-tree, which is
			// classed cannot and held inward. A may stopper with none is a
			// dependency read the tree reading refused.
			var codes []string
			for _, st := range out.Stops {
				if st.Inward && st.Code != "outside-tree" {
					codes = append(codes, st.Code)
				}
			}
			if len(codes) == 0 {
				codes = []string{"tree-refused"}
			}
			slices.Sort(codes)
			codes = slices.Compact(codes)
			g, d := group(s.ID)
			c.May = append(c.May, lx43bStop{ID: s.ID, Group: g, Dialect: d, Codes: codes})
		}
		if c.Tree != (len(c.May) == 0) {
			t.Fatalf("tree_complete %v with %d may stoppers", c.Tree, len(c.May))
		}
		return c
	}
	count := func(k compose.Kinds) lx43bKinds {
		b := compose.BuildGraph(tree, k, lang.CapabilityMatrix{})
		out := lx43bKinds{Joint: run(b, seeds)}
		var meet []string
		for i, s := range seeds {
			c := run(b, []string{s})
			out.PerSeed = append(out.PerSeed, c)
			if i == 0 {
				meet = slices.Clone(c.ids)
			} else {
				meet = slices.DeleteFunc(meet, func(id string) bool { _, ok := slices.BinarySearch(c.ids, id); return !ok })
			}
		}
		if len(seeds) > 0 && !slices.Equal(meet, out.Joint.ids) {
			t.Fatalf("joint stoppers %d are not the intersection of the per-seed stoppers %d", len(out.Joint.ids), len(meet))
		}
		if out.PerSeedComplete() && !out.Joint.Tree {
			t.Fatal("every seed complete but the joint closure is not")
		}
		return out
	}
	c := lx43bCount{A: count(lx43bKindsA), B: count(lx43bKindsB)}
	if v := lx43bBOverA(c.A.Joint, c.B.Joint); v != "" {
		t.Fatalf("joint closure: %s", v)
	}
	for i := range c.A.PerSeed {
		if v := lx43bBOverA(c.A.PerSeed[i], c.B.PerSeed[i]); v != "" {
			t.Fatalf("seed %s: %s", seeds[i], v)
		}
	}
	c.Counter.Joint = lx43bCounter(c.A.Joint)
	for _, x := range c.A.PerSeed {
		c.Counter.PerSeed = append(c.Counter.PerSeed, lx43bCounter(x))
	}
	return c
}

// lx43bCounter is the non-code counterfactual of one closure: it drops the
// non-code may stoppers and nothing else. Unread, directory, code and other
// stoppers keep the closure incomplete.
func lx43bCounter(x lx43bClosure) lx43bClosure {
	y := x
	y.May = slices.DeleteFunc(slices.Clone(x.May), func(s lx43bStop) bool { return s.Group == lx43bNonCode })
	y.Tree = len(y.May) == 0
	return y
}

// lx43bPair is one pair and one language of the census.
type lx43bPair struct {
	Repo        string      `json:"repo"`
	Child       string      `json:"child"`
	Language    string      `json:"language"`
	Status      string      `json:"status"` // eligible, or the exclusion reason
	Seeds       int         `json:"seeds"`
	UnreadSeeds []string    `json:"unread_seeds"` // changed files of the language the read skipped, with the reason
	Removed     int         `json:"removed_rows"`
	Skips       []string    `json:"skip_reasons"` // distinct reasons of the NEW tree read's skips
	A           bool        `json:"a_per_seed"`
	AJoint      bool        `json:"a_joint"`
	B           bool        `json:"b_per_seed"`
	BJoint      bool        `json:"b_joint"`
	Trust       bool        `json:"trust_go_per_seed"`
	TrustJ      bool        `json:"trust_go_joint"`
	Counter     bool        `json:"non_code_per_seed"`
	CounterJ    bool        `json:"non_code_joint"`
	Blocking    []string    `json:"blocking"` // per-seed A gate: group/[dialect:]code
	JointA      []lx43bStop `json:"joint_a_may"`
	JointB      []lx43bStop `json:"joint_b_may"`
}

func lx43bBlocking(k lx43bKinds) []string {
	out := []string{}
	for _, c := range k.PerSeed {
		for _, s := range c.May {
			for _, code := range s.Codes {
				out = append(out, lx43bEntry(s, code))
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func lx43bEntry(s lx43bStop, code string) string {
	if s.Group == lx43bCode {
		return s.Group + "/" + s.Dialect + ":" + code
	}
	return s.Group + "/" + code
}

func TestLX43bReverseCensus(t *testing.T) {
	repos := os.Getenv("FATHOM_LX43B_REPOS")
	if repos == "" {
		t.Skip("FATHOM_LX43B_REPOS not set")
	}
	poolPath := filepath.Join("..", "..", "calibration", "oracles", "lang-library", "lx43-review", "pool.tsv")
	raw, err := os.ReadFile(poolPath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if got := hex.EncodeToString(sum[:]); got != lx43PoolSHA256 {
		t.Fatalf("pool sha256 %s, want the LX-43a reading's %s", got, lx43PoolSHA256)
	}
	pairs := readDeltaPairs(t, poolPath)
	var only []string
	if v := os.Getenv("FATHOM_LX43B_ONLY"); v != "" {
		only = strings.Split(v, ",")
	}
	for _, p := range pairs {
		if only != nil && !slices.Contains(only, p.repo) {
			continue
		}
		if _, err := os.Stat(filepath.Join(repos, p.repo+".git")); err != nil {
			t.Fatalf("no repository %s.git under FATHOM_LX43B_REPOS: the census needs every pool repository", p.repo)
		}
		lx43bPreflight(t, filepath.Join(repos, p.repo+".git"), p)
	}
	var records []lx43bPair
	read := 0
	for _, p := range pairs {
		if only != nil && !slices.Contains(only, p.repo) {
			continue
		}
		read++
		records = append(records, lx43bCensusPair(t, filepath.Join(repos, p.repo+".git"), p)...)
	}
	report, summary := lx43bReport(records, read, len(pairs), only)
	t.Log("\n" + report)
	if out := os.Getenv("FATHOM_LX43B_OUT"); out != "" {
		data, err := json.MarshalIndent(map[string]any{"pool_sha256": lx43PoolSHA256, "pairs_read": read, "summary": summary, "pairs": records}, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// lx43bPreflight refuses a repository that cannot materialize the pair before
// any count runs: both commits present, the OLD tree listable (the diff reads
// it), and every blob of the NEW tree local (a blob-filtered fetch has the
// commits but not the blobs). History is not needed.
func lx43bPreflight(t *testing.T, repo string, p deltaPair) {
	t.Helper()
	for _, sha := range []string{p.parent, p.child} {
		if err := exec.Command("git", "-C", repo, "cat-file", "-e", sha+"^{commit}").Run(); err != nil {
			t.Fatalf("%s: commit %s absent from the repository", p.repo, sha)
		}
	}
	if err := exec.Command("git", "-C", repo, "ls-tree", "-r", "--name-only", p.parent).Run(); err != nil {
		t.Fatalf("%s: the OLD tree of %s is not readable: %v", p.repo, p.parent[:12], err)
	}
	var want bytes.Buffer
	for _, r := range lsTree(t, repo, p.child) {
		if r.kind == "blob" {
			want.WriteString(r.object + "\n")
		}
	}
	if missing := strings.Count(string(gitBytes(t, repo, want.Bytes(), "cat-file", "--batch-check")), " missing\n"); missing > 0 {
		t.Fatalf("%s %s: %d blobs of the NEW tree are not in the repository (filtered fetch); the census needs the full NEW tree", p.repo, p.child[:12], missing)
	}
}

// lx43bRoute routes a changed row to an oracle language: its dependency
// dialect on NEW when NEW read it, else its extension.
func lx43bRoute(r diffRow, dialects map[string]string) string {
	if r.status != "D" {
		if d, ok := dialects[r.from]; ok {
			if slices.Contains(lx43bLanguages, d) {
				return d
			}
			return ""
		}
	}
	return lx43bExtLanguage(r.from)
}

// lx43bCensusPair classifies and counts one pair in every oracle language.
func lx43bCensusPair(t *testing.T, repo string, p deltaPair) []lx43bPair {
	t.Helper()
	rows := lx43bRows(gitDiff(t, repo, p, "--no-renames"))
	root := filepath.Join(t.TempDir(), "new")
	materialize(t, repo, p.child, root)
	defer os.RemoveAll(root)
	read := func(trust string) (compose.Tree, map[string]bool, error) {
		r, err := os.OpenRoot(root)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		return lx43bReadTree(t, r, trust)
	}
	tree, readers, treeErr := read("")
	dialects := lx43bDialects(tree)
	skipReason := map[string]string{}
	var skips []string
	for _, s := range tree.Skipped {
		if s.Reason == "vcs-metadata" {
			continue
		}
		skipReason[s.Path] = s.Reason
		skips = append(skips, s.Reason)
	}
	slices.Sort(skips)
	skips = slices.Compact(skips)
	if skips == nil {
		skips = []string{}
	}
	var trusted compose.Tree
	hasGo := treeErr == nil && slices.ContainsFunc(tree.Deps, func(fd deps.FileDeps) bool { return fd.Dialect == "go" })
	if hasGo {
		var err error
		if trusted, _, err = read("go"); err != nil {
			t.Fatalf("%s %s: the trusted re-read failed where the plain read did not: %v", p.repo, p.child[:12], err)
		}
	}
	var out []lx43bPair
	for _, l := range lx43bLanguages {
		rec := lx43bPair{Repo: p.repo, Child: p.child[:12], Language: l, UnreadSeeds: []string{}, Skips: skips, Blocking: []string{}, JointA: []lx43bStop{}, JointB: []lx43bStop{}}
		touched := false
		for _, r := range rows {
			if lx43bRoute(r, dialects) != l {
				continue
			}
			touched = true
			switch _, isRead := dialects[r.from]; {
			case r.status == "D":
				rec.Removed++
			case !isRead && treeErr == nil:
				rec.UnreadSeeds = append(rec.UnreadSeeds, r.from+" "+cmp.Or(skipReason[r.from], "not-in-inventory"))
			}
		}
		seeds := lx43bSeeds(rows, dialects, l)
		rec.Seeds = len(seeds)
		switch {
		case !touched:
			rec.Status = lx43bNoFile
		case treeErr != nil:
			rec.Status = lx43bTreeReadFail
		case len(seeds) == 0 && len(rec.UnreadSeeds) > 0:
			_, reason, _ := strings.Cut(rec.UnreadSeeds[0], " ")
			rec.Status = lx43bSeedUnread + ":" + reason
		case len(seeds) == 0:
			rec.Status = lx43bRemovedOnly
		default:
			rec.Status = lx43bEligible
		}
		if rec.Status != lx43bEligible {
			out = append(out, rec)
			continue
		}
		c := lx43bCountTree(t, tree, readers, seeds)
		var tc *lx43bCount
		if hasGo {
			x := lx43bCountTree(t, trusted, readers, seeds)
			tc = &x
		}
		rec = lx43bVerdict(rec, c, tc)
		out = append(out, rec)
	}
	return out
}

// lx43bVerdict turns one eligible pair's counts into its verdict fields. A
// changed file of the language the read skipped is a seed whose closure was
// never taken: the per-seed gates fail closed on it. The official numerator is
// the per-seed A gate, never the joint one. trusted is the count over the
// -trust-unmeasured go re-read, nil when the tree has no Go file.
func lx43bVerdict(rec lx43bPair, c lx43bCount, trusted *lx43bCount) lx43bPair {
	closed := len(rec.UnreadSeeds) == 0
	rec.A, rec.AJoint = closed && c.A.PerSeedComplete(), c.A.Joint.Tree
	rec.B, rec.BJoint = closed && c.B.PerSeedComplete(), c.B.Joint.Tree
	rec.Counter, rec.CounterJ = closed && c.Counter.PerSeedComplete(), c.Counter.Joint.Tree
	rec.Trust, rec.TrustJ = rec.A, rec.AJoint
	if trusted != nil {
		rec.Trust, rec.TrustJ = closed && trusted.A.PerSeedComplete(), trusted.A.Joint.Tree
	}
	rec.Blocking = lx43bBlocking(c.A)
	if !closed {
		rec.Blocking = append(rec.Blocking, "unread-seed/"+strings.SplitN(rec.UnreadSeeds[0], " ", 2)[1])
		slices.Sort(rec.Blocking)
	}
	rec.JointA, rec.JointB = c.A.Joint.May, c.B.Joint.May
	return rec
}

// lx43bRows sorts the diff rows by path (--no-renames gives one row per path).
func lx43bRows(rows []diffRow) []diffRow {
	slices.SortFunc(rows, func(a, b diffRow) int { return cmp.Or(cmp.Compare(a.from, b.from), cmp.Compare(a.status, b.status)) })
	return rows
}

// lx43bExtLanguage routes a path NEW did not read by extension.
func lx43bExtLanguage(p string) string {
	switch path.Ext(p) {
	case ".go":
		return "go"
	case ".py", ".pyi":
		return "python"
	case ".js", ".mjs", ".cjs", ".jsx":
		return "javascript"
	case ".ts", ".tsx", ".mts", ".cts":
		return "typescript"
	}
	return ""
}

type lx43bLangSummary struct {
	Language     string         `json:"language"`
	Touching     int            `json:"pairs_touching"`
	Eligible     int            `json:"eligible_pairs"`
	Excluded     map[string]int `json:"excluded"`
	Seeds        int            `json:"seeds"`
	UnreadPairs  int            `json:"eligible_pairs_with_unread_seeds"`
	SkipAny      int            `json:"eligible_pairs_with_skips"`
	SkipPairs    map[string]int `json:"eligible_pairs_by_skip_reason"`
	Counts       map[string]int `json:"counts"`
	C3, C4       bool           `json:"-"`
	Verdict      string         `json:"verdict"`
	Blocking     map[int]int    `json:"blocking_sizes"`
	Residual     map[int]int    `json:"blocking_sizes_non_code_cannot"`
	Sole         map[string]int `json:"sole_blocker"`
	SoleResidual map[string]int `json:"sole_blocker_non_code_cannot"`
}

type lx43bRank struct {
	key             string
	pairs, stoppers int
}

func lx43bReport(records []lx43bPair, read, total int, only []string) (string, []lx43bLangSummary) {
	var w strings.Builder
	pf := func(format string, a ...any) { fmt.Fprintf(&w, format+"\n", a...) }
	partial := only != nil
	pf("LX-43b C2 census: manifest calibration/oracles/lang-library/lx43-review/pool.tsv sha256 %s, %d of %d pairs read", lx43PoolSHA256, read, total)
	if partial {
		pf("PARTIAL: repositories restricted to %s; no verdict", strings.Join(only, ","))
	}
	pf("A deps kinds %s (official); B deps kinds %s; unbounded reverse, untrusted", strings.Join(lx43bKindsA.FollowedDepsKinds(), ","), strings.Join(lx43bKindsB.FollowedDepsKinds(), ","))
	pf("official C2-A = eligible pairs whose every seed reads tree_complete under A; C3: C2-A >= 20%% of eligible pairs; C4: C2-A >= 30 pairs")
	pf("")
	pf("Pairs per language (every read pair classified once per language):")
	pf("%-11s %8s %8s %6s %13s %8s  %s", "language", "touching", "eligible", "seeds", "unread-seeds", "w/skips", "excluded")
	var sums []lx43bLangSummary
	for _, l := range lx43bLanguages {
		s := lx43bLangSummary{Language: l, Excluded: map[string]int{}, SkipPairs: map[string]int{}, Counts: map[string]int{},
			Blocking: map[int]int{}, Residual: map[int]int{}, Sole: map[string]int{}, SoleResidual: map[string]int{}}
		for _, r := range records {
			if r.Language != l {
				continue
			}
			if r.Status != lx43bNoFile {
				s.Touching++
			}
			if r.Status != lx43bEligible {
				s.Excluded[r.Status]++
				continue
			}
			s.Eligible++
			s.Seeds += r.Seeds
			if len(r.UnreadSeeds) > 0 {
				s.UnreadPairs++
			}
			s.SkipAny += min(len(r.Skips), 1)
			for _, k := range r.Skips {
				s.SkipPairs[k]++
			}
			for k, ok := range map[string]bool{"c2_a": r.A, "a_joint": r.AJoint, "c2_b": r.B, "b_joint": r.BJoint,
				"b_above_a": r.B && !r.A, "b_below_a": r.A && !r.B, "trust_go": r.Trust, "trust_go_joint": r.TrustJ,
				"non_code": r.Counter, "non_code_joint": r.CounterJ} {
				if ok {
					s.Counts[k]++
				} else if _, seen := s.Counts[k]; !seen {
					s.Counts[k] = 0
				}
			}
			s.Blocking[len(r.Blocking)]++
			residual := slices.DeleteFunc(slices.Clone(r.Blocking), func(e string) bool { return strings.HasPrefix(e, lx43bNonCode+"/") })
			s.Residual[len(residual)]++
			if len(r.Blocking) == 1 {
				s.Sole[r.Blocking[0]]++
			}
			if len(residual) == 1 {
				s.SoleResidual[residual[0]]++
			}
		}
		s.C3 = s.Eligible > 0 && 5*s.Counts["c2_a"] >= s.Eligible
		s.C4 = s.Counts["c2_a"] >= 30
		switch {
		case partial:
			s.Verdict = "partial"
		case !s.C3:
			s.Verdict = "CEILING"
		case !s.C4:
			s.Verdict = "C3 clears, C4 short: a B4-B6 draw decides"
		default:
			s.Verdict = "GO"
		}
		pf("%-11s %8d %8d %6d %13d %8d  %s", l, s.Touching, s.Eligible, s.Seeds, s.UnreadPairs, s.SkipAny, lx43bKeyed(s.Excluded))
		sums = append(sums, s)
	}
	pf("")
	pf("Counts over eligible pairs (n and share of eligible); counterfactuals carry no bar:")
	pf("%-11s %8s %12s %12s %12s %12s %4s %4s %12s %12s  %-4s %-4s %s", "language", "eligible", "C2-A", "A-joint", "C2-B", "B-joint", "B>A", "B<A", "cf-trust-go", "cf-non-code", "C3", "C4", "call")
	for _, s := range sums {
		pct := func(n int) string {
			if s.Eligible == 0 {
				return "-"
			}
			return fmt.Sprintf("%d %.1f%%", n, 100*float64(n)/float64(s.Eligible))
		}
		yn := func(b bool) string {
			if b {
				return "yes"
			}
			return "no"
		}
		c := s.Counts
		pf("%-11s %8d %12s %12s %12s %12s %4d %4d %12s %12s  %-4s %-4s %s", s.Language, s.Eligible, pct(c["c2_a"]), pct(c["a_joint"]), pct(c["c2_b"]), pct(c["b_joint"]),
			c["b_above_a"], c["b_below_a"], pct(c["trust_go"]), pct(c["non_code"]), yn(s.C3), yn(s.C4), s.Verdict)
	}
	pf("")
	pf("Skip reasons of the NEW tree reads, eligible pairs per reason:")
	for _, s := range sums {
		pf("  %-11s %s", s.Language, cmp.Or(lx43bKeyed(s.SkipPairs), "none"))
	}
	for _, arm := range []string{"A", "B"} {
		pf("")
		pf("Outside may stoppers of the joint %s closure over eligible pairs, ranked by pairs they stop (then stopper count), per language and group.", arm)
		for _, l := range lx43bLanguages {
			lx43bRankStoppers(pf, records, l, arm)
		}
	}
	pf("")
	pf("Reader leverage (official per-seed A gate): distinct blocking entries per eligible pair, and pairs held by one entry alone,")
	pf("before and after the non-code counterfactual.")
	for _, s := range sums {
		if s.Eligible == 0 {
			continue
		}
		pf("%s: blocking sizes %s; after non-code cannot %s", s.Language, lx43bSizes(s.Blocking), lx43bSizes(s.Residual))
		pf("  sole blocker: %s", lx43bTop(s.Sole))
		pf("  sole blocker after non-code cannot: %s", lx43bTop(s.SoleResidual))
	}
	pf("")
	pf("Per pair and language (eligible: A per-seed, A joint, B per-seed, B joint, trust-go, non-code; 1 = tree_complete):")
	for _, r := range records {
		if r.Status == lx43bNoFile {
			continue
		}
		if r.Status != lx43bEligible {
			pf("  %-16s %s %-10s %s (removed rows %d, unread %d)", r.Repo, r.Child, r.Language, r.Status, r.Removed, len(r.UnreadSeeds))
			continue
		}
		b := func(v bool) string {
			if v {
				return "1"
			}
			return "0"
		}
		pf("  %-16s %s %-10s seeds %4d  %s%s%s%s%s%s  blocking %d  unread %d", r.Repo, r.Child, r.Language, r.Seeds,
			b(r.A), b(r.AJoint), b(r.B), b(r.BJoint), b(r.Trust), b(r.Counter), len(r.Blocking), len(r.UnreadSeeds))
	}
	return w.String(), sums
}

func lx43bRankStoppers(pf func(string, ...any), records []lx43bPair, l, arm string) {
	ranks := map[string]*lx43bRank{}
	exts := map[string]*lx43bRank{}
	pairs := 0
	for _, r := range records {
		if r.Language != l || r.Status != lx43bEligible {
			continue
		}
		pairs++
		joint := r.JointA
		if arm == "B" {
			joint = r.JointB
		}
		seen := map[string]bool{}
		seenExt := map[string]bool{}
		for _, s := range joint {
			for _, code := range s.Codes {
				k := lx43bEntry(s, code)
				if ranks[k] == nil {
					ranks[k] = &lx43bRank{key: k}
				}
				ranks[k].stoppers++
				if !seen[k] {
					seen[k] = true
					ranks[k].pairs++
				}
			}
			if s.Group == lx43bNonCode {
				e := lx43bExtClass(strings.TrimPrefix(s.ID, "f:"))
				if exts[e] == nil {
					exts[e] = &lx43bRank{key: e}
				}
				exts[e].stoppers++
				if !seenExt[e] {
					seenExt[e] = true
					exts[e].pairs++
				}
			}
		}
	}
	if pairs == 0 {
		return
	}
	pf("")
	pf("%s, joint %s (%d eligible pairs)", l, arm, pairs)
	for _, g := range []string{lx43bCode, lx43bNonCode, lx43bUnread, lx43bDirectory, lx43bOther} {
		var list []*lx43bRank
		for k, r := range ranks {
			if strings.HasPrefix(k, g+"/") {
				list = append(list, r)
			}
		}
		if len(list) == 0 {
			continue
		}
		lx43bSortRanks(list)
		pf("  %s:", g)
		for i, r := range list {
			if i == 12 {
				pf("    ... %d more", len(list)-12)
				break
			}
			pf("    %-60s pairs %4d  stoppers %7d", strings.TrimPrefix(r.key, g+"/"), r.pairs, r.stoppers)
		}
	}
	var list []*lx43bRank
	for _, r := range exts {
		list = append(list, r)
	}
	if len(list) == 0 {
		return
	}
	lx43bSortRanks(list)
	pf("  non-code files by extension:")
	for i, r := range list {
		if i == 10 {
			pf("    ... %d more", len(list)-10)
			break
		}
		pf("    %-60s pairs %4d  stoppers %7d", r.key, r.pairs, r.stoppers)
	}
}

func lx43bSortRanks(list []*lx43bRank) {
	slices.SortFunc(list, func(a, b *lx43bRank) int {
		return cmp.Or(cmp.Compare(b.pairs, a.pairs), cmp.Compare(b.stoppers, a.stoppers), cmp.Compare(a.key, b.key))
	})
}

// lx43bKeyed prints a count map as "key n, key n" in key order.
func lx43bKeyed(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s %d", k, m[k]))
	}
	return strings.Join(parts, ", ")
}

func lx43bSizes(m map[int]int) string {
	var keys []int
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%d:%d", k, m[k]))
	}
	return strings.Join(parts, " ")
}

func lx43bTop(m map[string]int) string {
	if len(m) == 0 {
		return "none"
	}
	var list []*lx43bRank
	for k, n := range m {
		list = append(list, &lx43bRank{key: k, pairs: n})
	}
	lx43bSortRanks(list)
	var parts []string
	for _, r := range list {
		parts = append(parts, fmt.Sprintf("%s %d", r.key, r.pairs))
	}
	return strings.Join(parts, ", ")
}

// lx43bExtClass names a non-code file by extension, or by base name when it has
// none (README, LICENSE, Makefile).
func lx43bExtClass(p string) string {
	if e := path.Ext(p); e != "" && e != path.Base(p) {
		return strings.ToLower(e)
	}
	return path.Base(p)
}
