package lang_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// packageBudget follows ADR-092. The outside consumer adds its own main
// package and has a budget of 82. The door links 81 with internal/imagepin,
// a standard-library-only leaf whose closure is checked in its own package.
const packageBudget = 81

// forbiddenClosure are the dependencies the door must never reach: fathom's
// store, fusion, connectors and MCP server, the network client stack and CUE.
// A path matches itself and everything below it.
var forbiddenClosure = []string{
	"github.com/geoffmilleraz/fathom/internal/store",
	"github.com/geoffmilleraz/fathom/internal/fusion",
	"github.com/geoffmilleraz/fathom/internal/connector",
	"github.com/geoffmilleraz/fathom/internal/mcp",
	"net/http",
	"cuelang.org",
}

type listedPackage struct {
	ImportPath string
	Standard   bool
	Error      *struct{ Err string }
}

// closureProblems returns what is wrong with a dependency set: each forbidden
// package reached and a count over the budget. It is separate from the go list
// call so its checks can be held to known inputs.
func closureProblems(pkgs []listedPackage) []string {
	problems, nonStd := forbiddenProblems(pkgs)
	if nonStd > packageBudget {
		problems = append(problems, "links "+strconv.Itoa(nonStd)+" non-standard packages, over the budget "+strconv.Itoa(packageBudget))
	}
	return problems
}

// forbiddenProblems returns the list errors and forbidden packages of a dependency set, and its count of
// non-standard packages. closureProblems adds the budget to it.
func forbiddenProblems(pkgs []listedPackage) (problems []string, nonStd int) {
	for _, p := range pkgs {
		if p.Error != nil {
			problems = append(problems, "go list reports an error for "+p.ImportPath+": "+p.Error.Err)
		}
		if !p.Standard {
			nonStd++
		}
		for _, bad := range forbiddenClosure {
			if p.ImportPath == bad || strings.HasPrefix(p.ImportPath, bad+"/") {
				problems = append(problems, "reaches forbidden package "+p.ImportPath)
			}
		}
	}
	return problems, nonStd
}

// goListDeps runs go list on pkg (a path relative to the working directory)
// and requires want among its dependencies. Any failure is the caller's to
// fail on: a closure that cannot be measured is not a closure that holds.
func goListDeps(t *testing.T, pkg, want string) []listedPackage {
	t.Helper()
	cmd := exec.Command("go", "list", "-e", "-deps", "-json=ImportPath,Standard,Error", pkg)
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -deps failed, so the closure is unmeasured: %v\n%s", err, stderr.String())
	}
	var pkgs []listedPackage
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p listedPackage
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatalf("decode go list output: %v", err)
		}
		pkgs = append(pkgs, p)
	}
	if len(pkgs) < 10 || !slices.ContainsFunc(pkgs, func(p listedPackage) bool {
		return p.ImportPath == want
	}) {
		t.Fatalf("go list -deps %s returned %d packages and not %s itself", pkg, len(pkgs), want)
	}
	return pkgs
}

// LL-20: the door's closure holds no store, fusion, connector, MCP, net/http
// or CUE, and stays inside its package budget. It fails, never skips, when go
// list does not run.
func TestLangClosure(t *testing.T) {
	for _, problem := range closureProblems(goListDeps(t, ".", "github.com/geoffmilleraz/fathom/pkg/lang")) {
		t.Error(problem)
	}
}

// LL-34: the resource-read door holds the same closure. pkg/lang/iac reaches
// no store, fusion, connector, MCP, net/http or CUE, and stays inside the same
// budget (it is a good deal smaller: it links no grammar).
func TestIacClosure(t *testing.T) {
	for _, problem := range closureProblems(goListDeps(t, "./iac", "github.com/geoffmilleraz/fathom/pkg/lang/iac")) {
		t.Error(problem)
	}
}

// LP2-33: the process boundary is a package of its own. It adds only itself to the door's closure beyond the
// standard library, so it holds the same forbidden set, and pkg/lang never reaches it. Its direct imports are
// pkg/lang, pkg/lang/view (the overlay's patch), the read limiter and the standard library.
func TestSuperviseClosure(t *testing.T) {
	const door = "github.com/geoffmilleraz/fathom/pkg/lang"
	const self = door + "/supervise"
	pkgs := goListDeps(t, "./supervise", self)
	forbidden, _ := forbiddenProblems(pkgs)
	for _, problem := range forbidden {
		t.Error(problem)
	}
	inDoor := map[string]bool{}
	for _, p := range goListDeps(t, ".", door) {
		inDoor[p.ImportPath] = true
	}
	if inDoor[self] {
		t.Error("pkg/lang reaches pkg/lang/supervise: the plain Reader must start no process")
	}
	for _, p := range pkgs {
		if p.ImportPath != self && p.ImportPath != door+"/view" && p.ImportPath != door+"/coverage" && p.ImportPath != door+"/pathrules" && p.ImportPath != door+"/deps/tsjsconfig" && !p.Standard && !inDoor[p.ImportPath] && !viewMarkup[p.ImportPath] {
			t.Errorf("pkg/lang/supervise reaches %s, which pkg/lang does not", p.ImportPath)
		}
	}
	cmd := exec.Command("go", "list", "-e", "-f", "{{join .Imports \"\\n\"}}", "./supervise")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list ./supervise: %v", err)
	}
	for _, imp := range strings.Fields(string(out)) {
		if imp != door && imp != door+"/view" && imp != "github.com/geoffmilleraz/fathom/internal/readlimit" && strings.Contains(strings.SplitN(imp, "/", 2)[0], ".") {
			t.Errorf("pkg/lang/supervise imports %s: it is not in the allowed set", imp)
		}
	}
}

// LP2-79: the claim checker imports only pkg/lang, pkg/lang/iac, pkg/lang/coverage and the standard library, so
// dependency arcs reach it as the caller's data. The door never reaches it.
func TestClaimClosure(t *testing.T) {
	const door = "github.com/geoffmilleraz/fathom/pkg/lang"
	const self = door + "/claim"
	pkgs := goListDeps(t, "./claim", self)
	forbidden, _ := forbiddenProblems(pkgs)
	for _, problem := range forbidden {
		t.Error(problem)
	}
	allowed := map[string]bool{self: true}
	for _, dir := range []string{".", "./iac", "./coverage"} {
		for _, p := range goListDeps(t, dir, path.Join(door, dir)) {
			if p.ImportPath == self {
				t.Errorf("%s reaches pkg/lang/claim", dir)
			}
			allowed[p.ImportPath] = true
		}
	}
	for _, p := range pkgs {
		if !p.Standard && !allowed[p.ImportPath] {
			t.Errorf("pkg/lang/claim reaches %s", p.ImportPath)
		}
	}
	cmd := exec.Command("go", "list", "-e", "-f", "{{join .Imports \"\\n\"}}", "./claim")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list ./claim: %v", err)
	}
	direct := []string{door, door + "/iac", door + "/coverage"}
	for _, imp := range strings.Fields(string(out)) {
		if strings.Contains(strings.SplitN(imp, "/", 2)[0], ".") && !slices.Contains(direct, imp) {
			t.Errorf("pkg/lang/claim imports %s: it is not in the allowed set", imp)
		}
	}
}

// LP2-69a: cmd/langdist is a standard-library-only main package. Its closure
// holds nothing outside the standard library but itself, so the wheel builder
// links no network, Python or CUE code.
func TestLangdistClosure(t *testing.T) {
	const self = "github.com/geoffmilleraz/fathom/cmd/langdist"
	pkgs := goListDeps(t, "../../cmd/langdist", self)
	forbidden, _ := forbiddenProblems(pkgs)
	for _, problem := range forbidden {
		t.Error(problem)
	}
	for _, p := range pkgs {
		if p.ImportPath != self && !p.Standard {
			t.Errorf("cmd/langdist reaches %s, which is outside the standard library", p.ImportPath)
		}
	}
}

// LP2-240: the reader of tsconfig extends chains links only the standard library.
func TestTSJSConfigClosure(t *testing.T) {
	const self = "github.com/geoffmilleraz/fathom/pkg/lang/deps/tsjsconfig"
	for _, p := range goListDeps(t, "./deps/tsjsconfig", self) {
		if p.ImportPath != self && !p.Standard {
			t.Errorf("pkg/lang/deps/tsjsconfig reaches %s, which is outside the standard library", p.ImportPath)
		}
	}
}

// viewMarkup is what pkg/lang/view links beyond pkg/lang for LP2-117: the HTML tokenizer of markup.go.
var viewMarkup = map[string]bool{"golang.org/x/net/html": true, "golang.org/x/net/html/atom": true}

// HLP-1 (CH-D5, ESCALATE-26 Q1): the door's budget is pkg/lang's and does not grow. pkg/lang/view holds the
// forbidden set out, and its closure is pkg/lang's closure plus view itself and nothing else, so a consumer of
// view links one package more than a pkg/lang-only consumer, and LP2-72a adds the standard-library-only
// pkg/lang/coverage for the fact catalog. It imports those, the standard library
// and the manifest parsers below, which pkg/lang already links (LBU-6).
func TestViewClosure(t *testing.T) {
	const self = "github.com/geoffmilleraz/fathom/pkg/lang/view"
	viewPkgs := goListDeps(t, "./view", self)
	forbidden, _ := forbiddenProblems(viewPkgs)
	for _, problem := range forbidden {
		t.Error(problem)
	}
	inDoor := map[string]bool{}
	for _, p := range goListDeps(t, ".", "github.com/geoffmilleraz/fathom/pkg/lang") {
		inDoor[p.ImportPath] = true
	}
	const coverage = "github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	inDoor[coverage] = true
	// LP2-134: a standard-library-only leaf, held by TestPathrulesClosure.
	const pathrules = "github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
	inDoor[pathrules] = true
	// LP2-240: a standard-library-only leaf, held by TestTSJSConfigClosure.
	const tsjsconfig = "github.com/geoffmilleraz/fathom/pkg/lang/deps/tsjsconfig"
	inDoor[tsjsconfig] = true
	for _, p := range viewPkgs {
		if p.ImportPath != self && !inDoor[p.ImportPath] && !viewMarkup[p.ImportPath] {
			t.Errorf("pkg/lang/view reaches %s, which pkg/lang does not: the door's package budget would grow", p.ImportPath)
		}
	}
	if len(viewPkgs) != len(inDoor)+len(viewMarkup)+1 {
		t.Errorf("pkg/lang/view links %d packages, want pkg/lang's and coverage's %d, the tokenizer's %d and itself", len(viewPkgs), len(inDoor), len(viewMarkup))
	}
	cmd := exec.Command("go", "list", "-e", "-f", "{{join .Imports \"\\n\"}}", "./view")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list ./view: %v", err)
	}
	for _, imp := range strings.Fields(string(out)) {
		switch imp {
		case "github.com/geoffmilleraz/fathom/pkg/lang", coverage, pathrules, tsjsconfig,
			// pkg/lang already links it. It holds the CUE family hook that reads CUE names.
			"github.com/geoffmilleraz/fathom/internal/langlink",
			// pkg/lang already links it. It holds the Python name scanner.
			"github.com/geoffmilleraz/fathom/internal/extractor",
			// pkg/lang already links it. It splits the image a chart template writes.
			"github.com/geoffmilleraz/fathom/internal/imagepin",
			// pkg/lang already links it. callkeys_python.go walks the Python syntax tree.
			"github.com/geoffmilleraz/fathom/internal/extractor/tsengine",
			"github.com/hashicorp/hcl/v2", "github.com/hashicorp/hcl/v2/hclsyntax", "github.com/zclconf/go-cty/cty",
			"github.com/pelletier/go-toml/v2", "github.com/pelletier/go-toml/v2/unstable", "golang.org/x/mod/modfile", "golang.org/x/mod/module", "gopkg.in/yaml.v3",
			// pkg/lang already links it. Instruction files are parsed as CommonMark, and
			// mentions.go reads code spans with it.
			"github.com/yuin/goldmark", "github.com/yuin/goldmark/ast", "github.com/yuin/goldmark/text",
			// LP2-117: markup.go reads HTML pages with the tokenizer.
			"golang.org/x/net/html":
			continue
		}
		if strings.Contains(strings.SplitN(imp, "/", 2)[0], ".") {
			t.Errorf("pkg/lang/view imports %s: it is not in the allowed set", imp)
		}
	}
}

// LP2-8: graph composition sits above the view door. pkg/depgraph/compose holds
// the forbidden set out, imports only the packages listed here outside the
// standard library, and links nothing those packages do not link.
func TestComposeClosure(t *testing.T) {
	const module = "github.com/geoffmilleraz/fathom/"
	const self = module + "pkg/depgraph/compose"
	allowed := []string{module + "pkg/depgraph", module + "pkg/lang", module + "pkg/lang/deps", module + "pkg/lang/view", "golang.org/x/mod/modfile", "github.com/pelletier/go-toml/v2", module + "pkg/lang/coverage", "github.com/pelletier/go-toml/v2/unstable", module + "pkg/lang/pathrules",
		module + "internal/analysis/testinputs",
		// LP2-170 reads the keys Compose adds dependencies from; view already links it.
		"gopkg.in/yaml.v3"}
	pkgs := goListDeps(t, "../depgraph/compose", self)
	forbidden, _ := forbiddenProblems(pkgs)
	for _, problem := range forbidden {
		t.Error(problem)
	}
	linked := map[string]bool{self: true}
	for _, dep := range []struct{ dir, path string }{
		{"../depgraph", allowed[0]}, {".", allowed[1]}, {"./deps", allowed[2]}, {"./view", allowed[3]}, {allowed[4], allowed[4]}, {allowed[5], allowed[5]}, {"./coverage", allowed[6]}, {allowed[7], allowed[7]}, {"./pathrules", allowed[8]},
		{"../../internal/analysis/testinputs", allowed[9]}, {allowed[10], allowed[10]},
	} {
		for _, p := range goListDeps(t, dep.dir, dep.path) {
			linked[p.ImportPath] = true
		}
	}
	for _, p := range pkgs {
		if !linked[p.ImportPath] {
			t.Errorf("pkg/depgraph/compose reaches %s, which no allowed import does", p.ImportPath)
		}
	}
	cmd := exec.Command("go", "list", "-e", "-f", "{{join .Imports \"\\n\"}}", "../depgraph/compose")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list ../depgraph/compose: %v", err)
	}
	for _, imp := range strings.Fields(string(out)) {
		if strings.Contains(strings.SplitN(imp, "/", 2)[0], ".") && !slices.Contains(allowed, imp) {
			t.Errorf("pkg/depgraph/compose imports %s: not in its allowed set", imp)
		}
	}
}

// LP2-44: pkg/lang/change sits above compose and view. It imports those two,
// pkg/lang for LP2-63a, coverage for LP2-62a, deps for LP2-58a and iac for
// LP2-50e, and links nothing they do not link.
func TestChangeClosure(t *testing.T) {
	const module = "github.com/geoffmilleraz/fathom/"
	const self = module + "pkg/lang/change"
	allowed := []string{module + "pkg/depgraph/compose", module + "pkg/lang", module + "pkg/lang/view", module + "pkg/lang/coverage", module + "pkg/lang/deps", module + "pkg/lang/iac",
		// LP2-63c reads assignment targets; pkg/lang already links the parser.
		module + "internal/extractor/tsengine",
		// LP2-134: the task walk skips the folders git ignores.
		module + "pkg/lang/pathrules",
		// LP2-58b reads the names of LP2-47b and LP2-47c; view already links them.
		module + "internal/extractor"}
	pkgs := goListDeps(t, "./change", self)
	forbidden, _ := forbiddenProblems(pkgs)
	for _, problem := range forbidden {
		t.Error(problem)
	}
	linked := map[string]bool{self: true}
	for _, dep := range []struct{ dir, path string }{{"../depgraph/compose", allowed[0]}, {".", allowed[1]}, {"./view", allowed[2]}, {"./coverage", allowed[3]}, {"./iac", allowed[5]}} {
		for _, p := range goListDeps(t, dep.dir, dep.path) {
			linked[p.ImportPath] = true
		}
	}
	for _, p := range pkgs {
		if !linked[p.ImportPath] {
			t.Errorf("pkg/lang/change reaches %s, which no allowed import does", p.ImportPath)
		}
	}
	cmd := exec.Command("go", "list", "-e", "-f", "{{join .Imports \"\\n\"}}", "./change")
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list ./change: %v", err)
	}
	for _, imp := range strings.Fields(string(out)) {
		if strings.Contains(strings.SplitN(imp, "/", 2)[0], ".") && !slices.Contains(allowed, imp) {
			t.Errorf("pkg/lang/change imports %s: not in its allowed set", imp)
		}
	}
}

// pkg/lang/coverage is a leaf: it imports the standard library only.
func TestCoverageClosure(t *testing.T) {
	const self = "github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	for _, p := range goListDeps(t, "./coverage", self) {
		if !p.Standard && p.ImportPath != self {
			t.Errorf("pkg/lang/coverage reaches %s: only the standard library is allowed", p.ImportPath)
		}
	}
}

// pkg/lang/gittree imports the standard library only, and the door never reaches it.
func TestGitTreeClosure(t *testing.T) {
	const self = "github.com/geoffmilleraz/fathom/pkg/lang/gittree"
	for _, p := range goListDeps(t, "./gittree", self) {
		if !p.Standard && p.ImportPath != self {
			t.Errorf("pkg/lang/gittree reaches %s: only the standard library is allowed", p.ImportPath)
		}
		for _, bad := range []string{"net", "net/http", "os/exec"} {
			if p.ImportPath == bad {
				t.Errorf("pkg/lang/gittree reaches %s: it reads files only", bad)
			}
		}
	}
	for _, p := range goListDeps(t, ".", "github.com/geoffmilleraz/fathom/pkg/lang") {
		if p.ImportPath == self {
			t.Error("pkg/lang reaches pkg/lang/gittree")
		}
	}
}

// The checker itself: each property it guards must fail on a set that breaks
// it, and a clean set must pass.
func TestClosureChecksFailOnBrokenSets(t *testing.T) {
	clean := []listedPackage{{ImportPath: "fmt", Standard: true}, {ImportPath: "github.com/x/y"}}
	if p := closureProblems(clean); len(p) != 0 {
		t.Fatalf("clean set: %v", p)
	}
	for _, bad := range []string{
		"github.com/geoffmilleraz/fathom/internal/store",
		"github.com/geoffmilleraz/fathom/internal/store/sub",
		"github.com/geoffmilleraz/fathom/internal/fusion",
		"github.com/geoffmilleraz/fathom/internal/connector",
		"github.com/geoffmilleraz/fathom/internal/mcp",
		"net/http",
		"cuelang.org/go/cue",
	} {
		if p := closureProblems(append(slices.Clone(clean), listedPackage{ImportPath: bad, Standard: bad == "net/http"})); len(p) == 0 {
			t.Errorf("%s was not caught", bad)
		}
	}
	over := slices.Clone(clean)
	for i := 0; i <= packageBudget; i++ {
		over = append(over, listedPackage{ImportPath: "example.com/p" + strconv.Itoa(i)})
	}
	if p := closureProblems(over); len(p) == 0 {
		t.Error("a set over the budget was not caught")
	}
	if p := closureProblems([]listedPackage{{ImportPath: "x", Error: &struct{ Err string }{"boom"}}}); len(p) == 0 {
		t.Error("a go list error was not caught")
	}
	if p := closureProblems([]listedPackage{{ImportPath: "github.com/geoffmilleraz/fathom/internal/storeless"}}); len(p) != 0 {
		t.Errorf("a name that only shares a prefix was caught: %v", p)
	}
}

// LP2-23: pkg/lang/export is a leaf: it imports the standard library only.
func TestExportClosure(t *testing.T) {
	const self = "github.com/geoffmilleraz/fathom/pkg/lang/export"
	for _, p := range goListDeps(t, "./export", self) {
		if !p.Standard && p.ImportPath != self {
			t.Errorf("pkg/lang/export reaches %s: only the standard library is allowed", p.ImportPath)
		}
	}
}

// LP2-76: the readiness harness runs probes as processes, so it links the
// standard library only.
func TestUsecasesClosure(t *testing.T) {
	const self = "github.com/geoffmilleraz/fathom/examples/usecases"
	for _, p := range goListDeps(t, "../../examples/usecases", self) {
		if !p.Standard && p.ImportPath != self {
			t.Errorf("examples/usecases reaches %s: only the standard library is allowed", p.ImportPath)
		}
	}
}

// LP2-57a: pkg/lang/pathrules is a leaf: it imports the standard library only.
func TestPathrulesClosure(t *testing.T) {
	const self = "github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
	for _, p := range goListDeps(t, "./pathrules", self) {
		if !p.Standard && p.ImportPath != self {
			t.Errorf("pkg/lang/pathrules reaches %s: only the standard library is allowed", p.ImportPath)
		}
	}
}

// LP2-121: pkg/lang/templ links the templ parser and pkg/lang/view, which
// does not link the templ module itself.
func TestTemplClosure(t *testing.T) {
	const self = "github.com/geoffmilleraz/fathom/pkg/lang/templ"
	pkgs := goListDeps(t, "./templ", self)
	forbidden, _ := forbiddenProblems(pkgs)
	for _, problem := range forbidden {
		t.Error(problem)
	}
	allowed := map[string]bool{self: true, "github.com/a-h/templ/parser/v2": true}
	for _, p := range goListDeps(t, "./view", "github.com/geoffmilleraz/fathom/pkg/lang/view") {
		if p.ImportPath == "github.com/a-h/templ/parser/v2" {
			t.Error("pkg/lang/view links the templ parser")
		}
		allowed[p.ImportPath] = true
	}
	for _, p := range pkgs {
		if !p.Standard && !allowed[p.ImportPath] && !strings.HasPrefix(p.ImportPath, "github.com/a-h/parse") &&
			!strings.HasPrefix(p.ImportPath, "github.com/a-h/templ/parser/v2/") {
			t.Errorf("pkg/lang/templ reaches %s, which is not in the allowed set", p.ImportPath)
		}
	}
}
