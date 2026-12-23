package compose

import (
	"errors"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// K156: the graph's per-file path skip admits exactly what the dependency
// reader admits as a tracked path (LX-63). A bracketed or quoted tracked name
// is literal data, never a whole-batch refusal.
var graphTreePathTable = []struct {
	path  string
	admit bool
}{
	{"app/[id]/page.ts", true}, {"app/(g)/{a,b}/#x/page.ts", true}, {"app/q\"x/mod.ts", true},
	{"app/two words/a.ts", true}, {"app/日本語/a.ts", true}, {"app/won't/a.ts", true},
	{`app/back\slash/a.ts`, true}, {"app/a,b/a.ts", true}, {"plain/a.ts", true},
	{"", false}, {".", false}, {"..", false}, {"a/./b", false}, {"a/../b", false}, {"/a", false},
	{"a/", false}, {"a//b", false}, {"a\x00b", false}, {"a\x01b", false}, {"a\tb", false},
	{"a\nb", false}, {"a\x7fb", false}, {"a\u0080b", false}, {"a\u0085b", false},
	{"a\u009fb", false}, {"a/\xffb", false}, {strings.Repeat("a", 513), false},
}

// Three oracles must agree on every row: the written expectation, the graph's
// admission (validTreePath, which readGraphDeps uses), and the reader itself
// (ReadFiles on that single input returns ErrInput exactly when refused).
func TestGraphReadPathAgreesWithDeps(t *testing.T) {
	root := t.TempDir()
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range graphTreePathTable {
		p := row.path
		if got := validTreePath(p); got != row.admit {
			t.Errorf("%q: validTreePath=%v, want %v", p, got, row.admit)
		}
		_, rerr := reader.ReadFiles(t.Context(), repo.FS(), []deps.Input{{Path: p}})
		if readerRefuses := errors.Is(rerr, deps.ErrInput); readerRefuses == row.admit {
			t.Errorf("%q: reader refuses=%v, want admit=%v (%v)", p, readerRefuses, row.admit, rerr)
		}
		if row.admit {
			if err := os.MkdirAll(filepath.Join(root, filepath.Dir(p)), 0o755); err == nil {
				_ = os.WriteFile(filepath.Join(root, p), []byte("export const a = 1;\n"), 0o644)
			}
		}
		_, skipped, err := readGraphDeps(t.Context(), repo, []string{p}, defaultLimits(), reader)
		if err != nil {
			t.Fatalf("%q: %v", p, err)
		}
		refused := slices.ContainsFunc(skipped, func(s view.TreeSkip) bool { return s.Reason == "invalid-path" })
		if refused == row.admit {
			t.Errorf("%q: graph refused=%v, want admit=%v (%+v)", p, refused, row.admit, skipped)
		}
	}
}
