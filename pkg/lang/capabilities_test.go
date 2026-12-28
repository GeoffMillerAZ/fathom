package lang_test

import (
	"encoding/json"
	"os"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

var lxCodeSamples = []struct {
	id, path, source, symbol, signature string
	module                              bool
}{
	{"c", "a.c", "int f(void) { return 1; }\n", "f", "int f(void)", false},
	{"cpp", "a.cpp", "int f() { return 1; }\n", "f", "int f()", true},
	{"csharp", "a.cs", "class C { int F() { return 1; } }\n", "C.F", "int F()", false},
	{"go", "a.go", "package p\nfunc F() {}\n", "F", "func F()", false},
	{"java", "A.java", "class A { int f() { return 1; } }\n", "A.f", "int f()", false},
	{"javascript", "a.js", "function f() { return 1; }\n", "f", "function f()", true},
	{"python", "a.py", "def f():\n    return 1\n", "f", "def f():", true},
	{"rust", "a.rs", "fn f() -> i32 { 1 }\n", "f", "fn f() -> i32", false},
	{"typescript", "a.ts", "function f(): number { return 1; }\n", "f", "function f(): number", true},
}

// Exercise the standalone door: ingest readings alone do not prove that
// signatures or module symbols survive public result conversion.
func TestCapabilitiesDefaultCodeFacts(t *testing.T) {
	r := newReader(t)
	matrix := r.CapabilityMatrix()
	for _, tc := range lxCodeSamples {
		t.Run(tc.id, func(t *testing.T) {
			got := extract(t, r, tc.path, tc.source)
			if got.Dialect != tc.id || got.Skipped != "" || got.Incomplete {
				t.Fatalf("default read: dialect=%q skipped=%q incomplete=%t", got.Dialect, got.Skipped, got.Incomplete)
			}
			var signature, module bool
			for _, symbol := range got.Symbols {
				signature = signature || (symbol.Name == tc.symbol && symbol.Signature == tc.signature)
				module = module || symbol.Name == "<module>"
			}
			if !signature || module != tc.module {
				t.Fatalf("signature for %s=%t, module=%t, want module=%t", tc.symbol, signature, module, tc.module)
			}
			row := dialectCapability(t, matrix, tc.id)
			if findCapability(t, row.Capabilities, "signature").State != "proven" ||
				(findCapability(t, row.Capabilities, "module").State == "proven") != module {
				t.Fatal("disclosure differs from default Reader evidence")
			}
		})
	}
}

func TestCapabilitiesReaderIsolation(t *testing.T) {
	r := newReader(t)
	base := r.Dialects()
	i := slices.IndexFunc(base, func(d lang.DialectInfo) bool { return d.ID == "typescript" })
	if i < 0 {
		t.Fatal("no TypeScript dialect")
	}
	read := func() lang.DialectInfo { return r.Dialects()[i] }
	before := read()
	span := findCapability(t, base[i].Capabilities, "span")
	span.Evidence[0].Path = "changed"
	span.Coverage.Numerator = 0
	base[i].Capabilities[0].Name = "changed"
	if !reflect.DeepEqual(before, read()) {
		t.Fatal("mutating returned facts changed Reader metadata")
	}
	matrix := r.CapabilityMatrix()
	want := r.CapabilityMatrix()
	matrix.Facts[0] = "changed"
	matrix.Rings[0].Dialects[0] = "changed"
	matrix.Views[0].Needs[0] = "changed"
	matrix.Dialects[0].Capabilities[0].Name = "changed"
	matrix.Dialects[0].Views[0].State = "changed"
	other := newReader(t)
	if !reflect.DeepEqual(want, r.CapabilityMatrix()) || !reflect.DeepEqual(want, other.CapabilityMatrix()) {
		t.Fatal("mutating returned matrix changed stored registry")
	}
}

func TestCapabilitiesPackDoesNotBorrowRingEvidence(t *testing.T) {
	// justfile is an accepted ring ID without a default reader. A pack
	// can take that ID without taking the built-in support disclosure.
	fsys := sampleFS(t)
	manifest := fsys["dialects/widget-spec/dialect.json"]
	manifest.Data = []byte(strings.ReplaceAll(string(manifest.Data), "widget-spec", "justfile"))
	fsys["dialects/justfile/dialect.json"] = manifest
	fsys["dialects/justfile/doc.json"] = fsys["dialects/widget-spec/doc.json"]
	delete(fsys, "dialects/widget-spec/dialect.json")
	delete(fsys, "dialects/widget-spec/doc.json")
	r := newReader(t, lang.WithDialects(fsys))
	row := dialectCapability(t, r.CapabilityMatrix(), "justfile")
	if !row.Readable {
		t.Fatal("pack dialect missing")
	}
	for _, fact := range row.Capabilities {
		if fact.State != "unmeasured" || len(fact.Evidence) != 0 {
			t.Fatalf("custom fact borrowed evidence: %s is %s", fact.Name, fact.State)
		}
	}
}

func dialectCapability(t *testing.T, matrix lang.CapabilityMatrix, id string) lang.DialectCapabilities {
	t.Helper()
	for _, row := range matrix.Dialects {
		if row.ID == id {
			return row
		}
	}
	t.Fatalf("missing dialect %s", id)
	return lang.DialectCapabilities{}
}

func findCapability(t *testing.T, facts []lang.FactCapability, name string) lang.FactCapability {
	t.Helper()
	for _, fact := range facts {
		if fact.Name == name {
			return fact
		}
	}
	t.Fatalf("missing fact %s", name)
	return lang.FactCapability{}
}

func TestCapabilitiesRegistryAndEvidence(t *testing.T) {
	r := newReader(t)
	m := r.CapabilityMatrix()
	facts := strings.Fields("check deps docspan fingerprint inputs links module read refline resources signature span unit unresolved")
	if !slices.Equal(m.Facts, facts) {
		t.Fatalf("facts %v, want %v", m.Facts, facts)
	}
	goFingerprint := findCapability(t, dialectCapability(t, m, "go").Capabilities, "fingerprint")
	holdout := slices.ContainsFunc(goFingerprint.Evidence, func(evidence lang.CapabilityEvidence) bool {
		return evidence.Path == "docs/bench/readings/library-excellence/lx-54-go-holdout2.md"
	})
	if goFingerprint.State != "proven" || !holdout || goFingerprint.Coverage == nil ||
		goFingerprint.Coverage.Measure != "fingerprint_eligible_symbols" ||
		goFingerprint.Coverage.Numerator != 17099 || goFingerprint.Coverage.Denominator != 25766 {
		t.Fatalf("Go fingerprint lacks its proven eligibility or holdout evidence: %+v", goFingerprint)
	}
	var views []string
	for _, v := range m.Views {
		views = append(views, v.Name)
		switch v.Name {
		case "delta", "treedelta", "review":
			if !slices.Contains(v.Needs, "fingerprint") && !slices.ContainsFunc(v.AnyOf, func(g []string) bool { return slices.Contains(g, "fingerprint") }) {
				t.Errorf("%s misses its fingerprint prerequisite", v.Name)
			}
		}
	}
	slices.Sort(views)
	if !slices.Equal(views, strings.Fields("annotate at closure cycles delta facts find inventory needs neighbors occurrences outline pathrefs paths review rollup rows sbom treedelta window")) {
		t.Fatalf("views %v", views)
	}
	rings := []string{
		"c cloudformation cpp csharp docker-compose dockerfile github-actions go helm java javascript kubernetes kustomize python rust terraform typescript",
		"ansible bash gitlab-ci jenkinsfile justfile kotlin makefile openapi php protobuf ruby sql swift taskfile",
	}
	if len(m.Rings) != len(rings) {
		t.Fatalf("ring count %d", len(m.Rings))
	}
	for i, ring := range m.Rings {
		if ring.Number != i+1 || !slices.Equal(ring.Dialects, strings.Fields(rings[i])) {
			t.Fatalf("ring %d: %v", ring.Number, ring.Dialects)
		}
		for _, id := range ring.Dialects {
			row := dialectCapability(t, m, id)
			if row.Readable == (id == "swift" || id == "justfile") {
				t.Errorf("%s: unexpected default Reader availability %v", id, row.Readable)
			}
			if len(row.Capabilities) != len(facts) {
				t.Fatalf("%s: %d facts, want %d", id, len(row.Capabilities), len(facts))
			}
			for j, f := range row.Capabilities {
				if f.Name != facts[j] || f.Reason == "" ||
					!slices.Contains(strings.Fields("proven partial ceiling unmeasured not-applicable"), f.State) {
					t.Errorf("%s/%s has unexpected capability %s", id, facts[j], f.State)
				}
				if f.State == "partial" {
					c := f.Coverage
					if c == nil || c.Share < 0 || c.Share > 1 || f.Scope == "" || len(f.Evidence) == 0 ||
						(c.Share == 1 && (f.Name != "check" || c.Measure != "syntax_check") &&
							!strings.Contains(f.Reason, " Open part: ")) {
						t.Errorf("%s/%s has no scoped partial proof", id, f.Name)
					}
				}
			}
		}
	}
	for _, tc := range []struct {
		id, fact, state, tier string
		n, d                  int
	}{
		{"go", "check", "proven", "", 1630, 1630},
		{"javascript", "check", "proven", "", 1362, 1370},
		{"python", "check", "partial", "", 1499, 1518},
		{"java", "check", "proven", "", 1551, 1593},
		{"dockerfile", "check", "ceiling", "", 0, 0},
		{"typescript", "check", "ceiling", "", 0, 0},
		{"c", "span", "partial", "A", 5242, 5251},
		{"cpp", "span", "partial", "B", 5933, 5950},
		{"csharp", "span", "partial", "B", 22497, 22499},
		{"typescript", "span", "partial", "", 9926, 9927},
		{"python", "deps", "partial", "", 121, 1314},
		{"javascript", "deps", "partial", "", 448, 1508},
		{"typescript", "deps", "partial", "", 250, 1224},
		{"go", "deps", "partial", "", 749, 1046},
		{"dockerfile", "deps", "partial", "", 0, 86},
		{"dockerfile", "span", "proven", "", 1550, 1550},
		{"terraform", "span", "proven", "", 3111, 3111},
	} {
		f := findCapability(t, dialectCapability(t, m, tc.id).Capabilities, tc.fact)
		c := f.Coverage
		coverageAgrees := c == nil && tc.d == 0
		if c != nil {
			coverageAgrees = c.Numerator == tc.n && c.Denominator == tc.d && c.OracleTier == tc.tier
		}
		if f.State != tc.state || !coverageAgrees {
			t.Errorf("%s/%s: state %q coverage %+v", tc.id, tc.fact, f.State, c)
		}
	}
}

func TestCapabilitiesRingOneApplicability(t *testing.T) {
	m := newReader(t).CapabilityMatrix()
	languages := strings.Fields("c cpp csharp go java javascript python rust typescript")
	modules := strings.Fields("cpp javascript python typescript")
	resources := strings.Fields("cloudformation kubernetes terraform")
	for _, id := range m.Rings[0].Dialects {
		facts := dialectCapability(t, m, id).Capabilities
		code := slices.Contains(languages, id)
		for _, tc := range []struct {
			fact       string
			applicable bool
		}{
			{"inputs", !code},
			{"links", !code},
			{"module", slices.Contains(modules, id)},
			{"resources", slices.Contains(resources, id)},
			{"signature", code || id == "terraform"},
		} {
			f := findCapability(t, facts, tc.fact)
			if (f.State != "not-applicable") != tc.applicable {
				t.Errorf("%s/%s: state %q, applicable %t", id, f.Name, f.State, tc.applicable)
			}
		}
	}
}

// TestCapabilitiesT22KeepsPlannedViewEvidence: a not-applicable deps never
// lifts a graph view of a link-loaded tool dialect above unmeasured, whether
// the view is planned or ships. LX-40 ships closure, cycles and paths, so they
// run (their answer stays incomplete) while LX-40c's view debt caps them; the
// rest stay planned and do not run.
func TestCapabilitiesT22KeepsPlannedViewEvidence(t *testing.T) {
	matrix := newReader(t).CapabilityMatrix()
	shipped := map[string]bool{"closure": true, "cycles": true, "paths": true, "neighbors": false, "pathrefs": false}
	for _, id := range []string{"docker-compose", "github-actions", "kustomize"} {
		row := dialectCapability(t, matrix, id)
		if got := findCapability(t, row.Capabilities, "deps").State; got != "not-applicable" {
			t.Errorf("%s/deps = %q, want not-applicable", id, got)
		}
		for name, runs := range shipped {
			i := slices.IndexFunc(row.Views, func(v lang.ViewCapability) bool { return v.Name == name })
			if i < 0 || row.Views[i].State != "unmeasured" || row.Views[i].Runnable != runs {
				t.Errorf("%s/%s: want unmeasured, runnable %t; got %+v", id, name, runs, row.Views[max(i, 0)])
			}
		}
	}
}

func TestCapabilitiesT27ShipsInventorySBOM(t *testing.T) {
	matrix := newReader(t).CapabilityMatrix()
	for _, tc := range []struct {
		dialect string
		state   string
	}{
		{"docker-compose", "partial"},
		{"github-actions", "partial"},
		{"kustomize", "unmeasured"},
	} {
		row := dialectCapability(t, matrix, tc.dialect)
		i := slices.IndexFunc(row.Views, func(v lang.ViewCapability) bool { return v.Name == "sbom" })
		if i < 0 {
			t.Errorf("%s has no sbom view", tc.dialect)
			continue
		}
		got := row.Views[i]
		if !got.Runnable || got.State != tc.state {
			t.Errorf("%s/sbom: runnable=%t state=%q, want runnable with %s evidence", tc.dialect, got.Runnable, got.State, tc.state)
		}
	}
}

func TestCapabilitiesTerraformStructuralSignature(t *testing.T) {
	r := newReader(t)
	got := extract(t, r, "main.tf", "locals { name = \"unpublished-value\" }\n")
	for _, symbol := range got.Symbols {
		if symbol.Name == "local.name" && symbol.Kind == "TerraformLocal" && symbol.Signature == "locals { name }" {
			return
		}
	}
	t.Fatal("the locals declaration did not retain its structural signature")
}

// TestCapabilitiesReviewNeedsWhatItComposes: review composes the read with
// any of fingerprint, inputs, resources and deps (LX-43a round 2), so a
// dialect with one of them runs review and reads unmeasured under the
// fallback cap; no dialect reads proven or partial for it.
func TestCapabilitiesReviewNeedsWhatItComposes(t *testing.T) {
	matrix := newReader(t).CapabilityMatrix()
	for _, id := range []string{"go", "dockerfile", "github-actions"} {
		row := dialectCapability(t, matrix, id)
		i := slices.IndexFunc(row.Views, func(v lang.ViewCapability) bool { return v.Name == "review" })
		if i < 0 || row.Views[i].State != "unmeasured" {
			t.Errorf("%s/review: want unmeasured, got %+v", id, row.Views[max(i, 0)])
		}
	}
	for _, row := range matrix.Dialects {
		for _, v := range row.Views {
			// LP2-202: Java review has its reading (LP2-182) and composes the
			// partial deps of LX-65.
			if row.ID == "java" && v.Name == "review" && v.State == "partial" {
				continue
			}
			if v.Name == "review" && (v.State == "proven" || v.State == "partial") {
				t.Errorf("%s/review reads %s", row.ID, v.State)
			}
		}
	}
}

func TestSyntaxCheckCeilingForDefaultLineScanners(t *testing.T) {
	matrix := newReader(t).CapabilityMatrix()
	for _, id := range []string{"cmake", "templ"} {
		row := dialectCapability(t, matrix, id)
		check := findCapability(t, row.Capabilities, "check")
		if !row.Readable || check.State != "ceiling" || check.Coverage != nil ||
			findCapability(t, row.Capabilities, "read").State != "proven" {
			t.Errorf("%s exposed no syntax ceiling while its read remained available: %+v", id, row)
		}
	}
}

// LP2-47b measured Python occurrences against CPython tokenize.
func TestCapabilitiesPythonOccurrencesProven(t *testing.T) {
	row := dialectCapability(t, newReader(t).CapabilityMatrix(), "python")
	i := slices.IndexFunc(row.Views, func(v lang.ViewCapability) bool { return v.Name == "occurrences" })
	const reading = "docs/bench/readings/library-platform/lp2-47b-python-occurrences.md"
	if i < 0 || row.Views[i].State != "proven" || row.Views[i].Evidence == nil || row.Views[i].Evidence.Reading != reading {
		t.Fatalf("python occurrences %+v", row.Views)
	}
}

// LP2-161: the span cells of the tool dialects and Rego, and the docspan cells
// of the tool documents.
func TestCapabilitiesToolSpanCells(t *testing.T) {
	m := newReader(t).CapabilityMatrix()
	cell := func(id, name string) lang.FactCapability {
		return findCapability(t, dialectCapability(t, m, id).Capabilities, name)
	}
	const yamlEnds = "docs/bench/readings/library-platform/lp2-87-yaml-ends.md"
	for _, tc := range []struct {
		id, reading string
		n, d        int
	}{
		{"github-actions", yamlEnds, 0, 0},
		{"docker-compose", yamlEnds, 0, 0},
		{"helm", "docs/bench/readings/library-platform/lp2-165-helm-ranges.md", 0, 0},
		{"rego", "docs/bench/readings/lang/rego.json", 2290, 2290},
		{"taskfile", "docs/bench/readings/library-platform/lp2-162-tool-document-ranges.md", 0, 0},
		{"kustomize", "docs/bench/readings/library-platform/lp2-162-tool-document-ranges.md", 0, 0},
		{"package-json", "docs/bench/readings/library-platform/lp2-162-tool-document-ranges.md", 0, 0},
	} {
		f := cell(tc.id, "span")
		if f.State != "proven" || !slices.ContainsFunc(f.Evidence, func(c lang.CapabilityEvidence) bool { return c.Path == tc.reading }) {
			t.Errorf("%s/span: state %q evidence %+v", tc.id, f.State, f.Evidence)
		}
		c := f.Coverage
		if (tc.d == 0) != (c == nil) || (c != nil && (c.Numerator != tc.n || c.Denominator != tc.d)) {
			t.Errorf("%s/span: coverage %+v", tc.id, c)
		}
	}
	for _, id := range strings.Fields("dockerfile docker-compose kubernetes kustomize github-actions gitlab-ci cloudformation ansible") {
		if f := cell(id, "docspan"); f.State != "not-applicable" {
			t.Errorf("%s/docspan: state %q", id, f.State)
		}
	}
	// LP2-244 graded the configuration formats against native parsers.
	for _, id := range strings.Fields("alertmanager ansible argo cloudformation crossplane envoy flux gatekeeper gitlab-ci kyverno openapi otel-collector prometheus") {
		if f := cell(id, "span"); f.State != "proven" {
			t.Errorf("%s/span: state %q", id, f.State)
		}
	}
	for _, id := range strings.Fields("makefile nginx protobuf traefik") {
		if f := cell(id, "span"); f.State != "partial" || f.Coverage == nil {
			t.Errorf("%s/span: state %q coverage %+v", id, f.State, f.Coverage)
		}
	}
	for _, id := range strings.Fields("helm terraform taskfile justfile protobuf") {
		if f := cell(id, "docspan"); f.State == "not-applicable" {
			t.Errorf("%s/docspan: state %q", id, f.State)
		}
	}
}

// LP2-156: the signature of a Markdown section is its heading level. The
// answers are recorded from commonmark.js 0.31.2, front matter and a leading
// byte order mark removed first.
func TestCapabilitiesMarkdownSignature(t *testing.T) {
	const dir = "testdata/markdown-signature"
	read := func(name string) []byte {
		data, err := os.ReadFile(path.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var native map[string][][2]int
	if err := json.Unmarshal(read("commonmark.json"), &native); err != nil {
		t.Fatal(err)
	}
	// What is not listed as the reference lists it, by construct.
	want := map[string]struct {
		listed     [][2]int
		incomplete bool
	}{
		"bare-cr.md":        {[][2]int{{1, 1}}, true},
		"bare-cr-atx.md":    {[][2]int{{1, 1}, {3, 2}}, true},
		"bare-cr-dash.md":   {[][2]int{{1, 1}}, true},
		"bare-cr-equals.md": {[][2]int{{1, 1}, {3, 2}}, true},
		"empty-heading.md":  {[][2]int{{1, 1}, {7, 2}}, true},
		// The reference starts this heading on the definition's line.
		"setext-after-definition.md": {[][2]int{{1, 1}}, true},
	}
	r := newReader(t)
	for name, headings := range native {
		got := extract(t, r, name, string(read(name)))
		listed := [][2]int{}
		for _, s := range got.Symbols {
			level, err := strconv.Atoi(strings.TrimPrefix(s.Signature, "h"))
			if err != nil {
				t.Fatalf("%s:%d signature is not a level", name, s.Line)
			}
			listed = append(listed, [2]int{s.Line, level})
		}
		expect, special := want[name]
		if !special {
			expect.listed = headings
		}
		if !slices.Equal(listed, expect.listed) || got.Incomplete != expect.incomplete || got.Incomplete != (len(got.Notes) > 0) {
			t.Errorf("%s: listed %v incomplete %v notes %d, want %v %v", name, listed, got.Incomplete, len(got.Notes), expect.listed, expect.incomplete)
		}
	}

	row := dialectCapability(t, r.CapabilityMatrix(), "markdown")
	const reading = "docs/bench/readings/library-platform/lp2-156-capabilities-markdown-signature.md"
	signature := findCapability(t, row.Capabilities, "signature")
	if signature.State != "proven" || len(signature.Evidence) == 0 || signature.Evidence[0].Path != reading {
		t.Errorf("markdown signature %+v", signature)
	}
	for _, name := range []string{"outline", "find", "annotate"} {
		i := slices.IndexFunc(row.Views, func(v lang.ViewCapability) bool { return v.Name == name })
		if i < 0 || row.Views[i].State != "proven" {
			t.Errorf("markdown %s is not proven", name)
		}
	}
}
