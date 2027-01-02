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

// Header-only inventory follows the toolchain's all-tags rule. Expanding a
// package also needs a possible target for each admitted member.
func TestGoDirectoryMembersConflictingTargets(t *testing.T) {
	for _, c := range []struct{ file, tag, wantPackage string }{
		{"a_linux.go", "windows", ""},
		{"a_arm.go", "amd64", ""},
		{"a.go", "windows && linux", ""},
		{"a_linux.go", "android", "lib"},
		{"a_darwin.go", "ios", "lib"},
		{"a.go", "custom", "lib"},
	} {
		tree := fstest.MapFS{
			"lib/base.go":   {Data: []byte("package lib\n")},
			"lib/" + c.file: {Data: []byte("//go:build " + c.tag + "\n\npackage lib\n")},
		}
		got := deps.GoDirectoryMembers(t.Context(), tree, "lib")
		if !got.Listed || got.Package != c.wantPackage || len(got.Members) != 2 || !slices.Equal(got.Conditional, []string{"lib/" + c.file}) {
			t.Errorf("%s %s: package=%q members=%v conditional=%v, want package %q and both files inventoried", c.file, c.tag, got.Package, got.Members, got.Conditional, c.wantPackage)
		}
	}
}
