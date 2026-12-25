package deps_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const pythonRootSrc = "[tool.setuptools.packages.find]\nwhere = [\"src\"]\n"

func pythonRootRead(t *testing.T, view fs.FS, name, src string) deps.FileDeps {
	t.Helper()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.ReadFile(context.Background(), view, deps.Input{Path: name}, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// pythonRootStops lists the codes that stop one import.
func pythonRootStops(f deps.FileDeps, raw string) []deps.UnknownCode {
	head, _, _ := strings.Cut(raw, ".")
	var out []deps.UnknownCode
	for _, u := range f.Unknowns {
		if u.Raw == raw || u.Code == deps.UnknownOutsideTree && u.Raw == head {
			out = append(out, u.Code)
		}
	}
	return out
}

func pythonRootArcs(f deps.FileDeps, raw string) []string {
	var out []string
	for _, e := range f.Edges {
		if e.Raw == raw && e.Resolution == deps.ResolvedFile {
			out = append(out, e.To)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func TestPythonDeclaredRootForms(t *testing.T) {
	t.Parallel()
	forms := []struct {
		name, manifest string
		declared       bool
	}{
		{"setuptools where", pythonRootSrc, true},
		{"setuptools package-dir", "[tool.setuptools]\npackage-dir = {\"\" = \"src\"}\n", true},
		{"setuptools one package", "[tool.setuptools]\npackage-dir = {pkg = \"src/pkg\"}\n", true},
		{"hatch sources", "[tool.hatch.build.targets.wheel]\nsources = [\"src\"]\n", true},
		{"hatch source table", "[tool.hatch.build]\nsources = {src = \"\"}\n", true},
		{"hatch packages", "[tool.hatch.build.targets.wheel]\npackages = [\"src/pkg\"]\n", true},
		{"poetry", "[tool.poetry]\npackages = [{include = \"pkg\", from = \"src\"}]\n", true},
		{"pdm", "[tool.pdm.build]\npackage-dir = \"src\"\n", true},
		{"flit", "[tool.flit.module]\nname = \"pkg\"\n", true},
		{"uv", "[build-system]\nbuild-backend = \"uv_build\"\n[project]\nname = \"pkg\"\n", true},
		{"uv module name", "[build-system]\nbuild-backend = \"uv_build\"\n[tool.uv.build-backend]\nmodule-name = \"pkg\"\n", true},
		{"none", "[project]\nname = \"pkg\"\n", false},
		{"unparsed", "[tool\n", false},
		{"other root", "[tool.setuptools.packages.find]\nwhere = [\"lib\"]\n", false},
		{"two disagree", pythonRootSrc + "[tool.poetry]\npackages = [{include = \"pkg\"}]\n", false},
		{"two roots", "[tool.setuptools.packages.find]\nwhere = [\"src\", \".\"]\n", false},
		{"uv flat", "[build-system]\nbuild-backend = \"uv_build\"\n[tool.uv.build-backend]\nmodule-root = \"\"\n", false},
		{"flit absent module", "[tool.flit.module]\nname = \"absent\"\n", false},
	}
	src := "from .a import X\nimport pkg.a\nfrom pkg import a\n"
	for _, form := range forms {
		for _, project := range []string{"", "libs/x/"} {
			view := fstest.MapFS{
				project + "pyproject.toml":      {Data: []byte(form.manifest)},
				project + "src/pkg/__init__.py": {},
				project + "src/pkg/a.py":        {},
			}
			got := pythonRootRead(t, view, project+"src/pkg/b.py", src)
			for _, raw := range []string{".a", "pkg.a"} {
				stops := pythonRootStops(got, raw)
				want := []deps.UnknownCode{deps.UnknownMissingConfig}
				switch {
				case form.declared:
					want = nil
				case raw == "pkg.a" && project != "":
					want = []deps.UnknownCode{deps.UnknownOutsideTree}
					if stops = pythonRootStops(got, raw); len(stops) == 2 {
						stops = stops[:1]
					}
				}
				if project == "" || form.declared || raw == ".a" {
					if !slices.Equal(stops, want) {
						t.Errorf("%s %q %s: stops %v, want %v", form.name, project, raw, stops, want)
					}
				}
			}
		}
	}
}

func TestPythonDeclaredRootRefusals(t *testing.T) {
	t.Parallel()
	link := &fstest.MapFile{Data: []byte("elsewhere"), Mode: fs.ModeSymlink}
	base := func(extra fstest.MapFS) fstest.MapFS {
		view := fstest.MapFS{"pyproject.toml": {Data: []byte(pythonRootSrc)}, "src/pkg/__init__.py": {}, "src/pkg/a.py": {}}
		for name, file := range extra {
			view[name] = file
		}
		return view
	}
	cases := []struct {
		name, raw string
		view      fstest.MapFS
	}{
		{"initializer in src", "pkg.a", base(fstest.MapFS{"src/__init__.py": {}})},
		{"both supply", "pkg.a", base(fstest.MapFS{"pkg/__init__.py": {}})},
		{"both supply a module", "pkg.a", base(fstest.MapFS{"pkg.py": {}})},
		{"root link of the name", "pkg.a", base(fstest.MapFS{"pkg": link})},
		{"sibling of the name", "helper", base(fstest.MapFS{"src/helper.py": {}, "src/pkg/helper.py": {}})},
		{"runtime name", "io", base(fstest.MapFS{"src/io.py": {}})},
		{"standard name", "typing", base(fstest.MapFS{"src/typing.py": {}})},
		{"manifest link", "pkg.a", base(fstest.MapFS{"pyproject.toml": link})},
		{"nearer manifest", "pkg.a", base(fstest.MapFS{"src/pkg/pyproject.toml": {}})},
	}
	for _, c := range cases {
		got := pythonRootRead(t, c.view, "src/pkg/b.py", "import "+c.raw+"\n")
		if strings.HasPrefix(c.raw, ".") {
			got = pythonRootRead(t, c.view, "src/pkg/b.py", "from "+c.raw+" import X\n")
		}
		if stops := pythonRootStops(got, c.raw); !slices.Contains(stops, deps.UnknownMissingConfig) {
			t.Errorf("%s: stops %v, want missing-config", c.name, stops)
		}
	}
	got := pythonRootRead(t, base(fstest.MapFS{"data/link": link}), "src/pkg/b.py", "import typing\nimport link\n")
	if stops := pythonRootStops(got, "typing"); !slices.Equal(stops, []deps.UnknownCode{deps.UnknownOutsideTree}) {
		t.Errorf("a link blocks its own name only: typing %v", stops)
	}
	if stops := pythonRootStops(got, "link"); slices.Contains(stops, deps.UnknownOutsideTree) {
		t.Errorf("a link blocks its own name: link %v", stops)
	}
}

// pythonRootProbe is one import as the reader read it.
type pythonRootProbe struct {
	Path    []string `json:"path"` // search folders, absolute
	Dirs    []string `json:"dirs"` // every folder of the tree, absolute
	Name    string   `json:"name"` // absolute module name
	Arcs    []string `json:"arcs"`
	Implied []string `json:"implied"` // initializers the file itself already runs
	Exact   bool     `json:"exact"`   // no stop: the arcs are the whole answer
	Outside bool     `json:"outside"` // read outside-tree
	Label   string   `json:"label"`
}

// pythonRootOracle asks the import system, without running any project code.
const pythonRootOracle = `import json, sys
from importlib.machinery import PathFinder
bad = []
for p in json.load(sys.stdin):
    parts = p["name"].split(".")
    if p["outside"]:
        if PathFinder.find_spec(parts[0], p["dirs"]) is not None:
            bad.append([p["label"], p["name"], "outside-tree"])
        continue
    search, files, found = p["path"], [], True
    for i, part in enumerate(parts):
        spec = PathFinder.find_spec(part, search) if search is not None else None
        if spec is None:
            found = False
            break
        if spec.origin and spec.origin.endswith(".py"):
            files.append(spec.origin)
        search = spec.submodule_search_locations
    if p["exact"]:
        want = sorted(set(files))
        got = sorted(set(p["arcs"]))
        missing = [f for f in want if f not in got and f != p["label"] and f not in (p["implied"] or [])]
        if not found or missing or [f for f in got if f not in want]:
            bad.append([p["label"], p["name"], got, want])
print(json.dumps(bad))`

func pythonRootAsk(t *testing.T, python string, probes []pythonRootProbe) {
	t.Helper()
	input, err := json.Marshal(probes)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, "-I", "-S", "-B", "-c", pythonRootOracle)
	cmd.Stdin = strings.NewReader(string(input))
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var bad [][]any
	if err := json.Unmarshal(out, &bad); err != nil {
		t.Fatal(err)
	}
	for _, b := range bad[:min(len(bad), 10)] {
		t.Errorf("find_spec disagrees: %v", b)
	}
}

// pythonRootProbes turns one file's answer into oracle probes. base is the
// tree on disk and roots are the declared search folders inside it.
func pythonRootProbes(base string, dirs []string, roots []string, f deps.FileDeps, file, raw string) pythonRootProbe {
	abs := func(name string) string { return filepath.Join(base, filepath.FromSlash(name)) }
	probe := pythonRootProbe{Label: abs(file), Name: raw, Dirs: dirs}
	for _, root := range roots {
		probe.Path = append(probe.Path, abs(root))
	}
	if module := strings.TrimLeft(raw, "."); module != raw {
		dir := path.Dir(file)
		for range len(raw) - len(module) - 1 {
			dir = path.Dir(dir)
		}
		for _, root := range roots {
			if rest, ok := strings.CutPrefix(dir, root+"/"); ok || root == "." {
				if root == "." {
					rest = dir
				}
				probe.Name = strings.Trim(strings.ReplaceAll(rest, "/", ".")+"."+module, ".")
				break
			}
		}
	}
	for _, arc := range pythonRootArcs(f, raw) {
		probe.Arcs = append(probe.Arcs, abs(arc))
	}
	for _, e := range f.Edges {
		if e.Implied {
			probe.Implied = append(probe.Implied, abs(e.To))
		}
	}
	stops := pythonRootStops(f, raw)
	for _, e := range f.Edges {
		for _, u := range f.Unknowns {
			if e.Raw == raw && u.Line == e.Line && u.Raw == "***" {
				stops = append(stops, u.Code)
			}
		}
	}
	probe.Exact = len(stops) == 0
	probe.Outside = slices.Contains(stops, deps.UnknownOutsideTree)
	return probe
}

func pythonRootDirs(t *testing.T, base string) []string {
	t.Helper()
	var dirs []string
	err := filepath.WalkDir(base, func(name string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && d.Name() == ".git" {
			return fs.SkipDir
		}
		if err == nil && d.IsDir() {
			dirs = append(dirs, name)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return dirs
}

// TestPythonDeclaredRoot agrees with find_spec on seeded layouts.
func TestPythonDeclaredRoot(t *testing.T) {
	t.Parallel()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not on PATH")
	}
	manifests := []struct {
		text     string
		declared bool
	}{
		{pythonRootSrc, true},
		{"[tool.hatch.build.targets.wheel]\nsources = [\"src\"]\n", true},
		{"[tool.poetry]\npackages = [{include = \"alpha\", from = \"src\"}]\n", true},
		{"[tool.pdm]\npackage-dir = \"src\"\n", true},
		{"[project]\nname = \"x\"\n", false},
		{pythonRootSrc + "[tool.pdm]\npackage-dir = \"lib\"\n", false},
	}
	places := []string{"src/", "src/", "src/", "src/alpha/", "src/alpha/", "src/beta/", "", "tests/", "src/alpha/sub/"}
	names := []string{"alpha", "beta", "gamma", "typing", "sub"}
	raws := []string{"alpha", "alpha.beta", "alpha.gamma", "alpha.sub.beta", "beta", "beta.gamma", "gamma", "typing", "sub",
		"delta", ".beta", ".gamma", "..beta", ".sub.gamma"}
	files := []string{"src/alpha/m.py", "src/alpha/sub/m.py", "src/m.py", "tests/m.py", "m.py"}
	var probes []pythonRootProbe
	exact := 0
	for seed := range 400 {
		r := rand.New(rand.NewPCG(uint64(seed), 124))
		manifest := manifests[r.IntN(len(manifests))]
		tree := map[string]string{"pyproject.toml": manifest.text, "src/alpha/__init__.py": ""}
		for range 2 + r.IntN(8) {
			name := places[r.IntN(len(places))] + names[r.IntN(len(names))]
			switch r.IntN(4) {
			case 0:
				tree[name+".py"] = ""
			case 1:
				tree[name+"/data.txt"] = ""
			default:
				tree[name+"/__init__.py"] = ""
			}
		}
		file := files[r.IntN(len(files))]
		if _, ok := tree["src/__init__.py"]; !ok && r.IntN(12) == 0 {
			tree["src/__init__.py"] = ""
		}
		tree[file] = ""
		base, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		for name, text := range tree {
			full := filepath.Join(base, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if r.IntN(3) == 0 {
			if err := os.MkdirAll(filepath.Join(base, "data"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../src", filepath.Join(base, "data", "link")); err != nil {
				t.Fatal(err)
			}
		}
		root, err := os.OpenRoot(base)
		if err != nil {
			t.Fatal(err)
		}
		var src strings.Builder
		for _, raw := range raws {
			if module := strings.TrimLeft(raw, "."); module != raw {
				fmt.Fprintf(&src, "from %s import X\n", raw)
			} else {
				fmt.Fprintf(&src, "import %s\n", raw)
			}
		}
		got := pythonRootRead(t, root.FS(), file, src.String())
		root.Close()
		_, initialized := tree["src/__init__.py"]
		roots := []string{"."}
		if manifest.declared && !initialized {
			roots = []string{"src", "."}
		}
		dirs := pythonRootDirs(t, base)
		for _, raw := range raws {
			probe := pythonRootProbes(base, dirs, roots, got, file, raw)
			if probe.Exact {
				exact++
			}
			probe.Label = filepath.Join(base, filepath.FromSlash(file))
			probes = append(probes, probe)
		}
	}
	if exact < 200 {
		t.Fatalf("too few imports with no stop to prove anything: %d", exact)
	}
	t.Logf("400 layouts, %d imports, %d with no stop", len(probes), exact)
	pythonRootAsk(t, python, probes)
}

// pythonRootNoManifest is the tree as a reader without the declaration sees it.
type pythonRootNoManifest struct{ fs.FS }

func (v pythonRootNoManifest) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, err := fs.ReadDir(v.FS, name)
	return slices.DeleteFunc(entries, func(e fs.DirEntry) bool { return e.Name() == "pyproject.toml" }), err
}

// pythonRootBare copies a checkout and gives every folder under src an empty
// initializer, so that the parent initializer check finds nothing to stop on.
func pythonRootBare(t *testing.T, view fs.FS) fs.FS {
	t.Helper()
	to := t.TempDir()
	if err := os.CopyFS(to, view); err != nil {
		t.Fatal(err)
	}
	err := filepath.WalkDir(filepath.Join(to, "src"), func(name string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || name == filepath.Join(to, "src") {
			return err
		}
		return os.WriteFile(filepath.Join(name, "__init__.py"), nil, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return os.DirFS(to)
}

// pythonRootRefusal names why the layout itself must keep one import
// unknown, or "" when nothing about the tree explains it.
func pythonRootRefusal(t *testing.T, tree fs.FS, file, raw string) string {
	t.Helper()
	has := func(name string) bool {
		_, err := fs.Stat(tree, name)
		return err == nil
	}
	supplies := func(name string) bool { return has(name) || has(name+".py") }
	module := strings.TrimLeft(raw, ".")
	if module != raw {
		return ""
	}
	parts := strings.Split(module, ".")
	own := path.Join("src", parts[0])
	for dir := path.Dir(file); dir != "."; dir = path.Dir(dir) {
		if has(path.Join(dir, "pyproject.toml")) {
			// The outer project's name, seen from a nested project whose own
			// src does not supply it. A nested project's own name never is.
			if supplies(own) && !supplies(path.Join(dir, "src", parts[0])) {
				return "outer-project-name"
			}
			return ""
		}
	}
	if !strings.HasPrefix(file, "src/") && supplies(own) && supplies(path.Join(path.Dir(file), parts[0])) {
		return "two-suppliers"
	}
	// A name below a module file has no file of its own.
	for i := 1; i < len(parts); i++ {
		parent := path.Join("src", path.Join(parts[:i]...))
		if has(parent+".py") && !has(parent) {
			return "below-a-module"
		}
	}
	return ""
}

// TestPythonDeclaredRootProjects reads three public projects. It needs a
// folder holding one checkout per name at its pin:
//
//	FATHOM_DEP_PYTHON_ROOT=<folder> go test ./pkg/lang/deps -run TestPythonDeclaredRootProjects -v
func TestPythonDeclaredRootProjects(t *testing.T) {
	folder := os.Getenv("FATHOM_DEP_PYTHON_ROOT")
	if folder == "" {
		t.Skip("set FATHOM_DEP_PYTHON_ROOT to the folder of pinned checkouts")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	pins := []struct{ name, commit string }{
		{"flask", "49943b5a94413a530761350f04e896f76e8d620e"}, // pallets/flask
		{"requests", "76dfda3dbbe33933fa68700320ad889a3b97aa6a"},
		{"black", "8a737e727ac5ab2f1d4cf5876720ed276dc8dc4b"},
	}
	freed, resolved, kept := 0, 0, 0
	for _, pin := range pins {
		base, err := filepath.EvalSymlinks(filepath.Join(folder, pin.name))
		if err != nil {
			t.Fatal(err)
		}
		head, err := exec.Command("git", "-C", base, "rev-parse", "HEAD").Output()
		if err != nil || strings.TrimSpace(string(head)) != pin.commit {
			t.Fatalf("%s is not at its pin: %v", pin.name, err)
		}
		listed, err := exec.Command("git", "-C", base, "ls-files", "-z", "--", "*.py").Output()
		if err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(filepath.Join(base, "src"))
		if err != nil {
			t.Fatal(err)
		}
		own := map[string]bool{}
		for _, e := range entries {
			own[strings.TrimSuffix(e.Name(), ".py")] = true
		}
		root, err := os.OpenRoot(base)
		if err != nil {
			t.Fatal(err)
		}
		defer root.Close()
		dirs := pythonRootDirs(t, base)
		bareTree := pythonRootBare(t, root.FS())
		var probes []pythonRootProbe
		was, now, outside := 0, 0, 0
		left := map[string]int{}
		for _, file := range strings.Split(strings.TrimSuffix(string(listed), "\x00"), "\x00") {
			src, err := fs.ReadFile(root.FS(), file)
			if err != nil {
				continue
			}
			got := pythonRootRead(t, root.FS(), file, string(src))
			before := pythonRootRead(t, pythonRootNoManifest{root.FS()}, file, string(src))
			bare := pythonRootRead(t, bareTree, file, string(src))
			raws := map[string]bool{}
			for _, e := range got.Edges {
				if e.Raw != "" {
					raws[e.Raw] = true
				}
			}
			for _, u := range got.Unknowns {
				if u.Code == deps.UnknownOutsideTree {
					raws[u.Raw] = true
					outside++
				}
			}
			for raw := range raws {
				probe := pythonRootProbes(base, dirs, []string{"src", "."}, got, file, raw)
				probes = append(probes, probe)
			}
			seen := map[string]bool{}
			for _, u := range before.Unknowns {
				module := strings.TrimLeft(u.Raw, ".")
				top, _, _ := strings.Cut(module, ".")
				mine := own[top] && module == u.Raw || module != u.Raw && strings.HasPrefix(file, "src/")
				key := fmt.Sprintf("%s:%d", u.Raw, u.Line)
				if u.Code != deps.UnknownMissingConfig || !mine || seen[key] {
					continue
				}
				seen[key] = true
				was++
				causes := pythonRootCauses(got, bare, u.Raw, top, u.Line)
				if len(causes) == 0 {
					now++
					continue
				}
				layout := false
				if i := slices.Index(causes, "other"); i >= 0 {
					layout = true
					if why := pythonRootRefusal(t, root.FS(), file, u.Raw); why != "" {
						causes[i] = why
					} else {
						t.Errorf("%s %s:%d: %s stops for another cause", pin.name, file, u.Line, u.Raw)
					}
				}
				left[strings.Join(causes, "+")]++
				if !layout {
					kept++
				}
			}
		}
		t.Logf("%s: %d imports probed, %d outside-tree, own imports reading missing-config %d, with no stop now %d, rest by cause %v",
			pin.name, len(probes), outside, was, now, left)
		pythonRootAsk(t, python, probes)
		freed, resolved = freed+was, resolved+now
	}
	if freed == 0 {
		t.Fatal("no own import read missing-config before")
	}
	t.Logf("share with no stop: %d of %d (%.3f)", resolved, freed, float64(resolved)/float64(freed))
	free := resolved + kept
	t.Logf("share with no layout stop: %d of %d (%.3f)", free, freed, float64(free)/float64(freed))
	if float64(free) < 0.80*float64(freed) {
		t.Errorf("%d of %d no longer stop for the layout, want at least 0.80", free, freed)
	}
}

// pythonRootCauses names the checks that still stop one import. bare is the
// same file read with every initializer emptied.
func pythonRootCauses(got, bare deps.FileDeps, raw, top string, line int) []string {
	cleared := !slices.ContainsFunc(bare.Unknowns, func(u deps.Unknown) bool {
		return u.Line == line && u.Raw == raw && u.Code == deps.UnknownMissingConfig
	})
	var out []string
	for _, u := range got.Unknowns {
		if u.Line != line || u.Raw != raw && u.Raw != "***" && (u.Code != deps.UnknownOutsideTree || u.Raw != top) {
			continue
		}
		switch {
		// A from-list unknown carries a redacted operand.
		case u.Raw == "***" && u.Code == deps.UnknownDynamicImport:
			out = append(out, "from-list")
		case u.Raw == raw && u.Code == deps.UnknownMissingConfig && cleared:
			out = append(out, "parent-initializer")
		default:
			out = append(out, "other")
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
