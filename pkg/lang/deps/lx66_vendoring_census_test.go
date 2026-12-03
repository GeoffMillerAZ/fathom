package deps_test

// LX-66 count before build (docs/design/minimal-vendoring.md). An opt-in
// census, skipped without FATHOM_LX66_CENSUS=1. It changes no product code:
// it reads trees with the Go dependency reader as it is on main, under
// TrustUnmeasured("go") (the Go reader is an unmeasured dialect), and takes
// reachability from depgraph.Dependents over reversed directory units rather
// than a second graph. The vendor resolver below is a test harness, never
// shipped. Native truth (vendor/modules.txt, go list, git grep) is read by the
// harness only; the library runs no tool.

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/depgraph"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goruntime"
	"golang.org/x/mod/modfile"
)

const lx66PinsFile = "../../../calibration/oracles/lx-vendoring/pins.json"

type lx66Pin struct {
	Name, Repository, Tag, Commit, Module string
}

type lx66Census struct {
	Label    string            `json:"label"`
	Subjects []lx66Subject     `json:"subjects,omitempty"`
	Pooled   *lx66SubjectTwo   `json:"pooled,omitempty"`
	Gate     *lx66Gate         `json:"gate,omitempty"`
	Mirrors  []lx66Mirror      `json:"mirrors,omitempty"`
	Commit   string            `json:"commit,omitempty"`
	Extra    map[string]string `json:"notes,omitempty"`
}

type lx66Subject struct {
	Name    string         `json:"name"`
	Commit  string         `json:"commit"`
	PartOne lx66SubjectOne `json:"part_one"`
	PartTwo lx66SubjectTwo `json:"part_two"`
}

type lx66SubjectOne struct {
	Files          int            `json:"main_module_files"`
	Sites          int            `json:"import_sites"`
	Resolved       int            `json:"import_sites_resolved"`
	UnknownByCode  map[string]int `json:"import_sites_unknown_by_code"`
	VendorUnknowns int            `json:"files_with_the_vendor_directory_unknown"`
	CompleteFiles  int            `json:"complete_files"`
}

type lx66SubjectTwo struct {
	Truth             int            `json:"truth_packages"`
	Reached           int            `json:"reached_vendor_packages"`
	ReachedTruth      int            `json:"reached_truth_packages"`
	Missing           []lx66Missing  `json:"missing"`
	MissingCount      int            `json:"missing_count"`
	Extra             []string       `json:"extra"`
	ExtraCount        int            `json:"extra_count"`
	ClosureFiles      int            `json:"closure_files"`
	CompleteFiles     int            `json:"closure_complete_files"`
	Complete          bool           `json:"closure_complete"`
	UnknownByCode     map[string]int `json:"closure_unknowns_by_code"`
	FilesByCode       map[string]int `json:"closure_files_by_code"`
	SiteUnknownByCode map[string]int `json:"closure_import_site_unknowns_by_code"`
	EmbedTargets      int            `json:"embed_targets"`
	EmbedUnknowns     map[string]int `json:"embed_unknowns_by_code"`
	// The codes left on the closure once the one vendor-directory unknown per
	// file is set aside: a diagnostic, never the gate.
	CodesWithoutVendorDir []string `json:"codes_without_the_vendor_directory_unknown"`
	// unsupported-construct split by what it names: occurrences, and distinct
	// (file, operand) pairs.
	Unsupported         map[string]int `json:"unsupported_construct_by_class"`
	UnsupportedDistinct map[string]int `json:"unsupported_construct_distinct_by_class"`
	SiteUnknownRaws     []string       `json:"import_site_unknowns,omitempty"`
	ClosuresStoppedBy   map[string]int `json:"closure_stopped_by_class"`
	// Why extra cannot exceed this: the harness resolver maps an import only
	// to an existing vendor/<path> directory, and only vendor/ directories
	// are counted. Part two only.
	VendorGoDirsNotTruth *int `json:"vendor_go_directories_not_truth,omitempty"`
	// Why part two is a ceiling by construction: config() emits the vendor
	// directory unknown on every file whatever resolver is passed, and every
	// _test.go root carries its own conditional-name unknown. Part two only.
	ClosureFilesWithoutVendorUnknown *int `json:"closure_files_without_the_vendor_directory_unknown,omitempty"`
	RootTestFilesWithoutOwnName      *int `json:"root_test_files_without_their_own_name_unknown,omitempty"`
	RootTestFiles                    int  `json:"root_test_files,omitempty"`
}

type lx66Missing struct {
	Package   string `json:"package"`
	Explained string `json:"explained_by"`
}

type lx66Gate struct {
	Verdict string            `json:"verdict"`
	Stops   []lx66CodeStopper `json:"stoppers"`
}

type lx66CodeStopper struct {
	Code    string `json:"code"`
	Stopped int    `json:"closures_stopped"`
	Alone   int    `json:"closures_stopped_alone"`
}

type lx66Mirror struct {
	Kit         string            `json:"kit"`
	Truth       string            `json:"truth"`
	Files       int               `json:"mirror_files"`
	Kept        int               `json:"kept_files"`
	Sources     []lx66SourceCount `json:"sources"`
	ReachedAny  int               `json:"kept_reached_by_library"`
	ByDeps      int               `json:"kept_reached_by_deps"`
	OnlyRefs    int               `json:"kept_reached_only_by_path_references"`
	OnlyRefsAt  []string          `json:"kept_files_reached_only_by_path_references,omitempty"`
	OnlyScript  int               `json:"kept_only_by_script"`
	Closure     lx66SubjectTwo    `json:"closure"`
	CitingByExt map[string]int    `json:"citing_files_by_type"`
	CitingByDia map[string]int    `json:"citing_files_by_dialect"`
	RefsByExt   map[string]int    `json:"provider_path_mentions_by_type"`
	RepoPathRef int               `json:"repo_path_references_into_mirror"`
	NotKept     int               `json:"reached_by_library_not_kept"`
	Disagree    []string          `json:"truth_versus_sources,omitempty"`
}

type lx66SourceCount struct {
	Source     string `json:"source"`
	Kept       int    `json:"kept"`
	ByDeps     int    `json:"reached_by_deps"`
	ByRefs     int    `json:"reached_by_path_references"`
	Library    int    `json:"reached_by_library"`
	OnlyScript int    `json:"only_script"`
	// The kept files only the script finds, by file type.
	OnlyByType map[string]int `json:"only_script_by_type"`
}

func lx66Enabled(t *testing.T) {
	t.Helper()
	if os.Getenv("FATHOM_LX66_CENSUS") != "1" {
		t.Skip("opt-in LX-66 census: set FATHOM_LX66_CENSUS=1")
	}
}

func lx66Write(t *testing.T, name string, v any) {
	t.Helper()
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if out := os.Getenv("FATHOM_LX66_OUT"); out != "" {
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, name), append(data, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%s\n%s", name, data)
}

// lx66VendorResolver is the C1 part two harness: an import maps to
// vendor/<path> when that directory exists, to the main module's directory
// for its own packages, and to the runtime for a standard-library package.
// Anything else stays an unknown.
type lx66VendorResolver struct {
	module string
	nested []string
}

func (r lx66VendorResolver) Resolve(_ context.Context, req deps.ResolveRequest) deps.ResolveResult {
	dir := func(name string) bool {
		info, err := fs.Stat(req.Repo, name)
		return err == nil && info.IsDir()
	}
	if v := "vendor/" + req.Raw; dir(v) {
		return deps.ResolveResult{Edges: []deps.Edge{{Kind: req.Kind, Resolution: deps.ResolvedDirectory, To: v}}}
	}
	if suffix, ok := lx66Suffix(req.Raw, r.module); ok {
		target := cmp.Or(suffix, ".")
		if dir(target) && !lx66Under(target, r.nested) {
			return deps.ResolveResult{Edges: []deps.Edge{{Kind: req.Kind, Resolution: deps.ResolvedDirectory, To: target}}}
		}
	}
	if goruntime.ContainsTarget("go:" + req.Raw) {
		return deps.ResolveResult{Edges: []deps.Edge{{Kind: req.Kind, Resolution: deps.ResolvedRuntime, To: "go:" + req.Raw}}}
	}
	return deps.ResolveResult{Unknown: &deps.Unknown{Code: deps.UnknownUnresolvedAlias}}
}

func lx66Suffix(operand, prefix string) (string, bool) {
	if operand == prefix {
		return "", true
	}
	return strings.CutPrefix(operand, prefix+"/")
}

func lx66Under(name string, dirs []string) bool {
	for _, d := range dirs {
		if name == d || strings.HasPrefix(name, d+"/") {
			return true
		}
	}
	return false
}

// lx66GoFiles lists the .go files of a tree the way the go command sees
// packages: no testdata, no directory starting with "." or "_". It never
// follows a symlink.
func lx66GoFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		if d.IsDir() {
			if p != root && (name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && strings.HasSuffix(name, ".go") && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_") {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// lx66NestedModules lists directories below root holding their own go.mod.
func lx66NestedModules(t *testing.T, root string, skip func(string) bool) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() && rel != "." && (d.Name() == ".git" || skip(rel)) {
			return filepath.SkipDir
		}
		if !d.IsDir() && d.Name() == "go.mod" && path.Dir(rel) != "." {
			out = append(out, path.Dir(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

func lx66Read(t *testing.T, repo fs.FS, files []string, opts ...deps.Option) map[string]deps.FileDeps {
	t.Helper()
	r, err := deps.New(append([]deps.Option{deps.TrustUnmeasured("go")}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	inputs := make([]deps.Input, len(files))
	for i, f := range files {
		inputs[i] = deps.Input{Path: f, Dialect: "go"}
	}
	got, err := r.ReadFiles(t.Context(), repo, inputs)
	if err != nil {
		t.Logf("ReadFiles: %v (unread files carry their unknown)", err)
	}
	out := make(map[string]deps.FileDeps, len(got))
	for _, f := range got {
		out[f.Path] = f
	}
	return out
}

func lx66IsTest(name string) bool { return strings.HasSuffix(name, "_test.go") }

// lx66Closure is the forward directory closure from roots. Roots contribute
// their test files' edges; every other directory only its non-test files'.
// It reverses the units and asks depgraph.Dependents, the graph helper on
// main, instead of walking a second graph.
func lx66Closure(files map[string]deps.FileDeps, roots []string) (dirs map[string]bool, closure []string) {
	testRoot := make(map[string]bool, len(roots))
	for _, r := range roots {
		testRoot[r] = true
	}
	reverse := map[string][]string{}
	add := func(from, to string) { reverse[to] = append(reverse[to], from) }
	for name, f := range files {
		node := path.Dir(name)
		if lx66IsTest(name) {
			if !testRoot[node] {
				continue
			}
			node = "test:" + node
		}
		for _, e := range f.Edges {
			if e.Kind == deps.KindImport && e.Resolution == deps.ResolvedDirectory {
				add(node, e.To)
			}
		}
	}
	units := make([]depgraph.Unit, 0, len(reverse))
	for to, from := range reverse {
		slices.Sort(from)
		units = append(units, depgraph.Unit{Name: to, Deps: slices.Compact(from)})
	}
	slices.SortFunc(units, func(a, b depgraph.Unit) int { return cmp.Compare(a.Name, b.Name) })
	seeds := make([]string, 0, 2*len(roots))
	for _, r := range roots {
		seeds = append(seeds, r, "test:"+r)
	}
	dirs = map[string]bool{}
	for _, d := range depgraph.Dependents(units, seeds) {
		if !strings.HasPrefix(d, "test:") {
			dirs[d] = true
		}
	}
	for _, r := range roots {
		dirs[r] = true
	}
	for name := range files {
		d := path.Dir(name)
		if dirs[d] && (!lx66IsTest(name) || testRoot[d]) {
			closure = append(closure, name)
		}
	}
	slices.Sort(closure)
	return dirs, closure
}

// lx66EmbedLines returns the lines holding a //go:embed directive.
func lx66EmbedLines(src []byte) map[int]bool {
	lines := map[int]bool{}
	for i, line := range bytes.Split(src, []byte("\n")) {
		if bytes.HasPrefix(bytes.TrimSpace(line), []byte("//go:embed")) {
			lines[i+1] = true
		}
	}
	return lines
}

// lx66Grade summarizes one closure.
func lx66Grade(root string, files map[string]deps.FileDeps, closure []string, vendorDir string) lx66SubjectTwo {
	out := lx66SubjectTwo{
		UnknownByCode: map[string]int{}, FilesByCode: map[string]int{},
		SiteUnknownByCode: map[string]int{}, EmbedUnknowns: map[string]int{},
		Unsupported: map[string]int{}, UnsupportedDistinct: map[string]int{}, ClosuresStoppedBy: map[string]int{},
	}
	rest := map[string]bool{}
	distinct := map[string]bool{}
	sites := map[string]bool{}
	for _, name := range closure {
		f := files[name]
		out.ClosureFiles++
		if f.Complete {
			out.CompleteFiles++
		}
		src, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		embeds := lx66EmbedLines(src)
		seen := map[string]bool{}
		for _, u := range f.Unknowns {
			code := string(u.Code)
			out.UnknownByCode[code]++
			if !seen[code] {
				seen[code] = true
				out.FilesByCode[code]++
			}
			if u.Line > 0 && u.Raw != "" && !embeds[u.Line] {
				out.SiteUnknownByCode[code]++
				sites[fmt.Sprintf("%s %s:%d %s", code, name, u.Line, u.Raw)] = true
			}
			class := code
			if u.Code == deps.UnknownUnsupportedConstruct {
				class = lx66UnsupportedClass(u, vendorDir, embeds)
				out.Unsupported[class]++
				key := class + "\x00" + u.Raw
				if u.Line > 0 || u.Raw == "" {
					key += "\x00" + name + "\x00" + strconv.Itoa(u.Line)
				}
				if !distinct[key] {
					distinct[key] = true
					out.UnsupportedDistinct[class]++
				}
			}
			out.ClosuresStoppedBy[class] = 1
			if embeds[u.Line] {
				out.EmbedUnknowns[code]++
			}
			if !(u.Code == deps.UnknownUnsupportedConstruct && u.Raw == vendorDir && vendorDir != "") {
				rest[code] = true
			}
		}
		for _, e := range f.Edges {
			if e.Kind == deps.KindEmbed {
				out.EmbedTargets++
			}
		}
	}
	out.Complete = out.ClosureFiles > 0 && out.CompleteFiles == out.ClosureFiles
	for site := range sites {
		out.SiteUnknownRaws = append(out.SiteUnknownRaws, site)
	}
	slices.Sort(out.SiteUnknownRaws)
	for code := range rest {
		out.CodesWithoutVendorDir = append(out.CodesWithoutVendorDir, code)
	}
	slices.Sort(out.CodesWithoutVendorDir)
	return out
}

func lx66UnsupportedClass(u deps.Unknown, vendorDir string, embeds map[int]bool) string {
	switch {
	case vendorDir != "" && u.Raw == vendorDir && u.Line == 0:
		return "vendor directory beside go.mod"
	case u.Line == 0 && strings.HasSuffix(u.Raw, ".go"):
		return "package file with a build constraint, cgo, a conditional name or another package clause"
	case u.Line == 0 && u.Raw != "":
		return "native companion file"
	case u.Line == 0:
		return "the reading file's own name or form"
	case u.Raw == "C":
		return "import \"C\""
	case embeds[u.Line]:
		return "go:embed operand"
	case u.Raw == "":
		return "go: directive or +build line"
	default:
		return "other operand"
	}
}

func lx66Pins(t *testing.T) []lx66Pin {
	t.Helper()
	data, err := os.ReadFile(lx66PinsFile)
	if err != nil {
		t.Fatal(err)
	}
	var pins struct{ Subjects []lx66Pin }
	if err := json.Unmarshal(data, &pins); err != nil || len(pins.Subjects) != 3 {
		t.Fatalf("invalid LX-66 pins: %v", err)
	}
	return pins.Subjects
}

func lx66Head(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".git", "HEAD"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// TestLX66VendoredSubjects is C1: three public Go repositories that commit
// vendor/, graded against vendor/modules.txt.
func TestLX66VendoredSubjects(t *testing.T) {
	lx66Enabled(t)
	corpus := os.Getenv("FATHOM_LX66_CORPUS")
	if corpus == "" {
		t.Fatal("C1 requires FATHOM_LX66_CORPUS (a scratch directory holding each subject by name)")
	}
	census := lx66Census{Label: "Go dependency reader on main, TrustUnmeasured(\"go\") (unmeasured dialect); part two adds a test-only vendor resolver harness"}
	pooled := lx66SubjectTwo{UnknownByCode: map[string]int{}, FilesByCode: map[string]int{}, SiteUnknownByCode: map[string]int{}, EmbedUnknowns: map[string]int{},
		Unsupported: map[string]int{}, UnsupportedDistinct: map[string]int{}, ClosuresStoppedBy: map[string]int{}}
	stops := map[string][2]int{}
	anyCompleteZeroMiss, completeWithMiss := false, false
	for _, pin := range lx66Pins(t) {
		root := filepath.Join(corpus, pin.Name)
		if head := lx66Head(t, root); head != pin.Commit {
			t.Fatalf("%s is at %s, pinned %s", pin.Name, head, pin.Commit)
		}
		rootFS, err := os.OpenRoot(root)
		if err != nil {
			t.Fatal(err)
		}
		repo := rootFS.FS()
		all := lx66GoFiles(t, root)
		nested := lx66NestedModules(t, root, func(rel string) bool { return rel == "vendor" })
		var mainFiles []string
		rootSet := map[string]bool{}
		for _, f := range all {
			if strings.HasPrefix(f, "vendor/") || lx66Under(path.Dir(f), nested) {
				continue
			}
			mainFiles = append(mainFiles, f)
			rootSet[path.Dir(f)] = true
		}
		var readable []string
		for _, f := range all {
			if !lx66Under(path.Dir(f), nested) {
				readable = append(readable, f)
			}
		}
		roots := slices.Sorted(func(yield func(string) bool) {
			for r := range rootSet {
				if !yield(r) {
					return
				}
			}
		})
		subject := lx66Subject{Name: pin.Name, Commit: pin.Commit}

		// Part one: the reader as it is on main.
		one := lx66Read(t, repo, mainFiles)
		p1 := lx66SubjectOne{Files: len(mainFiles), UnknownByCode: map[string]int{}}
		for _, name := range mainFiles {
			src, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
			if err != nil {
				t.Fatal(err)
			}
			fset := token.NewFileSet()
			parsed, err := parser.ParseFile(fset, name, src, parser.ImportsOnly)
			if err != nil {
				continue
			}
			f := one[name]
			if f.Complete {
				p1.CompleteFiles++
			}
			for _, u := range f.Unknowns {
				if u.Code == deps.UnknownUnsupportedConstruct && u.Raw == "vendor" {
					p1.VendorUnknowns++
				}
			}
			for _, spec := range parsed.Imports {
				raw, _ := strconv.Unquote(spec.Path.Value)
				line := fset.Position(spec.Path.Pos()).Line
				p1.Sites++
				resolved := slices.ContainsFunc(f.Edges, func(e deps.Edge) bool {
					return e.Kind == deps.KindImport && e.Line == line && e.Raw == raw
				})
				if resolved {
					p1.Resolved++
					continue
				}
				for _, u := range f.Unknowns {
					if u.Line == line && u.Raw == raw {
						p1.UnknownByCode[string(u.Code)]++
						break
					}
				}
			}
		}
		subject.PartOne = p1

		// Part two: the vendor resolver harness through WithResolver.
		modulePath := pin.Module
		two := lx66Read(t, repo, readable, deps.WithResolver("go", lx66VendorResolver{module: modulePath, nested: nested}))
		dirs, closure := lx66Closure(two, roots)
		grade := lx66Grade(root, two, closure, "vendor")
		truth := lx66ModulesTxt(t, filepath.Join(root, "vendor", "modules.txt"))
		reached := map[string]bool{}
		for d := range dirs {
			if p, ok := strings.CutPrefix(d, "vendor/"); ok {
				reached[p] = true
			}
		}
		grade.Truth, grade.Reached = len(truth), len(reached)
		for p := range reached {
			if truth[p] {
				grade.ReachedTruth++
			} else {
				grade.Extra = append(grade.Extra, p)
			}
		}
		slices.Sort(grade.Extra)
		grade.ExtraCount = len(grade.Extra)
		hiding := map[string]bool{}
		unresolved := map[string]bool{}
		for _, name := range closure {
			for _, u := range two[name].Unknowns {
				switch {
				case u.Code == deps.UnknownParseError || u.Code == deps.UnknownReadLimit:
					hiding[name] = true
				case u.Line > 0 && u.Raw != "":
					unresolved[u.Raw] = true
				}
			}
		}
		toolReach := lx66ToolReach(t, root, two)
		for p := range truth {
			if reached[p] {
				continue
			}
			m := lx66Missing{Package: p, Explained: "none"}
			switch {
			case toolReach[p]:
				m.Explained = "none: reached only from a go.mod tool directive, which the reader reads with no edge and no unknown"
			case unresolved[p]:
				m.Explained = "an unknown import site naming it on the closure"
			case len(hiding) > 0:
				m.Explained = fmt.Sprintf("possibly: %d closure files read with a parse or read-limit unknown", len(hiding))
			}
			grade.Missing = append(grade.Missing, m)
		}
		slices.SortFunc(grade.Missing, func(a, b lx66Missing) int { return cmp.Compare(a.Package, b.Package) })
		grade.MissingCount = len(grade.Missing)
		vendorGoDirs := map[string]bool{}
		for _, f := range all {
			if p, ok := strings.CutPrefix(path.Dir(f), "vendor/"); ok && strings.HasPrefix(f, "vendor/") && !truth[p] {
				vendorGoDirs[p] = true
			}
		}
		noVendor, noOwnName := 0, 0
		for _, name := range closure {
			unknowns := two[name].Unknowns
			if !slices.ContainsFunc(unknowns, func(u deps.Unknown) bool {
				return u.Code == deps.UnknownUnsupportedConstruct && u.Raw == "vendor" && u.Line == 0
			}) {
				noVendor++
			}
			if lx66IsTest(name) && rootSet[path.Dir(name)] {
				grade.RootTestFiles++
				if !slices.ContainsFunc(unknowns, func(u deps.Unknown) bool {
					return u.Code == deps.UnknownUnsupportedConstruct && u.Raw == "" && u.Line == 0
				}) {
					noOwnName++
				}
			}
		}
		vendorNotTruth := len(vendorGoDirs)
		grade.VendorGoDirsNotTruth = &vendorNotTruth
		grade.ClosureFilesWithoutVendorUnknown = &noVendor
		grade.RootTestFilesWithoutOwnName = &noOwnName
		lx66ByConstruction(t, pin.Name, &grade)
		subject.PartTwo = grade
		census.Subjects = append(census.Subjects, subject)

		if grade.Complete && grade.MissingCount == 0 {
			anyCompleteZeroMiss = true
		}
		if grade.Complete && grade.MissingCount > 0 {
			completeWithMiss = true
		}
		for code := range grade.FilesByCode {
			s := stops[code]
			s[0]++
			if len(grade.FilesByCode) == 1 {
				s[1]++
			}
			stops[code] = s
		}
		pooled.Truth += grade.Truth
		pooled.Reached += grade.Reached
		pooled.ReachedTruth += grade.ReachedTruth
		pooled.MissingCount += grade.MissingCount
		pooled.ExtraCount += grade.ExtraCount
		pooled.ClosureFiles += grade.ClosureFiles
		pooled.CompleteFiles += grade.CompleteFiles
		pooled.EmbedTargets += grade.EmbedTargets
		for k, v := range grade.UnknownByCode {
			pooled.UnknownByCode[k] += v
		}
		for k, v := range grade.FilesByCode {
			pooled.FilesByCode[k] += v
		}
		for k, v := range grade.SiteUnknownByCode {
			pooled.SiteUnknownByCode[k] += v
		}
		for k, v := range grade.EmbedUnknowns {
			pooled.EmbedUnknowns[k] += v
		}
		for k, v := range grade.Unsupported {
			pooled.Unsupported[k] += v
		}
		for k, v := range grade.UnsupportedDistinct {
			pooled.UnsupportedDistinct[k] += v
		}
		for k, v := range grade.ClosuresStoppedBy {
			pooled.ClosuresStoppedBy[k] += v
		}
		rootFS.Close()
	}
	census.Pooled = &pooled
	gate := lx66Gate{Verdict: "CEILING"}
	if anyCompleteZeroMiss && !completeWithMiss {
		gate.Verdict = "GO"
	}
	for code, s := range stops {
		gate.Stops = append(gate.Stops, lx66CodeStopper{Code: code, Stopped: s[0], Alone: s[1]})
	}
	slices.SortFunc(gate.Stops, func(a, b lx66CodeStopper) int {
		return cmp.Or(cmp.Compare(b.Stopped, a.Stopped), cmp.Compare(b.Alone, a.Alone), cmp.Compare(a.Code, b.Code))
	})
	census.Gate = &gate
	lx66Write(t, "lx66-c1.json", census)
}

// lx66ToolReach is the vendor packages reached from the root go.mod's tool
// directives, a diagnostic for misses only.
func lx66ToolReach(t *testing.T, root string, files map[string]deps.FileDeps) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := modfile.Parse("go.mod", data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var seeds []string
	for _, tool := range f.Tool {
		if v := "vendor/" + tool.Path; slices.ContainsFunc(slices.Collect(maps.Keys(files)), func(n string) bool { return path.Dir(n) == v }) {
			seeds = append(seeds, v)
		}
	}
	out := map[string]bool{}
	if len(seeds) == 0 {
		return out
	}
	dirs, _ := lx66Closure(files, seeds)
	for d := range dirs {
		if p, ok := strings.CutPrefix(d, "vendor/"); ok {
			out[p] = true
		}
	}
	return out
}

func lx66ModulesTxt(t *testing.T, name string) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out[line] = true
		}
	}
	return out
}

// lx66Platforms are scripts/kit-closure.sh's fixed GOOS/GOARCH pairs.
var lx66Platforms = []string{"darwin/arm64", "darwin/amd64", "linux/amd64", "linux/arm64", "windows/amd64"}

const lx66FilesTemplate = `{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .IgnoredGoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CXXFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .MFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .HFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .FFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SwigFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SwigCXXFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SysoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .IgnoredOtherFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .EmbedFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}`

// lx66Tool runs a native oracle with no network.
func lx66Tool(t *testing.T, dir string, env []string, name string, args ...string) []string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), append([]string{"GOWORK=off", "GOPROXY=off", "GOFLAGS=-mod=readonly"}, env...)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && name == "git" && ee.ExitCode() == 1 {
			return nil // git grep: no match
		}
		t.Fatalf("%s %v: %v\n%s", name, args, err, stderr.Bytes())
	}
	var lines []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// lx66GoListKit returns the kit's files (repository-relative, non-test) that
// the script's go list sources reach: (a) fathom's own packages with tests,
// and for app-kit (b) cmd/appkit, over the five platforms.
func lx66GoListKit(t *testing.T, repoRoot, mirror string, withAppkit bool) map[string]bool {
	t.Helper()
	mod := lx66Tool(t, repoRoot, nil, "go", "list", "-m", "-f", "{{.Path}}")[0]
	kit := mod + "/" + mirror
	pkgs := map[string]bool{}
	for _, platform := range lx66Platforms {
		goos, goarch, _ := strings.Cut(platform, "/")
		env := []string{"CGO_ENABLED=1", "GOOS=" + goos, "GOARCH=" + goarch}
		var roots []string
		for _, p := range lx66Tool(t, repoRoot, env, "go", "list", "./...") {
			if !strings.HasPrefix(p, mod+"/third_party/") {
				roots = append(roots, p)
			}
		}
		list := lx66Tool(t, repoRoot, env, "go", append([]string{"list", "-deps", "-test", "-f", "{{.ImportPath}}"}, roots...)...)
		if withAppkit {
			list = append(list, lx66Tool(t, repoRoot, env, "go", "list", "-deps", "-f", "{{.ImportPath}}", "./"+mirror+"/cmd/appkit")...)
		}
		for _, p := range list {
			p, _, _ = strings.Cut(p, " [")
			if strings.HasPrefix(p, kit+"/") || p == kit {
				pkgs[p] = true
			}
		}
	}
	files := map[string]bool{}
	if len(pkgs) == 0 {
		return files
	}
	names := slices.Sorted(func(yield func(string) bool) {
		for p := range pkgs {
			if !yield(p) {
				return
			}
		}
	})
	for _, platform := range lx66Platforms {
		goos, goarch, _ := strings.Cut(platform, "/")
		env := []string{"CGO_ENABLED=1", "GOOS=" + goos, "GOARCH=" + goarch}
		for _, f := range lx66Tool(t, repoRoot, env, "go", append([]string{"list", "-f", lx66FilesTemplate}, names...)...) {
			rel, err := filepath.Rel(repoRoot, f)
			if err != nil {
				t.Fatal(err)
			}
			rel = filepath.ToSlash(rel)
			if !lx66IsTest(rel) && strings.HasPrefix(rel, mirror+"/") {
				files[rel] = true
			}
		}
	}
	return files
}

var lx66RootFiles = []string{"AGENTS.md", "CLAUDE.md", "LICENSE.md", "README.md", ".vendor-commit", "go.mod.upstream", "go.sum.upstream"}

// lx66References is the script's source (c): every mirror path a non-Go
// file outside third_party/ names. It returns the kept files and the citing
// files.
func lx66References(t *testing.T, repoRoot, mirror string) (kept map[string]bool, citing []string, mentionsByExt map[string]int) {
	t.Helper()
	pattern := mirror + "/[^][[:space:]\"'`():,;<>|#{}$\\\\]+"
	refs := lx66Tool(t, repoRoot, nil, "git", "grep", "--untracked", "-hoE", pattern, "--", ".", ":!third_party", ":!*.go")
	citing = lx66Tool(t, repoRoot, nil, "git", "grep", "--untracked", "-lE", pattern, "--", ".", ":!third_party", ":!*.go")
	slices.Sort(citing)
	mentionsByExt = map[string]int{}
	for _, f := range citing {
		mentionsByExt[lx66Ext(f)] += len(lx66Tool(t, repoRoot, nil, "git", "grep", "--untracked", "-hoE", pattern, "--", f))
	}
	kept = map[string]bool{}
	trim := regexp.MustCompile(`[.]+$`)
	for _, ref := range refs {
		ref = strings.TrimRight(trim.ReplaceAllString(ref, ""), "/")
		full := filepath.Join(repoRoot, filepath.FromSlash(ref))
		if strings.Contains(ref, "*") {
			matches, _ := filepath.Glob(full)
			for _, m := range matches {
				if info, err := os.Stat(m); err == nil && info.Mode().IsRegular() {
					rel, _ := filepath.Rel(repoRoot, m)
					kept[filepath.ToSlash(rel)] = true
				}
			}
			continue
		}
		if info, err := os.Stat(full); err == nil && info.Mode().IsRegular() {
			kept[ref] = true
		}
	}
	return kept, citing, mentionsByExt
}

func lx66Ext(name string) string {
	base := path.Base(name)
	if ext := path.Ext(base); ext != "" {
		return ext
	}
	return base
}

// TestLX66KitMirrors is C2 and C3: this repository's own mirrors.
func TestLX66KitMirrors(t *testing.T) {
	lx66Enabled(t)
	repoRoot, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	head := lx66Tool(t, repoRoot, nil, "git", "rev-parse", "HEAD")[0]
	rootFS, err := os.OpenRoot(repoRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFS.Close()
	repo := rootFS.FS()
	tracked := lx66Tool(t, repoRoot, nil, "git", "ls-files")
	trackedSet := map[string]bool{}
	for _, f := range tracked {
		trackedSet[f] = true
	}
	trackedDirs := lx66TrackedDirs(tracked)
	nested := lx66NestedModules(t, repoRoot, func(rel string) bool { return !trackedDirs[rel] })
	var goFiles []string
	for _, f := range lx66GoFiles(t, repoRoot) {
		if trackedSet[f] && !lx66Under(path.Dir(f), nested) {
			goFiles = append(goFiles, f)
		}
	}
	files := lx66Read(t, repo, goFiles)
	census := lx66Census{Label: "Go dependency reader on main, built-in resolution, TrustUnmeasured(\"go\") (unmeasured dialect); lang.Reader repo-path references", Commit: head}
	langReader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer langReader.Close()

	for _, kit := range []struct {
		mirror, truth string
		appkit        bool
	}{
		{"third_party/app-kit", "third_party/app-kit.keep", true},
		{"third_party/agentic-kit", "", false},
	} {
		var roots []string
		rootSet := map[string]bool{}
		for _, f := range goFiles {
			if !strings.HasPrefix(f, "third_party/") {
				rootSet[path.Dir(f)] = true
			}
		}
		if kit.appkit {
			rootSet[kit.mirror+"/cmd/appkit"] = true
		}
		for r := range rootSet {
			roots = append(roots, r)
		}
		slices.Sort(roots)
		dirs, closure := lx66Closure(files, roots)
		if kit.appkit {
			// cmd/appkit is a non-test root (go list -deps, no -test): its test
			// files are dropped from the closure below.
			closure = slices.DeleteFunc(closure, func(n string) bool {
				return lx66IsTest(n) && path.Dir(n) == kit.mirror+"/cmd/appkit"
			})
		}
		embedTargets := map[string]bool{}
		for _, name := range closure {
			for _, e := range files[name].Edges {
				if e.Kind == deps.KindEmbed && e.Resolution == deps.ResolvedFile {
					embedTargets[e.To] = true
				}
			}
		}
		var mirrorClosure []string
		for _, name := range closure {
			if strings.HasPrefix(name, kit.mirror+"/") {
				mirrorClosure = append(mirrorClosure, name)
			}
		}
		grade := lx66Grade(repoRoot, files, mirrorClosure, "")
		grade.EmbedTargets = 0
		for target := range embedTargets {
			if strings.HasPrefix(target, kit.mirror+"/") {
				grade.EmbedTargets++
			}
		}
		byDeps := func(f string) bool {
			if embedTargets[f] {
				return true
			}
			if !dirs[path.Dir(f)] || lx66IsTest(f) {
				return false
			}
			switch strings.ToLower(path.Ext(f)) {
			case ".go", ".c", ".cc", ".cpp", ".cxx", ".m", ".h", ".hh", ".hpp", ".hxx", ".f", ".for", ".f90", ".s", ".syso", ".swig", ".swigcxx":
				return true
			}
			return false
		}

		goKept := lx66GoListKit(t, repoRoot, kit.mirror, kit.appkit)
		refKept, citing, mentions := lx66References(t, repoRoot, kit.mirror)
		idKept := map[string]bool{}
		for _, f := range lx66RootFiles {
			name := kit.mirror + "/" + f
			if trackedSet[name] {
				idKept[name] = true
			}
		}
		for _, f := range tracked {
			if strings.HasPrefix(f, kit.mirror+"/fathom-pack/") {
				idKept[f] = true
			}
		}
		// Library path references: lang.Reader on every citing file.
		refReached := map[string]bool{}
		citingByDialect := map[string]int{}
		citingByExt := map[string]int{}
		repoPathRefs := 0
		for _, name := range citing {
			citingByExt[lx66Ext(name)]++
			src, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(name)))
			if err != nil {
				t.Fatal(err)
			}
			res, err := langReader.Extract(t.Context(), lang.File{Path: name, Src: src})
			if err != nil {
				t.Fatal(err)
			}
			citingByDialect[cmp.Or(res.Dialect, "(none)")]++
			for _, ref := range res.References {
				if ref.Strategy == "repo-path" && strings.HasPrefix(ref.To, kit.mirror+"/") {
					repoPathRefs++
					refReached[ref.To] = true
				}
			}
		}

		m := lx66Mirror{Kit: kit.mirror, CitingByExt: citingByExt, CitingByDia: citingByDialect, RefsByExt: mentions, RepoPathRef: repoPathRefs}
		for _, f := range tracked {
			if strings.HasPrefix(f, kit.mirror+"/") {
				m.Files++
			}
		}
		truth := map[string]bool{}
		union := map[string]bool{}
		for _, set := range []map[string]bool{goKept, refKept, idKept} {
			for f := range set {
				union[f] = true
			}
		}
		if kit.truth != "" {
			m.Truth = kit.truth
			data, err := os.ReadFile(filepath.Join(repoRoot, kit.truth))
			if err != nil {
				t.Fatal(err)
			}
			for line := range strings.SplitSeq(string(data), "\n") {
				if line != "" {
					truth[line] = true
				}
			}
			for f := range union {
				if !truth[f] {
					m.Disagree = append(m.Disagree, "computed, not kept: "+f)
				}
			}
			for f := range truth {
				if !union[f] {
					m.Disagree = append(m.Disagree, "kept, not computed: "+f)
				}
			}
			slices.Sort(m.Disagree)
		} else {
			m.Truth = "go list -deps -test of fathom's packages over the five platforms (no network), plus the script's text search and identity rules applied to this mirror"
			truth = union
		}
		m.Kept = len(truth)
		for _, src := range []struct {
			name string
			set  map[string]bool
		}{
			{"a+b go list (packages, embeds)", goKept},
			{"c text search (non-Go files outside third_party/)", refKept},
			{"d identity files and fathom-pack/", idKept},
		} {
			c := lx66SourceCount{Source: src.name, OnlyByType: map[string]int{}}
			for f := range src.set {
				if !truth[f] {
					continue
				}
				c.Kept++
				d, r := byDeps(f), refReached[f]
				if d {
					c.ByDeps++
				}
				if r {
					c.ByRefs++
				}
				if d || r {
					c.Library++
				} else {
					c.OnlyScript++
					c.OnlyByType[lx66Ext(f)]++
				}
			}
			m.Sources = append(m.Sources, c)
		}
		for f := range truth {
			switch {
			case byDeps(f):
				m.ReachedAny++
				m.ByDeps++
			case refReached[f]:
				m.ReachedAny++
				m.OnlyRefs++
				m.OnlyRefsAt = append(m.OnlyRefsAt, f)
			default:
				m.OnlyScript++
			}
		}
		slices.Sort(m.OnlyRefsAt)
		if m.ByDeps+m.OnlyRefs+m.OnlyScript != m.Kept {
			t.Errorf("%s: deps %d + only path references %d + only the script %d != kept %d", kit.mirror, m.ByDeps, m.OnlyRefs, m.OnlyScript, m.Kept)
		}
		for _, f := range tracked {
			if strings.HasPrefix(f, kit.mirror+"/") && !truth[f] && (byDeps(f) || refReached[f]) {
				m.NotKept++
			}
		}
		reachedDirs := 0
		for d := range dirs {
			if strings.HasPrefix(d, kit.mirror+"/") {
				reachedDirs++
			}
		}
		grade.Reached = reachedDirs
		m.Closure = grade
		census.Mirrors = append(census.Mirrors, m)
	}
	lx66Write(t, "lx66-c2.json", census)
}

func lx66TrackedDirs(tracked []string) map[string]bool {
	dirs := map[string]bool{}
	for _, f := range tracked {
		for d := path.Dir(f); d != "." && !dirs[d]; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	return dirs
}

// lx66ByConstruction checks the two by-construction facts the reading cites
// for part two: extra cannot exceed the vendor/ directories holding Go files
// outside truth, and no closure file escapes the vendor directory unknown nor
// any root _test.go file its own conditional-name unknown.
func lx66ByConstruction(t *testing.T, name string, grade *lx66SubjectTwo) {
	t.Helper()
	switch {
	case grade.VendorGoDirsNotTruth == nil:
		t.Errorf("%s: vendor/ Go directories outside truth not recorded", name)
	case grade.ExtraCount > *grade.VendorGoDirsNotTruth:
		t.Errorf("%s: extra %d exceeds the %d vendor/ Go directories outside truth", name, grade.ExtraCount, *grade.VendorGoDirsNotTruth)
	}
	if grade.ClosureFilesWithoutVendorUnknown == nil || grade.RootTestFilesWithoutOwnName == nil {
		t.Errorf("%s: by-construction ceiling counts not recorded", name)
		return
	}
	if n := *grade.ClosureFilesWithoutVendorUnknown; n != 0 {
		t.Errorf("%s: %d part two closure files carry no vendor directory unknown, want 0", name, n)
	}
	if n := *grade.RootTestFilesWithoutOwnName; n != 0 {
		t.Errorf("%s: %d root _test.go files carry no own-name unknown, want 0", name, n)
	}
}
