package deps_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

var goAnySettings = []string{
	"linux/amd64/0", "linux/amd64/1", "linux/arm64/1", "darwin/arm64/0", "darwin/arm64/1",
	"darwin/amd64/1", "windows/amd64/0", "windows/amd64/1", "freebsd/amd64/0", "js/wasm/0",
}

type goListed struct {
	Dir, ImportPath                              string
	GoFiles, CgoFiles, TestGoFiles, XTestGoFiles []string
	CFiles, HFiles, SFiles                       []string
	Imports, TestImports, XTestImports           []string
	Error                                        *struct{ Err string }
}

type goSetting struct {
	files    map[string]bool
	packages map[string]bool // directories with a non-test package
	list     []goListed
}

func goAnyList(t *testing.T, root, setting string) goSetting {
	t.Helper()
	p := strings.Split(setting, "/")
	// -find suppresses all three import lists, even when requested in JSON.
	const fields = "Dir,ImportPath,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,CFiles,HFiles,SFiles,Imports,TestImports,XTestImports,Error"
	cmd := exec.CommandContext(t.Context(), "go", "list", "-e", "-json="+fields, "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS="+p[0], "GOARCH="+p[1], "CGO_ENABLED="+p[2],
		"GOWORK=off", "GOFLAGS=-mod=readonly", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list %s: %v", setting, err)
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	got := goSetting{files: map[string]bool{}, packages: map[string]bool{}}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	for {
		var pkg goListed
		if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
			return got
		} else if err != nil {
			t.Fatal(err)
		}
		dir, err := filepath.EvalSymlinks(pkg.Dir)
		if err != nil {
			t.Fatal(err)
		}
		if pkg.Dir, err = filepath.Rel(real, dir); err != nil {
			t.Fatal(err)
		}
		pkg.Dir = filepath.ToSlash(pkg.Dir)
		for _, names := range [][]string{pkg.GoFiles, pkg.CgoFiles, pkg.TestGoFiles, pkg.XTestGoFiles, pkg.CFiles, pkg.HFiles, pkg.SFiles} {
			for _, name := range names {
				got.files[path.Join(pkg.Dir, name)] = true
			}
		}
		if len(pkg.GoFiles)+len(pkg.CgoFiles) != 0 {
			got.packages[pkg.Dir] = true
		}
		got.list = append(got.list, pkg)
	}
}

func TestGoAnyBuildListsNativeImports(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":       "module example.org/m\ngo 1.26\n",
		"base.go":      "package m\nimport _ \"fmt\"\n",
		"base_test.go": "package m\nimport _ \"strings\"\n",
		"x_test.go":    "package m_test\nimport _ \"example.org/m\"\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list := goAnyList(t, root, "linux/amd64/0").list
	if len(list) != 1 {
		t.Fatalf("got %d packages, want one", len(list))
	}
	p := list[0]
	if !slices.Equal(p.Imports, []string{"fmt"}) || !slices.Equal(p.TestImports, []string{"strings"}) ||
		!slices.Equal(p.XTestImports, []string{"example.org/m"}) {
		t.Fatalf("go list lost native imports: build %q, internal test %q, external test %q", p.Imports, p.TestImports, p.XTestImports)
	}
}

// checkGoAnyBuild reads every Go file some setting lists under WithAnyGoBuild
// and compares the edges with go list. It returns the files read complete.
func checkGoAnyBuild(t *testing.T, label, root string, seeded bool) (complete map[string]bool) {
	t.Helper()
	var settings []goSetting
	all := map[string]bool{}
	for _, s := range goAnySettings {
		got := goAnyList(t, root, s)
		settings = append(settings, got)
		for name := range got.files {
			if strings.HasSuffix(name, ".go") {
				all[name] = true
			}
		}
	}
	var inputs []deps.Input
	for name := range all {
		inputs = append(inputs, deps.Input{Path: name, Dialect: "go"})
	}
	reader, err := deps.New(deps.WithAnyGoBuild(), deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	tree, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	files, err := reader.ReadFiles(t.Context(), tree.FS(), inputs)
	if err != nil {
		t.Fatal(err)
	}
	read := map[string]deps.FileDeps{}
	complete = map[string]bool{}
	for _, f := range files {
		read[f.Path] = f
		complete[f.Path] = f.Complete
	}
	mod, err := fs.ReadFile(tree.FS(), "go.mod")
	if err != nil {
		t.Fatal(err)
	}
	modulePath := strings.Fields(strings.SplitAfterN(string(mod), "module ", 2)[1])[0]

	var imports, disclosed, nativeErrors int
	for i, s := range settings {
		for _, pkg := range s.list {
			if pkg.Error != nil {
				// Some seeded layouts deliberately put n.c beside non-cgo sources.
				if !seeded || !strings.HasPrefix(pkg.Error.Err, "C source files not allowed when not using cgo or SWIG: n.c") {
					t.Errorf("%s %s: go list %s: %s", label, goAnySettings[i], pkg.ImportPath, pkg.Error.Err)
				}
				nativeErrors++
			}
			build := slices.Concat(pkg.GoFiles, pkg.CgoFiles)
			native := slices.Concat(pkg.CFiles, pkg.HFiles, pkg.SFiles)
			for _, group := range []struct {
				files, siblings, imports []string
			}{
				{build, slices.Concat(build, native), pkg.Imports},
				{pkg.TestGoFiles, slices.Concat(build, pkg.TestGoFiles, native), pkg.TestImports},
				{pkg.XTestGoFiles, nil, pkg.XTestImports},
			} {
				written, named := map[string]bool{}, map[string]bool{}
				for _, name := range group.files {
					from := path.Join(pkg.Dir, name)
					if _, ok := read[from]; !ok {
						t.Errorf("%s %s: missing file %s", label, goAnySettings[i], from)
					}
					arcs, direct := map[string]bool{}, map[string]bool{}
					for _, e := range read[from].Edges {
						arcs[string(e.Kind)+" "+e.To] = true
						if e.Kind == deps.KindImport {
							written[e.Raw], direct[e.Raw] = true, true
						}
					}
					for _, sibling := range group.siblings {
						if to := path.Join(pkg.Dir, sibling); to != from && !arcs["build-input "+to] {
							t.Errorf("%s %s: %s lacks sibling %s", label, goAnySettings[i], from, to)
						}
					}
					// An import the read names in an unknown is disclosed, not missing.
					for _, u := range read[from].Unknowns {
						named[u.Raw] = true
					}
					source, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, from), nil, parser.ImportsOnly)
					if err != nil {
						t.Fatal(err)
					}
					for _, spec := range source.Imports {
						raw, err := strconv.Unquote(spec.Path.Value)
						if err != nil {
							t.Fatal(err)
						}
						suffix, local := strings.CutPrefix(raw, modulePath+"/")
						if raw == modulePath {
							suffix, local = ".", true
						}
						disclosed := slices.ContainsFunc(read[from].Unknowns, func(u deps.Unknown) bool { return u.Raw == raw })
						if raw != "C" && !disclosed && !direct[raw] {
							t.Errorf("%s %s: %s lacks written import %s", label, goAnySettings[i], from, raw)
						}
						if local && !disclosed && !arcs["import "+suffix] {
							t.Errorf("%s %s: %s lacks import of %s", label, goAnySettings[i], from, suffix)
						}
					}
				}
				for _, raw := range group.imports {
					if raw == "C" {
						continue
					}
					imports++
					if written[raw] {
						continue
					}
					if named[raw] {
						disclosed++
					} else {
						t.Errorf("%s %s: package %s lacks import %s", label, goAnySettings[i], pkg.Dir, raw)
					}
				}
			}
		}
		for _, f := range files {
			for _, e := range f.Edges {
				if e.BuildTagged || e.Kind == deps.KindConfigRef && s.files[f.Path] {
					continue
				}
				switch {
				case !s.files[f.Path]:
				case e.Resolution == deps.ResolvedFile && e.Kind == deps.KindBuildInput && !s.files[e.To]:
				case e.Resolution == deps.ResolvedDirectory && e.Kind == deps.KindImport && !s.packages[e.To] && !strings.Contains(e.To, "testdata"):
				default:
					continue
				}
				t.Errorf("%s %s: unmarked arc %s -> %s", label, goAnySettings[i], f.Path, e.To)
			}
		}
	}
	if imports == 0 {
		t.Errorf("%s: no native imports to check", label)
	}
	t.Logf("%s: %d native imports, %d disclosed only by unknowns, %d package errors", label, imports, disclosed, nativeErrors)
	return complete
}

// seededGoLayout writes a module of three packages whose files draw from the
// ordinary ways a file is left out of some builds.
func seededGoLayout(t *testing.T, seed uint64) (string, map[string]string) {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 122))
	files := map[string]string{"go.mod": "module example.org/seed\ngo 1.26\n"}
	for i := range 3 {
		dir, name := fmt.Sprintf("p%d", i), fmt.Sprintf("p%d", i)
		imports := []string{"fmt", "os", "strings"}
		for j := range i {
			imports = append(imports, fmt.Sprintf("example.org/seed/p%d", j))
		}
		source := func(header, clause string, extra ...string) string {
			s := header + "package " + clause + "\n"
			for _, raw := range append(extra, imports[r.IntN(len(imports))]) {
				s += "import _ " + strconv.Quote(raw) + "\n"
			}
			return s
		}
		if i == 0 || r.IntN(4) != 0 {
			files[dir+"/base.go"] = source("", name)
		}
		flavors := []struct{ file, header, extra string }{
			{"more.go", "", ""},
			{"tag.go", "//go:build linux\n\n", ""},
			{"not.go", "//go:build !windows\n\n", ""},
			{"cg.go", "//go:build cgo\n\n", ""},
			{"nocg.go", "//go:build !cgo\n\n", ""},
			{"old.go", "// +build darwin freebsd\n\n", ""},
			{"a_linux.go", "", ""},
			{"a_windows_amd64.go", "", ""},
			{"a_wasm.go", "", ""},
			{"c.go", "", "C"},
		}
		for range 1 + r.IntN(4) {
			c := flavors[r.IntN(len(flavors))]
			var extra []string
			if c.extra != "" {
				extra = []string{c.extra}
			}
			files[dir+"/"+c.file] = source(c.header, name, extra...)
		}
		// No build includes these two.
		if r.IntN(3) == 0 {
			files[dir+"/never_linux.go"] = source("//go:build windows\n\n", name)
		}
		if r.IntN(3) == 0 {
			files[dir+"/gen.go"] = source("//go:build ignore\n\n", "main")
		}
		if r.IntN(2) == 0 {
			files[dir+"/base_test.go"] = source("", name)
		}
		if r.IntN(2) == 0 {
			files[dir+"/x_test.go"] = source("", name+"_test", "example.org/seed/"+dir)
		}
		if r.IntN(3) == 0 {
			files[dir+"/plain_x_test.go"] = "package " + name + "_test\n"
		}
		if r.IntN(3) == 0 {
			files[dir+"/x_darwin_test.go"] = source("", name+"_test")
		}
		if r.IntN(3) == 0 {
			files[dir+"/asm_amd64.s"] = ""
		}
		if r.IntN(4) == 0 {
			files[dir+"/n.h"], files[dir+"/n.c"] = "", ""
		}
	}
	root := t.TempDir()
	for name, body := range files {
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root, files
}

// TestGoAnyBuild compares the any-build read with go list over ten settings, on
// seeded layouts and, when FATHOM_ANY_BUILD_CORPUS names a folder of checkouts,
// on the public projects pinned in
// docs/bench/readings/library-platform/lp2-122-go-any-build.md.
func TestGoAnyBuild(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	t.Run("seeded", func(t *testing.T) {
		for seed := range uint64(32) {
			root, files := seededGoLayout(t, seed)
			complete := checkGoAnyBuild(t, fmt.Sprintf("seed %d", seed), root, true)
			// Every seeded layout is ordinary, so every listed file reads whole.
			for name, whole := range complete {
				if !whole {
					t.Errorf("seed %d: %s is incomplete: %q", seed, name, files[name])
				}
			}
		}
	})
	t.Run("projects", func(t *testing.T) {
		corpus := os.Getenv("FATHOM_ANY_BUILD_CORPUS")
		if corpus == "" {
			t.Skip("FATHOM_ANY_BUILD_CORPUS is not set")
		}
		entries, err := os.ReadDir(corpus)
		if err != nil || len(entries) < 3 {
			t.Fatalf("corpus: %d projects, %v", len(entries), err)
		}
		for _, e := range entries {
			complete := checkGoAnyBuild(t, e.Name(), filepath.Join(corpus, e.Name()), false)
			whole := 0
			for _, ok := range complete {
				if ok {
					whole++
				}
			}
			t.Logf("%s: %d of %d listed files complete", e.Name(), whole, len(complete))
		}
	})
}
