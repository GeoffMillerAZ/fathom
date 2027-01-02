package extractor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// TestKubernetesRangesAgreeWithLibyaml replays what libyaml (calibration/oracles/lang-library/lp2-164/oracle.rb)
// reads from each fixture: every resource, List item, fact key and container starts and ends on the lines it gives.
func TestKubernetesRangesAgreeWithLibyaml(t *testing.T) {
	record, err := os.ReadFile("testdata/lp2-164/libyaml.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	k := &K8sExtractor{}
	graded, factKeys := 0, 0
	for _, line := range strings.Split(strings.TrimSpace(string(record)), "\n") {
		var want struct {
			Path                         string
			Documents, Items, Containers [][2]int
			Facts                        map[string][][2]int
		}
		if err := json.Unmarshal([]byte(line), &want); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join("testdata/lp2-164", want.Path))
		if err != nil {
			t.Fatal(err)
		}
		for _, crlf := range []bool{false, true} {
			read := src
			if crlf {
				read = []byte(strings.ReplaceAll(string(src), "\n", "\r\n"))
			}
			ingest, err := k.Extract("svc", want.Path, read)
			if err != nil {
				t.Fatal(err)
			}
			door, err := k.ExtractDoorDoc("svc", want.Path, read)
			if err != nil {
				t.Fatal(err)
			}
			for _, nodes := range [][]core.SymbolNode{ingest, door.Nodes} {
				for _, n := range nodes {
					got := [2]int{n.Line, n.EndLine}
					switch n.Kind {
					case core.KindK8sWorkload:
						if !slices.Contains(want.Documents, got) && !slices.Contains(want.Items, got) {
							t.Errorf("%s: resource %v, libyaml says %v %v", want.Path, got, want.Documents, want.Items)
						}
					case core.KindK8sFact:
						_, key, ok := strings.Cut(n.Name, "#")
						if !ok || !slices.Contains(want.Facts[key], got) {
							t.Errorf("%s: %s at %v, libyaml says %v", want.Path, key, got, want.Facts[key])
						}
						factKeys++
						continue
					case core.KindK8sContainer:
						if !slices.Contains(want.Containers, got) {
							t.Errorf("%s: container %v, libyaml says %v", want.Path, got, want.Containers)
						}
					default:
						if n.EndLine != n.Line {
							t.Errorf("%s: %s range %v, want its own line", want.Path, n.Kind, got)
						}
						continue
					}
					graded++
				}
			}
		}
	}
	// Each of the 13 fact keys runs through both readers with both line endings.
	if factKeys != 13*4 {
		t.Errorf("graded %d fact keys, want 52", factKeys)
	}
	if graded < 24 {
		t.Errorf("graded %d symbols, want at least 24", graded)
	}
}
