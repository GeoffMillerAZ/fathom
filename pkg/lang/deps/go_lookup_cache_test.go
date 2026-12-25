package deps

import (
	"fmt"
	"reflect"
	"testing"
	"testing/fstest"
)

type readCounter struct{ openCounter }

func (c readCounter) ReadFile(name string) ([]byte, error) {
	c.opens[name]++
	return c.MapFS.ReadFile(name)
}

func TestGoLookupsReadOnce(t *testing.T) {
	mod := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	tree := fstest.MapFS{
		"vend/go.mod":                      mod("module example.com/v\n\ngo 1.22\n\nrequire example.com/dep v1.0.0\n"),
		"vend/vendor/modules.txt":          mod("# example.com/dep v1.0.0\n## explicit; go 1.22\nexample.com/dep\n"),
		"vend/vendor/example.com/dep/d.go": mod("package dep\n"),
		"ws/go.work":                       mod("go 1.22\n\nuse (\n\t./app\n\t./lib\n)\n"),
		"ws/go.work.sum":                   mod(""),
		"ws/app/go.mod":                    mod("module example.com/app\n\ngo 1.22\n"),
		"ws/lib/go.mod":                    mod("module example.com/lib\n\ngo 1.22\n"),
		"ws/lib/lib.go":                    mod("package lib\n"),
	}
	var inputs []Input
	for i := range 50 {
		for dir, imported := range map[string]string{"vend": "example.com/dep", "ws/app": "example.com/lib"} {
			name := fmt.Sprintf("%s/p%02d/p.go", dir, i)
			tree[name] = mod("package p\n\nimport _ \"" + imported + "\"\n")
			inputs = append(inputs, Input{Path: name})
		}
	}
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	repo := readCounter{openCounter{tree, map[string]int{}}}
	got, err := reader.ReadFiles(t.Context(), repo, inputs)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"vend/vendor/modules.txt", "ws/go.work", "ws/go.work.sum", "ws/lib/go.mod"} {
		if n := repo.opens[name]; n != 1 {
			t.Errorf("%s opened %d times, want 1", name, n)
		}
	}
	// A shared read must answer as a lone read does. got is in path order.
	for _, deps := range got {
		alone, err := reader.ReadFile(t.Context(), tree, Input{Path: deps.Path}, tree[deps.Path].Data)
		if err != nil {
			t.Fatal(err)
		}
		if len(alone.Edges) < 2 || !reflect.DeepEqual(deps, alone) {
			t.Fatalf("%s: batch %+v, alone %+v", deps.Path, deps, alone)
		}
	}
}
