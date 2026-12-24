package change

import (
	"context"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// testdata/surface/apidiff.txt is what the oracle under
// calibration/oracles/lang-library/lp2-50f reads from apidiff for each case.
func TestClassifySurfaceChangeAgreesWithApidiff(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	raw, err := os.ReadFile("testdata/surface/apidiff.txt")
	if err != nil {
		t.Fatal(err)
	}
	verdicts := map[string]string{}
	for line := range strings.Lines(string(raw)) {
		name, verdict, _ := strings.Cut(strings.TrimSpace(line), " ")
		verdicts[name] = verdict
	}
	for name, want := range map[string]string{
		"removed-func":        "major",
		"moved-file":          "none",
		"added-func":          "minor",
		"retyped":             "unknown exported-declaration-changed",
		"interface-method":    "unknown exported-declaration-changed",
		"struct-field":        "unknown exported-declaration-changed",
		"referenced-const":    "unknown referenced-declaration-changed",
		"iota-shift":          "unknown exported-declaration-changed",
		"promoted-removed":    "unknown exported-member-removed",
		"embed-shadowed":      "unknown embedded-type",
		"added-method":        "minor",
		"constrained-removed": "unknown build-constrained",
		"constrained-twice":   "minor",
		"import-retargeted":   "unknown exported-declaration-changed",
		"command":             "out-of-scope command",
		"dependency-type":     "unknown dependency-changed",
		"dependency-chain":    "unknown dependency-changed",
		"dependency-other":    "minor",
		"dependency-var":      "unknown dependency-changed",
		"renamed-import":      "unknown import-unresolved",
	} {
		t.Run(name, func(t *testing.T) {
			root := "testdata/surface/" + name
			oldTree, newTree := os.DirFS(root+"/old"), os.DirFS(root+"/new")
			in := view.ReviewInput{Delta: view.DeltaResult{Complete: true}}
			for _, tree := range []fs.FS{oldTree, newTree} {
				err := fs.WalkDir(tree, ".", func(n string, d fs.DirEntry, err error) error {
					if err == nil && strings.HasSuffix(n, ".go") {
						in.Files = append(in.Files, view.ReviewFile{Path: n})
					}
					return err
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			got := ReadSurface(context.Background(), reader, oldTree, newTree, in)
			// A case with a dependency changes that package too.
			got = slices.DeleteFunc(got, func(c SurfaceChange) bool { return c.Path != "." })
			if len(got) != 1 {
				t.Fatalf("packages: %+v", got)
			}
			if s := strings.Join(slices.Concat([]string{got[0].Answer}, got[0].Reasons), " "); s != want {
				t.Fatalf("got %q, want %q: %+v", s, want, got[0])
			}
			switch verdict := verdicts[name]; {
			case got[0].Answer == SurfaceMajor && verdict != "incompatible",
				got[0].Answer == SurfaceMinor && verdict == "incompatible":
				t.Fatalf("%s where apidiff reads %s", got[0].Answer, verdict)
			}
		})
	}
}

func TestClassifySurfaceChangeResolvesTheNearestModule(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for name, mod := range map[string]string{"nested": "sub/go.mod", "none": ""} {
		t.Run(name, func(t *testing.T) {
			tree := func(dep, extra string) fstest.MapFS {
				out := fstest.MapFS{
					"sub/p.go":     {Data: []byte("package p\n\nimport \"example.com/m/dep\"\n\ntype A = dep.T\n" + extra)},
					"sub/dep/d.go": {Data: []byte("package dep\n\ntype T " + dep + "\n")},
				}
				if mod != "" {
					out[mod] = &fstest.MapFile{Data: []byte("module example.com/m\n")}
				}
				return out
			}
			in := view.ReviewInput{Delta: view.DeltaResult{Complete: true}, Files: []view.ReviewFile{{Path: "sub/p.go"}, {Path: "sub/dep/d.go"}}}
			got := ReadSurface(context.Background(), reader, tree("int", ""), tree("string", "\nfunc Added() {}\n"), in)
			i := slices.IndexFunc(got, func(c SurfaceChange) bool { return c.Path == "sub" })
			if i < 0 || got[i].Answer != SurfaceUnknown || !slices.Equal(got[i].Reasons, []string{surfaceDependencies}) {
				t.Fatalf("packages: %+v", got)
			}
		})
	}
}

// The fixture is inline because gofmt would add the newer constraint line.
func TestClassifySurfaceChangeReadsOldBuildLines(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	kept := &fstest.MapFile{Data: []byte("package p\n\nfunc Kept() {}\n")}
	for name, want := range map[string]string{"windows": SurfaceUnknown, "ignore": SurfaceNone} {
		t.Run(name, func(t *testing.T) {
			oldTree := fstest.MapFS{"p.go": kept, "w.go": {Data: []byte("// +build " + name + "\n\npackage p\n\nfunc Gone() {}\n")}}
			in := view.ReviewInput{Delta: view.DeltaResult{Complete: true}, Files: []view.ReviewFile{{Path: "w.go"}}}
			got := ReadSurface(context.Background(), reader, oldTree, fstest.MapFS{"p.go": kept}, in)
			if len(got) != 1 || got[0].Answer != want {
				t.Fatalf("packages: %+v", got)
			}
		})
	}
}

func TestClassifySurfaceChangeComparesTheProvidingModule(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for name, c := range map[string]struct{ used, other, want string }{
		"provider moved": {"v1.1.0", "v1.0.0", SurfaceUnknown},
		"other moved":    {"v1.0.0", "v1.1.0", SurfaceMinor},
	} {
		t.Run(name, func(t *testing.T) {
			tree := func(used, other, extra string) fstest.MapFS {
				return fstest.MapFS{
					"go.mod": {Data: []byte("module example.com/m\n\nrequire (\n\texample.com/dep " + used + "\n\texample.com/other " + other + " // indirect\n)\n")},
					"p.go":   {Data: []byte("package p\n\nimport \"example.com/dep\"\n\ntype T struct{ F dep.S }\n" + extra)},
				}
			}
			in := view.ReviewInput{Delta: view.DeltaResult{Complete: true}, Files: []view.ReviewFile{{Path: "p.go"}}}
			got := ReadSurface(context.Background(), reader, tree("v1.0.0", "v1.0.0", ""), tree(c.used, c.other, "\nfunc Added() {}\n"), in)
			if len(got) != 1 || got[0].Answer != c.want {
				t.Fatalf("packages: %+v", got)
			}
		})
	}
}
