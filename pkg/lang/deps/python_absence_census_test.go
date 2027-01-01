package deps

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// LX-62 census (C2, C3, C4, R3, R9). Opt-in: it needs the three pinned
// deps-python subjects checked out outside the repository.
//
//	FATHOM_DEP_PYTHON_ABSENCE=<dir holding one clean checkout per subject name>
//	FATHOM_DEP_PYTHON_ABSENCE_PYTHON=<interpreter for the C4 estimate> (optional)
//
// The census reads each subject's tracked regular .py files with the shipped
// reader over the product view (os.OpenRoot, so untracked and ignored entries
// count), then applies a reference form of the note's predicate that does not
// call the reader's absence code. It counts records and closures; it grades
// nothing natively.

// censusAbsenceSuffixes is L as last suffixes: every all_suffixes() entry of
// the measured Linux and Darwin interpreters ends in .py, .pyc or .so, plus .pyd, .pyw
// and .fwork. censusAbsenceArchives are the archive files that refuse every
// name whatever their stem (Round 2).
var censusAbsenceSuffixes = map[string]bool{".py": true, ".pyc": true, ".so": true,
	".pyd": true, ".pyw": true, ".fwork": true}

var censusAbsenceArchives = map[string]bool{".zip": true, ".egg": true, ".whl": true, ".pyz": true, ".pyzw": true}

type censusAbsenceView struct {
	global       map[string]int                 // form -> entries
	stems        map[string]map[string][]string // folded stem -> form -> entry paths
	pkgDir       map[string]map[string][]string // directory -> folded stem -> forms (E7 local)
	nonASCIIDirs map[string]bool
}

func censusAbsenceWalk(t *testing.T, view fs.FS) censusAbsenceView {
	t.Helper()
	v := censusAbsenceView{global: map[string]int{}, stems: map[string]map[string][]string{},
		pkgDir: map[string]map[string][]string{}, nonASCIIDirs: map[string]bool{}}
	const limit = 32 * maxPackageEntries
	seen := 0
	dirs := []string{"."}
	for len(dirs) != 0 {
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		entries, err := fs.ReadDir(view, dir)
		if err != nil {
			v.global["unreadable"]++
			continue
		}
		seen += len(entries)
		if seen > limit {
			v.global["read-limit"]++
			return v
		}
		local := map[string][]string{}
		v.pkgDir[dir] = local
		for _, entry := range entries {
			name := entry.Name()
			full := path.Join(dir, name)
			if dir == "." && name == ".git" && entry.IsDir() {
				continue // the view root's own VCS metadata: not walked
			}
			if !validTreePath(full) {
				v.global["skipped"]++
				continue
			}
			if strings.EqualFold(name, ".git") {
				v.global["gitlink"]++
			}
			typ := entry.Type()
			if _, err := entry.Info(); err != nil {
				v.global["unreadable"]++
			}
			stem, _, _ := strings.Cut(name, ".")
			if !pythonASCII(stem) {
				v.global["nonascii"]++
				v.nonASCIIDirs[dir] = true
			}
			if strings.EqualFold(path.Ext(name), ".pth") {
				v.global["pth"]++
			}
			ext := strings.ToLower(path.Ext(name))
			if !typ.IsDir() && typ&fs.ModeSymlink == 0 && censusAbsenceArchives[ext] {
				v.global["archive"+ext]++
			}
			if dir == "." && !typ.IsDir() && strings.EqualFold(stem, "__init__") && censusAbsenceSuffixes[ext] {
				v.global["root-init"]++
			}
			form := ""
			switch {
			case typ&fs.ModeSymlink != 0:
				v.global["symlink"]++
				form = "symlink"
			case typ.IsDir():
				form = "dir"
				dirs = append(dirs, full)
			case censusAbsenceSuffixes[strings.ToLower(path.Ext(name))]:
				form = "suffix" + strings.ToLower(path.Ext(name))
			}
			if form == "" || stem == "" {
				continue
			}
			key := strings.ToLower(stem)
			if stem != key && !pythonASCII(stem) {
				continue
			}
			if v.stems[key] == nil {
				v.stems[key] = map[string][]string{}
			}
			v.stems[key][form] = append(v.stems[key][form], full)
			local[key] = append(local[key], form)
		}
	}
	return v
}

// blockers returns the forms that block n, with case variants marked.
func (v censusAbsenceView) blockers(n string) []string {
	var out []string
	for form := range v.global {
		out = append(out, "global:"+form)
	}
	for form, paths := range v.stems[strings.ToLower(n)] {
		exact := false
		for _, p := range paths {
			stem, _, _ := strings.Cut(path.Base(p), ".")
			exact = exact || stem == n
		}
		if !exact {
			form = "case:" + form
		}
		out = append(out, form)
	}
	slices.Sort(out)
	return out
}

func censusAbsenceE1(raw string) (string, bool) {
	if raw == "" || strings.HasPrefix(raw, ".") || raw == "***" {
		return "", false
	}
	n, _, _ := strings.Cut(raw, ".")
	return n, pythonIdentifier(n) && !pythonReservedDeclaration(n) && n != "__main__" && n != "__mp_main__"
}

type censusSite struct {
	file, module, member string
	line                 int
	class                string
	pkg                  string
}

// censusFromSites classifies every from-list site the reader can gap at
// resolve time, with the reader's own binding helpers.
func censusFromSites(ctx context.Context, t *testing.T, repo repositoryFS, v censusAbsenceView, file string, src []byte) []censusSite {
	importer, err := pythonImports()
	if err != nil {
		t.Fatal(err)
	}
	specs, err := importer.ExtractImports(file, src)
	if err != nil {
		return nil
	}
	p := pythonPaths{repo: repo, directories: map[string]pythonDirectory{}, declarations: map[string]map[string]bool{}}
	var out []censusSite
	for _, spec := range specs {
		raw := pythonCleanModule(spec.Module)
		member := spec.ExportedName
		if spec.Kind != extractor.ImportNamed || member == "" || raw == "" {
			continue
		}
		site := censusSite{file: file, module: raw, member: member, line: spec.Line}
		module := strings.TrimLeft(raw, ".")
		if len(module) != len(raw) {
			// Relative: the gap fires when the leaf binding names a package.
			dir := path.Dir(file)
			ok := true
			for depth := 0; depth < len(raw)-len(module); depth++ {
				if dir == "." {
					ok = false
					break
				}
				if depth+1 < len(raw)-len(module) {
					dir = path.Dir(dir)
				}
			}
			if !ok {
				continue
			}
			if b := p.lookup(dir, module); b.pkg != "" {
				site.class, site.pkg = "relative", b.pkg
				out = append(out, site)
			}
			continue
		}
		root := p.lookup(".", module)
		var pkgs []string
		if root.pkg != "" {
			pkgs = append(pkgs, root.pkg)
		}
		multiple := false
		var alternates []string
		if src := p.directory(".").entries["src"]; path.Dir(file) != "src" && src != nil && (src.IsDir() || pythonSymlink(src)) {
			alternates = append(alternates, "src")
		}
		if path.Dir(file) != "." {
			alternates = append(alternates, path.Dir(file))
		}
		for _, alt := range alternates {
			c := p.lookup(alt, module)
			if c.found || len(c.edges) != 0 {
				multiple = true
				if c.pkg != "" {
					pkgs = append(pkgs, c.pkg)
				}
			}
		}
		if len(pkgs) == 0 {
			continue // no package binding: no from-list gap from this site
		}
		site.pkg = pkgs[0]
		switch {
		case multiple || root.pkg == "":
			site.class = "multiple-roots"
		case !pythonIdentifier(member) || pythonReservedDeclaration(member):
			site.class = "reserved"
		case root.gap || root.incomplete:
			if regular, _ := p.initializer(root.pkg, false); !regular {
				site.class = "namespace"
			} else {
				site.class = "binding-gap"
			}
		default:
			regular, gap := p.initializer(root.pkg, true)
			switch {
			case !regular:
				site.class = "namespace"
			case gap:
				site.class = "path-token"
			case !p.directory(root.pkg).complete:
				site.class = "incomplete-dir"
			case v.nonASCIIDirs[root.pkg] || len(v.pkgDir[root.pkg][strings.ToLower(member)]) != 0:
				site.class = "child-blocked"
			default:
				site.class = "decided"
			}
		}
		// A declared site the reader proves takes the attribution path, not
		// this gap. Mark it so the record match below keeps it apart.
		if site.class == "decided" && root.found && len(root.edges) == 1 && root.edges[0] != file &&
			pythonIdentifier(spec.LocalName) && !pythonReservedDeclaration(spec.LocalName) &&
			p.provesFromList(ctx, root.pkg, member) {
			site.class = "declared"
		}
		out = append(out, site)
	}
	return out
}

type censusPin struct {
	Subjects []struct {
		Name, Commit string
	}
}

// LP2-90 can also emit outside-tree. Classify only a regular package
// with one exact sibling, no competing roots and no sign of a script.
// This is still a blocked name for the independent LX-62 count.
func (v censusAbsenceView) standardSibling(view fs.FS, file string, src []byte, name string) bool {
	dir := path.Dir(file)
	if dir == "." || !pythonStandardModule(name) || len(v.pkgDir["."]["src"]) != 0 ||
		path.Base(file) == "__main__.py" || bytes.HasPrefix(src, []byte("#!")) || bytes.Contains(src, []byte("__main__")) {
		return false
	}
	if !slices.Equal(v.blockers(name), []string{"suffix.py"}) ||
		!slices.Equal(v.stems[strings.ToLower(name)]["suffix.py"], []string{path.Join(dir, name+".py")}) {
		return false
	}
	init, err := fs.Stat(view, path.Join(dir, "__init__.py"))
	return err == nil && init.Mode().IsRegular()
}

func TestPythonAbsenceCensusSibling(t *testing.T) {
	for _, tc := range []struct {
		name, module, src, extra string
		want                     bool
	}{
		{"package", "types", "import types", "", true},
		{"third party", "mylib", "import mylib", "", false},
		{"script", "types", "#!/usr/bin/python\nimport types", "", false},
		{"main guard", "types", "import types\nif __name__ == '__main__': pass", "", false},
		{"other root", "types", "import types", "types.py", false},
		{"src", "types", "import types", "src/app.py", false},
		{"global blocker", "types", "import types", "install.pth", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := fstest.MapFS{"pkg/__init__.py": {}, "pkg/" + tc.module + ".py": {}}
			if tc.extra != "" {
				view[tc.extra] = &fstest.MapFile{}
			}
			v := censusAbsenceWalk(t, view)
			if got := v.standardSibling(view, "pkg/app.py", []byte(tc.src), tc.module); got != tc.want {
				t.Errorf("standardSibling = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestPythonAbsenceCensus(t *testing.T) {
	root := os.Getenv("FATHOM_DEP_PYTHON_ABSENCE")
	if root == "" {
		t.Skip("set FATHOM_DEP_PYTHON_ABSENCE to the directory of pinned deps-python checkouts")
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "calibration", "oracles", "deps-python", "pins.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pins censusPin
	if err := json.Unmarshal(data, &pins); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	type totals struct {
		files, missing, outside, e1, decided, fromRecords, fromDecided, dynamic int
		closures, baseComplete, c2Complete, c3Complete, bothComplete            int
		sites                                                                   map[string]int
		cost                                                                    map[string]int
		over                                                                    map[string]int
		r9                                                                      int
	}
	var grand totals
	grand.sites, grand.cost, grand.over = map[string]int{}, map[string]int{}, map[string]int{}
	decidedNames := map[string]bool{}
	for _, subject := range pins.Subjects {
		dir := filepath.Join(root, subject.Name)
		head, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
		if err != nil || strings.TrimSpace(string(head)) != subject.Commit {
			t.Fatalf("%s: checkout is not at the pin: %v %q", subject.Name, err, head)
		}
		listed, err := exec.Command("git", "-C", dir, "ls-files", "-s", "-z", "--", "*.py").Output()
		if err != nil {
			t.Fatal(err)
		}
		var inputs []Input
		for _, rec := range strings.Split(string(listed), "\x00") {
			meta, name, ok := strings.Cut(rec, "\t")
			if ok && strings.HasPrefix(meta, "100") {
				inputs = append(inputs, Input{Path: name})
			}
		}
		osRoot, err := os.OpenRoot(dir)
		if err != nil {
			t.Fatal(err)
		}
		view := osRoot.FS()
		files, err := reader.ReadFiles(ctx, view, inputs)
		if err != nil {
			t.Fatalf("%s: %v", subject.Name, err)
		}
		absence := censusAbsenceWalk(t, view)
		blockedRecords := map[string][]string{}
		repo := repositoryFS{view: view}
		var s totals
		s.sites, s.cost = map[string]int{}, map[string]int{}
		// Per file: undecided C2 records, undecided C3 records, other stoppers.
		type fileState struct{ c2Left, c2Dec, c3Left, c3Dec, other int }
		state := map[string]fileState{}
		edges := map[string][]string{}
		for _, f := range files {
			s.files++
			st := fileState{}
			for _, e := range f.Edges {
				if e.Resolution == ResolvedFile {
					edges[f.Path] = append(edges[f.Path], e.To)
				}
			}
			src, code := readSource(repo, f.Path)
			if code != "" {
				t.Fatalf("%s: unreadable %s", subject.Name, f.Path)
			}
			sites := censusFromSites(ctx, t, repo, absence, f.Path, src)
			byLine := map[int][]censusSite{}
			for _, site := range sites {
				byLine[site.line] = append(byLine[site.line], site)
			}
			for _, u := range f.Unknowns {
				switch {
				case u.Code == UnknownMissingConfig || u.Code == UnknownOutsideTree:
					if u.Code == UnknownOutsideTree {
						s.outside++
					} else {
						s.missing++
					}
					n, ok := censusAbsenceE1(u.Raw)
					if u.Code == UnknownOutsideTree && (!ok || len(absence.blockers(n)) != 0) {
						if ok && absence.standardSibling(view, f.Path, src, n) {
							t.Logf("%s: %s:%d LP2-90 standard sibling %q remains blocked for C2", subject.Name, f.Path, u.Line, n)
						} else {
							t.Errorf("%s: %s:%d reads outside-tree but the reference predicate blocks %q", subject.Name, f.Path, u.Line, u.Raw)
						}
					}
					if !ok {
						st.c2Left++
						continue
					}
					s.e1++
					blocked := absence.blockers(n)
					if len(blocked) == 0 {
						s.decided++
						decidedNames[n] = true
						st.c2Dec++
						continue
					}
					blockedRecords[n] = append(blockedRecords[n], strings.Join(blocked, "+"))
					if len(blocked) == 1 {
						s.cost[blocked[0]]++
					}
					st.c2Left++
				case u.Code == UnknownDynamicImport && u.Raw == "***":
					s.fromRecords++
					s.dynamic++
					line := byLine[u.Line]
					ok := len(line) != 0
					for _, site := range line {
						s.sites[site.class]++
						ok = ok && site.class == "decided"
					}
					if len(line) == 0 {
						s.sites["star-or-unmatched"]++
					}
					if ok && !censusStarAt(src, u.Line) {
						s.fromDecided++
						st.c3Dec++
						for _, site := range line {
							if init, code := readSource(repo, path.Join(site.pkg, "__init__.py")); code == "" &&
								(strings.Contains(string(init), "vars") || strings.Contains(string(init), "__dict__")) {
								s.r9++
								break
							}
						}
						continue
					}
					st.c3Left++
				default:
					if u.Code == UnknownDynamicImport {
						s.dynamic++
					}
					st.other++
				}
			}
			state[f.Path] = st
		}
		// Forward closures over file edges inside the selection.
		for _, f := range files {
			s.closures++
			reached := map[string]bool{f.Path: true}
			queue := []string{f.Path}
			for len(queue) != 0 {
				cur := queue[0]
				queue = queue[1:]
				for _, to := range edges[cur] {
					if !reached[to] {
						reached[to] = true
						queue = append(queue, to)
					}
				}
			}
			base, c2, c3, both := true, true, true, true
			for file := range reached {
				st, ok := state[file]
				if !ok {
					base, c2, c3, both = false, false, false, false
					break
				}
				base = base && fileComplete(files, file)
				c2 = c2 && st.other == 0 && st.c2Left == 0 && st.c3Left+st.c3Dec == 0
				c3 = c3 && st.other == 0 && st.c2Left+st.c2Dec == 0 && st.c3Left == 0
				both = both && st.other == 0 && st.c2Left == 0 && st.c3Left == 0
			}
			if base {
				s.baseComplete++
			}
			if c2 {
				s.c2Complete++
			}
			if c3 {
				s.c3Complete++
			}
			if both {
				s.bothComplete++
			}
		}
		t.Logf("%s: files=%d missing-config=%d outside-tree=%d E1=%d decided=%d from-list-records=%d E7-decided=%d dynamic-import=%d closures=%d base=%d c2=%d c3=%d both=%d r9=%d global=%v",
			subject.Name, s.files, s.missing, s.outside, s.e1, s.decided, s.fromRecords, s.fromDecided, s.dynamic,
			s.closures, s.baseComplete, s.c2Complete, s.c3Complete, s.bothComplete, s.r9, absence.global)
		t.Logf("%s: E7 site classes %v", subject.Name, s.sites)
		t.Logf("%s: single-form blocker cost %v", subject.Name, s.cost)
		if py := os.Getenv("FATHOM_DEP_PYTHON_ABSENCE_PYTHON"); py != "" {
			found := censusNativeFound(t, py, dir, slices.Sorted(maps.Keys(absence.pkgDir)), slices.Sorted(maps.Keys(blockedRecords)))
			over := map[string]int{}
			for n, forms := range blockedRecords {
				if !found[n] {
					for _, form := range forms {
						over[form]++
						grand.over[form]++
					}
				}
			}
			t.Logf("%s: blocked records with no native spec in any view directory (R3 over-blocking) %v", subject.Name, over)
		}
		grand.files += s.files
		grand.missing += s.missing
		grand.outside += s.outside
		grand.e1 += s.e1
		grand.decided += s.decided
		grand.fromRecords += s.fromRecords
		grand.fromDecided += s.fromDecided
		grand.dynamic += s.dynamic
		grand.closures += s.closures
		grand.baseComplete += s.baseComplete
		grand.c2Complete += s.c2Complete
		grand.c3Complete += s.c3Complete
		grand.bothComplete += s.bothComplete
		grand.r9 += s.r9
		for k, n := range s.sites {
			grand.sites[k] += n
		}
		for k, n := range s.cost {
			grand.cost[k] += n
		}
		osRoot.Close()
	}
	population := grand.missing + grand.outside
	t.Logf("TOTAL: files=%d missing-config=%d outside-tree=%d population=%d E1=%d decided=%d floor=%d from-list-records=%d E7-decided=%d floor=%d dynamic-import=%d",
		grand.files, grand.missing, grand.outside, population, grand.e1, grand.decided, (population*20+99)/100,
		grand.fromRecords, grand.fromDecided, (grand.fromRecords*20+99)/100, grand.dynamic)
	t.Logf("TOTAL closures=%d tree-complete base=%d with-C2=%d with-C3=%d with-both=%d", grand.closures,
		grand.baseComplete, grand.c2Complete, grand.c3Complete, grand.bothComplete)
	t.Logf("TOTAL E7 site classes %v", grand.sites)
	t.Logf("TOTAL single-form blocker cost (R3) %v", grand.cost)
	t.Logf("TOTAL R3 over-blocking (blocked, no native spec in any view directory) %v", grand.over)
	t.Logf("TOTAL R9 E7-decided records whose __init__ holds vars or __dict__: %d", grand.r9)
	names := slices.Sorted(maps.Keys(decidedNames))
	t.Logf("TOTAL distinct decided names=%d", len(names))
	if py := os.Getenv("FATHOM_DEP_PYTHON_ABSENCE_PYTHON"); py != "" {
		out, err := exec.Command(py, "-I", "-c", "import sys; print(sys.version.split()[0]); print('\\n'.join(sorted(sys.stdlib_module_names)))").Output()
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		std := map[string]bool{}
		for _, l := range lines[1:] {
			std[l] = true
		}
		in := 0
		for _, n := range names {
			if std[n] {
				in++
			}
		}
		t.Logf("C4 estimate (sys.stdlib_module_names of CPython %s): %d of %d distinct decided names", lines[0], in, len(names))
		fmt.Fprintln(os.Stderr, "decided names:", strings.Join(names, " "))
	}
}

func fileComplete(files []FileDeps, name string) bool {
	for _, f := range files {
		if f.Path == name {
			return f.Complete
		}
	}
	return false
}

func censusStarAt(src []byte, line int) bool {
	lines := strings.Split(string(src), "\n")
	if line < 1 || line > len(lines) {
		return false
	}
	l := lines[line-1]
	return strings.HasPrefix(strings.TrimSpace(l), "from ") && strings.Contains(l, "import *")
}

// censusNativeFound asks PathFinder, per view directory, whether it finds a
// spec for each name. It imports nothing from the subject.
func censusNativeFound(t *testing.T, py, root string, dirs, names []string) map[string]bool {
	t.Helper()
	abs := make([]string, len(dirs))
	for i, d := range dirs {
		abs[i] = filepath.Join(root, filepath.FromSlash(d))
	}
	in, _ := json.Marshal(map[string][]string{"dirs": abs, "names": names})
	cmd := exec.Command(py, "-I", "-c", `import json, sys
from importlib.machinery import PathFinder
q = json.load(sys.stdin)
print(json.dumps(sorted(n for n in q["names"] if any(PathFinder.find_spec(n, [d]) is not None for d in q["dirs"]))))`)
	cmd.Stdin = strings.NewReader(string(in))
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	if err := json.Unmarshal(out, &found); err != nil {
		t.Fatal(err)
	}
	set := map[string]bool{}
	for _, n := range found {
		set[n] = true
	}
	return set
}
