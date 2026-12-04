package deps

import (
	"fmt"
	"go/build/constraint"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The LX-67 reachability fixture: one module with a dotted module path on
// which the prototype reads complete before any subject is read.
func TestLX67NeedsFixtureReadsComplete(t *testing.T) {
	provider := func(dir string) bool { return dir == "lib" || strings.HasPrefix(dir, "lib/") }
	got := lx67Need(t.Context(), os.DirFS("testdata/lx67-needs"), lx67Options{
		Consumer: func(dir string) bool { return dir == "cmd/app" },
		Provider: provider,
	})
	if !got.Complete || len(got.Stoppers) != 0 {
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
	gotKept := map[string]string{}
	for _, k := range got.Kept {
		gotKept[k.Path] = k.Reason + "/" + k.Label
	}
	for p, w := range want {
		if gotKept[p] != w {
			t.Errorf("kept %s = %q, want %q", p, gotKept[p], w)
		}
	}
	for p := range gotKept {
		if _, ok := want[p]; !ok {
			t.Errorf("kept %s, not wanted", p)
		}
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
	noTests := lx67Need(t.Context(), os.DirFS("testdata/lx67-needs"), lx67Options{
		Consumer: func(dir string) bool { return dir == "cmd/app" }, Provider: provider, NoTests: true,
	})
	if slices.Contains(noTests.Needed, "lib/testonly") {
		t.Errorf("-no-tests still needs lib/testonly: %v", noTests.Needed)
	}
}

// The union rule is cmd/go's "any tag" evaluation: every tag but ignore is
// satisfied in either polarity, ignore never.
func TestLX67AnyTagRule(t *testing.T) {
	for expr, want := range map[string]bool{
		"//go:build linux":              true,
		"//go:build !linux":             true,
		"//go:build linux && !linux":    true,
		"//go:build ignore":             false,
		"//go:build !ignore":            true,
		"//go:build ignore || linux":    true,
		"//go:build ignore && linux":    false,
		"//go:build !(linux || ignore)": true,
		"//go:build !(ignore && linux)": true,
		"// +build ignore":              false,
		"// +build linux,!linux darwin": true,
		"//go:build go1.99 && !cgo":     true,
	} {
		x, err := constraint.Parse(expr)
		if err != nil {
			t.Fatalf("%s: %v", expr, err)
		}
		if got := lx67Eval(x, true); got != want {
			t.Errorf("%s = %v, want %v", expr, got, want)
		}
	}
}

// lx67Tree writes a fixture module into a temporary directory. The U1 cases
// hold Go files with syntax errors, which the repository's gofmt hooks would
// refuse as committed testdata, so they are written at test time.
func lx67Tree(t *testing.T, files map[string]string) fs.FS {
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
	return os.DirFS(root)
}

func lx67Causes(r *lx67Result) []string {
	var out []string
	for _, s := range r.Stoppers {
		out = append(out, s.Cause+" "+s.File)
	}
	return out
}

// U1 is decided by the header alone, as the toolchain reads imports, and
// only for a followed file, whichever call parsed the file first.
func TestLX67U1HeaderOnly(t *testing.T) {
	lib := func(dir string) bool { return strings.HasPrefix(dir, "lib/") }
	app := func(dir string) bool { return dir == "cmd/app" }
	t.Run("body error, header imports followed", func(t *testing.T) {
		// lib/x is first parsed by the union package check of the
		// consumer's import, then expanded: its header import of lib/y
		// must still be followed, and the body error is no stopper.
		r := lx67Need(t.Context(), lx67Tree(t, map[string]string{
			"go.mod":          "module example.com/needs\n\ngo 1.24\n",
			"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/x\"\n\nfunc main() {}\n",
			"lib/x/a.go":      "package x\n\nimport _ \"example.com/needs/lib/y\"\n\nfunc f( {}\n",
			"lib/y/y.go":      "package y\n",
		}), lx67Options{Consumer: app, Provider: lib})
		if !r.Complete || !slices.Equal(r.Needed, []string{"lib/x", "lib/y"}) {
			t.Fatalf("complete %v needed %v stoppers %v", r.Complete, r.Needed, lx67Causes(r))
		}
	})
	t.Run("ignore file with a body error is not followed", func(t *testing.T) {
		r := lx67Need(t.Context(), lx67Tree(t, map[string]string{
			"go.mod":          "module example.com/needs\n\ngo 1.24\n",
			"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/x\"\n\nfunc main() {}\n",
			"lib/x/x.go":      "package x\n",
			"lib/x/zz.go":     "//go:build ignore\n\npackage main\n\nfunc main( {}\n",
		}), lx67Options{Consumer: app, Provider: lib})
		if !r.Complete || !slices.Equal(r.Needed, []string{"lib/x"}) {
			t.Fatalf("complete %v needed %v stoppers %v", r.Complete, r.Needed, lx67Causes(r))
		}
		var label string
		for _, k := range r.Kept {
			if k.Path == "lib/x/zz.go" {
				label = k.Label
			}
		}
		if label != lx67LabelNone {
			t.Errorf("lib/x/zz.go label %q, want %q", label, lx67LabelNone)
		}
	})
	t.Run("followed file whose header does not parse", func(t *testing.T) {
		r := lx67Need(t.Context(), lx67Tree(t, map[string]string{
			"go.mod":          "module example.com/needs\n\ngo 1.24\n",
			"cmd/app/main.go": "package main\n\nimport _ \"example.com/needs/lib/h\"\n\nfunc main() {}\n",
			"lib/h/h.go":      "package h\n\nimport (\n\t_ \"example.com/needs/lib/y\n",
			"lib/y/y.go":      "package y\n",
		}), lx67Options{Consumer: app, Provider: lib})
		if r.Complete || !slices.Contains(lx67Causes(r), lx67U1Parse+" lib/h/h.go") {
			t.Fatalf("complete %v stoppers %v, want U1 on lib/h/h.go", r.Complete, lx67Causes(r))
		}
	})
}

// C3 as the note defines it: kept `selected` Go files against GoFiles,
// CgoFiles and the ignored Go files that do not name ignore, over the
// platforms; a file labelled `no build selects` is in no platform's GoFiles
// or CgoFiles.
func TestLX67CompareFiles(t *testing.T) {
	kept := []lx67Kept{
		{Path: "p/a.go", Reason: lx67KindUnit, Label: lx67LabelSel},
		{Path: "p/b.go", Reason: lx67KindUnit, Label: lx67LabelNone}, // built on one platform: a label violation
		{Path: "p/c.go", Reason: lx67KindUnit, Label: lx67LabelNone}, // names ignore
		{Path: "p/d.go", Reason: lx67KindUnit, Label: lx67LabelSel},  // selected, no platform builds it
		{Path: "p/x.c", Reason: lx67KindComp},
	}
	lines := []string{
		"linux/amd64\tB\tp/a.go", "linux/amd64\tI\tp/b.go", "linux/amd64\tI\tp/c.go", "linux/amd64\tI\tp/d.go", "linux/amd64\tC\tp/x.c",
		"windows/amd64\tB\tp/a.go", "windows/amd64\tB\tp/b.go", "windows/amd64\tI\tp/c.go", "windows/amd64\tI\tp/d.go",
		"windows/amd64\tB\tq/ignored-dir.go",
	}
	d := lx67CompareFiles(kept, map[string]bool{"p": true}, lines, func(f string) bool { return f == "p/c.go" })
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
func TestLX67ExplainExtras(t *testing.T) {
	fsys := os.DirFS("testdata/lx67-extra")
	r := lx67Need(t.Context(), fsys, lx67Options{
		Consumer: func(dir string) bool { return dir == "cmd/app" },
		Provider: func(dir string) bool { return strings.HasPrefix(dir, "lib/") },
	})
	if !r.Complete {
		t.Fatalf("stoppers %v", lx67Causes(r))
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
