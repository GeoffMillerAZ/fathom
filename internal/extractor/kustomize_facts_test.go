package extractor

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestKustomizeSourceDeclarationGolden(t *testing.T) {
	const fixture = "dialects/kustomize/testdata/lx23/kustomization.yaml"
	source, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	x, err := NewKustomizeExtractor()
	if err != nil {
		t.Fatal(err)
	}
	const name = "overlay/kustomization.yaml"
	got, err := x.ExtractDoorDoc("test", name, source)
	if err != nil || got.Incomplete != "" {
		t.Fatalf("Kustomize source read: %s (%v)", got.Incomplete, err)
	}
	product, err := x.ExtractDoc("test", name, source)
	if err != nil {
		t.Fatal(err)
	}
	incumbent, err := NewDocDialectExtractor("kustomize")
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := incumbent.ExtractDoc("test", name, source)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(product, baseline) {
		t.Fatal("Kustomize wrapper changed the incumbent product document output")
	}
	local := slices.DeleteFunc(slices.Clone(baseline.CrossFile), func(ref DocCrossFileRef) bool {
		return strings.HasPrefix(ref.Raw, "https://")
	})
	if !reflect.DeepEqual(got.Nodes, baseline.Nodes) || !reflect.DeepEqual(got.CrossFile, local) {
		t.Fatal("standalone source pass changed incumbent local declarations or retained a remote path guess")
	}
	type row struct {
		Kind, Entity, Key, Value string
		Line                     int
	}
	rows := []row{}
	for _, fact := range got.Facts {
		rows = append(rows, row{"fact", fact.Entity, fact.Key, fact.Value, fact.Line})
	}
	for _, u := range got.Unresolved {
		if strings.HasPrefix(u.Edge, "kustomize.") {
			rows = append(rows, row{"unknown", u.From, u.Edge, u.Reason, u.Line})
		}
	}
	slices.SortFunc(rows, func(a, b row) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		if a.Key != b.Key {
			return strings.Compare(a.Key, b.Key)
		}
		return strings.Compare(a.Kind, b.Kind)
	})
	expected, err := os.ReadFile(fixture + ".facts.json")
	if err != nil {
		t.Fatal(err)
	}
	var want []row
	if err := json.Unmarshal(expected, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rows, want) {
		actual, _ := json.MarshalIndent(rows, "", "  ")
		t.Errorf("Kustomize declaration golden mismatch:\n%s", actual)
	}
	for _, row := range rows {
		if strings.Contains(row.Value, "withheld-") {
			t.Fatal("source read exposed an inline payload")
		}
	}
}

func TestKustomizeStrategicPatchPreservesProductRoutes(t *testing.T) {
	const name = "overlay/kustomization.yaml"
	source := []byte(`apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
patchesStrategicMerge:
- |-
  apiVersion: v1
  kind: Secret
  metadata:
    name: fixture-secret
  stringData:
    password: withheld-strategic-patch-payload
- '&patch {"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"fixture-config"},"data":{"item":"withheld-compact-value"}}'
`)
	wrapper, err := NewKustomizeExtractor()
	if err != nil {
		t.Fatal(err)
	}
	incumbent, err := NewDocDialectExtractor("kustomize")
	if err != nil {
		t.Fatal(err)
	}
	gotDoc, gotDocErr := wrapper.ExtractDoc("test", name, source)
	wantDoc, wantDocErr := incumbent.ExtractDoc("test", name, source)
	gotNodes, gotErr := wrapper.Extract("test", name, source)
	wantNodes, wantErr := incumbent.Extract("test", name, source)
	if gotDocErr != nil || wantDocErr != nil || gotErr != nil || wantErr != nil {
		t.Fatalf("product operations returned errors: %v %v %v %v", gotDocErr, wantDocErr, gotErr, wantErr)
	}
	if !reflect.DeepEqual(gotDoc, wantDoc) || !reflect.DeepEqual(gotNodes, wantNodes) {
		t.Fatal("standalone patch withholding changed incumbent product output")
	}
}

func TestKustomizeBuiltinGeneratorsStayUnknown(t *testing.T) {
	source, err := os.ReadFile("dialects/kustomize/testdata/lx23-generators/kustomization.yaml")
	if err != nil {
		t.Fatal(err)
	}
	x, err := NewKustomizeExtractor()
	if err != nil {
		t.Fatal(err)
	}
	got, err := x.ExtractDoorDoc("test", "kustomization.yaml", source)
	if err != nil || got.Incomplete != "" {
		t.Fatalf("Kustomize generator read: %s (%v)", got.Incomplete, err)
	}
	want := map[string]int{
		"kustomize.configMapGenerator.0": 4,
		"kustomize.secretGenerator.0":    7,
	}
	actual := map[string]int{}
	for _, u := range got.Unresolved {
		if _, ok := want[u.Edge]; ok && u.Reason == "needs-render" {
			actual[u.Edge] = u.Line
		}
	}
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("built-in generator disclosures = %v, want %v", actual, want)
	}
	raw, err := json.Marshal(got)
	if err != nil || strings.Contains(string(raw), "withheld-") {
		t.Fatal("Kustomize generator declaration exposed literal values")
	}
}
