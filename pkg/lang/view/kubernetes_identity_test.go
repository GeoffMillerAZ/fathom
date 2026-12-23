package view_test

import (
	"slices"
	"testing"
)

func TestKubernetesSelectsOneDeclarationPerIdentity(t *testing.T) {
	service := "apiVersion: v1\nkind: Service\nmetadata: {name: web, namespace: demo}\nspec:\n  selector: {app: web}\n"
	pod := func(name string) string {
		return "---\napiVersion: v1\nkind: Pod\nmetadata: {name: " + name + ", namespace: demo, labels: {app: web}}\n"
	}
	rows := func(files map[string]string) []string {
		var got []string
		for _, row := range k8sReadLinks(t, files) {
			to := row.Reason
			if row.To != nil {
				to = row.To.Path + " " + row.To.Key
			}
			got = append(got, row.From.Path+" "+row.Status+" "+to)
		}
		slices.Sort(got)
		return got
	}
	both := service + pod("web")
	got := rows(map[string]string{"a.yaml": both, "b.yaml": both})
	if want := []string{"a.yaml unknown ambiguous", "b.yaml unknown ambiguous"}; !slices.Equal(got, want) {
		t.Errorf("two copies: %q", got)
	}
	got = rows(map[string]string{"a.yaml": both, "b.yaml": pod("web"), "c.yaml": pod("other")})
	if want := []string{"a.yaml linked c.yaml c.Pod/demo/other", "a.yaml unknown ambiguous"}; !slices.Equal(got, want) {
		t.Errorf("a single match beside two copies: %q", got)
	}
}
