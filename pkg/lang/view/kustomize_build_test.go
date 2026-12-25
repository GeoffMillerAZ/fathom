package view_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The recording is what kustomize 5.7.1 says of each kustomization directory of
// testdata/kustomize-build, written by calibration/oracles/lang-library/lp2-88.
func TestKustomizeLinksAgreeWithBuild(t *testing.T) {
	tree := os.DirFS("testdata/kustomize-build")
	files := map[string]string{}
	err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(tree, name)
		files[name] = string(src)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-88/fixture-roots.json")
	if err != nil {
		t.Fatal(err)
	}
	var roots []struct {
		Root, Outcome, Class string
		Refs                 []struct{ From, Edge, Kustomization string }
	}
	if err := json.Unmarshal(data, &roots); err != nil {
		t.Fatal(err)
	}
	refused := map[string]string{}
	for _, root := range roots {
		if root.Outcome == "refused" {
			refused[root.Root] = root.Class
		}
	}
	links := k8sReadLinks(t, files)
	byPath := map[string][]view.FileResult{}
	for _, file := range k8sReadFiles(t, files) {
		byPath[file.Path] = append(byPath[file.Path], file)
	}
	for _, root := range roots {
		name := path.Join(root.Root, "kustomization.yaml")
		if got := view.KustomizeLoadable(name, byPath); (got != "") != (root.Outcome == "refused") {
			t.Errorf("%s: %s, KustomizeLoadable says %q", root.Root, root.Outcome, got)
		}
	}
	built, refs := 0, 0
	for _, link := range links {
		if link.Family != "kustomize" || link.To == nil {
			continue
		}
		from, to := path.Dir(link.From.Path), path.Dir(link.To.Path)
		// No edge leads into a directory the tool refuses.
		if strings.HasSuffix(link.To.Path, "kustomization.yaml") && refused[to] != "" {
			t.Errorf("%s links into %s, refused: %s", link.From.Path, to, refused[to])
		}
		// A missing file leaves the other entries of its root loadable.
		if class := refused[from]; class != "" && class != "missing" {
			t.Errorf("%s links %s, but its root is refused: %s", link.From.Path, link.To.Path, class)
		}
	}
	linked := func(from, edge, to string) bool {
		return slices.ContainsFunc(links, func(l view.Link) bool {
			return l.From.Path == from && l.Edge == edge && l.To != nil && l.To.Path == to
		})
	}
	for _, root := range roots {
		if root.Outcome != "built" {
			continue
		}
		built++
		for _, ref := range root.Refs {
			refs++
			if !linked(ref.From, ref.Edge, ref.Kustomization) {
				t.Errorf("%s: %s of %s is not linked to %s", root.Root, ref.Edge, ref.From, ref.Kustomization)
			}
		}
	}
	if !linked("good/over/kustomization.yaml", "resource", "good/base/kustomization.yaml") {
		t.Error("a base that builds is not linked")
	}
	if len(refused) < 9 || built < 3 || refs < 5 {
		t.Fatalf("graded %d refused, %d built, %d references", len(refused), built, refs)
	}
}

// A custom kind named Ingress or HTTPRoute has no known backends.
func TestKubernetesBackendsMatchTheirAPIGroup(t *testing.T) {
	service := "---\napiVersion: v1\nkind: Service\nmetadata: {name: s, namespace: d}\n"
	for name, src := range map[string]string{
		"ingress": "apiVersion: example.com/v1\nkind: Ingress\nmetadata: {name: i, namespace: d}\nspec:\n  defaultBackend: {service: {name: s}}\n",
		"route":   "apiVersion: example.com/v1\nkind: HTTPRoute\nmetadata: {name: r, namespace: d}\nspec:\n  rules: [{backendRefs: [{name: s}]}]\n",
	} {
		for _, link := range k8sReadLinks(t, map[string]string{"a.yaml": src + service}) {
			if link.Status != "unknown" || link.Reason != "not-read" {
				t.Errorf("%s: %+v", name, link)
			}
		}
	}
}
