package compose

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func computeNeededAt(t *testing.T, root, target string) (Needed, error) {
	t.Helper()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repo.Close() })
	tree, b, err := Load(context.Background(), repo, LoadOptions{ReadOptions: ReadOptions{
		Kinds: NeededKinds(), Limits: defaultLimits(), Reader: reader}})
	if err != nil {
		t.Fatal(err)
	}
	return ComputeNeeded(repo.FS(), tree, b, target)
}

// neededLines is each file as "path reason from,from".
func neededLines(n Needed) []string {
	out := []string{}
	for _, f := range n.Files {
		var chain []string
		for _, a := range f.Chain {
			chain = append(chain, strings.TrimPrefix(a.From, "f:"))
		}
		out = append(out, f.Path+" "+f.Reason+" "+strings.Join(chain, ","))
	}
	return out
}

func TestComputeNeededKeepsImportsAndConfiguration(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"package.json":  `{"name":"x"}`,
		"tsconfig.json": "{\n // c\n \"compilerOptions\": {\"module\": \"commonjs\",},\n}",
		"src/a.ts":      "import './b';\nimport './c';\n",
		"src/b.ts":      "import './c';\n",
		"src/c.ts":      "export {};\n",
		"src/d.ts":      "import './a';\n",
	})
	got, err := computeNeededAt(t, root, "src/a.ts")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"package.json configuration src/a.ts",
		"src/b.ts import src/a.ts",
		"src/c.ts import src/a.ts",
		"tsconfig.json configuration src/a.ts",
	}
	if got.Set != NeededComplete || len(got.Stoppers) != 0 || !slices.Equal(neededLines(got), want) {
		t.Errorf("set %s stoppers %+v files %q", got.Set, got.Stoppers, neededLines(got))
	}
}

func TestComputeNeededFollowsExtendsAndStaysUnproven(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"tsconfig.json":  `{"extends":"./conf/base"}`,
		"conf/base.json": `{"extends":["./root.json","some-package/tsconfig"]}`,
		"conf/root.json": `{}`,
		"a.ts":           "export {};\n",
	})
	got, err := computeNeededAt(t, root, "a.ts")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"conf/base.json configuration a.ts,tsconfig.json",
		"conf/root.json configuration a.ts,tsconfig.json,conf/base.json",
		"tsconfig.json configuration a.ts",
	}
	if !slices.Equal(neededLines(got), want) {
		t.Errorf("files %q", neededLines(got))
	}
	var codes []string
	for _, s := range got.Stoppers {
		for _, st := range s.Stops {
			codes = append(codes, s.ID+" "+st.Code)
		}
	}
	if got.Set != NeededUnproven || !slices.Contains(codes, "f:conf/base.json "+stopExtends) {
		t.Errorf("set %s stoppers %q", got.Set, codes)
	}
}

// A parent named by package that the tree holds, with its own parents, is as
// known as a parent named by path.
func TestComputeNeededFollowsAPackageNamedParent(t *testing.T) {
	root := writeRollupTree(t, map[string]string{
		"package.json":               `{"name":"root","workspaces":["packages/*"],"devDependencies":{"conf":"workspace:*"}}`,
		"tsconfig.json":              `{"extends":"conf/base.json"}`,
		"packages/conf/package.json": `{"name":"conf"}`,
		"packages/conf/base.json":    `{"compilerOptions":{"strict":true}}`,
		"a.ts":                       "export {};\n",
	})
	got, err := computeNeededAt(t, root, "a.ts")
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, f := range got.Files {
		files = append(files, f.Path)
	}
	if got.Set != NeededComplete || !slices.Contains(files, "packages/conf/base.json") || !slices.Contains(files, "packages/conf/package.json") {
		t.Errorf("set %s stoppers %+v files %q", got.Set, got.Stoppers, files)
	}
}

func TestComputeNeededNamesStoppers(t *testing.T) {
	root := writeRollupTree(t, map[string]string{"a.js": "import './gone.js';\n"})
	got, err := computeNeededAt(t, root, "a.js")
	if err != nil {
		t.Fatal(err)
	}
	if got.Set != NeededUnproven || len(got.Stoppers) != 1 || got.Stoppers[0].ID != "f:a.js" {
		t.Errorf("set %s stoppers %+v", got.Set, got.Stoppers)
	}
}

func TestComputeNeededRefusesOtherTargets(t *testing.T) {
	root := writeRollupTree(t, map[string]string{"a.py": "import b\n", "a.ts": ""})
	for _, target := range []string{"a.py", "gone.ts", "../a.ts"} {
		var input InputError
		if _, err := computeNeededAt(t, root, target); !errors.As(err, &input) {
			t.Errorf("%s: %v", target, err)
		}
	}
}
