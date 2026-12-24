package fusion_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/analysis/callgraph"
	"github.com/geoffmilleraz/fathom/internal/connector"
	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/fusion"
	"github.com/geoffmilleraz/fathom/internal/store"
)

// A function that reads a package variable holding functions gets a typed
// edge to that variable, so a test of the reader reaches what it holds.
func TestTypedEdgesReachThroughFunctionTables(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go toolchain on PATH")
	}
	dir := writeGoModule(t, map[string]string{
		"go.mod": "module example.com/tables\n\ngo 1.21\n",
		"other/other.go": `package other

var Handlers = []func(){remote}

var Later = []func(){}

func remote() {}
`,
		"a.go": `package tables

import (
	"errors"
	"regexp"
	"sync"

	"example.com/tables/other"
)

var sliceTable = []func(){inSlice}

var mapTable = map[string]func(){"k": inMap}

var structTable = struct{ run func() }{run: inStruct}

var testOnly = []func(){inTestOnly}

var addressed = []func(){inAddressed}

var written = []func(){inWritten}

var (
	mu      sync.Mutex
	errGone = errors.New("gone")
	pattern = regexp.MustCompile("a")
	plain   = compute()
)

func inSlice()     {}
func inMap()       {}
func inStruct()    {}
func inTestOnly()  {}
func inAddressed() {}
func inWritten()   {}
func compute() int { return 1 }

func ReadSlice() {
	for _, f := range sliceTable {
		f()
	}
}

func ReadMap() { mapTable["k"]() }

func ReadStruct() { structTable.run() }

func ReadOther() { _ = other.Handlers }

func ReadLater() { _ = other.Later }

func ReadAddress() any { return &addressed }

func Write() { written = nil }

func ReadPlain() int {
	mu.Lock()
	defer mu.Unlock()
	_, _ = errGone, pattern
	return plain
}
`,
		"a_test.go": `package tables

import "testing"

func TestReaders(t *testing.T) {
	ReadSlice()
	ReadMap()
	ReadStruct()
	ReadOther()
	ReadAddress()
}

func TestTable(t *testing.T) {
	for _, f := range testOnly {
		f()
	}
}
`,
	})
	ctx := context.Background()
	st := store.NewMemoryStore()
	pipe := fusion.New(connector.NewLocalConnector(), st, fusion.Config{})
	ingest := func() ([]core.Edge, *callgraph.Graph) {
		t.Helper()
		if _, err := pipe.Ingest(ctx, core.ServiceRef{ID: "tables", Path: dir}); err != nil {
			t.Fatalf("Ingest: %v", err)
		}
		obs, err := st.QueryObservations(ctx, "tables", "")
		if err != nil {
			t.Fatalf("QueryObservations: %v", err)
		}
		nodes := make([]core.SymbolNode, len(obs))
		for i, o := range obs {
			nodes[i] = o.ToSymbolNode()
		}
		typed, err := st.TypedEdges(ctx, "tables")
		if err != nil {
			t.Fatalf("TypedEdges: %v", err)
		}
		graph := callgraph.Build(nodes)
		callgraph.AddTypedEdges(graph, typed)
		return typed, graph
	}
	key := func(pkg, name string) string { return core.SymbolKey("tables", pkg, name) }
	root := func(name string) string { return key("tables", name) }
	other := func(name string) string { return key("other/other", name) }
	typed, graph := ingest()

	readers := root("TestReaders")
	for reader, fn := range map[string]string{
		"ReadSlice": root("inSlice"), "ReadMap": root("inMap"), "ReadStruct": root("inStruct"),
		"ReadOther": other("remote"), "ReadAddress": root("inAddressed"),
	} {
		if ok, _ := callgraph.ReachableTyped(graph, root(reader), fn); !ok {
			t.Errorf("%s does not reach %s over typed edges", reader, fn)
		}
		if got := callgraph.TestImpact(graph, fn); !slices.Contains(got, readers) {
			t.Errorf("TestImpact(%s) = %v, want %s", fn, got, readers)
		}
	}
	if got := callgraph.TestImpact(graph, root("inTestOnly")); !slices.Contains(got, root("TestTable")) {
		t.Errorf("TestImpact(inTestOnly) = %v, want TestTable", got)
	}

	into := func(edges []core.Edge, to string) []string {
		var from []string
		for _, e := range edges {
			if e.ToSymbol == to && e.Kind != core.EdgeInstantiates {
				from = append(from, e.FromSymbol)
			}
		}
		slices.Sort(from)
		return slices.Compact(from)
	}
	for _, v := range []string{"mu", "errGone", "pattern", "plain", "written"} {
		if got := into(typed, root(v)); len(got) != 0 {
			t.Errorf("edges into %s = %v, want none", v, got)
		}
	}
	if got := into(typed, other("Later")); len(got) != 0 {
		t.Errorf("edges into Later = %v, want none", got)
	}

	// A variable that gains a function changes its readers' edges, though
	// no file of the reader's package changed.
	if err := os.WriteFile(filepath.Join(dir, "other", "other.go"), []byte(`package other

var Handlers = []func(){remote}

var Later = []func(){remote}

func remote() {}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	typed, _ = ingest()
	if got, want := into(typed, other("Later")), []string{root("ReadLater")}; !slices.Equal(got, want) {
		t.Errorf("edges into Later after it gained a function = %v, want %v", got, want)
	}
}
