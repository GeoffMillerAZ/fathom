package deps

import (
	"fmt"
	"io/fs"
	"reflect"
	"testing"
	"testing/fstest"
)

type openCounter struct {
	fstest.MapFS
	opens map[string]int
}

func (c openCounter) Open(name string) (fs.File, error) {
	c.opens[name]++
	return c.MapFS.Open(name)
}

func TestGoPackageFileParsedOnce(t *testing.T) {
	tree := fstest.MapFS{
		"go.mod":     {Data: []byte("module example.com/m\n\ngo 1.22\n")},
		"lib/lib.go": {Data: []byte("package lib\n")},
		"lib/two.go": {Data: []byte("package lib\n")},
	}
	var inputs []Input
	for i := range 20 {
		name := fmt.Sprintf("app%02d/app.go", i)
		tree[name] = &fstest.MapFile{Data: []byte("package app\n\nimport _ \"example.com/m/lib\"\n")}
		inputs = append(inputs, Input{Path: name})
	}
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	repo := openCounter{tree, map[string]int{}}
	got, err := reader.ReadFiles(t.Context(), repo, inputs)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"lib", "lib/lib.go", "lib/two.go"} {
		if n := repo.opens[name]; n != 1 {
			t.Errorf("Open(%q) called %d times, want 1", name, n)
		}
	}
	// A shared read must answer as a lone read does.
	for i, input := range inputs {
		alone, err := reader.ReadFile(t.Context(), tree, input, tree[input.Path].Data)
		if err != nil {
			t.Fatal(err)
		}
		if len(alone.Edges) == 0 || !reflect.DeepEqual(got[i], alone) {
			t.Fatalf("%s: batch %+v, alone %+v", input.Path, got[i], alone)
		}
	}
}
