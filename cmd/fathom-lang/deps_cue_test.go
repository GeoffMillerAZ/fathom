package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// cueTree is a module where app imports lib and lone stands apart.
func cueTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, src := range map[string]string{
		"cue.mod/module.cue": "module: \"example.com/m\"\nlanguage: version: \"v0.16.0\"\n",
		"app/a.cue":          "package app\n\nimport \"example.com/m/lib\"\n\nx: lib.x\n",
		"lib/l.cue":          "package lib\n\nx: 1\n",
		"lone/l.cue":         "package lone\n",
	} {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestDepsClosureAffectedCUE(t *testing.T) {
	root := cueTree(t)
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"deps", "-root", root, "app/a.cue"}, []string{"cue.mod/module.cue", "lib/l.cue"}},
		{[]string{"closure", "-root", root, "app/a.cue"}, []string{"app/a.cue", "cue.mod/module.cue", "lib/l.cue"}},
		{[]string{"affected", "-root", root, "lib/l.cue"}, []string{"app/a.cue", "lib/l.cue"}},
	} {
		out, errw, code := runGraph(t, tc.args...)
		if code != 0 {
			t.Fatalf("%s: exit %d: %s", tc.args[0], code, errw)
		}
		var d struct {
			Files []struct {
				Edges []struct{ To string }
			}
			Nodes []struct{ Path string }
			Core  []struct{ Path string }
		}
		if err := json.Unmarshal([]byte(out), &d); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range d.Files {
			for _, e := range f.Edges {
				got = append(got, e.To)
			}
		}
		for _, n := range append(d.Nodes, d.Core...) {
			got = append(got, n.Path)
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v\n%s", tc.args[0], got, tc.want, out)
		}
	}
}
