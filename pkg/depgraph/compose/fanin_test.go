package compose

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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

func TestFanInSymbolLinksAndStops(t *testing.T) {
	b := newGraph()
	a, other, target := b.addFile("a"), b.addFile("b"), b.addFile("c")
	first, second, decl := b.symRef("a", "A"), b.symRef("a", "B"), b.symRef("c", "C")
	for _, id := range []string{first, second, decl} {
		b.declare(id)
	}
	b.arc(first, decl, "order", 1, "")
	b.arc(second, decl, "order", 2, "")
	b.arc(decl, target, "link", 3, "")
	b.arc(other, target, "link", 4, "")
	b.arc(a, other, "link", 5, "")
	b.stop(first, "outside-tree", 1, "external")
	b.finish()
	want := []FileFanIn{{Path: "a"}, {Path: "b", FanIn: 1, Rank: 2}, {Path: "c", FanIn: 2, Rank: 1}}
	if got := FanIn(b); !reflect.DeepEqual(got.Files, want) || len(got.Unknown) > 0 {
		t.Fatalf("fan-in %+v", got)
	}
	b.stop(second, "parse-error", 2, "invalid")
	b.stop(target, "not-read", 0, "file-limit")
	if got := FanIn(b); !reflect.DeepEqual(got.Files, want) || !slices.Equal(got.Unknown, []string{"not-read", "parse-error"}) {
		t.Fatalf("partial fan-in %+v", got)
	}
}

// Generate relationships in file space first. Project them onto symbols,
// direct links and two-file packages, then compare counts with the original
// file pairs, without consulting graph arcs or the directory expansion.
func TestFanInMatchesDistinctFileSources(t *testing.T) {
	const size = 12
	for seed := range uint64(100) {
		r := rand.New(rand.NewPCG(16, seed))
		b := newGraph()
		var files, syms [size]string
		var dirs [size / 2]string
		for i := range files {
			p := fmt.Sprintf("p%d/%02d.go", i/2, i)
			files[i] = b.addFile(p)
			syms[i] = b.addSymbol(p, b.symRef(p, "fn"))
			dirs[i/2] = b.dirRef(fmt.Sprintf("p%d", i/2))
			b.declare(dirs[i/2])
			b.arc(dirs[i/2], files[i], "member", 0, "")
		}
		var pairs [size][size]bool
		for line := range 40 {
			i, j := r.IntN(size), r.IntN(size)
			switch r.IntN(4) {
			case 0:
				b.arc(files[i], files[j], "link", line, "")
			case 1:
				b.arc(syms[i], syms[j], "order", line, "")
			case 2:
				b.arc(syms[i], files[j], "order", line, "")
			case 3:
				b.arc(files[i], dirs[j/2], "import", line, "")
				pairs[i][j^1] = true
			}
			pairs[i][j] = true
		}
		var counts [size]int
		for i, row := range pairs {
			for j, yes := range row {
				if yes && i != j {
					counts[j]++
				}
			}
		}
		b.finish()
		got := FanIn(b)
		if len(got.Files) != size {
			t.Fatalf("seed %d: %d files", seed, len(got.Files))
		}
		for i, f := range got.Files {
			higher := map[int]bool{}
			for _, n := range counts {
				if n > counts[i] {
					higher[n] = true
				}
			}
			rank := 0
			if counts[i] > 0 {
				rank = len(higher) + 1
			}
			if f.Path != b.info[files[i]].Path || f.FanIn != counts[i] || f.Rank != rank {
				t.Fatalf("seed %d: %+v wants %d sources, rank %d", seed, f, counts[i], rank)
			}
		}
	}
}
