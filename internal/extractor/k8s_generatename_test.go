package extractor

import (
	"slices"
	"testing"
)

// B25: kubectl create accepts metadata.generateName with no name, so the
// object runs its image and reads its references. A door that cannot key the
// object must not report the file complete.
func TestK8sDoorGenerateNameOnlyIsIncomplete(t *testing.T) {
	source := []byte(`apiVersion: v1
kind: Pod
metadata:
  generateName: web-
spec:
  containers:
  - name: app
    image: example.com/app:1
    envFrom:
    - configMapRef: {name: settings}
`)
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "pod.yaml", source)
	if err != nil {
		t.Fatal(err)
	}
	if out.Incomplete == "" {
		t.Errorf("generateName-only Pod read complete; unresolved %+v", out.Unresolved)
	}
	want := DocUnresolved{Edge: "k8s.document", Raw: "Pod/", Reason: "unsupported-source-shape", Line: 1}
	if !slices.Contains(out.Unresolved, want) {
		t.Errorf("missing disclosure %+v in %+v", want, out.Unresolved)
	}
}

// B25: a List item the door cannot key is disclosed, not silently skipped.
func TestK8sDoorUnkeyedListItemIsIncomplete(t *testing.T) {
	source := []byte(`apiVersion: v1
kind: List
items:
- apiVersion: v1
  kind: ConfigMap
  metadata: {name: kept}
- apiVersion: v1
  kind: Pod
  metadata: {generateName: web-}
  spec:
    containers:
    - {name: app, image: example.com/app:1}
`)
	out, err := NewK8sExtractor().ExtractDoorDoc("test", "list.yaml", source)
	if err != nil {
		t.Fatal(err)
	}
	if out.Incomplete == "" {
		t.Errorf("unkeyed list item read complete; unresolved %+v", out.Unresolved)
	}
	want := DocUnresolved{Edge: "k8s.document", Raw: "Pod/", Reason: "unsupported-source-shape", Line: 7}
	if !slices.Contains(out.Unresolved, want) {
		t.Errorf("missing disclosure %+v in %+v", want, out.Unresolved)
	}
}
