package lang_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/langclass"
	"github.com/geoffmilleraz/fathom/internal/langroute"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const dialectsDir = "../../internal/extractor/dialects"

// fixture is one dialect fixture file under its dialect's testdata directory,
// named by its path inside that directory.
type fixture struct {
	dir, rel string
	src      []byte
}

// dialectFixtures reads every fixture of every built-in dialect (a file under
// dialects/<id>/testdata that is not a golden), sorted.
func dialectFixtures(t *testing.T) []fixture {
	t.Helper()
	var out []fixture
	err := filepath.WalkDir(dialectsDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.Contains(p, "/testdata/") || strings.HasSuffix(p, ".golden.json") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		parts := strings.SplitN(strings.TrimPrefix(p, dialectsDir+"/"), "/testdata/", 2)
		out = append(out, fixture{dir: parts[0], rel: parts[1], src: b})
		return nil
	})
	if err != nil || len(out) < 300 {
		t.Fatalf("read %d dialect fixtures: %v", len(out), err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].dir+"/"+out[i].rel < out[j].dir+"/"+out[j].rel })
	return out
}

// ownSamples are the dialects whose fixtures are not named the way a
// repository names the file (the dialect claims Cargo.toml, a fixture is
// basic.toml), so each gets a sample under the path that claims it.
var ownSamples = map[string]struct{ path, src string }{
	"cargo":            {"Cargo.toml", "[package]\nname = \"x\"\nversion = \"0.1.0\"\n\n[dependencies]\nserde = \"1\"\n"},
	"circleci":         {".circleci/config.yml", "version: 2.1\njobs:\n  build:\n    docker:\n      - image: cimg/base:2020.01\n    steps:\n      - checkout\nworkflows:\n  main:\n    jobs:\n      - build\n"},
	"compile-commands": {"compile_commands.json", `[{"directory":"/b","command":"cc -c a.c","file":"a.c"}]`},
	"composer":         {"composer.json", `{"name":"a/b","require":{"php":">=8.0"}}`},
	"git-hooks-config": {".pre-commit-config.yaml", "repos:\n- repo: https://example.com/hooks\n  rev: v1\n  hooks:\n  - id: lint\n"},
	"github-actions":   {".github/workflows/ci.yml", "name: ci\non: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo\n"},
	"gitlab-ci":        {".gitlab-ci.yml", "stages:\n  - build\nbuild-job:\n  stage: build\n  script:\n    - make\n"},
	"generic-json":     {"data.json", `{"a": 1}`},
	"generic-toml":     {"data.toml", "a = 1\n"},
	"go":               {"a/a.go", "package a\n\nfunc F() { G() }\n\nfunc G() {}\n"},
	"go-mod":           {"go.mod", "module example.com/m\n\ngo 1.22\n\nrequire example.com/x v1.0.0\n"},
	"kustomize":        {"kustomization.yaml", "resources:\n- deploy.yaml\n"},
	"maven":            {"pom.xml", `<project><modelVersion>4.0.0</modelVersion><groupId>g</groupId><artifactId>a</artifactId><version>1</version></project>`},
	"meson":            {"meson.build", "project('p', 'c')\nexecutable('e', 'e.c')\n"},
	"package-json":     {"package.json", `{"name":"web","version":"1.0.0","scripts":{"build":"tsc"}}`},
	"python-packaging": {"pyproject.toml", "[project]\nname = \"x\"\nversion = \"1\"\n"},
	"unity-asmdef":     {"Assets/Core.asmdef", `{"name":"Core","references":[]}`},
	"go-template":      {"ui/a.gotmpl", "{{ define \"a\" }}{{ template \"b\" . }}{{ end }}\n"},
	"templ":            {"ui/a.templ", "package ui\n\ntempl A() {\n\t<p>x</p>\n}\n"},
}

// F3: Dialects lists what Extract can read. Each listed dialect reads a sample
// of its own (a fixture, or a sample under the path that claims it) and the
// file is not skipped. The test is about what a read says, so its Reader has no
// read deadline (the test-only seam): a cold read that compiles a grammar can
// pass the product's 30 seconds under a loaded race-detector run.
func TestEveryListedDialectReadsASampleOfItsOwn(t *testing.T) {
	r := newReader(t, lang.WithoutReadDeadline())
	fixtures := dialectFixtures(t)
	for _, d := range r.Dialects() {
		var read bool
		var tried []string
		if s, ok := ownSamples[d.ID]; ok {
			got := extract(t, r, s.path, s.src)
			read = got.Dialect == d.ID && got.Skipped == ""
			tried = append(tried, s.path+" -> "+got.Dialect+"/"+got.Skipped)
		} else {
			for _, f := range fixtures {
				if f.dir != d.ID {
					continue
				}
				got, err := r.Extract(context.Background(), lang.File{Path: f.rel, Src: f.src})
				if err != nil {
					t.Fatal(err)
				}
				if read = got.Dialect == d.ID && got.Skipped == ""; read {
					break
				}
				tried = append(tried, f.rel+" -> "+got.Dialect+"/"+got.Skipped)
			}
		}
		if !read {
			t.Errorf("Dialects lists %s (level %s) but Extract reads none of its samples: %v", d.ID, d.Level, tried)
		}
	}
}

// A dialect the product refuses, or only the product reads, is not listed, and
// a sample of its own is skipped or read by another reader.
func TestDialectsOmitsWhatTheDoorCannotRead(t *testing.T) {
	listed := map[string]bool{}
	for _, d := range newReader(t).Dialects() {
		listed[d.ID] = true
	}
	for _, id := range []string{"swift", "tcl", "vimscript", "fathom-config", "fathom-plan-rows", "fathom-concerns", "fathom-layer-packs"} {
		if listed[id] {
			t.Errorf("Dialects lists %s, which Extract cannot read", id)
		}
	}
	if !listed["go"] || !listed["terraform"] || !listed["python"] {
		t.Errorf("Dialects lost a readable dialect: %v", listed)
	}
}

// N4: Dialects lists the generic readers, and a JSON or TOML file no dialect
// claims names the reader that read it.
func TestGenericReadersAreNamedDialects(t *testing.T) {
	r := newReader(t)
	listed := map[string]lang.DialectInfo{}
	for _, d := range r.Dialects() {
		listed[d.ID] = d
	}
	for id, want := range map[string]string{"generic-json": ".json", "generic-toml": ".toml"} {
		d, ok := listed[id]
		if !ok || d.Level != lang.LevelUnmeasured || len(d.Matches) != 1 || d.Matches[0] != want {
			t.Errorf("Dialects()[%s] = %+v", id, d)
		}
	}
	for path, want := range map[string]string{"x/data.json": "generic-json", "x/c.toml": "generic-toml", "envoy.json": "generic-json", "kong.json": "generic-json"} {
		got := extract(t, r, path, `{"a": 1}`)
		if path == "x/c.toml" {
			got = extract(t, r, path, "a = 1\n")
		}
		if got.Dialect != want || got.Skipped != "" || got.Level != lang.LevelUnmeasured {
			t.Errorf("%s: dialect %q skipped %q level %q, want %s", path, got.Dialect, got.Skipped, got.Level, want)
		}
	}
	// A pack may not take a generic reader's id.
	fsys := sampleFS(t)
	fsys["dialects/generic-json/dialect.json"] = &fstest.MapFile{Data: []byte(strings.NewReplacer(`"widget-spec"`, `"generic-json"`, "WidgetDef", "GenDef", `"**/*.widget.json"`, `"**/*.gen.json"`).Replace(string(fsys["dialects/widget-spec/dialect.json"].Data)))}
	fsys["dialects/generic-json/doc.json"] = fsys["dialects/widget-spec/doc.json"]
	if _, err := lang.New(lang.WithDialects(fsys)); err == nil {
		t.Error("a pack took the id generic-json")
	}
}

// F4 and F5: every symbol of every dialect fixture carries a Canonical value,
// but for the kinds extractor.HasNoCanonical lists with a reason, and every
// reference names an edge and a ToKey that is a symbol of the file or empty.
//
// The test is about what a read says, not how long it takes, so its Reader has
// no read deadline (the test-only seam): under a loaded race-detector run a read
// can pass the product's 30 seconds, and the answer it then gets says nothing
// about the dialect. A read that passed its deadline is skipped read-deadline,
// so a result with no skip reason is always a read, and the test asserts that
// under the seam no read is abandoned.
func TestFixturesHoldTheResultContract(t *testing.T) {
	r := newReader(t, lang.WithoutReadDeadline())
	empty := map[string]bool{}
	factsKeyed := 0
	var abandoned []string
	var slowest time.Duration
	var slowestPath string
	scan := func(path string, src []byte) {
		start := time.Now()
		got, err := r.Extract(context.Background(), lang.File{Path: path, Src: src})
		if took := time.Since(start); took > slowest {
			slowest, slowestPath = took, path
		}
		if err != nil {
			t.Fatal(err)
		}
		if lang.Abandoned(got) {
			abandoned = append(abandoned, path)
		}
		// Dialect and Level agree with Skipped: a file something read names it and
		// has a level, and a skipped file has no level.
		if got.Skipped == "" && (got.Dialect == "" || got.Level == "") {
			t.Errorf("%s was read (dialect %q, level %q) and is missing one", path, got.Dialect, got.Level)
		}
		if got.Skipped != "" && got.Level != "" {
			t.Errorf("%s was skipped (%s) and carries level %q", path, got.Skipped, got.Level)
		}
		keys, names := map[string]bool{}, map[string]bool{}
		for _, s := range got.Symbols {
			keys[s.Key] = true
			names[s.Name] = true
			if s.Canonical == "" {
				empty[s.Kind] = true
			}
		}
		for _, fact := range got.Facts {
			// A fact names its entity by Key, as a reference's From does: a Name
			// that is no Key is the same entity read by the wrong name.
			if !keys[fact.Entity] && names[fact.Entity] {
				t.Errorf("%s: fact %+v names its entity by Name, not by Key", path, fact)
			}
			if fact.Entity != "" && keys[fact.Entity] {
				factsKeyed++
			}
		}
		for _, ref := range got.References {
			if ref.Edge == "" || ref.Line < 0 {
				t.Errorf("%s: reference %+v has no edge or a negative line", path, ref)
			}
			if ref.ToKey != "" && !keys[ref.ToKey] {
				t.Errorf("%s: reference %+v names a ToKey that is no symbol's Key", path, ref)
			}
			if ref.ToKey != "" && ref.Strategy != "" {
				t.Errorf("%s: cross-file reference %+v carries a ToKey", path, ref)
			}
		}
	}
	for _, f := range dialectFixtures(t) {
		scan(f.rel, f.src)
	}
	for _, s := range ownSamples {
		scan(s.path, []byte(s.src))
	}
	scan("data.json", []byte(`{"a": 1}`))
	scan("data.toml", []byte("a = 1\n[t]\nb = 2\n"))
	scan("a/a.go", []byte("package a\n\ntype T struct{ F int }\ntype I interface{ M() }\nconst C = 1\nvar V = 2\nfunc (T) M() {}\nfunc F() {}\n"))
	t.Logf("slowest read: %s in %v", slowestPath, slowest)
	if len(abandoned) > 0 {
		t.Errorf("a Reader with no read deadline abandoned %d reads: %v", len(abandoned), abandoned)
	}
	if factsKeyed == 0 {
		t.Error("no dialect fixture holds a fact keyed by an entity's Key, so the Fact.Entity check saw nothing")
	}
	for kind := range empty {
		if _, ok := extractor.HasNoCanonical(kind); !ok {
			t.Errorf("kind %s reads an empty Canonical and is not on the no-canonical list", kind)
		}
	}
	// The list cannot go stale: each kind on it is emitted by a fixture and
	// reads empty. (A declared kind no fixture emits cannot read empty either:
	// CanonicalKind answers from the manifest, and checkDialect refuses a kind
	// whose canonical is outside the closed list when the manifest loads.)
	for _, kind := range extractor.NoCanonicalKinds() {
		if !empty[kind] {
			t.Errorf("kind %s is on the no-canonical list and no fixture emits it with an empty Canonical", kind)
		}
	}
	for _, want := range []string{"GoFunc", "GoType", "GoField", "GoConst", "GoMethod", "GoVar", "GoInterface", "JSONKey", "TOMLKey", "TOMLTable"} {
		got := map[string]string{}
		for _, src := range []struct{ p, s string }{
			{"a/a.go", "package a\n\ntype T struct{ F int }\ntype I interface{ M() }\nconst C = 1\nvar V = 2\nfunc (T) M() {}\nfunc F() {}\n"},
			{"d.json", `{"a": 1}`}, {"d.toml", "a = 1\n[t]\nb = 2\n"},
		} {
			for _, s := range extract(t, r, src.p, src.s).Symbols {
				got[s.Kind] = s.Canonical
			}
		}
		if got[want] == "" {
			t.Errorf("kind %s reads Canonical %q", want, got[want])
		}
	}
}

// rtEntry is one file of the nested extract document (copied from pkg/lang/view rows_test.go).
type rtEntry struct {
	Path   string       `json:"path"`
	Error  string       `json:"error"`
	Result *lang.Result `json:"result"`
}

// rtEncode prints the nested extract document the way fathom-lang extract does.
func rtEncode(t testing.TB, version int, files []rtEntry) []byte {
	t.Helper()
	if files == nil {
		files = []rtEntry{}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		SchemaVersion int       `json:"schema_version"`
		Files         []rtEntry `json:"files"`
	}{version, files}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// rtRebuild is the test-tree inverse of the export: it rebuilds the nested document from JSON Lines
// and nothing else. It decodes each row into the lang struct it mirrors.
func rtRebuild(t testing.TB, lines []string) []byte {
	t.Helper()
	var version int
	var files []rtEntry
	var null map[string]bool
	flush := func() {
		if len(files) == 0 {
			return
		}
		e := &files[len(files)-1]
		if e.Result == nil {
			return
		}
		r := e.Result
		if null["symbols"] {
			r.Symbols = nil
		}
		if null["references"] {
			r.References = nil
		}
		if null["unresolved"] {
			r.Unresolved = nil
		}
		if null["facts"] {
			r.Facts = nil
		}
		if null["notes"] {
			r.Notes = nil
		}
	}
	for n, line := range lines {
		var head struct {
			Row string `json:"row"`
			I   *int   `json:"i"`
		}
		if err := json.Unmarshal([]byte(line), &head); err != nil {
			t.Fatalf("line %d: %v", n, err)
		}
		wantI := func(have int) int {
			if head.I == nil || *head.I != have {
				t.Fatalf("line %d: i is %v, want %d", n, head.I, have)
			}
			return have
		}
		var cur *lang.Result
		if len(files) > 0 {
			cur = files[len(files)-1].Result
		}
		switch head.Row {
		case "header":
			var h struct {
				SchemaVersion int `json:"schema_version"`
			}
			if err := json.Unmarshal([]byte(line), &h); err != nil {
				t.Fatal(err)
			}
			version = h.SchemaVersion
		case "file":
			flush()
			var f struct {
				Path             string   `json:"path"`
				Error            string   `json:"error"`
				HasResult        bool     `json:"has_result"`
				Dialect          string   `json:"dialect"`
				Language         string   `json:"language"`
				Skipped          string   `json:"skipped"`
				Level            string   `json:"level"`
				Incomplete       bool     `json:"incomplete"`
				SyntaxErrorCount int      `json:"syntax_error_count"`
				NullArrays       []string `json:"null_arrays"`
			}
			if err := json.Unmarshal([]byte(line), &f); err != nil {
				t.Fatal(err)
			}
			e := rtEntry{Path: f.Path, Error: f.Error}
			if f.HasResult {
				e.Result = &lang.Result{Dialect: f.Dialect, Language: f.Language, Skipped: f.Skipped, Level: f.Level, Incomplete: f.Incomplete, SyntaxErrorCount: f.SyntaxErrorCount,
					Symbols: []lang.Symbol{}, References: []lang.Reference{}, Unresolved: []lang.Unresolved{}, Facts: []lang.Fact{}, Notes: []string{}}
			}
			null = map[string]bool{}
			for _, a := range f.NullArrays {
				null[a] = true
			}
			files = append(files, e)
		case "symbol":
			var s lang.Symbol
			json.Unmarshal([]byte(line), &s)
			cur.Symbols = append(cur.Symbols, s)
			wantI(len(cur.Symbols) - 1)
		case "reference":
			var s lang.Reference
			json.Unmarshal([]byte(line), &s)
			cur.References = append(cur.References, s)
			wantI(len(cur.References) - 1)
		case "unresolved":
			var s lang.Unresolved
			json.Unmarshal([]byte(line), &s)
			cur.Unresolved = append(cur.Unresolved, s)
			wantI(len(cur.Unresolved) - 1)
		case "fact":
			var s lang.Fact
			json.Unmarshal([]byte(line), &s)
			cur.Facts = append(cur.Facts, s)
			wantI(len(cur.Facts) - 1)
		case "syntax_error":
			var s lang.SyntaxError
			if err := json.Unmarshal([]byte(line), &s); err != nil {
				t.Fatal(err)
			}
			cur.SyntaxErrors = append(cur.SyntaxErrors, s)
			wantI(len(cur.SyntaxErrors) - 1)
		case "note":
			var s struct {
				Note string `json:"note"`
			}
			json.Unmarshal([]byte(line), &s)
			cur.Notes = append(cur.Notes, s.Note)
			wantI(len(cur.Notes) - 1)
		case "site":
			// A site re-states its reference's lines (rows version 2): it adds nothing to rebuild.
		default:
			t.Fatalf("line %d: unknown row kind %q", n, head.Row)
		}
	}
	flush()
	return rtEncode(t, version, files)
}

// writtenLine is what the position check and the table decode from one written line: its kind, its i, the join
// positions it carries and a file line's skip reason. A missing or null position decodes as nil.
type writtenLine struct {
	Row     string `json:"row"`
	I       *int   `json:"i"`
	Skipped string `json:"skipped"`
	ToI     *int   `json:"to_i"`
	FromI   *int   `json:"from_i"`
	EntityI *int   `json:"entity_i"`
}

// writtenPos is a decoded position: null stands for -1 (copied from deref in pkg/lang/view rows_joins_test.go).
func writtenPos(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}

func decodeWritten(lines []string) ([]writtenLine, error) {
	out := make([]writtenLine, len(lines))
	for n, line := range lines {
		if err := json.Unmarshal([]byte(line), &out[n]); err != nil {
			return nil, fmt.Errorf("line %d: %v", n, err)
		}
	}
	return out, nil
}

// writtenJoinFailures is F224-R2a on the lines view.Rows wrote: the to_i and from_i of each reference line equal
// ReferenceTo and ReferenceFrom of j at the line's i, the from_i of each unresolved line equals UnresolvedFrom, and
// the entity_i of each fact line equals FactEntity. Null stands for -1, and a written negative is a failure. Each
// kind has one line per entry of j. It returns the failures, so a test can show it fails.
func writtenJoinFailures(lines []string, j *lang.Joins) []string {
	if j == nil {
		return []string{"the result carries no Joins"}
	}
	var fails []string
	var nRef, nUnres, nFact int
	for n, line := range lines {
		var w writtenLine
		if err := json.Unmarshal([]byte(line), &w); err != nil {
			fails = append(fails, fmt.Sprintf("line %d: %v", n, err))
			continue
		}
		check := func(field string, got *int, want []int) {
			i := writtenPos(w.I)
			switch {
			case i < 0 || i >= len(want):
				fails = append(fails, fmt.Sprintf("line %d (%s i=%d): no Joins entry for i (%d entries): %s", n, w.Row, i, len(want), line))
			case got != nil && *got < 0:
				fails = append(fails, fmt.Sprintf("line %d (%s i=%d): %s is %d, want null for -1: %s", n, w.Row, i, field, *got, line))
			case writtenPos(got) != want[i]:
				fails = append(fails, fmt.Sprintf("line %d (%s i=%d): %s is %d, want %d: %s", n, w.Row, i, field, writtenPos(got), want[i], line))
			}
		}
		switch view.RowKind(w.Row) {
		case view.KindReference:
			nRef++
			check("to_i", w.ToI, j.ReferenceTo)
			check("from_i", w.FromI, j.ReferenceFrom)
		case view.KindUnresolved:
			nUnres++
			check("from_i", w.FromI, j.UnresolvedFrom)
		case view.KindFact:
			nFact++
			check("entity_i", w.EntityI, j.FactEntity)
		}
	}
	if nRef != len(j.ReferenceTo) || nRef != len(j.ReferenceFrom) || nUnres != len(j.UnresolvedFrom) || nFact != len(j.FactEntity) {
		fails = append(fails, fmt.Sprintf("written reference/unresolved/fact lines %d/%d/%d, Joins entries %d/%d/%d/%d",
			nRef, nUnres, nFact, len(j.ReferenceTo), len(j.ReferenceFrom), len(j.UnresolvedFrom), len(j.FactEntity)))
	}
	return fails
}

// rowsCell counts, from the decoded lines, one dialect's rows of each kind and its join positions that are not
// null, over the inputs whose read reports that dialect and is not skipped.
type rowsCell struct {
	read                               int
	kinds                              map[string]int
	toI, fromRefI, fromUnresI, entityI int
}

// rowsDir is one dialect directory's selected inputs: its own sample and every fixture under it.
type rowsDir struct {
	selected, readOwn, claimedMiss int
	other, skipped                 map[string]int
}

// rowsRead is one input that was read, kept for the mutation subtest.
type rowsRead struct {
	dir, dialect, path string
	lines              []string
	joins              *lang.Joins
}

// rowsClaim is one selected input that was skipped or read as another dialect at a path its directory's descriptor
// claims (F225-R3a): how it was read and the claim that names the path.
type rowsClaim struct {
	dir, path, read, claim string
}

// claimOf is the first of the directory's descriptor basenames, globs and extensions that claims relPath, "" when
// none does. Sniff extensions and shebangs are not claims. Each claim is tested alone through
// langclass.ClassifyDialect, the classifier the ingest gate takes (GateDialectFile), so its glob matcher is reused.
func claimOf(rules map[string]langclass.DialectRule, id, relPath string) string {
	rl, ok := rules[id]
	if !ok {
		return ""
	}
	claims := func(one langclass.DialectRule) bool {
		one.ID = id
		return langclass.ClassifyDialect([]langclass.DialectRule{one}, relPath, nil).Dialect == id
	}
	for _, b := range rl.Basenames {
		if claims(langclass.DialectRule{Basenames: []string{b}}) {
			return "basename " + b
		}
	}
	for _, g := range rl.Globs {
		if claims(langclass.DialectRule{Globs: []string{g}}) {
			return "glob " + g
		}
	}
	for _, x := range rl.Extensions {
		if claims(langclass.DialectRule{Extensions: []string{x}}) {
			return "extension " + x
		}
	}
	return ""
}

// helmSiblingTemplates are the Helm templates that read as Kubernetes alone and are read once more with their
// chart beside them (F225-R4).
var helmSiblingTemplates = []string{"stack/templates/deployment.yaml", "stack/templates/service.yaml", "stack/templates/tests/connection.yaml"}

const helmSiblingCause = "sibling ground: classifyYAML (internal/langroute/classify.go) reads a YAML file under templates/ as Helm only " +
	"when idx.hasChartAncestor finds a Chart.yaml above it in the sibling index; the input is read alone (F225-R2), " +
	"accepted only when its extra read with Siblings reports helm (F225-R4)"

// claimAccepted is F225-R3b and c: the entries of the claimed column accepted, each with its named cause. read is
// the dialect the read must report, "" when a skip or any other dialect is accepted. Every entry must appear; any
// entry not listed fails and comes to the architect (F225-R3d).
var claimAccepted = []struct {
	dir, path, read, cause string
	extraHelm              bool
}{
	{"helm", "stack/templates/NOTES.txt", "", "no route on main reads it: the helm descriptor claims it by glob " +
		"(internal/extractor/dialects/helm/dialect.json) and no reader on main reads NOTES.txt (F225-R3c, R6)", false},
	{"helm", "stack/templates/deployment.yaml", "kubernetes", helmSiblingCause, true},
	{"helm", "stack/templates/service.yaml", "kubernetes", helmSiblingCause, true},
	{"helm", "stack/templates/tests/connection.yaml", "kubernetes", helmSiblingCause, true},
	{"prometheus", "syntax-error.rules.yml", "", "LateYAMLDetects (internal/langroute/lateyamldispatch.go) claims a file " +
		"only when it decodes to a root, and this fixture does not decode (F225-R3c)", false},
}

// F223-R3 as corrected by F224-R2: every selected input of every listed dialect (each fixture under its directory
// and its own sample) is exported with view.Rows, whatever dialect its read reports and whether or not it was
// skipped. Every export rebuilds to the nested bytes. A skipped input's file line carries the skip reason and no
// reference, unresolved or fact line follows. An input that was read keeps checkJoins on the result, and the join
// positions on the lines written equal the result's Joins (writtenJoinFailures, shown able to fail by the
// positions-can-fail subtest). Together with the round trip, which ties symbol line i to res.Symbols[i], that holds
// E2 on what is exported. It checks that the positions agree with the fields they mirror, not an independent grade
// of a binding, and not completeness: a dialect whose positions are all null passes it.
//
// Not covered: the reference_i and line of site lines, and a symbol line's body_token_count. The round trip
// skips site lines, and no check here reads them or body_token_count.
//
// The table is counted from the decoded lines, in the cell of the dialect each read reports. A listed dialect with
// no input read as it, or whose such inputs give only file lines, fails. Outside go, python and typescript, one file
// must hold two unresolved lines whose from_i name two different symbols, and one file two fact lines whose entity_i
// name two different symbols; reference lines do not count. The table is logged as ROWSTABLE lines.
//
// F225: the claimed column counts the inputs skipped or read as another dialect at a path the directory's
// descriptor claims by basename, glob or extension (claimOf). Each is logged with its claim and cause, and only the
// entries of claimAccepted pass, each of which must appear. The three Helm templates that read as Kubernetes alone
// are read once more with their chart's paths as Siblings (helmSiblingTemplates) and must report helm.
func TestEveryListedDialectRowsRoundTripAndKeepJoins(t *testing.T) {
	r := newReader(t, lang.WithoutReadDeadline())
	fixtures := dialectFixtures(t)
	listed := map[string]bool{}
	dirs := map[string]*rowsDir{}
	cells := map[string]*rowsCell{}
	cellOf := func(id string) *rowsCell {
		if cells[id] == nil {
			cells[id] = &rowsCell{kinds: map[string]int{}}
		}
		return cells[id]
	}
	named := func(id string) string {
		if id == "" {
			return "(none)"
		}
		return id
	}
	var reads []rowsRead
	var selected, fileLines int
	var unresMin, factMin string
	nameMinimum := func(rows []writtenLine, kind view.RowKind, pos func(writtenLine) *int) string {
		seen := map[int]bool{}
		var ps []string
		for _, w := range rows {
			if view.RowKind(w.Row) == kind && pos(w) != nil && !seen[*pos(w)] {
				seen[*pos(w)] = true
				ps = append(ps, fmt.Sprint(*pos(w)))
			}
		}
		if len(ps) < 2 {
			return ""
		}
		return strings.Join(ps[:2], ",")
	}
	// export writes res with view.Rows, decodes the lines and runs the round trip and the checks of F224-R2 a and c
	// in a subtest named name. ok is false when the lines do not decode; passed is the subtest's verdict.
	export := func(dirID, name, path string, res lang.Result) (lines []string, written []writtenLine, ok, passed bool) {
		var b bytes.Buffer
		if err := view.WriteJSONLines(&b, append([]view.Row{view.Header(1)}, view.Rows(path, "", res)...)); err != nil {
			t.Fatal(err)
		}
		lines = strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
		written, err := decodeWritten(lines)
		if err != nil {
			t.Errorf("dir %s, dialect %s, %s: %v", dirID, named(res.Dialect), path, err)
			return nil, nil, false, false
		}
		for _, w := range written {
			if view.RowKind(w.Row) == view.KindFile {
				fileLines++
			}
		}
		want := rtEncode(t, 1, []rtEntry{{Path: path, Result: &res}})
		passed = t.Run(name, func(t *testing.T) {
			if got := rtRebuild(t, lines); !bytes.Equal(got, want) {
				t.Errorf("dir %s, dialect %s, skipped %q: the document rebuilt from rows differs from the nested one\n--- nested\n%s\n--- rebuilt\n%s",
					dirID, named(res.Dialect), res.Skipped, want, got)
			}
			if res.Skipped != "" {
				if len(written) < 2 || view.RowKind(written[1].Row) != view.KindFile || written[1].Skipped != res.Skipped {
					t.Errorf("dir %s, skipped %q: the file line does not carry the skip reason: %v", dirID, res.Skipped, lines)
				}
				for n, w := range written {
					switch view.RowKind(w.Row) {
					case view.KindReference, view.KindUnresolved, view.KindFact:
						t.Errorf("dir %s, skipped %q: line %d follows the file line: %s", dirID, res.Skipped, n, lines[n])
					}
				}
				return
			}
			checkJoins(t, res)
			for _, f := range writtenJoinFailures(lines, res.Joins) {
				t.Errorf("dir %s, dialect %s: %s", dirID, named(res.Dialect), f)
			}
		})
		return lines, written, true, passed
	}
	claimRules := map[string]langclass.DialectRule{}
	for _, rl := range langroute.DialectRules() {
		claimRules[rl.ID] = rl
	}
	var claimedEntries []rowsClaim
	for _, d := range r.Dialects() {
		listed[d.ID] = true
		dir := &rowsDir{other: map[string]int{}, skipped: map[string]int{}}
		dirs[d.ID] = dir
		type input struct {
			path string
			src  []byte
		}
		var inputs []input
		if s, ok := ownSamples[d.ID]; ok {
			inputs = append(inputs, input{s.path, []byte(s.src)})
		}
		for _, f := range fixtures {
			if f.dir == d.ID {
				inputs = append(inputs, input{f.rel, f.src})
			}
		}
		for _, in := range inputs {
			res, err := r.Extract(context.Background(), lang.File{Path: in.path, Src: in.src})
			if err != nil {
				t.Fatalf("%s/%s: %v", d.ID, in.path, err)
			}
			selected++
			dir.selected++
			lines, written, ok, _ := export(d.ID, d.ID+"/"+in.path, in.path, res)
			if !ok {
				continue
			}
			claim := ""
			if res.Skipped != "" || res.Dialect != d.ID {
				claim = claimOf(claimRules, d.ID, in.path)
			}
			if claim != "" {
				dir.claimedMiss++
				read := "skipped:" + res.Skipped
				if res.Skipped == "" {
					read = named(res.Dialect)
				}
				claimedEntries = append(claimedEntries, rowsClaim{d.ID, in.path, read, claim})
			}
			switch {
			case res.Skipped != "":
				dir.skipped[res.Skipped]++
				continue
			case res.Dialect == d.ID:
				dir.readOwn++
			default:
				dir.other[named(res.Dialect)]++
			}
			c := cellOf(named(res.Dialect))
			c.read++
			for _, w := range written {
				c.kinds[w.Row]++
				switch view.RowKind(w.Row) {
				case view.KindReference:
					if w.ToI != nil {
						c.toI++
					}
					if w.FromI != nil {
						c.fromRefI++
					}
				case view.KindUnresolved:
					if w.FromI != nil {
						c.fromUnresI++
					}
				case view.KindFact:
					if w.EntityI != nil {
						c.entityI++
					}
				}
			}
			if res.Dialect != "go" && res.Dialect != "python" && res.Dialect != "typescript" {
				where := fmt.Sprintf("file=%s/%s dialect=%s", d.ID, in.path, named(res.Dialect))
				if ps := nameMinimum(written, view.KindUnresolved, func(w writtenLine) *int { return w.FromI }); unresMin == "" && ps != "" {
					unresMin = where + " from_i=" + ps
				}
				if ps := nameMinimum(written, view.KindFact, func(w writtenLine) *int { return w.EntityI }); factMin == "" && ps != "" {
					factMin = where + " entity_i=" + ps
				}
			}
			reads = append(reads, rowsRead{d.ID, res.Dialect, in.path, lines, res.Joins})
		}
	}

	// F225-R4: each Helm template that reads as Kubernetes alone is read once more, its Siblings every other fixture
	// path under helm/testdata/stack/ (stack/Chart.yaml among them), written relative to testdata as its own path is.
	// Each extra read is exported and checked as a selected input is, logged as its own table line under the dialect
	// it reports, and must report helm. Extra reads are not selected inputs: they count toward the file lines written
	// and nothing else (not the cells, the vacuity rule, the minimum or the mutation subtest).
	var stackPaths []string
	for _, f := range fixtures {
		if f.dir == "helm" && strings.HasPrefix(f.rel, "stack/") {
			stackPaths = append(stackPaths, f.rel)
		}
	}
	extraDialect := map[string]string{}
	extraLines := map[string][]string{}
	for _, p := range helmSiblingTemplates {
		var src []byte
		var siblings []string
		for _, f := range fixtures {
			if f.dir == "helm" && f.rel == p {
				src = f.src
			}
		}
		for _, s := range stackPaths {
			if s != p {
				siblings = append(siblings, s)
			}
		}
		if src == nil || !slices.Contains(siblings, "stack/Chart.yaml") {
			t.Fatalf("extra read helm/%s: fixture found %v, siblings %v", p, src != nil, siblings)
		}
		res, err := r.Extract(context.Background(), lang.File{Path: p, Src: src, Siblings: siblings})
		if err != nil {
			t.Fatalf("extra read helm/%s: %v", p, err)
		}
		lines, written, ok, passed := export("helm", "extra/helm/"+p, p, res)
		if !ok {
			continue
		}
		extraDialect[p] = named(res.Dialect)
		if res.Dialect != "helm" || res.Skipped != "" {
			t.Errorf("extra read helm/%s with %d siblings reports dialect %s, skipped %q, want helm (F225-R4: comes to the architect)",
				p, len(siblings), named(res.Dialect), res.Skipped)
		}
		roundTrip := bytes.Equal(rtRebuild(t, lines), rtEncode(t, 1, []rtEntry{{Path: p, Result: &res}}))
		posFails := -1
		if res.Skipped == "" {
			posFails = len(writtenJoinFailures(lines, res.Joins))
		}
		c := rowsCell{kinds: map[string]int{}}
		for _, w := range written {
			c.kinds[w.Row]++
			switch view.RowKind(w.Row) {
			case view.KindReference:
				if w.ToI != nil {
					c.toI++
				}
				if w.FromI != nil {
					c.fromRefI++
				}
			case view.KindUnresolved:
				if w.FromI != nil {
					c.fromUnresI++
				}
			case view.KindFact:
				if w.EntityI != nil {
					c.entityI++
				}
			}
		}
		extraLines[named(res.Dialect)] = append(extraLines[named(res.Dialect)], fmt.Sprintf("ROWSTABLE extra dialect=%s input=helm/%s siblings=%d skipped=%q file=%d symbol=%d reference=%d unresolved=%d fact=%d note=%d site=%d syntax_error=%d to_i=%d from_i_reference=%d from_i_unresolved=%d entity_i=%d round_trip=%v position_failures=%d subtest_passed=%v",
			named(res.Dialect), p, len(siblings), res.Skipped,
			c.kinds[string(view.KindFile)], c.kinds[string(view.KindSymbol)], c.kinds[string(view.KindReference)], c.kinds[string(view.KindUnresolved)],
			c.kinds[string(view.KindFact)], c.kinds[string(view.KindNote)], c.kinds[string(view.KindSite)], c.kinds[string(view.KindSyntaxError)],
			c.toI, c.fromRefI, c.fromUnresI, c.entityI, roundTrip, posFails, passed))
	}

	// F224-R2b: the position check fails when a written position is set to null or to its value plus one.
	t.Run("positions-can-fail", func(t *testing.T) {
		type mutation struct {
			kind  view.RowKind
			field string
			pos   func(writtenLine) *int
		}
		mutations := []mutation{
			{view.KindReference, "to_i", func(w writtenLine) *int { return w.ToI }},
			{view.KindReference, "from_i", func(w writtenLine) *int { return w.FromI }},
			{view.KindUnresolved, "from_i", func(w writtenLine) *int { return w.FromI }},
			{view.KindFact, "entity_i", func(w writtenLine) *int { return w.EntityI }},
		}
		// at is the first line of rd where m's position is not null, -1 when none.
		at := func(rd rowsRead, m mutation) (int, int) {
			ws, _ := decodeWritten(rd.lines)
			for n, w := range ws {
				if view.RowKind(w.Row) == m.kind && m.pos(w) != nil {
					return n, *m.pos(w)
				}
			}
			return -1, 0
		}
		pick := -1
		for k, rd := range reads {
			all := true
			for _, m := range mutations {
				if n, _ := at(rd, m); n < 0 {
					all = false
				}
			}
			if all {
				pick = k
				break
			}
		}
		if pick < 0 {
			t.Errorf("no input read holds a non-null position of every kind; each mutation uses the first input that holds its own")
		} else {
			t.Logf("ROWSTABLE mutation input=%s/%s dialect=%s", reads[pick].dir, reads[pick].path, reads[pick].dialect)
		}
		edit := func(line, field string, v int, repl string) (string, bool) {
			for _, end := range []string{",", "}"} {
				old := fmt.Sprintf("%q:%d%s", field, v, end)
				if strings.Count(line, old) == 1 {
					return strings.Replace(line, old, fmt.Sprintf("%q:%s%s", field, repl, end), 1), true
				}
			}
			return line, false
		}
		for _, m := range mutations {
			k := pick
			if k < 0 {
				for c, rd := range reads {
					if n, _ := at(rd, m); n >= 0 {
						k = c
						break
					}
				}
			}
			if k < 0 {
				t.Errorf("%s %s: no input read holds a non-null position", m.kind, m.field)
				continue
			}
			rd := reads[k]
			if fails := writtenJoinFailures(rd.lines, rd.joins); len(fails) != 0 {
				t.Errorf("%s/%s: the unedited lines return failures: %v", rd.dir, rd.path, fails)
			}
			n, v := at(rd, m)
			for _, repl := range []string{"null", fmt.Sprint(v + 1)} {
				line, ok := edit(rd.lines[n], m.field, v, repl)
				if !ok {
					t.Errorf("%s/%s line %d: cannot edit %s=%d in %s", rd.dir, rd.path, n, m.field, v, rd.lines[n])
					continue
				}
				edited := append([]string(nil), rd.lines...)
				edited[n] = line
				fails := writtenJoinFailures(edited, rd.joins)
				if len(fails) == 0 {
					t.Errorf("%s/%s: %s %s %d set to %s returns no failure", rd.dir, rd.path, m.kind, m.field, v, repl)
				}
				t.Logf("ROWSTABLE mutation input=%s/%s kind=%s field=%s value=%d set=%s failures=%d", rd.dir, rd.path, m.kind, m.field, v, repl, len(fails))
			}
		}
	})

	ids := make([]string, 0, len(cells)+len(dirs))
	for id := range dirs {
		ids = append(ids, id)
	}
	for id := range cells {
		if !listed[id] {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	tally := func(m map[string]int) string {
		if len(m) == 0 {
			return "-"
		}
		var ks []string
		for k := range m {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		var parts []string
		for _, k := range ks {
			parts = append(parts, fmt.Sprintf("%s:%d", k, m[k]))
		}
		return strings.Join(parts, ",")
	}
	for _, id := range ids {
		dir := dirs[id]
		if dir == nil {
			dir = &rowsDir{}
		}
		c := cells[id]
		if c == nil {
			c = &rowsCell{kinds: map[string]int{}}
		}
		other := 0
		for k, n := range c.kinds {
			if view.RowKind(k) != view.KindFile && view.RowKind(k) != view.KindHeader {
				other += n
			}
		}
		yes := func(b bool) string {
			if b {
				return "yes"
			}
			return "no"
		}
		vacuous := listed[id] && (c.read == 0 || other == 0)
		t.Logf("ROWSTABLE dialect=%s listed=%s selected=%d read_own=%d read_other=%s skipped=%s claimed_other_or_skipped=%d read=%d file=%d symbol=%d reference=%d unresolved=%d fact=%d note=%d site=%d syntax_error=%d to_i=%d from_i_reference=%d from_i_unresolved=%d entity_i=%d vacuous=%s",
			id, yes(listed[id]), dir.selected, dir.readOwn, tally(dir.other), tally(dir.skipped), dir.claimedMiss, c.read,
			c.kinds[string(view.KindFile)], c.kinds[string(view.KindSymbol)], c.kinds[string(view.KindReference)], c.kinds[string(view.KindUnresolved)],
			c.kinds[string(view.KindFact)], c.kinds[string(view.KindNote)], c.kinds[string(view.KindSite)], c.kinds[string(view.KindSyntaxError)],
			c.toI, c.fromRefI, c.fromUnresI, c.entityI, yes(vacuous))
		switch {
		case listed[id] && c.read == 0:
			t.Errorf("dialect %s is vacuous: no input is read as it", id)
		case listed[id] && other == 0:
			t.Errorf("dialect %s is vacuous: its inputs give only file lines", id)
		}
		for _, e := range extraLines[id] {
			t.Log(e)
		}
		delete(extraLines, id)
		for _, e := range claimedEntries {
			if e.dir != id {
				continue
			}
			cause := "none named: comes to the architect (F225-R3d)"
			for _, a := range claimAccepted {
				if a.dir == e.dir && a.path == e.path {
					cause = a.cause
				}
			}
			t.Logf("ROWSTABLE claimed dir=%s path=%s read=%s claim=%q cause=%q", e.dir, e.path, e.read, e.claim, cause)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(extraLines)) {
		for _, e := range extraLines[id] {
			t.Log(e)
		}
	}

	// F225-R3b to d: every claimed entry is on the allow-list and meets its terms, and every allow-list entry appears.
	for _, a := range claimAccepted {
		found := false
		for _, e := range claimedEntries {
			if e.dir != a.dir || e.path != a.path {
				continue
			}
			found = true
			if a.read != "" && e.read != a.read {
				t.Errorf("claimed entry %s/%s reads %s, accepted only as %s (%s)", e.dir, e.path, e.read, a.read, a.cause)
			}
			if a.extraHelm && extraDialect[a.path] != "helm" {
				t.Errorf("claimed entry %s/%s: its extra read with siblings reports %q, accepted only when it reports helm (F225-R3b)", e.dir, e.path, extraDialect[a.path])
			}
		}
		if !found {
			t.Errorf("stale allow-list entry %s/%s: no selected input there is skipped or read as another dialect at a claimed path", a.dir, a.path)
		}
	}
	for _, e := range claimedEntries {
		listedOK := false
		for _, a := range claimAccepted {
			if a.dir == e.dir && a.path == e.path {
				listedOK = true
			}
		}
		if !listedOK {
			t.Errorf("claimed entry not accepted, comes to the architect (F225-R3d): dir %s path %s read %s claim %q", e.dir, e.path, e.read, e.claim)
		}
	}

	extras := len(extraDialect)
	t.Logf("ROWSTABLE total selected=%d", selected)
	t.Logf("ROWSTABLE total extra_reads=%d", extras)
	t.Logf("ROWSTABLE total file_lines=%d", fileLines)
	if extras != len(helmSiblingTemplates) {
		t.Errorf("extra reads exported %d, want %d", extras, len(helmSiblingTemplates))
	}
	if selected+extras != fileLines {
		t.Errorf("selected inputs %d plus extra reads %d, file lines written %d, want equal", selected, extras, fileLines)
	}
	notMet := func(s string) string {
		if s == "" {
			return "not met"
		}
		return "met " + s
	}
	t.Logf("ROWSTABLE minimum unresolved: %s", notMet(unresMin))
	t.Logf("ROWSTABLE minimum fact: %s", notMet(factMin))
	if unresMin == "" {
		t.Error("minimum not met outside go, python and typescript: no file has two unresolved lines whose from_i name two different symbols")
	}
	if factMin == "" {
		t.Error("minimum not met outside go, python and typescript: no file has two fact lines whose entity_i name two different symbols")
	}
}
