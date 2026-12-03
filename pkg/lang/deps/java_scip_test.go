package deps

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	scippb "github.com/geoffmilleraz/fathom/third_party/scip"
	"google.golang.org/protobuf/proto"
)

// LX-65 (issue 403): the unique-declaration binding graded against
// scip-java 0.12.3. Two opt-in tests, both changing no reader output:
//
//   - TestJavaScipTruth derives one truth file per subject from a
//     scip-java index (FATHOM_LX65_SCIP: a directory of <name>.scip) and
//     the clean checkouts (FATHOM_LX15_CORPUS), into FATHOM_LX65_TRUTH.
//   - TestJavaScipGrade grades rule S, the reader's own file edges since
//     step 2 (step 1 graded a test-only copy, identical on these subjects:
//     the reading's section 6), and rule W (the LX-15 round 2 candidate)
//     against those truth files. Any rule S disagreement fails it.

const (
	javaTruthNotTree = "not-a-tree-file"
	javaTruthNone    = "none:"
)

// javaTruthRow is one import site's truth (T3 to T5): the importing file,
// the statement's first line, the imported name and its forms, the truth
// (a tree path, javaTruthNotTree, or javaTruthNone plus a cause) and the
// definition document scip-java names, tree file or not.
type javaTruthRow struct {
	Path, Name       string
	Line             int
	Static, Wildcard bool
	Truth, DefDoc    string
}

type javaPinned struct {
	Name, Commit, Scope string
	Files               int
}

func javaPins(t *testing.T) []javaPinned {
	t.Helper()
	data, err := os.ReadFile("../../../calibration/oracles/deps-java/pins.json")
	if err != nil {
		t.Fatal(err)
	}
	var pins struct{ Subjects []javaPinned }
	if err := json.Unmarshal(data, &pins); err != nil {
		t.Fatal(err)
	}
	return pins.Subjects
}

// javaPinnedView opens a clean checkout at its pin and lists its Java
// files, asserting HEAD and the pinned count as TestJavaDevelopmentPool does.
func javaPinnedView(t *testing.T, corpus string, subject javaPinned) (fs.FS, []string) {
	t.Helper()
	head, err := exec.CommandContext(t.Context(), "git", "-C", filepath.Join(corpus, subject.Name), "rev-parse", "HEAD").Output()
	if err != nil || strings.TrimSpace(string(head)) != subject.Commit {
		t.Fatalf("%s: checkout is not the pin", subject.Name)
	}
	view := os.DirFS(filepath.Join(corpus, subject.Name, subject.Scope))
	var files []string
	_ = fs.WalkDir(view, ".", func(name string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && strings.HasSuffix(name, ".java") && !strings.HasPrefix(name, ".git/") {
			files = append(files, name)
		}
		return nil
	})
	if len(files) != subject.Files {
		t.Fatalf("%s: %d files, pinned %d", subject.Name, len(files), subject.Files)
	}
	return view, files
}

// javaStatementEnd is the last line of the import statement opening at
// line: the line of its terminating semicolon.
func javaStatementEnd(lines [][]byte, line int) int {
	for i := line - 1; i < len(lines); i++ {
		if bytes.IndexByte(lines[i], ';') >= 0 {
			return i + 1
		}
	}
	return line
}

// javaScipDescriptor is a scip-java symbol's descriptor ("" for a local).
func javaScipDescriptor(sym string) string {
	parts := strings.SplitN(sym, " ", 5)
	if len(parts) < 5 || parts[0] != "semanticdb" {
		return ""
	}
	return parts[4]
}

func TestJavaScipTruth(t *testing.T) {
	corpus, scipDir, out := os.Getenv("FATHOM_LX15_CORPUS"), os.Getenv("FATHOM_LX65_SCIP"), os.Getenv("FATHOM_LX65_TRUTH")
	if corpus == "" || scipDir == "" || out == "" {
		t.Skip("opt-in LX-65 truth derivation")
	}
	for _, subject := range javaPins(t) {
		view, files := javaPinnedView(t, corpus, subject)
		tracked := map[string]bool{}
		for _, f := range files {
			tracked[f] = true
		}
		raw, err := os.ReadFile(filepath.Join(scipDir, subject.Name+".scip"))
		if errors.Is(err, fs.ErrNotExist) {
			t.Logf("%s: no index, not measured", subject.Name)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		idx := &scippb.Index{}
		if err := proto.Unmarshal(raw, idx); err != nil {
			t.Fatal(err)
		}
		defs := map[string]map[string]bool{} // symbol -> defining documents
		type occ struct {
			line int
			sym  string
		}
		byDoc := map[string][]occ{}
		for _, d := range idx.GetDocuments() {
			doc := d.GetRelativePath()
			byDoc[doc] = nil
			for _, o := range d.GetOccurrences() {
				r := o.GetRange()
				if len(r) < 3 {
					continue
				}
				if o.GetSymbolRoles()&int32(scippb.SymbolRole_Definition) != 0 {
					if defs[o.GetSymbol()] == nil {
						defs[o.GetSymbol()] = map[string]bool{}
					}
					defs[o.GetSymbol()][doc] = true
					continue
				}
				byDoc[doc] = append(byDoc[doc], occ{int(r[0]) + 1, o.GetSymbol()})
			}
		}
		var rows []javaTruthRow
		causes := map[string]int{}
		for _, f := range files {
			src, err := fs.ReadFile(view, f)
			if err != nil {
				t.Fatal(err)
			}
			imports, err := javaImports(t.Context(), src)
			if err != nil {
				t.Fatal(err)
			}
			lines := bytes.Split(src, []byte("\n"))
			occs, indexed := byDoc[f]
			for _, imp := range imports {
				row := javaTruthRow{Path: f, Name: imp.name, Line: imp.line, Static: imp.static, Wildcard: imp.wildcard}
				end := javaStatementEnd(lines, imp.line)
				segments := strings.Split(imp.name, ".")
				last := len(segments)
				if imp.static && !imp.wildcard {
					last--
				}
				// The type segment: the shortest prefix scip-java reads as a
				// top-level type (package descriptors, then Name#).
				want := map[string]int{}
				for i := 1; i <= last; i++ {
					want[strings.Join(segments[:i-1], "/")+"/"+segments[i-1]+"#"] = i
					if i == 1 {
						want[segments[0]+"#"] = 1
					}
				}
				best, sym := 0, ""
				for _, o := range occs {
					if o.line < imp.line || o.line > end {
						continue
					}
					if i, ok := want[javaScipDescriptor(o.sym)]; ok && (best == 0 || i < best) {
						best, sym = i, o.sym
					}
				}
				switch {
				case !indexed:
					row.Truth = javaTruthNone + "no-document"
				case sym == "":
					row.Truth = javaTruthNone + "no-occurrence"
				case len(defs[sym]) > 1:
					row.Truth = javaTruthNone + "ambiguous"
				case len(defs[sym]) == 0:
					row.Truth = javaTruthNotTree
				default:
					for doc := range defs[sym] {
						row.DefDoc = doc
					}
					row.Truth = javaTruthNotTree
					if tracked[row.DefDoc] {
						row.Truth = row.DefDoc
					}
				}
				if strings.HasPrefix(row.Truth, javaTruthNone) {
					causes[row.Truth]++
				}
				rows = append(rows, row)
			}
		}
		slices.SortFunc(rows, func(a, b javaTruthRow) int {
			if c := strings.Compare(a.Path, b.Path); c != 0 {
				return c
			}
			return a.Line - b.Line
		})
		var b bytes.Buffer
		for _, r := range rows {
			fmt.Fprintf(&b, "%s\t%d\t%s\t%t\t%t\t%s\t%s\n", r.Path, r.Line, r.Name, r.Static, r.Wildcard, r.Truth, r.DefDoc)
		}
		if err := os.WriteFile(filepath.Join(out, "truth-"+subject.Name+".tsv"), b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b.Bytes())
		t.Logf("%s: %d documents, %d rows, sha256 %s, no truth %v", subject.Name, len(idx.GetDocuments()), len(rows), hex.EncodeToString(sum[:]), causes)
	}
}

func javaReadTruth(t *testing.T, file string) map[string]javaTruthRow {
	t.Helper()
	f, err := os.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	out := map[string]javaTruthRow{}
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		fields := strings.Split(scanner.Text(), "\t")
		if len(fields) != 7 {
			t.Fatalf("%s: malformed row %q", file, scanner.Text())
		}
		line, err := strconv.Atoi(fields[1])
		if err != nil {
			t.Fatal(err)
		}
		out[fmt.Sprintf("%s:%d", fields[0], line)] = javaTruthRow{Path: fields[0], Line: line, Name: fields[2], Static: fields[3] == "true", Wildcard: fields[4] == "true", Truth: fields[5], DefDoc: fields[6]}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// javaTemplate is a class T mapping registered before the reading: the
// subject's own build file names the tracked template directory and the
// output directory its generated copy is compiled from (issue 403 rulings).
type javaTemplate struct {
	subject, buildFile, template, output string
	evidence                             []string
}

var javaTemplates = []javaTemplate{{
	subject:   "gson",
	buildFile: "gson/pom.xml",
	template:  "gson/src/main/java-templates",
	output:    "gson/target/generated-sources/java-templates",
	evidence: []string{
		"<sourceDirectory>${project.basedir}/src/main/java-templates</sourceDirectory>",
		"<outputDirectory>${project.build.directory}/generated-sources/java-templates</outputDirectory>",
	},
}}

type javaGrade struct {
	Sites, Bound, Self, Agree, Disagree, ClassT, TruthOnly int
	NoTruth                                                map[string]int
	disagreements, noTruthSites, classTSites, truthOnly    []string
	selfSites                                              []string
}

func (g *javaGrade) add(o javaGrade) {
	g.Sites += o.Sites
	g.Bound += o.Bound
	g.Self += o.Self
	g.Agree += o.Agree
	g.Disagree += o.Disagree
	g.ClassT += o.ClassT
	g.TruthOnly += o.TruthOnly
	for k, v := range o.NoTruth {
		g.NoTruth[k] += v
	}
}

func (g javaGrade) noTruth() int {
	n := 0
	for _, v := range g.NoTruth {
		n += v
	}
	return n
}

func (g javaGrade) String() string {
	return fmt.Sprintf("sites=%d bound=%d (self %d, non-self %d) agree=%d disagree=%d class-T=%d no-truth=%d %v truth-only=%d",
		g.Sites, g.Bound+g.Self, g.Self, g.Bound, g.Agree, g.Disagree, g.ClassT, g.noTruth(), g.NoTruth, g.TruthOnly)
}

// TestJavaScipGrade grades rule S and rule W against the scip-java truth
// files (opt-in: FATHOM_LX15_CORPUS, the clean checkouts; FATHOM_LX65_TRUTH,
// the directory TestJavaScipTruth wrote). Gates G1 and G2 (issue 403) are
// computed for rule S and logged; the reading records them.
func TestJavaScipGrade(t *testing.T) {
	corpus, truthDir := os.Getenv("FATHOM_LX15_CORPUS"), os.Getenv("FATHOM_LX65_TRUTH")
	if corpus == "" || truthDir == "" {
		t.Skip("opt-in LX-65 scip-java grade")
	}
	reader, err := New(TrustUnmeasured("java"))
	if err != nil {
		t.Fatal(err)
	}
	pooled := map[string]*javaGrade{"S": {NoTruth: map[string]int{}}, "W": {NoTruth: map[string]int{}}}
	minimumSites, minimumSubjects, sitesAll, boundS := 0, 0, 0, 0
	for _, subject := range javaPins(t) {
		view, files := javaPinnedView(t, corpus, subject)
		// A subject whose build could not run has no truth file: both
		// rules still run, and every site they bind is no truth, cause
		// "not-measured" (never a pass).
		var truth map[string]javaTruthRow
		raw, err := os.ReadFile(filepath.Join(truthDir, "truth-"+subject.Name+".tsv"))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			t.Logf("%s: no truth file, not measured", subject.Name)
		case err != nil:
			t.Fatal(err)
		default:
			sum := sha256.Sum256(raw)
			truth = javaReadTruth(t, filepath.Join(truthDir, "truth-"+subject.Name+".tsv"))
			t.Logf("%s: truth file sha256 %s, %d rows", subject.Name, hex.EncodeToString(sum[:]), len(truth))
		}
		var templates []javaTemplate
		for _, tpl := range javaTemplates {
			if tpl.subject != subject.Name {
				continue
			}
			build, err := fs.ReadFile(view, tpl.buildFile)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range tpl.evidence {
				if !bytes.Contains(build, []byte(e)) {
					t.Fatalf("%s: class T mapping unproven: %s lacks %q", subject.Name, tpl.buildFile, e)
				}
			}
			templates = append(templates, tpl)
		}
		inputs := make([]Input, 0, len(files))
		for _, f := range files {
			inputs = append(inputs, Input{Path: f})
		}
		read, err := reader.ReadFiles(t.Context(), view, inputs)
		if err != nil {
			t.Fatal(err)
		}
		edges := map[string]string{}
		for _, fd := range read {
			for _, e := range fd.Edges {
				if e.Resolution == ResolvedFile {
					edges[fmt.Sprintf("%s:%d", fd.Path, e.Line)] = e.To
				}
			}
		}
		repo := repositoryFS{view: view, java: &javaTree{}}
		tree := repo.javaTree(t.Context())
		if tree.limit {
			t.Fatalf("%s: tree read limit", subject.Name)
		}
		t.Logf("%s: tree gapAll=%v gapPackages=%v", subject.Name, tree.gapAll, slices.Sorted(maps.Keys(tree.gapPackages)))
		grades := map[string]*javaGrade{"S": {NoTruth: map[string]int{}}, "W": {NoTruth: map[string]int{}}}
		for _, f := range files {
			src, code := readSource(repo, f)
			if code != "" {
				t.Fatalf("%s: %s", f, code)
			}
			imports, err := javaImports(t.Context(), src)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range imports {
				site := fmt.Sprintf("%s:%d", f, imp.line)
				row, ok := truth[site]
				if truth == nil {
					row, ok = javaTruthRow{Path: f, Line: imp.line, Name: imp.name, Truth: javaTruthNone + "not-measured"}, true
				}
				if !ok || row.Name != imp.name {
					t.Fatalf("%s: %s has no truth row for %s", subject.Name, site, imp.name)
				}
				toS := edges[site]
				toW := tree.uniqueDeclaration(imp)
				for _, v := range []struct {
					name, to string
				}{{"S", toS}, {"W", toW}} {
					g := grades[v.name]
					g.Sites++
					line := fmt.Sprintf("%s %s %s -> %s (scip-java %s %s)", site, imp.name, formJava(imp), v.to, row.Truth, row.DefDoc)
					if v.to == "" {
						// A self truth is no file edge: the reader states none.
						if !strings.HasPrefix(row.Truth, javaTruthNone) && row.Truth != javaTruthNotTree && row.Truth != f {
							g.TruthOnly++
							g.truthOnly = append(g.truthOnly, line)
						}
						continue
					}
					if v.to == f {
						g.Self++
						g.selfSites = append(g.selfSites, line)
						continue
					}
					g.Bound++
					switch {
					case strings.HasPrefix(row.Truth, javaTruthNone):
						g.NoTruth[strings.TrimPrefix(row.Truth, javaTruthNone)]++
						g.noTruthSites = append(g.noTruthSites, line)
					case row.Truth == v.to:
						g.Agree++
					case row.Truth == javaTruthNotTree && javaClassT(templates, v.to, row.DefDoc):
						g.ClassT++
						g.classTSites = append(g.classTSites, line)
					default:
						g.Disagree++
						g.disagreements = append(g.disagreements, line)
					}
				}
			}
		}
		for _, v := range []string{"S", "W"} {
			g := grades[v]
			t.Logf("%s rule %s: %v", subject.Name, v, *g)
			for _, l := range g.disagreements {
				t.Logf("%s rule %s disagree: %s", subject.Name, v, l)
			}
			for _, l := range g.noTruthSites {
				t.Logf("%s rule %s no-truth: %s", subject.Name, v, l)
			}
			for _, l := range g.classTSites {
				t.Logf("%s rule %s class-T: %s", subject.Name, v, l)
			}
			for _, l := range g.selfSites {
				t.Logf("%s rule %s self: %s", subject.Name, v, l)
			}
			for _, l := range g.truthOnly {
				t.Logf("%s rule %s truth-only: %s", subject.Name, v, l)
			}
			pooled[v].add(*g)
		}
		s := grades["S"]
		sitesAll += s.Sites
		boundS += s.Bound
		graded := s.Agree + s.Disagree
		counts := s.Bound > 0 && s.noTruth()*10 <= s.Bound
		if counts {
			minimumSites += graded
			if graded >= 300 {
				minimumSubjects++
			}
		}
		t.Logf("%s rule S: graded %d, no truth %d of %d bound, counts toward minimums: %v", subject.Name, graded, s.noTruth(), s.Bound, counts)
	}
	for _, v := range []string{"S", "W"} {
		t.Logf("pooled rule %s: %v", v, *pooled[v])
	}
	s := pooled["S"]
	t.Logf("G1: disagree=%d, class T=%d (%.4f of %d bound), graded toward minimum=%d on %d subjects with at least 300", s.Disagree, s.ClassT, float64(s.ClassT)/float64(max(s.Bound, 1)), s.Bound, minimumSites, minimumSubjects)
	if s.Disagree > 0 {
		t.Errorf("G1: %d rule S disagreements", s.Disagree)
	}
	t.Logf("G2: rule S binds %d of %d import sites (%.4f; with self sites %d)", boundS, sitesAll, float64(boundS)/float64(max(sitesAll, 1)), s.Bound+s.Self)
}

func formJava(imp javaImport) string {
	switch {
	case imp.static && imp.wildcard:
		return "static-wildcard"
	case imp.static:
		return "static"
	case imp.wildcard:
		return "wildcard"
	}
	return "single"
}

// javaClassT reports whether a bound site whose scip-java definition
// document lies outside the tree is class T: the document is the
// generated copy, under a registered output directory, of the bound
// tracked template.
func javaClassT(templates []javaTemplate, bound, defDoc string) bool {
	for _, tpl := range templates {
		rel, ok := strings.CutPrefix(bound, tpl.template+"/")
		if ok && defDoc == tpl.output+"/"+rel {
			return true
		}
	}
	return false
}

// TestJavaDevelopmentDeterminism (B3): the reader's output over the pinned
// subjects is byte-identical on two runs and from a second checkout path
// (opt-in: FATHOM_LX15_CORPUS and FATHOM_LX65_CORPUS2, two directories of
// clean checkouts at the pins).
func TestJavaDevelopmentDeterminism(t *testing.T) {
	first, second := os.Getenv("FATHOM_LX15_CORPUS"), os.Getenv("FATHOM_LX65_CORPUS2")
	if first == "" || second == "" {
		t.Skip("opt-in LX-65 determinism check")
	}
	reader, err := New(TrustUnmeasured("java"))
	if err != nil {
		t.Fatal(err)
	}
	read := func(corpus string, subject javaPinned) []byte {
		view, files := javaPinnedView(t, corpus, subject)
		inputs := make([]Input, 0, len(files))
		for _, f := range files {
			inputs = append(inputs, Input{Path: f})
		}
		out, err := reader.ReadFiles(t.Context(), view, inputs)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, subject := range javaPins(t) {
		a, b, c := read(first, subject), read(first, subject), read(second, subject)
		if !bytes.Equal(a, b) || !bytes.Equal(a, c) {
			t.Fatalf("%s: output differs across runs or checkout paths", subject.Name)
		}
		sum := sha256.Sum256(a)
		t.Logf("%s: %d bytes, sha256 %s, identical on two runs and two paths", subject.Name, len(a), hex.EncodeToString(sum[:]))
	}
}
