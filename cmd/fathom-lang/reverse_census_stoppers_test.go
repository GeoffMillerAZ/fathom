package main

import (
	"maps"
	"slices"
	"testing"
)

func TestReverseCensusStoppersClasses(t *testing.T) {
	// z.py's computed import and README.md stop the reverse closure of b.py.
	tree, readers := lx43bReadDir(t, lx43bWrite(t, map[string]string{"a.py": "import b\n", "b.py": "X = 1\n", "README.md": "# r\n",
		"c.json": "{}\n", "z.py": "import importlib\n\nm = importlib.import_module(name)\n"}), "")
	got := lp260bClasses(t, tree, readers, []string{"f:b.py", "f:z.py"})
	if got.Complete {
		t.Fatal("want incomplete")
	}
	names := slices.Sorted(maps.Keys(got.Classes))
	want := []string{"file/json", "file/md", "python:dynamic-import"}
	if !slices.Equal(names, want) {
		t.Fatalf("classes %v, want %v", names, want)
	}
	// z.py is reached from itself, so only the b.py verdict sees its stops: the
	// loader module it imports and the computed call.
	py := got.Classes["python:dynamic-import"]
	if py.Seeds != 1 || len(py.Sites) != 2 || py.Sites[0].Path != "z.py" || py.Sites[0].Line != 1 || py.Sites[1].Line != 3 {
		t.Fatalf("dynamic-import %+v", py)
	}
	if md := got.Classes["file/md"]; md.Seeds != 2 || len(md.Sites) != 1 || md.Sites[0].Line != 0 {
		t.Fatalf("file/md %+v", md)
	}
}
