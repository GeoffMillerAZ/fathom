package main

import (
	"strings"
	"testing"
)

// LP2-46c: the build kinds are opt-in, their answers validate, and a name arc is
// marked candidate in JSON, rows and DOT.
func TestClosureBuildArcsGraph(t *testing.T) {
	root := writeTree(t, map[string]string{
		"compose.yaml": "services:\n  api:\n    image: acme/api\n    build: .\n",
		"Dockerfile":   "FROM scratch\nCOPY src /src\n",
		"src/a.py":     "",
		"run.yaml":     "services:\n  api:\n    image: docker.io/acme/api\n",
	})
	args := []string{"closure", "-root", root, "-reverse", "-kinds", "build-context,image-name"}
	out, errw, code := runGraph(t, append(args, "src/a.py")...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if err := validator(t, "closure")([]byte(out)); err != nil {
		t.Error(err)
	}
	for _, want := range []string{`"candidate": true`, "s:run.yaml#run.api", "f:run.yaml"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	rows, _, _ := runGraph(t, append(args, "-rows", "src/a.py")...)
	if err := validateRows(validator(t, "closure-rows"), rows); err != nil {
		t.Error(err)
	}
	if dot, _, _ := runGraph(t, append(args, "-format", "dot", "src/a.py")...); !strings.Contains(dot, "// image-name arcs are candidates") {
		t.Errorf("DOT has no candidate mark: %s", dot)
	}
	for _, verb := range [][]string{{"paths", "run.yaml", "src/a.py"}, {"cycles"}, {"stoppers", "src/a.py"}} {
		a := append([]string{verb[0], "-root", root, "-kinds", "build-context,image-name"}, verb[1:]...)
		out, errw, code := runGraph(t, a...)
		if code != 0 {
			t.Errorf("%s: exit %d: %s", verb[0], code, errw)
			continue
		}
		if err := validator(t, verb[0])([]byte(out)); err != nil {
			t.Errorf("%s: %v", verb[0], err)
		}
	}
	if plain, _, _ := runGraph(t, "closure", "-root", root, "-reverse", "src/a.py"); strings.Contains(plain, "image-name") {
		t.Errorf("default answer holds a name arc: %s", plain)
	}
}
