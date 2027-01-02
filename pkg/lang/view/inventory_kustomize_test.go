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
func TestInventoryKustomizeUserAtHostIsRemote(t *testing.T) {
	rd, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	res, err := rd.Extract(context.Background(), lang.File{Path: "kustomization.yaml", Src: []byte(`resources:
- deploy@git.example.com:org/repo.git//base?ref=v1
- patch@v2/base.yaml
`)})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range res.Facts {
		if strings.Contains(f.Value, "example.com") {
			t.Fatalf("a remote left as a fact: %s", f.Key)
		}
	}
	if !slices.ContainsFunc(res.Facts, func(f lang.Fact) bool { return f.Value == "patch@v2/base.yaml" }) {
		t.Fatal("a local file name is no longer a path")
	}
	got := view.Inventory([]view.FileResult{{Path: "kustomization.yaml", Result: res}})
	if len(got) != 1 || got[0].Kind != "kustomize-remote" || got[0].Source.Line != 2 || got[0].Reference != "" {
		t.Fatalf("got %+v", got)
	}
}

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
helmChartInflationGenerator:
- chartName: y
  chartRepoUrl: https://example.com/charts
- releaseName: z
- deploy@git.example.com:org/repo.git//base?ref=v1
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
		"9 image tag kustomize.images ",
		"13 helm-chart unknown kustomize.helmCharts x",
		"16 helm-chart unknown kustomize.helmCharts ",
		"18 helm-chart unknown kustomize.helmChartInflationGenerator y",
		"20 helm-chart unknown kustomize.helmChartInflationGenerator ",
		"21 helm-chart unknown kustomize.helmChartInflationGenerator ",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}

// The written override can fix a tag or digest. A name change or suffix
// alone still needs the matching image in the input manifests.
func TestInventoryKustomizeImagePins(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	digest := "sha256:" + strings.Repeat("d", 64)
	for _, tc := range []struct{ name, src, want string }{
		{"tag", "images:\n- name: app\n  newTag: latest\n", "2:tag"},
		{"digest", "images:\n- name: app\n  digest: " + digest + "\n", "2:digest"},
		{"both", "images:\n- newName: other\n  name: app\n  newTag: v1\n  digest: " + digest + "\n", "2:digest"},
		{"short digest", "images:\n- name: app\n  digest: sha256:abcde\n", "2:unknown"},
		{"bad tag", "images:\n- name: app\n  newTag: bad@" + digest + "\n", "2:unknown"},
		{"expression", "images:\n- name: app\n  newTag: ${TAG}\n", "2:unknown"},
		{"suffix", "images:\n- name: app\n  tagSuffix: -dev\n", "2:unknown"},
		{"inherit", "images:\n- name: app\n  newName: reg.example.org/new\n", "2:unknown"},
		{"legacy", "imageTags:\n- name: app\n  newTag: stable\n", "2:tag"},
		{"repeat", "images:\n- name: app\n  newTag: tag\n- name: app\n  digest: " + digest + "\n", "2:tag 4:digest"},
		{"inline", "images: [{name: a, newTag: v1}, {name: b, digest: " + digest + "}]\n", "1:tag 1:digest"},
		{"same owner", "images: [{name: app, newTag: v1}, {name: app, digest: " + digest + "}]\n", "1:unknown 1:unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const file = "kustomization.yaml"
			res, err := reader.Extract(context.Background(), lang.File{Path: file, Src: []byte(tc.src)})
			if err != nil || res.Dialect != "kustomize" || res.Incomplete {
				t.Fatalf("incomplete %q: %v", res.Dialect, err)
			}
			var got []string
			for _, input := range view.Inventory([]view.FileResult{{Path: file, Result: res}}) {
				if input.Kind != view.InputImage || input.Reference != "" || input.Registry != "" || input.Repository != "" || input.Constraint != "" || input.Source.Entity == "" || input.Source.Path != file {
					t.Errorf("unexpected input %+v", input)
				}
				got = append(got, strconv.Itoa(input.Source.Line)+":"+input.PinClass)
			}
			if strings.Join(got, " ") != tc.want {
				t.Errorf("pins %v, want %s", got, tc.want)
			}
			for _, fact := range res.Facts {
				if strings.HasSuffix(fact.Key, ".pin_class") && fact.Value != "digest" && fact.Value != "tag" && fact.Value != "unknown" {
					t.Errorf("unbounded pin: %+v", fact)
				}
			}
		})
	}
}
