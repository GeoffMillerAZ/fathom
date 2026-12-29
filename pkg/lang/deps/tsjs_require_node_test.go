package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestTSRequireNodeRelative(t *testing.T) {
	repo := fstest.MapFS{"only.ts": {}, "both.ts": {}, "both.js": {}, "explicit.ts": {}, "dir/index.js": {}, "tsconfig.json": {Data: []byte(`{"compilerOptions":{"module":"commonjs"}}`)}}
	for _, tc := range []struct {
		src     string
		want    []string
		unknown bool
	}{
		{`require('./only')`, nil, true},
		{`require.resolve('./only')`, nil, true},
		{`require('./both')`, []string{"both.js"}, false},
		{`require('./explicit.ts')`, []string{"explicit.ts"}, false},
		{`require('./dir')`, nil, true},
		{`require('unverified-package')`, nil, true},
		{`import x = require('./only')`, []string{"only.ts"}, false},
		{`import './only'`, []string{"only.ts"}, false},
	} {
		got := readTSJSFixture(t, repo, "main.ts", "", tc.src, deps.TrustUnmeasured("typescript"))
		if targets := tsjsTargets(got, deps.KindImport); !slices.Equal(targets, tc.want) || (len(got.Unknowns) > 0) != tc.unknown {
			t.Errorf("%s: targets %v unknowns %+v", tc.src, targets, got.Unknowns)
		}
	}
}

func TestTSRequireNodePackageProof(t *testing.T) {
	for _, tc := range []struct {
		name string
		tree fstest.MapFS
		want []string
	}{
		{"installed package", fstest.MapFS{"package.json": {Data: []byte(`{"dependencies":{"example":"1.0.0"}}`)}, "node_modules/example/index.ts": {}}, nil},
		{"compiler alias", fstest.MapFS{"package.json": {Data: []byte(`{}`)}, "tsconfig.json": {Data: []byte(`{"compilerOptions":{"baseUrl":".","paths":{"example":["alias.ts"]}}}`)}, "alias.ts": {}}, []string{"npm:example"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := readTSJSFixture(t, tc.tree, "main.ts", "", `require('example')`, deps.TrustUnmeasured("typescript"))
			if targets := tsjsTargets(got, deps.KindImport); !slices.Equal(targets, tc.want) || got.Complete {
				t.Fatalf("targets %v, complete %v, unknowns %+v", targets, got.Complete, got.Unknowns)
			}
		})
	}
}
