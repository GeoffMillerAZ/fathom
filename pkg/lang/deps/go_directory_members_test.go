package deps_test

import (
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestGoDirectoryMembersUsesBasenameForTargetSuffix(t *testing.T) {
	tree := fstest.MapFS{
		"dep.v1/a.go":       {Data: []byte("package dep\n")},
		"dep.v1/z_linux.go": {Data: []byte("package dep\n")},
	}
	got := deps.GoDirectoryMembers(t.Context(), tree, "dep.v1")
	if !got.Listed || got.Package != "dep" || !slices.Equal(got.Conditional, []string{"dep.v1/z_linux.go"}) {
		t.Fatalf("directory prefix obscured the member's target suffix: %+v", got)
	}
}
