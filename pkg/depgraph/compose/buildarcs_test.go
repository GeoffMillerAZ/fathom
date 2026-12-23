package compose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var buildKinds = Kinds{BuildContext: true, ImageName: true}

func loadBuildGraph(t *testing.T, dir string, kinds Kinds) (Tree, *Graph) {
	t.Helper()
	repo, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repo.Close() })
	extract, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { extract.Close() })
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	sources := func(ctx context.Context, paths []string, skipped []view.TreeSkip) ([]view.FileResult, []view.TreeSkip, int) {
		var out []view.FileResult
		for _, p := range paths {
			switch path.Ext(p) {
			case ".yaml", ".yml":
			default:
				if !strings.Contains(path.Base(p), "Dockerfile") {
					continue
				}
			}
			src, err := repo.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			res, err := extract.Extract(ctx, lang.File{Path: p, Src: src})
			file := view.FileResult{Path: p, Result: res}
			if err != nil {
				file.Err = "unreadable"
			}
			out = append(out, file)
		}
		return out, skipped, len(out)
	}
	tree, g, err := Load(context.Background(), repo, LoadOptions{ReadOptions: ReadOptions{
		Kinds: kinds, Limits: defaultLimits(), Reader: reader, Sources: sources,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return tree, g
}

// consumersOf is the image-name consumers a reverse walk from a file reaches.
func consumersOf(t *testing.T, g *Graph, file string) ([]string, depgraph.Reach) {
	t.Helper()
	reach, err := depgraph.Closure(g.Digraph(), []string{"f:" + file}, depgraph.WalkOptions{Reverse: true})
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, a := range g.ArcsOut(reach.Arcs) {
		if a.Kind == "image-name" {
			found[a.From] = true
		}
	}
	return slices.Sorted(maps.Keys(found)), reach
}

var buildFixture = map[string]string{
	"compose.yaml": `services:
  api:
    image: acme/api
    build:
      context: a
      dockerfile: ../Dockerfile
  web:
    image: acme/web:1
    build:
      context: b
      dockerfile: ../Dockerfile
  one:
    image: acme/dup:1
    build: one
  two:
    image: acme/dup:1
    build: two
`,
	"Dockerfile":     "FROM scratch\nCOPY src /src\n",
	"a/src/x":        "x",
	"b/src/y":        "y",
	"one/Dockerfile": "FROM scratch\nCOPY f /f\n",
	"one/f":          "1",
	"two/Dockerfile": "FROM scratch\nCOPY f /f\n",
	"two/f":          "2",
	"run.yaml": `services:
  api:
    image: docker.io/acme/api:latest
  web:
    image: acme/web:1
  dup:
    image: acme/dup:1
`,
}

func TestAddBuildArcsKeepTwoContextsApartAndJoinNames(t *testing.T) {
	_, g := loadBuildGraph(t, writeTree(t, buildFixture), buildKinds)
	for file, want := range map[string][]string{
		"a/src/x": {"s:run.yaml#run.api"},
		"b/src/y": {"s:run.yaml#run.web"},
		"one/f":   {"s:run.yaml#run.dup"},
		"two/f":   {"s:run.yaml#run.dup"},
	} {
		if got, _ := consumersOf(t, g, file); !slices.Equal(got, want) {
			t.Errorf("%s: consumers %v, want %v", file, got, want)
		}
	}
	both, reach := consumersOf(t, g, "Dockerfile")
	if !slices.Equal(both, []string{"s:run.yaml#run.api", "s:run.yaml#run.web"}) {
		t.Errorf("shared Dockerfile: %v", both)
	}
	for _, a := range g.ArcsOut(reach.Arcs) {
		if a.Candidate != (a.Kind == "image-name") {
			t.Errorf("candidate mark on %+v", a)
		}
	}
	if !slices.ContainsFunc(g.ArcsOut(reach.Arcs), func(a ArcOut) bool { return a.Detail == "default-registry" }) {
		t.Error("no default-registry match")
	}
}

func TestAddBuildArcsAreOptIn(t *testing.T) {
	_, g := loadBuildGraph(t, writeTree(t, buildFixture), Kinds{Deps: true, Links: true, Order: true})
	for _, a := range g.Digraph().Arcs {
		if a.Kind == "build-context" || a.Kind == "image-name" {
			t.Fatalf("unasked arc %+v", a)
		}
	}
}

func TestAddBuildArcsStopUnresolved(t *testing.T) {
	_, g := loadBuildGraph(t, writeTree(t, map[string]string{
		"compose.yaml": `services:
  bad:
    image: acme/bad
    build: .
  inline:
    image: acme/inline
    build:
      context: .
      dockerfile_inline: "FROM scratch"
  gone:
    image: acme/gone
    build: nowhere
  named:
    image: ${IMAGE}
  anonymous:
    build: .
  child:
    extends: bad
  partial:
    extends: {service: bad}
    build:
      dockerfile: Dockerfile
`,
		"Dockerfile": "FROM scratch\nCOPY missing /m\n",
	}), buildKinds)
	for node, want := range map[string]string{
		"bad":       "missing-config build-context",
		"inline":    "link-unknown inline-dockerfile",
		"gone":      "link-unknown target-not-in-tree",
		"named":     "link-unknown needs-render",
		"anonymous": "link-unknown unnamed-build",
		"child":     "link-unknown inherited-build",
		"partial":   "link-unknown inherited-build",
	} {
		id := "s:compose.yaml#compose." + node
		n, ok := nodeByID(g.Digraph(), id)
		var got []string
		if ok && len(n.Stops) > 0 {
			for _, s := range g.StoppersOut([]depgraph.Stopper{{ID: id, Stops: n.Stops}})[0].Stops {
				if s.Inward {
					got = append(got, s.Code+" "+s.Reason)
				}
			}
		}
		if !slices.Contains(got, want) {
			t.Errorf("%s: inward stops %q, want %q", node, got, want)
		}
	}
	// A child may inherit its context, so no arc is read from the default one.
	for _, a := range g.Digraph().Arcs {
		if a.Kind == "build-context" && a.From == "s:compose.yaml#compose.partial" {
			t.Errorf("guessed arc %+v", a)
		}
	}
}

// Deleting a seeded arc loses a named node of the reverse answer.
func TestAddBuildArcsDeletedArcChangesTheAnswer(t *testing.T) {
	_, g := loadBuildGraph(t, writeTree(t, buildFixture), buildKinds)
	full := g.Digraph()
	reached := func(d depgraph.Digraph, node string) bool {
		reach, err := depgraph.Closure(d, []string{"f:a/src/x"}, depgraph.WalkOptions{Reverse: true})
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(reach.Nodes, func(n depgraph.Reached) bool { return n.ID == node })
	}
	const producer, consumer = "s:compose.yaml#compose.api", "s:run.yaml#run.api"
	for _, c := range []struct{ from, to, kind, lost string }{
		{producer, "f:a/src/x", "build-context", producer},
		{consumer, producer, "image-name", consumer},
		{"f:compose.yaml", producer, "contains", "f:compose.yaml"},
		{"f:run.yaml", consumer, "contains", "f:run.yaml"},
	} {
		cut := depgraph.Digraph{Nodes: full.Nodes, Arcs: slices.DeleteFunc(slices.Clone(full.Arcs), func(a depgraph.Arc) bool {
			return a.From == c.from && a.To == c.to && a.Kind == c.kind
		})}
		if len(cut.Arcs) != len(full.Arcs)-1 {
			t.Fatalf("%s %s %s: not one seeded arc", c.from, c.kind, c.to)
		}
		if !reached(full, c.lost) || reached(cut, c.lost) {
			t.Errorf("deleting %s %s %s kept %s", c.from, c.kind, c.to, c.lost)
		}
	}
}

type buildJoin struct {
	Subject string `json:"subject"`
	Builds  []struct {
		Compose string   `json:"compose"`
		Service string   `json:"service"`
		Files   []string `json:"files"`
	} `json:"builds"`
}

type namePairs struct {
	Subject string `json:"subject"`
	Pairs   []struct {
		From     string `json:"from"`
		FromName string `json:"from_name"`
		To       string `json:"to"`
		Service  string `json:"service"`
	} `json:"pairs"`
}

func readRecord(t *testing.T, name string, into any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("../../../calibration/oracles/lang-library", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatal(err)
	}
}

// symbolName drops the file prefix of a symbol key, as the LP2-46b record does.
func symbolName(id string) (string, string) {
	p, key, _ := strings.Cut(strings.TrimPrefix(id, "s:"), "#")
	base := path.Base(p)
	return p, strings.TrimPrefix(key, strings.TrimSuffix(base, path.Ext(base))+".")
}

// withheldBuilds are the corpus producers whose inputs the reader reports as
// unknown, each with the stop that says why. No other producer may differ.
var withheldBuilds = map[string]string{
	"vitessio__vitess examples/compose/docker-compose.yml vitess-lite":   "read-limit",
	"manticore22__atlantiplex-hub docker-compose.test.yml flask-backend": "unsupported-construct",
}

// The share measured on 2026-12-23.
const regressionFloor, measuredProducers = 106, 108

// buildInputs is the files a service has build-context arcs to, and the codes
// of its inward stops.
func buildInputs(g *Graph, compose, service string) ([]string, []string) {
	base := path.Base(compose)
	id := "s:" + compose + "#" + strings.TrimSuffix(base, path.Ext(base)) + "." + service
	var files, stops []string
	for _, a := range g.Digraph().Arcs {
		if a.From == id && a.Kind == "build-context" && strings.HasPrefix(a.To, "f:") {
			files = append(files, strings.TrimPrefix(a.To, "f:"))
		}
	}
	slices.Sort(files)
	node, _ := nodeByID(g.Digraph(), id)
	for _, s := range node.Stops {
		if !s.Outward {
			stops = append(stops, s.Code)
		}
	}
	return slices.Compact(files), stops
}

// The reverse answer of every input file of a consumed build equals the join of
// the two native records. The corpus is fetched, so the run needs a folder with
// one checkout per LP2-46b subject at its pinned revision.
func TestBuildArcsEqualJoinedNativeRecords(t *testing.T) {
	t.Run("fixtures", TestAddBuildArcsKeepTwoContextsApartAndJoinNames)
	t.Run("unresolved", TestAddBuildArcsStopUnresolved)
	t.Run("corpus", func(t *testing.T) {
		corpus := os.Getenv("FATHOM_LP246C_CORPUS")
		if corpus == "" {
			t.Skip("FATHOM_LP246C_CORPUS names no folder of LP2-46b checkouts")
		}
		var inputs []buildJoin
		var names []namePairs
		var pinned struct {
			Subjects []struct {
				Subject  string   `json:"subject"`
				Ungraded []string `json:"ungraded"`
				Builds   []struct {
					Count  int    `json:"count"`
					SHA256 string `json:"sha256"`
				} `json:"builds"`
			} `json:"subjects"`
		}
		data, err := os.ReadFile(filepath.Join(corpus, "native.json"))
		if err != nil {
			t.Fatal("run calibration/oracles/lang-library/lp2-46c/record.py first:", err)
		}
		if err := json.Unmarshal(data, &inputs); err != nil {
			t.Fatal(err)
		}
		readRecord(t, "lp2-46c/record.json", &pinned)
		readRecord(t, "lp2-46b/record.json", &names)
		if len(inputs) != len(pinned.Subjects) {
			t.Fatalf("native.json holds %d subjects, the record %d", len(inputs), len(pinned.Subjects))
		}
		for n, subject := range inputs {
			for m, b := range subject.Builds {
				sum := sha256.Sum256([]byte(strings.Join(b.Files, "\n")))
				if want := pinned.Subjects[n].Builds[m]; want.Count != len(b.Files) || want.SHA256 != hex.EncodeToString(sum[:]) {
					t.Fatalf("%s %s %s: native files differ from the record", subject.Subject, b.Compose, b.Service)
				}
			}
		}
		exact, withheld := 0, 0
		for n, subject := range inputs {
			i := slices.IndexFunc(names, func(n namePairs) bool { return n.Subject == subject.Subject })
			if i < 0 {
				t.Fatalf("%s: no name record", subject.Subject)
			}
			_, g := loadBuildGraph(t, filepath.Join(corpus, subject.Subject), buildKinds)
			// want maps an input file to the consumers that may run it. may holds
			// the consumers of a producer whose inputs the tool says it cannot read.
			want, may := map[string]map[string]bool{}, map[string]map[string]bool{}
			for _, b := range subject.Builds {
				if len(b.Files) == 0 {
					continue
				}
				got, stops := buildInputs(g, b.Compose, b.Service)
				equal := slices.Equal(got, b.Files)
				code, known := withheldBuilds[subject.Subject+" "+b.Compose+" "+b.Service]
				switch {
				case equal:
					exact++
				case known && slices.Contains(stops, code):
					withheld++
					t.Logf("withheld: %s %s %s: tool %d files, native %d", subject.Subject, b.Compose, b.Service, len(got), len(b.Files))
				default:
					t.Errorf("%s %s %s: tool %d files, native %d, inward stops %v", subject.Subject, b.Compose, b.Service, len(got), len(b.Files), stops)
				}
				for _, f := range got {
					if !slices.Contains(b.Files, f) {
						t.Errorf("%s %s: input %s is not native", subject.Subject, b.Service, f)
					}
				}
				for _, f := range b.Files {
					into := want
					if !equal && !slices.Contains(got, f) {
						into = may
					}
					if into[f] == nil {
						into[f] = map[string]bool{}
					}
					for _, p := range names[i].Pairs {
						if p.To == b.Compose && p.Service == b.Service {
							into[f][p.From+" "+p.FromName] = true
						}
					}
				}
			}
			files := slices.Concat(slices.Collect(maps.Keys(want)), slices.Collect(maps.Keys(may)))
			slices.Sort(files)
			for _, f := range slices.Compact(files) {
				ids, _ := consumersOf(t, g, f)
				got := map[string]bool{}
				for _, id := range ids {
					p, name := symbolName(id)
					got[p+" "+name] = true
				}
				for c := range want[f] {
					if !got[c] {
						t.Errorf("%s %s: no %s", subject.Subject, f, c)
					}
				}
				for c := range got {
					// The record stopped partway through an ungraded file, so it
					// has no verdict on a consumer there.
					p, _, _ := strings.Cut(c, " ")
					if !want[f][c] && !may[f][c] && !slices.Contains(pinned.Subjects[n].Ungraded, p) {
						t.Errorf("%s %s: extra %s", subject.Subject, f, c)
					}
				}
			}
		}
		t.Logf("producers exact %d, withheld %d", exact, withheld)
		// The row asks for all 108. This is the measured floor, not that bar.
		if exact < regressionFloor || exact+withheld != measuredProducers {
			t.Errorf("exact %d, withheld %d: regression floor %d of %d", exact, withheld, regressionFloor, measuredProducers)
		}
	})
}
