package deps_test

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-57 count before build. Opt-in: it needs the four pinned TypeScript
// subjects checked out outside the repository, one clean checkout per subject
// name.
//
//	FATHOM_DEP_TSJS_GAIN=<dir holding one clean checkout per subject name>
//
// Per pin it prints (1) written import and embed sites, (2) sites decided
// today, (3) sites rules 1 to 6 of the LX-57 design note would decide, the
// rule 3 byte guard with its declare-module hits split into relative and bare
// names, the gain with rule 3 removed (the admitted options neutralised in an
// in-memory copy of each config whose rule 2 probes pass), and the undecided
// pool by unknown code. It asserts nothing about the size of any number.

type tsjsGainSite struct {
	edges []deps.Edge
	codes []string
}

// tsjsGainSites keys one site per distinct (file, line, raw operand) carried
// by an import or embed edge or by a line-bearing unknown with a raw operand.
func tsjsGainSites(files []deps.FileDeps) map[string]*tsjsGainSite {
	sites := make(map[string]*tsjsGainSite)
	site := func(file string, line int, raw string) *tsjsGainSite {
		key := fmt.Sprintf("%s\x00%d\x00%s", file, line, raw)
		if sites[key] == nil {
			sites[key] = &tsjsGainSite{}
		}
		return sites[key]
	}
	for _, f := range files {
		for _, e := range f.Edges {
			if e.Kind == deps.KindImport || e.Kind == deps.KindEmbed {
				s := site(f.Path, e.Line, e.Raw)
				s.edges = append(s.edges, e)
			}
		}
	}
	for _, f := range files {
		for _, u := range f.Unknowns {
			if u.Line > 0 && u.Raw != "" {
				s := site(f.Path, u.Line, u.Raw)
				s.codes = append(s.codes, string(u.Code))
			}
		}
	}
	return sites
}

// tsjsGainDecided: one edge and no unknown, or one npm: edge whose only
// unknown is external-unpinned (a definite absence).
func tsjsGainDecided(s *tsjsGainSite) bool {
	if len(s.edges) != 1 {
		return false
	}
	if len(s.codes) == 0 {
		return true
	}
	return strings.HasPrefix(s.edges[0].To, "npm:") && len(s.codes) == 1 &&
		s.codes[0] == string(deps.UnknownExternalUnpinned)
}

// tsjsGainScheme is the scheme of a decided site's edge target, or "tree"
// for a tree file.
func tsjsGainScheme(s *tsjsGainSite) string {
	if scheme, _, ok := strings.Cut(s.edges[0].To, ":"); ok {
		return scheme
	}
	return "tree"
}

func tsjsGainNPM(s *tsjsGainSite) bool {
	return tsjsGainDecided(s) && strings.HasPrefix(s.edges[0].To, "npm:")
}

// tsjsGainPool names an undecided site by its unknown codes and, when it
// has one, the scheme of its single edge target.
func tsjsGainPool(s *tsjsGainSite) string {
	edge := fmt.Sprintf("%d edges", len(s.edges))
	if len(s.edges) == 1 {
		edge = "one edge"
		if scheme, _, ok := strings.Cut(s.edges[0].To, ":"); ok {
			edge = "one " + scheme + ": edge"
		}
	}
	if len(s.codes) == 0 {
		return "no unknown, " + edge
	}
	codes := slices.Clone(s.codes)
	slices.Sort(codes)
	return strings.Join(slices.Compact(codes), "+") + ", " + edge
}

// tsjsGainUnpinned: one edge whose only unknown is external-unpinned, left
// undecided by the site rule because the edge is not npm: (a node: builtin).
func tsjsGainUnpinned(s *tsjsGainSite) bool {
	return !tsjsGainDecided(s) && len(s.edges) == 1 && len(s.codes) == 1 &&
		s.codes[0] == string(deps.UnknownExternalUnpinned)
}

// tsjsGainOverlay serves rewritten bytes for named files and the checkout for
// everything else. Rewrites keep the byte length.
type tsjsGainOverlay struct {
	base  fs.FS
	files map[string][]byte
}

type tsjsGainFile struct {
	fs.File
	r *bytes.Reader
}

func (f tsjsGainFile) Read(p []byte) (int, error) { return f.r.Read(p) }

func (o tsjsGainOverlay) Open(name string) (fs.File, error) {
	f, err := o.base.Open(name)
	if data, ok := o.files[name]; ok && err == nil {
		return tsjsGainFile{f, bytes.NewReader(data)}, nil
	}
	return f, err
}

var (
	tsjsGainHelpers  = regexp.MustCompile(`"importHelpers"(\s*:\s*true)`)
	tsjsGainTypes    = regexp.MustCompile(`"types"(\s*:\s*\[([^\]]*)\])`)
	tsjsGainAlias    = regexp.MustCompile(`"(paths|baseUrl)"\s*:`)
	tsjsGainExtends  = regexp.MustCompile(`"(extends|references)"\s*:`)
	tsjsGainDeclare  = regexp.MustCompile(`declare\s+module\s*(?:(['"])([^'"]*)['"])?`)
	tsjsGainTypeName = regexp.MustCompile(`"([^"]*)"`)
)

type tsjsGainTree struct {
	blobs      map[string]string // tracked regular blob path to mode
	links      int               // tracked symlinks and Git links
	moduleHits []string          // TypeScript-family files with the bytes "module"
	declRel    int               // declare module '<relative>'
	declBare   int               // declare module '<bare>'
	declOther  int               // declare module with no quoted name
	declFiles  int
	manifests  map[string]bool // tracked package.json names
	nodeMods   bool            // any tracked path under a node_modules segment
}

func tsjsGainScan(t *testing.T, root, commit string) tsjsGainTree {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "ls-tree", "-rz", commit)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ls-tree: %v", err)
	}
	tree := tsjsGainTree{blobs: map[string]string{}, manifests: map[string]bool{}}
	for line := range bytes.SplitSeq(out, []byte{0}) {
		meta, name, ok := bytes.Cut(line, []byte{'\t'})
		if !ok {
			continue
		}
		file, mode := string(name), string(meta[:6])
		if slices.Contains(strings.Split(file, "/"), "node_modules") {
			tree.nodeMods = true
		}
		switch mode {
		case "120000", "160000":
			tree.links++
			continue
		case "100644", "100755":
		default:
			continue
		}
		tree.blobs[file] = mode
		data := func() []byte {
			b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		if path.Base(file) == "package.json" {
			var m struct{ Name string }
			if json.Unmarshal(data(), &m) == nil && m.Name != "" {
				tree.manifests[m.Name] = true
			}
		}
		if !slices.ContainsFunc([]string{".ts", ".tsx", ".mts", ".cts"}, func(s string) bool { return strings.HasSuffix(file, s) }) {
			continue
		}
		b := data()
		if !bytes.Contains(b, []byte("module")) {
			continue
		}
		tree.moduleHits = append(tree.moduleHits, file)
		hits := tsjsGainDeclare.FindAllSubmatch(b, -1)
		if len(hits) > 0 {
			tree.declFiles++
		}
		for _, h := range hits {
			switch name := string(h[2]); {
			case h[1] == nil:
				tree.declOther++
			case strings.HasPrefix(name, ".") || strings.HasPrefix(name, "/"):
				tree.declRel++
			default:
				tree.declBare++
			}
		}
	}
	return tree
}

// tsjsGainPackage returns the package part of a types entry, or "" when the
// entry is outside rule 1's package-name grammar.
func tsjsGainPackage(entry string) string {
	parts := strings.Split(entry, "/")
	n := 1
	if strings.HasPrefix(entry, "@") {
		n = 2
	}
	if len(parts) < n || entry != strings.ToLower(entry) || strings.ContainsAny(entry, `*\`) {
		return ""
	}
	for _, p := range parts {
		if p == "" || p == "." || p == ".." {
			return ""
		}
	}
	return strings.Join(parts[:n], "/")
}

func TestTSJSAdmissionGainCount(t *testing.T) {
	root := os.Getenv("FATHOM_DEP_TSJS_GAIN")
	if root == "" {
		t.Skip("set FATHOM_DEP_TSJS_GAIN to count the LX-57 gain on the pinned TypeScript subjects")
	}
	root = tsjsRequiredPath(t, "FATHOM_DEP_TSJS_GAIN")
	data, err := os.ReadFile(filepath.Join(tsjsOracleDir, "pins.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pins struct{ Subjects []tsjsSubject }
	if err := json.Unmarshal(data, &pins); err != nil {
		t.Fatal(err)
	}
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	var total struct{ files, sites, today, rules, diag, diagUnpinned int }
	pools := make(map[string]map[string]int)
	for _, s := range pins.Subjects {
		if s.Dialect != "typescript" {
			continue
		}
		checkout := filepath.Join(root, s.Name)
		selection := tsjsSelection(t, s, checkout)
		files := tsjsReadCorpus(t, reader, checkout, s.Dialect, selection)
		sites := tsjsGainSites(files)
		tree := tsjsGainScan(t, checkout, s.Commit)
		guard := tree.links > 0 || len(tree.moduleHits) > 0

		today, npm := 0, 0
		pool, schemes := make(map[string]int), make(map[string]int)
		for _, site := range sites {
			switch {
			case tsjsGainNPM(site):
				today, npm = today+1, npm+1
			case tsjsGainDecided(site):
				today++
			default:
				pool[tsjsGainPool(site)]++
			}
		}
		pools[s.Name] = pool

		// Rule 2 diagnostic: neutralise each admitted option in a config
		// whose probes pass, keeping the byte length, and read again.
		overlay := tsjsGainOverlay{base: os.DirFS(checkout), files: map[string][]byte{}}
		for _, file := range slices.Sorted(maps.Keys(tree.blobs)) {
			if path.Base(file) != "tsconfig.json" {
				continue
			}
			b, err := os.ReadFile(filepath.Join(checkout, filepath.FromSlash(file)))
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			admitted := true
			if tsjsGainHelpers.Match(b) {
				names = append(names, "tslib")
			}
			if m := tsjsGainTypes.FindSubmatch(b); m != nil {
				for _, e := range tsjsGainTypeName.FindAllSubmatch(m[2], -1) {
					p := tsjsGainPackage(string(e[1]))
					if p == "" {
						admitted = false
						continue
					}
					names = append(names, p, "@types/"+strings.TrimPrefix(strings.ReplaceAll(p, "/", "__"), "@"))
				}
			}
			if len(names) == 0 {
				continue
			}
			absent := !tree.nodeMods
			for _, n := range names {
				absent = absent && !tree.manifests[n]
			}
			alias, extends := tsjsGainAlias.Match(b), tsjsGainExtends.Match(b)
			rule2 := admitted && absent && !alias && !extends
			t.Logf("LX-57 option config %s %s: probes %v (names %v, extends or references %v, paths or baseUrl %v)",
				s.Name, file, rule2, names, extends, alias)
			if !rule2 {
				continue
			}
			rewritten := tsjsGainHelpers.ReplaceAll(b, []byte(`"importHelperz"$1`))
			rewritten = tsjsGainTypes.ReplaceAll(rewritten, []byte(`"typez"$1`))
			overlay.files[file] = rewritten
		}
		diag, diagUnpinned := today, 0
		diagPool := maps.Clone(pool)
		if len(overlay.files) > 0 {
			inputs := make([]deps.Input, 0, len(selection))
			for _, name := range selection {
				inputs = append(inputs, deps.Input{Path: name, Dialect: s.Dialect})
			}
			after, err := reader.ReadFiles(t.Context(), overlay, inputs)
			if err != nil {
				t.Fatal(err)
			}
			diag, diagPool = 0, make(map[string]int)
			for _, site := range tsjsGainSites(after) {
				switch {
				case tsjsGainDecided(site):
					diag++
					schemes[tsjsGainScheme(site)]++
				default:
					if tsjsGainUnpinned(site) {
						diagUnpinned++
					}
					diagPool[tsjsGainPool(site)]++
				}
			}
		}

		// Rule 3 refuses absence everywhere in a guarded root, so a site
		// decided today by an npm: absence is no longer decided; nothing is
		// admitted. Otherwise rules 1 to 6 decide what the diagnostic does.
		rules := today - npm
		if !guard {
			rules = diag
		}
		t.Logf("LX-57 count %s %s: files %d, (1) sites %d, (2) decided today %d (npm: %d), (3) rules 1-6 %d, gain %d",
			s.Name, s.Commit, len(files), len(sites), today, npm, rules, rules-today)
		t.Logf("LX-57 guard %s: fires %v, TypeScript-family files with the bytes module %d, files with declare module %d, declare module hits relative %d bare %d unnamed %d, symlinks or Git links %d",
			s.Name, guard, len(tree.moduleHits), tree.declFiles, tree.declRel, tree.declBare, tree.declOther, tree.links)
		t.Logf("LX-57 diagnostic without rule 3 %s: decided %d, gain %d, of the undecided, edges whose only unknown is external-unpinned %d",
			s.Name, diag, diag-today, diagUnpinned)
		if len(overlay.files) > 0 {
			for _, site := range sites {
				if tsjsGainDecided(site) {
					schemes[tsjsGainScheme(site)]--
				}
			}
		}
		for _, k := range slices.Sorted(maps.Keys(schemes)) {
			if schemes[k] != 0 {
				t.Logf("LX-57 diagnostic gain %s by decided target scheme %s: %d", s.Name, k, schemes[k])
			}
		}
		if len(tree.moduleHits) <= 3 {
			t.Logf("LX-57 guard %s files: %v", s.Name, tree.moduleHits)
		}
		for _, k := range slices.Sorted(maps.Keys(diagPool)) {
			t.Logf("LX-57 diagnostic undecided %s %s: %d", s.Name, k, diagPool[k])
		}
		total.files += len(files)
		total.sites += len(sites)
		total.today += today
		total.rules += rules
		total.diag += diag
		total.diagUnpinned += diagUnpinned
	}
	for _, name := range slices.Sorted(maps.Keys(pools)) {
		pool := pools[name]
		keys := slices.SortedFunc(maps.Keys(pool), func(a, b string) int {
			return cmp.Or(cmp.Compare(pool[b], pool[a]), cmp.Compare(a, b))
		})
		for _, k := range keys {
			t.Logf("LX-57 undecided %s %s: %d", name, k, pool[k])
		}
	}
	undecided := total.sites - total.today
	t.Logf("LX-57 total: files %d, (1) %d, (2) %d, (3) %d, gain %d, floor %.1f (20 percent of %d)",
		total.files, total.sites, total.today, total.rules, total.rules-total.today, float64(undecided)/5, undecided)
	t.Logf("LX-57 total diagnostic without rule 3: decided %d, gain %d, %d further undecided sites are one edge whose only unknown is external-unpinned",
		total.diag, total.diag-total.today, total.diagUnpinned)
}
