package langroute

import (
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// The classifying index facts, by field. A marker in treeMarkerNames must set
// one of them, and a new field must be placed here deliberately.
var classifyingIndexFields = []string{"chartDirs", "cueModDirs", "timoniDirs", "ansibleRoleRoots"}
var crossReferenceIndexFields = []string{"Attached", "dockerfileByStem", "dockerfileByDirName", "rootDockerfile", "dockerfileCount"}

func TestTreeMarkersCoverTheClassifyingIndex(t *testing.T) {
	typ := reflect.TypeOf(SiblingIndex{})
	var got []string
	for i := 0; i < typ.NumField(); i++ {
		got = append(got, typ.Field(i).Name)
	}
	want := append(slices.Clone(classifyingIndexFields), crossReferenceIndexFields...)
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("SiblingIndex fields %v changed from %v: say whether the new field classifies a file (then TreeMarkers must produce it) or only cross-references", got, want)
	}
	// Every classifying field is set by some marker, wherever the marker sits.
	for _, dir := range []string{".", "a", "a/b"} {
		set := map[string]bool{}
		for _, name := range treeMarkerNames {
			idx := BuildSiblingIndex([]core.SourceRef{{Path: joinDir(dir, name)}})
			v := reflect.ValueOf(*idx)
			for _, field := range classifyingIndexFields {
				if v.FieldByName(field).Len() > 0 {
					set[field] = true
				}
			}
		}
		for _, field := range classifyingIndexFields {
			if !set[field] {
				t.Errorf("no tree marker sets %s under %q", field, dir)
			}
		}
	}
}

func joinDir(dir, name string) string {
	if dir == "." {
		return name
	}
	return dir + "/" + name
}

func TestTreeMarkersNameEveryAncestor(t *testing.T) {
	got := TreeMarkers("a/b/c.yaml")
	for _, want := range []string{"a/b/Chart.yaml", "a/Chart.yaml", "Chart.yaml", "a/b/timoni.cue", "cue.mod/module.cue", "a/tasks/main.yml", "tasks/main.yaml"} {
		if !slices.Contains(got, want) {
			t.Errorf("missing %q in %v", want, got)
		}
	}
	for _, abs := range TreeMarkers("/x/y/z.yaml") {
		if abs[0] != '/' {
			t.Errorf("absolute path produced relative marker %q", abs)
		}
	}
	idx := BuildSiblingIndex(refsOf(TreeMarkers("a/b/c.yaml")))
	if !idx.hasChartAncestor("a/b") || !idx.hasTimoniAncestor("a/b") || !idx.hasCueModAncestor("a/b") || !ansibleRoleFile("a/b/tasks/x.yml", idx) && !ansibleRoleFile("a/tasks/x.yml", idx) {
		t.Errorf("saturated index lacks a fact: %+v", idx)
	}
}

func refsOf(paths []string) []core.SourceRef {
	refs := make([]core.SourceRef, len(paths))
	for i, p := range paths {
		refs[i] = core.SourceRef{Path: p}
	}
	return refs
}
