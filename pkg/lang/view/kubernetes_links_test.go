package view

import (
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestKubernetesLinksKeepDeclaredNamespaceAndGVK(t *testing.T) {
	hpa := k8sGraphFile("autoscaler.yaml", "hpa", "HorizontalPodAutoscaler", "team", "api", "autoscaling", "v2",
		k8sGraphFact("k8s.reference.spec.scaleTargetRef", "autoscaler-target", 7),
		k8sGraphFact("k8s.reference.spec.scaleTargetRef.target.apiVersion", "apps/v1", 7),
		k8sGraphFact("k8s.reference.spec.scaleTargetRef.target.kind", "Deployment", 7),
		k8sGraphFact("k8s.reference.spec.scaleTargetRef.target.name", "api", 7),
	)
	intended := k8sGraphFile("api.yaml", "api", "Deployment", "team", "api", "apps", "v1")
	otherGroup := k8sGraphFile("custom.yaml", "custom", "Deployment", "team", "api", "example.invalid", "v1")
	otherScope := k8sGraphFile("other.yaml", "other", "Deployment", "other", "api", "apps", "v1")
	files := []FileResult{hpa, intended, otherGroup, otherScope}
	want := []Link{{
		Family: "kubernetes", Edge: "autoscaler-target", From: LinkEnd{Path: "autoscaler.yaml", Key: "hpa"},
		To: &LinkEnd{Path: "api.yaml", Key: "api"}, Strategy: "entity-name", Line: 7, Status: "linked",
	}}
	if got := Links(files); !reflect.DeepEqual(got, want) {
		t.Fatalf("links = %+v, want %+v", got, want)
	}
	slices.Reverse(files)
	if got := Links(files); !reflect.DeepEqual(got, want) {
		t.Fatalf("reversed links = %+v, want %+v", got, want)
	}
	hpa.Result.Facts = slices.DeleteFunc(hpa.Result.Facts, func(f lang.Fact) bool {
		return f.Key == "k8s.object.namespace"
	})
	want[0].Status, want[0].Reason, want[0].To = "unknown", "needs-render", nil
	if got := Links([]FileResult{hpa, intended}); !reflect.DeepEqual(got, want) {
		t.Fatalf("absent namespace was guessed: %+v", got)
	}
}

func TestKubernetesPolicySelectorsUseNamespaceAndLabels(t *testing.T) {
	policy := k8sGraphFile("policy.yaml", "policy", "NetworkPolicy", "team", "client", "networking.k8s.io", "v1",
		k8sGraphFact("k8s.reference.spec.ingress.0.from.0.podSelector", "network-policy-ingress-pod-selector", 8),
		k8sGraphFact("k8s.reference.spec.ingress.0.from.0.podSelector.matchLabels.role", "client", 8),
		k8sGraphFact("k8s.reference.spec.ingress.0.from.0.namespaceSelector", "network-policy-ingress-namespace-selector", 9),
		k8sGraphFact("k8s.reference.spec.ingress.0.from.0.namespaceSelector.matchLabels.zone", "green", 9),
	)
	pod := k8sGraphFile("pod.yaml", "client", "Pod", "other", "client", "", "v1", k8sGraphFact("k8s.object.labels.role", "client", 4))
	namespace := k8sGraphFile("namespace.yaml", "namespace", "Namespace", "", "other", "", "v1", k8sGraphFact("k8s.object.labels.zone", "green", 4))
	sameNamespace := k8sGraphFile("same.yaml", "same", "Pod", "team", "same", "", "v1", k8sGraphFact("k8s.object.labels.role", "client", 4))
	otherNamespace := k8sGraphFile("team.yaml", "team", "Namespace", "", "team", "", "v1", k8sGraphFact("k8s.object.labels.zone", "red", 4))
	got := Links([]FileResult{policy, sameNamespace, namespace, pod, otherNamespace})
	if len(got) != 2 || got[0].To == nil || got[1].To == nil ||
		got[0].To.Path != pod.Path || got[1].To.Path != namespace.Path {
		t.Fatalf("labels or namespace condition was ignored: %+v", got)
	}
}

func k8sGraphFile(path, entity, kind, namespace, name, group, version string, facts ...lang.Fact) FileResult {
	for key, value := range map[string]string{"kind": kind, "name": name, "group": group, "version": version} {
		facts = append(facts, k8sGraphFact("k8s.object."+key, value, 1))
	}
	if namespace != "" {
		facts = append(facts, k8sGraphFact("k8s.object.namespace", namespace, 2))
	}
	for i := range facts {
		facts[i].Entity = entity
	}
	return FileResult{Path: path, Result: lang.Result{Dialect: "kubernetes", Facts: facts}}
}

func k8sGraphFact(key, value string, line int) lang.Fact {
	return lang.Fact{Key: key, Value: value, Line: line}
}

func TestKubernetesSelectorWithInvalidOperatorArityIsUnknown(t *testing.T) {
	policy := k8sGraphFile("policy.yaml", "policy", "NetworkPolicy", "team", "client", "networking.k8s.io", "v1",
		k8sGraphFact("k8s.reference.spec.podSelector", "network-policy-pod-selector", 4),
		k8sGraphFact("k8s.reference.spec.podSelector.matchExpressions.0.key", "role", 4),
		k8sGraphFact("k8s.reference.spec.podSelector.matchExpressions.0.operator", "NotIn", 4),
	)
	pod := k8sGraphFile("pod.yaml", "pod", "Pod", "team", "pod", "", "v1")
	got := Links([]FileResult{policy, pod})
	if len(got) != 1 || got[0].To != nil || got[0].Status != "unknown" || got[0].Reason != "unreadable" {
		t.Fatalf("invalid label requirement selected a workload: %+v", got)
	}
}

func TestKubernetesSelectorValidatesQualifiedKeys(t *testing.T) {
	pod := k8sGraphFile("pod.yaml", "pod", "Pod", "team", "pod", "", "v1")
	for _, tc := range []struct{ key, status, reason string }{
		{"bad key", "unknown", "unreadable"},
		{"Example.invalid/role", "unknown", "unreadable"},
		{"example.invalid/Role.v1", "linked", ""},
	} {
		policy := k8sGraphFile("policy.yaml", "policy", "NetworkPolicy", "team", "client", "networking.k8s.io", "v1",
			k8sGraphFact("k8s.reference.spec.podSelector", "network-policy-pod-selector", 4),
			k8sGraphFact("k8s.reference.spec.podSelector.matchExpressions.0.key", tc.key, 4),
			k8sGraphFact("k8s.reference.spec.podSelector.matchExpressions.0.operator", "DoesNotExist", 4),
		)
		got := Links([]FileResult{policy, pod})
		if len(got) != 1 || got[0].Status != tc.status || got[0].Reason != tc.reason {
			t.Errorf("selector key %q: %+v", tc.key, got)
		}
	}
}

func TestKubernetesSelectorKeepsFieldDelimitersInsideLabelKeys(t *testing.T) {
	for _, tc := range []struct{ key, status, reason string }{
		{"bad key.target.x", "unknown", "unreadable"},
		{"example.invalid/role.target.x", "linked", ""},
		{"example.invalid/role.unavailable", "linked", ""},
	} {
		policy := k8sGraphFile("service.yaml", "service", "Service", "team", "web", "", "v1",
			k8sGraphFact("k8s.reference.spec.selector", "selects", 4),
			k8sGraphFact("k8s.reference.spec.selector.matchLabels."+tc.key, "web", 4),
		)
		pod := k8sGraphFile("pod.yaml", "pod", "Pod", "team", "web", "", "v1",
			k8sGraphFact("k8s.object.labels."+tc.key, "web", 4),
		)
		unlabeled := k8sGraphFile("unlabeled.yaml", "unlabeled", "Pod", "team", "unlabeled", "", "v1")
		got := Links([]FileResult{policy, pod, unlabeled})
		if len(got) != 1 || got[0].Status != tc.status || got[0].Reason != tc.reason ||
			(tc.status == "linked" && (got[0].To == nil || got[0].To.Path != pod.Path)) {
			t.Errorf("selector key %q: %+v", tc.key, got)
		}
	}
}

func TestKubernetesReferenceDisclosesIncompleteTarget(t *testing.T) {
	statefulSet := k8sGraphFile("statefulset.yaml", "set", "StatefulSet", "team", "set", "apps", "v1",
		k8sGraphFact("k8s.reference.spec.serviceName", "statefulset-service", 6),
		k8sGraphFact("k8s.reference.spec.serviceName.target.name", "peer", 6),
	)
	service := k8sGraphFile("service.yaml", "peer", "Service", "team", "peer", "", "v1")
	service.Result.Incomplete = true
	got := Links([]FileResult{statefulSet, service})
	if len(got) != 1 || got[0].To != nil || got[0].Status != "unknown" || got[0].Reason != "unreadable" {
		t.Fatalf("accepted object in incomplete target file: %+v", got)
	}
}

func TestKubernetesSelectorCountsCopiesItsLabelsDoNotMatch(t *testing.T) {
	service := k8sGraphFile("service.yaml", "svc", "Service", "demo", "web", "", "v1",
		k8sGraphFact("k8s.reference.spec.selector", "selects", 5),
		k8sGraphFact("k8s.reference.spec.selector.matchLabels.app", "web", 5),
	)
	a := k8sGraphFile("a.yaml", "a", "Pod", "demo", "web", "", "v1", k8sGraphFact("k8s.object.labels.app", "web", 4))
	b := k8sGraphFile("b.yaml", "b", "Pod", "demo", "web", "", "v1", k8sGraphFact("k8s.object.labels.app", "api", 4))
	for _, files := range [][]FileResult{{service, a, b}, {b, a, service}} {
		got := Links(files)
		if len(got) != 1 || got[0].To != nil || got[0].Status != "unknown" || got[0].Reason != "ambiguous" {
			t.Fatalf("one of two copies was chosen: %+v", got)
		}
	}
}
