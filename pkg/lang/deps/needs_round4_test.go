package deps_test

// LX-67 round 4: the narrowed complete set (item 1), the standard library
// decided by the reader's inventory (item 2) and the modules outside the
// tree a reading rests on (item 3), each written before its fix.

import (
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// needsRulesComplete is complete as the rules read it: no stopper but the
// narrowing ones. A test of a rule on an input outside the narrowed set
// (a -consumer flag, a native file, a replace line) grades the rule with it;
// the reading itself is not complete there.
func needsRulesComplete(r deps.NeedsReport) bool {
	for _, s := range r.Stoppers {
		if s.Cause != deps.NeedsOutsideCompleteSet {
			return false
		}
	}
	return true
}

func needsNarrowedStop(r deps.NeedsReport, reason string) bool {
	return needsHasStop(r, deps.NeedsOutsideCompleteSet, "", reason)
}

// Item 1: the view reads complete only for a consumer with no -consumer
// flag, no native file in a needed directory, no replace line in the module
// file, and no go.work file or vendor directory at the root. Everything else
// reads not complete with one stopper per reason.
func TestNeedsNarrowedCompleteSet(t *testing.T) {
	base := func() map[string]string {
		return map[string]string{
			"go.mod":          "module example.com/m\n\ngo 1.24\n",
			"cmd/app/main.go": "package main\n\nimport _ \"example.com/m/lib/a\"\n\nfunc main() {}\n",
			"lib/a/a.go":      "package a\n",
		}
	}
	t.Run("inside the narrowed set", func(t *testing.T) {
		r := needsRun(t, needsTree(t, base()), deps.NeedsOptions{Provider: "lib"})
		if !r.Complete || !slices.Equal(r.Needed, []string{"lib/a"}) {
			t.Fatalf("complete %v needed %v stoppers %+v", r.Complete, r.Needed, r.Stoppers)
		}
	})
	t.Run("go.work at the root", func(t *testing.T) {
		// The review's input: the toolchain resolves foo/x to lib/foo/x.
		files := map[string]string{
			"go.mod":          "module example.com/m\n\ngo 1.24\n",
			"go.work":         "go 1.24\n\nuse (\n\t.\n\t./lib/foo\n)\n",
			"lib/foo/go.mod":  "module foo\n\ngo 1.24\n",
			"lib/foo/x/x.go":  "package x\n",
			"cmd/app/main.go": "package main\n\nimport _ \"foo/x\"\n\nfunc main() {}\n",
		}
		r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib"})
		needsNotComplete(t, r, deps.NeedsOutsideCompleteSet)
		if !needsNarrowedStop(r, "go.work") {
			t.Errorf("stoppers %+v, want one naming go.work", r.Stoppers)
		}
	})
	t.Run("consumer flag", func(t *testing.T) {
		r := needsRun(t, needsTree(t, base()), deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
		needsNotComplete(t, r, deps.NeedsOutsideCompleteSet)
		if !needsNarrowedStop(r, "-consumer") {
			t.Errorf("stoppers %+v, want one naming -consumer", r.Stoppers)
		}
	})
	t.Run("native file in a needed directory", func(t *testing.T) {
		files := base()
		files["lib/a/a_amd64.s"] = "TEXT ·f(SB),0,$0\n\tRET\n"
		r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib"})
		needsNotComplete(t, r, deps.NeedsOutsideCompleteSet)
		if !needsHasStop(r, deps.NeedsOutsideCompleteSet, "lib/a/a_amd64.s", "native file") {
			t.Errorf("stoppers %+v, want one on lib/a/a_amd64.s", r.Stoppers)
		}
	})
	t.Run("native file outside the needed directories", func(t *testing.T) {
		files := base()
		files["lib/b/b.go"] = "package b\n"
		files["lib/b/b.c"] = "int b;\n"
		r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib"})
		if !r.Complete {
			t.Fatalf("a native file of a directory nobody needs stopped the reading: %+v", r.Stoppers)
		}
	})
	t.Run("replace line", func(t *testing.T) {
		files := base()
		files["go.mod"] += "\nreplace example.org/unused => example.org/fork v1.0.0\n"
		r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib"})
		needsNotComplete(t, r, deps.NeedsOutsideCompleteSet)
		if !needsHasStop(r, deps.NeedsOutsideCompleteSet, "go.mod", "replace") {
			t.Errorf("stoppers %+v, want one on the replace line", r.Stoppers)
		}
	})
	t.Run("vendor directory at the root", func(t *testing.T) {
		files := base()
		files["vendor/modules.txt"] = "# example.org/x v1.0.0\n"
		r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib"})
		needsNotComplete(t, r, deps.NeedsOutsideCompleteSet)
		if !needsNarrowedStop(r, "vendor") {
			t.Errorf("stoppers %+v, want one naming vendor", r.Stoppers)
		}
	})
	t.Run("one stopper per reason", func(t *testing.T) {
		files := base()
		files["go.mod"] += "\nreplace example.org/unused => example.org/fork v1.0.0\n"
		files["go.work"] = "go 1.24\n\nuse .\n"
		r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
		n := 0
		for _, s := range r.Stoppers {
			if s.Cause == deps.NeedsOutsideCompleteSet {
				n++
			}
		}
		if n != 3 {
			t.Errorf("%d narrowing stoppers, want 3 (consumer flag, replace, go.work): %+v", n, r.Stoppers)
		}
	})
}

// Item 2: the standard library is decided by the reader's own inventory,
// and any other path with no dot in its first element is a U2 stopper.
func TestNeedsDotlessPathIsNotStandardLibrary(t *testing.T) {
	t.Run("replace in go.work", func(t *testing.T) {
		files := map[string]string{
			"go.mod":          "module example.com/m\n\ngo 1.24\n",
			"go.work":         "go 1.24\n\nuse .\n\nreplace foo => ./lib/foo\n",
			"lib/foo/go.mod":  "module foo\n\ngo 1.24\n",
			"lib/foo/x/x.go":  "package x\n",
			"cmd/app/main.go": "package main\n\nimport _ \"foo/x\"\n\nfunc main() {}\n",
		}
		r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib"})
		if r.Complete || !needsHasStop(r, deps.NeedsU2Unresolved, "cmd/app/main.go", "") {
			t.Fatalf("complete %v stoppers %+v, want U2 on the foo/x import", r.Complete, r.Stoppers)
		}
	})
	t.Run("no workspace", func(t *testing.T) {
		files := map[string]string{
			"go.mod":          "module example.com/m\n\ngo 1.24\n",
			"cmd/app/main.go": "package main\n\nimport (\n\t_ \"fmt\"\n\t_ \"foo/x\"\n\t_ \"net/http\"\n)\n\nfunc main() {}\n",
			"lib/a/a.go":      "package a\n",
		}
		r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib"})
		if !needsHasStop(r, deps.NeedsU2Unresolved, "cmd/app/main.go", "") {
			t.Fatalf("stoppers %+v, want U2 on foo/x", r.Stoppers)
		}
		for _, s := range r.Stoppers {
			if s.Raw == "fmt" || s.Raw == "net/http" {
				t.Errorf("a standard library import stopped the reading: %+v", s)
			}
		}
	})
}

// Item 3: a target that ends in "module outside the tree" is listed under
// outside_modules with the first file and line that reached it, since a
// module outside the tree may import a package of this module back.
func TestNeedsListsModulesOutsideTheTree(t *testing.T) {
	files := map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.24\n\nrequire example.org/plugin v1.0.0\n",
		"go.sum": "example.org/plugin v1.0.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n" +
			"example.org/plugin v1.0.0/go.mod h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n",
		"cmd/app/main.go": "package main\n\nimport _ \"example.org/plugin\"\n\nfunc main() {}\n",
		"cmd/app/more.go": "package main\n\nimport _ \"example.org/plugin/sub\"\n",
		"lib/api/api.go":  "package api\n",
	}
	r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib"})
	if !r.Complete {
		t.Fatalf("stoppers %+v, want complete", r.Stoppers)
	}
	want := []deps.NeedsOutsideModule{{Module: "example.org/plugin", File: "cmd/app/main.go", Line: 3}}
	if !slices.Equal(r.OutsideModules, want) {
		t.Fatalf("outside_modules %+v, want %+v", r.OutsideModules, want)
	}
}
