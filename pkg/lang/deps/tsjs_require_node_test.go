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
