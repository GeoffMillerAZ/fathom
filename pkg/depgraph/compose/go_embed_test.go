package compose

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// embedTruth is the folders whose library, and whose tests, go list says embed
// each file. Only a test variant, listed with -test, has the files that its
// test files embed.
func embedTruth(t *testing.T, root string) (lib, tests map[string][]string) {
	t.Helper()
	cmd := exec.Command("go", "list", "-e", "-test", "-json", "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=", "GOPROXY=off")
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	lib, tests = map[string][]string{}, map[string][]string{}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	for dec.More() {
		var p struct {
			Dir, ForTest string
			EmbedFiles   []string
		}
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		rel, err := filepath.Rel(real, p.Dir)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.ToSlash(rel)
		to := lib
		if p.ForTest != "" {
			to = tests
		}
		for _, name := range p.EmbedFiles {
			full := filepath.ToSlash(filepath.Join(dir, name))
			to[full] = append(to[full], dir)
		}
	}
	return lib, tests
}

func TestAffectedEmbeddedSeed(t *testing.T) {
	const head = "package a\n\nimport _ \"embed\"\n\n"
	files := map[string]string{
		"go.mod":              "module example.com/m\n\ngo 1.21\n",
		"a/a.go":              head + "//go:embed plain.txt glob/*.sql\n//go:embed dir \"with space.txt\"\nvar v string\n",
		"a/all.go":            "package a\n\nimport \"embed\"\n\n//go:embed all:every\nvar w embed.FS\n",
		"a/plain.txt":         "p",
		"a/other.txt":         "o",
		"a/with space.txt":    "s",
		"a/glob/q.sql":        "q",
		"a/glob/q.txt":        "q",
		"a/dir/x":             "x",
		"a/dir/sub/y":         "y",
		"a/dir/.hidden":       "h",
		"a/dir/_under":        "u",
		"a/dir/nested/go.mod": "module example.com/n\n\ngo 1.21\n",
		"a/dir/nested/z":      "z",
		"a/every/.hidden":     "h",
		"a/every/_under/f":    "u",
		"b/b.go":              "package b\n\nimport _ \"example.com/m/a\"\n",
		"c/c.go":              "package c\n",
		"c/c_test.go":         "package c\n\nimport _ \"embed\"\n\n//go:embed testdata/in.json\nvar v string\n",
		"c/testdata/in.json":  "{}",
		"d/d.go":              "package d\n\nimport _ \"example.com/m/c\"\n",
		"e/e_windows.go":      "package e\n\nimport _ \"embed\"\n\n//go:embed win.txt\nvar v string\n",
		"e/e.go":              "package e\n",
		"e/e_test.go":         "//go:build windows\n\npackage e\n",
		"e/win.txt":           "w",
		"f/f.go":              "package f\n\nimport _ \"example.com/m/e\"\n",
	}
	root := writeGoReverse(t, files)
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	lib, tests := embedTruth(t, root)

	// The host list leaves out the windows file, which every build keeps.
	lib["e/win.txt"] = []string{"e"}
	seeds := []string{}
	for name := range files {
		if !strings.HasSuffix(name, ".go") && name != "go.mod" {
			seeds = append(seeds, name)
		}
	}
	slices.Sort(seeds)
	embedded, err := GoEmbeddedPaths(context.Background(), repo, seeds, defaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{}
	for _, name := range seeds {
		if len(lib[name])+len(tests[name]) > 0 {
			want = append(want, name)
		}
	}
	if !slices.Equal(embedded, want) || len(want) != 9 {
		t.Fatalf("embedded %v, go list %v", embedded, want)
	}

	folders := map[string][]string{
		"a": {"a 0 false", "b 1 false"},
		"c": {"c 0 true"},
		"e": {"e 0 false", "f 1 false"},
	}
	check := func(seed string) {
		t.Helper()
		got := affectedGoSeeds(t, root, seed)
		dir, _, _ := strings.Cut(seed, "/")
		if !slices.Equal(goFolders(got.GoPackages), folders[dir]) || len(got.Stoppers) != 0 || len(got.Unread) != 0 {
			t.Errorf("%s: packages %v stoppers %v unread %v", seed, goFolders(got.GoPackages), got.Stoppers, got.Unread)
		}
		_, gone := os.Stat(filepath.Join(root, seed))
		if listed := slices.Contains(filePaths(got.Core), seed); listed != (gone == nil) {
			t.Errorf("%s: in core %v, in tree %v", seed, listed, gone == nil)
		}
	}
	for _, seed := range want {
		check(seed)
	}
	for _, seed := range []string{"a/other.txt", "a/dir/.hidden", "a/dir/nested/z", "a/gone.txt"} {
		if _, err := AffectedGoBuild(context.Background(), repo, "", []string{seed}, nil, defaultLimits()); err == nil {
			t.Errorf("%s: a file no pattern matches was taken", seed)
		}
	}

	// A deleted file still matches its pattern.
	for _, seed := range []string{"a/plain.txt", "a/glob/q.sql", "a/dir/sub/y", "a/every/_under/f", "c/testdata/in.json"} {
		if err := os.Remove(filepath.Join(root, seed)); err != nil {
			t.Fatal(err)
		}
		check(seed)
	}

	// A folder of hidden files alone fails static/* for itself, not for the
	// other changed path.
	hidden := writeGoReverse(t, map[string]string{
		"go.mod":             "module example.com/h\n\ngo 1.21\n",
		"g/g.go":             head + "//go:embed static/*\nvar v string\n",
		"g/static/a.txt":     "a",
		"g/static/sub/.keep": "",
	})
	other, err := os.OpenRoot(hidden)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	both := []string{"g/static/a.txt", "g/static/sub/.keep"}
	matched, err := GoEmbeddedPaths(context.Background(), other, both, defaultLimits())
	if err != nil || !slices.Equal(matched, both[:1]) {
		t.Errorf("with a hidden file beside it: matched %v, %v", matched, err)
	}

	reading, err := ReadGoReading(context.Background(), repo, "linux/amd64/cgo0", defaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		seed              string
		packages, outside []string
	}{
		{"e/win.txt", []string{}, []string{"e/win.txt"}},
		{"e/e_windows.go", []string{}, []string{"e/e_windows.go"}},
		{"e/e_test.go", []string{}, []string{"e/e_test.go"}},
		{"e/gone_windows.go", []string{}, []string{"e/gone_windows.go"}},
		{"e/e.go", []string{"e 0 false", "f 1 false"}, []string{}},
		{"c/c_test.go", []string{"c 0 true"}, []string{}},
		{"a/dir/x", folders["a"], []string{}},
	} {
		once, err := AffectedGoBuild(context.Background(), repo, "linux/amd64/cgo0", []string{c.seed}, nil, defaultLimits())
		if err != nil {
			t.Fatal(err)
		}
		again, err := reading.Affected(context.Background(), []string{c.seed}, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, got := range []AffectedGo{once, again} {
			if got.GoConfig != "linux/amd64/cgo0" || !slices.Equal(goFolders(got.GoPackages), c.packages) || !slices.Equal(got.OutsideBuild, c.outside) {
				t.Errorf("%s: config %q packages %v outside %v", c.seed, got.GoConfig, goFolders(got.GoPackages), got.OutsideBuild)
			}
			if slices.Contains(filePaths(got.Core), "e/e_windows.go") {
				t.Errorf("%s: core %v", c.seed, filePaths(got.Core))
			}
		}
	}
	if _, err := ReadGoReading(context.Background(), repo, "plan9/386/cgo0", defaultLimits()); err == nil {
		t.Error("an unknown build was taken")
	}
}
