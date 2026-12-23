package usecases

import (
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite the Ready column of the atlas")

const atlas = "../../docs/design/library-vision.md"

// statProbeInputs makes what a probe compiles and reads an input of the test
// cache. go run reads it in a subprocess, which the cache does not see, so a
// removed symbol would pass from a cached result.
func statProbeInputs(t *testing.T) {
	t.Helper()
	for _, root := range []string{".", "../../go.mod", "../../go.sum", "../../pkg", "../../internal", "../../third_party"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			_, err = os.Stat(path)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestReadinessProbes(t *testing.T) {
	statProbeInputs(t)
	results, err := CollectProbeResults(t.Context(), ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) == 0 {
		t.Fatal("no probe was found")
	}
	for _, r := range results {
		if !r.Passed {
			t.Errorf("%s: %s\n%s", r.ID, r.Reason, r.Log)
		}
	}
	doc, err := os.ReadFile(atlas)
	if err != nil {
		t.Fatal(err)
	}
	want, err := RenderReady(string(doc), results)
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(atlas, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if string(doc) != want {
		t.Error("the Ready column is generated. Run: go test ./examples/usecases -run ReadinessProbes -args -update")
	}
	// A hand edit of a generated cell does not survive the render.
	edited := strings.Replace(want, "| no probe |", "| yes |", 1)
	got, err := RenderReady(edited, results)
	if err != nil {
		t.Fatal(err)
	}
	if edited == want || got != want {
		t.Error("a hand edit to the Ready column was not caught")
	}
}

// The seeded removal: compose.Load, which S54 imports, is renamed by overlay.
func TestReadinessProbesCatchARemovedSymbol(t *testing.T) {
	statProbeInputs(t)
	source, err := filepath.Abs("../../pkg/depgraph/compose/graph.go")
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	seeded := strings.Replace(string(src), "\nfunc Load(", "\nfunc loadRemoved(", 1)
	if seeded == string(src) {
		t.Fatal("the seeded symbol is gone")
	}
	dir := t.TempDir()
	changed, overlay := filepath.Join(dir, "graph.go"), filepath.Join(dir, "overlay.json")
	config, err := json.Marshal(map[string]map[string]string{"Replace": {source: changed}})
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{changed: []byte(seeded), overlay: config} {
		if err := os.WriteFile(name, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	results, err := CollectProbeResults(t.Context(), ".", "-overlay="+overlay)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		if r.ID == "S54" && !r.Passed && strings.Contains(r.Log, "compose.Load") {
			return
		}
	}
	t.Errorf("S54 did not fail on the removed symbol: %+v", results)
}

func TestProbeRules(t *testing.T) {
	for path, want := range map[string]bool{
		"os":                        true,
		module + "/pkg/lang":        true,
		module + "/internal/core":   false,
		module + "/pkg/x/internal":  false,
		module + "/cmd/fathom-lang": false,
		"example.com/other":         false,
	} {
		if publicImport(path) != want {
			t.Errorf("publicImport(%s) = %t", path, !want)
		}
	}
	dir := t.TempDir()
	long := "package main\n" + strings.Repeat("\n", maxProbeLines)
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(long), 0o600); err != nil {
		t.Fatal(err)
	}
	if reason, err := checkSource(dir); err != nil || reason != "length" {
		t.Errorf("a long probe read %q, %v", reason, err)
	}
}
