package deps

import (
	"go/build/constraint"
	"os"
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
