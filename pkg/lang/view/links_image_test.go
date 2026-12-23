package view_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func imageLinks(t *testing.T, sources map[string]string) []string {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	var files []view.FileResult
	for path, src := range sources {
		res, err := reader.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, view.FileResult{Path: path, Result: res})
	}
	var got []string
	for _, l := range view.Links(files) {
		if l.Family != "container-image" {
			continue
		}
		to := "-"
		if l.To != nil {
			to = l.To.Key
		}
		got = append(got, fmt.Sprintf("%s %s:%d %s %s %s%s", l.Edge, l.From.Key, l.Line, to, l.Status, l.Strategy, l.Reason))
	}
	slices.Sort(got)
	return got
}

func TestContainerImageLinks(t *testing.T) {
	got := imageLinks(t, map[string]string{
		"compose.yaml": `services:
  web:
    build: .
    image: acme/web:1
  web2:
    build: ./two
    image: docker.io/acme/web:1
  db:
    build: .
    image: postgres:latest
  unnamed:
    build: .
  computed:
    build: .
    image: ${REG}/x
  same:
    image: acme/web:1
  inherits:
    extends: {service: web}
    image: acme/web:1
  other:
    image: ghcr.io/acme/web:1
  othertag:
    image: acme/web:2
`,
		"deploy.yaml": `apiVersion: apps/v1
kind: Deployment
metadata: {name: d}
spec:
  template:
    spec:
      initContainers:
      - {name: i, image: docker.io/library/postgres}
      containers:
      - name: c
        image: "{{ .Values.image }}"
`,
		".github/workflows/w.yml": `on: push
jobs:
  t:
    runs-on: x
    container: acme/web:1
    steps: []
`,
	})
	want := []string{
		"builds compose.computed:15 - unknown written-nameneeds-render",
		"builds compose.unnamed:12 - unknown written-nameunnamed-build",
		"runs compose.inherits:20 - unknown written-namemerged-configuration",
		"runs compose.same:17 compose.web candidate written-name",
		"runs compose.same:17 compose.web2 candidate default-registry",
		"runs deploy.Deployment/d:11 - unknown written-nameneeds-render",
		"runs deploy.Deployment/d:8 compose.db candidate default-registry",
		"runs w.t:5 compose.web candidate written-name",
		"runs w.t:5 compose.web2 candidate default-registry",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}

// A broken document does not hide the images read from the others.
func TestContainerImageLinksReadDocumentsOfAnIncompleteFile(t *testing.T) {
	got := imageLinks(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    image: acme/web:1\n",
		"deploy.yaml": "apiVersion: v1\nkind: Pod\nmetadata: {name: p}\nspec:\n  containers:\n  - {name: c, image: acme/web:1}\n" +
			"---\napiVersion: v1\nkind: Pod\nmetadata:\n  name: q\n broken\n",
	})
	want := []string{"runs deploy.Pod/p:6 compose.web candidate written-name"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}

// assertImageBar holds the committed reading to the bar of row LP2-46b.
func assertImageBar(t *testing.T) {
	t.Helper()
	raw, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-46b/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var projects []struct {
		Subject string
		Cross   int `json:"cross_family_pairs"`
		Grades  map[string]struct{ Native, Tool, Agreement int }
		Pairs   []struct{ Strategy string }
	}
	if err := json.Unmarshal(raw, &projects); err != nil {
		t.Fatal(err)
	}
	total, cross, largest, withPairs := 0, 0, 0, 0
	strategies := map[string]int{}
	for _, p := range projects {
		n := len(p.Pairs)
		total, cross, largest = total+n, cross+p.Cross, max(largest, n)
		if n > 0 {
			withPairs++
		}
		for _, pair := range p.Pairs {
			strategies[pair.Strategy]++
		}
		for strategy, g := range p.Grades {
			if g.Tool != g.Native || g.Agreement != g.Native {
				t.Errorf("%s %s: native %d, tool %d, agreeing %d", p.Subject, strategy, g.Native, g.Tool, g.Agreement)
			}
		}
	}
	if total < 100 || withPairs < 3 || 2*largest > total || cross < 20 ||
		strategies["default-registry"] < 20 || strategies["written-name"] == 0 {
		t.Errorf("bar unmet: %d pairs, %d projects, largest %d, %d between families, strategies %v",
			total, withPairs, largest, cross, strategies)
	}
}

// The verdicts come from distribution/reference through
// calibration/oracles/lang-library/lp2-46b.
func TestContainerImageLinksAgreeWithNativeNames(t *testing.T) {
	assertImageBar(t)
	raw, err := os.ReadFile("testdata/container-image-names.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Producer, Consumer, Strategy string }
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	strategies := map[string]int{}
	for i, c := range cases {
		got := imageLinks(t, map[string]string{"compose.yaml": fmt.Sprintf(
			"services:\n  made:\n    build: .\n    image: %q\n  used:\n    image: %q\n", c.Producer, c.Consumer)})
		var want []string
		if c.Strategy != "" {
			want = []string{"runs compose.used:6 compose.made candidate " + c.Strategy}
		}
		if !slices.Equal(got, want) {
			t.Errorf("case %d: got %q, want %q", i, got, want)
		}
		strategies[c.Strategy]++
	}
	if strategies["written-name"] == 0 || strategies["default-registry"] == 0 || strategies[""] == 0 {
		t.Fatalf("a verdict has no case: %v", strategies)
	}
}
