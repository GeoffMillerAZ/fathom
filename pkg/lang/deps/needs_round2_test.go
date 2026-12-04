package deps_test

// LX-67 round 2: one test per defect the independent review of pull request
// 431 found, each written before its fix.

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func needsChain(r deps.NeedsReport, file string) []string {
	for _, k := range r.Kept {
		if k.Path != file {
			continue
		}
		var steps []string
		for _, s := range k.Chain {
			steps = append(steps, s.Kind+"@"+s.File)
		}
		return steps
	}
	return nil
}

func needsHasStop(r deps.NeedsReport, cause, file, detail string) bool {
	for _, s := range r.Stoppers {
		if s.Cause == cause && (file == "" || s.File == file) && (detail == "" || strings.Contains(s.Detail, detail)) {
			return true
		}
	}
	return false
}

func needsSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skip(err)
	}
}

// Item 1: with -consumer given, an in-module directory that is neither
// consumer nor provider is passed through: its admitted non-test Go files are
// followed, it is not kept, and it is listed.
func TestNeedsPassesThroughDirectoriesOutsideConsumerAndProvider(t *testing.T) {
	root := needsTree(t, map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.24\n",
		"cmd/app/main.go": "package main\n\nimport _ \"example.com/m/mid\"\n\nfunc main() {}\n",
		"mid/mid.go":      "package mid\n\nimport _ \"example.com/m/lib/a\"\n",
		"mid/mid_test.go": "package mid\n\nimport _ \"example.com/m/lib/t\"\n",
		"lib/a/a.go":      "package a\n",
		"lib/t/t.go":      "package t\n",
	})
	r := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
	if !needsRulesComplete(r) {
		t.Fatalf("stoppers %v", needsCauses(r))
	}
	if !slices.Equal(r.Needed, []string{"lib/a"}) {
		t.Fatalf("needed %v, want [lib/a]", r.Needed)
	}
	if !slices.Equal(r.PassedThrough, []string{"mid"}) {
		t.Errorf("passed through %v, want [mid]", r.PassedThrough)
	}
	if got, want := needsChain(r, "lib/a/a.go"), []string{"import@cmd/app/main.go", "import@mid/mid.go"}; !slices.Equal(got, want) {
		t.Errorf("chain %v, want %v", got, want)
	}
	if _, ok := needsKept(r)["mid/mid.go"]; ok {
		t.Error("kept a passed-through file")
	}
}

// Item 2: a widened unit that cannot be listed whole adds a widen-incomplete
// stopper naming the unit and the reason.
func TestNeedsWidenIncompleteIsStated(t *testing.T) {
	widen := deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}, OnUnknown: deps.NeedsWiden}
	t.Run("deadline", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		r, err := deps.Needs(ctx, os.DirFS("testdata/needs/fixture"), widen)
		if err != nil {
			t.Fatal(err)
		}
		if !needsHasStop(r, deps.NeedsWidenIncomplete, "lib", "deadline") {
			t.Errorf("stoppers %+v", r.Stoppers)
		}
	})
	t.Run("max_files", func(t *testing.T) {
		files := map[string]string{"go.mod": needsMod, "cmd/app/main.go": "package main\n\nfunc main() {}\n"}
		for _, n := range []string{"a", "b", "c", "d", "e"} {
			files["lib/p/"+n+".go"] = "package p\n"
		}
		opt := widen
		opt.MaxFiles = 3
		r := needsRun(t, needsTree(t, files), opt)
		if !needsHasStop(r, deps.NeedsWidenIncomplete, "lib", "max_files") {
			t.Errorf("listed %d without proof, stoppers %+v", len(r.KeptWithoutProof), r.Stoppers)
		}
	})
	t.Run("dot directory", func(t *testing.T) {
		r := needsRun(t, needsTree(t, map[string]string{
			"go.mod":            needsMod,
			"cmd/app/main.go":   "package main\n\nimport _ \"example.com/needs/lib/s\"\n\nfunc main() {}\n",
			"lib/s/s.go":        "package s\n\nimport _ \"embed\"\n\n//go:embed nothing/*\nvar data string\n",
			"lib/s/.data/x.txt": "x\n",
		}), widen)
		var paths []string
		for _, w := range r.KeptWithoutProof {
			paths = append(paths, w.Path)
		}
		if !slices.Contains(paths, "lib/s/.data/x.txt") {
			t.Errorf("kept without proof %v, want lib/s/.data/x.txt", paths)
		}
	})
	t.Run("symlink unit", func(t *testing.T) {
		root := needsTree(t, map[string]string{
			"go.mod":          needsMod,
			"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/s\"\n\nfunc main() {}\n",
			"lib/s/s.go":      "package s\n",
			"outside.go":      "package s\n",
		})
		needsSymlink(t, filepath.Join(root, "outside.go"), filepath.Join(root, "lib/s/link.go"))
		r := needsRun(t, root, widen)
		if !needsHasStop(r, deps.NeedsWidenIncomplete, "lib/s/link.go", "symlink") {
			t.Errorf("stoppers %+v", r.Stoppers)
		}
	})
}

// Item 3: a tool or linkname path outside the module path that a replace
// line points at a local path is a U2 stopper.
func TestNeedsToolAndLinknameThroughLocalReplace(t *testing.T) {
	root := needsTree(t, map[string]string{
		"go.mod":             "module example.com/m\n\ngo 1.24\n\ntool example.com/gen\n\nrequire example.com/gen v0.0.0\n\nreplace example.com/gen => ./lib/gen\n",
		"cmd/app/main.go":    "package main\n\nimport _ \"unsafe\"\n\n//go:linkname x example.com/gen/sub.X\nfunc x()\n\nfunc main() {}\n",
		"lib/gen/go.mod":     "module example.com/gen\n",
		"lib/gen/main.go":    "package main\n\nfunc main() {}\n",
		"lib/gen/sub/sub.go": "package sub\n\nfunc X() {}\n",
	})
	r := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
	if r.Complete || !needsHasStop(r, deps.NeedsU2Unresolved, "go.mod", "") || !needsHasStop(r, deps.NeedsU2Unresolved, "cmd/app/main.go", "") {
		t.Fatalf("complete %v stoppers %+v", r.Complete, r.Stoppers)
	}
}

// Item 4: a Stat error other than not-exist on an include target, its parent
// path, or a -I or -L directory is a U5 stopper.
func TestNeedsU5StatErrorIsAStopper(t *testing.T) {
	for _, tc := range []struct{ name, preamble string }{
		{"include through a symlinked directory", `#include "inc/a.h"`},
		{"missing include under a symlinked directory", `#include "inc/missing.h"`},
		{"-I to a symlinked directory", `#cgo CFLAGS: -Iinc`},
		{"-L to a symlinked directory", `#cgo LDFLAGS: -L inc`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := needsTree(t, map[string]string{
				"go.mod":          needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/cg\"\n\nfunc main() {}\n",
				"lib/cg/cg.go":    "package cg\n\n// " + tc.preamble + "\nimport \"C\"\n",
				"lib/inc/a.h":     "int a;\n",
			})
			needsSymlink(t, "../inc", filepath.Join(root, "lib/cg/inc"))
			r := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
			if r.Complete || !needsHasStop(r, deps.NeedsU5Native, "lib/cg/cg.go", "") {
				t.Fatalf("complete %v stoppers %+v", r.Complete, r.Stoppers)
			}
		})
	}
}

// Item 5: a Go file over the reader's byte bound is a reached limit (U7),
// named in limits.reached, not an unread file.
func TestNeedsFileOverTheByteBoundIsALimit(t *testing.T) {
	big := "package big\n\n// " + strings.Repeat("x", 3<<20) + "\n"
	r := needsRun(t, needsTree(t, map[string]string{
		"go.mod":          needsMod,
		"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/big\"\n\nfunc main() {}\n",
		"lib/big/big.go":  big,
	}), deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
	if r.Complete || !needsHasStop(r, deps.NeedsU7Limit, "lib/big/big.go", "max_file_bytes") {
		t.Fatalf("complete %v stoppers %+v", r.Complete, r.Stoppers)
	}
	if needsHasStop(r, deps.NeedsU6Unread, "lib/big/big.go", "") {
		t.Errorf("also U6: %+v", r.Stoppers)
	}
	if !slices.Contains(r.Limits.Reached, "max_file_bytes") {
		t.Errorf("limits %+v", r.Limits)
	}
}

// Item 6: correction (a) -- a linkname edge is the one way the B2 count of
// unexplained extras is nonzero. The fixture's lib/a/a.go, which every
// platform builds, reaches lib/e only through //go:linkname; with a truth
// that lacks lib/e the harness counts one unexplained extra.
func TestNeedsHarnessLinknameExtraIsUnexplained(t *testing.T) {
	r := needsRun(t, "testdata/needs/fixture", deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
	truth, built := map[string]bool{}, map[string]bool{"cmd/app/main.go": true}
	for _, n := range r.Needed {
		if n != "lib/e" {
			truth[n] = true
		}
	}
	for _, k := range r.Kept {
		if k.Label == deps.NeedsSelected {
			built[k.Path] = true
		}
	}
	reachedBy := ""
	for _, e := range r.Reaches {
		if e.To == "lib/e" {
			reachedBy += e.Kind + "@" + e.From + " "
		}
	}
	if reachedBy != "linkname@lib/a/a.go " {
		t.Fatalf("reaches into lib/e: %q", reachedBy)
	}
	_, unexplained := lx67ExplainExtras(r, truth, built, os.DirFS("testdata/needs/fixture"))
	if !slices.Equal(unexplained, []string{"lib/e"}) {
		t.Errorf("unexplained %v, want [lib/e]", unexplained)
	}
}

// Item 9: every kept compiled companion the reader's closed list names, and
// the native files of consumer package directories, are scanned for U5.
func TestNeedsU5ScansEveryCompanion(t *testing.T) {
	for _, tc := range []struct{ file, body string }{
		{"lib/a/x.cc", "#include \"../other/y.h\"\n"},
		{"lib/a/x.cpp", "#include \"../other/y.h\"\n"},
		{"lib/a/x.m", "#include \"../other/y.h\"\n"},
		{"lib/a/x.hpp", "#include \"../other/y.h\"\n"},
		{"cmd/app/z.c", "#include \"../../lib/other/y.h\"\n"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			r := needsRun(t, needsTree(t, map[string]string{
				"go.mod":          needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/a\"\n\nfunc main() {}\n",
				"lib/a/a.go":      "package a\n",
				"lib/other/y.h":   "int y;\n",
				tc.file:           tc.body,
			}), deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
			if r.Complete || !needsHasStop(r, deps.NeedsU5Native, tc.file, "") {
				t.Fatalf("complete %v stoppers %+v", r.Complete, r.Stoppers)
			}
		})
	}
}

// Item 10: a file with no package clause that is not followed raises no U1;
// one that is followed still does.
func TestNeedsU1OnlyForFollowedFiles(t *testing.T) {
	const ignored = "//go:build ignore\n\nthis is not go\n"
	r := needsRun(t, needsTree(t, map[string]string{
		"go.mod":          needsMod,
		"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/a\"\n\nfunc main() {}\n",
		"cmd/app/gen.go":  ignored,
		"lib/a/a.go":      "package a\n",
		"lib/a/gen.go":    ignored,
	}), deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
	if !needsRulesComplete(r) {
		t.Fatalf("stoppers %+v", r.Stoppers)
	}
	if got := needsKept(r)["lib/a/gen.go"]; got != deps.NeedsUnit+"/"+deps.NeedsNoBuildSelects {
		t.Errorf("lib/a/gen.go kept as %q", got)
	}
	followed := needsRun(t, needsTree(t, map[string]string{
		"go.mod":          needsMod,
		"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/a\"\n\nfunc main() {}\n",
		"cmd/app/bad.go":  "this is not go\n",
		"lib/a/a.go":      "package a\n",
		"lib/a/bad.go":    "this is not go\n",
	}), deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
	if !needsHasStop(followed, deps.NeedsU1Parse, "cmd/app/bad.go", "") || !needsHasStop(followed, deps.NeedsU1Parse, "lib/a/bad.go", "") {
		t.Errorf("followed: stoppers %+v", followed.Stoppers)
	}
}
