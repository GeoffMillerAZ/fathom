package compose

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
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
	Subject, File, To, Version, URL string
	Line                            int
	Native                          []string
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

const packageOracle = "../../../calibration/oracles/lang-library/lp2-49b"

func TestGraphPackageURLsAgreeWithNativeRecord(t *testing.T) {
	gradeGraphPackageURLs(t, nil)
}

// FATHOM_DEP_PACKAGE_CHECKOUTS contains clean, pinned LP2-49b checkouts
// named by subject. The replay reads source but runs no subject code.
func TestGraphPackageURLsFromReaders(t *testing.T) {
	root := os.Getenv("FATHOM_DEP_PACKAGE_CHECKOUTS")
	if root == "" {
		t.Skip("set FATHOM_DEP_PACKAGE_CHECKOUTS to the LP2-49b checkouts")
	}
	data, err := os.ReadFile(filepath.Join(packageOracle, "subjects.json"))
	if err != nil {
		t.Fatal(err)
	}
	type pin struct{ Subject, Revision string }
	var pins []pin
	if err := json.Unmarshal(data, &pins); err != nil {
		t.Fatal(err)
	}
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	gradeGraphPackageURLs(t, func(subject string, reads []nativeRead) []deps.FileDeps {
		dir := filepath.Join(root, subject)
		i := slices.IndexFunc(pins, func(p pin) bool { return p.Subject == subject })
		if i < 0 {
			t.Fatalf("missing pin for %s", subject)
		}
		head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
		if err != nil || strings.TrimSpace(string(head)) != pins[i].Revision {
			t.Fatalf("%s: wrong revision %q: %v", subject, head, err)
		}
		dirty, err := exec.Command("git", "-C", dir, "status", "--porcelain", "--ignored").Output()
		if err != nil || len(dirty) != 0 {
			t.Fatalf("%s: checkout not clean: %v", subject, err)
		}
		view, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer view.Close()
		names := map[string]bool{}
		for _, r := range reads {
			names[r.File] = true
		}
		var inputs []deps.Input
		for _, name := range slices.Sorted(maps.Keys(names)) {
			inputs = append(inputs, deps.Input{Path: name})
		}
		files, err := reader.ReadFiles(t.Context(), view.FS(), inputs)
		if err != nil {
			t.Fatal(err)
		}
		byFile := map[string][]deps.Edge{}
		for _, f := range files {
			byFile[f.Path] = f.Edges
		}
		for _, r := range reads {
			if !slices.ContainsFunc(byFile[r.File], func(e deps.Edge) bool {
				return e.From == r.File && e.Line == r.Line && e.To == r.To && e.Version == r.Version &&
					e.Resolution == deps.ResolvedExternal && e.PackageURL == r.URL && e.PackageWithheld == ""
			}) {
				t.Errorf("%s %s:%d: reader did not emit %s at %s", subject, r.File, r.Line, r.To, r.URL)
			}
		}
		t.Logf("%s: %d reads in %d files", subject, len(reads), len(files))
		return files
	})
}

func gradeGraphPackageURLs(t *testing.T, replay func(string, []nativeRead) []deps.FileDeps) {
	t.Helper()
	packed, err := os.Open(filepath.Join(packageOracle, "record.json.gz"))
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
			var reads []nativeRead
			var ids []string
			for _, to := range slices.Sorted(maps.Keys(targets)) {
				ids = append(ids, "x:"+to)
				reads = append(reads, targets[to]...)
			}
			var files []deps.FileDeps
			if replay != nil {
				files = replay(subject, reads)
			} else {
				// Offline, keep each recorded read in a separate file.
				for _, r := range reads {
					files = append(files, deps.FileDeps{Path: fmt.Sprintf("f%d", len(files)), Edges: []deps.Edge{externalEdge(r.To, r.Version)}})
				}
			}
			for i, n := range packageNodes(t, files, ids...) {
				reads := targets[strings.TrimPrefix(ids[i], "x:")]
				// Check the full recorded URL including its subpath, even where
				// the native answer covers only the package and version.
				urls := make([]string, 0, len(reads))
				for _, r := range reads {
					urls = append(urls, r.URL)
				}
				slices.Sort(urls)
				if want := slices.Compact(urls); !slices.Equal(n.PackageURLs, want) {
					t.Errorf("%s %s: full URLs %q, want %q", subject, n.ID, n.PackageURLs, want)
				}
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
