package extractor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestToolDocumentRangesAgreeWithLibyaml replays what libyaml (calibration/oracles/lang-library/lp2-162/oracle.rb)
// reads from each fixture: every Taskfile, Kustomize and package.json symbol starts and ends on the lines of one
// entry of its own section.
func TestToolDocumentRangesAgreeWithLibyaml(t *testing.T) {
	sections := map[string][]string{
		"TaskfileTask":       {"tasks"},
		"KustomizeResource":  {"resources", "bases", "components"},
		"KustomizePatch":     {"patchesStrategicMerge", "patches", "patchesJson6902"},
		"KustomizeImage":     {"images"},
		"KustomizeConfigMap": {"configMapGenerator"},
		"KustomizeSecret":    {"secretGenerator"},
		"PackageJSONScript":  {"scripts"},
		"PackageJSONBin":     {"bin"},
		"PackageJSONExport":  {"exports"},
	}
	dialects := map[string]string{"Taskfile.yml": "taskfile", "kustomization.yaml": "kustomize", "package.json": "package-json"}
	record, err := os.ReadFile("testdata/lp2-162/libyaml.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	graded := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(string(record)), "\n") {
		var want struct {
			Path     string
			Root     [2]int
			Sections map[string][][2]int
		}
		if err := json.Unmarshal([]byte(line), &want); err != nil {
			t.Fatal(err)
		}
		src, err := os.ReadFile(filepath.Join("testdata/lp2-162", want.Path))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := NewDocDialectExtractor(dialects[filepath.Base(want.Path)])
		if err != nil {
			t.Fatal(err)
		}
		nodes, err := doc.Extract("svc", filepath.Base(want.Path), src)
		if err != nil {
			t.Fatal(err)
		}
		left := map[string][][2]int{}
		for _, n := range nodes {
			kind := string(n.Kind)
			ranges := [][2]int{want.Root}
			if keys, ok := sections[kind]; ok {
				if _, seen := left[kind]; !seen {
					for _, k := range keys {
						left[kind] = append(left[kind], want.Sections[k]...)
					}
				}
				ranges = left[kind]
			}
			at := slices.Index(ranges, [2]int{n.Line, n.EndLine})
			if at < 0 {
				t.Errorf("%s: %s at lines %d to %d, libyaml has %v", want.Path, kind, n.Line, n.EndLine, ranges)
				continue
			}
			if _, ok := sections[kind]; ok {
				left[kind] = slices.Delete(ranges, at, at+1)
			}
			graded[kind]++
		}
	}
	for kind, least := range map[string]int{"TaskfileTask": 10, "KustomizeResource": 6, "KustomizePatch": 3, "PackageJSONScript": 6} {
		if graded[kind] < least {
			t.Errorf("graded %d %s symbols, want at least %d", graded[kind], kind, least)
		}
	}
}
