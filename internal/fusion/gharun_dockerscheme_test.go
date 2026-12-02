package fusion

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// B29: GitHub reads uses: docker://ghcr.io/acme/tool:1 as the image
// ghcr.io/acme/tool:1, so a step consuming it links to the cross-file build
// that pushes that tag, like a job container: does.
func TestResolveGHABuildsDockerSchemeConsumer(t *testing.T) {
	const uses = "docker/build-push-action@v6"
	for _, raw := range []string{"docker://ghcr.io/acme/tool:1", "ghcr.io/acme/tool:1"} {
		files := []DocFile{
			{Path: ".github/workflows/build.yml", Result: extractor.DocResult{Nodes: []core.SymbolNode{
				{Service: "s", Name: uses, Kind: "GHAAction", FilePath: ".github/workflows/build.yml", Line: 5},
			}}},
			{Path: ".github/workflows/use.yml", Result: extractor.DocResult{
				Nodes:     []core.SymbolNode{{Service: "s", Name: "t", Kind: "GHAJob", FilePath: ".github/workflows/use.yml", Line: 3}},
				CrossFile: []extractor.DocCrossFileRef{{From: "t", Raw: raw, Target: raw, Strategy: "image-ref", Line: 5}},
			}},
		}
		builds := []ghaBuildStep{{File: ".github/workflows/build.yml", Uses: uses, Line: 5, Tags: []string{"ghcr.io/acme/tool:1"}}}
		found := false
		for _, x := range resolveGHABuilds(builds, files) {
			found = found || x.Edge == ghaImageConsumerEdge && x.ToFile == ".github/workflows/use.yml" && x.To == "t"
		}
		if !found {
			t.Errorf("%s: no %s edge to the consuming job", raw, ghaImageConsumerEdge)
		}
	}
}
