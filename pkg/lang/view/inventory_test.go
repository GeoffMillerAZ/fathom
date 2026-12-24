package view

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestInventoryPreservesImageAndActionOccurrences(t *testing.T) {
	const digest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const workflow = ".github/workflows/ci.yml"
	actions := FileResult{Path: workflow, Result: lang.Result{
		Dialect: "github-actions",
		Facts: []lang.Fact{
			{Entity: "job", Key: "gha.uses.pin_class", Value: "commit", Line: 4},
			{Entity: "job", Key: "gha.uses.reference", Value: "example/checkout@aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Line: 4},
			{Entity: "job", Key: "gha.uses.pin_class", Value: "local", Line: 5},
			{Entity: "job", Key: "gha.uses.pin_class", Value: "container", Line: 6},
			{Entity: "job", Key: "image.pin_class", Value: "untagged", Line: 6},
			{Entity: "job", Key: "image.repository", Value: "example/helper", Line: 6},
			{Entity: "job", Key: "image.value_class", Value: "literal", Line: 6},
			{Entity: "job", Key: "gha.uses.pin_class", Value: "tag", Line: 8},
			{Entity: "job", Key: "gha.uses.pin_class", Value: "branch", Line: 8},
			{Entity: "job", Key: "gha.uses.reference", Value: "example/action@refs/heads/main", Line: 8},
			{Entity: "job", Key: "gha.uses.reference", Value: "example/action@refs/tags/v2", Line: 8},
			{Entity: "job", Key: "gha.uses.pin_class", Value: "unknown", Line: 9},
		},
	}}
	docker := FileResult{Path: "Dockerfile", Result: lang.Result{
		Dialect: "dockerfile",
		Facts: []lang.Fact{
			{Entity: "base", Key: "image.pin_class", Value: "digest", Line: 2},
			{Entity: "base", Key: "image.repository", Value: "os/base", Line: 2},
			{Entity: "base", Key: "image.registry", Value: "registry.example.test:5000", Line: 2},
			{Entity: "base", Key: "image.tag", Value: "v1", Line: 2},
			{Entity: "base", Key: "image.digest", Value: digest, Line: 2},
			{Entity: "base", Key: "image.value_class", Value: "defaulted", Line: 2},
			{Entity: "next", Key: "image.pin_class", Value: "none", Line: 3},
			{Entity: "future", Key: "image.pin_class", Value: "unknown", Line: 6},
			{Entity: "future", Key: "image.value_class", Value: "expression", Line: 6},
			{Entity: "bad", Key: "image.pin_class", Value: "tag", Line: 0},
		},
	}}
	want := []InventoryEntry{
		{Kind: "github-actions-use", Reference: "example/checkout@aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", PinClass: "commit", Source: InputSite{Path: workflow, Entity: "job", Fact: "gha.uses.pin_class", Line: 4}},
		{Kind: "image", Reference: "example/helper", PinClass: "untagged", ValueClass: "literal", Repository: "example/helper", Source: InputSite{Path: workflow, Entity: "job", Fact: "image.pin_class", Line: 6}},
		{Kind: "github-actions-use", PinClass: "unknown", Source: InputSite{Path: workflow, Entity: "job", Fact: "gha.uses.pin_class", Line: 8}},
		{Kind: "github-actions-use", PinClass: "unknown", Source: InputSite{Path: workflow, Entity: "job", Fact: "gha.uses.pin_class", Line: 8}},
		{Kind: "github-actions-use", PinClass: "unknown", Source: InputSite{Path: workflow, Entity: "job", Fact: "gha.uses.pin_class", Line: 9}},
		{Kind: "image", Reference: "registry.example.test:5000/os/base:v1@" + digest, PinClass: "digest", ValueClass: "defaulted", Registry: "registry.example.test:5000", Repository: "os/base", Source: InputSite{Path: "Dockerfile", Entity: "base", Fact: "image.pin_class", Line: 2}},
		{Kind: "image", PinClass: "unknown", ValueClass: "expression", Source: InputSite{Path: "Dockerfile", Entity: "future", Fact: "image.pin_class", Line: 6}},
	}
	for _, files := range [][]FileResult{{docker, actions}, {actions, docker}} {
		got := Inventory(files)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("inventory = %#v, want %#v", got, want)
		}
		for _, row := range got {
			if !slices.ContainsFunc(files, func(file FileResult) bool {
				return file.Path == row.Source.Path && slices.ContainsFunc(file.Result.Facts, func(fact lang.Fact) bool {
					return fact.Entity == row.Source.Entity && fact.Key == row.Source.Fact && fact.Line == row.Source.Line
				})
			}) {
				t.Errorf("entry has no source fact: %+v", row)
			}
		}
	}
}

func TestInventoryKeepsWrittenConstraintsAtTheirOwnLines(t *testing.T) {
	const constraint = ">= 1.0,  < 2.0"
	files := []FileResult{
		{Path: "Chart.yaml", Result: lang.Result{Dialect: "helm", Facts: []lang.Fact{
			{Entity: "dependencies[0]", Key: "helm.dependency.input", Value: "widget", Line: 4},
			{Entity: "dependencies[0]", Key: "input.constraint", Value: "~1.2.0", Line: 5},
		}}},
		{Path: "main.tf", Result: lang.Result{Dialect: "terraform", Facts: []lang.Fact{
			{Entity: "module.widget", Key: "terraform.module.source", Value: "example/widget/aws", Line: 8},
			{Entity: "module.widget", Key: "input.constraint", Value: constraint, Line: 9},
			{Entity: "provider.widget", Key: "terraform.provider.source", Value: "example/widget", Line: 3},
			{Entity: "provider.other", Key: "terraform.provider.source", Value: "example/other", Line: 4},
			{Entity: "provider.other", Key: "input.constraint", Value: "", Line: 5},
			{Entity: "module.vcs", Key: "terraform.module.source", Value: "git::https://example.test/module.git", Line: 12},
			{Entity: "module.vcs", Key: "terraform.module.source_selector", Value: "present", Line: 12},
		}}},
	}
	want := []InventoryEntry{
		{Kind: "helm-chart", Reference: "widget", PinClass: "constraint", Constraint: "~1.2.0", Source: InputSite{Path: "Chart.yaml", Entity: "dependencies[0]", Fact: "input.constraint", Line: 5}},
		{Kind: "terraform-provider", Reference: "example/widget", PinClass: "unpinned", Source: InputSite{Path: "main.tf", Entity: "provider.widget", Fact: "terraform.provider.source", Line: 3}},
		{Kind: "terraform-provider", Reference: "example/other", PinClass: "unknown", Source: InputSite{Path: "main.tf", Entity: "provider.other", Fact: "terraform.provider.source", Line: 4}},
		{Kind: "terraform-module", Reference: "example/widget/aws", PinClass: "constraint", Constraint: constraint, Source: InputSite{Path: "main.tf", Entity: "module.widget", Fact: "input.constraint", Line: 9}},
		{Kind: "terraform-module", Reference: "git::https://example.test/module.git", PinClass: "unknown", Source: InputSite{Path: "main.tf", Entity: "module.vcs", Fact: "terraform.module.source", Line: 12}},
	}
	if got := Inventory(files); !reflect.DeepEqual(got, want) {
		t.Fatalf("inventory = %#v, want %#v", got, want)
	}
}

func TestInventoryReportsUnknownForWhatItDidNotRead(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	for _, tc := range []struct {
		name, path, src string
		want            []string
	}{
		{"incomplete terraform", "main.tf", "module \"x\" {\n  source = \"a/b/c\"\n  count = (\n  version = \"1.0.0\"\n}\n",
			[]string{"2 terraform-module a/b/c unknown"}},
		{"dockerfile sources", "Dockerfile", "# syntax=docker/dockerfile:1.4\nFROM alpine AS base\nFROM scratch\n" +
			"COPY --from=base /a /b\nCOPY --from=0 /a /b\nCOPY --from=nginx:1.25 /x /y\n" +
			"RUN --mount=type=bind,from=golang:1.22,target=/g true\n" +
			"COPY --from=scratch /a /b\nRUN --mount=from=scratch,target=/s true\n" +
			"COPY --from=1 /a /b\nCOPY --from=5 /a /b\nRUN --mount=from=-1,target=/n true\n",
			[]string{"1 image  unknown", "2 image alpine untagged", "6 image  unknown", "7 image  unknown"}},
		{"provider blocks", "main.tf", "provider \"google\" {}\nprovider \"google\" {\n  alias = \"b\"\n}\n" +
			"provider \"aws\" {}\nprovider \"terraform\" {}\nterraform {\n  required_providers {\n    aws = { source = \"hashicorp/aws\" }\n  }\n}\n",
			[]string{"1 terraform-provider  unknown", "9 terraform-provider hashicorp/aws unpinned"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := reader.Extract(t.Context(), lang.File{Path: tc.path, Src: []byte(tc.src)})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, e := range Inventory([]FileResult{{Path: tc.path, Result: result}}) {
				got = append(got, fmt.Sprintf("%d %s %s %s", e.Source.Line, e.Kind, e.Reference, e.PinClass))
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("inventory = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestInventoryListsAComposeImageAMergeBringsIn(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	got, err := reader.Extract(t.Context(), lang.File{Path: "compose.yaml", Src: []byte("x-b: &b {image: nginx:1.25}\nservices:\n  a: {<<: *b}\n")})
	if err != nil {
		t.Fatal(err)
	}
	entries := Inventory([]FileResult{{Path: "compose.yaml", Result: got}})
	if len(entries) != 1 || entries[0].Source.Entity != "compose.a" || entries[0].PinClass != "unknown" {
		t.Fatalf("entries %+v", entries)
	}
}

func TestInventoryListsNoActionForALocalCallWithoutItsFolder(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const path = ".github/workflows/u.yml"
	got, err := reader.Extract(context.Background(), lang.File{Path: path, Src: []byte(
		"on: push\njobs:\n  a:\n    uses: ./x/action.yml\n  b:\n    uses: owner/repo/.github/workflows/w.yml@v1\n")})
	if err != nil {
		t.Fatal(err)
	}
	entries := Inventory([]FileResult{{Path: path, Result: got}})
	if len(entries) != 1 || entries[0].Source.Line != 6 {
		t.Fatalf("want only the remote call, got %+v", entries)
	}
}
