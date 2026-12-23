package compose

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestFanInEqualsABruteForceCount(t *testing.T) {
	root := t.TempDir()
	for name, src := range map[string]string{
		"go.mod":   "module example.com/m\n\ngo 1.22\n",
		"a/a.go":   "package a\n\nimport _ \"example.com/m/c\"\n",
		"b/b.go":   "package b\n\nimport _ \"example.com/m/c\"\n",
		"b/two.go": "package b\n\nimport _ \"example.com/m/a\"\n",
		"c/c.go":   "package c\n",
		"d/d.go":   "package d\n",
	} {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	_, b, err := Load(context.Background(), repo, LoadOptions{
		ReadOptions:      ReadOptions{Kinds: Kinds{Deps: true}, Reader: reader, Limits: Limits{Entries: 1000, Files: 1000, Bytes: 1 << 20, FileBytes: 1 << 20}},
		ExpandGoPackages: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	report := FanIn(b)
	count := map[string]int{}
	for _, target := range report.Files {
		sources := map[string]bool{}
		for a := range b.arcs {
			from := b.info[a.From]
			if from.Kind != "file" && from.Kind != "symbol" || from.Path == target.Path {
				continue
			}
			hit := a.To == "f:"+target.Path
			for m := range b.arcs {
				hit = hit || m.From == a.To && b.info[m.From].Kind == "directory" && m.To == "f:"+target.Path
			}
			if hit {
				sources[from.Path] = true
			}
		}
		if target.FanIn != len(sources) {
			t.Errorf("%s: fan-in %d, brute force %d", target.Path, target.FanIn, len(sources))
		}
		count[target.Path] = target.FanIn
	}
	if count["c/c.go"] != 2 || count["a/a.go"] != 1 || count["d/d.go"] != 0 {
		t.Errorf("counts %v", count)
	}
	for _, f := range report.Files {
		if want := map[string]int{"c/c.go": 1, "a/a.go": 2}[f.Path]; want != 0 && f.Rank != want {
			t.Errorf("%s: rank %d, want %d", f.Path, f.Rank, want)
		}
	}
}
