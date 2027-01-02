package compose

import (
	"fmt"
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// loadReach reads files into a graph with Go packages expanded.
func loadReach(t *testing.T, files map[string]string, kinds Kinds, packages ...string) *Graph {
	t.Helper()
	repo, err := os.OpenRoot(writeTree(t, files))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	_, b, err := Load(t.Context(), repo, LoadOptions{
		ReadOptions:      ReadOptions{Kinds: kinds, Limits: defaultLimits(), Reader: reader},
		ExpandGoPackages: true, GoPackages: packages,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

var importOnly = Kinds{Deps: true, DepsKinds: []string{"import"}}

// checkWalk re-walks a witness: each arc is an arc of the graph and starts where the last one ended.
func checkWalk(t *testing.T, g depgraph.Digraph, from, to string, witness []ArcOut) {
	t.Helper()
	at := from
	for _, a := range witness {
		if a.From != at || !slices.Contains(g.Arcs, depgraph.Arc{From: a.From, To: a.To, Kind: a.Kind, Line: a.Line}) {
			t.Fatalf("witness %s to %s: %+v does not continue from %s", from, to, a, at)
		}
		at = a.To
	}
	if at != to {
		t.Fatalf("witness %s to %s ends at %s", from, to, at)
	}
}

func distances(n int, arcs map[[2]int]bool, from int) []int {
	dist := make([]int, n)
	for i := range dist {
		dist[i] = -1
	}
	dist[from] = 0
	for queue := []int{from}; len(queue) > 0; queue = queue[1:] {
		for to := range n {
			if arcs[[2]int{queue[0], to}] && dist[to] < 0 {
				dist[to] = dist[queue[0]] + 1
				queue = append(queue, to)
			}
		}
	}
	return dist
}

// A hidden arc is written as a computed import, so the reader states no arc and does not vouch for the file.
func TestReachWitnessSeededHiddenArcs(t *testing.T) {
	answers, hiddenPairs := map[string]int{}, 0
	for seed := range int64(40) {
		r := rand.New(rand.NewSource(seed))
		n := 5 + r.Intn(4)
		read, all, hides := map[[2]int]bool{}, map[[2]int]bool{}, map[int]bool{}
		files := map[string]string{}
		name := func(i int) string { return fmt.Sprintf("m%d.ts", i) }
		for i := range n {
			body := "export const x = 1;\n"
			for j := range n {
				if i == j || r.Intn(n) > 0 {
					continue
				}
				all[[2]int{i, j}] = true
				if seed%4 != 0 && r.Intn(5) == 0 {
					hides[i] = true
					body += fmt.Sprintf("import('./m' + String(%d));\n", j)
					continue
				}
				read[[2]int{i, j}] = true
				body += fmt.Sprintf("import './m%d';\n", j)
			}
			files[name(i)] = body
		}
		b := loadReach(t, files, importOnly)
		for i := range n {
			seen, truth := distances(n, read, i), distances(n, all, i)
			for j := range n {
				from, to := "f:"+name(i), "f:"+name(j)
				got, err := FindReachWitness(b, from, to)
				if err != nil {
					t.Fatal(err)
				}
				answers[got.Answer]++
				if truth[j] >= 0 && seen[j] < 0 {
					hiddenPairs++
				}
				// The oracle: the files with no read path to the target that hide an arc.
				var want []string
				for k := range n {
					if hides[k] && distances(n, read, k)[j] < 0 {
						want = append(want, "f:"+name(k))
					}
				}
				var stoppers []string
				for _, s := range got.Stoppers {
					stoppers = append(stoppers, s.ID)
				}
				switch got.Answer {
				case ReachYes:
					checkWalk(t, b.Digraph(), from, to, got.Witness)
					if len(got.Witness) != seen[j] || len(stoppers) != 0 {
						t.Fatalf("seed %d %s to %s: %d arcs, oracle %d, stoppers %v", seed, from, to, len(got.Witness), seen[j], stoppers)
					}
				case ReachNo:
					if truth[j] >= 0 || len(want) != 0 || len(stoppers) != 0 || len(got.Witness) != 0 {
						t.Fatalf("seed %d %s to %s: false no, hiding files %v", seed, from, to, want)
					}
				case ReachUnknown:
					if seen[j] >= 0 || !slices.Equal(stoppers, want) || len(want) == 0 {
						t.Fatalf("seed %d %s to %s: unknown with %v, want %v", seed, from, to, stoppers, want)
					}
				default:
					t.Fatalf("answer %q", got.Answer)
				}
			}
		}
	}
	if answers[ReachYes] == 0 || answers[ReachNo] == 0 || answers[ReachUnknown] == 0 || hiddenPairs == 0 {
		t.Fatalf("the seeds prove nothing: %v, %d hidden pairs", answers, hiddenPairs)
	}
}

func TestReachWitnessNeedsVouchedCoverage(t *testing.T) {
	clean := map[string]string{"a.ts": "import './b';\n", "b.ts": "export {};\n", "c.ts": "export {};\n"}
	with := func(name, body string) map[string]string {
		out := map[string]string{name: body}
		for k, v := range clean {
			out[k] = v
		}
		return out
	}
	for _, c := range []struct {
		name, from, to, answer string
		files                  map[string]string
		kinds                  Kinds
		stoppers               []string
	}{
		{"all vouched", "f:a.ts", "f:c.ts", ReachNo, clean, importOnly, nil},
		{"same node", "f:a.ts", "f:a.ts", ReachYes, clean, importOnly, nil},
		{"no reader", "f:a.ts", "f:c.ts", ReachUnknown, with("notes.md", "x\n"), importOnly, []string{"f:notes.md"}},
		{"embed is never vouched", "f:a.ts", "f:c.ts", ReachUnknown, clean, Kinds{Deps: true, DepsKinds: []string{"embed", "import"}}, []string{"f:a.ts", "f:b.ts"}},
		{"default kinds", "f:a.ts", "f:b.ts", ReachYes, clean, Kinds{Deps: true}, nil},
		{"target not in the tree", "f:a.ts", "f:gone.ts", ReachUnknown, clean, importOnly, []string{"f:gone.ts"}},
		{"start not in the tree", "f:gone.ts", "f:a.ts", ReachUnknown, clean, importOnly, []string{"f:gone.ts"}},
		{"the target may hide its own arcs", "f:a.ts", "f:h.ts", ReachNo, with("h.ts", "import(process.argv[2]);\n"), importOnly, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := FindReachWitness(loadReach(t, c.files, c.kinds), c.from, c.to)
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, s := range got.Stoppers {
				ids = append(ids, s.ID)
				if s.Class != classMay || len(s.Stops) == 0 {
					t.Errorf("stopper without a reason: %+v", s)
				}
			}
			if got.Answer != c.answer || !slices.Equal(ids, c.stoppers) {
				t.Errorf("answer %s stoppers %v, want %s %v", got.Answer, ids, c.answer, c.stoppers)
			}
			if got.Witness == nil || got.Stoppers == nil {
				t.Error("a nil list prints null")
			}
		})
	}
}

// Links and order arcs have no coverage record, and neither has a file that no dependency reader read.
func TestReachWitnessUnrecordedFamilies(t *testing.T) {
	for _, kinds := range []Kinds{{Links: true}, {Order: true}, {Deps: true, DepsKinds: []string{"import"}, Links: true}, importOnly} {
		b := newGraph()
		b.kinds = kinds
		b.addFile("a")
		b.addFile("b")
		b.finish()
		got, err := FindReachWitness(b, "f:a", "f:b")
		if err != nil || got.Answer != ReachUnknown || len(got.Stoppers) != 1 || got.Stoppers[0].ID != "f:a" {
			t.Errorf("%v: %+v %v, want unknown stopped by f:a", kinds.Names(), got, err)
		}
	}
}

// One weak read of a path is enough to lose the vouch.
func TestReachWitnessMeetsTwoReads(t *testing.T) {
	b := newGraph()
	b.kinds = importOnly
	b.addDeps([]deps.FileDeps{
		{Path: "a.ts", Dialect: "typescript", Measured: true},
		{Path: "a.ts", Dialect: "typescript", Measured: true, Complete: true},
		{Path: "b.ts", Dialect: "typescript", Measured: true, Complete: true},
	})
	b.finish()
	if got, err := FindReachWitness(b, "f:a.ts", "f:b.ts"); err != nil || got.Answer != ReachUnknown {
		t.Errorf("%+v %v, want unknown", got, err)
	}
}

func TestReachWitnessGoPackages(t *testing.T) {
	files := map[string]string{
		"go.mod":             "module example.com/m\n\ngo 1.22\n",
		"app/main.go":        "package main\n\nimport _ \"example.com/m/lib\"\n\nfunc main() {}\n",
		"lib/lib.go":         "package lib\n",
		"solo/solo.go":       "package solo\n\nimport _ \"example.com/m/lib\"\n",
		"tagged/t.go":        "package tagged\n\nimport _ \"example.com/m/lib\"\n",
		"tagged/t_linux.go":  "package tagged\n",
		"pynames/helpers.py": "X = 1\n",
	}
	b := loadReach(t, files, importOnly, "app", "solo", "tagged", "pynames", "gone")
	for _, c := range []struct {
		from, to, answer string
		walk, stopper    string
	}{
		{"d:app/", "d:lib/", ReachYes, "f:app/main.go d:lib/", ""},
		{"d:app/", "f:lib/lib.go", ReachYes, "f:app/main.go d:lib/ f:lib/lib.go", ""},
		{"f:app/main.go", "d:lib/", ReachYes, "d:lib/", ""},
		{"d:solo/", "d:lib/", ReachYes, "f:solo/solo.go d:lib/", ""},
		{"d:lib/", "d:solo/", ReachUnknown, "", "f:go.mod"},
		{"d:tagged/", "d:lib/", ReachUnknown, "", "d:tagged/"},
		{"d:lib/", "d:pynames/", ReachUnknown, "", "d:pynames/"},
		{"d:lib/", "d:gone/", ReachUnknown, "", "d:gone/"},
	} {
		from, err := b.SeedTarget(c.from)
		if err != nil || from != c.from {
			t.Fatalf("seed %s: %s %v", c.from, from, err)
		}
		got, err := FindReachWitness(b, from, c.to)
		if err != nil {
			t.Fatal(err)
		}
		var walk []string
		for _, a := range got.Witness {
			walk = append(walk, a.To)
		}
		if got.Answer != c.answer || strings.Join(walk, " ") != c.walk {
			t.Errorf("%s to %s: %s by %v, want %s by %s", c.from, c.to, got.Answer, walk, c.answer, c.walk)
		}
		if c.answer == ReachYes {
			checkWalk(t, b.Digraph(), from, c.to, got.Witness)
		} else if !slices.ContainsFunc(got.Stoppers, func(s StopperOut) bool { return s.ID == c.stopper }) {
			t.Errorf("%s to %s: stoppers %+v lack %s", c.from, c.to, got.Stoppers, c.stopper)
		}
	}
	if b.Unread("d:tagged/") || !b.Unread("d:gone/") {
		t.Error("a package with files is read and a missing one is not")
	}
}

// A local replace leaves the import's target open, so naming the package must not lift its stop.
func TestReachWitnessKeepsRefusedPackage(t *testing.T) {
	b := loadReach(t, map[string]string{
		"go.mod":      "module example.com/m\n\ngo 1.22\n\nreplace example.com/x => ./x\n",
		"app/main.go": "package main\n\nimport _ \"example.com/m/lib\"\n\nfunc main() {}\n",
		"lib/lib.go":  "package lib\n",
	}, importOnly, "lib")
	got, err := FindReachWitness(b, "f:app/main.go", "f:lib/lib.go")
	if err != nil || got.Answer != ReachUnknown {
		t.Errorf("%+v %v, want unknown", got, err)
	}
}

func TestReachWitnessAnyBuildPackageTargets(t *testing.T) {
	repo, err := os.OpenRoot(writeTree(t, map[string]string{
		"go.mod":              "module example.org/m\ngo 1.26\n",
		"app/base.go":         "package main\nimport _ \"example.org/m/lib\"\nfunc main() {}\n",
		"app/a_linux.go":      "package main\n",
		"lib/base.go":         "package lib\n",
		"lib/a_linux.go":      "package lib\n",
		"solo/a_windows.go":   "package solo\n",
		"mixed/base.go":       "package mixed\n",
		"mixed/a_linux.go":    "package other\n",
		"excluded/base.go":    "package excluded\n",
		"excluded/a_linux.go": "//go:build windows\n\npackage excluded\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	reader, err := deps.New(deps.WithAnyGoBuild(), deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	_, b, err := Load(t.Context(), repo, LoadOptions{
		ReadOptions:      ReadOptions{Kinds: importOnly, Limits: defaultLimits(), Reader: reader},
		ExpandGoPackages: true, AnyGoBuild: true, GoPackages: []string{"app", "lib", "solo", "mixed", "excluded"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		dir, file string
		tagged    bool
	}{
		{"lib", "base.go", false}, {"lib", "a_linux.go", true},
		{"app", "base.go", false}, {"app", "a_linux.go", true},
		{"solo", "a_windows.go", true},
	} {
		from, to := "d:"+c.dir+"/", "f:"+c.dir+"/"+c.file
		got, err := FindReachWitness(b, from, to)
		if err != nil || got.Answer != ReachYes || len(got.Witness) != 1 || got.Witness[0].Detail != "package-member" || got.Witness[0].BuildTagged != c.tagged {
			t.Errorf("%s to %s: got %s %v %v, want a member arc with build_tagged=%t", from, to, got.Answer, got.Witness, err, c.tagged)
		}
	}
	for _, dir := range []string{"mixed", "excluded"} {
		got, err := FindReachWitness(b, "d:"+dir+"/", "f:"+dir+"/base.go")
		if err != nil || got.Answer != ReachUnknown {
			t.Errorf("%s: got %s %v, want unknown", dir, got.Answer, err)
		}
	}
}

func TestAnyGoBuildNamedPackageWithGenerator(t *testing.T) {
	repo, err := os.OpenRoot(writeTree(t, map[string]string{
		"go.mod":             "module example.org/test\ngo 1.26\n",
		"solo/solo_linux.go": "package solo\n",
		"solo/gen.go":        "//go:build ignore\n\npackage main\n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	reader, err := deps.New(deps.WithAnyGoBuild(), deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	tree, b, err := Load(t.Context(), repo, LoadOptions{
		ReadOptions:      ReadOptions{Kinds: importOnly, Limits: defaultLimits(), Reader: reader},
		ExpandGoPackages: true, AnyGoBuild: true, GoPackages: []string{"solo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := tree.GoPackageMembers["solo"]; ok {
		t.Fatal("incomplete directory published as a settled package")
	}
	for name, want := range map[string]string{"solo_linux.go": ReachYes, "gen.go": ReachUnknown} {
		got, err := FindReachWitness(b, "d:solo/", "f:solo/"+name)
		if err != nil || got.Answer != want || (got.Answer == ReachYes && (len(got.Witness) != 1 || !got.Witness[0].BuildTagged)) {
			t.Errorf("%s: %v %v, want %s", name, got, err, want)
		}
	}
}
