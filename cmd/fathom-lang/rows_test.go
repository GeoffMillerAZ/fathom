package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func runCmd(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errw bytes.Buffer
	code = run(context.Background(), args, strings.NewReader(""), &out, &errw)
	return out.String(), errw.String(), code
}

var goldenSrc = filepath.Join("testdata", "golden", "src")
var goldenFiles = []string{"main.tf", "a.go", "blob.bin", "misc.yaml", "fingerprint.py"}

// levelCompact matches a measured level in rows output, which is compact JSON.
var levelCompact = regexp.MustCompile(`"level":"(L[1-4]|none)"`)

// HLP-3 (CH-D6): the shape of extract -rows is pinned by a binary golden. A level is what a reading measured, so
// the golden pins the field and not the state of a reading, as the extract golden does.
// Regenerate deliberately: go test ./cmd/fathom-lang -run TestRowsJSONGolden -args -update-golden
func TestRowsJSONGolden(t *testing.T) {
	args := append([]string{"extract", "-rows", "-root", goldenSrc}, goldenFiles...)
	out, errw, code := runCmd(t, args...)
	if code != 0 {
		t.Fatalf("extract -rows exit %d: %s", code, errw)
	}
	checkGolden(t, "rows.jsonl", levelCompact.ReplaceAll([]byte(out), []byte(`"level":"<level>"`)))

	inProc, _, code := runCmd(t, append([]string{"extract", "-rows", "-in-process", "-root", goldenSrc}, goldenFiles...)...)
	if code != 0 || inProc != out {
		t.Errorf("supervised and -in-process rows differ (exit %d)\n--- supervised\n%s\n--- in process\n%s", code, out, inProc)
	}
	if again, _, _ := runCmd(t, args...); again != out {
		t.Error("equal inputs gave different bytes")
	}
}

// joinFields matches the rows-version-2 join positions, which come from lang.Result.Joins: the nested document
// does not carry them, so view.Rows of a decoded document reads every one unknown.
var joinFields = regexp.MustCompile(`,"(to_i|from_i|entity_i|body_token_count)":(null|[0-9]+)`)

// -rows re-shapes the nested output of the same run: the lines are the header and view.Rows of each file in order,
// apart from joins and body token counts the nested document does not carry.
func TestRowsEqualViewRowsOfNested(t *testing.T) {
	nested, _, code := runCmd(t, append([]string{"extract", "-root", goldenSrc}, goldenFiles...)...)
	if code != 0 {
		t.Fatal(code)
	}
	var doc struct {
		SchemaVersion int `json:"schema_version"`
		Files         []struct {
			Path   string       `json:"path"`
			Error  string       `json:"error"`
			Result *lang.Result `json:"result"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(nested), &doc); err != nil {
		t.Fatal(err)
	}
	rows := []view.Row{view.Header(doc.SchemaVersion)}
	for _, f := range doc.Files {
		var r lang.Result
		if f.Result != nil {
			r = *f.Result
		}
		rows = append(rows, view.Rows(f.Path, f.Error, r)...)
	}
	var want bytes.Buffer
	if err := view.WriteJSONLines(&want, rows); err != nil {
		t.Fatal(err)
	}
	got, _, code := runCmd(t, append([]string{"extract", "-rows", "-root", goldenSrc}, goldenFiles...)...)
	got = joinFields.ReplaceAllString(got, "")
	if code != 0 || got != joinFields.ReplaceAllString(want.String(), "") {
		t.Errorf("-rows output is not the header and view.Rows of the nested document (exit %d)\n--- want\n%s\n--- got\n%s", code, want.String(), got)
	}
}

// Same reads, flags and exit codes: a file that cannot be read exits 1 in both modes, and its error is in a file row.
func TestRowsUnreadableFileAndExitCodes(t *testing.T) {
	out, _, code := runCmd(t, "extract", "-rows", "-root", goldenSrc, "a.go", "missing.go")
	if code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	var last map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &last); err != nil {
		t.Fatal(err)
	}
	if last["row"] != "file" || last["path"] != "missing.go" || last["has_result"] != false || last["error"] == "" {
		t.Errorf("last row = %v, want the file row of missing.go with an error and no result", last)
	}
	if _, _, code := runCmd(t, "extract", "-rows"); code != 2 {
		t.Errorf("-rows without PATH exit %d, want 2", code)
	}
	if _, _, code := runCmd(t, "extract", "-rows", "-deadline", "0s", "a.go"); code != 2 {
		t.Errorf("-rows with a bad -deadline exit %d, want 2", code)
	}
}

// Without -rows the output is the nested document, unchanged (CH-D2).
func TestExtractWithoutRowsIsNested(t *testing.T) {
	out, _, code := runCmd(t, append([]string{"extract", "-root", goldenSrc}, goldenFiles...)...)
	if code != 0 || !strings.HasPrefix(out, "{\n  \"schema_version\": 1,\n  \"files\": [") || strings.Contains(out, `"row"`) {
		t.Errorf("extract without -rows changed (exit %d):\n%.200s", code, out)
	}
}

var schemaNames = []string{
	"boundaries",
	"capabilities",
	"catalog-import",
	"contract-catalog",
	"contract",
	"delta",
	"gitlab",
	"pathfilters",
	"resources",
	"resources-policies",
	"rollup",
	"treedelta",
	"package-record",

	"interface",
	"interface-diff",
	"extract",
	"rows",
	"at",
	"window",
	"outline",
	"links",
	"links-brief",
	"inventory",
	"check",
	"find",
	"facts",
	"closure",
	"closure-brief",
	"closure-go-packages",
	"closure-rows",
	"cycles",
	"paths",
	"deps",
	"deps-rows",
	"deps-tree",
	"review",
	"review-brief",
	"needs",
	"needs-target",
	"occurrences",
	"pack",
	"annotate",
	"dialects",
	"keys",
	"delta-graphql",
	"delta-cue",
	"lockfile",
	"agent-config",
	"owners",
	"ignored",
	"serve",
	"dossier",
	"mutants",
	"receipt",
	"archive",
	"catalog-diff",
	"callkeys",
	"envjoin",
	"callfit",
	"unused-exports",
	"segment",
	"align",
	"roles",
	"compat",
	"commands",
	"pathfilters-changed",
}

// HLP-3: the schemas the binary embeds are pinned by binary goldens and equal the published copies.
func TestSchemaSubcommandGoldensAndPublishedCopies(t *testing.T) {
	for _, name := range schemaNames {
		out, errw, code := runCmd(t, "schema", name)
		if code != 0 {
			t.Fatalf("schema %s exit %d: %s", name, code, errw)
		}
		checkGolden(t, "schema-"+name+".json", []byte(out))
		if !json.Valid([]byte(out)) {
			t.Errorf("schema %s is not JSON", name)
		}
		var doc map[string]any
		json.Unmarshal([]byte(out), &doc)
		if doc["$schema"] != "https://json-schema.org/draft/2020-12/schema" {
			t.Errorf("schema %s declares %v, want draft 2020-12", name, doc["$schema"])
		}
		file := name + ".schema.json"
		beside, err := os.ReadFile(filepath.Join("schemas", file))
		if err != nil {
			t.Fatal(err)
		}
		published, err := os.ReadFile(filepath.Join("..", "..", "docs", "schema", "fathom-lang", file))
		if err != nil {
			t.Fatalf("the schema is not published: %v", err)
		}
		if !bytes.Equal(beside, published) {
			t.Errorf("%s: the copy under docs/schema/fathom-lang differs from the source beside the command", file)
		}
		if string(beside) != out {
			t.Errorf("%s: the embedded schema differs from the source beside the command", file)
		}
	}
	entries, err := os.ReadDir(filepath.Join("..", "..", "docs", "schema", "fathom-lang"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(schemaNames) {
		t.Errorf("docs/schema/fathom-lang holds %d files, want %d: a published schema has no source beside the command", len(entries), len(schemaNames))
	}
}

func TestSchemaSubcommandMisuse(t *testing.T) {
	if _, _, code := runCmd(t, "schema"); code != 2 {
		t.Errorf("schema with no name exit %d, want 2", code)
	}
	if _, _, code := runCmd(t, "schema", "nope"); code != 2 {
		t.Errorf("schema nope exit %d, want 2", code)
	}
	if _, _, code := runCmd(t, "schema", "extract", "rows"); code != 2 {
		t.Errorf("schema with two names exit %d, want 2", code)
	}
}

// CH-D6: the usage text names the new surface and marks it provisional.
func TestRowsUsageMarksProvisional(t *testing.T) {
	out, _, _ := runCmd(t, "help", "-all")
	for _, want := range []string{"-rows", "fathom-lang schema NAME", "\n  deps-rows\n", "\n  roles\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("usage lacks %q", want)
		}
	}
	for _, key := range []string{"extract -rows", "fathom-lang schema (provisional"} {
		i := strings.Index(out, key)
		if i < 0 {
			t.Errorf("usage has no paragraph starting %q", key)
			continue
		}
		window := out[i:min(len(out), i+700)]
		if !strings.Contains(strings.ToLower(window), "provisional") {
			t.Errorf("usage does not mark %q as provisional", key)
		}
	}
}

// validator compiles a JSON Schema (draft 2020-12) with the CUE module pinned in go.mod and checks one JSON
// document against it.
func validator(t *testing.T, name string) func(doc []byte) error {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("schemas", name+".schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	return schemaChecker(t, name, src)
}

func validateRows(check func([]byte) error, jsonl string) error {
	for n, line := range strings.Split(strings.TrimSuffix(jsonl, "\n"), "\n") {
		if err := check([]byte(line)); err != nil {
			return fmt.Errorf("line %d: %w", n+1, err)
		}
	}
	return nil
}

// HLP-3: every golden output validates against its schema.
func TestSchemasAcceptGoldens(t *testing.T) {
	golden := filepath.Join("testdata", "golden")
	for _, c := range []struct{ schema, file string }{{"extract", "extract.json"}, {"at", "at.json"}, {"outline", "outline.json"}, {"check", "check.json"}} {
		b, err := os.ReadFile(filepath.Join(golden, c.file))
		if err != nil {
			t.Fatal(err)
		}
		if err := validator(t, c.schema)(b); err != nil {
			t.Errorf("%s does not validate against the %s schema: %v", c.file, c.schema, err)
		}
	}
	for _, v := range slices.Sorted(maps.Keys(verbTests)) {
		for _, g := range verbTests[v].Goldens {
			out, errw, code := runCmd(t, g.Args...)
			if code != 0 {
				t.Fatalf("%v: exit %d: %s", g.Args, code, errw)
			}
			if err := validator(t, g.Schema)([]byte(out)); err != nil {
				t.Errorf("%v does not validate against the %s schema: %v", g.Args, g.Schema, err)
			}
		}
	}
	diff, errw, code := runCmd(t, catalogDiffArgs()...)
	if code != 0 {
		t.Fatalf("catalog diff: exit %d: %s", code, errw)
	}
	if err := validator(t, "catalog-diff")([]byte(diff)); err != nil {
		t.Errorf("catalog diff does not validate: %v", err)
	}
	rows, _, code := runCmd(t, append([]string{"extract", "-rows", "-root", goldenSrc}, goldenFiles...)...)
	if code != 0 {
		t.Fatal(code)
	}
	if err := validateRows(validator(t, "rows"), rows); err != nil {
		t.Errorf("-rows output does not validate against the rows schema: %v", err)
	}
	// An unreadable file's row validates too.
	rows, _, _ = runCmd(t, "extract", "-rows", "-root", goldenSrc, "missing.go")
	if err := validateRows(validator(t, "rows"), rows); err != nil {
		t.Errorf("rows of an unreadable file do not validate: %v", err)
	}
}

// HLP-3 valid and invalid pairs (schema/AGENTS.md): testdata/schema/valid/<shape>.<case>.json is accepted and
// testdata/schema/invalid/<shape>.<case>.json is rejected by the schema its <shape> names. Each invalid fixture
// shape has a valid twin.
func TestSchemaFixturePairs(t *testing.T) {
	for _, dir := range []string{"valid", "invalid"} {
		files, err := filepath.Glob(filepath.Join("testdata", "schema", dir, "*.json"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no %s fixtures: %v", dir, err)
		}
		for _, f := range files {
			shape, _, _ := strings.Cut(filepath.Base(f), ".")
			doc, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			err = validator(t, shape)(doc)
			if dir == "valid" && err != nil {
				t.Errorf("%s: rejected: %v", f, err)
			}
			if dir == "invalid" && err == nil {
				t.Errorf("%s: accepted, want rejected", f)
			}
		}
	}
	// The faults the row says the schema rejects are all present.
	for _, want := range []string{"rows.missing-required-field.json", "rows.wrong-type.json", "rows.unknown-row-kind.json", "extract.missing-required-field.json", "extract.wrong-type.json", "at.missing-required-field.json", "at.wrong-type.json", "outline.missing-required-field.json", "outline.wrong-type.json", "deps.missing-required-field.json", "deps.wrong-type.json", "deps-rows.missing-required-field.json", "deps-rows.wrong-type.json", "deps-rows.unknown-row-kind.json", "deps-rows.wrong-rows-version.json", "deps.wrong-schema-version.json", "deps.negative-schema-version.json", "deps-rows.wrong-schema-version.json", "deps-rows.negative-schema-version.json", "deps-rows.skip-missing-reason.json"} {
		if _, err := os.Stat(filepath.Join("testdata", "schema", "invalid", want)); err != nil {
			t.Errorf("missing invalid fixture %s", want)
		}
	}
	invalid, _ := filepath.Glob(filepath.Join("testdata", "schema", "invalid", "*.json"))
	for _, f := range invalid {
		shape, _, _ := strings.Cut(filepath.Base(f), ".")
		twins, _ := filepath.Glob(filepath.Join("testdata", "schema", "valid", shape+".*.json"))
		if len(twins) == 0 {
			t.Errorf("%s has no valid twin", f)
		}
	}
}

func jsonTags(v any) []string {
	var out []string
	rt := reflect.TypeOf(v)
	for i := 0; i < rt.NumField(); i++ {
		tag := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
		if tag != "" && tag != "-" {
			out = append(out, tag)
		}
	}
	return out
}

// omitemptyTags returns the JSON tags of v's struct that carry omitempty or omitzero: the properties a schema must not require.
func omitemptyTags(v any) []string {
	var out []string
	rt := reflect.TypeOf(v)
	for i := 0; i < rt.NumField(); i++ {
		name, opts, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ",")
		if name != "" && name != "-" && (slices.Contains(strings.Split(opts, ","), "omitempty") || slices.Contains(strings.Split(opts, ","), "omitzero")) {
			out = append(out, name)
		}
	}
	return out
}

func loadSchemaDoc(t *testing.T, name string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("schemas", name+".schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func defOf(t *testing.T, doc map[string]any, name string) (props map[string]any, required []string) {
	t.Helper()
	defs, _ := doc["$defs"].(map[string]any)
	d, _ := defs[name].(map[string]any)
	if d == nil {
		t.Fatalf("the schema has no $defs.%s", name)
	}
	props, _ = d["properties"].(map[string]any)
	req, _ := d["required"].([]any)
	for _, r := range req {
		required = append(required, r.(string))
	}
	if d["additionalProperties"] != false {
		t.Errorf("$defs.%s does not close its properties with additionalProperties false", name)
	}
	return props, required
}

// HLP-3 drift guard, schema side: every JSON tag of Result, Symbol, Reference, Unresolved and Fact is a required
// property of the schemas, in the nested shape and in the rows. A new field fails here until a schema carries it.
func TestSchemasCoverEveryJSONTag(t *testing.T) {
	resultScalars := []string{"dialect", "language", "skipped", "level", "incomplete"}
	if got := jsonTags(lang.Result{}); !reflect.DeepEqual(got, []string{"dialect", "language", "skipped", "symbols", "references", "unresolved", "facts", "level", "incomplete", "notes", "stop", "syntax_errors", "syntax_error_count", "structure"}) {
		t.Errorf("lang.Result's JSON tags changed to %v: extend the schemas, the rows and this guard", got)
	}
	check := func(which string, doc map[string]any, shapes []verbShape) {
		for _, s := range shapes {
			props, required := defOf(t, doc, s.def)
			for _, tag := range s.tags {
				if _, ok := props[tag]; !ok {
					t.Errorf("%s schema $defs.%s lacks property %q", which, s.def, tag)
				}
				optional := s.def == "HeaderRow" && (tag == "schema" || tag == "tier") ||
					(tag == "lines" || tag == "to_key_reason") && (s.def == "Reference" || s.def == "ReferenceRow") ||
					lx54Optional[tag] && (s.def == "Symbol" || s.def == "SymbolRow") ||
					tag == "input_bytes" && s.def == "Unknown" ||
					tag == "body_token_count" && s.def == "SymbolRow" ||
					tag == "expected" && (s.def == "SyntaxError" || s.def == "SyntaxErrorRow") ||
					tag == "syntax_errors" && s.def == "Result" ||
					tag == "stop" && (s.def == "Result" || s.def == "FileRow") || // LX-54s: omitted unless an engine budget ended the read

					tag == "structure" && (s.def == "Result" || s.def == "FileRow") || // omitted when nothing was found
					tag == "syntax_error_count" && (s.def == "Result" || s.def == "FileRow" || s.def == "Outline")
				// LX-53b N-D6: the outline's unfit count is omitted when 0 and for every dialect but TypeScript and JavaScript.
				// LX-6: the doc span is additive and omitted when 0 (none or unknown).
				if (tag == "doc_line" || tag == "doc_end_line") && (s.def == "Symbol" || s.def == "SymbolRow" || s.def == "Node") {
					optional = true
				}
				// LP2-40: visibility is additive and omitted when no claim is made.
				if (tag == "visibility" || tag == "visibility_unknown") && (s.def == "Symbol" || s.def == "SymbolRow") {
					optional = true
				}
				// LX-55b: the operand range carrier is additive and omitted when empty.
				if (tag == "range" || tag == "range_withheld") && !strings.HasPrefix(s.def, "Symbol") && s.def != "Expression" {
					optional = true
				}
				// LP2-47e: every mention has a range, and only a reason can be absent.
				if s.def == "Mention" {
					optional = tag == "reason"
				}
				// LP2-176: the reason of a plain YAML file with no key paths, omitted otherwise.
				if tag == "reason" && (s.def == "Query" && which == "window" || s.def == "Outline" && which == "outline" || s.def == "Query" && which == "at") {
					optional = true
				}
				// LP2-56d: a licences file has a reason only when unknown, and a custom tag has no expression.
				if tag == "reason" && s.def == "File" && which == "licences" || tag == "expression" && s.def == "Expression" {
					optional = true
				}
				// LP2-56e: only a manifest file has one, and only its state is always written.
				if tag == "manifest" && s.def == "File" && which == "licences" || tag != "state" && s.def == "Manifest" && which == "licences" {
					optional = true
				}
				// LP2-63c: only the exported predicate states a note on a flip.
				if tag == "note" && (s.def == "Flip" || s.def == "GitFlip") && which == "bisect" {
					optional = true
				}
				// LP2-79: a claim has the line or the target its kind takes, and only yes has a known evidence line.
				// LP2-51a: only occurs takes a name, and only its yes has ranges.
				if (s.def == "Cited" || s.def == "Leaf") && (tag == "line" || tag == "target" || tag == "evidence_line" || tag == "name" || tag == "ranges") {
					optional = true
				}
				// LP2-205: only a widened file that a chain of read arcs joins has the mark.
				if tag == "reached" && s.def == "AffectedFile" {
					optional = true
				}
				// LP2-28: old stoppers streams have codes and counts only.
				// TestStoppersGroundsCompatibility checks both generations.
				if which == "stoppers" && s.def == "RankedStopper" && (tag == "class" || tag == "reasons") {
					optional = true
				}
				// LP2-211: only a graph of several roots names the root of a first position.
				if tag == "first_root" && s.def == "Stop" {
					optional = true
				}
				if optional && contains(required, tag) {
					t.Errorf("%s schema $defs.%s requires optional property %q", which, s.def, tag)
				}
				if !optional && !contains(required, tag) {
					t.Errorf("%s schema $defs.%s does not require %q", which, s.def, tag)
				}
			}
			if len(props) != len(s.tags) {
				t.Errorf("%s schema $defs.%s has %d properties, want %d", which, s.def, len(props), len(s.tags))
			}
		}
	}
	// Archive entries share the optional reference fields with extract.
	check("archive", loadSchemaDoc(t, "archive"), []verbShape{
		{"Reference", jsonTags(lang.Reference{})},
	})
	check("extract", loadSchemaDoc(t, "extract"), []verbShape{
		{"Result", jsonTags(lang.Result{})},
		{"Symbol", jsonTags(lang.Symbol{})},
		{"Reference", jsonTags(lang.Reference{})},
		{"Unresolved", jsonTags(lang.Unresolved{})},
		{"Fact", jsonTags(lang.Fact{})},
		{"SyntaxError", jsonTags(lang.SyntaxError{})},
	})
	check("check", loadSchemaDoc(t, "check"), []verbShape{
		{"SyntaxError", jsonTags(lang.SyntaxError{})},
	})
	rowKey := []string{"row", "path", "i"}
	check("rows", loadSchemaDoc(t, "rows"), []verbShape{
		{"SymbolRow", append(append(append([]string{}, rowKey...), jsonTags(lang.Symbol{})...), "body_token_count")},
		{"ReferenceRow", append(append(append([]string{}, rowKey...), jsonTags(lang.Reference{})...), "to_i", "from_i")},
		{"UnresolvedRow", append(append(append([]string{}, rowKey...), jsonTags(lang.Unresolved{})...), "from_i")},
		{"FactRow", append(append(append([]string{}, rowKey...), jsonTags(lang.Fact{})...), "entity_i")},
		{"NoteRow", []string{"row", "path", "i", "note"}},
		{"SiteRow", []string{"row", "path", "i", "reference_i", "line"}},
		{"SyntaxErrorRow", append(append([]string{}, rowKey...), jsonTags(lang.SyntaxError{})...)},
		{"HeaderRow", []string{"row", "rows_version", "schema_version", "schema", "tier"}},
		{"FileRow", append(append([]string{"row", "path", "error"}, resultScalars...), "has_result", "null_arrays", "syntax_error_count", "stop", "structure")},
	})
	// The at schema carries lang.Symbol for its enclosing and touched symbols.
	check("at", loadSchemaDoc(t, "at"), []verbShape{{"Symbol", jsonTags(lang.Symbol{})}})
	check("find", loadSchemaDoc(t, "find"), []verbShape{{"Symbol", jsonTags(lang.Symbol{})}})
	// Window projects the symbol to its line positions and omits the exact-node fingerprint fields.
	var windowSymbolTags []string
	for _, tag := range jsonTags(lang.Symbol{}) {
		if !lx54Optional[tag] {
			windowSymbolTags = append(windowSymbolTags, tag)
		}
	}
	check("window", loadSchemaDoc(t, "window"), []verbShape{
		{"Plan", jsonTags(view.WindowPlan{})},
		{"Query", jsonTags(windowAnswer{})},
		{"Symbol", windowSymbolTags},
	})
	check("annotate", loadSchemaDoc(t, "annotate"), []verbShape{
		{"Symbol", jsonTags(lang.Symbol{})}, {"Unknown", jsonTags(annotationRow{})},
	})
	// The outline schema carries view.OutlineDoc and view.OutlineNode, and every lang.Symbol tag is either a node
	// field or named here as one an outline does not carry (CH-D4: an outline adds no text and drops what is not
	// structure).
	check("outline", loadSchemaDoc(t, "outline"), []verbShape{
		{"Outline", jsonTags(view.OutlineDoc{})},
		{"Node", jsonTags(view.OutlineNode{})},
		{"File", []string{"path", "error", "outline"}},
	})
	notInOutline := map[string]bool{"package": true, "tier": true, "visibility": true, "visibility_unknown": true}
	for tag := range lx54Optional { // exact-node facts, not outline structure
		notInOutline[tag] = true
	}
	check("catalog-diff", loadSchemaDoc(t, "catalog-diff"), []verbShape{
		{"CatalogDiff", jsonTags(iac.CatalogDiff{})}, {"DiffSide", jsonTags(iac.DiffSide{})}, {"TypeRef", jsonTags(iac.TypeRef{})},
		{"UnreadType", jsonTags(iac.UnreadType{})}, {"CatalogAttributeChange", jsonTags(iac.CatalogAttributeChange{})},
	})
	nodeTags := jsonTags(view.OutlineNode{})
	for _, tag := range jsonTags(lang.Symbol{}) {
		if !notInOutline[tag] && !contains(nodeTags, tag) {
			t.Errorf("lang.Symbol field %q is neither an outline node field nor listed as left out of outlines", tag)
		}
	}
	for _, v := range slices.Sorted(maps.Keys(verbTests)) {
		for _, name := range slices.Sorted(maps.Keys(verbTests[v].Schemas)) {
			if shapes := verbTests[v].Schemas[name]; shapes != nil {
				check(name, loadSchemaDoc(t, name), shapes)
			}
		}
	}
}

// lx54Optional names the omit-empty Go fingerprint fields of lang.Symbol.
var lx54Optional = map[string]bool{"body_fingerprint": true, "signature_fingerprint": true, "byte_fingerprint": true, "context": true, "node": true, "fingerprint_withheld": true, "signature_shape_fingerprint": true}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// The SQL example of the row contract. One executed example, in an in-memory SQLite database loaded from the rows
// through the driver already in go.mod, from a test outside the door's closure.
const (
	sqlSymbolsPerKind = `SELECT path, canonical, COUNT(*) FROM symbol GROUP BY path, canonical ORDER BY path, canonical`
	sqlNoInFileTarget = `SELECT r.path, r."from", r."to", r.line FROM reference r LEFT JOIN symbol s ON s.path = r.path AND s.key = r.to_key WHERE s.key IS NULL ORDER BY r.path, r.i`
)

func loadRows(t *testing.T, db *sql.DB, jsonl string) {
	t.Helper()
	for _, ddl := range []string{
		`CREATE TABLE file (path TEXT, error TEXT, dialect TEXT, language TEXT, skipped TEXT, level TEXT, incomplete INTEGER, has_result INTEGER)`,
		`CREATE TABLE symbol (path TEXT, i INTEGER, key TEXT, name TEXT, package TEXT, kind TEXT, canonical TEXT, line INTEGER, end_line INTEGER, signature TEXT, tier TEXT)`,
		`CREATE TABLE reference (path TEXT, i INTEGER, "from" TEXT, "to" TEXT, to_key TEXT, edge TEXT, raw TEXT, strategy TEXT, line INTEGER)`,
		`CREATE TABLE unresolved (path TEXT, i INTEGER, "from" TEXT, edge TEXT, raw TEXT, reason TEXT, line INTEGER)`,
		`CREATE TABLE fact (path TEXT, i INTEGER, entity TEXT, key TEXT, value TEXT, line INTEGER)`,
		`CREATE TABLE note (path TEXT, i INTEGER, note TEXT)`,
	} {
		if _, err := db.Exec(ddl); err != nil {
			t.Fatal(err)
		}
	}
	cols := map[string][]string{
		"file":       {"path", "error", "dialect", "language", "skipped", "level", "incomplete", "has_result"},
		"symbol":     {"path", "i", "key", "name", "package", "kind", "canonical", "line", "end_line", "signature", "tier"},
		"reference":  {"path", "i", "from", "to", "to_key", "edge", "raw", "strategy", "line"},
		"unresolved": {"path", "i", "from", "edge", "raw", "reason", "line"},
		"fact":       {"path", "i", "entity", "key", "value", "line"},
		"note":       {"path", "i", "note"},
	}
	for _, line := range strings.Split(strings.TrimSuffix(jsonl, "\n"), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatal(err)
		}
		kind := m["row"].(string)
		cs, ok := cols[kind]
		if !ok {
			continue // the header
		}
		args := make([]any, len(cs))
		marks := make([]string, len(cs))
		quoted := make([]string, len(cs))
		for i, c := range cs {
			v := m[c]
			if b, ok := v.(bool); ok {
				if b {
					v = 1
				} else {
					v = 0
				}
			}
			args[i], marks[i], quoted[i] = v, "?", `"`+c+`"`
		}
		if _, err := db.Exec(`INSERT INTO `+kind+` (`+strings.Join(quoted, ",")+`) VALUES (`+strings.Join(marks, ",")+`)`, args...); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRowsLoadIntoSQLite(t *testing.T) {
	root := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("x.go", "package x\n\nimport \"fmt\"\n\ntype T struct{}\n\nfunc A() {\n\tB()\n\tfmt.Println()\n}\n\nfunc B() {}\n")
	write("y.go", "package x\n\nfunc C() { A() }\n")
	files := []string{"x.go", "y.go"}
	jsonl, errw, code := runCmd(t, append([]string{"extract", "-rows", "-root", root}, files...)...)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	nestedOut, _, _ := runCmd(t, append([]string{"extract", "-root", root}, files...)...)
	var doc struct {
		Files []struct {
			Path   string      `json:"path"`
			Result lang.Result `json:"result"`
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(nestedOut), &doc); err != nil {
		t.Fatal(err)
	}

	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	loadRows(t, db, jsonl)

	// Symbols per canonical kind per file.
	type kc struct {
		path, canonical string
		n               int
	}
	var want, got []kc
	for _, f := range doc.Files {
		counts := map[string]int{}
		for _, s := range f.Result.Symbols {
			counts[s.Canonical]++
		}
		for c, n := range counts {
			want = append(want, kc{f.Path, c, n})
		}
	}
	sort.Slice(want, func(i, j int) bool {
		if want[i].path != want[j].path {
			return want[i].path < want[j].path
		}
		return want[i].canonical < want[j].canonical
	})
	rs, err := db.Query(sqlSymbolsPerKind)
	if err != nil {
		t.Fatal(err)
	}
	for rs.Next() {
		var k kc
		if err := rs.Scan(&k.path, &k.canonical, &k.n); err != nil {
			t.Fatal(err)
		}
		got = append(got, k)
	}
	rs.Close()
	if len(want) < 3 || !reflect.DeepEqual(got, want) {
		t.Errorf("symbols per canonical kind per file = %v, want %v (and at least 3 groups)", got, want)
	}

	// References with no in-file target: no symbol of the same file has the reference's to_key.
	type nt struct {
		path, from, to string
		line           int
	}
	var wantNT, gotNT []nt
	for _, f := range doc.Files {
		keys := map[string]bool{}
		for _, s := range f.Result.Symbols {
			keys[s.Key] = true
		}
		for _, r := range f.Result.References {
			if !keys[r.ToKey] {
				wantNT = append(wantNT, nt{f.Path, r.From, r.To, r.Line})
			}
		}
	}
	rs, err = db.Query(sqlNoInFileTarget)
	if err != nil {
		t.Fatal(err)
	}
	for rs.Next() {
		var k nt
		if err := rs.Scan(&k.path, &k.from, &k.to, &k.line); err != nil {
			t.Fatal(err)
		}
		gotNT = append(gotNT, k)
	}
	rs.Close()
	if len(wantNT) == 0 || !reflect.DeepEqual(gotNT, wantNT) {
		t.Errorf("references with no in-file target = %v, want %v (and at least one)", gotNT, wantNT)
	}
	// The example is not vacuous on the other side either: some reference does have an in-file target.
	var inFile int
	if err := db.QueryRow(`SELECT COUNT(*) FROM reference r JOIN symbol s ON s.path = r.path AND s.key = r.to_key`).Scan(&inFile); err != nil || inFile == 0 {
		t.Errorf("no reference has an in-file target (%d, %v): the fixture proves nothing", inFile, err)
	}
}

// The queries the test executes are the ones the use-case guide shows.
func TestSQLExampleIsInTheGuide(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "use-cases", "lang-library.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{sqlSymbolsPerKind, sqlNoInFileTarget} {
		if !strings.Contains(string(b), q) {
			t.Errorf("docs/use-cases/lang-library.md does not show the executed query:\n%s", q)
		}
	}
}

// LP2-52: every schema declares a tier, the embedded set passes against its
// published copy and a copy that promises more fails.
func TestSchemaTiersAndCompat(t *testing.T) {
	for _, name := range schemaNameList() {
		out, _, _ := runCmd(t, "schema", name)
		var head struct {
			Tier string `json:"x-tier"`
		}
		if err := json.Unmarshal([]byte(out), &head); err != nil || !slices.Contains([]string{"stable", "provisional", "experimental"}, head.Tier) {
			t.Errorf("schema %s declares tier %q (%v)", name, head.Tier, err)
		}
	}
	published := filepath.Join("..", "..", "docs", "schema", "fathom-lang")
	out, errw, code := runCmd(t, "schema", "-compat", published)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	if err := validator(t, "compat")([]byte(out)); err != nil {
		t.Errorf("report does not validate: %v", err)
	}
	if again, _, _ := runCmd(t, "schema", "-compat", published); again != out {
		t.Error("rerun differs")
	}
	dir := t.TempDir()
	more := `{"type":"object","properties":{"gone":{}}}`
	if err := os.WriteFile(filepath.Join(dir, "at.schema.json"), []byte(more), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, code = runCmd(t, "schema", "-compat", dir)
	if code != 1 || !strings.Contains(out, "#/properties/gone") {
		t.Errorf("removed key: exit %d, output %s", code, out)
	}
	if out, _, code = runCmd(t, "schema", "-compat", t.TempDir()); code == 0 || out != "" {
		t.Errorf("empty copy: exit %d, output %q", code, out)
	}
}
