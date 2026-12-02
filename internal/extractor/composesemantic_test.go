package extractor

import (
	"slices"
	"strings"
	"testing"
)

func TestComposeDoorRefusesUnresolvedDeclarationShapes(t *testing.T) {
	const src = `name: fixture
include:
  - path: local.compose.yaml
  - path: ${FRAGMENT}
x-base: &base
  image: example/cache
services:
  dynamic:
    <<: *base
    extends:
      file: [unexpected]
      service: template
    build: [unexpected]
    depends_on:
      queue: [unexpected]
      health:
        restart: ${RESTART}
      web:
        required: false
`
	doc, err := NewDocDialectExtractor("docker-compose")
	if err != nil {
		t.Fatal(err)
	}
	x := &ComposeDocExtractor{DocExtractor: doc}
	got, err := x.ExtractDoorDoc("test", "compose.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	wantUnknown := map[DocUnresolved]bool{
		{From: "compose.yaml", Edge: "compose.merge", Reason: "merged-configuration", Line: 2}:                true,
		{From: "dynamic", Edge: "compose.merge", Reason: "merged-configuration", Line: 9}:                     true,
		{From: "dynamic", Edge: "compose.merge", Reason: "merged-configuration", Line: 10}:                    true,
		{From: "dynamic", Edge: "compose.extends.file", Reason: "unsupported-source-shape", Line: 11}:         true,
		{From: "dynamic", Edge: "compose.build", Reason: "unsupported-build-shape", Line: 13}:                 true,
		{From: "dynamic", Edge: "compose.depends_on.queue", Reason: "unsupported-dependency-shape", Line: 15}: true,
		{From: "dynamic", Edge: "compose.depends_on.health.restart", Reason: "interpolation", Line: 17}:       true,
	}
	for _, unresolved := range got.Unresolved {
		delete(wantUnknown, unresolved)
	}
	if len(wantUnknown) != 0 {
		t.Errorf("missing refusals %v in %+v", wantUnknown, got.Unresolved)
	}
	if !slices.Contains(got.Facts, DocFact{Entity: "dynamic", Key: "compose.extends.file_class", Value: "unknown", Line: 11}) {
		t.Errorf("malformed extends target has no classification: %+v", got.Facts)
	}
	if slices.ContainsFunc(got.Facts, func(f DocFact) bool {
		return strings.HasPrefix(f.Key, "compose.depends_on.queue.")
	}) {
		t.Errorf("invented queue defaults: %+v", got.Facts)
	}
	var localIncludes int
	for _, ref := range got.CrossFile {
		if ref.Edge == "includes" && ref.Target == "local.compose.yaml" && ref.Line == 3 {
			localIncludes++
		}
	}
	if localIncludes != 1 {
		t.Errorf("scalar path include has %d occurrences in %+v", localIncludes, got.CrossFile)
	}
}
