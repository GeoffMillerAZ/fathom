package deps_test

import (
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func tsjsTree(files map[string]string, links map[string]string) fstest.MapFS {
	repo := fstest.MapFS{}
	for name, data := range files {
		repo[name] = &fstest.MapFile{Data: []byte(data)}
	}
	for name, target := range links {
		repo[name] = &fstest.MapFile{Data: []byte(target), Mode: fs.ModeSymlink}
	}
	return repo
}

// tsjsAnswer is each import edge and unknown of name, one line each.
func tsjsAnswer(t *testing.T, repo fs.FS, name string) []string {
	t.Helper()
	var got []string
	out := read(t, repo, name)
	for _, e := range out.Edges {
		if e.Kind == deps.KindImport {
			line := strings.TrimSpace(e.To + " " + e.Version)
			if e.Implied {
				line += " implied"
			}
			got = append(got, line)
		}
	}
	for _, u := range out.Unknowns {
		if u.Code != deps.UnknownExternalUnpinned {
			got = append(got, "unknown "+string(u.Code))
		}
	}
	slices.Sort(got)
	return got
}

func TestPackageImportsSurviveALink(t *testing.T) {
	const src = "import 'react'\n"
	files := func(more map[string]string) map[string]string {
		out := map[string]string{"package.json": `{"name":"app","dependencies":{"react":"^18"}}`, "src/a.ts": src}
		for name, data := range more {
			out[name] = data
		}
		return out
	}
	external := []string{"npm:react"}
	unsupported := []string{"unknown unsupported-construct"}
	for _, c := range []struct {
		name  string
		files map[string]string
		links map[string]string
		want  []string
	}{
		{name: "broken link", links: map[string]string{".claude/skills/x": "../../gone"}, want: external},
		{name: "link to a folder", files: map[string]string{"skills/a.md": ""}, links: map[string]string{".claude/skills/x": "../../skills"}, want: external},
		{name: "link outside the tree", links: map[string]string{"x": "../../elsewhere"}, want: external},
		{name: "link to a file", links: map[string]string{"x.ts": "src/a.ts"}, want: external},
		{name: "manifest link", files: map[string]string{"m.json": `{"name":"other"}`}, links: map[string]string{"sub/package.json": "../m.json"}, want: external},
		{name: "manifest link names it", files: map[string]string{"m.json": `{"name":"react"}`}, links: map[string]string{"sub/package.json": "../m.json"}, want: []string{"unknown unresolved-alias"}},
		{name: "manifest link broken", links: map[string]string{"sub/package.json": "../m.json"}, want: unsupported},
		{name: "manifest link outside", links: map[string]string{"sub/package.json": "../../m.json"}, want: unsupported},
		{name: "refused folder name", files: map[string]string{"a\nb/x.md": ""}, want: external},
		{name: "name in a refused folder", files: map[string]string{"a\nb/package.json": `{"name":"react"}`}, want: []string{"unknown unresolved-alias"}},
	} {
		if got := tsjsAnswer(t, tsjsTree(files(c.files), c.links), "src/a.ts"); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTSJSWorkspaceLinkMember(t *testing.T) {
	files := map[string]string{
		"package.json":              `{"workspaces":["packages/*"]}`,
		"packages/app/a.ts":         "import '@x/lib'\nimport 'react'\n",
		"packages/app/package.json": `{"name":"app","dependencies":{"@x/lib":"*","react":"^18"}}`,
		"packages/lib/package.json": `{"name":"@x/lib"}`,
		"packages/lib/index.ts":     "",
		"other/lib/package.json":    `{"name":"@x/lib"}`,
	}
	got := tsjsAnswer(t, tsjsTree(files, map[string]string{"packages/two": "../other/lib"}), "packages/app/a.ts")
	if want := []string{"npm:react", "unknown missing-config", "unknown unresolved-alias"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestTSJSConfigLockPins(t *testing.T) {
	const pnpm = `lockfileVersion: '9.0'
catalogs:
  default:
    c: {specifier: ^2, version: 2.1.0}
importers:
  .:
    dependencies:
      a: {specifier: ^1, version: 1.4.0(b@2.0.0)}
      c: {specifier: 'catalog:', version: 2.1.0}
      d: {specifier: 'npm:real@^3', version: real@3.0.1}
      e: {specifier: 'link:../e', version: link:../e}
      f: {specifier: ^9, version: 9.0.0}
`
	const v5 = `lockfileVersion: 5.4
specifiers:
  a: ^1
  d: npm:real@^3
dependencies:
  a: 1.4.0_b@2.0.0
  d: /real/3.0.1
`
	const classic = `# yarn lockfile v1

a@^1:
  version "1.4.0"
  resolved "https://registry.example/a.tgz"

"d@npm:real@^3":
  version "3.0.1"
  resolved "https://registry.example/real.tgz"

"e@git+https://example/e.git":
  version "1.0.0"
`
	const berry = `__metadata:
  version: 8
"a@npm:^1":
  version: 1.4.0
  resolution: "a@npm:1.4.0"
"d@npm:real@^3":
  version: 3.0.1
  resolution: "real@npm:3.0.1"
"app@workspace:.":
  version: 0.0.0-use.local
  resolution: "app@workspace:."
  dependencies:
    a: "npm:^1"
    d: "npm:real@^3"
`
	manifest := func(deps, more string) string { return `{"name":"app","dependencies":{` + deps + `}` + more + `}` }
	const two = `"a":"^1","d":"npm:real@^3"`
	const catalog = "catalog:\n  c: ^2\n"
	for _, c := range []struct {
		name, manifest, request string
		files                   map[string]string
		want                    []string
	}{
		{"pnpm", manifest(`"a":"^1"`, ""), "a", map[string]string{"pnpm-lock.yaml": pnpm}, []string{"npm:a 1.4.0"}},
		{"pnpm catalog", manifest(`"c":"catalog:"`, ""), "c", map[string]string{"pnpm-lock.yaml": pnpm, "pnpm-workspace.yaml": catalog}, []string{"npm:c 2.1.0"}},
		{"pnpm stale catalog", manifest(`"c":"catalog:"`, ""), "c", map[string]string{"pnpm-lock.yaml": pnpm, "pnpm-workspace.yaml": "catalog:\n  c: ^3\n"}, []string{"npm:c"}},
		{"pnpm alias", manifest(`"d":"npm:real@^3"`, ""), "d", map[string]string{"pnpm-lock.yaml": pnpm}, []string{"npm:real 3.0.1"}},
		{"pnpm link", manifest(`"e":"link:../e"`, ""), "e", map[string]string{"pnpm-lock.yaml": pnpm}, []string{"npm:e"}},
		{"pnpm other range", manifest(`"f":"^8"`, ""), "f", map[string]string{"pnpm-lock.yaml": pnpm}, []string{"npm:f"}},
		{"pnpm 5", manifest(two, ""), "a", map[string]string{"pnpm-lock.yaml": v5}, []string{"npm:a 1.4.0"}},
		{"pnpm 5 alias", manifest(two, ""), "d", map[string]string{"pnpm-lock.yaml": v5}, []string{"npm:real 3.0.1"}},
		{"classic", manifest(two, ""), "a", map[string]string{"yarn.lock": classic}, []string{"npm:a 1.4.0"}},
		{"classic alias", manifest(two, ""), "d", map[string]string{"yarn.lock": classic}, []string{"npm:real 3.0.1"}},
		{"classic git", manifest(`"e":"git+https://example/e.git"`, ""), "e", map[string]string{"yarn.lock": classic}, []string{"npm:e"}},
		{"classic other range", manifest(`"a":"^2"`, ""), "a", map[string]string{"yarn.lock": classic}, []string{"npm:a"}},
		{"classic resolutions", manifest(`"a":"^1"`, `,"resolutions":{"x/a":"2"}`), "a", map[string]string{"yarn.lock": classic}, []string{"npm:a"}},
		{"berry", manifest(two, ""), "a", map[string]string{"yarn.lock": berry}, []string{"npm:a 1.4.0"}},
		{"berry alias", manifest(two, ""), "d", map[string]string{"yarn.lock": berry}, []string{"npm:real 3.0.1"}},
		{"two managers", manifest(two, ""), "a", map[string]string{"yarn.lock": classic, "pnpm-lock.yaml": pnpm}, []string{"npm:a"}},
		{"packageManager", manifest(two, `,"packageManager":"yarn@1.22.0"`), "a", map[string]string{"yarn.lock": classic, "pnpm-lock.yaml": pnpm}, []string{"npm:a 1.4.0"}},
		{"bun", manifest(two, ""), "a", map[string]string{"bun.lock": "{}"}, []string{"npm:a"}},
	} {
		files := map[string]string{"package.json": c.manifest, "a.ts": "import '" + c.request + "'\n"}
		for name, data := range c.files {
			files[name] = data
		}
		if got := tsjsAnswer(t, tsjsTree(files, nil), "a.ts"); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// A member of a pnpm or Yarn workspace takes its own importer of the root's lockfile.
	member := map[string]string{
		"package.json":        `{"workspaces":["p/*"]}`,
		"pnpm-workspace.yaml": "packages: ['p/*']\n",
		"pnpm-lock.yaml":      "lockfileVersion: '9.0'\nimporters:\n  .: {}\n  p/m:\n    devDependencies:\n      a: {specifier: ^1, version: 1.2.0}\n",
		"p/m/package.json":    `{"name":"m","devDependencies":{"a":"^1"}}`,
		"p/m/a.ts":            "import 'a'\n",
	}
	if got := tsjsAnswer(t, tsjsTree(member, nil), "p/m/a.ts"); !slices.Equal(got, []string{"npm:a 1.2.0"}) {
		t.Errorf("pnpm member: %q", got)
	}
}

func TestTSJSConfigJSXImportSource(t *testing.T) {
	const jsx = "export const a = <b/>\n"
	config := func(options string) string { return `{"compilerOptions":{` + options + `}}` }
	for _, c := range []struct {
		name, options, src string
		want               []string
	}{
		{"no JSX", `"jsx":"react-jsx","jsxImportSource":"preact"`, "import 'x'\n", []string{"npm:x"}},
		{"source", `"jsx":"react-jsx","jsxImportSource":"preact"`, jsx, []string{"npm:preact/jsx-runtime implied"}},
		{"default", `"jsx":"react-jsxdev"`, jsx, []string{"npm:react/jsx-dev-runtime implied"}},
		{"local", `"jsx":"react-jsx","jsxImportSource":"@/j","paths":{"@/*":["./*"]}`, jsx, []string{"j/jsx-runtime.ts implied"}},
		{"preserve", `"jsx":"preserve","jsxImportSource":"preact"`, jsx, []string{"unknown unsupported-construct"}},
		{"pragma", `"jsx":"react-jsx"`, "/** @jsxImportSource preact */\n" + jsx, []string{"unknown unsupported-construct"}},
		{"classic", `"jsx":"react"`, jsx, nil},
	} {
		repo := tsjsTree(map[string]string{"tsconfig.json": config(c.options), "a.tsx": c.src, "j/jsx-runtime.ts": "", "package.json": `{"name":"app"}`}, nil)
		if got := tsjsAnswer(t, repo, "a.tsx"); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func read(t *testing.T, repo fs.FS, name string) deps.FileDeps {
	t.Helper()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	out, err := reader.ReadFiles(context.Background(), repo, []deps.Input{{Path: name}})
	if err != nil {
		t.Fatal(err)
	}
	return out[0]
}
