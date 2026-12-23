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
	want := []string{"app:f:main.go lib:d:sub/", "crate:f:src/lib.rs core:d:./", "web:f:index.ts util:d:./"}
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
		"example.com/lib/sub": "identity-ambiguous",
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
