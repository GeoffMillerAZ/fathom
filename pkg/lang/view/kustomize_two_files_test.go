package view_test

import (
	"slices"
	"testing"
)

func TestKustomizeTwoFilesInOneDirectoryLinkNothing(t *testing.T) {
	var got []string
	for _, row := range k8sReadLinks(t, map[string]string{
		"d/kustomization.yaml": "resources: [q.yaml]\n",
		"d/kustomization.yml":  "resources: [q.yaml]\n",
		"d/q.yaml":             "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: a}\n",
		"e/kustomization.yaml": "resources: [q.yaml]\n",
		"e/q.yaml":             "apiVersion: v1\nkind: ConfigMap\nmetadata: {name: a}\n",
	}) {
		if row.Family != "kustomize" {
			continue
		}
		to := row.Reason
		if row.To != nil {
			to = row.To.Path
		}
		got = append(got, row.From.Path+" "+row.Status+" "+to)
	}
	slices.Sort(got)
	want := []string{"d/kustomization.yaml unknown ambiguous", "d/kustomization.yml unknown ambiguous", "e/kustomization.yaml linked e/q.yaml"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}
