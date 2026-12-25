package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestWorkspaceMemberImports(t *testing.T) {
	file := func(s string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(s)} }
	const errorsPkg = `{"name":"@x/errors","version":"1.2.0","exports":"./src/index.ts"}`
	app := func(spec string) string {
		return `{"name":"@x/app","dependencies":{"@x/errors":"` + spec + `"}}`
	}
	tree := func(root, spec, member string, more map[string]string) fstest.MapFS {
		repo := fstest.MapFS{
			"package.json":                 file(root),
			"packages/errors/package.json": file(member),
			"packages/errors/src/index.ts": {},
			"packages/errors/src/other.ts": {},
			"packages/errors/index.ts":     {},
			"packages/app/package.json":    file(app(spec)),
		}
		for name, data := range more {
			repo[name] = file(data)
		}
		return repo
	}
	const array = `{"workspaces":["packages/*"]}`
	const object = `{"workspaces":{"packages":["packages/*"]}}`
	const pnpm = "packages:\n  - 'packages/*'\n"
	const found = "packages/errors/src/index.ts"
	for _, c := range []struct {
		name, root, spec, member, request string
		more                              map[string]string
		want                              string
		code                              deps.UnknownCode
	}{
		{name: "npm array", root: array, spec: "1.2.0", want: found},
		{name: "npm object", root: object, spec: "*", want: found},
		{name: "pnpm file", root: `{}`, spec: "workspace:*", more: map[string]string{"pnpm-workspace.yaml": pnpm}, want: found},
		{name: "workspace range", root: array, spec: "workspace:^1.0.0", want: found},
		{name: "main", root: array, spec: "*", member: `{"name":"@x/errors","main":"src/other.js"}`, want: "packages/errors/src/other.ts"},
		{name: "no entry", root: array, spec: "*", member: `{"name":"@x/errors"}`, want: "packages/errors/index.ts"},
		{name: "subpath", root: array, spec: "*", member: `{"name":"@x/errors"}`, request: "@x/errors/src/other", want: "packages/errors/src/other.ts",
			more: map[string]string{"packages/app/tsconfig.json": `{"compilerOptions":{"moduleResolution":"bundler"}}`}},
		{name: "es module subpath", root: array, spec: "*", member: `{"name":"@x/errors"}`, request: "@x/errors/src/other", code: deps.UnknownUnresolvedAlias,
			more: map[string]string{"packages/app/package.json": `{"type":"module","dependencies":{"@x/errors":"*"}}`}},
		{name: "negated glob", root: `{"workspaces":["packages/*","!packages/errors"]}`, spec: "*", code: deps.UnknownUnresolvedAlias},
		{name: "pnpm negated glob", root: `{}`, spec: "workspace:*", more: map[string]string{"pnpm-workspace.yaml": "packages: ['!packages/errors', 'packages/*']\n"}, code: deps.UnknownUnresolvedAlias},
		{name: "negation elsewhere", root: `{"workspaces":["packages/*","!packages/old"]}`, spec: "*", want: found},
		{name: "pnpm registry spec", root: `{}`, spec: "*", more: map[string]string{"pnpm-workspace.yaml": pnpm}, code: deps.UnknownUnresolvedAlias},
		{name: "pnpm file without packages", root: array, spec: "*", more: map[string]string{"pnpm-workspace.yaml": "onlyBuiltDependencies: []\n"}, code: deps.UnknownUnresolvedAlias},
		{name: "pnpm file without packages, version", root: array, spec: "1.2.0", more: map[string]string{"pnpm-workspace.yaml": ""}, code: deps.UnknownUnresolvedAlias},
		{name: "pnpm file ends the search", root: array, spec: "*", more: map[string]string{"packages/pnpm-workspace.yaml": "packages: ['other']\n"}, code: deps.UnknownUnresolvedAlias},
		{name: "registry range", root: array, spec: "^1.2.0", code: deps.UnknownUnresolvedAlias},
		{name: "other version", root: array, spec: "1.1.0", code: deps.UnknownUnresolvedAlias},
		{name: "alias spec", root: array, spec: "workspace:@x/other@*", code: deps.UnknownUnresolvedAlias},
		{name: "undeclared by importer", root: array, spec: "", code: deps.UnknownUnresolvedAlias},
		{name: "build output", root: array, spec: "*", member: `{"name":"@x/errors","exports":"./dist/index.js"}`, code: deps.UnknownUnresolvedAlias},
		{name: "build main", root: array, spec: "*", member: `{"name":"@x/errors","main":"dist/index.js"}`, code: deps.UnknownUnresolvedAlias},
		{name: "shared name", root: array, spec: "*", more: map[string]string{"packages/twin/package.json": errorsPkg}, code: deps.UnknownUnresolvedAlias},
		{name: "no root", root: `{}`, spec: "*", code: deps.UnknownUnresolvedAlias},
		{name: "importer outside", root: `{"workspaces":["packages/errors"]}`, spec: "*", code: deps.UnknownUnresolvedAlias},
		{name: "unread pattern", root: `{"workspaces":["packages/{errors,app}"]}`, spec: "*", code: deps.UnknownUnsupportedConstruct},
		{name: "bad pnpm file", root: array, spec: "*", more: map[string]string{"pnpm-workspace.yaml": "packages: [\n"}, code: deps.UnknownParseError},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.member == "" {
				c.member = errorsPkg
			}
			if c.request == "" {
				c.request = "@x/errors"
			}
			repo := tree(c.root, c.spec, c.member, c.more)
			got := readTSJSFixture(t, repo, "packages/app/main.ts", "typescript", `import x from "`+c.request+`";`, deps.TrustUnmeasured("typescript"))
			targets := tsjsTargets(got, deps.KindImport)
			if c.want != "" {
				if !slices.Equal(targets, []string{c.want}) || len(got.Unknowns) != 0 {
					t.Fatalf("targets %v, want %s: %+v", targets, c.want, got)
				}
				return
			}
			if len(targets) != 0 || !slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == c.code }) {
				t.Fatalf("want unknown %s: %+v", c.code, got)
			}
		})
	}
}
