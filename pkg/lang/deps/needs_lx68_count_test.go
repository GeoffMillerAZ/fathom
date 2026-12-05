package deps_test

// LX-68 phase 1 (issue 433): the count C1 to C6 before any product code. A
// test-only harness, opt-in: FATHOM_LX68_COUNT names a JSON spec of scratch
// trees (copies of the tracked tree, and the same with a whole mirror from
// the repository's public history) with the reasons kit-closure.sh --reasons
// printed for each. It reads each tree with Needs, as the needs view does,
// and writes the counts to the spec's output path. The reading is
// docs/bench/readings/library-excellence/lx-68-needs-check.md.

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type lx68Subject struct {
	Name     string `json:"name"`
	Tree     string `json:"tree"`
	Provider string `json:"provider"`
	Cmd      string `json:"cmd"`
	Reasons  string `json:"reasons"`
	Keep     string `json:"keep,omitempty"` // main's keep list, for a whole mirror
	Whole    bool   `json:"whole"`
}

type lx68Spec struct {
	Out      string        `json:"out"`
	Subjects []lx68Subject `json:"subjects"`
}

func lx68Lines(t *testing.T, name string) []string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for l := range strings.SplitSeq(string(b), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func TestLX68Count(t *testing.T) {
	specPath := os.Getenv("FATHOM_LX68_COUNT")
	if specPath == "" {
		t.Skip("FATHOM_LX68_COUNT names the phase 1 spec (issue 433); opt-in")
	}
	var spec lx68Spec
	b, err := os.ReadFile(specPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &spec); err != nil {
		t.Fatal(err)
	}
	var w strings.Builder
	for _, s := range spec.Subjects {
		lx68CountOne(t, &w, s)
	}
	if err := os.WriteFile(spec.Out, []byte(w.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func lx68CountOne(t *testing.T, w *strings.Builder, s lx68Subject) {
	root, err := os.OpenRoot(s.Tree)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	fsys := root.FS()
	ctx := context.Background()
	full, err := deps.Needs(ctx, fsys, deps.NeedsOptions{Provider: s.Provider})
	if err != nil {
		t.Fatal(err)
	}
	cmdRep, err := deps.Needs(ctx, fsys, deps.NeedsOptions{Provider: s.Provider, Consumer: []string{s.Cmd}, NoTests: true})
	if err != nil {
		t.Fatal(err)
	}
	// Reasons by path.
	reasons := map[string]map[string]bool{}
	for _, l := range lx68Lines(t, s.Reasons) {
		f := strings.Split(l, "\t")
		if len(f) < 2 {
			t.Fatalf("reasons line %q", l)
		}
		if reasons[f[1]] == nil {
			reasons[f[1]] = map[string]bool{}
		}
		reasons[f[1]][f[0]] = true
	}
	// The mirror as it is: every regular file and symlink, no link followed.
	type entry struct {
		path string
		link bool
	}
	var mirror []entry
	_ = fs.WalkDir(fsys, s.Provider, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			mirror = append(mirror, entry{p, true})
		case d.Type().IsRegular():
			mirror = append(mirror, entry{p, false})
		}
		return nil
	})
	keptFull := map[string]bool{}
	for _, k := range full.Kept {
		keptFull[k.Path] = true
	}
	keptCmd := map[string]bool{}
	for _, k := range cmdRep.Kept {
		keptCmd[k.Path] = true
	}
	cmdDir := map[string]bool{}
	for _, d := range cmdRep.ConsumerDirs {
		cmdDir[d] = true
	}
	onlyAB := func(rs map[string]bool) bool {
		for r := range rs {
			if r != "a" && r != "b" {
				return false
			}
		}
		return len(rs) > 0
	}
	fmt.Fprintf(w, "## %s\n\n", s.Name)
	fmt.Fprintf(w, "tree: provider %s, mirror entries %d (files %d, symlinks %d), reason paths %d\n\n",
		s.Provider, len(mirror), countIf(mirror, func(e entry) bool { return !e.link }), countIf(mirror, func(e entry) bool { return e.link }), len(reasons))
	// C1.
	fmt.Fprintf(w, "C1 complete=%v kept=%d needed=%d stoppers=%d\n", full.Complete, len(full.Kept), len(full.Needed), len(full.Stoppers))
	for _, c := range lx68Causes(full.Stoppers) {
		fmt.Fprintf(w, "  stopper %s\n", c)
	}
	// C2.
	var aOnly, aMiss []string
	for p, rs := range reasons {
		if len(rs) == 1 && rs["a"] {
			aOnly = append(aOnly, p)
			if !keptFull[p] {
				aMiss = append(aMiss, p)
			}
		}
	}
	slices.Sort(aMiss)
	fmt.Fprintf(w, "C2 a-only=%d kept=%d unproven=%d\n", len(aOnly), len(aOnly)-len(aMiss), len(aMiss))
	for _, p := range aMiss {
		fmt.Fprintf(w, "  unproven %s\n", p)
	}
	// C3.
	var abB, abKept, abRoot, abMiss []string
	for p, rs := range reasons {
		if !onlyAB(rs) || !rs["b"] {
			continue
		}
		abB = append(abB, p)
		switch {
		case keptFull[p] || keptCmd[p]:
			abKept = append(abKept, p)
		case cmdDir[path.Dir(p)]:
			abRoot = append(abRoot, p)
		default:
			abMiss = append(abMiss, p)
		}
	}
	slices.Sort(abMiss)
	slices.Sort(abRoot)
	var cmdOther []deps.NeedsStopper
	for _, st := range cmdRep.Stoppers {
		if st.Cause != deps.NeedsOutsideCompleteSet {
			cmdOther = append(cmdOther, st)
		}
	}
	fmt.Fprintf(w, "C3 a-or-b-with-b=%d kept=%d in-entry-dir(root)=%d unproven=%d; proxy stoppers other than outside-complete-set=%d\n",
		len(abB), len(abKept), len(abRoot), len(abMiss), len(cmdOther))
	for _, p := range abRoot {
		fmt.Fprintf(w, "  root %s\n", p)
	}
	for _, p := range abMiss {
		fmt.Fprintf(w, "  unproven %s\n", p)
	}
	for _, c := range lx68Causes(cmdOther) {
		fmt.Fprintf(w, "  proxy stopper %s\n", c)
	}
	for _, c := range lx68Causes(cmdRep.Stoppers) {
		if strings.HasPrefix(c, deps.NeedsOutsideCompleteSet) {
			fmt.Fprintf(w, "  proxy set aside %s\n", c)
		}
	}
	// C4.
	var clAB, clCDE, clLink, clNone []string
	for _, e := range mirror {
		rs := reasons[e.path]
		switch {
		case e.link:
			clLink = append(clLink, e.path)
		case onlyAB(rs):
			clAB = append(clAB, e.path)
		case len(rs) > 0:
			clCDE = append(clCDE, e.path)
		default:
			clNone = append(clNone, e.path)
		}
	}
	fmt.Fprintf(w, "C4 only-a-or-b=%d carries-c-d-e-include=%d symlink=%d none=%d\n", len(clAB), len(clCDE), len(clLink), len(clNone))
	for _, p := range clLink {
		fmt.Fprintf(w, "  symlink %s\n", p)
	}
	if !s.Whole {
		for _, p := range clNone {
			fmt.Fprintf(w, "  none %s\n", p)
		}
	}
	// C5.
	var c5 []string
	for p := range keptFull {
		if !reasons[p]["a"] && !reasons[p]["b"] {
			c5 = append(c5, p)
		}
	}
	for p := range keptCmd {
		if !keptFull[p] && !reasons[p]["a"] && !reasons[p]["b"] {
			c5 = append(c5, p)
		}
	}
	slices.Sort(c5)
	fmt.Fprintf(w, "C5 view-kept without a or b=%d\n", len(c5))
	for _, p := range c5 {
		fmt.Fprintf(w, "  %s reasons=%s\n", p, strings.Join(slices.Sorted(mapKeys(reasons[p])), ","))
	}
	if s.Whole {
		// C6: W minus closure(W), and how many of those the view keeps.
		var out, outKept []string
		for _, e := range mirror {
			if len(reasons[e.path]) == 0 {
				out = append(out, e.path)
				if keptFull[e.path] || keptCmd[e.path] {
					outKept = append(outKept, e.path)
				}
			}
		}
		slices.Sort(outKept)
		fmt.Fprintf(w, "C6 W=%d closure(W)=%d W-closure(W)=%d of-those-view-kept=%d\n", len(mirror), len(reasons), len(out), len(outKept))
		for _, p := range outKept {
			fmt.Fprintf(w, "  view-kept outside closure %s\n", p)
		}
		if s.Keep != "" {
			keep := map[string]bool{}
			for _, l := range lx68Lines(t, s.Keep) {
				keep[l] = true
			}
			var onlyW, onlyKeep []string
			for p := range reasons {
				if !keep[p] {
					onlyW = append(onlyW, p)
				}
			}
			for p := range keep {
				if reasons[p] == nil {
					onlyKeep = append(onlyKeep, p)
				}
			}
			fmt.Fprintf(w, "C6 closure(W) vs main keep: only in closure(W)=%d only in keep=%d\n", len(onlyW), len(onlyKeep))
		}
		fmt.Fprintf(w, "C6 proxy (entry) reading: complete-but-for-outside-set=%v other stoppers=%d\n", len(cmdOther) == 0, len(cmdOther))
	}
	fmt.Fprintln(w)
}

func countIf[T any](s []T, f func(T) bool) int {
	n := 0
	for _, v := range s {
		if f(v) {
			n++
		}
	}
	return n
}

func mapKeys(m map[string]bool) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// lx68Causes groups stoppers by cause and detail, with a count.
func lx68Causes(ss []deps.NeedsStopper) []string {
	n := map[string]int{}
	for _, s := range ss {
		n[s.Cause+" "+s.Detail]++
	}
	var out []string
	for k, v := range n {
		out = append(out, fmt.Sprintf("%s x%d", k, v))
	}
	slices.Sort(out)
	return out
}
