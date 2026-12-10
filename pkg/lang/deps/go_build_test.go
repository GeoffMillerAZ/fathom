package deps

import (
	"context"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

type goBuildControl struct {
	caseName, file, source  string
	linux, windows, linuxOn goBuildSelection
}

// Each case lists the verdict for Linux amd64 with cgo off, Windows amd64
// with cgo off, and Linux amd64 with cgo on. Native listings for these fixtures
// are graded separately under the pinned toolchain.
var goBuildControls = []goBuildControl{
	{"linux name", "x_linux.go", "package p\n", goBuildIn, goBuildOut, goBuildIn},
	{"windows name", "x_windows.go", "package p\n", goBuildOut, goBuildIn, goBuildOut},
	{"no prefix before os", "linux_amd64.go", "package p\n", goBuildIn, goBuildIn, goBuildIn},
	{"last suffix", "x_windows_linux.go", "package p\n", goBuildIn, goBuildOut, goBuildIn},
	{"stem before dot", "x_linux_test.pb.go", "package p\n", goBuildIn, goBuildOut, goBuildIn},
	{"ios", "x_ios.go", "package p\n", goBuildOut, goBuildOut, goBuildOut},
	{"android", "x_android.go", "package p\n", goBuildOut, goBuildOut, goBuildOut},
	{"modern and not cgo", "x.go", "//go:build linux && !cgo\n\npackage p\n", goBuildIn, goBuildOut, goBuildOut},
	{"legacy", "x.go", "// +build linux\n\npackage p\n", goBuildIn, goBuildOut, goBuildIn},
	{"two legacy lines", "x.go", "// +build linux windows\n// +build amd64,!cgo\n\npackage p\n", goBuildIn, goBuildIn, goBuildOut},
	{"byte order mark", "x.go", "\xef\xbb\xbf//go:build linux\n\npackage p\n", goBuildIn, goBuildOut, goBuildIn},
	{"two modern lines", "x.go", "//go:build linux\n//go:build amd64\n\npackage p\n", goBuildUndecided, goBuildUndecided, goBuildUndecided},
	{"modern after package", "x.go", "package p\n//go:build linux\n", goBuildIn, goBuildIn, goBuildIn},
	{"legacy after a block", "x.go", "/* c */\n\n// +build linux\n\npackage p\n", goBuildIn, goBuildIn, goBuildIn},
	{"legacy without a block", "x.go", "\n// +build linux\n\npackage p\n", goBuildIn, goBuildOut, goBuildIn},
	{"modern with legacy", "x.go", "//go:build linux\n// +build linux\n\npackage p\n", goBuildIn, goBuildOut, goBuildIn},
	{"binary only", "x.go", "//go:binary-only-package\n\npackage p\n", goBuildUndecided, goBuildUndecided, goBuildUndecided},
	{"release tag", "x.go", "//go:build go1.21\n\npackage p\n", goBuildUndecided, goBuildUndecided, goBuildUndecided},
	{"experiment tag", "x.go", "//go:build goexperiment.rangefunc\n\npackage p\n", goBuildUndecided, goBuildUndecided, goBuildUndecided},
	{"dotted tag tautology", "x.go", "//go:build go1.21 || !go1.21\n\npackage p\n", goBuildIn, goBuildIn, goBuildIn},
	{"dotted tag masked by os", "x.go", "//go:build linux || go1.21\n\npackage p\n", goBuildIn, goBuildUndecided, goBuildIn},
	{"unix", "x.go", "//go:build unix\n\npackage p\n", goBuildIn, goBuildOut, goBuildIn},
	{"not gc", "x.go", "//go:build !gc\n\npackage p\n", goBuildOut, goBuildOut, goBuildOut},
	{"gccgo", "x.go", "//go:build gccgo\n\npackage p\n", goBuildOut, goBuildOut, goBuildOut},
	{"boringcrypto", "x.go", "//go:build boringcrypto\n\npackage p\n", goBuildOut, goBuildOut, goBuildOut},
	{"not ignore", "x.go", "//go:build !ignore\n\npackage p\n", goBuildIn, goBuildIn, goBuildIn},
	{"invalid expression", "x.go", "//go:build linux &&\n\npackage p\n", goBuildUndecided, goBuildUndecided, goBuildUndecided},
	{"cgo", "x.go", "package p\nimport \"C\"\n", goBuildCgoOnlyOut, goBuildCgoOnlyOut, goBuildIn},
	{"cgo invalid imports", "x.go", "package p\nimport (\"C\"\n", goBuildUndecided, goBuildUndecided, goBuildUndecided},
	{"cgo different clause", "x.go", "package q\nimport \"C\"\n", goBuildCgoOnlyOut, goBuildCgoOnlyOut, goBuildIn},
	{"cgo directive", "x.go", "package p\n/*\n#cgo CFLAGS: -O2\n*/\nimport \"C\"\n", goBuildCgoOnlyOut, goBuildCgoOnlyOut, goBuildIn},
}

func TestConfiguredGoFileSelection(t *testing.T) {
	for _, example := range goBuildControls {
		t.Run(example.caseName, func(t *testing.T) {
			for _, arm := range []struct {
				config GoBuildConfig
				want   goBuildSelection
			}{
				{"linux/amd64/cgo0", example.linux},
				{"windows/amd64/cgo0", example.windows},
				{"linux/amd64/cgo1", example.linuxOn},
			} {
				tree := fstest.MapFS{example.file: {Data: []byte(example.source)}}
				view, err := WithGoBuildConfig(tree, arm.config)
				if err != nil {
					t.Fatal(err)
				}
				if got := view.(*goBuildView).file(t.Context(), example.file).selection; got != arm.want {
					t.Errorf("%s: verdict %v, want %v", arm.config, got, arm.want)
				}
			}
		})
	}
}

func TestConfiguredGoBuildHeaderSites(t *testing.T) {
	for _, example := range []struct {
		source string
		want   []int
	}{
		{"\xef\xbb\xbf//go:build linux\n// +build windows\n\npackage p\n", []int{1, 2}},
		{"/*\n//go:build windows\n*/\n//go:build linux\n\npackage p\n", []int{4}},
		{"/* c */\n\n// +build linux\n\npackage p\n", nil},
		{"// +build windows\npackage p\n", nil},
		{"package p\n//go:build windows\n", nil},
	} {
		got := configuredGoHeader([]byte(example.source)).lines
		if !slices.Equal(got, example.want) {
			t.Errorf("header %q: got %v, want %v", example.source, got, example.want)
		}
	}
}

// Constraint syntax may be parsed with go/build/constraint. Product code
// must never use the build context, whose tag defaults come from the host.
func TestConfiguredGoHasNoBuildContext(t *testing.T) {
	for _, dir := range []string{".", "../../../cmd/fathom-lang"} {
		sources, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(sources) == 0 {
			t.Fatalf("find Go sources in %s: %v", dir, err)
		}
		for _, path := range sources {
			name := filepath.Base(path)
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, data, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range file.Imports {
				if name, _ := strconv.Unquote(item.Path.Value); name == "go/build" {
					t.Errorf("%s imports go/build", path)
				}
			}
		}
	}
}

func TestConfiguredGoHeaderCertificationUsesReadFileBytes(t *testing.T) {
	const path = "file.go"
	const stored = "//go:build linux\n\npackage p\n"
	tree := fstest.MapFS{
		path:     {Data: []byte(stored)},
		"go.mod": {Data: []byte("module example.com/p\n\ngo 1.27\n")},
	}
	view, err := WithGoBuildConfig(tree, "linux/amd64/cgo0")
	if err != nil {
		t.Fatal(err)
	}
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, example := range []struct {
		name, source string
		certified    bool
	}{
		{"matching bytes", stored, true},
		{"independent directive on the same line", "//go:linkname p external.p\n\npackage p\n", false},
		{"independent header excludes the file", "//go:build windows\n\npackage p\n", false},
	} {
		t.Run(example.name, func(t *testing.T) {
			dep, err := reader.ReadFile(t.Context(), view, Input{Path: path}, []byte(example.source))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.ContainsFunc(dep.Unknowns, func(u Unknown) bool {
				return u.Code == UnknownUnsupportedConstruct && u.Line == 1
			}) {
				t.Fatalf("missing directive unknown: %+v", dep)
			}
			want := []Kind(nil)
			if example.certified {
				want = []Kind{KindEmbed, KindImport}
			}
			if !slices.Equal(dep.CompleteKinds, want) {
				t.Fatalf("complete_kinds %v, want %v", dep.CompleteKinds, want)
			}
		})
	}
}

// A deterministic context budget exposes unnecessary assignment branches
// without depending on the machine's speed or a real timer.
type goBuildWorkBudget struct {
	context.Context
	checks int
}

func (b *goBuildWorkBudget) Err() error {
	b.checks++
	if b.checks > 16 {
		return context.Canceled
	}
	return nil
}

func TestConfiguredGoHeaderSelectionWorkBound(t *testing.T) {
	var tags []string
	for i := range 20 {
		tags = append(tags, fmt.Sprintf("masked.tag%d", i))
	}
	masked := "(" + strings.Join(tags, " && ") + ")"
	target := goBuildTarget{os: "linux", arch: "amd64"}

	for _, example := range []struct {
		name, expression string
		want             goBuildSelection
	}{
		{"fixed and", masked + " && windows", goBuildOut},
		{"fixed or", masked + " || linux", goBuildIn},
		{"masked or inside undecided and", "(" + masked + " || linux) && z.required", goBuildUndecided},
		{"masked and inside undecided or", "(" + masked + " && windows) || z.required", goBuildUndecided},
		{"same dotted tag tautology", "z.required || !z.required", goBuildIn},
		{"same dotted tag contradiction", "z.required && !z.required", goBuildOut},
	} {
		t.Run(example.name, func(t *testing.T) {
			ctx := &goBuildWorkBudget{Context: context.Background()}
			header := configuredGoHeader([]byte("//go:build " + example.expression + "\n\npackage p\n"))
			got := header.selection(ctx, target)
			if got != example.want || ctx.checks > 16 {
				t.Fatalf("selection %v in %d checks, want %v within the branch budget", got, ctx.checks, example.want)
			}
		})
	}
}
