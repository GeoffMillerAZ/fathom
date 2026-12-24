package deps_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func lp290Read(t *testing.T, repo fs.FS, name, dialect string) deps.FileDeps {
	t.Helper()
	r, err := deps.New(deps.TrustUnmeasured(dialect))
	if err != nil {
		t.Fatal(err)
	}
	src, err := fs.ReadFile(repo, name)
	if err != nil {
		t.Fatal(err)
	}
	got, err := r.ReadFile(context.Background(), repo, deps.Input{Path: name, Dialect: dialect}, src)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func lp290Edges(got deps.FileDeps) []string {
	var out []string
	for _, e := range got.Edges {
		if e.Kind == deps.KindImport && !e.Implied {
			out = append(out, strings.TrimSpace(string(e.Resolution)+" "+e.To+" "+e.Version))
		}
	}
	slices.Sort(out)
	return out
}

// Every pin of a workspace member is the version npm lists under that member, or none.
func TestWorkspacePinsAgreeWithNpm(t *testing.T) {
	raw, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-90/npm-ls.json")
	if err != nil {
		t.Fatal(err)
	}
	var listed struct {
		Dependencies map[string]struct {
			Dependencies map[string]struct{ Version string }
		}
	}
	if err := json.Unmarshal(raw, &listed); err != nil {
		t.Fatal(err)
	}
	repo := fstest.MapFS{}
	if err := fs.WalkDir(os.DirFS("testdata/npm-workspace"), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile("testdata/npm-workspace/" + p)
		repo[p] = &fstest.MapFile{Data: data}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		member, pkg string
		pinned      bool
	}{{"a", "alpha", true}, {"b", "alpha", true}, {"c", "gamma", false}} {
		name := "packages/" + c.member + "/index.js"
		repo[name] = &fstest.MapFile{Data: []byte("require('" + c.pkg + "');\n")}
		want := ""
		if c.pinned {
			want = listed.Dependencies["@sample/"+c.member].Dependencies[c.pkg].Version
		}
		got := lp290Read(t, repo, name, "javascript")
		if w := strings.TrimSpace("external npm:" + c.pkg + " " + want); !slices.Equal(lp290Edges(got), []string{w}) {
			t.Errorf("%s: %q, want %q (%+v)", c.member, lp290Edges(got), w, got.Unknowns)
		}
	}
}

func TestPythonStandardModuleBeatsSibling(t *testing.T) {
	for _, c := range []struct {
		src  string
		edge bool
	}{
		{"import typing\n", false},
		{"#!/usr/bin/env python\nimport typing\n", true},
		{"import typing\nif __name__ == \"__main__\":\n    pass\n", true},
	} {
		repo := fstest.MapFS{"pkg/__init__.py": {}, "pkg/typing.py": {}, "pkg/app.py": {Data: []byte(c.src)}}
		got := lp290Read(t, repo, "pkg/app.py", "python")
		edge := slices.ContainsFunc(got.Edges, func(e deps.Edge) bool { return e.To == "pkg/typing.py" })
		named := slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool {
			return u.Raw == "typing" && (u.Code == deps.UnknownMissingConfig) == c.edge
		})
		if edge != c.edge || !named {
			t.Errorf("%q: edge %t, %+v", c.src, edge, got.Unknowns)
		}
	}
}

func TestGodotEmbeddedScriptPreload(t *testing.T) {
	scene := `[gd_scene load_steps=2 format=3]

[sub_resource type="GDScript" id="GDScript_1"]
script/source = "extends \"res://base.gd\"
# preload(\"res://comment.gd\")
var s = \"preload('res://text.gd')\"
const A = preload(\"res://a.gd\")
var B = load( 'b.gd' )
func f(p): return load(p)
"

[node name="N" type="Node"]
`
	repo := fstest.MapFS{"project.godot": {}, "base.gd": {}, "a.gd": {}, "scenes/b.gd": {}, "scenes/x.tscn": {Data: []byte(scene)}}
	got := lp290Read(t, repo, "scenes/x.tscn", "godot")
	if want := []string{"file a.gd", "file base.gd", "file scenes/b.gd"}; !slices.Equal(lp290Edges(got), want) {
		t.Fatalf("edges %q, want %q", lp290Edges(got), want)
	}
	if got.Complete || len(got.Unknowns) != 1 || got.Unknowns[0].Code != deps.UnknownDynamicImport || got.Unknowns[0].Line != 9 {
		t.Fatalf("unknowns %+v", got.Unknowns)
	}
}

func TestGoVendorFolderReadsModulesList(t *testing.T) {
	const mod = "module example.com/app\ngo 1.21\nrequire example.org/lib v1.2.0\n"
	const list = "# example.org/lib v1.2.0\n## explicit; go 1.20\nexample.org/lib/sub\n"
	repo := fstest.MapFS{
		"go.mod":                          {Data: []byte(mod)},
		"vendor/modules.txt":              {Data: []byte(list)},
		"vendor/example.org/lib/sub/s.go": {Data: []byte("package sub\n")},
		"inner/i.go":                      {Data: []byte("package inner\n")},
		"main.go":                         {Data: []byte("package main\nimport (\n\"fmt\"\n\"example.com/app/inner\"\n\"example.org/lib/sub\"\n)\n")},
	}
	got := lp290Read(t, repo, "main.go", "go")
	want := []string{"directory inner", "directory vendor/example.org/lib/sub", "external go:example.org/lib+example.org/lib/sub v1.2.0", "runtime go:fmt"}
	if !slices.Equal(lp290Edges(got), want) || !got.Complete {
		t.Fatalf("edges %q, want %q (%+v)", lp290Edges(got), want, got.Unknowns)
	}
	// A list that disagrees with go.mod is no source of truth.
	repo["vendor/modules.txt"] = &fstest.MapFile{Data: []byte(strings.Replace(list, "v1.2.0", "v1.1.0", 1))}
	if got := lp290Read(t, repo, "main.go", "go"); got.Complete || len(lp290Edges(got)) != 0 {
		t.Fatalf("stale list: %q", lp290Edges(got))
	}
}

func TestLockfileChangesOfSourceAndUnreadVersions(t *testing.T) {
	lock := func(git, host, sum, version string) []byte {
		return []byte(`{"lockfileVersion":3,"packages":{"":{},
"node_modules/g":{"version":"1.0.0","resolved":"git+ssh://git@code.example/o/g.git#` + git + `"},
"node_modules/h":{"version":"1.0.0","resolved":"https://` + host + `/h/-/h-1.0.0.tgz","integrity":"sha512-` + sum + `"},
"node_modules/v":{"version":"` + version + `"}}}`)
	}
	got, err := json.Marshal(deps.DiffLockfiles("package-lock.json", lock("aaaa", "one.example", "AA", "1.0.0"), lock("bbbb", "two.example", "BB", "1.0")))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"removed":[]`, `"changed":[]`, `"commit_changed":[{"name":"g","version":"1.0.0"}]`,
		`"host_changed":[{"name":"h","version":"1.0.0"}]`, `"integrity_changed":[{"name":"h","version":"1.0.0"}]`,
		`"reason":"not-a-version"`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("want %s in %s", want, got)
		}
	}
	for _, value := range []string{"aaaa", "bbbb", "example", "sha512"} {
		if strings.Contains(string(got), value) {
			t.Errorf("value %s in output", value)
		}
	}
}

// A workspace root that covers a member is the only source of its pins, even when it cannot be read.
func TestWorkspaceMemberNeverFallsBackToItsOwnLockfile(t *testing.T) {
	const root = `{"workspaces":["packages/*"]}`
	const dep = `{"name":"@sample/a","dependencies":{"alpha":"1.0.0"}}`
	const own = `{"lockfileVersion":3,"packages":{"":{"dependencies":{"alpha":"1.0.0"}},"node_modules/alpha":{"version":"1.0.0"}}}`
	for _, c := range []struct {
		name, manifest, lock, at string
		pinned                   bool
	}{
		{"no root lockfile", root, "", "package-lock.json", false},
		{"unparseable root lockfile", root, "{", "package-lock.json", false},
		{"member not listed", root, `{"lockfileVersion":3,"packages":{"":{}}}`, "package-lock.json", false},
		{"unparseable root manifest", "{", "", "alpha", false},
		{"folder outside the workspaces", `{"workspaces":["other/*"]}`, "", "", true},
	} {
		repo := fstest.MapFS{
			"package.json":                 {Data: []byte(c.manifest)},
			"packages/a/package.json":      {Data: []byte(dep)},
			"packages/a/package-lock.json": {Data: []byte(own)},
			"packages/a/index.js":          {Data: []byte("require('alpha');\n")},
		}
		if c.lock != "" {
			repo["package-lock.json"] = &fstest.MapFile{Data: []byte(c.lock)}
		}
		got := lp290Read(t, repo, "packages/a/index.js", "javascript")
		pinned := slices.ContainsFunc(got.Edges, func(e deps.Edge) bool { return e.Version != "" })
		named := c.at == "" || slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Raw == c.at })
		if pinned != c.pinned || !named {
			t.Errorf("%s: pinned %t, %q, %+v", c.name, pinned, lp290Edges(got), got.Unknowns)
		}
	}
}
