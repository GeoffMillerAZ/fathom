package compose

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
)

type layoutService struct {
	compose, name, context, copied string
}

func (s layoutService) id() string {
	base := s.compose[strings.LastIndex(s.compose, "/")+1:]
	return "s:" + s.compose + "#" + strings.TrimSuffix(base, ".yaml") + "." + s.name
}

// layout makes a tree of build directories. The root compose file builds some
// of them and a nested compose file builds another directory from inside one.
func layout(seed uint64) (map[string]string, []layoutService) {
	r := rand.New(rand.NewPCG(seed, 1))
	dirs := []string{"web", "api", "job", "db"}[:2+r.IntN(3)]
	files := map[string]string{}
	var services []layoutService
	bodies := map[string]string{}
	add := func(compose, name, context, dir, copied string) {
		services = append(services, layoutService{compose, name, dir, copied})
		bodies[compose] += "  " + name + ":\n    build: " + context + "\n"
	}
	for i, d := range dirs {
		copied := [...]string{".", "src"}[r.IntN(2)]
		if i == 0 {
			copied = "."
		}
		files[d+"/Dockerfile"] = "FROM scratch\nCOPY " + copied + " /x\n"
		files[d+"/app.py"] = "x = 1\n"
		files[d+"/src/lib.py"] = "y = 1\n"
		add("compose.yaml", d, "./"+d, d, copied)
	}
	for i, d := range dirs {
		if i > 0 && r.IntN(2) == 0 {
			continue
		}
		other := dirs[(i+1)%len(dirs)]
		copied := "."
		if strings.HasSuffix(files[other+"/Dockerfile"], "COPY src /x\n") {
			copied = "src"
		}
		add(d+"/compose.test.yaml", "n"+d, "../"+other, other, copied)
	}
	for p, body := range bodies {
		files[p] = "services:\n" + body
	}
	return files, services
}

// joined is the brute join of contexts and copy sources: the services that copy
// the changed file or build from it, and the files that declare them.
func joined(services []layoutService, changed string) []string {
	want := map[string]bool{"f:" + changed: true}
	for _, s := range services {
		rel, inside := strings.CutPrefix(changed, s.context+"/")
		if inside && (s.copied == "." || rel == "Dockerfile" || strings.HasPrefix(rel, s.copied+"/")) {
			want[s.id()], want["f:"+s.compose] = true, true
		}
	}
	var out []string
	for id := range want {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

func reachedIDs(t *testing.T, g *Graph, seed string, reverse bool) []string {
	t.Helper()
	reach, err := depgraph.Closure(g.Digraph(), []string{seed}, depgraph.WalkOptions{Reverse: reverse})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range reach.Nodes {
		out = append(out, n.ID)
	}
	return out
}

func TestBuildContextDoesNotBorrowServices(t *testing.T) {
	kinds := Kinds{Deps: true, BuildContext: true}
	for seed := range uint64(16) {
		files, services := layout(seed)
		_, g := loadBuildGraph(t, writeTree(t, files), kinds)
		for changed := range files {
			want := joined(services, changed)
			if got := reachedIDs(t, g, "f:"+changed, true); !slices.Equal(got, want) {
				t.Errorf("layout %d, %s: got %v, want %v", seed, changed, got, want)
			}
			for _, s := range services {
				affected := slices.Contains(want, s.id())
				p, err := depgraph.ShortestPath(g.Digraph(), s.id(), "f:"+changed, nil)
				if err != nil {
					t.Fatal(err)
				}
				if p.Found != affected {
					t.Errorf("layout %d, path %s to %s: found %v", seed, s.id(), changed, p.Found)
				}
				if got := slices.Contains(reachedIDs(t, g, s.id(), false), "f:"+changed); got != affected {
					t.Errorf("layout %d, forward %s holds %s: %v", seed, s.id(), changed, got)
				}
			}
		}
	}
}

// A seed symbol counts as changed bytes of its file, and a changed nested
// compose file still reaches the image that copies it.
func TestBuildContextSeedsStillReachCopies(t *testing.T) {
	_, g := loadBuildGraph(t, writeTree(t, map[string]string{
		"compose.yaml":          "services:\n  web:\n    build: ./web\n",
		"web/compose.test.yaml": "services:\n  api:\n    build: ../api\n",
		"web/Dockerfile":        "FROM scratch\nCOPY . .\n",
		"api/Dockerfile":        "FROM scratch\nCOPY . .\n",
		"api/app.py":            "x = 1\n",
	}), Kinds{Deps: true, BuildContext: true})
	web, api := "s:compose.yaml#compose.web", "s:web/compose.test.yaml#compose.test.api"
	for _, seed := range []string{"f:web/compose.test.yaml", api} {
		if got := reachedIDs(t, g, seed, true); !slices.Contains(got, web) {
			t.Errorf("%s: %v holds no %s", seed, got, web)
		}
		p, err := depgraph.ShortestPath(g.Digraph(), web, seed, nil)
		if err != nil || !p.Found {
			t.Errorf("path to %s: found %v, %v", seed, p.Found, err)
		}
	}
}
