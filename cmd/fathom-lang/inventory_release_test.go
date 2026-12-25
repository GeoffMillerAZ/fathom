package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const releaseSeed = `apiVersion: helm.toolkit.fluxcd.io/v2
kind: HelmRelease
metadata: {name: a, namespace: n}
spec:
  chart:
    spec:
      chart: web
      version: 4.5.0
---
apiVersion: helm.toolkit.fluxcd.io/v2
kind: HelmRelease
metadata: {name: patch}
spec:
  chart:
    spec:
      version: "${V}"
---
apiVersion: argoproj.io/v1alpha1
kind: Application
metadata: {name: b}
spec:
  source:
    repoURL: https://tok3n@charts.example.test/x?key=s3cret
    chart: web
    targetRevision: 2.1.0
---
apiVersion: argoproj.io/v1alpha1
kind: ApplicationSet
metadata: {name: s}
spec:
  template:
    spec:
      sources:
        - repoURL: https://git.example.test/r
          targetRevision: main
        - repoURL: https://git.example.test/r
          targetRevision: '{{.rev}}'
        - repoURL: git@git.example.test:o/r
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: OCIRepository
metadata: {name: c}
spec:
  url: oci://registry.example.test/x
  ref: {tag: 1.0.0}
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: GitRepository
metadata: {name: d}
spec:
  url: https://git.example.test/d
  ref:
    commit: 0123456789012345678901234567890123456789
    semver: ">=1.0.0"
---
apiVersion: source.toolkit.fluxcd.io/v1
kind: GitRepository
metadata: {name: e}
spec:
  url: https://git.example.test/e
`

func TestInventoryListsReleasePins(t *testing.T) {
	root := t.TempDir()
	write(t, root, "apps.yaml", releaseSeed)
	write(t, root, "templates/app.yaml", "apiVersion: argoproj.io/v1alpha1\nkind: Application\nspec:\n  source:\n    targetRevision: {{ .Values.rev }}\n{{- end }}\n")
	out, stderr, _ := runCmd(t, "inventory", "-root", root)
	var report inventoryReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("%v: %s", err, stderr)
	}
	var got []string
	for _, row := range report.Inputs {
		got = append(got, strings.Join([]string{fmt.Sprintf("%s:%d", row.Source.Path, row.Source.Line),
			string(row.Kind), row.PinClass, row.Source.Fact, row.Reference, row.Constraint}, "|"))
	}
	want := []string{
		"apps.yaml:8|helm-chart|constraint|spec.chart.spec.version|web|4.5.0",
		"apps.yaml:16|helm-chart|unknown|spec.chart.spec.version||",
		"apps.yaml:25|helm-chart|constraint|spec.source.targetRevision|web|2.1.0",
		"apps.yaml:35|git-source|branch|spec.template.spec.sources.targetRevision|https://git.example.test/r@main|",
		"apps.yaml:37|git-source|unknown|spec.template.spec.sources.targetRevision|https://git.example.test/r|",
		"apps.yaml:38|git-source|untagged|spec.template.spec.sources.repoURL|git.example.test:o/r|",
		"apps.yaml:45|oci-artifact|tag|spec.ref.tag|oci://registry.example.test/x:1.0.0|",
		"apps.yaml:53|git-source|commit|spec.ref.commit|https://git.example.test/d@0123456789012345678901234567890123456789|",
		"apps.yaml:54|git-source|constraint|spec.ref.semver|https://git.example.test/d|>=1.0.0",
		"apps.yaml:60|git-source|untagged|spec.url|https://git.example.test/e|",
		"templates/app.yaml:2|git-source|unknown|kind||",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if strings.Contains(out, "tok3n") || strings.Contains(out, "s3cret") {
		t.Fatal("a repository URL credential was printed")
	}
	if i := slices.IndexFunc(report.Inputs, func(r view.InventoryEntry) bool { return r.Repository != "" }); i < 0 ||
		report.Inputs[i].Repository != "https://charts.example.test/x" || report.Inputs[i].Source.Entity == "" {
		t.Fatalf("Argo chart repository and entity: %+v", report.Inputs)
	}
}

// An alias can put a List inside itself. A List that two aliases reach is read once.
func TestInventoryReleasePinsInAliasedLists(t *testing.T) {
	root := t.TempDir()
	write(t, root, "cycle.yaml", "apiVersion: v1\nkind: List\nitems: &a\n  - {apiVersion: v1, kind: List, items: *a}\n")
	// Each level names the level below it twice.
	shared := "apiVersion: v1\nkind: List\nx0: &l0\n  - {apiVersion: source.toolkit.fluxcd.io/v1, kind: OCIRepository, spec: {ref: {tag: v1}}}\n"
	for i := 1; i <= 40; i++ {
		shared += fmt.Sprintf("x%d: &l%d [{kind: List, items: *l%d}, {kind: List, items: *l%d}]\n", i, i, i-1, i-1)
	}
	write(t, root, "shared.yaml", shared+"items: *l40\n")
	out, stderr, _ := runCmd(t, "inventory", "-root", root)
	var report inventoryReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("%v: %s", err, stderr)
	}
	var got []string
	for _, row := range report.Inputs {
		got = append(got, fmt.Sprintf("%s:%d|%s|%s|%s", row.Source.Path, row.Source.Line, row.Kind, row.PinClass, row.Source.Fact))
	}
	want := []string{"cycle.yaml:4|git-source|unknown|items", "shared.yaml:4|oci-artifact|tag|spec.ref.tag"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v (skipped %v)", got, want, report.Skipped)
	}
}
