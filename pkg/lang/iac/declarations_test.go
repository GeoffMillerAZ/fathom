package iac_test

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

func TestTerraformDeclarationsThroughReadFileAndModule(t *testing.T) {
	const src = `terraform {
  required_providers {
    widget = { source = "example/widget", version = ">= 1.0.0" }
  }
}
variable "id" {
  default = "fixture-default"
}
locals {
  chosen = var.id
}
output "id" {
  value = local.chosen
}
moved {
  from = widget_thing.old
  to   = widget_thing.new
}
removed {
  from = widget_thing.retired
  lifecycle {
    destroy = false
  }
}
import {
  to = widget_thing.new
  id = "fixture-import-identifier"
}
`
	ctx := context.Background()
	individual, err := iac.ReadFile(ctx, "main.tofu", []byte(src), iac.WithTerraformDeclarations())
	if err != nil {
		t.Fatal(err)
	}
	module, err := iac.ReadModule(ctx, fstest.MapFS{"main.tofu": {Data: []byte(src)}}, ".", iac.WithTerraformDeclarations())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"required_providers", "variable", "locals", "output", "moved", "removed", "import"}
	for _, opts := range [][]iac.Option{nil, {iac.WithValues()}} {
		old, err := iac.ReadFile(ctx, "main.tofu", []byte(src), opts...)
		if err != nil || len(old.Declarations) != 0 {
			t.Fatalf("an existing read acquired the new declarations: %v", err)
		}
	}
	for _, opts := range [][]iac.Option{
		{iac.WithValues(), iac.WithTerraformDeclarations()},
		{iac.WithTerraformDeclarations(), iac.WithValues()},
	} {
		if set, err := iac.ReadFile(ctx, "main.tofu", []byte(src), opts...); err == nil || set != nil {
			t.Fatal("the declaration read accepted a value request")
		}
	}
	for _, set := range []*iac.ResourceSet{individual, module} {
		var kinds []string
		for _, declaration := range set.Declarations {
			kinds = append(kinds, declaration.Kind)
			if declaration.Span.File != "main.tofu" || declaration.Span.StartLine < 1 || len(declaration.Attrs) == 0 {
				t.Errorf("declaration lacks source evidence: %+v", declaration)
			}
			for _, attr := range declaration.Attrs {
				if attr.Value != nil {
					t.Errorf("source declaration leaked a value at %s", attr.Path)
				}
			}
		}
		if !reflect.DeepEqual(kinds, want) {
			t.Fatalf("declarations = %v, want %v", kinds, want)
		}
		if set.Declarations[1].Name != "id" || set.Declarations[3].Name != "id" {
			t.Fatal("variable or output label is missing")
		}
		moved := set.Declarations[4]
		if !reflect.DeepEqual(moved.Attrs[0].Refs, []string{"widget_thing.old"}) ||
			!reflect.DeepEqual(moved.Attrs[1].Refs, []string{"widget_thing.new"}) {
			t.Errorf("moved refs: %+v", moved.Attrs)
		}
		data, err := json.Marshal(set)
		if err != nil || strings.Contains(string(data), "fixture-import-identifier") || strings.Contains(string(data), "fixture-default") ||
			strings.Contains(string(data), "example/widget") || strings.Contains(string(data), ">= 1.0.0") {
			t.Fatalf("encoded declaration values: %s (%v)", data, err)
		}
	}
}

func TestLX25ReadEvidenceDisclosesOverrideWithoutNewFacts(t *testing.T) {
	const override = "variable \"excluded\" { default = \"unreleased-value\" }\n"
	individual, err := iac.ReadFile(t.Context(), "settings_override.tf", []byte(override), iac.WithTerraformDeclarations())
	if err != nil {
		t.Fatal(err)
	}
	module, err := iac.ReadModule(t.Context(), fstest.MapFS{
		"main.tf":              {Data: []byte("variable \"included\" {}\n")},
		"settings_override.tf": {Data: []byte(override)},
	}, ".", iac.WithTerraformDeclarations())
	if err != nil {
		t.Fatal(err)
	}
	if len(individual.Declarations) != 0 || len(module.Declarations) != 1 || module.Declarations[0].Name != "included" {
		t.Fatal("override generated a structured declaration")
	}
	for _, read := range []*iac.ResourceSet{individual, module} {
		if !slices.Contains(read.Evidence.Unread, "settings_override.tf") ||
			!slices.ContainsFunc(read.Evidence.Unknowns, func(u iac.UnknownReason) bool {
				return u.Code == iac.UnknownUnsupportedForm && u.Span.File == "settings_override.tf" &&
					slices.Contains(u.DecidableBy, iac.DecidePlan)
			}) {
			t.Fatalf("override lacks a value-free read disclosure: %+v", read.Evidence)
		}
		body, err := json.Marshal(read)
		if err != nil || strings.Contains(string(body), "unreleased-value") {
			t.Fatal("unexpected value in source evidence")
		}
	}
}
