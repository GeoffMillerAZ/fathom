package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/langrowtest"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var depsRoot = filepath.Join("testdata", "deps")

func depsRowLines(out string) []string { return strings.Split(strings.TrimSuffix(out, "\n"), "\n") }

// HLP-15 (CH-D6): the shape of deps -rows is pinned by a binary golden.
// Regenerate deliberately: go test ./cmd/fathom-lang -run TestDepsRowsJSONGolden -args -update-golden
func TestDepsRowsJSONGolden(t *testing.T) {
	args := []string{"deps", "-rows", "-root", depsRoot, "-dialect", "go", "lib/lib.go", "main.go"}
	out, errw, code := runCmd(t, args...)
	if code != 0 || errw != "" {
		t.Fatalf("deps -rows exit %d: %s", code, errw)
	}
	checkGolden(t, "deps-rows.jsonl", []byte(out))
	if again, _, _ := runCmd(t, args...); again != out {
		t.Error("equal inputs gave different bytes")
	}
}

func TestGoScopedCompletenessDepsAndFacts(t *testing.T) {
	root := filepath.Join("testdata", "graph-go-kind-complete")
	nested, stderr, code := runCmd(t, "deps", "-root", root, "p.go")
	if code != 0 || stderr != "" {
		t.Fatalf("deps exit %d: %s", code, stderr)
	}
	checkGolden(t, "deps-go-kind-complete.json", []byte(nested))
	rows, stderr, code := runCmd(t, "deps", "-rows", "-root", root, "p.go")
	if code != 0 || stderr != "" {
		t.Fatalf("deps -rows exit %d: %s", code, stderr)
	}
	rebuilt, err := rebuildDeps(depsRowLines(rows))
	if err != nil || string(rebuilt) != nested {
		t.Fatalf("rows did not preserve scoped evidence: %v\n%s", err, rows)
	}
	wire, stderr, code := runCmd(t, "facts", "-root", root)
	if code != 0 || stderr != "" {
		t.Fatalf("facts exit %d: %s", code, stderr)
	}
	if err := validator(t, "facts")([]byte(wire)); err != nil {
		t.Fatal(err)
	}
	var report factsReport
	if err := json.Unmarshal([]byte(wire), &report); err != nil {
		t.Fatal(err)
	}
	// facts carries the dependency files without coverage, which only deps writes.
	explicit, _, _ := runCmd(t, "deps", "-root", root, "p.go", "p_linux.go")
	var doc struct {
		Files []deps.FileDeps `json:"files"`
	}
	if err := json.Unmarshal([]byte(explicit), &doc); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(report.Dependencies, doc.Files) {
		t.Errorf("facts files section differs from deps: %+v want %+v", report.Dependencies, doc.Files)
	}
}

// Without -rows the output remains the nested document. The declared export carries only edges.
func TestDepsWithoutRowsUnchanged(t *testing.T) {
	out, _, code := runCmd(t, "deps", "-root", depsRoot, "-dialect", "go", "lib/lib.go", "main.go")
	if code != 0 {
		t.Fatal(code)
	}
	want, err := os.ReadFile(filepath.Join("testdata", "golden", "deps.json"))
	if err != nil || out != string(want) || strings.Contains(out, `"row"`) {
		t.Errorf("deps without -rows changed (%v):\n%.300s", err, out)
	}
	exp, _, code := runCmd(t, "deps", "-root", depsRoot, "-dialect", "go", "-export", "main.go")
	wantExp, err := os.ReadFile(filepath.Join("testdata", "golden", "deps-declared.json"))
	if code != 0 || err != nil || exp != string(wantExp) {
		t.Errorf("deps -export changed (exit %d, %v)", code, err)
	}
}

// -rows re-shapes the nested output of the same run: the lines are the header, then deps.Rows and deps.CoverageRows of each file.
func TestDepsRowsEqualDepsRowsOfNested(t *testing.T) {
	args := []string{"-root", depsRoot, "-dialect", "go", "lib/lib.go", "main.go"}
	nested, _, code := runCmd(t, append([]string{"deps"}, args...)...)
	if code != 0 {
		t.Fatal(code)
	}
	var doc struct {
		SchemaVersion int             `json:"schema_version"`
		Files         []deps.FileDeps `json:"files"`
	}
	if err := json.Unmarshal([]byte(nested), &doc); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, r := range append([]deps.Row{deps.Header(doc.SchemaVersion)}, flatRows(doc.Files)...) {
		b, err := r.MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, string(b))
	}
	got, _, code := runCmd(t, append([]string{"deps", "-rows"}, args...)...)
	if code != 0 || strings.Join(want, "\n")+"\n" != got {
		t.Errorf("-rows output is not the header and deps.Rows of the nested document (exit %d)\n--- got\n%s", code, got)
	}
}

func flatRows(files []deps.FileDeps) []deps.Row {
	var rows []deps.Row
	for _, f := range files {
		rows = append(append(rows, deps.Rows(f)...), deps.CoverageRows(f)...)
	}
	return rows
}

// HLP-15 lossless: the nested document, byte for byte as the binary prints it, is rebuilt from the rows alone, on
// the checked-in deps golden and on trees that hold JavaScript, TypeScript, Python, Dockerfile, Go and an
// unreadable file.
func TestDepsRowsLossless(t *testing.T) {
	check := func(name, root string, args ...string) (nestedCode int) {
		t.Helper()
		base := append([]string{"-root", root}, args...)
		nested, _, code := runCmd(t, append([]string{"deps"}, base...)...)
		rows, _, rcode := runCmd(t, append([]string{"deps", "-rows"}, base...)...)
		if code != rcode {
			t.Errorf("%s: exit %d without -rows, %d with", name, code, rcode)
		}
		rebuilt, err := rebuildDeps(depsRowLines(rows))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if string(rebuilt) != nested {
			t.Errorf("%s: rebuilt document differs from the nested output\n--- rebuilt\n%s\n--- nested\n%s", name, rebuilt, nested)
		}
		return code
	}
	golden, err := os.ReadFile(filepath.Join("testdata", "golden", "deps.json"))
	if err != nil {
		t.Fatal(err)
	}
	rows, _, _ := runCmd(t, "deps", "-rows", "-root", depsRoot, "-dialect", "go", "lib/lib.go", "main.go")
	rebuilt, err := rebuildDeps(depsRowLines(rows))
	if err != nil || !bytes.Equal(rebuilt, golden) {
		t.Errorf("the golden deps.json is not rebuilt from its rows (%v)", err)
	}
	check("deps testdata", depsRoot, "-dialect", "go", "lib/lib.go", "main.go")

	root := t.TempDir()
	write(t, root, "go.mod", "module example.com/demo\n")
	write(t, root, "main.go", "package app\nimport _ \"example.org/lib\"\nimport _ \"example.com/demo/sub\"\n")
	write(t, root, "sub/sub.go", "package sub\n")
	write(t, root, "app.py", "import os\nfrom util import helper\n")
	write(t, root, "util.py", "def helper(x):\n    return x\n")
	write(t, root, "web/index.ts", "import { add } from \"./lib\";\nconst m = import(x);\n")
	write(t, root, "web/lib.ts", "export function add(a: number, b: number) { return a + b }\n")
	write(t, root, "Dockerfile", "FROM scratch\nCOPY app.py /app.py\n")
	write(t, root, "other.txt", "x")
	if code := check("mixed tree", root, "go.mod", "main.go", "sub/sub.go", "app.py", "util.py", "web/index.ts", "web/lib.ts", "Dockerfile", "other.txt"); code != 0 {
		t.Errorf("mixed tree exit %d", code)
	}
	if code := check("unreadable file", root, "main.go", "absent.go"); code != 1 {
		t.Errorf("a missing file exits %d with -rows, want 1", code)
	}
}

// Same reads, flags and exit codes: a file that cannot be read exits 1 and still has rows, with its unknown.
func TestDepsRowsExitCodesAndMisuse(t *testing.T) {
	root := t.TempDir()
	out, _, code := runCmd(t, "deps", "-rows", "-root", root, "absent.go")
	if code != 1 || !strings.Contains(out, `"code":"missing-config"`) || !strings.Contains(out, `"complete":false`) {
		t.Errorf("-rows of a missing file: exit %d\n%s", code, out)
	}
	for _, c := range []struct {
		name string
		args []string
	}{
		{"no PATH", []string{"deps", "-rows"}},
		{"-rows with -export", []string{"deps", "-rows", "-export", "-root", depsRoot, "main.go"}},
		{"outside path", []string{"deps", "-rows", "-root", root, "../x.go"}},
		{"bad dialect", []string{"deps", "-rows", "-root", root, "-dialect", "/x", "a.go"}},
	} {
		if out, _, code := runCmd(t, c.args...); code != 2 || out != "" {
			t.Errorf("%s: exit %d, stdout %q, want exit 2 and no output", c.name, code, out)
		}
	}
	// The usage says why the combination is refused, and marks the surface provisional.
	help, _, _ := runCmd(t, "deps", "-h")
	for _, want := range []string{"-rows", "-export", "provisional", "coverage row for that edge kind is vouched"} {
		if !strings.Contains(help, want) {
			t.Errorf("deps -h lacks %q:\n%s", want, help)
		}
	}
	all, _, _ := runCmd(t, "help", "-all")
	i := strings.Index(all, "deps -rows")
	if i < 0 || !strings.Contains(strings.ToLower(all[i:min(len(all), i+900)]), "provisional") {
		t.Error("the usage text has no provisional paragraph for deps -rows")
	}
}

// HLP-15 schemas: the nested deps document and every deps -rows line validate, and the two schemas are pinned.
func TestDepsSchemasAcceptOutputs(t *testing.T) {
	golden, err := os.ReadFile(filepath.Join("testdata", "golden", "deps.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := validator(t, "deps")(golden); err != nil {
		t.Errorf("deps.json does not validate against the deps schema: %v", err)
	}
	rows, _, _ := runCmd(t, "deps", "-rows", "-root", depsRoot, "-dialect", "go", "lib/lib.go", "main.go")
	checkOutputID(t, "deps-rows", depsRowLines(rows)[0], true)
	if err := validateRows(validator(t, "deps-rows"), rows); err != nil {
		t.Errorf("deps -rows output does not validate: %v", err)
	}
	rows, _, _ = runCmd(t, "deps", "-rows", "-root", t.TempDir(), "absent.go")
	if err := validateRows(validator(t, "deps-rows"), rows); err != nil {
		t.Errorf("rows of an unreadable file do not validate: %v", err)
	}
	// The extract rows schema does not accept a dependency row, and the other way round.
	first := depsRowLines(rows)[1]
	if err := validator(t, "rows")([]byte(first)); err == nil {
		t.Errorf("the extract rows schema accepted a deps row: %s", first)
	}
}

func TestDepsSchemasCarryOptionalEvidence(t *testing.T) {
	files := []deps.FileDeps{
		{
			Path: "data.json", Dialect: "json", Measured: true,
			CompleteKinds: []deps.Kind{deps.KindEmbed, deps.KindImport},
			Edges:         []deps.Edge{}, Unknowns: []deps.Unknown{},
		},
		{
			Path: "app.go", Dialect: "go", Measured: true, Complete: true,
			SuppliedResolver: true, Edges: []deps.Edge{}, Unknowns: []deps.Unknown{},
		},
		{
			Path: "pkg/app.py", Dialect: "python", Measured: true, Complete: true,
			Edges: []deps.Edge{{
				From: "pkg/app.py", Kind: deps.KindImport, To: "pkg/__init__.py",
				Resolution: deps.ResolvedFile, Provenance: deps.ProvenanceBuiltin, Implied: true,
			}},
			Unknowns: []deps.Unknown{},
		},
	}
	var doc bytes.Buffer
	if err := writeDocument(&doc, "deps", struct {
		SchemaVersion int        `json:"schema_version"`
		Files         []depsFile `json:"files"`
	}{schemaVersion, depsFiles(files)}); err != nil {
		t.Fatal(err)
	}
	nested := doc.Bytes()
	if err := validator(t, "deps")(nested); err != nil {
		t.Fatalf("optional nested evidence: %v", err)
	}
	var rows bytes.Buffer
	if err := writeDepsRows(&rows, files); err != nil {
		t.Fatal(err)
	}
	if err := validateRows(validator(t, "deps-rows"), rows.String()); err != nil {
		t.Fatalf("optional row evidence: %v", err)
	}
	rebuilt, err := rebuildDeps(depsRowLines(rows.String()))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rebuilt, nested) {
		t.Errorf("optional evidence changed after rebuilding the nested document")
	}
}

func propsAndRequired(t *testing.T, doc map[string]any, def string) ([]string, []string) {
	t.Helper()
	props, required := defOf(t, doc, def)
	var names []string
	for k := range props {
		names = append(names, k)
	}
	return names, required
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	m := map[string]bool{}
	for _, x := range a {
		m[x] = true
	}
	for _, x := range b {
		if !m[x] {
			return false
		}
	}
	return true
}

// HLP-15 drift guard, schema side: every JSON tag of FileDeps, Edge and Unknown is a property of the nested
// schema, and of its row in the rows schema (the two arrays of FileDeps are rows, not file row fields). It is
// required unless its Go tag has omitempty, and an omitempty one is never required, so the rule holds both ways.
// A new field fails here until both schemas carry it.
func TestDepsSchemasCoverEveryJSONTag(t *testing.T) {
	fileTags := jsonTags(deps.FileDeps{})
	optionalOf := func(vs ...any) map[string]bool {
		m := map[string]bool{}
		for _, v := range vs {
			for _, tag := range omitemptyTags(v) {
				m[tag] = true
			}
		}
		return m
	}
	edgeTags := jsonTags(deps.Edge{})
	unknownTags := jsonTags(deps.Unknown{})
	var scalars []string
	for _, tag := range fileTags {
		if tag != "edges" && tag != "unknowns" {
			scalars = append(scalars, tag)
		}
	}
	rowKey := []string{"row", "path", "i"}
	nested := loadSchemaDoc(t, "deps")
	rowsDoc := loadSchemaDoc(t, "deps-rows")
	for _, c := range []struct {
		which string
		doc   map[string]any
		def   string
		tags  []string
		src   map[string]bool // tags the def's own Go struct marks omitempty or omitzero
	}{
		{"deps", nested, "File", append([]string{"coverage"}, fileTags...), optionalOf(deps.FileDeps{}, struct {
			C bool `json:"coverage,omitempty"`
		}{})},
		{"deps", nested, "Coverage", jsonTags(coverage.Record{}), nil},
		{"deps-rows", rowsDoc, "CoverageRow", append(append([]string{}, rowKey...), jsonTags(coverage.Record{})...), nil},
		{"deps", nested, "Edge", edgeTags, optionalOf(deps.Edge{})},
		{"deps", nested, "Unknown", unknownTags, optionalOf(deps.Unknown{})},
		{"deps-rows", rowsDoc, "FileRow", append([]string{"row"}, scalars...), optionalOf(deps.FileRow{})},
		{"deps-rows", rowsDoc, "EdgeRow", append(append([]string{}, rowKey...), edgeTags...), optionalOf(deps.Edge{})},
		{"deps-rows", rowsDoc, "UnknownRow", append(append([]string{}, rowKey...), unknownTags...), optionalOf(deps.Unknown{})},
		{"deps-rows", rowsDoc, "HeaderRow", []string{"row", "rows_version", "schema_version", "schema", "tier"}, map[string]bool{"schema": true, "tier": true}},
		{"deps-rows", rowsDoc, "SkipRow", []string{"row", "path", "reason", "subtree"}, optionalOf(deps.SkipRow{})},
	} {
		props, required := propsAndRequired(t, c.doc, c.def)
		if !sameSet(props, c.tags) {
			t.Errorf("%s schema $defs.%s has properties %v, want %v: extend the schema, the rows and this guard", c.which, c.def, props, c.tags)
		}
		var want []string
		for _, tag := range c.tags {
			if !c.src[tag] {
				want = append(want, tag)
			}
		}
		if !sameSet(required, want) {
			t.Errorf("%s schema $defs.%s requires %v, want every property without omitempty %v", c.which, c.def, required, want)
		}
		for _, name := range required {
			if c.src[name] {
				t.Errorf("%s schema $defs.%s requires %q, whose Go tag has omitempty", c.which, c.def, name)
			}
		}
	}
}

func enumOf(t *testing.T, doc map[string]any, def, prop string) []string {
	t.Helper()
	defs, _ := doc["$defs"].(map[string]any)
	d, _ := defs[def].(map[string]any)
	props, _ := d["properties"].(map[string]any)
	p, _ := props[prop].(map[string]any)
	if items, ok := p["items"].(map[string]any); ok {
		p = items
	}
	raw, _ := p["enum"].([]any)
	if len(raw) == 0 {
		t.Fatalf("$defs.%s.%s has no enum", def, prop)
	}
	var out []string
	for _, r := range raw {
		out = append(out, r.(string))
	}
	return out
}

// cueEnum reads the quoted alternatives of one closed list of the CUE dependency-edges schema.
func cueEnum(t *testing.T, src, name string) []string {
	t.Helper()
	m := regexp.MustCompile(`(?m)^#` + name + `:\s+((?:"[^"]*"|[\s|])+)`).FindStringSubmatch(src)
	if m == nil {
		t.Fatalf("schema.cue has no closed list #%s", name)
	}
	var out []string
	for _, q := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(m[1], -1) {
		out = append(out, q[1])
	}
	return out
}

// HLP-15 value guard: each closed list of the JSON Schemas (kind, resolution, provenance, code, decidable_by)
// equals the CUE schema's disjunction, so a value the contract allows is never rejected by the published schemas.
func TestDepsSchemaEnumsMatchCUE(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "schema", "dependency-edges", "schema.cue"))
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	nested, rowsDoc := loadSchemaDoc(t, "deps"), loadSchemaDoc(t, "deps-rows")
	for _, c := range []struct{ cue, def, prop string }{
		{"Kind", "Edge", "kind"}, {"Kind", "File", "complete_kinds"}, {"Resolution", "Edge", "resolution"}, {"Provenance", "Edge", "provenance"},
		{"UnknownCode", "Unknown", "code"}, {"DecidableBy", "Unknown", "decidable_by"},
	} {
		want := cueEnum(t, src, c.cue)
		for _, d := range []struct {
			which string
			doc   map[string]any
			def   string
		}{{"deps", nested, c.def}, {"deps-rows", rowsDoc, c.def + "Row"}} {
			got := enumOf(t, d.doc, d.def, c.prop)
			if !sameSet(got, want) {
				t.Errorf("%s schema $defs.%s.%s enum is %v, CUE #%s is %v", d.which, d.def, c.prop, got, c.cue, want)
			}
		}
	}
}

// HLP-15 complete_kinds: a file carrying it validates in both schemas, an unknown kind, a duplicate and an empty
// list do not, and a real deps run over a JSON file (which emits it) validates, nested and as rows.
func TestDepsSchemasCompleteKinds(t *testing.T) {
	const file = `"path":"data.json","dialect":"json","measured":true,"trusted":false,"complete":false`
	nested := func(kinds string) []byte {
		return []byte(`{"schema_version":1,"files":[{` + file + kinds + `,"edges":[],"unknowns":[]}]}`)
	}
	row := func(kinds string) []byte { return []byte(`{"row":"file",` + file + kinds + `}`) }
	for _, c := range []struct {
		kinds string
		ok    bool
	}{
		{``, true},
		{`,"complete_kinds":["embed","import"]`, true},
		// The schema is a superset of the CUE contract (which allows exactly ["embed","import"], on a JSON file
		// with complete false): it rejects only what no contract value can be. Order is not checked.
		{`,"complete_kinds":["import"]`, true},
		{`,"complete_kinds":["bogus"]`, false},
		{`,"complete_kinds":["import","import"]`, false},
		{`,"complete_kinds":[]`, false},
		{`,"complete_kinds":"import"`, false},
	} {
		if err := validator(t, "deps")(nested(c.kinds)); (err == nil) != c.ok {
			t.Errorf("deps schema, complete_kinds %q: err %v, want ok %v", c.kinds, err, c.ok)
		}
		if err := validator(t, "deps-rows")(row(c.kinds)); (err == nil) != c.ok {
			t.Errorf("deps-rows schema, complete_kinds %q: err %v, want ok %v", c.kinds, err, c.ok)
		}
	}
	root := t.TempDir()
	write(t, root, "data.json", `{"a": 1}`)
	out, errw, code := runCmd(t, "deps", "-root", root, "data.json")
	if code != 0 || errw != "" || !strings.Contains(out, `"complete_kinds"`) {
		t.Fatalf("deps of a JSON file: exit %d, stderr %q, no complete_kinds in\n%s", code, errw, out)
	}
	if err := validator(t, "deps")([]byte(out)); err != nil {
		t.Errorf("deps output with complete_kinds does not validate: %v", err)
	}
	rows, _, code := runCmd(t, "deps", "-rows", "-root", root, "data.json")
	if code != 0 || !strings.Contains(rows, `"complete_kinds":["embed","import"]`) {
		t.Fatalf("deps -rows of a JSON file: exit %d\n%s", code, rows)
	}
	if err := validateRows(validator(t, "deps-rows"), rows); err != nil {
		t.Errorf("deps -rows with complete_kinds does not validate: %v", err)
	}
	rebuilt, err := rebuildDeps(depsRowLines(rows))
	if err != nil || string(rebuilt) != out {
		t.Errorf("rows of a JSON file do not rebuild the nested output (%v)", err)
	}
}

// LX-56 marks an edge no statement wrote (a Python file's own package
// initializers) implied. The edge row carries the mark under its own name, both
// schemas accept it as an optional boolean and refuse any other type, and the
// rows rebuild the nested output byte for byte.
func TestDepsRowsCarryImplied(t *testing.T) {
	root := t.TempDir()
	write(t, root, "app/__init__.py", "")
	write(t, root, "app/domain/__init__.py", "")
	write(t, root, "app/domain/a.py", "x = 1\n")
	out, errw, code := runCmd(t, "deps", "-root", root, "app/domain/a.py")
	if code > 1 || errw != "" || !strings.Contains(out, `"implied": true`) {
		t.Fatalf("deps of a package module: exit %d, stderr %q, no implied edge in\n%s", code, errw, out)
	}
	if err := validator(t, "deps")([]byte(out)); err != nil {
		t.Errorf("deps output with implied edges does not validate: %v", err)
	}
	rows, _, code := runCmd(t, "deps", "-rows", "-root", root, "app/domain/a.py")
	if code > 1 || strings.Count(rows, `"implied":true`) != 2 || strings.Contains(rows, `"implied":false`) {
		t.Fatalf("deps -rows of a package module: exit %d, want two implied edge rows\n%s", code, rows)
	}
	if err := validateRows(validator(t, "deps-rows"), rows); err != nil {
		t.Errorf("deps -rows with implied does not validate: %v", err)
	}
	rebuilt, err := rebuildDeps(depsRowLines(rows))
	if err != nil || string(rebuilt) != out {
		t.Errorf("rows with implied edges do not rebuild the nested output (%v)", err)
	}
	const edge = `"from":"a","kind":"import","raw":"","to":"b","resolution":"file","version":"","line":0,"provenance":"builtin"`
	for _, c := range []struct {
		mark string
		ok   bool
	}{
		{``, true},
		{`,"implied":true`, true},
		{`,"implied":false`, false},
		{`,"implied":"true"`, false},
		{`,"implied":1`, false},
	} {
		doc := `{"schema_version":1,"files":[{"path":"a.py","dialect":"python","measured":true,"trusted":false,"complete":false,"edges":[{` + edge + c.mark + `}],"unknowns":[]}]}`
		if err := validator(t, "deps")([]byte(doc)); (err == nil) != c.ok {
			t.Errorf("deps schema, edge %q: err %v, want ok %v", c.mark, err, c.ok)
		}
		row := `{"row":"edge","path":"a.py","i":0,` + edge + c.mark + `}`
		if err := validator(t, "deps-rows")([]byte(row)); (err == nil) != c.ok {
			t.Errorf("deps-rows schema, edge row %q: err %v, want ok %v", c.mark, err, c.ok)
		}
	}
}

// rebuildDeps rebuilds the nested document from rows. The coverage rows are left out of the shared rebuild and
// compared with the projection of the rebuilt files, so a lost or changed coverage row is an error.
func rebuildDeps(lines []string) ([]byte, error) {
	var rest, got, want []string
	for _, line := range lines {
		if strings.HasPrefix(line, `{"row":"coverage",`) {
			got = append(got, line)
		} else {
			rest = append(rest, line)
		}
	}
	version, files, err := langrowtest.DepsFiles(rest)
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		for _, r := range deps.CoverageRows(f) {
			b, err := r.MarshalJSON()
			if err != nil {
				return nil, err
			}
			want = append(want, string(b))
		}
	}
	if !slices.Equal(got, want) {
		return nil, fmt.Errorf("coverage rows are %v, want %v", got, want)
	}
	var b bytes.Buffer
	err = writeDocument(&b, "deps", struct {
		SchemaVersion int        `json:"schema_version"`
		Files         []depsFile `json:"files"`
	}{version, depsFiles(files)})
	return b.Bytes(), err
}

// LP2-11: every coverage row validates, and a state outside the closed set does not.
func TestDepsCoverageRowsSchema(t *testing.T) {
	out, _, code := runCmd(t, "deps", "-rows", "-root", depsRoot, "-dialect", "go", "lib/lib.go", "main.go")
	validate := validator(t, "deps-rows")
	seen := 0
	for _, line := range depsRowLines(out) {
		if !strings.HasPrefix(line, `{"row":"coverage",`) {
			continue
		}
		seen++
		if err := validate([]byte(line)); err != nil {
			t.Errorf("%s: %v", line, err)
		}
		bad := regexp.MustCompile(`"state":"[a-z]+"`).ReplaceAllString(line, `"state":"full"`)
		if validate([]byte(bad)) == nil {
			t.Errorf("the schema accepted %s", bad)
		}
	}
	if code != 0 || seen != 12 {
		t.Errorf("exit %d with %d coverage rows, want 12", code, seen)
	}
}

// LP2-11: the row wire shows all three states and their grounds.
func TestDepsCoverageRowsMixedGolden(t *testing.T) {
	rows := []deps.Row{deps.Header(schemaVersion)}
	for i, record := range []coverage.Record{
		{Scope: coverage.ScopeFile, Family: coverage.Family(deps.KindImport), State: coverage.Vouched, Grounds: []coverage.Code{}},
		{Scope: coverage.ScopeFile, Family: coverage.Family(deps.KindImport), State: coverage.Partial, Grounds: []coverage.Code{coverage.CodeSyntaxError}},
		{Scope: coverage.ScopeFile, Family: coverage.Family(deps.KindImport), State: coverage.Unvouched, Grounds: []coverage.Code{coverage.CodeOversize}},
	} {
		rows = append(rows, deps.Row{Kind: deps.RowCoverage, Path: "fixture", I: i, Coverage: record})
	}
	var out bytes.Buffer
	if err := view.WriteLines(&out, rows); err != nil {
		t.Fatal(err)
	}
	for _, line := range depsRowLines(out.String())[1:] {
		if err := validator(t, "deps-rows")([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	checkGolden(t, "deps-coverage-mixed.jsonl", out.Bytes())
}
