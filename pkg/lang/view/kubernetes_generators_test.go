package view_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

// The recording is what kustomize's own build of over/ says each generated name
// came from, written by kustomize's library. The tree also holds a generator of the same name outside that build.
func TestKubernetesGeneratorReferencesAgreeWithKustomize(t *testing.T) {
	root := os.DirFS("testdata/generators")
	files := map[string]string{}
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(root, path)
		files[path] = string(src)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-88/fixture-generators.json")
	if err != nil {
		t.Fatal(err)
	}
	var native []struct{ From, Kind, Name, Kustomization string }
	if err := json.Unmarshal(data, &native); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, ref := range native {
		edge := "config_map_ref"
		if ref.Kind == "Secret" {
			edge = "secret_ref"
		}
		want = append(want, edge+" "+ref.Kustomization)
	}
	for _, row := range k8sReadLinks(t, files) {
		if row.Family != "kubernetes" {
			continue
		}
		to := row.Reason
		if row.To != nil {
			to = row.To.Path
			if row.Status != "candidate" || row.Strategy != "kustomize-generator" || !strings.HasPrefix(row.From.Path, "base/") {
				t.Errorf("row %+v", row)
			}
		}
		got = append(got, row.Edge+" "+to)
	}
	slices.Sort(want)
	slices.Sort(got)
	got = slices.Compact(got)
	// The name nothing generates keeps its own reason.
	want = append(want, "config_map_ref needs-render")
	slices.Sort(want)
	if len(native) < 3 || !slices.Equal(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}
