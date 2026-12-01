package fusion

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/connector"
	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/store"
)

func TestDockerfileDoorPreservesStoredDocumentLinks(t *testing.T) {
	dir := t.TempDir()
	files := imageRefRepoCorpus()
	files[".github/workflows/build.yml"] = "on: push\njobs:\n  image:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: docker/build-push-action@v6\n        with:\n          context: ./base\n          tags: acme/base:latest\n"
	writeCorpus(t, dir, files)

	ingest := func(incumbent bool) []byte {
		st := store.NewMemoryStore()
		p := New(connector.NewLocalConnector(), st, Config{})
		defer p.Close()
		if incumbent {
			tags, err := extractor.NewTSExtractor("dockerfile")
			if err != nil {
				t.Fatal(err)
			}
			defer tags.Close()
			p.Exts()["Dockerfile"], p.Exts()[".dockerfile"] = tags, tags
		}
		if _, err := p.Ingest(context.Background(), core.ServiceRef{ID: "img", Path: dir}); err != nil {
			t.Fatal(err)
		}
		edges := storedDocXrefs(t, st, "img")
		for _, pair := range [][2]string{
			{"app/Dockerfile:", "base/Dockerfile:"},
			{"compose.yaml:base", "base/Dockerfile:"},
			{".github/workflows/build.yml:", "base/Dockerfile:"},
		} {
			found := false
			for _, edge := range edges {
				from, to, _ := strings.Cut(edge, " -> ")
				if strings.HasPrefix(from, pair[0]) && strings.HasPrefix(to, pair[1]) {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("no stored link from %s to %s in %v", pair[0], pair[1], edges)
			}
		}
		data, err := json.Marshal(edges)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	before, after := ingest(true), ingest(false)
	if !bytes.Equal(before, after) {
		t.Fatalf("stored edges changed\n before: %s\n after: %s", before, after)
	}
}
