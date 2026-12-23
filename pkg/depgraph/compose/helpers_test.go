package compose

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// cliData holds the fixtures the CLI goldens also read.
var cliData = filepath.Join("..", "..", "..", "cmd", "fathom-lang", "testdata")

var (
	tsconfigRoot     = filepath.Join(cliData, "graph-tsconfig")
	allDepsKinds     = []string{"build-input", "config-ref", "embed", "exec", "import", "include"}
	defaultLoadKinds = []string{"build-input", "embed", "import"}
	graphRoot        = filepath.Join(cliData, "graph")
	jsonRequireRoot  = filepath.Join(cliData, "graph-jsonrequire")
	outsideTreeRoot  = filepath.Join(cliData, "graph-outsidetree")
)

func defaultLimits() Limits {
	return Limits{Entries: 16384, Files: 4096, Bytes: 64 << 20, FileBytes: lang.DefaultMaxFileBytes}
}

// runRollupTest rolls up root as the rollup verb does. extra is flag and value
// pairs: -max-files, -dependents and
// -trust-unmeasured.
func runRollupTest(t *testing.T, root string, extra ...string) RollupReport {
	t.Helper()
	maxFiles, dependents := 4096, ""
	var opts []deps.Option
	for i := 0; i < len(extra); i += 2 {
		switch extra[i] {
		case "-max-files":
			n, err := strconv.Atoi(extra[i+1])
			if err != nil {
				t.Fatal(err)
			}
			maxFiles = n
		case "-trust-unmeasured":
			opts = append(opts, deps.TrustUnmeasured(extra[i+1]))
		case "-dependents":
			dependents = extra[i+1]
		default:
			t.Fatalf("unknown rollup option %q", extra[i])
		}
	}
	reader, err := deps.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	report, err := Rollup(context.Background(), repo, reader, maxFiles)
	if err != nil {
		t.Fatal(err)
	}
	if dependents != "" {
		report.Dependents = RollupDependents(report, dependents)
	}
	return report
}

func writeRollupTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func rollupUnitByID(t *testing.T, doc RollupReport, id string) RollupUnit {
	t.Helper()
	for _, u := range doc.Units {
		if u.ID == id {
			return u
		}
	}
	t.Fatalf("missing unit %s in %v", id, rollupIDs(doc))
	return RollupUnit{}
}
func nodeByID(g depgraph.Digraph, id string) (depgraph.Node, bool) {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return depgraph.Node{}, false
}

func hasArc(g depgraph.Digraph, from, to, kind string) bool {
	for _, a := range g.Arcs {
		if a.From == from && a.To == to && a.Kind == kind {
			return true
		}
	}
	return false
}

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

type goPackageClosureFixture struct {
	Name         string
	Files        map[string]string
	Expand       bool
	ImporterStop string `json:"importer_stop"`
	Kinds        string
	MemberPaths  []string `json:"member_paths"`
}

func goPackageClosureFixtures(t *testing.T) []goPackageClosureFixture {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(cliData, "go-package-members.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []goPackageClosureFixture
	if err := json.Unmarshal(body, &fixtures); err != nil {
		t.Fatal(err)
	}
	return fixtures
}
