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
