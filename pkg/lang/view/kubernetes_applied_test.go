package view_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const appliedService = `apiVersion: v1
kind: Service
metadata: {name: web}
spec:
  selector: {app: web}
`

const appliedWorkload = `apiVersion: apps/v1
kind: Deployment
metadata: {name: web}
spec:
  selector: {matchLabels: {app: web}}
  template:
    metadata: {labels: {app: web}}
    spec:
      serviceAccountName: web
      containers:
        - name: web
          image: web
          envFrom:
            - configMapRef: {name: web}
            - secretRef: {name: web}
`

const appliedTargets = `apiVersion: v1
kind: ServiceAccount
metadata: {name: web}
---
apiVersion: v1
kind: ConfigMap
metadata: {name: web}
---
apiVersion: v1
kind: Secret
metadata: {name: web}
`

var appliedEdges = []string{"selects", "service_account", "config_map_ref", "secret_ref"}

// appliedRows maps each joined edge of the Service and the workload to its
// status, then its reason or its target path.
func appliedRows(t *testing.T, files map[string]string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, row := range k8sReadLinks(t, files) {
		if row.Family != "kubernetes" {
			continue
		}
		got := row.Status + " " + row.Reason
		if row.To != nil {
			got = row.Status + " " + row.Strategy + " " + row.To.Path
		}
		if before, found := out[row.Edge]; found {
			got = before + "; " + got
		}
		out[row.Edge] = got
	}
	return out
}

func appliedSplit(kustomizations map[string]string) map[string]string {
	files := map[string]string{"svc.yaml": appliedService, "web.yaml": appliedWorkload, "targets.yaml": appliedTargets}
	for name, src := range kustomizations {
		files[name] = src
	}
	return files
}

func TestKubernetesAppliedTogether(t *testing.T) {
	all := "resources: [svc.yaml, web.yaml, targets.yaml]\n"
	joined := func(selected, targets string) map[string]string {
		return map[string]string{
			"selects":         "candidate applied-together " + selected,
			"service_account": "candidate applied-together " + targets,
			"config_map_ref":  "candidate applied-together " + targets,
			"secret_ref":      "candidate applied-together " + targets,
		}
	}
	unknown := map[string]string{}
	for _, edge := range appliedEdges {
		unknown[edge] = "unknown needs-render"
	}
	based := map[string]string{
		"app/kustomization.yaml":      "namespace: team\nresources: [base, svc.yaml]\n",
		"app/svc.yaml":                appliedService,
		"app/base/kustomization.yaml": "resources: [web.yaml, targets.yaml]\n",
		"app/base/web.yaml":           appliedWorkload,
		"app/base/targets.yaml":       appliedTargets,
	}
	cases := []struct {
		name  string
		files map[string]string
		want  map[string]string
	}{
		{"one file", map[string]string{"all.yaml": appliedService + "---\n" + appliedWorkload + "---\n" + appliedTargets}, joined("all.yaml", "all.yaml")},
		{"one kustomization", appliedSplit(map[string]string{"kustomization.yaml": all}), joined("web.yaml", "targets.yaml")},
		{"through a local base", based, joined("app/base/web.yaml", "app/base/targets.yaml")},
		{"no kustomization", appliedSplit(nil), unknown},
		{"two kustomizations", map[string]string{
			"a/kustomization.yaml": "resources: [svc.yaml, web.yaml]\n",
			"a/svc.yaml":           appliedService,
			"a/web.yaml":           "apiVersion: v1\nkind: Pod\nmetadata: {name: other}\n",
			"b/kustomization.yaml": "resources: [web.yaml]\n",
			"b/web.yaml":           appliedWorkload,
		}, map[string]string{
			"selects": "unknown needs-render", "service_account": "unknown needs-render",
			"config_map_ref": "unknown needs-render", "secret_ref": "unknown needs-render",
		}},
	}
	// Each field names what exists, so only the field itself can refuse the join.
	for _, field := range []string{
		"patches: [{patch: '[]', target: {kind: Service}}]",
		"patchesStrategicMerge: [merge.yaml]",
		"patchesJson6902: [{path: ops.yaml, target: {kind: Service, name: web, version: v1}}]",
		"replacements: [{path: replace.yaml}]",
		"labels: [{pairs: {tier: web}}]",
		"commonLabels: {tier: web}",
		"components: [part]",
		"namePrefix: a-",
		"nameSuffix: -a",
		"transformers: [plugin.yaml]",
		"generators: [plugin.yaml]",
	} {
		name, _, _ := strings.Cut(field, ":")
		files := appliedSplit(map[string]string{"kustomization.yaml": all + field + "\n"})
		files["merge.yaml"] = "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: other}\n"
		files["ops.yaml"] = "- {op: add, path: /metadata/annotations, value: {}}\n"
		files["replace.yaml"] = "source: {kind: Deployment, name: web}\ntargets: [{select: {kind: Service}, fieldPaths: [metadata.name]}]\n"
		files["part/kustomization.yaml"] = "apiVersion: kustomize.config.k8s.io/v1alpha1\nkind: Component\n"
		files["plugin.yaml"] = "apiVersion: builtin\nkind: LabelTransformer\nmetadata: {name: plugin}\n"
		cases = append(cases, struct {
			name  string
			files map[string]string
			want  map[string]string
		}{name, files, unknown})
	}
	// A namespace set over one side alone parts the two.
	cases = append(cases, struct {
		name  string
		files map[string]string
		want  map[string]string
	}{"a namespace over one side", map[string]string{
		"kustomization.yaml":   "resources: [a, b]\n",
		"a/kustomization.yaml": "namespace: team\nresources: [svc.yaml]\n",
		"a/svc.yaml":           appliedService,
		"b/kustomization.yaml": "resources: [web.yaml, targets.yaml]\n",
		"b/web.yaml":           appliedWorkload,
		"b/targets.yaml":       appliedTargets,
	}, map[string]string{
		"selects":         "unknown needs-render",
		"service_account": "candidate applied-together b/targets.yaml",
		"config_map_ref":  "candidate applied-together b/targets.yaml",
		"secret_ref":      "candidate applied-together b/targets.yaml",
	}})
	for _, tc := range cases {
		got := appliedRows(t, tc.files)
		for _, edge := range appliedEdges {
			if got[edge] != tc.want[edge] {
				t.Errorf("%s: %s = %q, want %q", tc.name, edge, got[edge], tc.want[edge])
			}
		}
	}

	t.Run("two matches", func(t *testing.T) {
		files := appliedSplit(map[string]string{"kustomization.yaml": "resources: [svc.yaml, web.yaml, targets.yaml, again.yaml]\n"})
		files["again.yaml"] = appliedTargets
		got := appliedRows(t, files)
		for _, edge := range appliedEdges[1:] {
			if got[edge] != "unknown ambiguous" {
				t.Errorf("%s = %q", edge, got[edge])
			}
		}
	})

	t.Run("a written namespace on one side", func(t *testing.T) {
		got := appliedRows(t, map[string]string{"all.yaml": strings.Replace(appliedService, "name: web", "name: web, namespace: team", 1) + "---\n" + appliedWorkload})
		if got["selects"] != "unknown needs-render" {
			t.Errorf("selects = %q", got["selects"])
		}
	})

	t.Run("dangling selectors", func(t *testing.T) {
		files := map[string]string{}
		var members []string
		for i := range 20 {
			name := "svc" + strconv.Itoa(i) + ".yaml"
			members = append(members, name)
			files[name] = strings.Replace(appliedService, "app: web", "app: gone"+strconv.Itoa(i), 1) + "---\n" + appliedWorkload
		}
		files["kustomization.yaml"] = "resources: [" + strings.Join(members, ", ") + "]\n"
		var rows []view.Link
		for _, row := range k8sReadLinks(t, files) {
			if row.Edge == "selects" {
				rows = append(rows, row)
			}
		}
		if len(rows) != 20 {
			t.Fatalf("rows = %d", len(rows))
		}
		for _, row := range rows {
			if row.Status != "unknown" || row.Reason != "needs-render" || row.To != nil {
				t.Errorf("%+v", row)
			}
		}
	})
}
