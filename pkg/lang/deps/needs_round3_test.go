package deps_test

// LX-67 round 3: one test per defect the third independent review of pull
// request 431 found, each written before its fix, and the closed list of
// outcomes every reach target ends in (item 7).

import (
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func needsNotComplete(t *testing.T, r deps.NeedsReport, cause string) {
	t.Helper()
	if r.Complete {
		t.Fatalf("reads complete (needed %v, listed %v), want a %s stopper", r.Needed, r.UnresolvedListed, cause)
	}
	if !needsHasStop(r, cause, "", "") {
		t.Fatalf("stoppers %v, want %s", needsCauses(r), cause)
	}
}

// A local replacement under the main module path can own a tool or package.
func TestNeedsLocalReplaceUnderTheModulePath(t *testing.T) {
	t.Run("tool", func(t *testing.T) {
		root := needsTree(t, map[string]string{
			"go.mod": "module example.com/m\n\ngo 1.24\n\ntool example.com/m/gen\n\nrequire example.com/m/gen v0.0.0\n\n" +
				"replace example.com/m/gen => ./lib/gen\n",
			"lib/gen/go.mod":  "module example.com/m/gen\n\ngo 1.24\n",
			"lib/gen/main.go": "package main\n\nfunc main() {}\n",
			"cmd/app/main.go": "package main\n\nfunc main() {}\n",
		})
		r := needsRun(t, root, deps.NeedsOptions{Provider: "lib/gen"})
		if !r.Complete || !slices.Equal(r.Needed, []string{"lib/gen"}) {
			t.Errorf("needed %v, stoppers %v", r.Needed, r.Stoppers)
		}
	})
	t.Run("nested module import", func(t *testing.T) {
		root := needsTree(t, map[string]string{
			"go.mod": "module example.com/m\n\ngo 1.24\n\nrequire example.com/m/sub v0.0.0\n\n" +
				"replace example.com/m/sub => ./sub\n",
			"sub/go.mod":      "module example.com/m/sub\n\ngo 1.24\n",
			"sub/x/x.go":      "package x\n\nimport _ \"example.com/m/lib/a\"\n",
			"cmd/app/main.go": "package main\n\nimport _ \"example.com/m/sub/x\"\n\nfunc main() {}\n",
			"lib/a/a.go":      "package a\n",
		})
		r := needsRun(t, root, deps.NeedsOptions{Provider: "lib"})
		if !r.Complete || !slices.Equal(r.Needed, []string{"lib/a"}) || !slices.Equal(r.PassedThrough, []string{"sub/x"}) {
			t.Errorf("needed %v, passed %v, stoppers %v", r.Needed, r.PassedThrough, r.Stoppers)
		}
	})
	t.Run("a replace of the main module path is excepted", func(t *testing.T) {
		root := needsTree(t, map[string]string{
			"go.mod":          "module example.com/m\n\ngo 1.24\n\nreplace example.com/m => ./\n",
			"cmd/app/main.go": "package main\n\nimport _ \"example.com/m/lib/a\"\n\nfunc main() {}\n",
			"lib/a/a.go":      "package a\n",
		})
		r := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}})
		if needsHasStop(r, deps.NeedsU2Unresolved, "", "replace with a local path") {
			t.Errorf("a replace of the main module path stopped the reading: %v", r.Stoppers)
		}
	})
}

// Item 2: a reached in-module directory the walk skipped (testdata, or a
// name starting with "_") is passed through even where the consumer pattern
// covers it.
func TestNeedsPassesThroughSkippedConsumerDirectories(t *testing.T) {
	for _, consumer := range [][]string{nil, {"cmd/..."}} {
		for _, dir := range []string{"testdata/fake", "_hidden/fake"} {
			t.Run(strings.Join(consumer, ",")+" "+dir, func(t *testing.T) {
				root := needsTree(t, map[string]string{
					"go.mod":               "module example.com/m\n\ngo 1.24\n",
					"cmd/app/main.go":      "package main\n\nfunc main() {}\n",
					"cmd/app/main_test.go": "package main\n\nimport _ \"example.com/m/" + dir + "\"\n",
					dir + "/fake.go":       "package fake\n\nimport _ \"example.com/m/lib/a\"\n",
					"lib/a/a.go":           "package a\n",
				})
				r := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Consumer: consumer})
				if !needsRulesComplete(r) {
					t.Fatalf("stoppers %v", needsCauses(r))
				}
				if !slices.Equal(r.Needed, []string{"lib/a"}) {
					t.Fatalf("needed %v, want [lib/a]", r.Needed)
				}
				if got, want := needsChain(r, "lib/a/a.go"), []string{"import@cmd/app/main_test.go", "import@" + dir + "/fake.go"}; !slices.Equal(got, want) {
					t.Errorf("chain %v, want %v", got, want)
				}
				if !slices.Contains(r.PassedThrough, dir) {
					t.Errorf("passed through %v, want %s", r.PassedThrough, dir)
				}
			})
		}
	}
}

// Item 3: a root module file that cannot be read is a stopper: U7 with
// max_file_bytes past the byte bound, U6 otherwise.
func TestNeedsUnreadableModuleFile(t *testing.T) {
	app := "package main\n\nimport _ \"example.com/m/lib/a\"\n\nfunc main() {}\n"
	t.Run("over the byte bound", func(t *testing.T) {
		root := needsTree(t, map[string]string{
			"go.mod":          "module example.com/m\n\ngo 1.24\n\n// " + strings.Repeat("x", 2<<20) + "\n",
			"cmd/app/main.go": app,
			"lib/a/a.go":      "package a\n",
		})
		r := needsRun(t, root, deps.NeedsOptions{Provider: "lib"})
		needsNotComplete(t, r, deps.NeedsU7Limit)
		if !slices.Contains(r.Limits.Reached, "max_file_bytes") {
			t.Errorf("limits reached %v, want max_file_bytes", r.Limits.Reached)
		}
	})
	t.Run("does not parse", func(t *testing.T) {
		root := needsTree(t, map[string]string{
			"go.mod":          "module example.com/m\n\ngo 1.24\n\nrequire (\n",
			"cmd/app/main.go": app,
			"lib/a/a.go":      "package a\n",
		})
		r := needsRun(t, root, deps.NeedsOptions{Provider: "lib"})
		needsNotComplete(t, r, deps.NeedsU6Unread)
	})
}

// Item 4: a quoted #import is read exactly as a quoted #include, in native
// files and in cgo preambles.
func TestNeedsQuotedImportIsAnInclude(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"native": {
			"lib/a/a.go": "package a\n\nimport \"C\"\n",
			"lib/a/x.m":  "#import \"../other/y.h\"\n",
		},
		"preamble": {
			"lib/a/a.go": "package a\n\n// #import \"../other/y.h\"\nimport \"C\"\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			files["go.mod"] = "module example.com/m\n\ngo 1.24\n"
			files["cmd/app/main.go"] = "package main\n\nimport _ \"example.com/m/lib/a\"\n\nfunc main() {}\n"
			files["lib/other/y.h"] = "int y;\n"
			r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib"})
			needsNotComplete(t, r, deps.NeedsU5Native)
		})
	}
}

// Item 5: a U6, or a U7 max_file_bytes, on a consumer or passed-through file
// widens to the provider; only a provider file is its own unit.
func TestNeedsWidenUnitOfAnUnreadFileOutsideTheProvider(t *testing.T) {
	root := needsTree(t, map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.24\n",
		"cmd/app/main.go": "package main\n\nimport _ \"example.com/m/mid\"\n\nfunc main() {}\n",
		"mid/mid.go":      "package mid\n\nimport _ \"example.com/m/lib/a\"\n\n// " + strings.Repeat("x", 3<<20) + "\n",
		"lib/a/a.go":      "package a\n",
		"lib/b/b.go":      "package b\n",
	})
	r := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Consumer: []string{"cmd/app"}, OnUnknown: deps.NeedsWiden})
	needsNotComplete(t, r, deps.NeedsU7Limit)
	var got []string
	for _, w := range r.KeptWithoutProof {
		got = append(got, w.Path+"@"+w.Unit)
	}
	if want := []string{"lib/a/a.go@lib", "lib/b/b.go@lib"}; !slices.Equal(got, want) {
		t.Errorf("kept without proof %v, want %v", got, want)
	}
}

// Item 7: a directive or flag form outside the list the view checks is a
// stopper, never ignored.
func TestNeedsUncheckedNativeFormsAreStoppers(t *testing.T) {
	cases := map[string]map[string]string{
		"isystem": {"lib/a/a.go": "package a\n\n// #cgo CFLAGS: -isystem ${SRCDIR}/inc\nimport \"C\"\n"},
		"iquote":  {"lib/a/a.go": "package a\n\n// #cgo CFLAGS: -iquote inc\nimport \"C\"\n"},
		"include": {"lib/a/a.go": "package a\n\n// #cgo CFLAGS: -include inc/x.h\nimport \"C\"\n"},
		"F":       {"lib/a/a.go": "package a\n\n// #cgo LDFLAGS: -F${SRCDIR}/fw\nimport \"C\"\n"},
		"linker path": {
			"lib/a/a.go": "package a\n\n// #cgo LDFLAGS: -Wl,-rpath,${SRCDIR}/lib\nimport \"C\"\n",
		},
		"archive": {"lib/a/a.go": "package a\n\n// #cgo LDFLAGS: ${SRCDIR}/libx.a\nimport \"C\"\n", "lib/a/libx.a": "!<arch>\n"},
		"computed include": {
			"lib/a/a.go": "package a\n\nimport \"C\"\n",
			"lib/a/x.c":  "#include HEADER\n",
		},
		"same directory file not kept": {
			"lib/a/a.go":       "package a\n\nimport \"C\"\n",
			"lib/a/x.c":        "#include \"tables.inc\"\n",
			"lib/a/tables.inc": "1,\n",
		},
		"swig": {
			"lib/a/a.go":   "package a\n",
			"lib/a/a.swig": "%module a\n%include \"../other/y.i\"\n",
		},
		"fortran": {
			"lib/a/a.go":  "package a\n\nimport \"C\"\n",
			"lib/a/a.f90": "      include '../other/y.inc'\n",
		},
		"assembly": {
			"lib/a/a.go": "package a\n",
			"lib/a/a.s":  ".incbin \"../other/blob\"\n",
		},
	}
	for name, files := range cases {
		t.Run(name, func(t *testing.T) {
			files["go.mod"] = "module example.com/m\n\ngo 1.24\n"
			files["cmd/app/main.go"] = "package main\n\nimport _ \"example.com/m/lib/a\"\n\nfunc main() {}\n"
			files["lib/a/inc/x.h"] = "int x;\n"
			files["lib/a/fw/x"] = "x\n"
			files["lib/other/y.i"] = "int y;\n"
			files["lib/other/y.inc"] = "1\n"
			files["lib/other/blob"] = "1\n"
			r := needsRun(t, needsTree(t, files), deps.NeedsOptions{Provider: "lib"})
			needsNotComplete(t, r, deps.NeedsU5Native)
		})
	}
	// The forms the view proves inert or outside the tree stay quiet.
	root := needsTree(t, map[string]string{
		"go.mod":          "module example.com/m\n\ngo 1.24\n",
		"cmd/app/main.go": "package main\n\nimport _ \"example.com/m/lib/a\"\n\nfunc main() {}\n",
		"lib/a/a.go": "package a\n\n// #cgo linux CFLAGS: -O2 -g -Wall -DX=1 -std=c11 -fPIC -I${SRCDIR}\n" +
			"// #cgo LDFLAGS: -lm -pthread -framework CoreFoundation\n// #cgo pkg-config: libfoo\n" +
			"// #include <stdio.h>\n// #include \"a.h\"\n// #include \"_cgo_export.h\"\nimport \"C\"\n",
		"lib/a/a.h": "int a;\n",
		"lib/a/x.c": "#include <stdlib.h>\n#include \"a.h\"\n#define X 1\n#if X\n#endif\n",
		"lib/a/x.s": "#include \"textflag.h\"\n",
	})
	r := needsRun(t, root, deps.NeedsOptions{Provider: "lib"})
	if !needsRulesComplete(r) {
		t.Fatalf("inert forms stopped the reading: %v", r.Stoppers)
	}
}
