package lang_test

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestKustomizeSourceDeclarations(t *testing.T) {
	src, err := os.ReadFile("testdata/lx23/kustomization.yaml")
	if err != nil {
		t.Fatal(err)
	}
	res := extract(t, newReader(t), "overlay/kustomization.yaml", string(src))
	if res.Dialect != "kustomize" || res.Incomplete {
		t.Fatalf("Kustomize read: %+v", res)
	}
	type golden struct {
		Facts    []lang.Fact       `json:"facts"`
		Unknowns []lang.Unresolved `json:"unknowns"`
	}
	got := golden{Facts: res.Facts, Unknowns: []lang.Unresolved{}}
	for _, u := range res.Unresolved {
		if strings.HasPrefix(u.Edge, "kustomize.") {
			got.Unknowns = append(got.Unknowns, u)
		}
	}
	data, err := os.ReadFile("testdata/lx23/facts.json")
	if err != nil {
		t.Fatal(err)
	}
	var want golden
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		encoded, _ := json.MarshalIndent(got, "", "  ")
		t.Errorf("source declaration golden mismatch:\n%s", encoded)
	}
	data, err = json.Marshal(res)
	if err != nil || strings.Contains(string(data), "withheld-inline-patch") ||
		strings.Contains(string(data), "withheld-replacement-value") {
		t.Fatal("Kustomize fact evidence exposed undeclared value content")
	}
}

func TestKustomizeInlineStrategicPatchWithholdsBody(t *testing.T) {
	const body = `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
patchesStrategicMerge:
- |-
  apiVersion: v1
  kind: Secret
  metadata:
    name: fixture-secret
  stringData:
    password: withheld-strategic-patch-payload
- "stringData: withheld-strategic-patch-payload"
`
	got := extract(t, newReader(t), "overlay/kustomization.yaml", body)
	if got.Dialect != "kustomize" || got.Incomplete {
		t.Fatal("inline strategic patch failed to read")
	}
	wire, err := json.Marshal(got)
	if err != nil || strings.Contains(string(wire), "withheld-strategic-patch-payload") {
		t.Fatal("standalone strategic patch projected its inline body")
	}
	for key, want := range map[string]string{
		"kustomize.patchesStrategicMerge.0.target.kind": "Secret",
		"kustomize.patchesStrategicMerge.0.target.name": "fixture-secret",
	} {
		var found bool
		for _, fact := range got.Facts {
			found = found || fact.Key == key && fact.Value == want
		}
		if !found {
			t.Errorf("safe strategic patch identity missing %s", key)
		}
	}
	for _, unknown := range got.Unresolved {
		if unknown.Edge == "kustomize.patchesStrategicMerge.1.target" && unknown.Reason == "needs-render" {
			return
		}
	}
	t.Fatal("single-line strategic patch without identity lacks a disclosure")
}

func TestKustomizeInlineStrategicPatchWithholdsCompactYAML(t *testing.T) {
	const prefix = "apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\npatchesStrategicMerge:\n- "
	const contents = `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"fixture-config"},"data":{"item":"withheld-compact-value"}}`
	reader := newReader(t)
	for _, tc := range []struct {
		name, patch, suffix string
		identity            bool
	}{
		{"bare flow map", contents, "", true},
		{"document marker", "--- " + contents, "", true},
		{"explicit map tag", "!!map " + contents, "", true},
		{"anchor", "&patch " + contents, "", true},
		{"retained first document", "&patch " + contents, "---\nsecond: document\n", true},
		{"malformed next document", "&patch " + contents, "---\n[\n", true},
		{"ambiguous collection", `--- {"kind":"ConfigMap","data":{"item":"withheld-compact-value"}`, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quoted, err := json.Marshal(tc.patch)
			if err != nil {
				t.Fatal(err)
			}
			got := extract(t, reader, "overlay/kustomization.yaml", prefix+string(quoted)+"\n"+tc.suffix)
			if got.Dialect != "kustomize" || got.Incomplete != (tc.suffix != "") {
				t.Fatal("strategic patch declaration failed to read")
			}
			wire, err := json.Marshal(got)
			if err != nil || strings.Contains(string(wire), "withheld-compact-value") {
				t.Fatal("standalone strategic patch projected its inline body")
			}
			facts := map[string]string{}
			for _, fact := range got.Facts {
				facts[fact.Key] = fact.Value
			}
			const key = "kustomize.patchesStrategicMerge.0"
			if _, exposed := facts[key+".path"]; exposed {
				t.Fatal("strategic patch body appeared as a file path")
			}
			if tc.identity {
				if facts[key+".target.kind"] != "ConfigMap" || facts[key+".target.name"] != "fixture-config" ||
					facts[key+".target.version"] != "v1" {
					t.Error("compact strategic patch lost its safe object identity")
				}
				return
			}
			for _, ref := range got.Unresolved {
				if ref.Edge == key+".target" && ref.Reason == "needs-render" && ref.Line == 4 {
					return
				}
			}
			t.Error("ambiguous strategic patch lacks an object-target disclosure")
		})
	}
}

func TestKustomizeMalformedStrategicPatchFieldWithholdsBody(t *testing.T) {
	const prefix = "apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\n"
	const field = `patchesStrategicMerge: '--- {"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"fixture-config"},"data":{"item":"withheld-malformed-field"}}'`
	reader := newReader(t)
	for _, suffix := range []string{"", "---\nsecond: document\n"} {
		got := extract(t, reader, "kustomization.yaml", prefix+field+"\n"+suffix)
		if got.Dialect != "kustomize" || got.Incomplete != (suffix != "") {
			t.Fatal("malformed strategic declaration failed to preserve its document status")
		}
		wire, err := json.Marshal(got)
		if err != nil || strings.Contains(string(wire), "withheld-malformed-field") {
			t.Fatal("malformed strategic field projected its inline body")
		}
		var disclosed bool
		for _, ref := range got.Unresolved {
			disclosed = disclosed || ref.Edge == "kustomize.patchesStrategicMerge" &&
				ref.Reason == "unreadable" && ref.Line == 3
		}
		if !disclosed {
			t.Error("malformed strategic field lacks a shape disclosure")
		}
	}
}

func TestKustomizeStrategicPatchWithholdingPreservesNeighbor(t *testing.T) {
	const header = "apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\n"
	const patches = "patches: [{path: deployment.yaml}]\n"
	reader := newReader(t)
	for _, tc := range []struct {
		name, source string
		fileLine     int
	}{
		{"name suffix", header + "patchesStrategicMerge: yaml\n" + patches, 4},
		{"duplicate value", header + "patchesStrategicMerge: deployment.yaml\n" + patches, 4},
		{"earlier legitimate occurrence", header + patches + "patchesStrategicMerge: deployment.yaml\n", 3},
		{"same line", "{apiVersion: kustomize.config.k8s.io/v1beta1, kind: Kustomization, " +
			"patchesStrategicMerge: deployment.yaml, patches: [{path: deployment.yaml}]}\n", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := extract(t, reader, "kustomization.yaml", tc.source)
			var symbols, localRefs, fileRefs int
			for _, symbol := range got.Symbols {
				if symbol.Kind == "KustomizePatch" && symbol.Name == "deployment.yaml" && symbol.Line == tc.fileLine {
					symbols++
				}
			}
			for _, ref := range got.References {
				if ref.Edge != "patch" || ref.To != "deployment.yaml" || ref.Line != tc.fileLine {
					continue
				}
				switch ref.Strategy {
				case "":
					localRefs++
				case "repo-path":
					fileRefs++
				}
			}
			if symbols != 1 || localRefs != 1 || fileRefs != 1 {
				t.Errorf("neighbor patch has %d symbols, %d local references and %d file references, want one of each",
					symbols, localRefs, fileRefs)
			}
		})
	}
}

func TestKustomizeWithheldOrdinalCoalescesPatchReference(t *testing.T) {
	const header = "{apiVersion: kustomize.config.k8s.io/v1beta1, kind: Kustomization, "
	const modern = "patches: [{path: patchesStrategicMerge.0}]}\n"
	const malformed = "patchesStrategicMerge: patchesStrategicMerge.0, "
	reader := newReader(t)
	for _, source := range []string{header + modern, header + malformed + modern} {
		got := extract(t, reader, "kustomization.yaml", source)
		var local, files int
		for _, ref := range got.References {
			if ref.Edge != "patch" || ref.To != "patchesStrategicMerge.0" || ref.Line != 1 {
				continue
			}
			switch ref.Strategy {
			case "":
				local++
			case "repo-path":
				files++
			}
		}
		if local != 1 || files != 1 {
			t.Errorf("ordinal collision has %d local and %d file references, want one of each", local, files)
		}
	}
}
