package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// TestLinksMissing seeds 20 broken references and 21 that the tree cannot
// decide, and reads exactly the broken ones as missing.
func TestLinksMissing(t *testing.T) {
	root := t.TempDir()
	for name, content := range map[string]string{
		".gitignore":  "*.log\nbuild/\n",
		".gitmodules": "[submodule \"lib\"]\n\tpath = vendor/lib\n\turl = https://example.com/lib.git\n",
		"docs/a.md": "[a](gone1.md)\n[b](gone2.png)\n[c](sub/gone3.md)\n[d][r]\n[e](/gone5.md)\n" +
			"[f](../../outside.md)\n[g](trace.log)\n[h](../vendor/lib/x.md)\n[i](../build)\n\n[r]: gone4.md\n",
		"site/mkdocs.yml": "site_name: example\n",
		"site/index.md":   "[a](other-page)\n[b](page.html)\n[c](/rooted.md)\n",
		"compose.yaml": `include:
  - gone6.yaml
  - ../out.yaml
  - ${DIR}/x.yaml
services:
  app:
    build:
      context: .
      dockerfile: gone7.Dockerfile
  worker:
    extends:
      file: gone8.yaml
      service: app
  logger:
    build:
      context: .
      dockerfile: trace.log
`,
		"fixture/.github/workflows/nested.yml": "on: push\njobs:\n  call:\n    uses: ./.github/workflows/gone.yml\n",
		".github/workflows/ci.yml": `on: push
jobs:
  call:
    uses: ./.github/workflows/gone9.yml
  steps:
    runs-on: ubuntu-latest
    steps:
      - uses: ./.github/actions/gone10
      - uses: ./checkout-me/action
      - uses: actions/checkout@v4
`,
		"Makefile": "include gone11.mk\n-include maybe.mk\ninclude generated.mk\n\ngenerated.mk:\n\ttouch $@\n\n" +
			"all:\n\t./scripts/gone12.sh\n\t$(MAKE) -C gonedir13\n\t./bin/tool\n",
		"Taskfile.yml": `version: '3'
includes:
  gone: ./gone14.yml
  maybe:
    taskfile: ./maybe.yml
    optional: true
tasks:
  run:
    cmds:
      - ./scripts/gone15.sh
`,
		"scripts/run.sh": `#!/bin/bash
source "$(dirname "${BASH_SOURCE[0]}")/gone16.sh"
bash "$(dirname "${BASH_SOURCE[0]}")/gone17.sh"
source ./maybe.sh
source "$(dirname "${BASH_SOURCE[0]}")/../build/env.sh"
`,
		"infra/main.tf": "module \"a\" {\n  source = \"./gone18\"\n}\nmodule \"b\" {\n  source = \"../../outside\"\n}\n",
		"k/kustomization.yaml": `resources:
  - gone19.yaml
  - ../../outside
  - trace.log
patches:
  - path: gone20.yaml
`,
	} {
		write(t, root, name, content)
	}
	out, stderr, code := runCmd(t, "links", "-root", root)
	if code != 0 {
		t.Fatalf("links exit %d: %s", code, stderr)
	}
	schema, _, _ := runCmd(t, "schema", "links")
	if err := schemaChecker(t, "links", []byte(schema))([]byte(out)); err != nil {
		t.Fatal(err)
	}
	var report linksReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	var missing, unknown []string
	for _, l := range report.Links {
		if l.Family == "container-image" || l.Edge == "patch-target" {
			continue
		}
		row := l.From.Path
		switch l.Status {
		case "missing":
			if l.Target == nil || l.To != nil || l.Reason != "target-not-in-tree" {
				t.Fatalf("missing row: %+v", l)
			}
			missing = append(missing, l.Target.Path)
		case "unknown":
			unknown = append(unknown, row+" "+l.Reason)
		}
	}
	slices.Sort(missing)
	want := strings.Fields(`.github/actions/gone10/action.yml .github/workflows/gone9.yml docs/gone1.md docs/gone2.png
		docs/gone4.md docs/sub/gone3.md gone11.mk gone14.yml gone5.md gone6.yaml gone7.Dockerfile gone8.yaml
		gonedir13/Makefile infra/gone18 k/gone19.yaml k/gone20.yaml scripts/gone12.sh scripts/gone15.sh
		scripts/gone16.sh scripts/gone17.sh`)
	if !slices.Equal(missing, want) {
		t.Errorf("missing\ngot  %q\nwant %q", missing, want)
	}
	if len(unknown) != 22 {
		t.Errorf("%d unknown, want 22:\n%s", len(unknown), strings.Join(unknown, "\n"))
	}
	facts, _, _ := runCmd(t, "facts", "-root", root)
	var projected factsReport
	if err := json.Unmarshal([]byte(facts), &projected); err != nil {
		t.Fatal(err)
	}
	carried := 0
	for _, l := range projected.Links {
		if l.Status == "missing" {
			carried++
		}
	}
	if carried != len(want) {
		t.Errorf("facts carries %d missing links, want %d", carried, len(want))
	}
}
