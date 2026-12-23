package compose

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func stitchRoot(t *testing.T, name string, files map[string]string) Root {
	t.Helper()
	dir := t.TempDir()
	for p, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	repo, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repo.Close() })
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	tree, g, err := Load(context.Background(), repo, LoadOptions{ReadOptions: ReadOptions{
		Kinds: Kinds{Deps: true}, Reader: reader,
		Limits: Limits{Entries: 100, Files: 100, Bytes: 1 << 20, FileBytes: 1 << 20},
	}})
	if err != nil {
		t.Fatal(err)
	}
	return Root{Name: name, FS: repo.FS(), Tree: tree, Graph: g}
}

// crossArcs lists the arcs that join two roots, root names included.
func crossArcs(t *testing.T, roots ...Root) []string {
	t.Helper()
	g, err := StitchRoots(roots)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, a := range g.Digraph().Arcs {
		from, _, _ := strings.Cut(a.From, ":")
		to, _, _ := strings.Cut(a.To, ":")
		if from != to {
			out = append(out, a.From+" "+a.To)
		}
	}
	slices.Sort(out)
	return out
}

func stitchConsumers(t *testing.T, name string) []Root {
	return []Root{
		stitchRoot(t, name, map[string]string{
			"go.mod":  "module example.com/app\n\ngo 1.22\n\nrequire example.com/lib v1.0.0\n",
			"main.go": "package main\n\nimport _ \"example.com/lib/sub\"\n\nfunc main() {}\n",
		}),
		stitchRoot(t, "web", map[string]string{
			"package.json": `{"name":"app","dependencies":{"@acme/util":"workspace:*"}}`,
			"index.ts":     "import \"@acme/util\";\n",
		}),
		stitchRoot(t, "crate", map[string]string{
			"Cargo.toml": "[package]\nname = \"app\"\nedition = \"2021\"\n[dependencies]\nshared_core = \"1.0.0\"\n",
			"src/lib.rs": "use shared_core::Thing;\n",
		}),
	}
}

func stitchProviders(t *testing.T, goModule, npm, cargo string) []Root {
	manifest := func(format, name string) string {
		if name == "" {
			return ""
		}
		return strings.ReplaceAll(format, "NAME", name)
	}
	return []Root{
		stitchRoot(t, "lib", map[string]string{"go.mod": manifest("module NAME\n", goModule), "sub/sub.go": "package sub\n"}),
		stitchRoot(t, "util", map[string]string{"package.json": `{` + manifest(`"name":"NAME"`, npm) + `}`, "index.ts": "export {};\n"}),
		stitchRoot(t, "core", map[string]string{"Cargo.toml": "[package]\n" + manifest("name = \"NAME\"\n", cargo) + "edition = \"2021\"\n", "src/lib.rs": "pub struct Thing;\n"}),
	}
}

func TestStitchRootsExactIdentityOnly(t *testing.T) {
	exact := crossArcs(t, append(stitchConsumers(t, "app"), stitchProviders(t, "example.com/lib", "@acme/util", "shared_core")...)...)
	// Cargo is not admitted, so the crate joins nothing.
	want := []string{"app:f:main.go lib:d:sub/", "web:f:index.ts util:d:./"}
	if !slices.Equal(exact, want) {
		t.Fatalf("exact arcs = %q, want %q", exact, want)
	}
	for name, ids := range map[string][3]string{
		"case":    {"example.com/Lib", "@Acme/util", "Shared_core"},
		"version": {"example.com/lib/v2", "@acme/util-v2", "shared_core2"},
		"near":    {"example.com/li", "acme/util", "shared-core"},
		"absent":  {"", "", ""},
	} {
		got := crossArcs(t, append(stitchConsumers(t, "app"), stitchProviders(t, ids[0], ids[1], ids[2])...)...)
		if len(got) != 0 {
			t.Errorf("%s identities: arcs = %q, want none", name, got)
		}
	}
}

func TestStitchRootsRenameAndOrder(t *testing.T) {
	providers := stitchProviders(t, "example.com/lib", "@acme/util", "shared_core")
	before := crossArcs(t, append(stitchConsumers(t, "app"), providers...)...)
	renamed := append(slices.Clone(providers), stitchConsumers(t, "zz-renamed")...)
	after := crossArcs(t, renamed...)
	for i := range after {
		after[i] = strings.ReplaceAll(after[i], "zz-renamed:", "app:")
	}
	slices.Sort(after)
	if !slices.Equal(before, after) {
		t.Errorf("renamed arcs = %q, want %q", after, before)
	}
}

func TestStitchRootsGaps(t *testing.T) {
	app := stitchConsumers(t, "app")[0]
	lib := func(name string) Root {
		return stitchRoot(t, name, map[string]string{"go.mod": "module example.com/lib\n", "sub/sub.go": "package sub\n"})
	}
	broken := stitchRoot(t, "broken", map[string]string{"package.json": "{"})
	for reason, roots := range map[string][]Root{
		"identity-ambiguous":        {app, lib("one"), lib("two")},
		"identity-unread":           {app, broken},
		"cross-root-target-missing": {app, stitchRoot(t, "empty", map[string]string{"go.mod": "module example.com/lib\n"})},
	} {
		g, err := StitchRoots(roots)
		if err != nil {
			t.Fatal(err)
		}
		if got := g.reasons[stopKey("app:f:main.go", "unresolved-alias", 3)]; got != reason {
			t.Errorf("reason = %q, want %q", got, reason)
		}
	}
	for _, roots := range [][]Root{{app, app}, {{Name: "Bad/Name"}}} {
		if _, err := StitchRoots(roots); err == nil {
			t.Error("want an error")
		}
	}
	g, err := StitchRoots([]Root{app, lib("lib")})
	if err != nil {
		t.Fatal(err)
	}
	if id, err := g.Seed("app:main.go"); err != nil || id != "app:f:main.go" || g.Node(id, 0).Root != "app" {
		t.Errorf("seed = %q, %v", id, err)
	}
	for _, bad := range []string{"main.go", "nope:main.go"} {
		if _, err := g.Seed(bad); err == nil {
			t.Errorf("seed %q: want an error", bad)
		}
	}
}

// One name in two ecosystems is two packages: it neither joins across them nor
// makes the identity ambiguous.
func TestStitchRootsEcosystem(t *testing.T) {
	web := stitchRoot(t, "web", map[string]string{
		"package.json": `{"name":"app","dependencies":{"foo":"1.0.0"}}`,
		"index.ts":     "import \"foo\";\n",
	})
	crate := stitchRoot(t, "crate", map[string]string{"Cargo.toml": "[package]\nname = \"foo\"\n", "src/lib.rs": ""})
	mod := stitchRoot(t, "mod", map[string]string{"go.mod": "module foo\n", "foo.go": "package foo\n"})
	if got := crossArcs(t, web, crate, mod); len(got) != 0 {
		t.Errorf("other ecosystems: arcs = %q, want none", got)
	}
	npm := stitchRoot(t, "npm", map[string]string{"package.json": `{"name":"foo"}`})
	want := []string{"web:f:index.ts npm:d:./"}
	if got := crossArcs(t, web, crate, mod, npm); !slices.Equal(got, want) {
		t.Errorf("same ecosystem: arcs = %q, want %q", got, want)
	}
}

// Two require paths that cover one import leave the module undecided.
func TestStitchRootsNestedRequires(t *testing.T) {
	app := stitchRoot(t, "app", map[string]string{
		"go.mod":  "module example.com/app\n\ngo 1.22\n\nrequire (\n\texample.com/lib v1.0.0\n\texample.com/lib/sub v1.0.0\n)\n",
		"main.go": "package main\n\nimport _ \"example.com/lib/sub\"\n\nfunc main() {}\n",
	})
	for module, reason := range map[string]string{
		"example.com/lib":     "identity-ambiguous",
		"example.com/lib/sub": "cross-root-target-missing", // the module root holds no package
		"example.com/other":   "",
	} {
		g, err := StitchRoots([]Root{app, stitchRoot(t, "lib", map[string]string{"go.mod": "module " + module + "\n", "sub/sub.go": "package sub\n"})})
		if err != nil {
			t.Fatal(err)
		}
		if got := g.reasons[stopKey("app:f:main.go", "unresolved-alias", 3)]; got != reason {
			t.Errorf("%s: reason = %q, want %q", module, got, reason)
		}
	}
}

// A folder with its own go.mod, at the imported package or above it, is not
// part of the module around it.
func TestStitchRootsNestedModuleIsNotInTheOuterOne(t *testing.T) {
	for imported, files := range map[string]map[string]string{
		"example.com/lib/sub":      {"sub/go.mod": "module example.com/tools\n", "sub/sub.go": "package sub\n"},
		"example.com/lib/sub/deep": {"sub/go.mod": "module example.com/tools\n", "sub/deep/deep.go": "package deep\n"},
	} {
		app := stitchRoot(t, "app", map[string]string{
			"go.mod":  "module example.com/app\n\ngo 1.22\n\nrequire example.com/lib v1.0.0\n",
			"main.go": "package main\n\nimport _ \"" + imported + "\"\n\nfunc main() {}\n",
		})
		files["go.mod"] = "module example.com/lib\n"
		lib := stitchRoot(t, "lib", files)
		g, err := StitchRoots([]Root{app, lib})
		if err != nil {
			t.Fatal(err)
		}
		if got := g.reasons[stopKey("app:f:main.go", "unresolved-alias", 3)]; got != "cross-root-target-missing" {
			t.Errorf("%s: reason = %q", imported, got)
		}
		if got := crossArcs(t, app, lib); len(got) != 0 {
			t.Errorf("%s: arcs = %q, want none", imported, got)
		}
	}
}

// The match reads the ecosystem and name of the written target: a seeded pair
// of one name in two ecosystems, or names that differ only in case, join
// nothing, and an unpinned Go import takes the longest declared module.
func TestMatchRootPackages(t *testing.T) {
	app := stitchRoot(t, "app", map[string]string{
		"go.mod":       "module example.com/app\n",
		"main.go":      "package main\n\nimport _ \"example.com/mono/api/v1\"\n\nfunc main() {}\n",
		"package.json": `{"name":"app","dependencies":{"@acme/util":"1.0.0"}}`,
		"index.ts":     "import \"@acme/util/deep/path\";\n",
	})
	mono := stitchRoot(t, "mono", map[string]string{"go.mod": "module example.com/mono\n", "api/v1/a.go": "package v1\n"})
	api := stitchRoot(t, "api", map[string]string{"go.mod": "module example.com/mono/api\n", "v1/a.go": "package v1\n"})
	util := stitchRoot(t, "util", map[string]string{"package.json": `{"name":"@acme/util"}`})
	describe := func(roots ...Root) []string {
		var out []string
		for _, m := range MatchRootPackages(roots) {
			out = append(out, strings.TrimRight(strings.Join([]string{m.File, m.Target, m.Dir, m.Pin, m.Reason}, " "), " "))
		}
		return out
	}
	// A required module does not hide a longer one that a root declares.
	required := stitchRoot(t, "req", map[string]string{
		"go.mod":  "module example.com/req\n\ngo 1.22\n\nrequire example.com/lib v1.0.0\n",
		"go.sum":  "example.com/lib v1.0.0 h1:47DEQpj8HBSa+/TImW+5JCeuQeRkm5NMpJWZG3hSuFU=\n",
		"main.go": "package main\n\nimport _ \"example.com/lib/sub/p\"\n\nfunc main() {}\n",
	})
	outer := stitchRoot(t, "outer", map[string]string{"go.mod": "module example.com/lib\n", "sub/p/p.go": "package p\n"})
	inner := stitchRoot(t, "inner", map[string]string{"go.mod": "module example.com/lib/sub\n", "p/p.go": "package p\n"})
	for name, tc := range map[string]struct {
		roots []Root
		want  []string
	}{
		"longest": {[]Root{app, mono, api, util}, []string{"index.ts util . 1.0.0", "main.go api v1"}},
		"shorter": {[]Root{app, mono}, []string{"main.go mono api/v1"}},
		"two declare": {[]Root{app, api, stitchRoot(t, "copy", map[string]string{"go.mod": "module example.com/mono/api\n"})},
			[]string{"main.go    identity-ambiguous"}},
		"other ecosystem": {[]Root{app, stitchRoot(t, "crate", map[string]string{"Cargo.toml": "[package]\nname = \"@acme/util\"\n"})}, nil},
		"fixture": {[]Root{app, util, stitchRoot(t, "other", map[string]string{"package.json": `{"name":"other"}`, "test/fixtures/x/package.json": `{"name":"@acme/util"}`})},
			[]string{"index.ts util . 1.0.0"}},
		"member": {[]Root{app, stitchRoot(t, "ws", map[string]string{"package.json": `{"workspaces":["packages/*"]}`, "packages/u/package.json": `{"name":"@acme/util"}`})},
			[]string{"index.ts ws packages/u 1.0.0"}},
		"not a member": {[]Root{app, stitchRoot(t, "ex", map[string]string{"package.json": `{}`, "examples/u/package.json": `{"name":"@acme/util"}`})},
			[]string{"index.ts   1.0.0 identity-not-member"}},
		"required, longer declared": {[]Root{required, outer, inner}, []string{"main.go inner p v1.0.0"}},
		"required, longer alone":    {[]Root{required, inner}, []string{"main.go inner p v1.0.0"}},
		"case":                      {[]Root{app, stitchRoot(t, "upper", map[string]string{"go.mod": "module example.com/Mono\n", "package.json": `{"name":"@Acme/util"}`})}, nil},
	} {
		got := describe(tc.roots...)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
	g, err := StitchRoots([]Root{app, util})
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range g.ArcsOut(g.Digraph().Arcs) {
		cross := a.To == "util:d:./"
		if cross != (a.VersionMatch == "unknown" && a.Pin != nil && *a.Pin == "1.0.0") {
			t.Errorf("arc %s %s: version_match = %q", a.From, a.To, a.VersionMatch)
		}
	}
}

// Only a go.mod below the providing module ends it: the module's own go.mod
// and one above it do not.
func TestStitchRootsModuleBelowItsRoot(t *testing.T) {
	app := stitchRoot(t, "app", map[string]string{
		"go.mod":  "module example.com/app\n\ngo 1.22\n\nrequire example.com/lib v1.0.0\n",
		"main.go": "package main\n\nimport _ \"example.com/lib\"\n\nfunc main() {}\n",
	})
	lib := stitchRoot(t, "lib", map[string]string{
		"a/go.mod":   "module example.com/other\n",
		"a/b/go.mod": "module example.com/lib\n",
		"a/b/b.go":   "package lib\n",
	})
	if got, want := crossArcs(t, app, lib), []string{"app:f:main.go lib:d:a/b/"}; !slices.Equal(got, want) {
		t.Errorf("arcs = %q, want %q", got, want)
	}
}
