package deps_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func needsRun(t *testing.T, root string, opt deps.NeedsOptions) deps.NeedsReport {
	t.Helper()
	fsys := os.DirFS(root)
	r, err := deps.Needs(t.Context(), fsys, opt)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// needsTree writes a module into a temporary directory. Files with syntax
// errors and the rule fixtures are written at test time: the repository's
// gofmt hooks refuse committed Go files that do not parse.
func needsTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// needsCauses lists the stoppers the rules raise; the narrowing stoppers
// of round 4 are tested on their own (needs_round4_test.go).
func needsCauses(r deps.NeedsReport) []string {
	var out []string
	for _, s := range r.Stoppers {
		if s.Cause == deps.NeedsOutsideCompleteSet {
			continue
		}
		out = append(out, s.Cause+" "+s.File)
	}
	return out
}

func needsKept(r deps.NeedsReport) map[string]string {
	out := map[string]string{}
	for _, k := range r.Kept {
		out[k.Path] = k.Reason + "/" + k.Label
	}
	return out
}

const needsMod = "module example.com/needs\n\ngo 1.24\n"

// The reachability fixture (LX-67 count, section 1) read by the product view.
func TestNeedsFixtureReadsComplete(t *testing.T) {
	opt := deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}}
	got := needsRun(t, "testdata/needs/fixture", opt)
	if !needsRulesComplete(got) {
		t.Fatalf("complete = %v, stoppers %+v", got.Complete, got.Stoppers)
	}
	if got.Module != "example.com/needs" {
		t.Fatalf("module = %q", got.Module)
	}
	wantDirs := []string{"lib/a", "lib/b", "lib/c", "lib/d", "lib/e", "lib/testonly"}
	if !slices.Equal(got.Needed, wantDirs) {
		t.Fatalf("needed = %v, want %v", got.Needed, wantDirs)
	}
	want := map[string]string{
		"lib/a/a.go":               "unit member/selected",
		"lib/a/a_linux.go":         "unit member/selected",
		"lib/a/a_never.go":         "unit member/no build selects",
		"lib/a/a.c":                "compiled companion/",
		"lib/a/static/x.txt":       "embed/",
		"lib/a/static/_hidden.txt": "embed/",
		"lib/b/b_other.go":         "unit member/selected",
		"lib/b/b_windows.go":       "unit member/selected",
		"lib/c/c.go":               "unit member/selected",
		"lib/d/d.go":               "unit member/selected",
		"lib/e/e.go":               "unit member/selected",
		"lib/testonly/testonly.go": "unit member/selected",
	}
	if k := needsKept(got); !mapsEqual(k, want) {
		t.Errorf("kept\n got %v\nwant %v", k, want)
	}
	for _, k := range got.Kept {
		if k.Path != "lib/d/d.go" {
			continue
		}
		var steps []string
		for _, s := range k.Chain {
			steps = append(steps, s.Kind+"@"+s.File)
		}
		if w := []string{"import@cmd/app/main.go", "import@lib/a/a.go", "import@lib/b/b_windows.go"}; !slices.Equal(steps, w) {
			t.Errorf("chain of lib/d/d.go = %v, want %v", steps, w)
		}
	}
	if got.ConsumerFiles != 2 || !slices.Equal(got.ConsumerDirs, []string{"cmd/app"}) {
		t.Errorf("consumer files %d dirs %v", got.ConsumerFiles, got.ConsumerDirs)
	}
	opt.NoTests = true
	if noTests := needsRun(t, "testdata/needs/fixture", opt); slices.Contains(noTests.Needed, "lib/testonly") {
		t.Errorf("-no-tests still needs lib/testonly: %v", noTests.Needed)
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// U1 is decided by the header alone, as the toolchain reads imports, and only
// for a followed file, whichever call parsed the file first.
func TestNeedsU1HeaderOnly(t *testing.T) {
	opt := deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}}
	t.Run("body error, header imports followed", func(t *testing.T) {
		r := needsRun(t, needsTree(t, map[string]string{
			"go.mod":          needsMod,
			"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/x\"\n\nfunc main() {}\n",
			"lib/x/a.go":      "package x\n\nimport _ \"example.com/needs/lib/y\"\n\nfunc f( {}\n",
			"lib/y/y.go":      "package y\n",
		}), opt)
		if !needsRulesComplete(r) || !slices.Equal(r.Needed, []string{"lib/x", "lib/y"}) {
			t.Fatalf("complete %v needed %v stoppers %v", r.Complete, r.Needed, needsCauses(r))
		}
	})
	t.Run("ignore file with a body error is not followed", func(t *testing.T) {
		r := needsRun(t, needsTree(t, map[string]string{
			"go.mod":          needsMod,
			"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/x\"\n\nfunc main() {}\n",
			"lib/x/x.go":      "package x\n",
			"lib/x/zz.go":     "//go:build ignore\n\npackage main\n\nfunc main( {}\n",
		}), opt)
		if !needsRulesComplete(r) || !slices.Equal(r.Needed, []string{"lib/x"}) {
			t.Fatalf("complete %v needed %v stoppers %v", r.Complete, r.Needed, needsCauses(r))
		}
		if got := needsKept(r)["lib/x/zz.go"]; got != "unit member/no build selects" {
			t.Errorf("lib/x/zz.go = %q", got)
		}
	})
	t.Run("followed file whose header does not parse", func(t *testing.T) {
		r := needsRun(t, needsTree(t, map[string]string{
			"go.mod":          needsMod,
			"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/h\"\n\nfunc main() {}\n",
			"lib/h/h.go":      "package h\n\nimport (\n\t_ \"example.com/needs/lib/y\n",
			"lib/y/y.go":      "package y\n",
		}), opt)
		if r.Complete || !slices.Contains(needsCauses(r), deps.NeedsU1Parse+" lib/h/h.go") {
			t.Fatalf("complete %v stoppers %v, want U1 on lib/h/h.go", r.Complete, needsCauses(r))
		}
	})
}

// The subjects of the count exercised no tool line, linkname line, compiled
// companion or cgo reach outside a directory, so each rule is proven here on
// fixtures written from scratch, at least three per rule.
func TestNeedsRuleFixtures(t *testing.T) {
	app := "package main\n\nfunc main() {}\n"
	opt := deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}}
	cases := []struct {
		name       string
		files      map[string]string
		needed     []string
		kept       map[string]string // path -> reason/label, only these are checked
		notKept    []string
		stoppers   []string
		chainKinds map[string]string // kept path -> first chain step kind
	}{
		// Tool lines (E1, E6).
		{name: "tool line reaches a provider command",
			files: map[string]string{"go.mod": needsMod + "\ntool example.com/needs/lib/gen\n", "cmd/app/main.go": app,
				"lib/gen/main.go": "package main\n\nimport _ \"example.com/needs/lib/util\"\n\nfunc main() {}\n", "lib/util/u.go": "package util\n"},
			needed: []string{"lib/gen", "lib/util"}, chainKinds: map[string]string{"lib/gen/main.go": deps.NeedsTool, "lib/util/u.go": deps.NeedsTool}},
		{name: "tool line keeps default.pgo of the provider main package",
			files: map[string]string{"go.mod": needsMod + "\ntool example.com/needs/lib/gen\n", "cmd/app/main.go": app,
				"lib/gen/main.go": "package main\n\nfunc main() {}\n", "lib/gen/default.pgo": "pgo\n"},
			needed: []string{"lib/gen"}, kept: map[string]string{"lib/gen/default.pgo": "default.pgo/"}},
		{name: "tool line outside the module adds nothing",
			files:  map[string]string{"go.mod": needsMod + "\ntool golang.org/x/tools/cmd/stringer\n", "cmd/app/main.go": app, "lib/gen/main.go": "package main\n\nfunc main() {}\n"},
			needed: []string{}},
		{name: "tool line to a missing provider package is a stopper",
			files:  map[string]string{"go.mod": needsMod + "\ntool example.com/needs/lib/missing\n", "cmd/app/main.go": app, "lib/k/k.go": "package k\n"},
			needed: []string{}, stoppers: []string{deps.NeedsU2Unresolved + " go.mod"}},
		// Linkname lines (E6).
		{name: "linkname from a root reaches a provider package",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"unsafe\"\n\n//go:linkname f example.com/needs/lib/l.F\nfunc f()\n\nfunc main() {}\n",
				"lib/l/l.go":      "package l\n\nfunc F() {}\n"},
			needed: []string{"lib/l"}, chainKinds: map[string]string{"lib/l/l.go": deps.NeedsLinkname}},
		{name: "linkname from a provider file reaches another provider package",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/a\"\n\nfunc main() {}\n",
				"lib/a/a.go":      "package a\n\nimport _ \"unsafe\"\n\n//go:linkname g example.com/needs/lib/l.G\nfunc g()\n",
				"lib/l/l.go":      "package l\n\nfunc G() {}\n"},
			needed: []string{"lib/a", "lib/l"}},
		{name: "linkname naming a package outside the module adds nothing",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"unsafe\"\n\n//go:linkname n runtime.nanotime\nfunc n() int64\n\nfunc main() {}\n",
				"lib/l/l.go":      "package l\n"},
			needed: []string{}},
		{name: "linkname naming a missing provider package is a stopper",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"unsafe\"\n\n//go:linkname f example.com/needs/lib/gone.F\nfunc f()\n\nfunc main() {}\n", "lib/k/k.go": "package k\n"},
			needed: []string{}, stoppers: []string{deps.NeedsU2Unresolved + " cmd/app/main.go"}},
		// Compiled companions (E3).
		{name: "companions of a needed directory are kept",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/n\"\n\nfunc main() {}\n",
				"lib/n/n.go":      "package n\n", "lib/n/n_amd64.s": "TEXT ·f(SB),0,$0\n", "lib/n/n.h": "int f(void);\n",
				"lib/n/n.c": "int f(void) { return 0; }\n", "lib/n/n.syso": "x", "lib/n/notes.txt": "x\n"},
			needed: []string{"lib/n"},
			kept: map[string]string{"lib/n/n_amd64.s": "compiled companion/", "lib/n/n.h": "compiled companion/",
				"lib/n/n.c": "compiled companion/", "lib/n/n.syso": "compiled companion/"},
			notKept: []string{"lib/n/notes.txt"}},
		{name: "a companion in a subdirectory is not a unit member",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/n\"\n\nfunc main() {}\n",
				"lib/n/n.go":      "package n\n", "lib/n/sub/x.c": "int x;\n"},
			needed: []string{"lib/n"}, notKept: []string{"lib/n/sub/x.c"}},
		{name: "companions of a directory nothing needs are not kept",
			files: map[string]string{"go.mod": needsMod, "cmd/app/main.go": app,
				"lib/n/n.go": "package n\n", "lib/n/n.c": "int x;\n"},
			needed: []string{}, notKept: []string{"lib/n/n.c"}},
		// cgo preambles and native files with relative includes (U5).
		{name: "preamble quoted include outside the directory",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/cg\"\n\nfunc main() {}\n",
				"lib/cg/cg.go":    "package cg\n\n// #include \"../inc/x.h\"\nimport \"C\"\n", "lib/inc/x.h": "int x;\n"},
			needed: []string{"lib/cg"}, stoppers: []string{deps.NeedsU5Native + " lib/cg/cg.go"}},
		{name: "preamble include path with SRCDIR and ..",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/cg\"\n\nfunc main() {}\n",
				"lib/cg/cg.go":    "package cg\n\n// #cgo CFLAGS: -I${SRCDIR}/../inc\n// #include <x.h>\nimport \"C\"\n", "lib/inc/x.h": "int x;\n"},
			needed: []string{"lib/cg"}, stoppers: []string{deps.NeedsU5Native + " lib/cg/cg.go"}},
		{name: "preamble include path written as two fields",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/cg\"\n\nfunc main() {}\n",
				"lib/cg/cg.go":    "package cg\n\n// #cgo CFLAGS: -I ../inc\nimport \"C\"\n", "lib/inc/x.h": "int x;\n"},
			needed: []string{"lib/cg"}, stoppers: []string{deps.NeedsU5Native + " lib/cg/cg.go"}},
		{name: "native file quoted include outside the directory",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/cg\"\n\nfunc main() {}\n",
				"lib/cg/cg.go":    "package cg\n", "lib/cg/cg.c": "#include \"../inc/x.h\"\n", "lib/inc/x.h": "int x;\n"},
			needed: []string{"lib/cg"}, stoppers: []string{deps.NeedsU5Native + " lib/cg/cg.c"}},
		{name: "system headers, plain library flags and same-directory includes are not stoppers",
			files: map[string]string{"go.mod": needsMod,
				"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/cg\"\n\nfunc main() {}\n",
				"lib/cg/cg.go":    "package cg\n\n// #cgo LDFLAGS: -lm\n// #cgo CFLAGS: -I${SRCDIR}\n// #include <stdio.h>\n// #include \"local.h\"\nimport \"C\"\n",
				"lib/cg/local.h":  "int y;\n"},
			needed: []string{"lib/cg"}, kept: map[string]string{"lib/cg/local.h": "compiled companion/"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := needsRun(t, needsTree(t, tc.files), opt)
			if !slices.Equal(r.Needed, tc.needed) {
				t.Errorf("needed %v, want %v", r.Needed, tc.needed)
			}
			if got := needsCauses(r); !slices.Equal(got, tc.stoppers) {
				t.Errorf("stoppers %v, want %v", got, tc.stoppers)
			}
			if needsRulesComplete(r) != (len(tc.stoppers) == 0) {
				t.Errorf("complete %v", r.Complete)
			}
			kept := needsKept(r)
			for p, want := range tc.kept {
				if kept[p] != want {
					t.Errorf("kept %s = %q, want %q", p, kept[p], want)
				}
			}
			for _, p := range tc.notKept {
				if _, ok := kept[p]; ok {
					t.Errorf("kept %s", p)
				}
			}
			for p, kind := range tc.chainKinds {
				for _, k := range r.Kept {
					if k.Path == p && (len(k.Chain) == 0 || k.Chain[0].Kind != kind) {
						t.Errorf("chain of %s = %+v, want first step %s", p, k.Chain, kind)
					}
				}
				if _, ok := kept[p]; !ok {
					t.Errorf("%s not kept", p)
				}
			}
		})
	}
}

// -on-unknown widen keeps the smallest stated unit that holds every possible
// target, without proof, and the reading stays not complete.
func TestNeedsWiden(t *testing.T) {
	files := map[string]string{
		"go.mod":           needsMod + "\nrequire example.com/other v1.0.0\n\nreplace example.com/other => ./lib/other\n",
		"cmd/app/main.go":  "package main\n\nimport _ \"example.com/other/x\"\n\nfunc main() {}\n",
		"lib/other/go.mod": "module example.com/other\n",
		"lib/other/x/x.go": "package x\n",
		"lib/plain/p.go":   "package plain\n",
	}
	root := needsTree(t, files)
	refuse := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
	if refuse.Complete || len(refuse.KeptWithoutProof) != 0 || !slices.Contains(needsCauses(refuse), deps.NeedsU2Unresolved+" cmd/app/main.go") {
		t.Fatalf("refuse: complete %v stoppers %v widened %v", refuse.Complete, needsCauses(refuse), refuse.KeptWithoutProof)
	}
	widen := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}, OnUnknown: deps.NeedsWiden})
	if widen.Complete {
		t.Fatal("widen reads complete")
	}
	var paths []string
	for _, w := range widen.KeptWithoutProof {
		paths = append(paths, w.Path)
		// The unit is the provider; its first cause is the -consumer flag
		// (round 4) or the U2 stopper.
		if (w.Cause != deps.NeedsU2Unresolved && w.Cause != deps.NeedsOutsideCompleteSet) || w.Unit != "lib" {
			t.Errorf("widened %+v", w)
		}
	}
	if want := []string{"lib/other/go.mod", "lib/other/x/x.go", "lib/plain/p.go"}; !slices.Equal(paths, want) {
		t.Errorf("widened %v, want %v", paths, want)
	}
}

// U7: a walk limit that is reached is a stopper and is stated.
func TestNeedsLimitIsAStopper(t *testing.T) {
	r := needsRun(t, "testdata/needs/fixture", deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}, MaxFiles: 3})
	if r.Complete || !slices.Equal(r.Limits.Reached, []string{"max_files"}) || r.Limits.MaxFiles != 3 {
		t.Fatalf("complete %v limits %+v stoppers %v", r.Complete, r.Limits, needsCauses(r))
	}
	if r.Limits.MaxFileBytes != 2<<20 || r.Limits.MaxDirectoryEntries != 4096 {
		t.Errorf("stated bounds %+v", r.Limits)
	}
}

// A symlink is never followed: a symlinked Go file under the provider is an
// unread file (U6), and a symlinked embed target is an embed unknown (U4).
func TestNeedsSymlinksAreNotFollowed(t *testing.T) {
	root := needsTree(t, map[string]string{
		"go.mod":          needsMod,
		"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/s\"\n\nfunc main() {}\n",
		"lib/s/s.go":      "package s\n\nimport _ \"embed\"\n\n//go:embed data.txt\nvar data string\n",
		"outside.txt":     "secret\n",
		"outside.go":      "package main\n",
	})
	if err := os.Symlink(filepath.Join(root, "outside.txt"), filepath.Join(root, "lib/s/data.txt")); err != nil {
		t.Skip(err)
	}
	if err := os.Symlink(filepath.Join(root, "outside.go"), filepath.Join(root, "lib/s/link.go")); err != nil {
		t.Skip(err)
	}
	r := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
	causes := needsCauses(r)
	if r.Complete || !slices.Contains(causes, deps.NeedsU4Embed+" lib/s/s.go") || !slices.Contains(causes, deps.NeedsU6Unread+" lib/s/link.go") {
		t.Fatalf("stoppers %v", causes)
	}
	if _, ok := needsKept(r)["lib/s/data.txt"]; ok {
		t.Error("kept a symlinked embed target")
	}
}

// B8: sorted, byte-identical on two runs and from a second checkout path.
func TestNeedsDeterministic(t *testing.T) {
	opt := deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}}
	encode := func(root string) []byte {
		r := needsRun(t, root, opt)
		b, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	first := encode("testdata/needs/fixture")
	if second := encode("testdata/needs/fixture"); !bytes.Equal(first, second) {
		t.Fatal("two runs differ")
	}
	copyRoot := t.TempDir()
	if err := os.CopyFS(copyRoot, os.DirFS("testdata/needs/fixture")); err != nil {
		t.Fatal(err)
	}
	if moved := encode(copyRoot); !bytes.Equal(first, moved) {
		t.Fatal("a second checkout path differs")
	}
	if strings.Contains(string(first), copyRoot) {
		t.Fatal("the report names a host path")
	}
}

func TestNeedsRefusesBadInput(t *testing.T) {
	for _, opt := range []deps.NeedsOptions{
		{Provider: ""},
		{Provider: "../x"},
		{Provider: "."},
		{Provider: "lib", Consumer: []string{"/abs"}},
		{Provider: "lib", OnUnknown: "guess"},
		{Provider: "nowhere"},
	} {
		fsys := os.DirFS("testdata/needs/fixture")
		if _, err := deps.Needs(t.Context(), fsys, opt); err == nil {
			t.Errorf("%+v: no error", opt)
		}
	}
}

// C3 as the note defines it: kept `selected` Go files against GoFiles,
// CgoFiles and the ignored Go files that do not name ignore, over the
// platforms; a file labelled `no build selects` is in no platform's GoFiles
// or CgoFiles.
func TestNeedsHarnessCompareFiles(t *testing.T) {
	kept := []deps.NeedsKept{
		{Path: "p/a.go", Reason: deps.NeedsUnit, Label: deps.NeedsSelected},
		{Path: "p/b.go", Reason: deps.NeedsUnit, Label: deps.NeedsNoBuildSelects}, // built on one platform: a label violation
		{Path: "p/c.go", Reason: deps.NeedsUnit, Label: deps.NeedsNoBuildSelects}, // names ignore
		{Path: "p/d.go", Reason: deps.NeedsUnit, Label: deps.NeedsSelected},       // selected, no platform builds it
		{Path: "p/x.c", Reason: deps.NeedsCompanion},
	}
	lines := []string{
		"linux/amd64\tB\tp/a.go", "linux/amd64\tI\tp/b.go", "linux/amd64\tI\tp/c.go", "linux/amd64\tI\tp/d.go", "linux/amd64\tC\tp/x.c",
		"windows/amd64\tB\tp/a.go", "windows/amd64\tB\tp/b.go", "windows/amd64\tI\tp/c.go", "windows/amd64\tI\tp/d.go",
		"windows/amd64\tB\tq/ignored-dir.go",
		// -tags ignore: only p/c.go moves, so only it names ignore.
		"linux/amd64\tb\tp/a.go", "linux/amd64\ti\tp/b.go", "linux/amd64\tb\tp/c.go", "linux/amd64\ti\tp/d.go",
		"windows/amd64\tb\tp/a.go", "windows/amd64\tb\tp/b.go", "windows/amd64\tb\tp/c.go", "windows/amd64\ti\tp/d.go",
	}
	d := lx67CompareFiles(kept, map[string]bool{"p": true}, lines)
	if !slices.Equal(d.LabelViolations, []string{"p/b.go"}) {
		t.Errorf("label violations %v, want [p/b.go]", d.LabelViolations)
	}
	if d.OnlyKept != 0 || d.OnlyTruth != 1 || d.DirsDiffer != 1 {
		t.Errorf("C3 only kept %d only in go list %d dirs differing %d, want 0 1 1", d.OnlyKept, d.OnlyTruth, d.DirsDiffer)
	}
	if d.SelectedNotBuilt != 1 || !slices.Equal(d.SelectedNotBuiltFiles, []string{"p/d.go"}) {
		t.Errorf("selected not built %d %v, want 1 [p/d.go]", d.SelectedNotBuilt, d.SelectedNotBuiltFiles)
	}
	if d.ListingOnlyKept != 0 || d.ListingOnlyGoList != 0 {
		t.Errorf("listing differences %d %d, want 0 0", d.ListingOnlyKept, d.ListingOnlyGoList)
	}
	if d.Dirs != 1 || d.CompKept != 1 || d.CompTruth != 1 || d.CompDiffers != 0 {
		t.Errorf("dirs %d companions %d/%d differ %d", d.Dirs, d.CompKept, d.CompTruth, d.CompDiffers)
	}
}

// C2: each extra is listed with every file and line that starts a reach into
// it and why no five-platform build with default tags selects that file.
func TestNeedsHarnessExplainExtras(t *testing.T) {
	fsys := os.DirFS("testdata/needs/extra")
	r := needsRun(t, "testdata/needs/extra", deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
	if !needsRulesComplete(r) {
		t.Fatalf("stoppers %v", needsCauses(r))
	}
	// What go list says over the five platforms: only lib/c is a dependency.
	truth := map[string]bool{"lib/c": true}
	built := map[string]bool{"cmd/app/main.go": true, "lib/c/c.go": true}
	got := map[string]string{}
	extras, unexplained := lx67ExplainExtras(r, truth, built, fsys)
	if len(unexplained) != 0 {
		t.Errorf("unexplained %v", unexplained)
	}
	for _, x := range extras {
		var parts []string
		for _, s := range x.Reaches {
			parts = append(parts, fmt.Sprintf("%s:%d %s", s.File, s.Line, s.Why))
		}
		got[x.Dir] = strings.Join(parts, "; ")
	}
	want := map[string]string{
		"lib/tagged": "cmd/app/tagged.go:5 custom tag fixture_tag",
		"lib/plan9":  "cmd/app/app_plan9.go:3 platform outside the five (file name suffix plan9)",
		"lib/deeper": "lib/tagged/tagged.go:3 reached only through listed extra lib/tagged",
	}
	if !maps.Equal(got, want) {
		t.Errorf("extras\n got %v\nwant %v", got, want)
	}
	// Origins: the reaches that start every chain into an extra, through
	// other extras.
	origins := map[string]string{}
	for _, x := range extras {
		var parts []string
		for _, s := range x.Origins {
			parts = append(parts, fmt.Sprintf("%s:%d %s", s.File, s.Line, s.Why))
		}
		origins[x.Dir] = strings.Join(parts, "; ")
	}
	if o := origins["lib/deeper"]; o != want["lib/tagged"] {
		t.Errorf("origins of lib/deeper = %q, want %q", o, want["lib/tagged"])
	}
}

func TestNeedsStandardPackagesAcrossPorts(t *testing.T) {
	for _, tc := range []struct {
		operand, source, tag string
		listed               bool
	}{
		{operand: "encoding/json/jsontext", source: "jsontext.go", listed: true},
		{operand: "encoding/json/v2", source: "jsonv2.go", listed: true},
		{operand: "runtime/cgo", source: "cgo.go", tag: "//go:build cgo\n\n", listed: true},
		{operand: "syscall/js", source: "web_js.go", listed: true},
		{operand: "internal/abi", source: "private.go"},
		{operand: "syscall/jss", source: "unknown.go"},
	} {
		t.Run(tc.operand, func(t *testing.T) {
			public := readGoDirective(t, goDirectiveModule, tc.operand, nil)
			assertGoDirectiveUnknown(t, public, deps.UnknownUnresolvedAlias, tc.operand)
			if slices.ContainsFunc(public.Edges, func(edge deps.Edge) bool {
				return edge.Kind == deps.KindImport && edge.Raw == tc.operand
			}) {
				t.Fatalf("public reader claimed an import: %+v", public.Edges)
			}
			wire, err := json.Marshal(public)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("public deps wire SHA-256 for %s: %x", tc.operand, sha256.Sum256(wire))

			source := "cmd/app/" + tc.source
			root := needsTree(t, map[string]string{
				"go.mod":          needsMod,
				"cmd/app/main.go": "package main\nimport _ \"example.com/needs/lib/a\"\nfunc main() {}\n",
				source:            tc.tag + "package main\nimport _ " + fmt.Sprintf("%q", tc.operand) + "\n",
				"lib/a/a.go":      "package a\n",
			})
			got := needsRun(t, root, deps.NeedsOptions{Provider: "lib"})
			if !slices.Equal(got.Needed, []string{"lib/a"}) || len(got.OutsideModules) != 0 {
				t.Fatalf("unexpected directory or module targets: %+v", got)
			}
			if tc.listed {
				if !got.Complete || len(got.Stoppers) != 0 {
					t.Fatalf("listed standard package stopped needs: %+v", got.Stoppers)
				}
			} else if got.Complete || !slices.Equal(needsCauses(got), []string{deps.NeedsU2Unresolved + " " + source}) {
				t.Fatalf("unadmitted package needs an unresolved-alias stopper: %+v", got.Stoppers)
			}
		})
	}
}

func TestNeedsPortStdlibKeepsContextStoppers(t *testing.T) {
	for _, tc := range []struct {
		name, config, body, detail string
	}{
		{name: "local namespace", config: "go.mod", body: "module syscall\n\ngo 1.24\n"},
		{name: "local replace", config: "go.mod", body: needsMod + "replace syscall/js => ./js\n", detail: "replace with a local path"},
		{name: "workspace", config: "go.work", body: "go 1.24\n\nuse .\n"},
		{name: "vendor", config: "vendor/modules.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{
				"go.mod":            needsMod,
				"cmd/app/web_js.go": "package main\nimport _ \"syscall/js\"\nfunc main() {}\n",
				"js/a.go":           "package js\n",
			}
			files[tc.config] = tc.body
			got := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "js"})
			const source = "cmd/app/web_js.go"
			if !needsHasStop(got, deps.NeedsU2Unresolved, source, tc.detail) ||
				got.Complete || len(got.OutsideModules) != 0 {
				t.Fatalf("expected syscall/js to stop needs: %+v", got)
			}
		})
	}
}
