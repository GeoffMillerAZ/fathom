package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// A declaration file, or a TypeScript source, that wins type resolution does
// not replace the JavaScript file Node loads. Both are dependencies.
func TestTSJSRuntimeSibling(t *testing.T) {
	repo := fstest.MapFS{
		"lib/a.js": {}, "lib/a.d.ts": {},
		"lib/m.mjs": {}, "lib/m.d.mts": {},
		"lib/c.cjs": {}, "lib/c.d.cts": {},
		"lib/built.js": {}, "lib/built.ts": {},
		"lib/dir/index.js": {}, "lib/dir/index.d.ts": {},
		"lib/only.d.ts":        {},
		"lib/pkg/package.json": {Data: []byte(`{"types":"t.d.ts","main":"real.js"}`)},
		"lib/pkg/t.d.ts":       {}, "lib/pkg/t.js": {}, "lib/pkg/real.js": {},
		"lib/b.ts": {}, "lib/b/index.js": {},
		"lib/d.d.ts": {}, "lib/d.json": {},
		"package.json":  {Data: []byte(`{"name":"me","exports":{"./x":"./lib/a.js"}}`)},
		"tsconfig.json": {Data: []byte(`{"compilerOptions":{"module":"esnext","moduleResolution":"bundler","paths":{"@lib/*":["./lib/*"]}}}`)},
	}
	for _, tc := range []struct {
		name, file, src string
		want            []string
	}{
		{"javascript import", "main.js", `import a from './lib/a.js';`, []string{"lib/a.d.ts", "lib/a.js"}},
		{"javascript require", "main.js", `require('./lib/a');`, []string{"lib/a.d.ts", "lib/a.js"}},
		{"module extension", "main.mjs", `import './lib/m.mjs';`, []string{"lib/m.d.mts", "lib/m.mjs"}},
		{"commonjs extension", "main.cjs", `require('./lib/c.cjs');`, []string{"lib/c.cjs", "lib/c.d.cts"}},
		{"source beside output", "main.js", `import './lib/built.js';`, []string{"lib/built.js", "lib/built.ts"}},
		{"extensionless source beside output", "main.js", `require('./lib/built');`, []string{"lib/built.js", "lib/built.ts"}},
		{"directory", "main.js", `require('./lib/dir');`, []string{"lib/dir/index.d.ts", "lib/dir/index.js"}},
		{"typescript value import", "main.ts", `import a from './lib/a.js';`, []string{"lib/a.d.ts", "lib/a.js"}},
		{"typescript alias", "main.ts", `import a from '@lib/a';`, []string{"lib/a.d.ts", "lib/a.js"}},
		{"typescript source wins", "main.ts", `import './lib/built.js';`, []string{"lib/built.ts"}},
		{"type only import", "main.ts", `import type { A } from './lib/a.js';`, []string{"lib/a.d.ts"}},
		{"type only export", "main.ts", `export type { A } from './lib/a.js';`, []string{"lib/a.d.ts"}},
		{"declaration importer", "main.d.ts", `import a from './lib/a.js';`, []string{"lib/a.d.ts"}},
		{"declaration named", "main.ts", `import './lib/a.d.ts';`, []string{"lib/a.d.ts"}},
		{"jsdoc type", "main.js", "/** @type {import('./lib/a.js').A} */\nlet v;", []string{"lib/a.d.ts"}},
		{"no runtime file", "main.js", `import './lib/only';`, []string{"lib/only.d.ts"}},
		{"main differs from types", "main.js", `require('./lib/pkg');`, []string{"lib/pkg/real.js", "lib/pkg/t.d.ts"}},
		{"directory beside source", "main.js", `require('./lib/b');`, []string{"lib/b.ts", "lib/b/index.js"}},
		{"json beside declaration", "main.js", `require('./lib/d');`, []string{"lib/d.d.ts", "lib/d.json"}},
		{"self reference", "main.js", `require('me/x');`, []string{"lib/a.d.ts", "lib/a.js"}},
		{"type position import", "main.ts", `let v: import('./lib/a.js').A;`, []string{"lib/a.d.ts"}},
		{"type alias import", "main.ts", `type T = typeof import('./lib/a.js');`, []string{"lib/a.d.ts"}},
		{"dynamic value import", "main.ts", `const v: unknown = await import('./lib/a.js');`, []string{"lib/a.d.ts", "lib/a.js"}},
		{"commented type import", "main.ts", `import /* c */ type { A } from './lib/a.js';`, []string{"lib/a.d.ts"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := readTSJSFixture(t, repo, tc.file, "", tc.src, deps.TrustUnmeasured("javascript"))
			targets := tsjsTargets(got, deps.KindImport)
			slices.Sort(targets)
			if !slices.Equal(targets, tc.want) {
				t.Fatalf("targets %v, want %v; unknowns %+v", targets, tc.want, got.Unknowns)
			}
		})
	}
}

// A value import that type resolution sends to a declaration with no
// JavaScript beside it still loads what Node's condition order picks. Where
// that file is not found the answer is unknown.
func TestTSJSRuntimeBehindDeclaration(t *testing.T) {
	manifest := func(exports string) *fstest.MapFile {
		return &fstest.MapFile{Data: []byte(`{"name":"me","exports":` + exports + `}`)}
	}
	for _, tc := range []struct {
		name, file, src, exports string
		want                     []string
		unknown                  bool
	}{
		{"default", "main.ts", `import a from 'me';`, `{"types":"./t/i.d.ts","default":"./dist/i.js"}`, []string{"dist/i.js", "t/i.d.ts"}, false},
		{"javascript importer", "main.js", `require('me');`, `{"types":"./t/i.d.ts","require":"./dist/i.js"}`, []string{"dist/i.js", "t/i.d.ts"}, false},
		{"condition order", "main.mjs", `import 'me';`, `{"types":"./t/i.d.ts","node":{"require":"./dist/no.js","import":"./dist/i.js"},"default":"./dist/no.js"}`, []string{"dist/i.js", "t/i.d.ts"}, false},
		{"types source", "main.js", `require('me');`, `{"types":"./t/s.ts","default":"./dist/i.js"}`, []string{"dist/i.js", "t/s.ts"}, false},
		{"not built", "main.ts", `import a from 'me';`, `{"types":"./t/i.d.ts","default":"./dist/gone.js"}`, []string{"t/i.d.ts"}, true},
		{"types only", "main.ts", `import a from 'me';`, `{"types":"./t/i.d.ts"}`, []string{"t/i.d.ts"}, true},
		{"excluded", "main.ts", `import a from 'me';`, `{"types":"./t/i.d.ts","node":null,"default":"./dist/i.js"}`, []string{"t/i.d.ts"}, true},
		{"type import", "main.ts", `import type a from 'me';`, `{"types":"./t/i.d.ts","default":"./dist/i.js"}`, []string{"t/i.d.ts"}, false},
		{"alias", "main.ts", `import a from '@t/i';`, `{}`, []string{"t/i.d.ts"}, true},
		{"package main not built", "main.ts", `import a from 'dep';`, `{}`, []string{"node_modules/dep/i.d.ts"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := fstest.MapFS{
				"t/i.d.ts": {}, "t/s.ts": {}, "dist/i.js": {}, "dist/no.js": {},
				"package.json":                  manifest(tc.exports),
				"tsconfig.json":                 {Data: []byte(`{"compilerOptions":{"module":"esnext","moduleResolution":"bundler","paths":{"@t/*":["./t/*"]}}}`)},
				"node_modules/dep/package.json": {Data: []byte(`{"types":"i.d.ts","main":"gone.js"}`)},
				"node_modules/dep/i.d.ts":       {},
			}
			got := readTSJSFixture(t, repo, tc.file, "", tc.src, deps.TrustUnmeasured("javascript"))
			targets := tsjsTargets(got, deps.KindImport)
			slices.Sort(targets)
			if !slices.Equal(targets, tc.want) || (len(got.Unknowns) != 0) != tc.unknown {
				t.Fatalf("targets %v, want %v; unknowns %+v", targets, tc.want, got.Unknowns)
			}
		})
	}
}

// The syntax tree, not the text, says whether an operand loads at run time.
func TestTSJSTypeOnlyFromSyntax(t *testing.T) {
	repo := fstest.MapFS{"a.js": {}, "a.d.ts": {}}
	value, typed := []string{"a.d.ts", "a.js"}, []string{"a.d.ts"}
	for _, tc := range []struct {
		file, src string
		want      []string
	}{
		{"main.ts", `import type from'./a.js';`, value},
		{"main.ts", `import type from './a.js';`, value},
		{"main.ts", `import type, { A } from'./a.js';`, value},
		{"main.ts", `import { type A } from './a.js';`, value},
		{"main.ts", `import type A from'./a.js';`, typed},
		{"main.ts", `import type{A}from'./a.js';`, typed},
		{"main.ts", `import type * as ns from './a.js';`, typed},
		{"main.ts", `import type A = require('./a.js');`, typed},
		{"main.ts", `import type = require('./a.js');`, value},
		{"main.ts", `x as import('./a.js').A;`, typed},
		{"main.ts", `x as unknown as typeof import('./a.js');`, typed},
		{"main.ts", `x satisfies import('./a.js').A;`, typed},
		{"main.ts", `<import('./a.js').A>x;`, typed},
		{"main.ts", `x as /* c */ import('./a.js').A;`, typed},
		{"main.ts", `class C implements import('./a.js').A {}`, typed},
		{"main.ts", `function f<T extends import('./a.js').A>() {}`, typed},
		{"main.ts", `(await import('./a.js')) as A;`, value},
		{"main.ts", `import('./a.js') satisfies A;`, value},
		{"main.ts", `<A>import('./a.js');`, value},
	} {
		got := readTSJSFixture(t, repo, tc.file, "", tc.src, deps.TrustUnmeasured("javascript"))
		targets := tsjsTargets(got, deps.KindImport)
		slices.Sort(targets)
		if !slices.Equal(targets, tc.want) {
			t.Errorf("%s: targets %v, want %v; unknowns %+v", tc.src, targets, tc.want, got.Unknowns)
		}
	}
}

// "export type *" loads nothing, so no JavaScript file joins the declaration.
func TestTSJSExportTypeStarIsTypeOnly(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	repo := fstest.MapFS{
		"lib/a.js": {}, "lib/a.d.ts": {}, "lib/b.js": {}, "lib/b.d.ts": {},
		"tsconfig.json": {Data: []byte(`{"compilerOptions":{"module":"esnext","moduleResolution":"bundler"}}`)},
	}
	src := "export type * from './lib/a.js';\nexport type * as B from './lib/b.js';\ninterface E<out T> {}\n"
	got := readTSJSFixture(t, repo, "main.ts", "", src, deps.TrustUnmeasured("typescript"))
	targets := tsjsTargets(got, deps.KindImport)
	slices.Sort(targets)
	if want := []string{"lib/a.d.ts", "lib/b.d.ts"}; !slices.Equal(targets, want) {
		t.Fatalf("imports %q, want %q: %+v", targets, want, got)
	}
}
