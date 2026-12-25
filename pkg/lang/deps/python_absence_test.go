package deps_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-62 exact core: a top-level Python name the whole view cannot supply
// reads outside-tree; any blocker keeps missing-config.

func pythonAbsenceRead(t *testing.T, view fs.FS, src string) deps.FileDeps {
	t.Helper()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.ReadFile(context.Background(), view, deps.Input{Path: "main.py"}, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func pythonAbsenceCodes(f deps.FileDeps, raw string) []deps.UnknownCode {
	var out []deps.UnknownCode
	for _, u := range f.Unknowns {
		if u.Raw == raw {
			out = append(out, u.Code)
		}
	}
	return out
}

func pythonAbsenceView(extra fstest.MapFS) fstest.MapFS {
	view := fstest.MapFS{"main.py": {Data: []byte("import fixture\n")}}
	for name, file := range extra {
		view[name] = file
	}
	return view
}

func TestPythonAbsenceOutsideTree(t *testing.T) {
	view := pythonAbsenceView(fstest.MapFS{
		"pkg/__init__.py":  {},
		"pkg/helper.py":    {},
		"docs/readme.md":   {},
		"docs/fixture.txt": {},
	})
	got := pythonAbsenceRead(t, view, "import fixture\nimport fixture.sub as s\nfrom fixture import x\n")
	if got.Complete {
		t.Fatalf("outside-tree file reads complete: %+v", got)
	}
	want := []deps.Unknown{
		{From: "main.py", Code: deps.UnknownOutsideTree, Raw: "fixture", Line: 1,
			DecidableBy: []deps.DecidableBy{deps.DecideLockfile, deps.DecideToolchain}},
		{From: "main.py", Code: deps.UnknownOutsideTree, Raw: "fixture", Line: 2,
			DecidableBy: []deps.DecidableBy{deps.DecideLockfile, deps.DecideToolchain}},
		{From: "main.py", Code: deps.UnknownOutsideTree, Raw: "fixture", Line: 3,
			DecidableBy: []deps.DecidableBy{deps.DecideLockfile, deps.DecideToolchain}},
	}
	if fmt.Sprint(got.Unknowns) != fmt.Sprint(want) {
		t.Fatalf("unknowns:\n got %+v\nwant %+v", got.Unknowns, want)
	}
	if len(got.Edges) != 0 {
		t.Fatalf("an outside name adds no edge: %+v", got.Edges)
	}
}

// E1: relative, reserved and non-identifier operands are never proven.
func TestPythonAbsenceScope(t *testing.T) {
	view := pythonAbsenceView(fstest.MapFS{"pkg/__init__.py": {}, "pkg/main.py": {}})
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		"from . import fixture\n",
		"from .fixture import x\n",
		"import __file__\n",
		"import eval\n",
	} {
		got, err := reader.ReadFile(context.Background(), view, deps.Input{Path: "pkg/main.py"}, []byte(src))
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range got.Unknowns {
			if u.Code == deps.UnknownOutsideTree {
				t.Errorf("%q: E1 admits no proof here: %+v", src, got.Unknowns)
			}
		}
	}
}

// blockerFS wraps a MapFS to fail chosen directory reads or entry infos.
type blockerFS struct {
	fstest.MapFS
	unreadableDir  string
	unreadableInfo string
}

func (b blockerFS) Open(name string) (fs.File, error) {
	f, err := b.MapFS.Open(name)
	if err != nil {
		return nil, err
	}
	if name == b.unreadableDir {
		return failingDir{f}, nil
	}
	if d, ok := f.(fs.ReadDirFile); ok && b.unreadableInfo != "" {
		return infoDir{d, b.unreadableInfo, name}, nil
	}
	return f, nil
}

func (b blockerFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == b.unreadableDir {
		return nil, errors.New("unreadable")
	}
	entries, err := b.MapFS.ReadDir(name)
	for i, entry := range entries {
		if b.unreadableInfo != "" && strings.TrimPrefix(name+"/"+entry.Name(), "./") == b.unreadableInfo {
			entries[i] = badInfo{entry}
		}
	}
	return entries, err
}

type failingDir struct{ fs.File }

func (failingDir) ReadDir(int) ([]fs.DirEntry, error) { return nil, errors.New("unreadable") }

type infoDir struct {
	fs.ReadDirFile
	bad, dir string
}

func (d infoDir) ReadDir(n int) ([]fs.DirEntry, error) {
	entries, err := d.ReadDirFile.ReadDir(n)
	for i, entry := range entries {
		if strings.TrimPrefix(d.dir+"/"+entry.Name(), "./") == d.bad {
			entries[i] = badInfo{entry}
		}
	}
	return entries, err
}

type badInfo struct{ fs.DirEntry }

func (badInfo) Info() (fs.FileInfo, error) { return nil, errors.New("unreadable entry") }

func wideView(dirs, per int) fstest.MapFS {
	view := pythonAbsenceView(nil)
	for d := 0; d < dirs; d++ {
		for i := 0; i < per; i++ {
			view[fmt.Sprintf("d%02d/f%05d.txt", d, i)] = &fstest.MapFile{}
		}
	}
	return view
}

// B2: every blocker form, at least three fixtures each, keeps missing-config.
func TestPythonAbsenceBlockers(t *testing.T) {
	type fixture struct {
		form string
		view fs.FS
	}
	file := func(names ...string) fs.FS {
		extra := fstest.MapFS{}
		for _, name := range names {
			extra[name] = &fstest.MapFile{}
		}
		return pythonAbsenceView(extra)
	}
	dir := func(name string) fs.FS {
		return pythonAbsenceView(fstest.MapFS{name: {Mode: fs.ModeDir}})
	}
	link := func(name string) fs.FS {
		return pythonAbsenceView(fstest.MapFS{name: {Mode: fs.ModeSymlink, Data: []byte("elsewhere")}})
	}
	fixtures := []fixture{
		{"directory", dir("fixture")},
		{"directory", file("a/b/fixture/__init__.py")},
		{"directory", dir("docs/fixture.d")},
		{"symlink", link("fixture.py")},
		{"symlink", link("a/b/c/fixture")},
		{"symlink", link("fixture")},
		{"archive link", link("data/other.zip")},
		{"archive link", link("fixtures.whl")},
		{"archive link", link("a/b/OTHER.EGG")},
		{"root initializer link", link("__init__.py")},
		{"root initializer link", link("__init__.pyc")},
		{"root initializer link", link("__INIT__.PY")},
		{"git link", file("vendor/lib/.git")},
		{"git link", dir("a/b/.git")},
		{"git link", file("x/.GIT")},
		{"pth", file("extra.pth")},
		{"pth", file("a/b/c/d/site.pth")},
		{"pth", file("UPPER.PTH")},
		{"zip archive", file("lib.zip")},
		{"zip archive", file("a/b/vendor.zip")},
		{"zip archive", file("deps/OTHER.ZIP")},
		{"egg archive", file("dist/thing-1.0.egg")},
		{"egg archive", file("a/other.egg")},
		{"egg archive", file("x/y/Z.EGG")},
		{"whl archive", file("vendor.whl")},
		{"whl archive", file("wheels/thing-1.0-py3-none-any.whl")},
		{"whl archive", file("a/b/c/D.WHL")},
		{"pyz archive", file("app.pyz")},
		{"pyz archive", file("bin/tool.pyz")},
		{"pyz archive", file("a/b/RUN.PYZ")},
		{"pyzw archive", file("app.pyzw")},
		{"pyzw archive", file("bin/tool.pyzw")},
		{"pyzw archive", file("a/b/RUN.PYZW")},
		{"root __init__", file("__init__.py")},
		{"root __init__", file("__init__.pyc")},
		{"root __init__", file("__INIT__.cpython-313-x86_64-linux-gnu.so")},
		{"case variant", file("Fixture.py")},
		{"case variant", dir("a/FIXTURE")},
		{"case variant", file("a/b/fIxTuRe.so")},
		{"non-ASCII stem", file("café.txt")},
		{"non-ASCII stem", dir("docs/über")},
		{"non-ASCII stem", file("a/b/c/ñame")},
		{"unreadable directory", blockerFS{MapFS: file("a/x.txt").(fstest.MapFS), unreadableDir: "a"}},
		{"unreadable directory", blockerFS{MapFS: file("a/b/c/x.txt").(fstest.MapFS), unreadableDir: "a/b/c"}},
		{"unreadable directory", blockerFS{MapFS: file("z/y.txt").(fstest.MapFS), unreadableDir: "z"}},
		{"unreadable entry", blockerFS{MapFS: file("a/x.txt").(fstest.MapFS), unreadableInfo: "a/x.txt"}},
		{"unreadable entry", blockerFS{MapFS: file("note.txt").(fstest.MapFS), unreadableInfo: "note.txt"}},
		{"unreadable entry", blockerFS{MapFS: file("a/b/c/d.md").(fstest.MapFS), unreadableInfo: "a/b/c/d.md"}},
		{"skipped path", file("bad\x01name.txt")},
		{"skipped path", file("a/b/tab\tname")},
		{"skipped path", file("a/b/c/d/del\x7f")},
		{"read limit", wideView(1, 4097)},
		{"read limit", wideView(33, 4000)},
		{"read limit", wideView(2, 4100)},
	}
	for _, suffix := range []string{".py", ".pyc", ".so", ".pyd", ".pyw", ".fwork", ".zip", ".egg", ".whl",
		".cpython-313-x86_64-linux-gnu.so", ".abi3.so", ".cpython-312-darwin.so"} {
		fixtures = append(fixtures,
			fixture{"suffix " + suffix, file("fixture" + suffix)},
			fixture{"suffix " + suffix, file("a/fixture" + suffix)},
			fixture{"suffix " + suffix, file("a/b/c/fixture" + strings.ToUpper(suffix))},
		)
	}
	perForm := map[string]int{}
	for i, f := range fixtures {
		perForm[f.form]++
		t.Run(fmt.Sprintf("%02d_%s", i, f.form), func(t *testing.T) {
			got := pythonAbsenceRead(t, f.view, "import fixture\n")
			codes := pythonAbsenceCodes(got, "fixture")
			// A blocked name keeps missing-config, or resolves to its tree file.
			if slices.Contains(codes, deps.UnknownOutsideTree) || !slices.Contains(codes, deps.UnknownMissingConfig) && len(got.Edges) == 0 {
				t.Fatalf("%s: blocked name must keep missing-config, got %v %v", f.form, got.Unknowns, got.Edges)
			}
		})
	}
	for form, n := range perForm {
		if n < 3 {
			t.Errorf("B2 needs at least 3 fixtures for %s, have %d", form, n)
		}
	}
}

// The view root's own VCS metadata directory is not part of the claim and
// blocks nothing.
func TestPythonAbsenceRootVCSMetadata(t *testing.T) {
	view := pythonAbsenceView(fstest.MapFS{".git/objects/fixture.py": {}, ".git/HEAD": {}})
	codes := pythonAbsenceCodes(pythonAbsenceRead(t, view, "import fixture\n"), "fixture")
	if !slices.Equal(codes, []deps.UnknownCode{deps.UnknownOutsideTree}) {
		t.Fatalf("root .git directory: got %v", codes)
	}
}

// Round 2: an archive file on sys.path supplies names under any stem, so
// any archive entry refuses every name; an .egg directory is still walked.
func TestPythonAbsenceArchiveRefusesEveryName(t *testing.T) {
	src := "import sys\nsys.path.insert(0, \"lib.zip\")\nimport requests\n"
	for _, archive := range []string{"lib.zip", "vendor.whl", "app.pyz", "app.pyzw", "dist/thing.egg", "x/LIB.ZIP"} {
		view := fstest.MapFS{"main.py": {Data: []byte(src)}, archive: {Data: []byte("PK")}}
		codes := pythonAbsenceCodes(pythonAbsenceRead(t, view, src), "requests")
		if slices.Contains(codes, deps.UnknownOutsideTree) || !slices.Contains(codes, deps.UnknownMissingConfig) {
			t.Errorf("%s: an archive may supply requests, got %v", archive, codes)
		}
	}
	walked := fstest.MapFS{"main.py": {}, "dist/thing.egg/other/__init__.py": {}}
	if codes := pythonAbsenceCodes(pythonAbsenceRead(t, walked, "import requests\n"), "requests"); !slices.Equal(codes, []deps.UnknownCode{deps.UnknownOutsideTree}) {
		t.Errorf(".egg directory is walked, not refused: got %v", codes)
	}
	blocked := fstest.MapFS{"main.py": {}, "dist/thing.egg/requests/__init__.py": {}}
	if codes := pythonAbsenceCodes(pythonAbsenceRead(t, blocked, "import requests\n"), "requests"); slices.Contains(codes, deps.UnknownOutsideTree) {
		t.Errorf(".egg directory child blocks its stem: got %v", codes)
	}
}

// Round 2: __main__ and __mp_main__ name the entry script, which may be a
// tree file, so neither is ever proven outside.
func TestPythonAbsenceMainModule(t *testing.T) {
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	view := fstest.MapFS{"main.py": {Data: []byte("import util\n")}, "util.py": {}}
	for _, name := range []string{"__main__", "__mp_main__"} {
		got, err := reader.ReadFile(context.Background(), view, deps.Input{Path: "util.py"}, []byte("import "+name+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if codes := pythonAbsenceCodes(got, name); slices.Contains(codes, deps.UnknownOutsideTree) {
			t.Errorf("%s: the entry script may be a tree file, got %v", name, codes)
		}
	}
}

// Round 2: a root __init__ with a suffix in L makes the tree a package
// importable under its directory's name, which the reader cannot know.
func TestPythonAbsenceRootInitRefusesEveryName(t *testing.T) {
	for _, init := range []string{"__init__.py", "__init__.pyc", "__init__.cpython-313-x86_64-linux-gnu.so", "__INIT__.PY", "__init__.pyw"} {
		view := pythonAbsenceView(fstest.MapFS{init: {}, "x.py": {}})
		codes := pythonAbsenceCodes(pythonAbsenceRead(t, view, "import fixture\n"), "fixture")
		if slices.Contains(codes, deps.UnknownOutsideTree) || !slices.Contains(codes, deps.UnknownMissingConfig) {
			t.Errorf("root %s: the tree's own name may be imported, got %v", init, codes)
		}
	}
	for _, other := range []string{"__init__.txt", "pkg/__init__.py"} {
		view := pythonAbsenceView(fstest.MapFS{other: {}})
		if codes := pythonAbsenceCodes(pythonAbsenceRead(t, view, "import fixture\n"), "fixture"); !slices.Equal(codes, []deps.UnknownCode{deps.UnknownOutsideTree}) {
			t.Errorf("%s does not make the root a package: got %v", other, codes)
		}
	}
}
