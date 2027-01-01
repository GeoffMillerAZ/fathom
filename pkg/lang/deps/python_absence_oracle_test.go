package deps

import (
	"archive/zip"
	"bytes"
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
)

// LX-62 bars B3, B4 and the fixture half of B6.
//
// The native halves are opt-in. They run each interpreter named in
//
//	FATHOM_DEP_PYTHON_ABSENCE_ORACLES=<interpreter>[:<interpreter>...]
//
// and import nothing from a view: PathFinder.find_spec only lists
// directories, and all_suffixes() reads the interpreter's own tables.

// pythonAbsenceMeasuredSuffixes are the all_suffixes() lists this lane ran
// on Linux x86-64 and Darwin arm64. See the LX-62 reading for build identities.
var pythonAbsenceMeasuredSuffixes = map[string][]string{
	"linux 3.11.18":  {".py", ".pyc", ".cpython-311-x86_64-linux-gnu.so", ".abi3.so", ".so"},
	"linux 3.12.13":  {".py", ".pyc", ".cpython-312-x86_64-linux-gnu.so", ".abi3.so", ".so"},
	"linux 3.13.18":  {".py", ".pyc", ".cpython-313-x86_64-linux-gnu.so", ".abi3.so", ".so"},
	"linux 3.14.6":   {".py", ".pyc", ".cpython-314-x86_64-linux-gnu.so", ".abi3.so", ".so"},
	"darwin 3.11.18": {".py", ".pyc", ".cpython-311-darwin.so", ".abi3.so", ".so"},
	"darwin 3.12.13": {".py", ".pyc", ".cpython-312-darwin.so", ".abi3.so", ".so"},
	"darwin 3.13.18": {".py", ".pyc", ".cpython-313-darwin.so", ".abi3.so", ".so"},
	"darwin 3.14.6":  {".py", ".pyc", ".cpython-314-darwin.so", ".abi3.so", ".so"},
}

func pythonAbsenceSuffixMissing(list []string) []string {
	var missing []string
	for _, suffix := range list {
		if !pythonAbsenceSuffixes[strings.ToLower(path.Ext("n"+suffix))] {
			missing = append(missing, suffix)
		}
	}
	return missing
}

// B4: L holds the last suffix of every measured all_suffixes() entry.
func TestPythonAbsenceSuffixSuperset(t *testing.T) {
	// B4 calls for both platforms at each version. A subset alone passes
	// the suffix membership check even when a platform is missing.
	for _, platform := range []string{"linux", "darwin"} {
		for _, version := range []string{"3.11.18", "3.12.13", "3.13.18", "3.14.6"} {
			name := platform + " " + version
			if len(pythonAbsenceMeasuredSuffixes[name]) == 0 {
				t.Errorf("B4: missing all_suffixes() for %s", name)
			}
		}
	}
	for name, list := range pythonAbsenceMeasuredSuffixes {
		if missing := pythonAbsenceSuffixMissing(list); len(missing) != 0 {
			t.Errorf("%s: L lacks %v", name, missing)
		}
	}
	for _, py := range pythonAbsenceOracles(t) {
		out, err := exec.Command(py, "-I", "-c",
			"import json, sys, importlib.machinery as m; print(json.dumps([sys.platform + ' ' + sys.version.split()[0]] + m.all_suffixes()))").Output()
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		if err := json.Unmarshal(out, &got); err != nil || len(got) < 2 {
			t.Fatalf("%s: %q %v", py, out, err)
		}
		if missing := pythonAbsenceSuffixMissing(got[1:]); len(missing) != 0 {
			t.Errorf("%s: L lacks %v", got[0], missing)
		}
		if want, ok := pythonAbsenceMeasuredSuffixes[got[0]]; ok && !slices.Equal(want, got[1:]) {
			t.Errorf("%s: recorded list %v, interpreter gives %v", got[0], want, got[1:])
		}
		t.Logf("B4 %s: %d suffixes, all in L", got[0], len(got)-1)
	}
}

func pythonAbsenceOracles(t *testing.T) []string {
	list := os.Getenv("FATHOM_DEP_PYTHON_ABSENCE_ORACLES")
	if list == "" {
		return nil
	}
	return filepath.SplitList(list)
}

type pythonAbsenceProbe struct {
	View  int      `json:"view"`
	Name  string   `json:"name"`
	Dirs  []string `json:"dirs"`
	Claim bool     `json:"claim"`
}

// B3: at least 10,000 generated views (fixed seed, depth up to 4, case
// variants) and at least 1,000 where Outside(N) holds. In none of those does
// PathFinder.find_spec(N, [entry]) find a spec for any directory or archive
// file of the view. Archives hold a module under a name the archive's stem
// does not carry, as a sys.path entry would serve it.
func TestPythonAbsenceProperty(t *testing.T) {
	oracles := pythonAbsenceOracles(t)
	if len(oracles) == 0 {
		t.Skip("set FATHOM_DEP_PYTHON_ABSENCE_ORACLES to grade generated views against PathFinder")
	}
	const views, minimumOutside = 10000, 1000
	rng := rand.New(rand.NewPCG(62, 396))
	names := []string{"alpha", "beta", "gamma", "delta"}
	wanted := append(slices.Clone(names), "omega")
	dirs := []string{"pkg", "src", "lib", "docs", "Alpha", "beta.d", "x"}
	suffixes := []string{".py", ".pyc", ".so", ".cpython-313-x86_64-linux-gnu.so", ".abi3.so", ".pyd", ".fwork",
		".zip", ".egg", ".whl", ".pyi", ".pyw", ".txt", ".md", "", ".py.bak", ".PY"}
	variant := func(name string) string {
		switch r := rng.IntN(10); {
		case r < 6:
			return name
		case r < 8:
			return strings.ToUpper(name[:1]) + name[1:]
		case r < 9:
			return strings.ToUpper(name)
		default:
			b := []byte(name)
			b[len(b)-1] -= 'a' - 'A'
			return string(b)
		}
	}
	root := t.TempDir()
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var probes []pythonAbsenceProbe
	outside := 0
	for v := 0; v < views; v++ {
		dir := filepath.Join(root, fmt.Sprintf("v%05d", v))
		n := wanted[rng.IntN(len(wanted))]
		write := func(rel string, mode string) {
			full := filepath.Join(dir, filepath.FromSlash(rel))
			if rel == "main.py" || os.MkdirAll(filepath.Dir(full), 0o755) != nil {
				return
			}
			if _, err := os.Lstat(full); err == nil {
				return
			}
			switch {
			case strings.HasPrefix(mode, "zip:"):
				var buf bytes.Buffer
				zw := zip.NewWriter(&buf)
				if w, err := zw.Create(strings.TrimPrefix(mode, "zip:")); err == nil {
					_, _ = w.Write([]byte("x = 1\n"))
				}
				_ = zw.Close()
				_ = os.WriteFile(full, buf.Bytes(), 0o644)
			case mode == "dir":
				_ = os.MkdirAll(full, 0o755)
			case mode == "link":
				_ = os.Symlink("elsewhere", full)
			default:
				_ = os.WriteFile(full, nil, 0o644)
			}
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "main.py"), []byte("import "+n+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		for k := rng.IntN(10); k > 0; k-- {
			parent := ""
			for depth := rng.IntN(4); depth > 0; depth-- {
				parent = path.Join(parent, dirs[rng.IntN(len(dirs))])
			}
			leaf := variant(names[rng.IntN(len(names))])
			if rng.IntN(5) == 0 {
				leaf = "misc"
			}
			switch r := rng.IntN(100); {
			case r < 2:
				write(path.Join(parent, "extra.pth"), "file")
			case r < 4:
				write(path.Join(parent, leaf), "link")
			case r < 6:
				write(path.Join(parent, "café.txt"), "file")
			case r < 7:
				write(path.Join(parent, ".git"), "file")
			case r < 9:
				archives := []string{"lib.zip", "vendor.whl", "dist.egg", "app.pyz", "app.pyzw", "LIB.ZIP"}
				member := leaf + ".py"
				if rng.IntN(2) == 0 {
					member = leaf + "/__init__.py"
				}
				write(path.Join(parent, archives[rng.IntN(len(archives))]), "zip:"+member)
			case r < 22:
				write(path.Join(parent, leaf), "dir")
			case r < 27:
				write(path.Join(parent, leaf, "__init__.py"), "file")
			default:
				write(path.Join(parent, leaf+suffixes[rng.IntN(len(suffixes))]), "file")
			}
		}
		view, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		got, err := reader.ReadFile(context.Background(), view.FS(), Input{Path: "main.py"}, []byte("import "+n+"\n"))
		view.Close()
		if err != nil {
			t.Fatal(err)
		}
		claim := slices.ContainsFunc(got.Unknowns, func(u Unknown) bool { return u.Code == UnknownOutsideTree })
		if claim {
			outside++
		}
		probe := pythonAbsenceProbe{View: v, Name: n, Claim: claim}
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err == nil && (d.IsDir() || d.Type().IsRegular() && pythonAbsenceArchives[strings.ToLower(path.Ext(p))]) {
				probe.Dirs = append(probe.Dirs, p)
			}
			return nil
		})
		probes = append(probes, probe)
	}
	if outside < minimumOutside {
		t.Fatalf("B3 needs at least %d views where Outside(N) holds, generated %d", minimumOutside, outside)
	}
	input, err := json.Marshal(probes)
	if err != nil {
		t.Fatal(err)
	}
	const script = `import json, sys
from importlib.machinery import PathFinder
probes = json.load(sys.stdin)
bad, unclaimed_free = [], 0
for p in probes:
    found = [d for d in p["dirs"] if PathFinder.find_spec(p["name"], [d]) is not None]
    if p["claim"] and found:
        bad.append([p["view"], p["name"], found[0]])
    if not p["claim"] and not found:
        unclaimed_free += 1
print(json.dumps({"version": sys.platform + " " + sys.version.split()[0], "bad": bad, "unclaimed_free": unclaimed_free}))`
	for _, py := range oracles {
		cmd := exec.Command(py, "-I", "-c", script)
		cmd.Stdin = strings.NewReader(string(input))
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: %v", py, err)
		}
		var verdict struct {
			Version       string
			Bad           [][]any
			UnclaimedFree int `json:"unclaimed_free"`
		}
		if err := json.Unmarshal(out, &verdict); err != nil {
			t.Fatal(err)
		}
		t.Logf("B3 %s: %d views, %d claim Outside(N), %d contradicted; %d unclaimed views with no native spec",
			verdict.Version, views, outside, len(verdict.Bad), verdict.UnclaimedFree)
		for _, bad := range verdict.Bad {
			t.Errorf("B3 %s: view %v claims %v outside, PathFinder finds it in %v", verdict.Version, bad[0], bad[1], bad[2])
		}
	}
}

// B6 fixture half. E7 is not built (its C3 count is a ceiling), so every
// refusal form must keep the from-list gap; these fixtures pin that.
func TestPythonAbsenceFromListRefusals(t *testing.T) {
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	pkg := func(extra fstest.MapFS) fstest.MapFS {
		view := fstest.MapFS{"main.py": {}, "pkg/__init__.py": {}}
		for k, v := range extra {
			view[k] = v
		}
		return view
	}
	fixtures := []struct {
		form string
		view fstest.MapFS
	}{
		{"namespace", fstest.MapFS{"main.py": {}, "pkg/other.py": {}}},
		{"namespace", fstest.MapFS{"main.py": {}, "pkg/sub/x.py": {}}},
		{"namespace", fstest.MapFS{"main.py": {}, "pkg/README": {}}},
		{"path token", fstest.MapFS{"main.py": {}, "pkg/__init__.py": {Data: []byte("__path__.append(\"vendor\")\n")}, "vendor/name.py": {}}},
		{"path token", fstest.MapFS{"main.py": {}, "pkg/__init__.py": {Data: []byte("from pkgutil import extend_path\n__path__ = extend_path(__path__, __name__)\n")}}},
		{"path token", fstest.MapFS{"main.py": {}, "pkg/__init__.py": {Data: []byte("import sys\n")}}},
		{"case variant", pkg(fstest.MapFS{"pkg/Name.py": {}})},
		{"case variant", pkg(fstest.MapFS{"pkg/NAME/__init__.py": {}})},
		{"case variant", pkg(fstest.MapFS{"pkg/nAme.so": {}})},
		{"incomplete directory", pkg(fstest.MapFS{"pkg/café.py": {}})},
		{"incomplete directory", pkg(fstest.MapFS{"pkg/link": {Mode: fs.ModeSymlink}})},
		{"incomplete directory", pkg(fstest.MapFS{"pkg/bad\x01.py": {}})},
		{"multiple roots", fstest.MapFS{"main.py": {}, "pkg/__init__.py": {}, "src/pkg/__init__.py": {}}},
		{"multiple roots", fstest.MapFS{"main.py": {}, "pkg/__init__.py": {}, "src/pkg.py": {}}},
		{"multiple roots", fstest.MapFS{"main.py": {}, "pkg/__init__.py": {}, "src/pkg/__init__.py": {}, "src/pkg/name.py": {}}},
	}
	for _, suffix := range []string{".py", ".pyc", ".so", ".pyd", ".pyw", ".fwork", ".zip", ".egg", ".whl"} {
		fixtures = append(fixtures, struct {
			form string
			view fstest.MapFS
		}{"child " + suffix, pkg(fstest.MapFS{"pkg/name" + suffix: {}})})
	}
	fixtures = append(fixtures, struct {
		form string
		view fstest.MapFS
	}{"child dir", pkg(fstest.MapFS{"pkg/name": {Mode: fs.ModeDir}})}, struct {
		form string
		view fstest.MapFS
	}{"child symlink", pkg(fstest.MapFS{"pkg/name": {Mode: fs.ModeSymlink}})})
	for _, f := range fixtures {
		got, err := reader.ReadFile(context.Background(), f.view, Input{Path: "main.py"}, []byte("from pkg import name\n"))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(got.Unknowns, func(u Unknown) bool {
			return u.Code == UnknownDynamicImport || u.Code == UnknownMissingConfig
		}) || got.Complete {
			t.Errorf("%s: refusal lost its gap: %+v", f.form, got.Unknowns)
		}
	}
	// The vendor fixture keeps the from-list gap itself, not only another code.
	got, err := reader.ReadFile(context.Background(), fixtures[3].view, Input{Path: "main.py"}, []byte("from pkg import name\n"))
	if err != nil || !slices.ContainsFunc(got.Unknowns, func(u Unknown) bool { return u.Code == UnknownDynamicImport }) {
		t.Fatalf("__path__.append(\"vendor\") must refuse: %+v %v", got.Unknowns, err)
	}
}
