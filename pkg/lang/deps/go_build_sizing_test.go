package deps_test

import (
	"encoding/json"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"go/version"
	"io/fs"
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

// Keep the tag comparison independent of test-file selection and catch an
// ignored -tags argument even when the development corpus is unavailable.
func TestGoBuildSizingControl(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	root := t.TempDir()
	for name, body := range map[string]string{
		"go.mod":       "module example.org/m\ngo 1.26\n",
		"base.go":      "package m\n",
		"base_test.go": "package m\n",
		"custom.go":    "//go:build fast\n\npackage m\n",
		"a_windows.go": "package m\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		setting, tag string
		want         []string
	}{
		{"linux/amd64/0", "", []string{"base.go"}},
		{"linux/amd64/0", "fast", []string{"base.go", "custom.go"}},
		{"windows/amd64/0", "", []string{"a_windows.go", "base.go"}},
	} {
		s := goAnyList(t, root, c.setting, c.tag)
		if len(s.list) != 1 || s.list[0].Module == nil || s.list[0].Module.GoVersion != "1.26" {
			t.Fatalf("%s: missing module Go line", c.setting)
		}
		if slices.Contains(s.list[0].IgnoredGoFiles, "custom.go") != (c.tag == "") {
			t.Errorf("%s tag=%q: ignored %v", c.setting, c.tag, s.list[0].IgnoredGoFiles)
		}
		if got := ordinaryGoFiles(t, s); !slices.Equal(got, c.want) {
			t.Errorf("%s tags=%q: ordinary files %v, want %v", c.setting, c.tag, got, c.want)
		}
	}
}

func ordinaryGoFiles(t *testing.T, s goSetting) []string {
	t.Helper()
	var files []string
	for _, p := range s.list {
		if p.Error != nil {
			t.Fatalf("go list %s: %s", p.ImportPath, p.Error.Err)
		}
		for _, name := range slices.Concat(p.GoFiles, p.CgoFiles) {
			files = append(files, filepath.ToSlash(filepath.Join(p.Dir, name)))
		}
	}
	if len(files) == 0 {
		t.Fatal("no ordinary Go files listed")
	}
	slices.Sort(files)
	return files
}

// LX-73n. Count each project separately so identical paths in two modules
// never cancel. The tags are individual probes, never an implicit default.
var goSizingProjects = []struct {
	name string
	tags []string
}{
	{"chi", []string{"tinygo"}},
	{"client_golang", []string{"interactive"}},
	{"cobra", nil},
	{"gin", []string{"appengine", "go_json", "jsoniter", "nomsgpack", "sonic"}},
}

var goNamedSettings = []string{
	"darwin/amd64/0", "darwin/amd64/1", "darwin/arm64/0", "darwin/arm64/1",
	"linux/amd64/0", "linux/amd64/1", "linux/arm64/0", "linux/arm64/1",
	"windows/amd64/0", "windows/amd64/1",
}

func goDistribution(t *testing.T) []string {
	t.Helper()
	raw, err := exec.CommandContext(t.Context(), "go", "tool", "dist", "list", "-json").Output()
	if err != nil {
		t.Fatal(err)
	}
	var targets []struct {
		GOOS, GOARCH string
		CgoSupported bool
	}
	if err := json.Unmarshal(raw, &targets); err != nil {
		t.Fatal(err)
	}
	var settings []string
	for _, target := range targets {
		pair := target.GOOS + "/" + target.GOARCH
		settings = append(settings, pair+"/0")
		if target.CgoSupported {
			settings = append(settings, pair+"/1")
		}
	}
	for _, s := range goNamedSettings {
		if !slices.Contains(settings, s) {
			t.Fatalf("missing named setting %s", s)
		}
	}
	return settings
}

func goFileUnion(groups ...[]string) []string {
	names := slices.Concat(groups...)
	slices.Sort(names)
	return slices.Compact(names)
}

// Both lists are sorted and unique.
func goFileDifference(group, other []string) []string {
	var extra []string
	for _, name := range group {
		if _, ok := slices.BinarySearch(other, name); !ok {
			extra = append(extra, name)
		}
	}
	return extra
}

func TestGoBuildSizingMatrix(t *testing.T) {
	corpus := os.Getenv("FATHOM_GO_CONFIG_CORPUS")
	if corpus == "" {
		t.Skip("set FATHOM_GO_CONFIG_CORPUS to the four LP2-122 checkouts")
	}
	settings := goDistribution(t)
	for _, project := range goSizingProjects {
		t.Run(project.name, func(t *testing.T) {
			root := filepath.Join(corpus, project.name)
			named := map[string][]string{}
			var ordinary, wide, tagged, refused []string
			for _, s := range settings {
				list := goAnyList(t, root, s)
				// A port can list library files but refuse a command without
				// external linking. Keep the entire project-setting out.
				needsCgo := false
				for _, pkg := range list.list {
					if pkg.Error != nil {
						if slices.Contains(goNamedSettings, s) || !strings.HasSuffix(pkg.Error.Err, "requires external (cgo) linking, but cgo is not enabled") {
							t.Fatalf("%s %s: %s", s, pkg.ImportPath, pkg.Error.Err)
						}
						needsCgo = true
					}
				}
				if needsCgo {
					refused = append(refused, s)
					continue
				}
				files := ordinaryGoFiles(t, list)
				wide = goFileUnion(wide, files)
				if slices.Contains(goNamedSettings, s) {
					named[s] = files
					ordinary = goFileUnion(ordinary, files)
				}
			}
			for _, tag := range project.tags {
				var affected, adds, drops int
				for _, s := range goNamedSettings {
					files := ordinaryGoFiles(t, goAnyList(t, root, s, tag))
					tagged = goFileUnion(tagged, files)
					if !slices.Equal(files, named[s]) {
						affected++
						adds += len(goFileDifference(files, named[s]))
						drops += len(goFileDifference(named[s], files))
					}
				}
				t.Logf("%s tag %s changed=%d adds=%d drops=%d", project.name, tag, affected, adds, drops)
			}
			t.Logf("%s settings=%d refused=%v named=%d wide=%d wide_only=%v tag_only=%v", project.name, len(settings)-len(refused), refused, len(ordinary), len(wide), goFileDifference(wide, ordinary), goFileDifference(tagged, wide))
			sizeGoUnion(t, root, goFileUnion(wide, tagged))
		})
	}
}

// LX-40f. Compare the union only in directories native Go actually listed.
// A file absent from these probes may be selected by another tag or release.
func sizeGoUnion(t *testing.T, root string, native []string) {
	tree, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	dirs := map[string]bool{}
	var members []string
	var conditional, mixed, allConditional int
	for _, file := range native {
		dir := path.Dir(file)
		if dirs[dir] {
			continue
		}
		dirs[dir] = true
		d := deps.GoDirectoryMembers(t.Context(), tree.FS(), dir)
		if !d.Listed {
			t.Fatalf("directory not listed: %s", dir)
		}
		if d.Package == "" {
			mixed++
		}
		if len(d.Conditional) == len(d.Members) && len(d.Members) > 0 {
			allConditional++
		}
		members = append(members, d.Members...)
		conditional += len(d.Conditional)
	}
	slices.Sort(members)
	missing := goFileDifference(native, members)
	t.Logf("directories=%d without_package=%d all_conditional=%d members=%d conditional=%d native=%d missing=%v unobserved=%v", len(dirs), mixed, allConditional, len(members), conditional, len(native), missing, goFileDifference(members, native))
	if len(missing) > 0 {
		t.Errorf("native Go files absent from the directory union: %v", missing)
	}
}

func TestGoBuildSizingImportControl(t *testing.T) {
	raw := "example.org/m/dep"
	targets := map[string]string{raw: "dep"}
	correct := deps.Edge{Kind: deps.KindImport, Raw: raw, To: "dep", Resolution: deps.ResolvedDirectory}
	wrong := correct
	wrong.To = "other"
	extra := deps.Edge{Kind: deps.KindImport, Raw: "os"}
	for _, c := range []struct {
		label string
		edges []deps.Edge
		want  bool
	}{
		{"match", []deps.Edge{correct}, true},
		{"dropped", nil, false},
		{"extra", []deps.Edge{correct, extra}, false},
		{"wrong local directory", []deps.Edge{wrong}, false},
	} {
		if got := goDirectAgrees(c.edges, []string{raw}, targets); got != c.want {
			t.Errorf("%s: agreement %t, want %t", c.label, got, c.want)
		}
	}
}

func goDirectAgrees(edges []deps.Edge, imports []string, local map[string]string) bool {
	var got []string
	for _, e := range edges {
		if e.Kind != deps.KindImport {
			continue
		}
		dir, inside := local[e.Raw]
		if inside != (e.Resolution == deps.ResolvedDirectory) || inside && dir != e.To {
			return false
		}
		got = append(got, e.Raw)
	}
	slices.Sort(got)
	return slices.Equal(slices.Compact(got), imports)
}

func goWrittenImports(t *testing.T, root, name string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, name), nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	var imports []string
	for _, spec := range f.Imports {
		raw, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		if raw != "C" {
			imports = append(imports, raw)
		}
	}
	slices.Sort(imports)
	return slices.Compact(imports)
}

// LX-73p. Native Go selects the inputs independently of either SDK read.
// Keep whole reads, certified imports and decided membership separate.
func TestGoBuildSizingDirect(t *testing.T) {
	corpus := os.Getenv("FATHOM_GO_CONFIG_CORPUS")
	if corpus == "" {
		t.Skip("set FATHOM_GO_CONFIG_CORPUS to the four LP2-122 checkouts")
	}
	for _, project := range goSizingProjects {
		t.Run(project.name, func(t *testing.T) {
			root := filepath.Join(corpus, project.name)
			tree, err := os.OpenRoot(root)
			if err != nil {
				t.Fatal(err)
			}
			defer tree.Close()
			for _, s := range goNamedSettings {
				sizeGoDirect(t, root, project.name, s, tree.FS())
			}
		})
	}
}

func sizeGoDirect(t *testing.T, root, project, s string, tree fs.FS) {
	list := goAnyList(t, root, s)
	pair, cgo := path.Split(s)
	config := deps.GoBuildConfig(pair + "cgo" + cgo)
	view, err := deps.WithGoBuildConfig(tree, config)
	if err != nil {
		t.Fatal(err)
	}
	files := ordinaryGoFiles(t, list)
	var inputs []deps.Input
	written := map[string][]string{}
	for _, name := range files {
		inputs = append(inputs, deps.Input{Path: name, Dialect: "go"})
		written[name] = goWrittenImports(t, root, name)
	}
	local := map[string]string{}
	selected := map[string]bool{}
	for _, pkg := range list.list {
		local[pkg.ImportPath] = pkg.Dir
		members := deps.GoDirectoryMembers(t.Context(), view, pkg.Dir)
		var names, imports []string
		for _, base := range slices.Concat(pkg.GoFiles, pkg.CgoFiles) {
			name := path.Join(pkg.Dir, base)
			names = append(names, name)
			imports = append(imports, written[name]...)
			selected[name] = members.Package != ""
		}
		slices.Sort(names)
		if members.Package != "" && !slices.Equal(members.Members, names) {
			t.Fatalf("%s %s: SDK %v, native %v", s, pkg.Dir, members.Members, names)
		}
		native := slices.DeleteFunc(slices.Clone(pkg.Imports), func(raw string) bool { return raw == "C" })
		if !slices.Equal(goFileUnion(imports), native) {
			t.Fatalf("%s %s: parser and go list disagree on imports", s, pkg.Dir)
		}
	}

	plain := gradeGoDirect(t, project, s, "plain", tree, inputs, written, local, selected)
	configured := gradeGoDirect(t, project, s, "configured", view, inputs, written, local, selected)
	if !slices.Equal(plain, configured) {
		t.Logf("%s %s gained=%v lost=%v", project, s, goFileDifference(configured, plain), goFileDifference(plain, configured))
	}
}

func gradeGoDirect(t *testing.T, project, s, arm string, view fs.FS, inputs []deps.Input, written map[string][]string, local map[string]string, selected map[string]bool) []string {
	reader, err := deps.New(deps.TrustUnmeasured("go"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.ReadFiles(t.Context(), view, inputs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(inputs) {
		t.Fatalf("%s %s: read %d of %d files", s, arm, len(got), len(inputs))
	}
	var whole, exact, decided, usable int
	var certified []string
	for i, f := range got {
		if f.Path != inputs[i].Path {
			t.Fatalf("expected %s, got %s", inputs[i].Path, f.Path)
		}
		if f.Complete {
			whole++
		}
		if selected[f.Path] {
			decided++
		}
		ok := goDirectAgrees(f.Edges, written[f.Path], local)
		if ok {
			exact++
		}
		if f.Complete || slices.Contains(f.CompleteKinds, deps.KindImport) {
			certified = append(certified, f.Path)
			if !ok {
				t.Errorf("%s %s: import claim disagrees for %s", s, arm, f.Path)
			}
			if selected[f.Path] {
				usable++
			}
		}
	}
	t.Logf("%s %s %s files=%d decided=%d whole=%d imports=%d usable=%d exact=%d", project, s, arm, len(inputs), decided, whole, len(certified), usable, exact)
	return certified
}

func TestGoBuildSizingReleaseControl(t *testing.T) {
	for _, c := range []struct {
		line, expr        string
		included, decided bool
	}{
		{"1.21", "go1.21", true, true},
		{"1.23.0", "!go1.17", false, true},
		{"1.23.0", "go1.9", true, true},
		{"1.20", "go1.17", false, false},
		{"1.23.0", "go1.24", false, false},
		{"1.23.0", "!go1.24", false, false},
		{"1.23.0", "go1.17 && !custom", false, false},
		{"1.23.0", "go1.20.1", false, false},
		{"1.23.0", "amd64.v1", false, false},
	} {
		in, known := goReleaseAtFloor(c.line, c.expr)
		if in != c.included || known != c.decided {
			t.Errorf("go %s, %s: (%v,%v), want (%v,%v)", c.line, c.expr, in, known, c.included, c.decided)
		}
	}
}

// The module's minimum toolchain can force an older language release
// tag true. A later tag is undecided. Limit this measurement to a single
// modern release literal on an ordinary, unsuffixed source.
func goReleaseAtFloor(line, expr string) (in, known bool) {
	minimum := "go" + line
	tag, negated := strings.CutPrefix(expr, "!")
	if version.Compare(minimum, "go1.21") < 0 || !strings.HasPrefix(tag, "go1.") || version.Lang(tag) != tag || version.Compare(tag, minimum) > 0 {
		return false, false
	}
	return !negated, true
}

func TestGoBuildSizingRelease(t *testing.T) {
	corpus := os.Getenv("FATHOM_GO_CONFIG_CORPUS")
	if corpus == "" {
		t.Skip("set FATHOM_GO_CONFIG_CORPUS to the four LP2-122 checkouts")
	}
	total := 0
	for _, project := range goSizingProjects {
		root := filepath.Join(corpus, project.name)
		var in, out, undecided int
		for _, s := range goNamedSettings {
			list := goAnyList(t, root, s)
			for _, pkg := range list.list {
				if pkg.Error != nil || pkg.Module == nil || pkg.Module.GoVersion == "" {
					t.Fatalf("%s %s: need a listed package with a governing Go line", s, pkg.ImportPath)
				}
				for _, base := range slices.Concat(pkg.GoFiles, pkg.IgnoredGoFiles) {
					if !strings.HasSuffix(base, ".go") || strings.HasSuffix(base, "_test.go") {
						continue
					}
					file := path.Join(pkg.Dir, base)
					expr := goReleaseHeader(t, root, file)
					if expr == "" {
						continue
					}
					included, known := goReleaseAtFloor(pkg.Module.GoVersion, expr)
					if !known {
						undecided++
						continue
					}
					if included != slices.Contains(pkg.GoFiles, base) {
						t.Errorf("%s %s: %s disagrees with native selection", project.name, s, file)
					}
					if included {
						in++
					} else {
						out++
					}
				}
			}
		}
		total += in + out
		t.Logf("%s release-only in=%d out=%d undecided=%d", project.name, in, out, undecided)
	}
	if total == 0 {
		t.Fatal("no release tags graded")
	}
}

func goReleaseHeader(t *testing.T, root, file string) string {
	t.Helper()
	src, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, file), nil, parser.ParseComments|parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range src.Comments {
		for _, comment := range group.List {
			if comment.Pos() >= src.Package || !constraint.IsGoBuild(comment.Text) || !strings.Contains(comment.Text, "go1.") {
				continue
			}
			// These eleven sources have no platform suffix or cgo import.
			// Do not silently grade a new filename against the header alone.
			switch path.Base(file) {
			case "main.go", "go_collector_go116.go", "go_collector_latest.go", "go_runtime_metrics.go",
				"path_value.go", "path_value_fallback.go", "pattern.go", "pattern_fallback.go":
			default:
				t.Fatalf("review filename constraints for %s", file)
			}
			for _, imp := range src.Imports {
				if raw, err := strconv.Unquote(imp.Path.Value); err != nil || raw == "C" {
					t.Fatalf("review import in %s", file)
				}
			}
			return strings.TrimSpace(strings.TrimPrefix(comment.Text, "//go:build"))
		}
	}
	return ""
}
