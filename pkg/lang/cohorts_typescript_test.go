package lang_test

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/internal/langroute"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LH-5. A range is about this construct, never the dialect-wide check
// capability. Keep the grammar ceiling and the public syntax result intact.
func TestTypeScriptCohorts(t *testing.T) {
	const reading = "docs/bench/readings/language-bringup/lh-5-typescript.md"
	data := func(name string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join("testdata", "lh-5-typescript", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	hash := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	var spec struct {
		Versions, Previous          map[string]string
		Positive, Negative, Support string
		HeldOut                     string `json:"held_out"`
	}
	type release struct {
		Version     string
		Diagnostics map[string][]json.RawMessage
		Fixtures    map[string]string
	}
	var answer struct {
		Selection, Integrity, Judge string
		Releases                    []release
	}
	if err := json.Unmarshal(data("selection.json"), &spec); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data("answers.json"), &answer); err != nil {
		t.Fatal(err)
	}
	judge, err := os.ReadFile(filepath.Join("..", "..", "calibration", "oracles", "lang-library", "lh-5-typescript", "judge.py"))
	if err != nil {
		t.Fatal(err)
	}
	if hash(judge) != answer.Judge || hash(data("selection.json")) != answer.Selection || hash(data("integrity.json")) != answer.Integrity {
		t.Fatal("replay the pinned compilers before changing the inputs")
	}
	answers := map[string]release{}
	for _, v := range answer.Releases {
		if _, dup := answers[v.Version]; dup {
			t.Fatalf("duplicate version %q", v.Version)
		}
		answers[v.Version] = v
	}
	if len(answers) != 14 || len(spec.Versions) != len(answers) {
		t.Fatal("compiler inventory drift")
	}
	checked := map[string]map[string]bool{}
	check := func(minor, name string, src []byte, accept bool) {
		t.Helper()
		version := spec.Versions[minor]
		a := answers[version]
		diagnostics := a.Diagnostics[name]
		if !strings.HasPrefix(version, minor+".") || a.Fixtures[name] != hash(src) || diagnostics == nil || accept != (len(diagnostics) == 0) {
			t.Fatalf("missing, stale or unexpected result %s at %s", name, minor)
		}
		for _, raw := range diagnostics {
			var fields []json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil || len(fields) != 3 {
				t.Fatal("malformed diagnostic")
			}
			var line, column int
			var code string
			if json.Unmarshal(fields[0], &line) != nil || json.Unmarshal(fields[1], &column) != nil || json.Unmarshal(fields[2], &code) != nil || line <= 0 || column <= 0 || !strings.HasPrefix(code, "TS") {
				t.Fatalf("missing diagnostic location %s at %s", name, minor)
			}
		}
		if checked[version] == nil {
			checked[version] = map[string]bool{}
		}
		checked[version][name] = true
	}
	for minor := range spec.Versions {
		check(minor, "positive", []byte(spec.Positive), true)
		check(minor, "negative", []byte(spec.Negative), false)
	}
	check("4.8", "held_out", []byte(spec.HeldOut), false)
	check("4.9", "held_out", []byte(spec.HeldOut), true)

	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	raw, err := langroute.NewRouter()
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	read := func(name string, src []byte, negative bool, want ...string) {
		t.Helper()
		file := name + ".ts"
		parsed, err := raw.ExtractFileDoc("fixture", nil, file, src)
		if err != nil || parsed.Skipped != "" || parsed.Incomplete != "" || parsed.Syntax.Positions == nil || (parsed.Syntax.Count > 0) != negative {
			t.Fatalf("missing or unexpected grammar report %s: %+v %v", name, parsed.Syntax, err)
		}
		got, err := reader.Extract(context.Background(), lang.File{Path: file, Src: src})
		if err != nil || got.Skipped != "" || got.Incomplete || got.Dialect != "typescript" || got.SyntaxErrorCount != parsed.Syntax.Count || got.SyntaxErrors != nil {
			t.Fatalf("%s: reader must retain the count and withhold the public check: %v", name, err)
		}
		if negative {
			return
		}
		var names []string
		for _, s := range got.Symbols {
			names = append(names, s.Kind+" "+s.Name)
		}
		if !slices.Equal(names, append([]string{"JSModule <module>"}, want...)) {
			t.Fatalf("%s got %v, want module and %v", name, names, want)
		}
	}
	read("positive", []byte(spec.Positive), false, "TSType Shape", "JSField Shape.value")
	read("negative", []byte(spec.Negative), true)
	read("held_out", []byte(spec.HeldOut), false, "JSConst routes")
	names := map[string][]string{
		"conditional_type": {"TSType Item"}, "const_type_parameter": {"JSFunc f"},
		"nullish_coalescing": {"JSConst a", "JSConst b"}, "optional_chaining": {"JSConst a", "JSConst c"},
		"satisfies_operator": {"JSConst a"}, "template_literal_type": {"TSType Name"},
		"type_only_import": {}, "using_declaration": {"JSFunc open", "JSFunc f"}, "variadic_tuple": {"TSType Prepend"},
	}
	tables, err := lang.LoadCohorts()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range tables["typescript"] {
		if row.Oracle != "tsc" || row.State != lang.CohortProven || row.Reading != reading {
			t.Errorf("%s missing cohort proof", row.ID)
		}
		for _, name := range row.Constructs {
			want, ok := names[name]
			if !ok {
				t.Fatal("unknown or repeated construct", name)
			}
			delete(names, name)
			src, err := os.ReadFile(filepath.Join("testdata", "cohorts", "typescript", name+".ts"))
			if err != nil {
				t.Fatal(err)
			}
			check(row.From, name, src, true)
			check(row.To, name, src, true)
			check(spec.Previous[row.From], name, src, false)
			read(name, src, false, want...)
			if name == "type_only_import" {
				checkTypeOnlyEdge(t, name+".ts", src, []byte(spec.Support))
			}
		}
	}
	if len(names) != 0 || len(tables["typescript"]) != 8 {
		t.Fatal("changed cohort corpus")
	}
	for version, a := range answers {
		if len(checked[version]) != len(a.Diagnostics) || len(checked[version]) != len(a.Fixtures) {
			t.Fatal("unmatched answers", version)
		}
	}
}

func checkTypeOnlyEdge(t *testing.T, file string, src, support []byte) {
	t.Helper()
	d, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	repo := fstest.MapFS{"a.d.ts": {Data: support}, file: {Data: src}}
	got, err := d.ReadFile(context.Background(), repo, deps.Input{Path: file, Dialect: "typescript"}, src)
	if err != nil || !got.Complete || len(got.Unknowns) > 0 || len(got.Edges) != 1 || got.Edges[0].Kind != deps.KindImport || got.Edges[0].To != "a.d.ts" {
		t.Fatalf("missing type-only dependency: %+v %v", got, err)
	}
}
