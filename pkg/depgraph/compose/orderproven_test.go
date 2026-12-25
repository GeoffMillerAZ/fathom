package compose

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
)

const (
	orderWF   = ".github/workflows/ci.yml"
	orderJobs = "on: push\njobs:\n  lint:\n    runs-on: x\n    steps: [{run: a}]\n  test:\n    needs: [lint]\n    runs-on: x\n    steps: [{run: a}]\n"
	orderSvc  = "services:\n  db:\n    image: a\n  web:\n    image: a\n    depends_on: [db]\n"
)

func orderAnswer(t *testing.T, files map[string]string, seed string, reverse bool) depgraph.Reach {
	t.Helper()
	_, b := loadBuildGraph(t, writeTree(t, files), Kinds{Order: true})
	id, err := b.Seed(seed)
	if err != nil {
		t.Fatal(err)
	}
	reach, err := b.OrderClosure([]string{id}, depgraph.WalkOptions{Reverse: reverse})
	if err != nil {
		t.Fatal(err)
	}
	return reach
}

func TestOrderProvenReadingsExist(t *testing.T) {
	for dialect, reading := range orderProven {
		if _, err := os.Stat(filepath.Join("..", "..", "..", reading)); err != nil {
			t.Errorf("%s: %v", dialect, err)
		}
	}
}

func TestOrderClosureComplete(t *testing.T) {
	with := func(base map[string]string, more ...string) map[string]string {
		out := map[string]string{}
		maps.Copy(out, base)
		for i := 0; i < len(more); i += 2 {
			out[more[i]] = more[i+1]
		}
		return out
	}
	wf := map[string]string{orderWF: orderJobs}
	svc := map[string]string{"compose.yaml": orderSvc}
	job, db := orderWF+"#ci.lint", "compose.yaml#compose.db"
	for _, c := range []struct {
		name  string
		files map[string]string
		seed  string
		want  bool
	}{
		{"job", wf, job, true},
		{"service", svc, db, true},
		{"unrelated files", with(wf, "compose.yaml", "services:\n  w:\n    image: a\n    depends_on: [gone]\n",
			".github/workflows/broken.yml", "on: push\njobs:\n  a:\n    needs: [\n", ".gitlab-ci.yml", "a:\n  needs: [gone]\n  script: x\n"), job, true},
		{"unrelated compose", with(svc, "other/compose.yaml", "services:\n  w:\n    image: a\n    depends_on: [db]\n"), db, true},
		{"dangling needs", with(nil, orderWF, orderJobs+"  d:\n    needs: gone\n    runs-on: x\n    steps: [{run: a}]\n"), job, false},
		{"computed needs", with(nil, orderWF, orderJobs+"  d:\n    needs: ${{ fromJSON(x) }}\n    runs-on: x\n    steps: [{run: a}]\n"), job, false},
		{"mapping needs", with(nil, orderWF, orderJobs+"  d:\n    needs: {a: b}\n    runs-on: x\n    steps: [{run: a}]\n"), job, false},
		{"computed jobs", with(nil, orderWF, "on: push\njobs: ${{ x }}\n"), orderWF, false},
		{"second document", with(nil, orderWF, orderJobs+"---\njobs: {}\n"), job, false},
		{"override", with(svc, "compose.override.yaml", "services:\n  web:\n    image: b\n"), db, false},
		{"include of the seed file", with(svc, "top/compose.yaml", "include: [../compose.yaml]\n"), db, false},
		{"computed include", with(svc, "top/compose.yaml", "include: [\"${F}\"]\n"), db, false},
		{"extends of the seed file", with(svc, "top/compose.yaml", "services:\n  x:\n    extends: {file: ../compose.yaml, service: web}\n"), db, false},
		{"overlay names a seed service", with(svc, "compose.prod.yaml", "services:\n  w:\n    image: a\n    depends_on: [db]\n"), db, false},
		{"sibling redefines a seed service", with(svc, "compose.prod.yaml", "services:\n  db:\n    image: b\n  worker:\n    image: a\n    depends_on: [db]\n"), db, false},
		{"sibling with its own services", with(svc, "compose.test.yaml", "services:\n  t:\n    image: a\n"), db, true},
		{"links in docker-compose.yml already ordered", with(nil, "docker-compose.yml", orderSvc+"  w:\n    image: a\n    depends_on: [db]\n    links: [db]\n"), "docker-compose.yml#docker-compose.db", true},
		{"links in docker-compose.yml", with(nil, "docker-compose.yml", orderSvc+"  w:\n    image: a\n    links: [db]\n"), "docker-compose.yml#docker-compose.db", false},
		{"sibling redefines a service of docker-compose.yml", with(nil, "docker-compose.yml", orderSvc, "docker-compose.prod.yml", "services:\n  db:\n    image: b\n"), "docker-compose.yml#docker-compose.db", false},
		{"extends in the file", with(nil, "compose.yaml", orderSvc+"  w:\n    extends: web\n"), db, false},
		{"merge of services", with(nil, "compose.yaml", "x-s: &s\n  w: {image: a, depends_on: [db]}\nservices:\n  <<: *s\n  db: {image: a}\n"), db, false},
		{"scalar depends_on", with(nil, "compose.yaml", orderSvc+"  o:\n    image: a\n  w:\n    image: a\n    depends_on: o\n"), db, false},
		{"implied by links", with(nil, "compose.yaml", orderSvc+"  w:\n    image: a\n    links: [\"db:alias\"]\n"), db, false},
		{"implied by network_mode", with(nil, "compose.yaml", orderSvc+"  w:\n    image: a\n    network_mode: service:db\n"), db, false},
		{"links already ordered", with(nil, "compose.yaml", orderSvc+"  w:\n    image: a\n    depends_on: [db]\n    volumes_from: [\"db:ro\"]\n"), db, true},
		{"other edges unresolved", with(nil, "compose.yaml", orderSvc+"  w:\n    image: ${IMG}\n    env_file: [gone.env]\n"), db, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := orderAnswer(t, c.files, c.seed, true)
			if got.Complete != c.want {
				t.Errorf("complete %v, want %v: %+v", got.Complete, c.want, got.Stoppers)
			}
		})
	}
}

func TestOrderSeedUndeclaredJobRefused(t *testing.T) {
	for _, c := range []struct{ path, body, key, want string }{
		{orderWF, orderJobs, "lint", `no symbol "lint" in ` + orderWF + ": keys with that last part are ci.lint"},
		{".gitlab-ci.yml", "a:\n  script: x\n", "ci.a", `no symbol "ci.a" in .gitlab-ci.yml`},
	} {
		_, b := loadBuildGraph(t, writeTree(t, map[string]string{c.path: c.body}), Kinds{Order: true})
		_, err := b.Seed(c.path + "#" + c.key)
		var usage InputError
		if !errors.As(err, &usage) || err.Error() != c.want {
			t.Errorf("got %v, want %q", err, c.want)
		}
	}
}

// GitLab order is not proven. Its stop is on the forward walk.
func TestOrderClosureGitlabKeepsItsStop(t *testing.T) {
	got := orderAnswer(t, map[string]string{".gitlab-ci.yml": "a:\n  script: x\n"}, ".gitlab-ci.yml#.gitlab-ci.a", false)
	if got.Complete {
		t.Errorf("complete: %+v", got)
	}
}

// The arcs are the edges actionlint and docker compose config report for these
// hand-written files. Every seeded dangling name reads incomplete.
func TestOrderClosureAgreesWithNativeTools(t *testing.T) {
	for _, c := range []struct {
		path, body, prefix, dangling string
		arcs                         []string
	}{
		{orderWF, orderJobs, "ci.", "  j%d:\n    needs: gone%d\n    runs-on: x\n    steps: [{run: a}]\n", []string{"ci.test>ci.lint"}},
		{"compose.yaml", orderSvc, "compose.", "  j%d:\n    image: a\n    depends_on: [gone%d]\n", []string{"compose.web>compose.db"}},
	} {
		leaf := c.path + "#" + c.prefix + strings.TrimPrefix(c.arcs[0][strings.Index(c.arcs[0], ">")+1:], c.prefix)
		got := orderAnswer(t, map[string]string{c.path: c.body}, leaf, true)
		var arcs []string
		for _, a := range got.Arcs {
			if a.Kind == "order" {
				_, from, _ := strings.Cut(a.From, "#")
				_, to, _ := strings.Cut(a.To, "#")
				arcs = append(arcs, from+">"+to)
			}
		}
		if !got.Complete || !slices.Equal(arcs, c.arcs) {
			t.Errorf("%s: complete %v arcs %v", c.path, got.Complete, arcs)
		}
		for i := range 35 {
			body := c.body + fmt.Sprintf(c.dangling, i, i)
			for _, reverse := range []bool{true, false} {
				seed := leaf
				if !reverse {
					seed = c.path + "#" + c.prefix + fmt.Sprintf("j%d", i)
				}
				if orderAnswer(t, map[string]string{c.path: body}, seed, reverse).Complete {
					t.Errorf("%s: dangling name %d reads complete (reverse %v)", c.path, i, reverse)
				}
			}
		}
	}
}
