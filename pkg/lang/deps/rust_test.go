package deps_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// rustSummary renders a file's reading as sorted lines: edges as
// "edge L<line> <kind> <to>@<version>" and unknowns as "unknown L<line> <code>".
func rustSummary(f deps.FileDeps) []string {
	var out []string
	for _, e := range f.Edges {
		out = append(out, fmt.Sprintf("edge L%d %s %s@%s", e.Line, e.Kind, e.To, e.Version))
	}
	for _, u := range f.Unknowns {
		out = append(out, fmt.Sprintf("unknown L%d %s", u.Line, u.Code))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func readRustFixture(t *testing.T, dir string, files ...string) map[string]deps.FileDeps {
	t.Helper()
	r, err := deps.New(deps.TrustUnmeasured("rust"))
	if err != nil {
		t.Fatal(err)
	}
	var in []deps.Input
	for _, f := range files {
		in = append(in, deps.Input{Path: f})
	}
	got, err := r.ReadFiles(context.Background(), os.DirFS(dir), in)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]deps.FileDeps{}
	for _, f := range got {
		out[f.Path] = f
	}
	return out
}

func TestRustExactCore(t *testing.T) {
	want := map[string]struct {
		complete bool
		lines    []string
	}{
		"src/main.rs": {true, []string{
			"edge L0 build-input build.rs@",
			"edge L1 import src/a.rs@",
			"edge L12 import src/b/inner.rs@",
			"edge L12 import src/b/mod.rs@",
			"edge L2 import src/b/mod.rs@",
			"edge L4 import src/t.rs@",
			"edge L6 import src/a.rs@",
			"edge L7 import cargo:serde@1.0.200",
		}},
		"src/a.rs": {true, []string{
			"edge L1 import src/b/mod.rs@",
			"edge L1 import src/main.rs@",
			"edge L7 import src/b/inner.rs@",
		}},
		"src/b/mod.rs":   {true, []string{"edge L1 import src/b/inner.rs@"}},
		"src/b/inner.rs": {true, []string{"edge L2 import crates/util/src/lib.rs@"}},
		"src/t.rs": {false, []string{
			"edge L1 import rust:std@",
			"edge L2 import cargo:fixture-kit@0.3.1",
			"edge L4 import cargo:unlocked@",
			"unknown L3 unsupported-construct",
			"unknown L4 external-unpinned",
		}},
		"src/orphan.rs": {false, []string{"unknown L0 unsupported-construct"}},
		"build.rs":      {false, []string{"unknown L0 unsupported-construct"}},
		"tests/smoke.rs": {false, []string{"edge L0 build-input build.rs@", "unknown L1 unbounded-glob", "unknown L8 unsupported-construct",
			"unknown L9 unsupported-construct"}},
		"crates/util/src/lib.rs": {true, nil},
	}
	var files []string
	for f := range want {
		files = append(files, f)
	}
	got := readRustFixture(t, "testdata/rust/ws", files...)
	for f, w := range want {
		g := got[f]
		if g.Dialect != "rust" || g.Complete != w.complete || !slices.Equal(rustSummary(g), w.lines) {
			t.Errorf("%s: dialect %q complete %v, want %v\n got:  %s\n want: %s", f, g.Dialect, g.Complete, w.complete,
				strings.Join(rustSummary(g), " | "), strings.Join(w.lines, " | "))
		}
	}
}
