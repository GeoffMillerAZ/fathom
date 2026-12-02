package fusion

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/connector"
	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/store"
)

func TestLX22ProductComposeLinksMatchIncumbent(t *testing.T) {
	const main = "compose.yaml"
	compose := map[string]string{
		main:                    "include: [./compose.fragment.yaml]\nservices:\n  base:\n    image: sample/base:1\n    build: ./base\n  web:\n    image: sample/base:1\n",
		"compose.fragment.yaml": "services:\n  queue:\n    image: sample/queue:2\n",
	}
	docker := map[string]string{"base/Dockerfile": "FROM alpine:3.19 AS base\n"}
	docs := append(docFiles(t, "docker-compose", compose), dockerfileDocs(t, docker)...)
	type edge struct{ File, From, To string }
	keys := make(map[[2]string]string)
	for _, doc := range docs {
		for _, node := range doc.Result.Nodes {
			keys[[2]string{doc.Path, node.Name}] = node.Key()
		}
	}
	var want []edge
	for _, e := range ResolveDocXrefs(docs) {
		if e.FromFile == main {
			want = append(want, edge{e.FromFile, keys[[2]string{e.FromFile, e.From}], keys[[2]string{e.ToFile, e.To}]})
		}
	}
	if len(want) < 3 {
		t.Fatalf("incumbent Compose links: %+v", want)
	}
	dir := t.TempDir()
	writeCorpus(t, dir, compose)
	writeCorpus(t, dir, docker)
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
	var got []edge
	for _, e := range stored {
		if e.Kind == core.EdgeFileResolved && e.FromFile == main {
			got = append(got, edge{e.FromFile, e.FromSymbol, e.ToSymbol})
		}
	}
	encode := func(e []edge) string {
		slices.SortFunc(e, func(a, b edge) int {
			if order := strings.Compare(a.From, b.From); order != 0 {
				return order
			}
			return strings.Compare(a.To, b.To)
		})
		// The store coalesces a build and a runs relation with identical
		// endpoints into one resolved file edge.
		b, err := json.Marshal(slices.Compact(e))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if before, after := encode(want), encode(got); before != after {
		t.Fatalf("stored product links %s, incumbent %s", after, before)
	}
}
