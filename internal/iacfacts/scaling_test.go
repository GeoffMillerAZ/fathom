package iacfacts

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

const (
	scalingFixture = "testdata/scaling/bounds.yaml"
	scalingRecord  = "testdata/scaling/bounds.json"
	// scalingDocuments is the number of documents in the fixture, each read as one resource.
	scalingDocuments = 8
)

// scalingPaths are the only fields of the scaling kinds that may print a value.
var scalingPaths = []string{"spec.minReplicas", "spec.maxReplicas", "spec.minAvailable", "spec.maxUnavailable"}

type scalingEntry struct {
	Type   string         `json:"type"`
	Name   string         `json:"name"`
	Bounds map[string]any `json:"bounds"`
}

func readScalingFixture(t *testing.T, values bool) *ResourceSet {
	t.Helper()
	src, err := os.ReadFile(scalingFixture)
	if err != nil {
		t.Fatal(err)
	}
	var opts []Option
	if values {
		opts = append(opts, WithValues())
	}
	set, err := ReadResourceYAML(scalingFixture, src, true, false, opts...)
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Resources) != scalingDocuments || len(set.Dropped) != 0 {
		t.Fatalf("read %d resources and dropped %d, want %d and 0", len(set.Resources), len(set.Dropped), scalingDocuments)
	}
	return set
}

func scalingAttr(r Resource, path string) (Attr, bool) {
	i := slices.IndexFunc(r.Attrs, func(a Attr) bool { return a.Path == path })
	if i < 0 {
		return Attr{}, false
	}
	return r.Attrs[i], true
}

func TestKubernetesScalingRule(t *testing.T) {
	disclosed := readScalingFixture(t, true)
	byName := map[string]Resource{}
	for _, r := range disclosed.Resources {
		byName[r.Type+"/"+r.Name] = r
	}
	want := map[string]map[string]any{
		"autoscaling/v2/HorizontalPodAutoscaler/api":       {"spec.minReplicas": int64(2), "spec.maxReplicas": int64(10)},
		"autoscaling/v2/HorizontalPodAutoscaler/worker":    {"spec.maxReplicas": int64(5)},
		"autoscaling/v1/HorizontalPodAutoscaler/web":       {"spec.minReplicas": int64(1), "spec.maxReplicas": int64(4)},
		"policy/v1/PodDisruptionBudget/api":                {"spec.minAvailable": "50%"},
		"policy/v1/PodDisruptionBudget/queue":              {"spec.maxUnavailable": int64(1)},
		"autoscaling/v2/HorizontalPodAutoscaler/templated": {"spec.maxReplicas": int64(8)},
	}
	for key, bounds := range want {
		r, ok := byName[key]
		if !ok {
			t.Fatalf("no resource %s", key)
		}
		for path, value := range bounds {
			a, ok := scalingAttr(r, path)
			if !ok || a.Value != value {
				t.Errorf("%s %s: value %v, want %v", key, path, a.Value, value)
			}
		}
	}
	templated, _ := scalingAttr(byName["autoscaling/v2/HorizontalPodAutoscaler/templated"], "spec.minReplicas")
	if templated.Class != ClassExpression || templated.Value != nil {
		t.Errorf("templated minReplicas: class %s value %v, want expression with no value", templated.Class, templated.Value)
	}
	if _, ok := scalingAttr(byName["autoscaling/v2/HorizontalPodAutoscaler/api"], "spec.minReplicas"); !ok {
		t.Errorf("minReplicas attribute is absent")
	}
	if _, ok := scalingAttr(byName["autoscaling/v2/HorizontalPodAutoscaler/worker"], "spec.minReplicas"); ok {
		t.Errorf("omitted minReplicas has an attribute")
	}
	for _, key := range []string{"autoscaling/v2beta2/HorizontalPodAutoscaler/legacy", "policy/v1beta1/PodDisruptionBudget/beta"} {
		for _, r := range disclosed.Resources {
			if r.Type+"/"+r.Name != key {
				continue
			}
			for _, a := range r.Attrs {
				if a.Value != nil && a.Path != "metadata.name" && a.Path != "apiVersion" && a.Path != "kind" {
					t.Errorf("%s: withheld beta value at %s", key, a.Path)
				}
			}
		}
	}
	for _, r := range disclosed.Resources {
		for _, a := range r.Attrs {
			if a.Value == nil {
				continue
			}
			if a.Path == "metadata.name" || a.Path == "apiVersion" || a.Path == "kind" || slices.Contains(scalingPaths, a.Path) {
				continue
			}
			if r.Type != "autoscaling/v2beta2/HorizontalPodAutoscaler" && r.Type != "policy/v1beta1/PodDisruptionBudget" {
				t.Errorf("%s/%s: value at %s outside the four bounds", r.Type, r.Name, a.Path)
			}
		}
	}
	ordinary := readScalingFixture(t, false)
	for _, r := range ordinary.Resources {
		for _, a := range r.Attrs {
			if a.Value != nil {
				t.Fatalf("%s/%s: value at %s without WithValues", r.Type, r.Name, a.Path)
			}
		}
	}
}

func TestScalingBoundsAgreeWithDecoder(t *testing.T) {
	raw, err := os.ReadFile(scalingRecord)
	if err != nil {
		t.Fatal(err)
	}
	var record []scalingEntry
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	decoded := map[string]map[string]any{}
	for _, e := range record {
		decoded[e.Type+"/"+e.Name] = e.Bounds
	}
	set := readScalingFixture(t, true)
	for _, r := range set.Resources {
		bounds := decoded[r.Type+"/"+r.Name]
		for _, path := range scalingPaths {
			a, ok := scalingAttr(r, path)
			want, held := bounds[path]
			if held {
				if !ok {
					t.Errorf("%s/%s: %s missing from the read", r.Type, r.Name, path)
					continue
				}
				got, err := json.Marshal(a.Value)
				wantJSON, _ := json.Marshal(want)
				if err != nil || string(got) != string(wantJSON) {
					t.Errorf("%s/%s: %s is %s, decoder reads %s", r.Type, r.Name, path, got, wantJSON)
				}
				continue
			}
			if ok && a.Value != nil {
				t.Errorf("%s/%s: %s printed a value the decoder does not read", r.Type, r.Name, path)
			}
		}
	}
}
