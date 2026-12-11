package lang

import (
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/langroute"
)

func TestDocumentNotesPreserveExistingOutputWhenEmpty(t *testing.T) {
	project := func(doc *extractor.DocResult) Result {
		result := Result{Notes: []string{"existing diagnostic"}}
		result.fill(langroute.Extraction{Doc: doc}, nil)
		return result
	}
	baseline, err := json.Marshal(project(nil))
	if err != nil {
		t.Fatal(err)
	}
	empty, err := json.Marshal(project(&extractor.DocResult{Notes: []string{}}))
	if err != nil || string(empty) != string(baseline) {
		t.Fatalf("an empty document note changed the public output: %s (%v)", empty, err)
	}
	result := project(&extractor.DocResult{Notes: []string{"expression at line 7"}})
	if result.Incomplete || !reflect.DeepEqual(result.Notes, []string{"existing diagnostic", "expression at line 7"}) {
		t.Fatalf("document note projection changed diagnostics: %+v", result)
	}
}

func TestKubernetesEmptyDocumentNotesKeepIncumbentDiagnostic(t *testing.T) {
	const path = "config.yaml"
	src := []byte("apiVersion: v1\nkind: ConfigMap\nmetadata: {name: [\n")
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	incumbent, _, ok, _ := reader.router.ResolveExtractor(path, src, siblingIndex(path, nil))
	reporter, reports := incumbent.(extractor.ReportingExtractor)
	if !ok || !reports {
		t.Fatal("malformed manifest did not reach the incumbent reporting extractor")
	}
	nodes, diagnostic, err := reporter.ExtractReport(serviceID, path, src)
	if err != nil || diagnostic == "" || len(nodes) != 0 {
		t.Fatalf("invalid diagnostic control: %q, %v", diagnostic, err)
	}
	want := newResult(path)
	want.Dialect = "kubernetes"
	want.Level, _ = levelOf(reader.levels, want.Dialect)
	want.Incomplete = true
	want.Notes = append(want.Notes, "incomplete: "+scrubNote(diagnostic))
	got, err := reader.Extract(context.Background(), File{Path: path, Src: src})
	if err != nil || len(got.Unresolved) != 1 || got.Unresolved[0].Reason != "undecodable" ||
		got.Unresolved[0].Line != 1 {
		t.Fatalf("malformed document lacks typed disclosure: %+v, %v", got, err)
	}
	if got.SyntaxErrorCount != 1 || !reflect.DeepEqual(got.SyntaxErrors, []SyntaxError{
		{Line: 3, EndLine: 3, Kind: "error"},
	}) {
		t.Fatalf("malformed document lacks its syntax position: %+v", got.SyntaxErrors)
	}
	got.Unresolved = want.Unresolved
	got.SyntaxErrors, got.SyntaxErrorCount = nil, 0
	before, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(got)
	if err != nil || string(after) != string(before) {
		t.Fatalf("the real malformed-document route changed its diagnostic bytes:\n%s\n%s (%v)", before, after, err)
	}
}

func TestKubernetesTemplateKeepsEmbeddedDiagnostic(t *testing.T) {
	const config = `apiVersion: v1
kind: ConfigMap
metadata: {name: alert-config}
data:
  alertmanager.yaml: |
    route: [
    receivers: [
`
	const pod = `---
apiVersion: v1
kind: Pod
metadata:
  name: '{{ .Values.name }}'
`
	t.Run("embedded decode", func(t *testing.T) {
		checkKubernetesEmbeddedDiagnostic(t, []byte(config+pod), 9)
	})
	t.Run("literal marker", func(t *testing.T) {
		checkKubernetesEmbeddedDiagnostic(t, []byte(config+"      ---\n    ]\n"+pod), 11)
	})
	t.Run("plain literal marker", func(t *testing.T) {
		plain := strings.Replace(config, "alertmanager.yaml", "message", 1)
		checkKubernetesEmbeddedDiagnostic(t, []byte(plain+"      ---\n    ]\n"+pod), 11)
	})
}

func checkKubernetesEmbeddedDiagnostic(t *testing.T, src []byte, templateLine int) {
	t.Helper()
	const path = "config.yaml"
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	incumbent, _, ok, _ := reader.router.ResolveExtractor(path, src, siblingIndex(path, nil))
	reporter, reports := incumbent.(extractor.ReportingExtractor)
	if !ok || !reports {
		t.Fatal("embedded manifest did not reach its reporting extractor")
	}
	_, diagnostic, err := reporter.ExtractReport(serviceID, path, src)
	if err != nil || diagnostic == "" {
		t.Fatalf("invalid embedded diagnostic control: %q, %v", diagnostic, err)
	}
	got, err := reader.Extract(context.Background(), File{Path: path, Src: src})
	if err != nil || !got.Incomplete || !reflect.DeepEqual(got.Notes, []string{"incomplete: " + scrubNote(diagnostic)}) {
		t.Fatalf("embedded diagnostic changed: %q, %v", got.Notes, err)
	}
	if len(got.Unresolved) != 1 || got.Unresolved[0].Reason != "templated" || got.Unresolved[0].Line != templateLine {
		t.Fatalf("missing template disclosure: %+v", got.Unresolved)
	}
}

// siblingDirs decides which YAML and CUE files the door treats as tree
// dependent by directory name. The check verb reads those files as unobserved
// (cmd/fathom-lang TestTreeContextDirectoryNamesPinned probes the same list), so
// a name added or removed here must move that list and the LX-3 reading with it.
func TestSiblingDirsPinned(t *testing.T) {
	var got []string
	for name := range siblingDirs {
		got = append(got, name)
	}
	slices.Sort(got)
	want := []string{"defaults", "group_vars", "handlers", "host_vars", "inventory", "meta", "roles", "tasks", "templates", "vars"}
	if !slices.Equal(got, want) {
		t.Errorf("siblingDirs %v, pinned %v", got, want)
	}
}
