package fusion_test

// LX-14 ruling D5: the standalone Rust dependency reader (pkg/lang/deps)
// imports nothing from fusion. This differential test reads the same fixtures
// with both and records every disagreement on file pairs, so a change on
// either side shows here. A disagreement is a recorded difference of rules
// (R4), not a failure of either side.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/fusion"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestRustDepsDifferential(t *testing.T) {
	cases := []struct {
		dir   string
		files []string
		// Recorded disagreements: "product-only a -> b" or "reader-only a -> b".
		want []string
	}{
		{
			dir:   filepath.Join("testdata", "rustmodfixture"),
			files: []string{"src/lib.rs", "src/net/mod.rs", "src/net/tcp.rs", "src/util.rs"},
			want:  nil,
		},
		{
			dir:   filepath.Join("testdata", "rustfixture"),
			files: []string{"src/main.rs", "src/net/mod.rs", "src/util.rs"},
			want:  nil,
		},
		{
			dir: filepath.Join("..", "..", "pkg", "lang", "deps", "testdata", "rust", "ws"),
			files: []string{"crates/util/src/lib.rs", "src/a.rs", "src/b/inner.rs", "src/b/mod.rs", "src/main.rs",
				"src/orphan.rs", "src/t.rs", "tests/smoke.rs"},
			want: []string{
				// E6: a workspace member's lib name is a file edge to its root.
				"reader-only src/b/inner.rs -> crates/util/src/lib.rs",
				// E3: a path in an expression walks the module tree.
				"reader-only src/main.rs -> src/b/inner.rs",
				// src/t.rs defines nothing, so the product has no anchor to draw to.
				"reader-only src/main.rs -> src/t.rs",
			},
		},
	}
	for _, c := range cases {
		t.Run(filepath.Base(c.dir), func(t *testing.T) {
			dir, err := filepath.Abs(c.dir)
			if err != nil {
				t.Fatal(err)
			}
			files, symbols := loadFileResolveFixture(t, dir, "rust", c.files)
			edges, report := fusion.ResolveFileEdges(context.Background(), "rust", dir, files, symbols)
			if report.Skipped {
				t.Fatalf("product resolver skipped: %s", report.SkipReason)
			}
			fileOf := map[string]string{}
			for _, s := range symbols {
				fileOf[s.Key()] = s.FilePath
			}
			product := map[string]bool{}
			for _, e := range edges {
				if e.Kind != core.EdgeFileResolved {
					continue
				}
				if to, ok := fileOf[e.ToSymbol]; ok && to != e.FromFile {
					product[e.FromFile+" -> "+to] = true
				}
			}
			r, err := deps.New(deps.TrustUnmeasured("rust"))
			if err != nil {
				t.Fatal(err)
			}
			var in []deps.Input
			for _, f := range c.files {
				in = append(in, deps.Input{Path: f})
			}
			read, err := r.ReadFiles(context.Background(), os.DirFS(dir), in)
			if err != nil {
				t.Fatal(err)
			}
			reader := map[string]bool{}
			for _, f := range read {
				for _, e := range f.Edges {
					if e.Kind == deps.KindImport && e.Resolution == deps.ResolvedFile {
						reader[f.Path+" -> "+e.To] = true
					}
				}
			}
			var got []string
			for p := range product {
				if !reader[p] {
					got = append(got, "product-only "+p)
				}
			}
			for p := range reader {
				if !product[p] {
					got = append(got, "reader-only "+p)
				}
			}
			slices.Sort(got)
			for _, d := range got {
				t.Log(d)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("disagreements changed:\n got  %q\n want %q", got, c.want)
			}
		})
	}
}
