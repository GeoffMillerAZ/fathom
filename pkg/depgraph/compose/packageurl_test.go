package compose

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func externalEdge(to, version string) deps.Edge {
	e := deps.Edge{Kind: deps.Kind("import"), To: to, Version: version, Resolution: deps.ResolvedExternal}
	e.PackageURL, e.PackageWithheld = deps.ReadPackageURL(to, version)
	return e
}

func packageNodes(t *testing.T, files []deps.FileDeps, ids ...string) []NodeOut {
	t.Helper()
	b := BuildGraph(Tree{Deps: files}, Kinds{Deps: true}, lang.CapabilityMatrix{})
	out := []NodeOut{}
	for _, id := range ids {
		out = append(out, b.Node(id, 1))
	}
	return out
}

func TestAttachPackageURLs(t *testing.T) {
	runtime := deps.Edge{Kind: deps.Kind("import"), To: "go:fmt", Resolution: deps.ResolvedRuntime}
	files := []deps.FileDeps{
		{Path: "b/x.js", Edges: []deps.Edge{externalEdge("npm:dep", "2.0.0"), externalEdge("npm:dep", "")}},
		{Path: "a/x.js", Edges: []deps.Edge{externalEdge("npm:dep", "1.0.0"), externalEdge("npm:dep", "2.0.0"), externalEdge("npm:dep", ""), runtime}},
	}
	got := packageNodes(t, files, "x:npm:dep", "x:go:fmt", "f:a/x.js")
	if want := []string{"pkg:npm/dep@1.0.0", "pkg:npm/dep@2.0.0"}; !slices.Equal(got[0].PackageURLs, want) {
		t.Errorf("urls %q, want %q", got[0].PackageURLs, want)
	}
	if want := []string{"unpinned"}; !slices.Equal(got[0].PackageWithheld, want) {
		t.Errorf("withheld %q, want %q", got[0].PackageWithheld, want)
	}
	for _, n := range got[1:] {
		if n.PackageURLs != nil || n.PackageWithheld != nil {
			t.Errorf("%s carries %q, %q", n.ID, n.PackageURLs, n.PackageWithheld)
		}
	}
}

// The graded record of LP2-49b holds, for each reader target and version, the
// name and version the ecosystem tool gave.
type nativeRead struct {
	Subject, To, Version string
	Native               []string
}

// urlPair is the name and version of a package URL, as the native tool writes them.
func urlPair(t *testing.T, u string) string {
	t.Helper()
	u, _, _ = strings.Cut(u, "#")
	_, rest, _ := strings.Cut(u, "/")
	pair, err := url.PathUnescape(rest)
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

func TestGraphPackageURLsAgreeWithNativeRecord(t *testing.T) {
	packed, err := os.Open("../../../calibration/oracles/lang-library/lp2-49b/record.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer packed.Close()
	z, err := gzip.NewReader(packed)
	if err != nil {
		t.Fatal(err)
	}
	var rec struct{ Reads []nativeRead }
	if err := json.NewDecoder(z).Decode(&rec); err != nil {
		t.Fatal(err)
	}
	table := "| Ecosystem | Nodes | Agree | Disagree | Excluded | Nodes with two or more URLs | Subjects |\n|---|---|---|---|---|---|---|\n"
	// Cargo is unmeasured by LP2-49b, so it has no URL to compare.
	for _, eco := range []string{"go", "npm"} {
		subjects := map[string]map[string][]nativeRead{}
		for _, r := range rec.Reads {
			if namespace, _, _ := strings.Cut(r.To, ":"); namespace != eco {
				continue
			}
			if subjects[r.Subject] == nil {
				subjects[r.Subject] = map[string][]nativeRead{}
			}
			subjects[r.Subject][r.To] = append(subjects[r.Subject][r.To], r)
		}
		var nodes, agree, excluded, several int
		graded := map[string]bool{}
		for _, subject := range slices.Sorted(maps.Keys(subjects)) {
			targets := subjects[subject]
			// Each read is its own file, so one node gathers from many files.
			var files []deps.FileDeps
			var ids []string
			for _, to := range slices.Sorted(maps.Keys(targets)) {
				ids = append(ids, "x:"+to)
				for _, r := range targets[to] {
					files = append(files, deps.FileDeps{Path: fmt.Sprintf("f%d", len(files)), Edges: []deps.Edge{externalEdge(to, r.Version)}})
				}
			}
			for i, n := range packageNodes(t, files, ids...) {
				reads := targets[strings.TrimPrefix(ids[i], "x:")]
				// A target the native tool did not read at every site is not compared.
				if slices.ContainsFunc(reads, func(r nativeRead) bool { return len(r.Native) == 0 }) {
					excluded++
					continue
				}
				var want, got []string
				for _, r := range reads {
					for _, pair := range r.Native {
						if eco == "npm" {
							at := strings.LastIndex(pair, "@")
							pair = strings.ToLower(pair[:at]) + pair[at:]
						}
						want = append(want, pair)
					}
				}
				for _, u := range n.PackageURLs {
					pair := urlPair(t, u)
					if eco == "npm" {
						at := strings.LastIndex(pair, "@")
						pair = strings.ToLower(pair[:at]) + pair[at:]
					}
					got = append(got, pair)
				}
				slices.Sort(want)
				slices.Sort(got)
				nodes++
				graded[subject] = true
				if len(n.PackageURLs) > 1 {
					several++
				}
				if slices.Equal(got, slices.Compact(want)) && n.PackageWithheld == nil {
					agree++
				} else {
					t.Errorf("%s %s: graph %q (withheld %q), native %q", subject, n.ID, n.PackageURLs, n.PackageWithheld, want)
				}
			}
		}
		if agree < 50 || len(graded) < 3 {
			t.Errorf("%s: %d nodes agree over %d subjects, the bar is 50 over 3", eco, agree, len(graded))
		}
		table += fmt.Sprintf("| %s | %d | %d | %d | %d | %d | %d |\n", eco, nodes, agree, nodes-agree, excluded, several, len(graded))
	}
	reading, err := os.ReadFile("../../../docs/bench/readings/library-platform/lp2-49c-graph-identity.md")
	if err != nil {
		t.Fatalf("%v\n%s", err, table)
	}
	if !strings.Contains(string(reading), table) {
		t.Errorf("reading does not hold the graded table:\n%s", table)
	}
}
