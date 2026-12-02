package lang_test

import (
	"reflect"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestKustomizeFileFormsDiscloseObjectTargets(t *testing.T) {
	const source = `apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
patchesStrategicMerge:
- patch.yaml
- https://example.invalid/remote.yaml
- /outside/patch.yaml
- "${PATCH_PATH}"
- '[west].yaml'
- '[west coast].yaml'
- '@west.yaml'
- 'patch #1.yaml'
replacements:
- path: replacement.yaml
- path: https://example.invalid/replacement.yaml
- path: /outside/replacement.yaml
`
	const name = "overlay/kustomization.yaml"
	result := extract(t, newReader(t), name, source)
	files := []view.FileResult{
		{Path: name, Result: result},
		{Path: "overlay/patch.yaml", Result: lang.Result{Dialect: "kubernetes"}},
		{Path: "overlay/[west].yaml", Result: lang.Result{Dialect: "kubernetes"}},
		{Path: "overlay/[west coast].yaml", Result: lang.Result{Dialect: "kubernetes"}},
		{Path: "overlay/@west.yaml", Result: lang.Result{Dialect: "kubernetes"}},
		{Path: "overlay/patch #1.yaml", Result: lang.Result{Dialect: "kubernetes"}},
		{Path: "overlay/replacement.yaml", Result: lang.Result{Dialect: "generic-yaml"}},
	}
	type site struct {
		edge string
		line int
	}
	type outcome struct{ target, reason string }
	got := map[site]outcome{}
	for _, row := range view.Links(files) {
		id := site{row.Edge, row.Line}
		if _, duplicate := got[id]; duplicate {
			t.Fatalf("duplicate link site: %+v", id)
		}
		value := outcome{reason: row.Reason}
		if row.To != nil {
			value.target = row.To.Path
		}
		got[id] = value
	}
	want := map[site]outcome{
		{"patch", 4}:               {"overlay/patch.yaml", ""},
		{"patch", 5}:               {"", "remote"},
		{"patch", 6}:               {"", "unreadable"},
		{"patch-target", 4}:        {"", "needs-render"},
		{"patch-target", 5}:        {"", "remote"},
		{"patch-target", 6}:        {"", "unreadable"},
		{"patch", 7}:               {"", "needs-render"},
		{"patch-target", 7}:        {"", "needs-render"},
		{"patch", 8}:               {"overlay/[west].yaml", ""},
		{"patch-target", 8}:        {"", "needs-render"},
		{"patch", 9}:               {"overlay/[west coast].yaml", ""},
		{"patch", 10}:              {"overlay/@west.yaml", ""},
		{"patch", 11}:              {"overlay/patch #1.yaml", ""},
		{"patch-target", 9}:        {"", "needs-render"},
		{"patch-target", 10}:       {"", "needs-render"},
		{"patch-target", 11}:       {"", "needs-render"},
		{"replacement-config", 13}: {"overlay/replacement.yaml", ""},
		{"replacement-config", 14}: {"", "remote"},
		{"replacement-config", 15}: {"", "unreadable"},
		{"replacement-target", 13}: {"", "needs-render"},
		{"replacement-target", 14}: {"", "remote"},
		{"replacement-target", 15}: {"", "unreadable"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("file and object outcomes = %+v, want %+v", got, want)
	}
}
