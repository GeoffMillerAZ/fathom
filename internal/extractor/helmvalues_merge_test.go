package extractor_test

import (
	"reflect"
	"sort"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// B28: Helm reads values.yaml with sigs.k8s.io/yaml (goyaml.v2), which
// applies the YAML merge key: web gains replicas and image, and "<<" is no
// values key.
func TestHelmValuesMergeKey(t *testing.T) {
	src := "base: &base\n  replicas: 1\n  image: nginx\nweb:\n  <<: *base\n  name: web\n" +
		"api:\n  <<: [*base, {image: other, port: 80}]\n  replicas: 2\n"
	x := extractor.NewHelmValuesExtractor()
	nodes, incomplete, err := x.ExtractReport("svc", "chart/values.yaml", []byte(src))
	if err != nil || incomplete != "" {
		t.Fatalf("ExtractReport: %q, %v", incomplete, err)
	}
	got := map[string]int{}
	var names []string
	for _, n := range nodes {
		got[n.Name] = n.Line
		names = append(names, n.Name)
	}
	sort.Strings(names)
	want := []string{"api", "api.image", "api.port", "api.replicas", "base", "base.image", "base.replicas", "web", "web.image", "web.name", "web.replicas"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	// An explicit key wins over a merged one; earlier merged maps win.
	if got["api.replicas"] != 9 || got["api.image"] != 3 || got["web.replicas"] != 2 {
		t.Errorf("lines = %v", got)
	}
}
