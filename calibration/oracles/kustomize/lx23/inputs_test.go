package main

import (
	"testing"

	"sigs.k8s.io/kustomize/api/types"
)

func TestWrittenInputs(t *testing.T) {
	src := []byte("images:\n- name: a\n  newTag: v1\nimageTags: [{name: a, tagSuffix: -dev}]\npatches:\n- path: https://example.invalid/patch.yaml\nhelmCharts:\n- name: app\n")
	var k types.Kustomization
	if err := k.Unmarshal(src); err != nil {
		t.Fatal(err)
	}
	rows := writtenInputs(src, k)
	if len(rows) != 4 {
		t.Fatalf("got %d rows", len(rows))
	}
	want := map[string]int{"images": 2, "imageTags": 4, "patches": 6, "helmCharts": 8}
	for _, r := range rows {
		if want[r.Field] != r.Line {
			t.Errorf("%s at %d", r.Field, r.Line)
		}
		delete(want, r.Field)
		if r.Field == "images" && r.Image.NewTag != "v1" || r.Field == "imageTags" && r.Image.TagSuffix != "-dev" || r.Field == "patches" && !r.Remote || r.Field == "helmCharts" && r.Chart != "app" {
			t.Errorf("lost input: %s", r.Field)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing: %v", want)
	}
}

func TestWrittenInputDenominator(t *testing.T) {
	src := []byte("helmCharts: [{}]\nresources:\n- deploy@git.example.com:org/repo//base\n- patch@v2/base.yaml\npatches:\n- target: {kind: Deployment}\n  path: https://example.invalid/p\n- patch: |-\n    data: {}\n")
	var k types.Kustomization
	if err := k.Unmarshal(src); err != nil {
		t.Fatal(err)
	}
	got := writtenInputs(src, k)
	if len(got) != 3 || got[0].Field != "helmCharts" || got[1].Line != 3 || !got[1].Remote || got[2].Line != 7 || !got[2].Remote {
		t.Errorf("expected three rows including unnamed chart and both remote files, got %+v", got)
	}
}
