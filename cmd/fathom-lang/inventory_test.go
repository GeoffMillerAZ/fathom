package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestInventoryCommandTracesStandaloneFacts(t *testing.T) {
	root := t.TempDir()
	const pin = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	write(t, root, "Dockerfile", "ARG BASE=example/base:v1\nFROM $BASE AS base\nFROM base\nFROM scratch\n")
	write(t, root, "compose.yaml", "services:\n  app:\n    image: example/compose:v2\n")
	write(t, root, "deploy.yaml", "apiVersion: apps/v1\nkind: Deployment\nmetadata: {name: app}\nspec:\n  template:\n    spec:\n      containers:\n      - name: app\n        image: example/deploy\n")
	write(t, root, ".github/workflows/ci.yml", "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n    - uses: example/action@"+pin+"\n    - uses: docker://example/builder:v3\n")
	write(t, root, "README.txt", "fixture text\n")
	const command = "inventory"
	stdout, stderr, code := runCmd(t, command, "-root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("%s exit %d: %s", command, code, stderr)
	}
	var report struct {
		Inputs  []view.InventoryEntry
		Skipped []linkSkip
	}
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		pin, path string
		line      int
	}{
		"example/action@" + pin: {"commit", ".github/workflows/ci.yml", 6},
		"example/builder:v3":    {"tag", ".github/workflows/ci.yml", 7},
		"example/base:v1":       {"tag", "Dockerfile", 2},
		"example/compose:v2":    {"tag", "compose.yaml", 3},
		"example/deploy":        {"untagged", "deploy.yaml", 9},
	}
	if len(report.Inputs) != len(want) || !slices.ContainsFunc(report.Skipped, func(skip linkSkip) bool { return skip.Path == "README.txt" }) {
		t.Fatalf("unexpected inventory: %+v", report)
	}
	for _, row := range report.Inputs {
		expected, ok := want[row.Reference]
		if !ok || expected.pin != row.PinClass || expected.path != row.Source.Path || expected.line != row.Source.Line {
			t.Errorf("unexpected input: %+v", row)
		}
		delete(want, row.Reference)
		if row.Source.Path == "Dockerfile" && row.ValueClass != "defaulted" {
			t.Errorf("defaulted base lost its value class: %+v", row)
		}
	}
	requireInventorySource(t, root, report.Inputs)
	again, _, code := runCmd(t, command, "-root", root)
	if code != 0 || again != stdout {
		t.Fatal("same tree produced different inventory")
	}
	if out, _, code := runCmd(t, command, "Dockerfile"); code != 2 || out != "" {
		t.Errorf("positional argument exit %d: %q", code, out)
	}
	_, stderr, code = runCmd(t, command, "-root", root, "-max-memory", "invalid")
	if code != 2 || !strings.Contains(stderr, "invalid") {
		t.Errorf("invalid capacity exit %d: %q", code, stderr)
	}
}

func TestInventoryCommandKeepsDeclaredConstraints(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Chart.yaml", `apiVersion: v2
name: chart
version: 0.1.0
dependencies:
- name: widget
  version: ">= 1.0.0,  < 2.0.0"
  repository: https://charts.example.test
`)
	write(t, root, "infra/main.tf", `terraform {
  required_providers {
    widget = {
      source = "example/widget"
      version = ">= 1.0,  < 2.0"
    }
  }
}
module "thing" {
  source = "example/thing/widget"
  version = "~> 3.0"
}
module "local" {
  source = "./modules/local"
}
`)
	out, stderr, code := runCmd(t, "inventory", "-root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("inventory exit %d: %s", code, stderr)
	}
	var report struct{ Inputs []view.InventoryEntry }
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	want := []struct {
		kind                        view.InputKind
		reference, constraint, file string
		line                        int
	}{
		{"helm-chart", "widget", ">= 1.0.0,  < 2.0.0", "Chart.yaml", 6},
		{"terraform-provider", "example/widget", ">= 1.0,  < 2.0", "infra/main.tf", 5},
		{"terraform-module", "example/thing/widget", "~> 3.0", "infra/main.tf", 11},
	}
	if len(report.Inputs) != len(want) {
		t.Fatalf("inputs: %+v, want %d entries", report.Inputs, len(want))
	}
	for i, expected := range want {
		got := report.Inputs[i]
		if got.Kind != expected.kind || got.Reference != expected.reference || got.Constraint != expected.constraint ||
			got.PinClass != "constraint" || got.Source.Path != expected.file || got.Source.Line != expected.line || got.Source.Fact != "input.constraint" {
			t.Errorf("row %d: %+v, want %+v", i, got, expected)
		}
	}
	requireInventorySource(t, root, report.Inputs)
}

func TestInventorySchemaRequiresSourceAndConstraint(t *testing.T) {
	schema, stderr, code := runCmd(t, "schema", "inventory")
	if code != 0 {
		t.Fatalf("schema exit %d: %s", code, stderr)
	}
	check := schemaChecker(t, "inventory", []byte(schema))
	const valid = `{"schema_version":1,"files_read":1,"skipped":[],"inputs":[{"kind":"helm-chart","reference":"chart","pin_class":"constraint","constraint":"~2.0.0","source":{"path":"Chart.yaml","entity":"dependencies[0]","fact":"input.constraint","line":5}}]}`
	if err := check([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		strings.Replace(valid, `,"constraint":"~2.0.0"`, "", 1),
		strings.Replace(valid, `"pin_class":"constraint"`, `"pin_class":"tag"`, 1),
		strings.Replace(valid, `"line":5`, `"line":0`, 1),
	} {
		if err := check([]byte(bad)); err == nil {
			t.Errorf("schema accepted %s", bad)
		}
	}
}

func requireInventorySource(t *testing.T, root string, entries []view.InventoryEntry) {
	t.Helper()
	extracted := map[string]*lang.Result{}
	for _, row := range entries {
		path := row.Source.Path
		if extracted[path] == nil {
			out, stderr, code := runCmd(t, "extract", "-root", root, path)
			if code != 0 {
				t.Fatalf("extract %s exit %d: %s", path, code, stderr)
			}
			var shape struct{ Files []fileResult }
			if err := json.Unmarshal([]byte(out), &shape); err != nil || len(shape.Files) != 1 || shape.Files[0].Result == nil {
				t.Fatalf("extract %s: %v", path, err)
			}
			extracted[path] = shape.Files[0].Result
		}
		if !slices.ContainsFunc(extracted[path].Facts, func(fact lang.Fact) bool {
			return fact.Line > 0 && fact.Line == row.Source.Line && fact.Entity == row.Source.Entity && fact.Key == row.Source.Fact &&
				(row.Constraint == "" || fact.Value == row.Constraint)
		}) {
			t.Errorf("input lacks an exact source fact: %+v", row)
		}
	}
}

func TestInventoryCommandDisclosesIncompleteTree(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Dockerfile", "FROM example/base:stable\n")
	write(t, root, ".github/workflows/broken.yml", "jobs: [\n")
	out, stderr, code := runCmd(t, "inventory", "-root", root)
	if code != 1 || !strings.Contains(stderr, "inventory tree read incomplete") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	var report inventoryReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Inputs) != 1 || report.Inputs[0].Reference != "example/base:stable" ||
		len(report.Skipped) != 1 || report.Skipped[0] != (linkSkip{Path: ".github/workflows/broken.yml", Reason: "unreadable"}) {
		t.Fatalf("unexpected partial inventory %+v", report)
	}
}

func TestInventoryRefusesUnwrittenAndLocalInputs(t *testing.T) {
	root := t.TempDir()
	write(t, root, "main.tf", `terraform {
  required_providers {
    terraform = { source = "terraform.io/builtin/terraform" }
  }
}
module "local" { source = "./modules/local" }
module "remote" {
  source = "git::https://fixture-user:fixture-userinfo@example.test/mod.git?ref=v1&token=fixture-query#fixture-fragment"
}
`)
	write(t, root, "override.tf", `module "local" { count = 1 }`)
	write(t, root, "Chart.yaml", `apiVersion: v2
name: chart
version: 0.1.0
dependencies:
- name: bundled
  version: "1.2.3"
- name: remote
  version: 1.2
  repository: https://charts.example.test
`)
	write(t, root, "charts/bundled/Chart.yaml", "apiVersion: v2\nname: bundled\nversion: 1.2.3\n")
	var report inventoryReport
	out, stderr, code := runCmd(t, "inventory", "-root", root)
	if code != 0 {
		t.Fatalf("inventory exit %d: %s", code, stderr)
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	source, stderr, code := runCmd(t, "extract", "-root", root, "main.tf")
	if code != 0 {
		t.Fatalf("extract exit %d: %s", code, stderr)
	}
	for _, wire := range []string{out, source} {
		for _, forbidden := range []string{"fixture-userinfo", "fixture-query", "fixture-fragment"} {
			if strings.Contains(wire, forbidden) {
				t.Error("source locator retained withheld fixture content")
			}
		}
	}
	if len(report.Inputs) != 2 {
		t.Fatalf("inventory includes %d entries, want two external inputs", len(report.Inputs))
	}
	chart, module := report.Inputs[0], report.Inputs[1]
	if chart.Kind != "helm-chart" || chart.Reference != "remote" || chart.Constraint != "1.2" || chart.PinClass != "constraint" || chart.Source.Line != 8 {
		t.Errorf("numeric chart constraint lost its exact source: %+v", chart)
	}
	if module.Kind != "terraform-module" || module.Reference != "git::https://example.test/mod.git" || module.PinClass != "unknown" || module.Source.Line != 8 {
		t.Error("module must retain its locator and unknown pin at the written source line")
	}
	requireInventorySource(t, root, report.Inputs)
}

func TestInventoryKeepsMultilineAndMergedInputFacts(t *testing.T) {
	root := t.TempDir()
	const action = "example/action@aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	write(t, root, ".github/workflows/ci.yml", "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n    - uses:\n        "+action+"\n")
	write(t, root, "Chart.yaml", `apiVersion: v2
name: chart
version: 0.1.0
dependencies:
- &base
  name: first
  version: "1.2.3"
  repository: https://charts.example.test
- <<: *base
  name: second
- <<: *base
  name: 123
`)
	out, stderr, code := runCmd(t, "inventory", "-root", root)
	if code != 0 {
		t.Fatalf("inventory exit %d: %s", code, stderr)
	}
	var report inventoryReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	want := []string{action, "first", "second", "123"}
	if len(report.Inputs) != len(want) {
		t.Fatalf("unexpected inventory: %+v", report)
	}
	for i, input := range report.Inputs {
		if input.Reference != want[i] || input.Source.Line != 7 {
			t.Errorf("row %d has wrong reference or line: %+v", i, input)
		}
		if i == 0 {
			if input.PinClass != "commit" || input.Constraint != "" {
				t.Errorf("multiline action lost its commit: %+v", input)
			}
		} else if input.PinClass != "constraint" || input.Constraint != "1.2.3" {
			t.Errorf("chart dependency lost its written version: %+v", input)
		}
	}
	requireInventorySource(t, root, report.Inputs)
}

func TestInventoryHelmNullDoesNotShiftDependencySites(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Chart.yaml", `apiVersion: v2
name: fixture
version: 0.1.0
dependencies:
- null
- {name: local, version: "1.0.0", repository: "file://charts/local"}
- {name: remote, version: "2.0.0", repository: "https://charts.example.test"}
`)
	out, stderr, code := runCmd(t, "inventory", "-root", root)
	if code != 1 || !strings.Contains(stderr, "tree read incomplete") {
		t.Errorf("null dependency must disclose an incomplete read, got %d: %s", code, stderr)
	}
	var report inventoryReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Inputs) != 1 || len(report.Skipped) != 1 || report.Skipped[0] != (linkSkip{Path: "Chart.yaml", Reason: "unreadable"}) {
		t.Fatalf("unexpected partial inventory: %+v", report)
	}
	row := report.Inputs[0]
	if row.Reference != "remote" || row.Source.Line != 7 || row.Constraint != "2.0.0" || row.PinClass != "constraint" {
		t.Fatalf("dependency attribution shifted: %+v", row)
	}
	requireInventorySource(t, root, report.Inputs)
}

// A6: a required_providers entry with no source resolves to the implied
// registry address hashicorp/<local name> (the built-in "terraform" provider
// excepted), never to the bare local name.
func TestInventoryProviderWithoutSourceUsesImpliedAddress(t *testing.T) {
	root := t.TempDir()
	write(t, root, "main.tf", `terraform {
  required_providers {
    aws = { version = "~> 5.0" }
    terraform = { version = ">= 1.0" }
  }
}
`)
	out, stderr, code := runCmd(t, "inventory", "-root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("inventory exit %d: %s", code, stderr)
	}
	var report struct{ Inputs []view.InventoryEntry }
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Inputs) != 1 {
		t.Fatalf("inputs: %+v, want only the aws provider", report.Inputs)
	}
	got := report.Inputs[0]
	if got.Kind != "terraform-provider" || got.Reference != "hashicorp/aws" || got.PinClass != "constraint" ||
		got.Constraint != "~> 5.0" || got.Source.Entity != "provider.aws" {
		t.Fatalf("sourceless provider: %+v, want reference hashicorp/aws pinned by ~> 5.0", got)
	}
	requireInventorySource(t, root, report.Inputs)
}
