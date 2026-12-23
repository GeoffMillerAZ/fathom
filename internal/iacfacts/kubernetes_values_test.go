package iacfacts

import (
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestKubernetesValueDisclosureTable(t *testing.T) {
	type family struct{ version, kind, prefix string }
	families := map[string]family{
		"resource":   {"v1", "Pod", ""},
		"metadata":   {"v1", "Pod", "metadata."},
		"scale":      {"apps/v1", "Deployment", "spec."},
		"selector":   {"apps/v1", "Deployment", "spec.selector."},
		"pod":        {"v1", "Pod", "spec."},
		"container":  {"v1", "Pod", "spec.containers[*]."},
		"service":    {"v1", "Service", "spec."},
		"role":       {"rbac.authorization.k8s.io/v1", "Role", ""},
		"ingress":    {"networking.k8s.io/v1", "Ingress", "spec."},
		"autoscaler": {"autoscaling/v2", "HorizontalPodAutoscaler", "spec."},
		"disruption": {"policy/v1", "PodDisruptionBudget", "spec."},
	}
	for key, rule := range kubernetesValues {
		t.Run(key.scope+"/"+key.path, func(t *testing.T) {
			f := families[key.scope]
			if f.kind == "" {
				t.Fatalf("unproved scope %q", key.scope)
			}
			path := f.prefix + strings.ReplaceAll(key.path, ".*", ".proof-key")
			var value any = "sample-value"
			switch rule.kind {
			case kubeBool:
				value = true
			case kubeInt, kubeIntOrString:
				value = int64(234)
			case kubeQuantity:
				value = "250m"
			case kubeEnum:
				value = strings.Fields(rule.values)[0]
			case kubeImage:
				value = "registry.example/team/worker:tag"
			}
			doc := map[string]any{"apiVersion": f.version, "kind": f.kind, "metadata": map[string]any{"name": "example"}}
			switch path {
			case "apiVersion":
				value = f.version
			case "kind":
				value = f.kind
			}
			kubeProofWrite(doc, strings.Split(path, "."), value)
			source, err := yaml.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			ordinary, err := ReadResourceYAML("attribute.yaml", source, true, false)
			if err != nil || len(ordinary.Resources) != 1 {
				t.Fatalf("ordinary scope did not route: %v", err)
			}
			disclosed, err := ReadResourceYAML("attribute.yaml", source, true, false, WithValues())
			if err != nil || len(disclosed.Resources) != 1 {
				t.Fatalf("value scope did not route: %v", err)
			}
			want := value
			if rule.kind == kubeImage {
				path += ".repository"
				want = "team/worker"
			}
			i := slices.IndexFunc(disclosed.Resources[0].Attrs, func(a Attr) bool { return a.Path == path })
			if i < 0 || disclosed.Resources[0].Attrs[i].Value != want ||
				ordinary.Resources[0].Attrs[i].Path != path || ordinary.Resources[0].Attrs[i].Value != nil {
				t.Errorf("wrong disclosure of %s for %s/%s", path, f.version, f.kind)
			}
		})
	}
}

func kubeProofWrite(doc map[string]any, path []string, value any) {
	field, item := strings.CutSuffix(path[0], "[*]")
	switch {
	case len(path) == 1 && item:
		doc[field] = []any{value}
	case len(path) == 1:
		doc[field] = value
	default:
		child, ok := doc[field].(map[string]any)
		if !ok || item {
			child = map[string]any{}
		}
		if item {
			doc[field] = []any{child}
		} else {
			doc[field] = child
		}
		kubeProofWrite(child, path[1:], value)
	}
}
