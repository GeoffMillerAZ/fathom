package view_test

import (
	"slices"
	"testing"
)

func TestKubernetesSelectsKeepToTheKindsThatSelect(t *testing.T) {
	pod := "---\napiVersion: v1\nkind: Pod\nmetadata: {name: web, namespace: demo, labels: {app: web}}\n"
	service := "apiVersion: v1\nkind: Service\nmetadata: {name: s, namespace: demo}\nspec:\n  selector: {app: web}\n"
	template := func(api, kind string) string {
		return "---\napiVersion: " + api + "\nkind: " + kind + "\nmetadata: {name: d, namespace: demo}\n" +
			"spec:\n  template:\n    metadata: {labels: {app: web}}\n"
	}
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"core service", service + pod, []string{"linked a.Pod/demo/web"}},
		{"external name", service + "  type: ExternalName\n  externalName: db.example.com\n" + pod, nil},
		{"custom service", "apiVersion: example.com/v1\nkind: Service\nmetadata: {name: s, namespace: demo}\nspec:\n  selector: {app: web}\n" + pod,
			[]string{"unknown not-read"}},
		{"custom workload", service + template("example.com/v1", "Deployment"), []string{"unknown not-read"}},
		{"built-in workload", service + template("apps/v1", "Deployment"), []string{"linked a.Deployment/demo/d"}},
		{"argo rollout", service + template("argoproj.io/v1alpha1", "Rollout"), []string{"linked a.Rollout/demo/d"}},
		{"custom beside a pod", service + template("example.com/v1", "Widget") + pod,
			[]string{"linked a.Pod/demo/web", "unknown not-read"}},
	} {
		var got []string
		for _, row := range k8sReadLinks(t, map[string]string{"a.yaml": tc.src}) {
			if row.Edge != "selects" {
				continue
			}
			to := row.Reason
			if row.To != nil {
				to = row.To.Key
			}
			got = append(got, row.Status+" "+to)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
