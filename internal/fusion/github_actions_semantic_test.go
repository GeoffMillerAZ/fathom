package fusion

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/connector"
	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/store"
)

func TestLX26ProductWorkflowLinksMatchIncumbent(t *testing.T) {
	files := map[string]string{
		".github/workflows/caller.yml":      "name: Caller\non: push\njobs:\n  build:\n    container: sample/demo:1\n    runs-on: ubuntu-latest\n    steps:\n      - uses: ./.github/actions/helper\n  reuse:\n    uses: ./.github/workflows/callee.yml\n    with:\n      example: preview\n",
		".github/workflows/callee.yml":      "name: Callee\non:\n  workflow_call:\n    inputs:\n      example:\n        type: string\njobs:\n  run:\n    runs-on: ubuntu-latest\n    steps:\n      - run: exit 0\n",
		".github/actions/helper/action.yml": "name: Helper\ndescription: Example composite action\nruns:\n  using: composite\n  steps:\n    - run: exit 0\n      shell: sh\n",
	}
	// docFiles invokes the incumbent document extractor directly.
	baseline := docFiles(t, "github-actions", files)
	keys := make(map[[2]string]string)
	for _, file := range baseline {
		for _, node := range file.Result.Nodes {
			keys[[2]string{file.Path, node.Name}] = node.Key()
		}
	}
	want := make([]string, 0, 2)
	for _, edge := range ResolveDocXrefs(baseline) {
		from := keys[[2]string{edge.FromFile, edge.From}]
		to := keys[[2]string{edge.ToFile, edge.To}]
		want = append(want, fmt.Sprintf("%s|%s|%s", edge.FromFile, from, to))
	}
	if len(want) != 2 {
		t.Fatalf("incumbent returned %d links, want 2", len(want))
	}
	slices.Sort(want)

	dir := t.TempDir()
	writeCorpus(t, dir, files)
	writeCorpus(t, dir, map[string]string{
		"compose.yaml":       "services:\n  build:\n    image: sample/demo:1\n    build: ./builder\n  run:\n    image: sample/demo:1\n",
		"builder/Dockerfile": "FROM alpine:3.19 AS image\n",
	})

	ctx := context.Background()
	st := store.NewMemoryStore()
	p := New(connector.NewLocalConnector(), st, Config{})
	t.Cleanup(p.Close)
	if _, err := p.Ingest(ctx, core.ServiceRef{ID: "svc", Path: dir}); err != nil {
		t.Fatal(err)
	}
	stored, err := st.TypedEdges(ctx, "svc")
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(want))
	var imageControl bool
	for _, edge := range stored {
		if edge.Kind != core.EdgeFileResolved {
			continue
		}
		if edge.FromFile == "compose.yaml" {
			imageControl = true
		} else {
			got = append(got, fmt.Sprintf("%s|%s|%s", edge.FromFile, edge.FromSymbol, edge.ToSymbol))
		}
	}
	if !imageControl {
		t.Fatal("fixture did not establish a local image build target")
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("stored workflow links = %q, incumbent = %q", got, want)
	}
}
