package view

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestLX22BuildContextAndExtendsJoin(t *testing.T) {
	const name = "stack/compose.yaml"
	const service = "compose.api"
	const dockerfile = "stack/containers/api/defs/Servicefile"
	const extends = "stack/layers/compose.base.yaml"
	compose := FileResult{Path: name, Result: lang.Result{
		Dialect: "docker-compose",
		Facts: []lang.Fact{
			{Entity: service, Key: "compose.build.context", Value: "./containers/api", Line: 4},
			{Entity: service, Key: "compose.build.context_class", Value: "literal", Line: 4},
			{Entity: service, Key: "compose.build.dockerfile", Value: "defs/Servicefile", Line: 5},
			{Entity: service, Key: "compose.build.dockerfile_class", Value: "literal", Line: 5},
			{Entity: service, Key: "compose.extends.file", Value: "layers/compose.base.yaml", Line: 9},
			{Entity: service, Key: "compose.extends.file_class", Value: "literal", Line: 9},
			{Entity: service, Key: "compose.extends.service", Value: "template", Line: 10},
			{Entity: service, Key: "compose.extends.service_class", Value: "literal", Line: 10},
			{Entity: "compose.worker", Key: "compose.build.context_class", Value: "expression", Line: 13},
			{Entity: "compose.worker", Key: "compose.build.dockerfile", Value: "Dockerfile", Line: 13},
			{Entity: "compose.worker", Key: "compose.build.dockerfile_class", Value: "defaulted", Line: 13},
		},
	}}
	input := []FileResult{
		compose,
		{Path: dockerfile, Result: lang.Result{Skipped: lang.SkipUnclassified}},
		{Path: extends, Result: lang.Result{Dialect: "docker-compose", Symbols: []lang.Symbol{
			{Kind: "ComposeService", Key: "base.template", Name: "template"},
		}}},
	}
	got := Links(input)
	if len(got) != 3 {
		t.Fatalf("links = %+v", got)
	}
	first, second, third := got[0], got[1], got[2]
	if first.Status != "linked" || first.Edge != "build_dockerfile" || first.To == nil || first.To.Path != dockerfile {
		t.Errorf("Dockerfile = %+v", first)
	}
	if second.Status != "linked" || second.Edge != "extends" || second.To == nil || second.To.Path != extends || second.To.Key != "base.template" {
		t.Errorf("extends = %+v", second)
	}
	if third.Status != "unknown" || third.Reason != "needs-render" || third.From.Key != "compose.worker" {
		t.Errorf("interpolation = %+v", third)
	}
}

// A17: Compose auto-loads an override file over the base file and deep-merges
// build, so a value the override leaves defaulted is not definite there.
func TestComposeOverrideDefaultedBuildIsNotDefinite(t *testing.T) {
	file := func(name string) FileResult {
		return FileResult{Path: name, Result: lang.Result{
			Dialect: "docker-compose",
			Facts: []lang.Fact{
				{Entity: "compose.web", Key: "compose.build.context", Value: ".", Line: 3},
				{Entity: "compose.web", Key: "compose.build.context_class", Value: "defaulted", Line: 3},
				{Entity: "compose.web", Key: "compose.build.dockerfile", Value: "Dockerfile.dev", Line: 4},
				{Entity: "compose.web", Key: "compose.build.dockerfile_class", Value: "literal", Line: 4},
			},
		}}
	}
	nested := FileResult{Path: "app/Dockerfile.dev", Result: lang.Result{Skipped: lang.SkipUnclassified}}
	root := FileResult{Path: "Dockerfile.dev", Result: lang.Result{Skipped: lang.SkipUnclassified}}
	for _, name := range []string{"compose.override.yaml", "compose.override.yml",
		"docker-compose.override.yml", "docker-compose.override.yaml"} {
		for _, tree := range [][]FileResult{{file(name), nested}, {file(name), nested, root}} {
			got := Links(tree)
			if len(got) != 1 || got[0].Status != "unknown" || got[0].Reason != "needs-render" || got[0].To != nil {
				t.Errorf("%s with %d files: %+v", name, len(tree), got)
			}
		}
	}
	got := Links([]FileResult{file("compose.yaml"), root})
	if len(got) != 1 || got[0].Status != "linked" || got[0].To == nil || got[0].To.Path != root.Path {
		t.Errorf("base file defaulted context: %+v", got)
	}
}
