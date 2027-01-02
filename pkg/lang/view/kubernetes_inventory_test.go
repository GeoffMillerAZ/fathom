package view_test

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestKubernetesInventoryPinClasses(t *testing.T) {
	const digest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const image = "example.invalid/demo:stable@" + digest
	const source = "apiVersion: v1\nkind: Pod\nmetadata: {name: worker}\nspec:\n" +
		"  initContainers:\n    - name: a\n      image: redis\n" +
		"  containers:\n    - name: b\n      image: demo:latest\n" +
		"    - name: c\n      image: " + image + "\n" +
		"    - name: d\n      image: 'demo:${TAG}'\n" +
		"    - name: e\n      image: demo:latest\n" +
		"    - name: f\n      image: '<image_url>'\n"
	rows := view.Inventory(k8sReadFiles(t, map[string]string{"worker.yaml": source}))
	type entry struct {
		line                  int
		reference, pin, class string
	}
	expected := []entry{{7, "redis", "untagged", "literal"}, {10, "demo:latest", "tag", "literal"},
		{12, image, "digest", "literal"}, {14, "", "unknown", "expression"}, {16, "demo:latest", "tag", "literal"},
		{18, "", "unknown", "unknown"}}
	if len(rows) != len(expected) {
		t.Fatalf("inventory length %d, want %d", len(rows), len(expected))
	}
	for i, row := range rows {
		want := expected[i]
		site := view.InputSite{Path: "worker.yaml", Entity: "worker.Pod/worker", Fact: "image.pin_class", Line: want.line}
		if row.Kind != view.InputImage || row.Source != site || row.Reference != want.reference || row.PinClass != want.pin || row.ValueClass != want.class {
			t.Errorf("inventory row %d: %+v, want %+v", i, row, want)
		}
	}
}

func TestKubernetesInventoryHasMeasuredInputs(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for _, d := range r.CapabilityMatrix().Dialects {
		if d.ID != "kubernetes" {
			continue
		}
		for _, fact := range d.Capabilities {
			if fact.Name != "inputs" {
				continue
			}
			c := fact.Coverage
			if c == nil || c.Measure != "record_agreement_files" || c.Numerator < 1 || c.Denominator < c.Numerator {
				t.Fatalf("Kubernetes input coverage missing: %+v", fact)
			}
			return
		}
	}
	t.Fatal("Kubernetes inputs missing from the public capability matrix")
}
