package extractor

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestK8sDoorDisclosesSkippedDocumentsAndValues(t *testing.T) {
	source, err := os.ReadFile("dialects/kubernetes/testdata/lx21/disclosures.yaml")
	if err != nil {
		t.Fatal(err)
	}
	x := NewK8sExtractor()
	got, err := x.ExtractDoorDoc("test", "deployment.yaml", source)
	if err != nil || got.Incomplete == "" {
		t.Fatalf("Kubernetes read incompleteness = %q, %v", got.Incomplete, err)
	}
	want := []DocUnresolved{
		{From: "Deployment/sandbox/plain", Edge: "k8s.value.replicas", Reason: "expression", Line: 7},
		{From: "Deployment/sandbox/plain", Edge: "k8s.value.containers.api.resources.requests.memory", Reason: "expression", Line: 18},
		{Edge: "k8s.document", Raw: "Service/", Reason: "templated", Line: 28},
		{Edge: "k8s.document", Reason: "undecodable", Line: 33},
	}
	for _, declaration := range want {
		if !slices.Contains(got.Unresolved, declaration) {
			t.Errorf("missing disclosure %+v", declaration)
		}
	}
	identities := []DocFact{
		{Entity: "Deployment/sandbox/plain", Key: "k8s.object.group", Value: "apps", Line: 1},
		{Entity: "Deployment/sandbox/plain", Key: "k8s.object.version", Value: "v1", Line: 1},
		{Entity: "Deployment/sandbox/plain", Key: "k8s.object.kind", Value: "Deployment", Line: 2},
		{Entity: "Service/sandbox/well-formed", Key: "k8s.object.namespace", Value: "sandbox", Line: 41},
		{Entity: "Service/sandbox/well-formed", Key: "k8s.object.name", Value: "well-formed", Line: 40},
	}
	for _, identity := range identities {
		if !slices.Contains(got.Facts, identity) {
			t.Errorf("missing identity %+v", identity)
		}
	}
	raw, err := json.Marshal(got)
	if err != nil || strings.Contains(string(raw), "WITHHELD_RESOURCE") ||
		strings.Contains(string(raw), "withheldTemplate") {
		t.Fatal("disclosure returned source text")
	}
}

func TestK8sDoorExpressionDoesNotMarkReadableDocumentIncomplete(t *testing.T) {
	source := []byte("apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: demo\nspec:\n  replicas: ${REPLICAS}\n")
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "deployment.yaml", source)
	if err != nil || out.Incomplete != "" {
		t.Fatalf("readable document was incomplete: %q, %v", out.Incomplete, err)
	}
	want := DocUnresolved{From: "Deployment/demo", Edge: "k8s.value.replicas", Reason: "expression", Line: 6}
	if !slices.Contains(out.Unresolved, want) || !slices.Contains(out.Notes, "expression at line 6") {
		t.Fatal("discarded expression lacks a disclosure and note")
	}
}

func TestK8sDoorNotesKeepContainerNameInTypedDisclosure(t *testing.T) {
	source := []byte(`apiVersion: v1
kind: Pod
metadata: {name: demo}
spec:
  containers:
  - name: canary-marker
    resources:
      requests:
        memory: ${WITHHELD_MEMORY}
`)
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "pod.yaml", source)
	want := DocUnresolved{From: "Pod/demo", Edge: "k8s.value.containers.canary-marker.resources.requests.memory",
		Reason: "expression", Line: 9}
	if err != nil || !slices.Contains(out.Unresolved, want) ||
		!slices.Equal(out.Notes, []string{"expression at line 9"}) {
		t.Fatalf("expression disclosure and note: %+v, %q, %v", out.Unresolved, out.Notes, err)
	}
}

func TestK8sDoorKeepsServiceSelectorAfterMalformedSibling(t *testing.T) {
	source := []byte(`apiVersion: v1
kind: ConfigMap
metadata: {name: [
---
apiVersion: v1
kind: Service
metadata: {namespace: demo, name: peer}
spec:
  selector:
    app: worker
`)
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "mixed.yaml", source)
	if err != nil || out.Incomplete == "" {
		t.Fatalf("expected partial manifest read: %q, %v", out.Incomplete, err)
	}
	if !slices.ContainsFunc(out.CrossFile, func(ref DocCrossFileRef) bool {
		return ref.Edge == "selects" && ref.From == "Service/demo/peer" &&
			ref.Line == 9 && ref.Target == "app=worker"
	}) {
		t.Fatalf("selector in accepted document missing from %+v", out.CrossFile)
	}
}

func TestK8sDoorKeepsLiteralDocumentMarkerInsideService(t *testing.T) {
	source := []byte(`apiVersion: v1
kind: Service
metadata:
  name: retained
  annotations:
    example.invalid/comment: |
      first line
      ---
      last line
spec:
  selector:
    app: worker
`)
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "service.yaml", source)
	if err != nil || len(out.Unresolved) != 0 {
		t.Fatalf("valid block scalar split the Service: %+v, %v", out.Unresolved, err)
	}
	if !slices.ContainsFunc(out.CrossFile, func(ref DocCrossFileRef) bool {
		return ref.Edge == "selects" && ref.From == "Service/retained" &&
			ref.Line == 11 && ref.Target == "app=worker"
	}) {
		t.Fatalf("selector after the literal marker is missing: %+v", out.CrossFile)
	}
}

func TestK8sDoorRetainsTagDirectiveWithFollowingDocument(t *testing.T) {
	const source = `apiVersion: v1
kind: Pod
metadata: {name: prior}
...
%TAG !k! tag:yaml.org,2002:
--- !k!map
apiVersion: v1
kind: Service
metadata:
  name: retained
spec:
  selector:
    app: worker
`
	for _, tc := range []struct{ name, text string }{
		{"LF", source},
		{"CRLF", strings.ReplaceAll(source, "\n", "\r\n")},
		{"CR", strings.ReplaceAll(source, "\n", "\r")},
		{"mixed", strings.Replace(source, "...\n%TAG", "...\r%TAG", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := NewK8sExtractor().ExtractDoorDoc("test", "service.yaml", []byte(tc.text))
			if err != nil || out.Incomplete != "" {
				t.Fatalf("tag-directive manifest is incomplete: %q, %v", out.Incomplete, err)
			}
			if !slices.ContainsFunc(out.CrossFile, func(ref DocCrossFileRef) bool {
				return ref.Edge == "selects" && ref.From == "Service/retained" &&
					ref.Line == 12 && ref.Target == "app=worker"
			}) {
				t.Fatalf("selector in tagged document is missing: %+v", out.CrossFile)
			}
		})
	}
}

func TestK8sDoorEmitsG3DeclaredReferenceFamilies(t *testing.T) {
	source, err := os.ReadFile("dialects/kubernetes/testdata/lx21/links.yaml")
	if err != nil {
		t.Fatal(err)
	}
	got, err := NewK8sExtractor().ExtractDoorDoc("test", "manifest.yaml", source)
	if err != nil || got.Incomplete != "" {
		t.Fatalf("Kubernetes graph fixture: %q (%v)", got.Incomplete, err)
	}
	for _, want := range []struct {
		edge, target, strategy string
	}{
		{"network-policy-pod-selector", `{"matchLabels":{"app":"server"}}`, "label-selector"},
		{"network-policy-ingress-pod-selector", `{"matchExpressions":[{"key":"role","operator":"In","values":["client"]}]}`, "label-selector"},
		{"network-policy-ingress-namespace-selector", "{}", "label-selector"},
		{"disruption-budget-selector", `{"matchLabels":{"app":"server"}}`, "label-selector"},
		{"autoscaler-target", "StatefulSet/demo/server", "entity-name"},
		{"statefulset-service", "Service/demo/peer", "entity-name"},
		{"persistent-volume-claim", "PersistentVolumeClaim/demo/persistent-data", "entity-name"},
		{"role-ref", "Role/demo/app-reader", "entity-name"},
		{"subject-serviceaccount", "ServiceAccount/demo/app", "entity-name"},
		{"subject-group", "Group/operators", "entity-name"},
	} {
		if !slices.ContainsFunc(got.CrossFile, func(ref DocCrossFileRef) bool {
			return ref.Edge == want.edge && ref.Target == want.target && ref.Strategy == want.strategy && ref.Line > 0
		}) {
			t.Errorf("missing line-bearing declaration %+v", want)
		}
	}
	for _, want := range []string{"k8s.reference.spec.scaleTargetRef", "k8s.reference.spec.template.spec.volumes.0.persistentVolumeClaim", "k8s.reference.subjects.1"} {
		if !slices.ContainsFunc(got.Facts, func(f DocFact) bool { return f.Key == want && f.Line > 0 }) {
			t.Errorf("missing source field identity %q", want)
		}
	}
}

func TestK8sDoorImagePartsAndValueClasses(t *testing.T) {
	source := []byte(`apiVersion: v1
kind: Pod
metadata: {name: images}
spec:
  initContainers:
  - {name: prepare, image: registry.example.invalid:5000/team/prep:latest}
  containers:
  - {name: main, image: team/api}
  - {name: dynamic, image: '${WITHHELD_IMAGE}'}
`)
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "pod.yaml", source)
	if err != nil || out.Incomplete != "" {
		t.Fatalf("image read: %q (%v)", out.Incomplete, err)
	}
	for _, want := range []DocFact{
		{Entity: "Pod/images", Key: "image.registry", Value: "registry.example.invalid:5000", Line: 6},
		{Entity: "Pod/images", Key: "image.tag", Value: "latest", Line: 6},
		{Entity: "Pod/images", Key: "image.pin_class", Value: "tag", Line: 6},
		{Entity: "Pod/images", Key: "image.repository", Value: "team/api", Line: 8},
		{Entity: "Pod/images", Key: "image.tag", Value: "", Line: 8},
		{Entity: "Pod/images", Key: "image.pin_class", Value: "untagged", Line: 8},
		{Entity: "Pod/images", Key: "image.pin_class", Value: "unknown", Line: 9},
		{Entity: "Pod/images", Key: "image.value_class", Value: "expression", Line: 9},
	} {
		if !slices.Contains(out.Facts, want) {
			t.Errorf("missing image fact %+v", want)
		}
	}
	raw, err := json.Marshal(out)
	if err != nil || strings.Contains(string(raw), "WITHHELD_IMAGE") {
		t.Fatal("image disclosure returned source text")
	}
}

func TestK8sDoorReadsTypedListDeclarationsWithoutChangingIngestion(t *testing.T) {
	source := []byte(`apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBindingList
items:
- apiVersion: rbac.authorization.k8s.io/v1
  kind: RoleBinding
  metadata: {name: access, namespace: sandbox}
  roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: reader}
  subjects:
  - {kind: ServiceAccount, name: app, namespace: sandbox}
`)
	x := NewK8sExtractor()
	out, err := x.ExtractDoorDoc("test", "bindings.yaml", source)
	if err != nil || out.Incomplete != "" {
		t.Fatalf("list read: %q (%v)", out.Incomplete, err)
	}
	if len(out.CrossFile) != 2 || len(out.Nodes) != 1 ||
		!slices.ContainsFunc(out.CrossFile, func(r DocCrossFileRef) bool {
			return r.Edge == "role-ref" && r.From == "RoleBinding/sandbox/access" &&
				r.Target == "Role/sandbox/reader" && r.Line == 7
		}) {
		t.Fatal("typed list's declared binding was not read")
	}
	incumbent, err := x.Extract("test", "bindings.yaml", source)
	if err != nil || len(incumbent) != 0 {
		t.Fatal("door-only list declarations changed the native ingestion route")
	}
}

func TestK8sDoorUsesIncumbentResourceDeclarations(t *testing.T) {
	source := []byte(`apiVersion: v1
kind: Service
metadata: {name: web, namespace: sandbox}
spec:
  selector: {app: web}
---
apiVersion: v1
kind: Pod
metadata: {name: sample, namespace: sandbox}
spec:
  serviceAccountName: app
  volumes:
  - name: configuration
    configMap: {name: settings}
  - name: credential
    secret: {secretName: opaque}
`)
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "objects.yaml", source)
	if err != nil || out.Incomplete != "" {
		t.Fatalf("resource read: %q (%v)", out.Incomplete, err)
	}
	want := []string{"selects", "service_account", "config_map_ref", "secret_ref"}
	for _, edge := range want {
		if !slices.ContainsFunc(out.CrossFile, func(ref DocCrossFileRef) bool {
			return ref.Edge == edge && ref.Line > 0
		}) {
			t.Errorf("door dropped an incumbent declaration: %s", edge)
		}
	}
}

func TestK8sDoorListCanContainLiteralTemplateText(t *testing.T) {
	source := []byte(`apiVersion: v1
kind: List
items:
- apiVersion: v1
  kind: ConfigMap
  metadata: {name: example, namespace: sandbox}
  data:
    configuration: |
      {{ .Panel.Label }}
`)
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "resources.yaml", source)
	if err != nil || out.Incomplete != "" ||
		!slices.ContainsFunc(out.Facts, func(f DocFact) bool {
			return f.Entity == "ConfigMap/sandbox/example" && f.Key == "k8s.object.name" && f.Value == "example"
		}) {
		t.Fatalf("literal template text in a list item's data hid its identity: %q (%v)", out.Incomplete, err)
	}
}

func TestK8sDoorDoesNotLeakTemplatedOwnersIntoLegacyReferences(t *testing.T) {
	source := []byte(`apiVersion: v1
kind: Pod
metadata: {name: '{{ .Values.withheldName }}', namespace: sandbox}
spec:
  serviceAccountName: app
`)
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "pod.yaml", source)
	if err != nil || out.Incomplete == "" {
		t.Fatalf("template read: %q (%v)", out.Incomplete, err)
	}
	raw, err := json.Marshal(out)
	if err != nil || strings.Contains(string(raw), "withheldName") || len(out.CrossFile) != 0 {
		t.Fatal("legacy declarations exposed the templated owner")
	}
}

func TestK8sMultilineNamedReferencePointsToWrittenName(t *testing.T) {
	source := []byte(`apiVersion: autoscaling/v2
kind: HorizontalPodAutoscaler
metadata: {name: sample, namespace: sandbox}
spec:
  scaleTargetRef:
    apiVersion: apps/v1
    kind: Deployment
    name: target
`)
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "autoscale.yaml", source)
	if err != nil || !slices.ContainsFunc(out.CrossFile, func(ref DocCrossFileRef) bool {
		return ref.Edge == "autoscaler-target" && ref.Target == "Deployment/sandbox/target" && ref.Line == 8
	}) {
		t.Fatal("multiline autoscaler reference did not point to the written target name")
	}
}
