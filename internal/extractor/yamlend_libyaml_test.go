package extractor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// TestYAMLSymbolRangesAgreeWithLibyaml replays what libyaml (calibration/oracles/lang-library/lp2-87/oracle.rb)
// reads from each fixture: root starts and every GitHub Actions and Compose symbol end match its marks.
func TestYAMLSymbolRangesAgreeWithLibyaml(t *testing.T) {
	workflow, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	record, err := os.ReadFile("testdata/lp2-87/libyaml.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	extract := map[string]func(src []byte) ([]core.SymbolNode, error){
		"workflow.yml": func(src []byte) ([]core.SymbolNode, error) {
			return workflow.Extract("svc", ".github/workflows/workflow.yml", src)
		},
		"compose.yml": func(src []byte) ([]core.SymbolNode, error) {
			return loadDockerComposeExtractor(t).Extract("svc", "compose.yml", src)
		},
	}
	graded := 0
	for _, line := range strings.Split(strings.TrimSpace(string(record)), "\n") {
		var want struct {
			Path      string
			Root      []any
			RootStart int `json:"root_start"`
			Pairs     map[string][]any
			Items     map[string][]any
		}
		if err := json.Unmarshal([]byte(line), &want); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join("testdata/lp2-87", want.Path))
		if err != nil {
			t.Fatal(err)
		}
		nodes, err := extract[want.Path](src)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range nodes {
			at := strconv.Itoa(n.Line)
			node := want.Pairs[at]
			switch n.Kind {
			case "GHAWorkflow", "GHAActionDef", "ComposeFile":
				if n.Line != want.RootStart {
					t.Errorf("%s: %s starts at %d, libyaml says %d", want.Path, n.Kind, n.Line, want.RootStart)
				}
				node = want.Root
			case "GHAStep", "GHARunStep", "GHAAction", "GHAPinSHA", "GHAPinRef":
				node = want.Items[at]
			}
			if node == nil {
				t.Errorf("%s: libyaml has nothing for %s at line %d", want.Path, n.Kind, n.Line)
				continue
			}
			graded++
			if end := int(node[0].(float64)); n.EndLine != end {
				t.Errorf("%s: %s at line %d ends at %d, libyaml says %d", want.Path, n.Kind, n.Line, n.EndLine, end)
			}
		}
	}
	if graded < 14 {
		t.Errorf("graded %d symbols, want at least 14", graded)
	}
}
