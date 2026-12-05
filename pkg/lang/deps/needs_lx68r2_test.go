package deps_test

// LX-68 round 2 (issue 433, items 1 and 6): a nested module under a
// directory the view's walk skips (an underscore, a dot or testdata) is
// still a nested module, so neither an entry nor an import may read it as
// part of the main module; and the entries' own cases.

import (
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// nestedUnder is the directory under the provider that holds a nested
// module the view's walk skips.
var nestedUnder = []string{"lib/_gen", "lib/testdata/gen", "lib/.gen"}

// Item 1: an entry inside a nested module the walk skipped reads unproven
// with a U3 stopper naming the nested module, never pass.
func TestNeedsCheckEntryInSkippedNestedModule(t *testing.T) {
	for _, dir := range nestedUnder {
		t.Run(dir, func(t *testing.T) {
			root := needsTree(t, map[string]string{
				"go.mod":           "module example.com/m\n\ngo 1.24\n",
				dir + "/go.mod":    "module example.com/gen\n\ngo 1.24\n",
				dir + "/main.go":   "package main\n\nimport \"example.com/gen/sub\"\n\nfunc main() { sub.S() }\n",
				"cmd/app/main.go":  "package main\n\nfunc main() {}\n",
				"lib/a/a.go":       "package a\n",
				"lib/a/a_extra.md": "x\n",
			})
			declared := dir + "/go.mod\tmodule file\n" + "lib/a/a.go\tby hand\n" + "lib/a/a_extra.md\tby hand\n"
			got := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Entries: []string{dir}, Check: true, Declared: []byte(declared)})
			if got.Check.Verdict != deps.NeedsUnproven || got.Complete {
				t.Fatalf("verdict %q complete %v, want unproven; stoppers %+v outside %+v", got.Check.Verdict, got.Complete, got.Stoppers, got.OutsideModules)
			}
			if !slices.ContainsFunc(got.Stoppers, func(s deps.NeedsStopper) bool { return s.Cause == deps.NeedsU3Nested && s.Detail == dir }) {
				t.Errorf("no U3 stopper naming %s: %+v", dir, got.Stoppers)
			}
			for _, k := range got.Kept {
				if strings.HasPrefix(k.Path, dir+"/") {
					t.Errorf("%s kept from a nested module: %+v", k.Path, k)
				}
			}
			if len(got.OutsideModules) != 0 {
				t.Errorf("a module of the nested tree read as outside the tree: %+v", got.OutsideModules)
			}
		})
	}
}

// Item 6: an import that reaches into a nested module the walk skipped stops
// with U3, and none of its files is kept.
func TestNeedsImportIntoSkippedNestedModule(t *testing.T) {
	for _, dir := range nestedUnder {
		t.Run(dir, func(t *testing.T) {
			mod := "example.com/m/" + dir
			root := needsTree(t, map[string]string{
				"go.mod":          "module example.com/m\n\ngo 1.24\n",
				dir + "/go.mod":   "module " + mod + "\n\ngo 1.24\n",
				dir + "/x/x.go":   "package x\n\nfunc X() {}\n",
				"cmd/app/main.go": "package main\n\nimport \"" + mod + "/x\"\n\nfunc main() { x.X() }\n",
			})
			for _, opt := range []deps.NeedsOptions{{Provider: "lib"}, {Provider: "lib", Check: true}} {
				got := needsRun(t, root, opt)
				if got.Complete {
					t.Errorf("check %v: complete, want a U3 stopper; kept %+v", opt.Check, got.Kept)
				}
				if !slices.ContainsFunc(got.Stoppers, func(s deps.NeedsStopper) bool {
					return s.Cause == deps.NeedsU3Nested && s.Detail == dir && s.File == "cmd/app/main.go"
				}) {
					t.Errorf("check %v: no U3 stopper on the import naming %s: %+v", opt.Check, dir, got.Stoppers)
				}
				for _, k := range got.Kept {
					if strings.HasPrefix(k.Path, dir+"/") {
						t.Errorf("check %v: %s kept from a nested module", opt.Check, k.Path)
					}
				}
			}
		})
	}
}

// Item 1: an entry holding a native file puts the reading outside the
// complete set.
func TestNeedsCheckEntryWithNativeFile(t *testing.T) {
	root := checkTree(t)
	writeFile(t, root, "lib/tool/helper.c", "int h(void) { return 0; }\n")
	got := needsRun(t, root, checkOpt(checkDeclared, "lib/tool"))
	if got.Check.Verdict != deps.NeedsUnproven ||
		!slices.ContainsFunc(got.Stoppers, func(s deps.NeedsStopper) bool { return s.Cause == deps.NeedsOutsideCompleteSet }) {
		t.Errorf("verdict %q stoppers %+v, want unproven with an outside-complete-set stopper", got.Check.Verdict, got.Stoppers)
	}
}

// Item 1: two entries are both seeded, each with its own entry step.
func TestNeedsCheckTwoEntries(t *testing.T) {
	root := checkTree(t)
	writeFile(t, root, "lib/tool2/main.go", "package main\n\nimport \"example.com/needs/lib/b\"\n\nfunc main() { b.B() }\n")
	declared := strings.Replace(checkDeclared, "lib/b/b.go\tbuilt by hand\n", "", 1)
	got := needsRun(t, root, checkOpt(declared, "lib/tool2", "lib/tool"))
	if got.Check.Verdict != deps.NeedsPass {
		t.Fatalf("verdict %q, stoppers %+v check %+v", got.Check.Verdict, got.Stoppers, got.Check)
	}
	for _, e := range []string{"lib/tool", "lib/tool2"} {
		if !slices.ContainsFunc(got.Reaches, func(r deps.NeedsReach) bool { return r.Kind == deps.NeedsEntry && r.To == e }) {
			t.Errorf("no entry reach to %s", e)
		}
	}
	for _, k := range got.Kept {
		if k.Path == "lib/b/b.go" && (len(k.Chain) != 2 || k.Chain[0].Kind != deps.NeedsEntry || k.Chain[0].File != "lib/tool2") {
			t.Errorf("lib/b/b.go chain %+v, want the lib/tool2 entry then the import", k.Chain)
		}
	}
}

// Item 1: an entry an import also reaches is kept once, as a unit member.
func TestNeedsCheckEntryAlsoImported(t *testing.T) {
	root := checkTree(t)
	got := needsRun(t, root, checkOpt(checkDeclared, "lib/tool", "lib/a"))
	if got.Check.Verdict != deps.NeedsPass {
		t.Fatalf("verdict %q, stoppers %+v", got.Check.Verdict, got.Stoppers)
	}
	n := 0
	for _, k := range got.Kept {
		if k.Path == "lib/a/a.go" {
			n++
			if k.Reason != deps.NeedsUnit {
				t.Errorf("lib/a/a.go reason %q, want %q", k.Reason, deps.NeedsUnit)
			}
		}
	}
	if n != 1 {
		t.Errorf("lib/a/a.go kept %d times, want once", n)
	}
}
