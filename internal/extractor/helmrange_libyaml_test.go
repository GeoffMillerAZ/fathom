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

// TestHelmRangesAgreeWithLibyaml replays what libyaml (calibration/oracles/lang-library/lp2-165/oracle.rb) reads
// from each fixture: every values key, chart and dependency starts and ends on the lines it gives.
func TestHelmRangesAgreeWithLibyaml(t *testing.T) {
	record, err := os.ReadFile("testdata/lp2-165/libyaml.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	extract := map[string]func(service, relPath string, src []byte) ([]core.SymbolNode, error){
		"Chart.yaml":  NewHelmChartExtractor().Extract,
		"values.yaml": NewHelmValuesExtractor().Extract,
	}
	graded := 0
	for _, line := range strings.Split(strings.TrimSpace(string(record)), "\n") {
		var want struct {
			Path    string
			Symbols [][]any
		}
		if err := json.Unmarshal([]byte(line), &want); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join("testdata/lp2-165", want.Path))
		if err != nil {
			t.Fatal(err)
		}
		nodes, err := extract[want.Path]("svc", want.Path, src)
		if err != nil {
			t.Fatal(err)
		}
		var got, expected []string
		for _, n := range nodes {
			row, _ := json.Marshal([]any{n.Name, n.Line, n.EndLine})
			got = append(got, string(row))
		}
		for _, s := range want.Symbols {
			row, _ := json.Marshal(s)
			expected = append(expected, string(row))
		}
		slices.Sort(got)
		slices.Sort(expected)
		if !slices.Equal(got, expected) {
			t.Errorf("%s:\n got %s\nwant %s", want.Path, got, expected)
		}
		graded += len(expected)
	}
	if graded < 40 {
		t.Errorf("graded %d symbols, want at least 40", graded)
	}
}
