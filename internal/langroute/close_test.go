package langroute

import (
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

type countingCloseExtractor struct {
	*extractor.DockerfileExtractor
	calls int
}

func (x *countingCloseExtractor) Close() error {
	x.calls++
	return x.DockerfileExtractor.Close()
}

func TestRouterClosesRegisteredWrapperOnce(t *testing.T) {
	incumbent, err := extractor.NewDockerfileExtractor()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = incumbent.Close() })
	wrapped := &countingCloseExtractor{DockerfileExtractor: incumbent}
	before := tsengine.PooledModules()
	if _, err := wrapped.Extract("test", "Dockerfile", []byte("FROM scratch\n")); err != nil {
		t.Fatal(err)
	}
	if got := tsengine.PooledModules(); got != before+1 {
		t.Fatalf("primed incumbent lease count = %d, want %d", got, before+1)
	}
	r := &Router{
		exts: map[string]extractor.Extractor{
			"Dockerfile":  wrapped,
			".dockerfile": wrapped,
		},
		sniffExts: map[string]extractor.Extractor{"dockerfile": wrapped},
	}
	r.Close()
	if wrapped.calls != 1 {
		t.Errorf("Close calls = %d, want 1", wrapped.calls)
	}
	if got := tsengine.PooledModules(); got != before {
		t.Errorf("pooled modules = %d, want %d", got, before)
	}
}
