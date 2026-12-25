package compose

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
)

const skaffoldHead = "apiVersion: skaffold/v4beta11\nkind: Config\n"

func deployment(name, image string) string {
	return "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: " + name +
		"\nspec:\n  template:\n    spec:\n      containers:\n      - name: c\n        image: " + image + "\n"
}

// stopsOf is every reason the graph holds on a stop.
func stopsOf(g *Graph) []string {
	var out []string
	for _, r := range g.reasons {
		out = append(out, r)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func TestSkaffoldArtifactsFeedBuildArcs(t *testing.T) {
	files := map[string]string{
		"skaffold.yaml": skaffoldHead + `metadata:
  name: app
build:
  artifacts:
  - image: svc
    context: src/svc
  - image: other
    context: src/other
    docker:
      dockerfile: build.Dockerfile
`,
		"src/svc/Dockerfile":         "FROM scratch\nCOPY . .\n",
		"src/svc/main.go":            "package main\n",
		"src/other/build.Dockerfile": "FROM scratch\nCOPY o /o\n",
		"src/other/o":                "o",
		"k8s/svc.yaml":               deployment("svc", "svc:v1"),
		"k8s/other.yaml":             deployment("other", "other"),
		"k8s/far.yaml":               deployment("far", "example.com/svc"),
	}
	_, g := loadBuildGraph(t, writeTree(t, files), buildKinds)
	for file, want := range map[string][]string{
		"src/svc/main.go": {"s:k8s/svc.yaml#svc.Deployment/svc"},
		"src/other/o":     {"s:k8s/other.yaml#other.Deployment/other"},
	} {
		got, _ := consumersOf(t, g, file)
		if !slices.Equal(got, want) {
			t.Errorf("%s: consumers %v, want %v", file, got, want)
		}
	}
	if got := stopsOf(g); slices.Contains(got, "incomplete-read") {
		t.Errorf("a Skaffold file read whole stops: %v", got)
	}
	forward, err := depgraph.Closure(g.Digraph(), []string{"f:skaffold.yaml"}, depgraph.WalkOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(forward.Nodes, func(n depgraph.Reached) bool { return n.ID == "f:src/svc/main.go" }) {
		t.Errorf("forward from the skaffold file misses an input: %v", forward.Nodes)
	}
}

func TestSkaffoldGapsStop(t *testing.T) {
	artifact := func(body string) string {
		return skaffoldHead + "build:\n  artifacts:\n  - " + body + "\n"
	}
	for name, tc := range map[string]struct{ config, want string }{
		"custom":          {artifact("image: a\n    custom: {buildCommand: x}"), "unsupported-builder"},
		"buildpacks":      {artifact("image: a\n    buildpacks: {builder: x}"), "unsupported-builder"},
		"required image":  {artifact("image: a\n    requires: [{image: b}]"), "required-artifact"},
		"required config": {skaffoldHead + "requires: [{path: ./other}]\n", "required-config"},
		"profile":         {skaffoldHead + "profiles:\n- name: p\n  build:\n    artifacts: [{image: a}]\n", "profile"},
		"profile patch":   {skaffoldHead + "profiles:\n- name: p\n  patches: [{op: replace, path: /build/artifacts/0/image, value: x}]\n", "profile"},
		"image template":  {artifact("image: '{{.X}}/a'"), "needs-render"},
		"context env":     {artifact("image: a\n    context: $X"), "needs-render"},
		"outside":         {artifact("image: a\n    context: ../x"), "outside-tree"},
		"second document": {artifact("image: a") + "---\n" + artifact("image: b\n    context: /x"), "outside-tree"},
		"read in part":    {skaffoldHead + "build:\n  artifacts: {image: a}\n", "incomplete-read"},
		"broken":          {skaffoldHead + "build: [\n", "incomplete-read"},
	} {
		dir := writeTree(t, map[string]string{"skaffold.yaml": tc.config, "Dockerfile": "FROM scratch\n"})
		for _, kinds := range []Kinds{{BuildContext: true}, {ImageName: true}} {
			// A builder changes no image name and a context only the build.
			imageOnly := tc.want == "required-config" || tc.want == "profile" || tc.want == "incomplete-read" || name == "image template"
			if kinds.ImageName && !imageOnly {
				continue
			}
			_, g := loadBuildGraph(t, dir, kinds)
			if got := stopsOf(g); !slices.Contains(got, tc.want) {
				t.Errorf("%s %+v: stop reasons %v, want %s", name, kinds, got, tc.want)
			}
		}
	}
	_, g := loadBuildGraph(t, writeTree(t, map[string]string{
		"skaffold.yaml": "apiVersion: example/v1\nkind: Config\nbuild:\n  artifacts: [{image: a}]\n",
		"Dockerfile":    "FROM scratch\n",
	}), Kinds{BuildContext: true})
	if len(g.Digraph().Arcs) != 0 {
		t.Errorf("a file that is not Skaffold gave arcs: %v", g.Digraph().Arcs)
	}
}
