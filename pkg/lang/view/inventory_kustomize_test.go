package view_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// A kustomization that declares remote inputs does not read as declaring none,
// and no written URL or version text leaves.
func TestInventoryKustomizeDeclarations(t *testing.T) {
	rd, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	res, err := rd.Extract(context.Background(), lang.File{Path: "kustomization.yaml", Src: []byte(`resources:
- https://user:hunter2@github.com/example-org/example-repo//overlay?ref=v1.0.0
- local.yaml
patches:
- path: https://example.com/patch.yaml
components:
- github.com/example-org/parts//c
images:
- name: nginx
  newName: registry.example.com/web
  newTag: "2"
helmCharts:
- name: x
  repo: https://example.com/charts
  version: 1.0.0
- repo: https://example.com/charts
`)})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range view.Inventory([]view.FileResult{{Path: "kustomization.yaml", Result: res}}) {
		if strings.Contains(e.Reference+e.Constraint+e.Repository+e.Source.Fact, "hunter2") {
			t.Fatalf("a URL left: %+v", e)
		}
		got = append(got, strconv.Itoa(e.Source.Line)+" "+string(e.Kind)+" "+e.PinClass+" "+e.Source.Fact+" "+e.Reference)
	}
	want := []string{
		"2 kustomize-remote unknown kustomize.resources ",
		"5 kustomize-remote unknown kustomize.patches ",
		"7 kustomize-remote unknown kustomize.components ",
		"9 image unknown kustomize.images ",
		"13 helm-chart unknown kustomize.helmCharts x",
		"16 helm-chart unknown kustomize.helmCharts ",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}
