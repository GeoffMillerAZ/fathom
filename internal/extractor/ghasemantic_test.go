package extractor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLX26DoorPassKeepsIncumbentDocumentRead(t *testing.T) {
	reader, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	incumbent := loadGitHubActionsExtractor(t)
	const file = ".github/workflows/caller.yml"
	src, err := os.ReadFile(filepath.Join("dialects", "github-actions", "testdata", "lx-26", file))
	if err != nil {
		t.Fatal(err)
	}
	before, err := incumbent.ExtractDoc("svc", file, src)
	if err != nil {
		t.Fatal(err)
	}
	door, err := reader.ExtractDoorDoc("svc", file, src)
	if err != nil || door.Incomplete != "" {
		t.Fatalf("door reading incomplete: %s (%v)", door.Incomplete, err)
	}
	if !slices.ContainsFunc(door.Facts, func(f DocFact) bool {
		return f.Entity == "local" && f.Key == "gha.secret.credential.present" && f.Value == "supplied"
	}) {
		t.Fatal("caller secret name is missing from the door")
	}
	product, err := reader.ExtractDoc("svc", file, src)
	if err != nil {
		t.Fatal(err)
	}
	want, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(product)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatal("product document output changed")
	}
}

func TestActionsDoorSeparatesWorkflowAndJobPermissionsWithTheSameName(t *testing.T) {
	const source = `name: build
on: push
permissions: write-all
jobs:
  build:
    permissions:
      id-token: write
    runs-on: ubuntu-latest
    steps:
      - run: exit 0
`
	x, err := NewGitHubActionsDocExtractor()
	if err != nil {
		t.Fatal(err)
	}
	got, err := x.ExtractDoorDoc("svc", ".github/workflows/build.yml", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []DocFact{
		{Entity: "build", Key: "gha.workflow.permissions", Value: "write-all", Line: 3},
		{Entity: "build", Key: "gha.job.permissions", Value: "map", Line: 7},
		{Entity: "build", Key: "gha.job.permissions.id-token.grant", Value: "write", Line: 7},
	} {
		if !slices.Contains(got.Facts, want) {
			t.Errorf("missing %+v in %+v", want, got.Facts)
		}
	}
}
