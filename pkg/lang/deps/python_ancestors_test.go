package deps_test

import (
	"context"
	"io/fs"
	"path"
	"reflect"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func readPythonFile(t *testing.T, repo fs.FS, file string) deps.FileDeps {
	t.Helper()
	files, err := (&deps.Reader{}).ReadFiles(t.Context(), repo, []deps.Input{{Path: file}})
	if len(files) != 1 {
		t.Fatalf("read %s: %v %v", file, files, err)
	}
	return files[0]
}

func impliedTargets(f deps.FileDeps) []string {
	out := []string{}
	for _, e := range f.Edges {
		if e.Implied {
			if e.Kind != deps.KindImport || e.Resolution != deps.ResolvedFile || e.Raw != "" || e.Line != 0 ||
				e.Provenance != deps.ProvenanceBuiltin {
				panic("implied edge shape")
			}
			out = append(out, e.To)
		}
	}
	return out
}

func TestPythonOwnAncestorInitializers(t *testing.T) {
	empty := func() *fstest.MapFile { return &fstest.MapFile{} }
	link := &fstest.MapFile{Data: []byte("real.py"), Mode: fs.ModeSymlink}
	for _, tc := range []struct {
		name, file string
		repo       fstest.MapFS
		want       []string
		complete   bool
	}{
		{"regular nested", "p/q/m.py", fstest.MapFS{"p/__init__.py": empty(), "p/q/__init__.py": empty(), "p/q/m.py": empty()},
			[]string{"p/__init__.py", "p/q/__init__.py"}, true},
		{"src layout", "src/pkg/sub/m.py", fstest.MapFS{"src/pkg/__init__.py": empty(), "src/pkg/sub/__init__.py": empty(), "src/pkg/sub/m.py": empty()},
			[]string{"src/pkg/__init__.py", "src/pkg/sub/__init__.py"}, true},
		{"namespace above regular", "ns/pkg/m.py", fstest.MapFS{"ns/pkg/__init__.py": empty(), "ns/pkg/m.py": empty()},
			[]string{"ns/pkg/__init__.py"}, true},
		{"namespace gap under regular", "p/ns/m.py", fstest.MapFS{"p/__init__.py": empty(), "p/ns/m.py": empty()}, []string{}, false},
		{"namespace gap between regular", "p/ns/r/m.py", fstest.MapFS{"p/__init__.py": empty(), "p/ns/r/__init__.py": empty(), "p/ns/r/m.py": empty()}, []string{}, false},
		{"initializer itself", "p/q/__init__.py", fstest.MapFS{"p/__init__.py": empty(), "p/q/__init__.py": empty()},
			[]string{"p/__init__.py"}, true},
		{"top initializer itself", "p/__init__.py", fstest.MapFS{"p/__init__.py": empty()}, []string{}, true},
		{"top level script", "tools/run.py", fstest.MapFS{"tools/run.py": empty()}, []string{}, true},
		{"repository root file", "m.py", fstest.MapFS{"m.py": empty()}, []string{}, true},
		{"symlinked initializer", "p/m.py", fstest.MapFS{"p/__init__.py": link, "p/m.py": empty()}, []string{}, false},
		{"repository root initializer", "p/m.py", fstest.MapFS{"__init__.py": empty(), "p/__init__.py": empty(), "p/m.py": empty()}, []string{}, false},
		{"unimportable directory name", "my-pkg/m.py", fstest.MapFS{"my-pkg/__init__.py": empty(), "my-pkg/m.py": empty()}, []string{}, false},
		{"unimportable directory name below", "my-pkg/sub/m.py", fstest.MapFS{"my-pkg/__init__.py": empty(), "my-pkg/sub/m.py": empty()}, []string{}, false},
		{"unimportable directory without initializer", "my-dir/m.py", fstest.MapFS{"my-dir/m.py": empty()}, []string{}, true},
		{"native initializer", "p/m.py", fstest.MapFS{"p/__init__.cpython-312-darwin.so": empty(), "p/m.py": empty()}, []string{}, false},
		{"symlinked ancestor directory", "p/q/m.py", fstest.MapFS{"p/__init__.py": empty(), "p/q": {Mode: fs.ModeSymlink | fs.ModeDir}, "p/q/m.py": empty()}, []string{}, false},
		{"source root with initializer", "src/pkg/m.py", fstest.MapFS{"src/__init__.py": empty(), "src/pkg/__init__.py": empty(), "src/pkg/m.py": empty()},
			[]string{"src/__init__.py", "src/pkg/__init__.py"}, true},
		{"conftest in package", "p/tests/conftest.py", fstest.MapFS{"p/__init__.py": empty(), "p/tests/__init__.py": empty(), "p/tests/conftest.py": empty()},
			[]string{"p/__init__.py", "p/tests/__init__.py"}, true},
		{"relative import", "p/q/m.py", fstest.MapFS{"p/__init__.py": empty(), "p/q/__init__.py": empty(), "p/q/x.py": empty(), "p/q/m.py": {Data: []byte("from .x import y\n")}},
			[]string{"p/__init__.py", "p/q/__init__.py"}, true},
		{"initializer beside gap", "p/ns/__init__.py", fstest.MapFS{"p/__init__.py": empty(), "p/ns/__init__.py": empty()}, []string{"p/__init__.py"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := readPythonFile(t, tc.repo, tc.file)
			if g := impliedTargets(got); !reflect.DeepEqual(g, tc.want) {
				t.Errorf("implied = %v, want %v (%+v)", g, tc.want, got)
			}
			if got.Complete != tc.complete {
				t.Errorf("complete = %v, want %v: %+v", got.Complete, tc.complete, got.Unknowns)
			}
			if !tc.complete {
				found := false
				for _, u := range got.Unknowns {
					found = found || u.Code == deps.UnknownMissingConfig && u.Line == 0
				}
				if !found {
					t.Errorf("want missing-config unknown at line 0: %+v", got.Unknowns)
				}
			}
		})
	}
}

func TestPythonOwnAncestorsBesideImports(t *testing.T) {
	repo := fstest.MapFS{
		"p/__init__.py": {}, "p/other.py": {},
		"p/m.py": {Data: []byte("import p.other\n")},
	}
	got := readPythonFile(t, repo, "p/m.py")
	if !got.Complete {
		t.Fatalf("incomplete: %+v", got.Unknowns)
	}
	var written, implied int
	for _, e := range got.Edges {
		if e.To == "p/__init__.py" && e.Implied {
			implied++
		}
		if e.To == "p/__init__.py" && !e.Implied && e.Line == 1 {
			written++
		}
	}
	if written != 1 || implied != 1 {
		t.Fatalf("written=%d implied=%d: %+v", written, implied, got.Edges)
	}
}

func TestPythonOwnAncestorsDeterministic(t *testing.T) {
	repo := fstest.MapFS{"a/__init__.py": {}, "a/b/__init__.py": {}, "a/b/c/__init__.py": {}, "a/b/c/m.py": {Data: []byte("from . import x\n")}, "a/b/c/x.py": {}}
	first := string(asJSON(t, readPythonFile(t, repo, "a/b/c/m.py")))
	for range 5 {
		if again := string(asJSON(t, readPythonFile(t, repo, "a/b/c/m.py"))); again != first {
			t.Fatalf("nondeterministic:\n%s\n%s", first, again)
		}
	}
}

type failDirFS struct {
	fstest.MapFS
	bad string
}

func (f failDirFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == f.bad {
		return nil, fs.ErrPermission
	}
	return f.MapFS.ReadDir(name)
}

func TestPythonOwnAncestorsUnreadableDirectory(t *testing.T) {
	repo := failDirFS{MapFS: fstest.MapFS{"p/__init__.py": {}, "p/q/__init__.py": {}, "p/q/m.py": {}}, bad: "p/q"}
	got := readPythonFile(t, repo, "p/q/m.py")
	if got.Complete || len(impliedTargets(got)) != 0 {
		t.Fatalf("unreadable directory: %+v", got)
	}
}

type emptyResolver struct{}

func (emptyResolver) Resolve(context.Context, deps.ResolveRequest) deps.ResolveResult {
	return deps.ResolveResult{}
}

func TestPythonOwnAncestorsUnderResolverOverride(t *testing.T) {
	repo := fstest.MapFS{"p/__init__.py": {}, "p/q/__init__.py": {}, "p/q/m.py": {}}
	r, err := deps.New(deps.WithResolver("python", emptyResolver{}), deps.TrustUnmeasured("python"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.ReadFiles(t.Context(), repo, []deps.Input{{Path: "p/q/m.py"}})
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if g := impliedTargets(files[0]); !reflect.DeepEqual(g, []string{"p/__init__.py", "p/q/__init__.py"}) {
		t.Fatalf("implied under resolver = %v: %+v", g, files[0])
	}
}

func TestPythonOwnAncestorsSkipStubs(t *testing.T) {
	repo := fstest.MapFS{"p/__init__.py": {}, "p/m.pyi": {}}
	files, err := (&deps.Reader{}).ReadFiles(t.Context(), repo, []deps.Input{{Path: "p/m.pyi", Dialect: "python"}})
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if g := impliedTargets(files[0]); len(g) != 0 {
		t.Fatalf("stub got implied edges %v", g)
	}
}

// openFailFS lists a file as regular but refuses to open it.
type openFailFS struct {
	fstest.MapFS
	bad string
}

func (f openFailFS) Open(name string) (fs.File, error) {
	if name == f.bad {
		return nil, fs.ErrPermission
	}
	return f.MapFS.Open(name)
}

func TestPythonOwnAncestorsUnreadableOrSpecialInitializer(t *testing.T) {
	fifo := &fstest.MapFile{Mode: fs.ModeNamedPipe}
	for _, tc := range []struct {
		name string
		repo fs.FS
	}{
		{"denied on open", openFailFS{MapFS: fstest.MapFS{"p/__init__.py": {}, "p/m.py": {}}, bad: "p/__init__.py"}},
		{"denied above", openFailFS{MapFS: fstest.MapFS{"p/__init__.py": {}, "p/q/__init__.py": {}, "p/q/m.py": {}}, bad: "p/__init__.py"}},
		{"fifo", fstest.MapFS{"p/__init__.py": fifo, "p/m.py": {}}},
		{"fifo above the first non-package", fstest.MapFS{"p/ns/m.py": {}, "p/__init__.py": fifo}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := "p/m.py"
			if tc.name == "denied above" || tc.name == "fifo above the first non-package" {
				file = map[bool]string{true: "p/q/m.py", false: "p/ns/m.py"}[tc.name == "denied above"]
			}
			got := readPythonFile(t, tc.repo, file)
			if got.Complete || len(impliedTargets(got)) != 0 {
				t.Fatalf("complete or implied: %+v", got)
			}
			found := false
			for _, u := range got.Unknowns {
				found = found || u.Code == deps.UnknownMissingConfig && u.Line == 0 && u.Raw == ""
			}
			if !found {
				t.Fatalf("want line-zero missing-config: %+v", got.Unknowns)
			}
		})
	}
	// Control: the same tree with a readable initializer stays complete.
	got := readPythonFile(t, openFailFS{MapFS: fstest.MapFS{"p/__init__.py": {}, "p/m.py": {}}, bad: "other"}, "p/m.py")
	if !got.Complete || !reflect.DeepEqual(impliedTargets(got), []string{"p/__init__.py"}) {
		t.Fatalf("control: %+v", got)
	}
}

func TestPythonOwnAncestorsRuntimeNameCollision(t *testing.T) {
	for _, tc := range []struct {
		name, file string
		repo       fstest.MapFS
		want       []string
		complete   bool
	}{
		{"colliding root", "sys/m.py", fstest.MapFS{"sys/__init__.py": {}, "sys/m.py": {}}, []string{}, false},
		{"colliding private root", "_thread/m.py", fstest.MapFS{"_thread/__init__.py": {}, "_thread/m.py": {}}, []string{}, false},
		{"colliding root, deeper file", "os/sub/m.py", fstest.MapFS{"os/__init__.py": {}, "os/sub/__init__.py": {}, "os/sub/m.py": {}}, []string{}, false},
		{"regular nested same spelling", "p/sys/m.py", fstest.MapFS{"p/__init__.py": {}, "p/sys/__init__.py": {}, "p/sys/m.py": {}},
			[]string{"p/__init__.py", "p/sys/__init__.py"}, true},
		{"source root same spelling", "src/sys/m.py", fstest.MapFS{"src/sys/__init__.py": {}, "src/sys/m.py": {}}, []string{}, false},
		{"lib root same spelling", "lib/os/x.py", fstest.MapFS{"lib/os/__init__.py": {}, "lib/os/x.py": {}}, []string{}, false},
		{"directory named __init__.py is a namespace", "d/m.py", fstest.MapFS{"d/__init__.py/x": {}, "d/m.py": {}}, []string{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := readPythonFile(t, tc.repo, tc.file)
			if g := impliedTargets(got); !reflect.DeepEqual(g, tc.want) || got.Complete != tc.complete {
				t.Fatalf("implied=%v complete=%v: %+v", g, got.Complete, got.Unknowns)
			}
		})
	}
}

type impliedResolver struct{ to string }

func (r impliedResolver) Resolve(_ context.Context, req deps.ResolveRequest) deps.ResolveResult {
	return deps.ResolveResult{Edges: []deps.Edge{{Kind: deps.KindImport, Resolution: deps.ResolvedFile, To: r.to, Implied: true}}}
}

func TestResolverCannotMarkWrittenImportImplied(t *testing.T) {
	repo := fstest.MapFS{"a/m.py": {Data: []byte("import x\n")}, "b/__init__.py": {}}
	r, err := deps.New(deps.WithResolver("python", impliedResolver{to: "b/__init__.py"}), deps.TrustUnmeasured("python"))
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.ReadFiles(t.Context(), repo, []deps.Input{{Path: "a/m.py"}})
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	for _, e := range files[0].Edges {
		if e.Implied {
			t.Fatalf("resolver edge kept its implied mark: %+v", e)
		}
	}
	if len(files[0].Edges) == 0 || files[0].Edges[0].Raw != "x" || files[0].Edges[0].Line != 1 {
		t.Fatalf("written operand lost: %+v", files[0].Edges)
	}
}

func TestDeclaredEdgeCannotCarryImpliedMark(t *testing.T) {
	r, err := deps.New(deps.WithDeclaredEdges(deps.Edge{From: "a/b/m.py", Kind: deps.KindImport,
		Resolution: deps.ResolvedFile, To: "z.py", Implied: true}))
	if err != nil {
		t.Fatal(err)
	}
	files, err := r.ReadFiles(t.Context(), fstest.MapFS{"a/b/m.py": {}, "z.py": {}}, []deps.Input{{Path: "a/b/m.py"}})
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	for _, e := range files[0].Edges {
		if e.Implied && e.Provenance == deps.ProvenanceDeclared {
			t.Fatalf("declared edge kept implied mark: %+v", e)
		}
	}
}

// TestPythonOwnAncestorsOnlyForImportableFiles: membership comes from a file
// Python can import as a module, so a file read as Python without the .py
// suffix (a script under a package) gets no implied edge.
func TestPythonOwnAncestorsOnlyForImportableFiles(t *testing.T) {
	repo := fstest.MapFS{"p/__init__.py": &fstest.MapFile{}, "p/tool": &fstest.MapFile{Data: []byte("import os\n")}, "p/m.py": &fstest.MapFile{}}
	files, err := (&deps.Reader{}).ReadFiles(t.Context(), repo, []deps.Input{{Path: "p/tool", Dialect: "python"}, {Path: "p/m.py"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := impliedTargets(files[1]); len(got) != 0 {
		t.Errorf("extensionless python file got implied edges %v", got)
	}
	if got := impliedTargets(files[0]); !slices.Equal(got, []string{"p/__init__.py"}) {
		t.Errorf("control p/m.py implied %v", got)
	}
}

// TestPythonOwnAncestorsEmitOnlyCanonicalDirectAncestors: an implied target is
// a canonical initializer of a direct ancestor directory, and a file whose
// package root is undecided (the membership unknown) carries no implied edge.
func TestPythonOwnAncestorsEmitOnlyCanonicalDirectAncestors(t *testing.T) {
	empty := func() *fstest.MapFile { return &fstest.MapFile{} }
	for name, tc := range map[string]struct {
		file string
		repo fstest.MapFS
	}{
		"decided":          {"src/p/q/m.py", fstest.MapFS{"src/p/__init__.py": empty(), "src/p/q/__init__.py": empty(), "src/p/q/m.py": empty()}},
		"sansio gap":       {"src/flask/sansio/app.py", fstest.MapFS{"src/flask/__init__.py": empty(), "src/flask/sansio/app.py": empty()}},
		"root initializer": {"p/q/m.py", fstest.MapFS{"__init__.py": empty(), "p/__init__.py": empty(), "p/q/__init__.py": empty(), "p/q/m.py": empty()}},
		"gap between":      {"p/ns/r/m.py", fstest.MapFS{"p/__init__.py": empty(), "p/ns/r/__init__.py": empty(), "p/ns/r/m.py": empty()}},
	} {
		t.Run(name, func(t *testing.T) {
			got := readPythonFile(t, tc.repo, tc.file)
			undecided := slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool {
				return u.Code == deps.UnknownMissingConfig && u.Raw == "" && u.Line == 0
			})
			targets := impliedTargets(got)
			if undecided && len(targets) != 0 {
				t.Fatalf("undecided root emitted implied edges %v", targets)
			}
			for _, to := range targets {
				if path.Clean(to) != to || path.Base(to) != "__init__.py" || !slices.Contains(ancestorDirs(tc.file), path.Dir(to)) {
					t.Errorf("implied target %q is not a canonical direct-ancestor initializer of %s", to, tc.file)
				}
			}
		})
	}
}

func ancestorDirs(file string) []string {
	var out []string
	for d := path.Dir(file); d != "."; d = path.Dir(d) {
		out = append(out, d)
	}
	return out
}
