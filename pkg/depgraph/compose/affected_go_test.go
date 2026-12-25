package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
	"testing"
)

func affectedGoSeeds(t *testing.T, root string, seeds ...string) AffectedGo {
	t.Helper()
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	got, err := AffectedGoBuild(context.Background(), repo, "", seeds, nil, defaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func filePaths(files []AffectedFile) []string {
	out := []string{}
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func goFolders(packages []AffectedGoPackage) []string {
	out := []string{}
	for _, p := range packages {
		depth := "-"
		if p.Depth != nil {
			depth = fmt.Sprint(*p.Depth)
		}
		out = append(out, fmt.Sprintf("%s %s %v", p.Path, depth, p.TestOnly))
	}
	return out
}

func TestAffectedGoSeeds(t *testing.T) {
	files := map[string]string{
		"go.mod":             "module example.com/m\n\ngo 1.21\n",
		"core/core.go":       "package core\n",
		"core/core_test.go":  "package core\n",
		"mid/mid.go":         "package mid\n\nimport _ \"example.com/m/core\"\n",
		"onlytest/a.go":      "package onlytest\n",
		"onlytest/a_test.go": "package onlytest\n\nimport _ \"example.com/m/core\"\n",
		"free/a.go":          "package free\n",
		"use/use.go":         "package use\n\nimport _ \"example.com/m/only\"\n",
	}
	root := writeGoReverse(t, files)
	for _, c := range []struct {
		name, seed           string
		core, wide, packages []string
		gone                 []string
	}{
		{name: "library file", seed: "core/core.go",
			core:     []string{"core/core.go", "core/core_test.go", "mid/mid.go", "onlytest/a_test.go"},
			packages: []string{"core 0 false", "mid 1 false", "onlytest 1 true"}},
		{name: "test file", seed: "core/core_test.go",
			core: []string{"core/core_test.go"}, packages: []string{"core 0 true"}},
		{name: "deleted file", seed: "only/gone.go", gone: []string{"only/gone.go"},
			core: []string{"use/use.go"}, packages: []string{"only 0 false", "use 1 false"}},
	} {
		got := affectedGoSeeds(t, root, c.seed)
		if !slices.Equal(filePaths(got.Core), c.core) || len(got.Widened) != 0 || len(got.Stoppers) != 0 ||
			!slices.Equal(goFolders(got.GoPackages), c.packages) || !slices.Equal(got.NotInTree, c.gone) {
			t.Errorf("%s: core %v widened %v stoppers %v packages %v gone %v", c.name, filePaths(got.Core), filePaths(got.Widened), got.Stoppers, goFolders(got.GoPackages), got.NotInTree)
		}
	}

	// A stop widens its folder and what reaches it, and in a test file only
	// the tests of the folder.
	files["free/bad.go"] = "package free\n\nimport (\n"
	files["top/top.go"] = "package top\n\nimport _ \"example.com/m/free\"\n"
	files["onlytest/bad_test.go"] = "package onlytest\n\nimport (\n"
	got := affectedGoSeeds(t, writeGoReverse(t, files), "core/core.go")
	wide := []string{"free/a.go", "free/bad.go", "top/top.go"}
	packages := []string{"core 0 false", "free - false", "mid 1 false", "onlytest 1 true", "top - false"}
	if !slices.Equal(filePaths(got.Widened), wide) || !slices.Equal(goFolders(got.GoPackages), packages) || len(got.Stoppers) != 2 {
		t.Errorf("stop: core %v widened %v stoppers %v packages %v", filePaths(got.Core), filePaths(got.Widened), got.Stoppers, goFolders(got.GoPackages))
	}

	// A stop with no file widens to every package.
	files["go.work"] = "use (\n"
	got = affectedGoSeeds(t, writeGoReverse(t, files), "core/core.go")
	if n := len(got.Core) + len(got.Widened); n != 10 {
		t.Errorf("unread go.work: %d files in %v %v", n, filePaths(got.Core), filePaths(got.Widened))
	}

	affectedGoAgainstGoList(t)
}

// affectedGoAgainstGoList builds a module from a fixed seed and asks the go
// command which test binaries hold each package.
func affectedGoAgainstGoList(t *testing.T) {
	t.Helper()
	const n = 14
	rng := rand.New(rand.NewPCG(1, 2))
	files := map[string]string{"go.mod": "module example.com/s\n\ngo 1.21\n"}
	source := func(name string, from int) string {
		out := "package " + name + "\n\n"
		for to := range from {
			if rng.IntN(5) == 0 {
				out += fmt.Sprintf("import _ \"example.com/s/p%02d\"\n", to)
			}
		}
		return out
	}
	for i := range n {
		name := fmt.Sprintf("p%02d", i)
		files[name+"/a.go"] = source(name, i)
		switch i % 3 {
		case 0:
			files[name+"/a_test.go"] = source(name, i)
		case 1:
			files[name+"/x_test.go"] = source(name+"_test", n)
		}
	}
	root := writeGoReverse(t, files)
	cmd := exec.Command("go", "list", "-test", "-deps", "-json=ImportPath,ForTest,Deps", "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	data, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	holds := map[string][]string{} // tested package to the packages in its test binary
	for dec := json.NewDecoder(strings.NewReader(string(data))); dec.More(); {
		var p struct {
			ImportPath, ForTest string
			Deps                []string
		}
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		if tested, ok := strings.CutSuffix(p.ImportPath, ".test"); ok {
			for _, d := range p.Deps {
				d, _, _ = strings.Cut(d, " ")
				holds[tested] = append(holds[tested], strings.TrimSuffix(d, "_test"))
			}
		}
	}
	if len(holds) == 0 {
		t.Fatal("go list named no test package")
	}
	for i := range n {
		seed := fmt.Sprintf("p%02d/a.go", i)
		got := affectedGoSeeds(t, root, seed)
		reached := map[string]bool{}
		for _, f := range got.Core {
			reached[path.Dir(f.Path)] = true
		}
		for tested, deps := range holds {
			if slices.Contains(deps, "example.com/s/"+path.Dir(seed)) && !reached[path.Base(tested)] {
				t.Errorf("%s: the tests of %s are missing", seed, tested)
			}
		}
	}
}
