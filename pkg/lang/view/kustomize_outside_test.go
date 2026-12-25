package view_test

import (
	"slices"
	"testing"
)

func TestKustomizeFileOutsideTheDirectoryIsNotLinked(t *testing.T) {
	object := "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: a}\n"
	var got []string
	for _, row := range k8sReadLinks(t, map[string]string{
		"app/kustomization.yaml":  "resources:\n- ../other/o.yaml\n- in/o.yaml\n- ../base\n",
		"app/in/o.yaml":           object,
		"other/o.yaml":            object,
		"base/kustomization.yaml": "resources: [o.yaml]\n",
		"base/o.yaml":             object,
	}) {
		if row.Family != "kustomize" || row.From.Path != "app/kustomization.yaml" {
			continue
		}
		to := row.Reason
		if row.To != nil {
			to = row.To.Path
		}
		got = append(got, row.Status+" "+to)
	}
	slices.Sort(got)
	want := []string{"linked app/in/o.yaml", "linked base/kustomization.yaml", "unknown outside-tree"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}
