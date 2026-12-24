package extractor

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

type dockerNames struct {
	Path   string   `json:"path"`
	Error  bool     `json:"error"`
	Stages []string `json:"stages"`
	Args   []string `json:"args"`
	Env    []string `json:"env"`
}

// The recorded answers are BuildKit's parser and instructions packages over the fixtures, written by judge.go
// beside them. A read that is complete names the same stages, ARG names and ENV names.
func TestDockerfileNamesAgreeWithBuildKit(t *testing.T) {
	recorded, err := os.Open("../../calibration/oracles/lang-library/lp2-86/recorded.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer recorded.Close()
	// These are the reads that must say they are incomplete. BuildKit rejects one and reads a value word of the
	// other as a name.
	incomplete := map[string]bool{"rejected-env.Dockerfile": true, "split-default.Dockerfile": true}
	x, err := NewDockerfileExtractor()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = x.Close() })
	seen := 0
	for scanner := bufio.NewScanner(recorded); scanner.Scan(); seen++ {
		var want dockerNames
		if err := json.Unmarshal(scanner.Bytes(), &want); err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(want.Path)
		src, err := os.ReadFile(filepath.Join("testdata/lp2-86", name))
		if err != nil {
			t.Fatal(err)
		}
		res, err := x.ExtractDoorDoc("svc", "Dockerfile", src)
		if err != nil {
			t.Fatal(err)
		}
		if got := res.Incomplete != ""; got != incomplete[name] {
			t.Errorf("%s: incomplete %q, want incomplete %v", name, res.Incomplete, incomplete[name])
		}
		if res.Incomplete != "" {
			continue
		}
		got := dockerNamesOf(res)
		if want.Error || !slices.Equal(got.Stages, want.Stages) || !slices.Equal(got.Args, want.Args) || !slices.Equal(got.Env, want.Env) {
			t.Errorf("%s: stages %q ARG %q ENV %q, BuildKit %q %q %q (error %v)",
				name, got.Stages, got.Args, got.Env, want.Stages, want.Args, want.Env, want.Error)
		}
	}
	if files, _ := filepath.Glob("testdata/lp2-86/*.Dockerfile"); seen != len(files) {
		t.Fatalf("%d recorded answers for %d fixtures", seen, len(files))
	}
}

// dockerNamesOf is a read in the judge's shape. A stage is its lowercased alias, or empty, and each stage has one
// symbol.
func dockerNamesOf(res DocResult) dockerNames {
	got := dockerNames{Stages: []string{}, Args: []string{}, Env: []string{}}
	stages := 0
	for _, n := range res.Nodes {
		switch n.Kind {
		case core.KindDockerStage:
			stages++
		case "DockerfileArg":
			got.Args = append(got.Args, n.Name)
		case "DockerfileEnv":
			got.Env = append(got.Env, n.Name)
		}
	}
	for _, f := range res.Facts {
		if f.Key == "docker.stage.index" {
			got.Stages = append(got.Stages, "")
		}
	}
	facts := len(got.Stages)
	index := -1
	for _, f := range res.Facts {
		switch f.Key {
		case "docker.stage.index":
			index, _ = strconv.Atoi(f.Value)
		case "docker.stage.alias":
			got.Stages[index] = f.Value
		}
	}
	if stages != facts {
		got.Stages = append(got.Stages, "symbols="+strconv.Itoa(stages))
	}
	slices.Sort(got.Args)
	slices.Sort(got.Env)
	return got
}
