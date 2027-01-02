package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	cuejson "cuelang.org/go/encoding/json"
	"cuelang.org/go/encoding/jsonschema"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type sarifOut struct {
	Runs []struct {
		Properties struct {
			Provenance *provenance `json:"provenance"`
		} `json:"properties"`
		Results []struct {
			RuleID    string `json:"ruleId"`
			Kind      string `json:"kind"`
			Level     string `json:"level"`
			Locations []struct {
				PhysicalLocation struct {
					ArtifactLocation struct {
						URI string `json:"uri"`
					} `json:"artifactLocation"`
					Region *struct {
						StartLine int `json:"startLine"`
					} `json:"region"`
				} `json:"physicalLocation"`
			} `json:"locations"`
		} `json:"results"`
	} `json:"runs"`
}

// checkSARIF validates out against the vendored SARIF 2.1.0 schema and lists its results as "rule kind level uri".
func checkSARIF(t *testing.T, out string) []string {
	t.Helper()
	raw, err := os.ReadFile("../../internal/verify/testdata/sarif/sarif-schema-2.1.0.json")
	if err != nil {
		t.Fatal(err)
	}
	ctx := cuecontext.New()
	expr, err := cuejson.Extract("schema.json", raw)
	if err != nil {
		t.Fatal(err)
	}
	f, err := jsonschema.Extract(ctx.BuildExpr(expr), &jsonschema.Config{})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := cuejson.Extract("doc.json", []byte(out))
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if err := ctx.BuildFile(f).Unify(ctx.BuildExpr(doc)).Validate(cue.Concrete(true)); err != nil {
		t.Fatalf("schema refused: %v\n%s", err, out)
	}
	var got sarifOut
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Runs) != 1 {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if got.Runs[0].Properties.Provenance == nil {
		t.Fatalf("no provenance header:\n%s", out)
	}
	var lines []string
	for _, r := range got.Runs[0].Results {
		uri := ""
		if len(r.Locations) != 0 {
			uri = r.Locations[0].PhysicalLocation.ArtifactLocation.URI
		}
		lines = append(lines, strings.Join([]string{r.RuleID, r.Kind, r.Level, uri}, " "))
	}
	return lines
}

func sarifTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(name)), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestBoundariesSARIF(t *testing.T) {
	root := sarifTree(t, map[string]string{
		"app.py": "import util\n", "util.py": "", "broken.py": "def (:\n",
		"rules.json": `{"schema_version":1,"rules":[` +
			`{"id":"app","from":["app.py","broken.py"],"deny":["util.py"],"reason":"r"},` +
			`{"id":"none","from":["absent/**"],"deny":["util.py"],"reason":"r"}]}`,
	})
	args := []string{"boundaries", "-sarif", "-root", root, "-rules", filepath.Join(root, "rules.json")}
	out, stderr, code := runCmd(t, args...)
	if code != 1 || !strings.Contains(stderr, "app: violated") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	got := strings.Join(checkSARIF(t, out), "\n")
	for _, want := range []string{"app  error app.py", "app open none broken.py", "none open none "} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(out, root) {
		t.Errorf("the output names the host directory:\n%s", out)
	}
	if again, _, _ := runCmd(t, args...); again != out {
		t.Error("two runs differ")
	}
}

func TestReviewSARIF(t *testing.T) {
	old := sarifTree(t, map[string]string{"a.go": "package a\n", "Dockerfile": "FROM alpine@sha256:" + strings.Repeat("a", 64) + "\n"})
	new := sarifTree(t, map[string]string{"a.go": "package a\n\nfunc (\n", "Dockerfile": "FROM alpine:latest\n"})
	out, stderr, code := runCmd(t, "review", "-sarif", old, new)
	plain, _, plainCode := runCmd(t, "review", old, new)
	if code != plainCode {
		t.Fatalf("exit %d, without -sarif %d: %s", code, plainCode, stderr)
	}
	got := strings.Join(checkSARIF(t, out), "\n")
	for _, want := range []string{"review/syntax-error  warning a.go", "review/coverage open none"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// The flag is not a reading option: the identity is the same with and without it.
	var doc struct {
		Provenance *provenance `json:"provenance"`
	}
	var sarif sarifOut
	if err := json.Unmarshal([]byte(plain), &doc); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(out), &sarif); err != nil {
		t.Fatal(err)
	}
	if doc.Provenance.ReaderIdentity != sarif.Runs[0].Properties.Provenance.ReaderIdentity {
		t.Error("-sarif changed the reader identity")
	}
}

func TestReviewSARIFWeakenedPinsAndPaths(t *testing.T) {
	doc := view.ReviewDoc{Inputs: []view.ReviewInputRow{
		{Path: "a b.yml", Entity: "x", Weakened: view.ReviewYes, PinBefore: "commit", PinAfter: "branch"},
		{Path: "c.yml", Entity: "y", Weakened: view.ReviewUnknown},
		{Path: "d.yml", Entity: "z", Weakened: "no"},
	}}
	got := reviewSARIF(doc, change.Hazards{})
	if len(got) != 2 || got[0].Level != "warning" || got[0].File != "a%20b.yml" || got[1].Kind != "open" || got[1].File != "c.yml" {
		t.Errorf("results = %+v", got)
	}
}

// Every finding of the JSON document that names a weakening is in the SARIF, so a SARIF reader never sees a clean
// run where the JSON reports one.
func TestReviewSARIFCarriesHazardsAndTests(t *testing.T) {
	workflow := "on: push\npermissions:\n  contents: read\njobs:\n  b:\n    runs-on: ubuntu-latest\n    steps:\n      - run: make\n"
	old := sarifTree(t, map[string]string{".github/workflows/ci.yml": workflow, "go.mod": "module example.com/m\n",
		"a_test.go": "package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tt.Error(\"x\")\n}\n\nfunc TestB(t *testing.T) { t.Error(\"y\") }\n"})
	new := sarifTree(t, map[string]string{".github/workflows/ci.yml": strings.Replace(workflow, "contents: read", "contents: write", 1),
		"go.mod":    "module example.com/m\n",
		"a_test.go": "package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tt.Skip()\n\tt.Error(\"x\")\n}\n"})
	out, _, _ := runCmd(t, "review", "-sarif", old, new)
	got := strings.Join(checkSARIF(t, out), "\n")
	// TestB was at line 9 of the old file, past the end of the new one.
	var sarif sarifOut
	if err := json.Unmarshal([]byte(out), &sarif); err != nil {
		t.Fatal(err)
	}
	for _, r := range sarif.Runs[0].Results {
		for _, l := range r.Locations {
			if r.RuleID == "review/test-removed" && l.PhysicalLocation.Region != nil {
				t.Errorf("a removed test has a line in the new tree: %+v", l.PhysicalLocation.Region)
			}
		}
	}
	for _, want := range []string{
		"review/permission-widened  warning .github/workflows/ci.yml",
		"review/test-removed  warning a_test.go",
		"review/test-skipped  warning a_test.go",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestReviewSARIFHazardAndTestUnknowns(t *testing.T) {
	got := reviewSARIF(view.ReviewDoc{Tests: view.TestConservation{
		Weakened: []view.TestAssertions{{TestPosition: view.TestPosition{Path: "w_test.go", Line: 4, Name: "TestW"}, Before: 2, After: 1}},
		Unknown:  []view.ReviewSectionUnknown{{Path: "u_test.go", Side: "new", Reason: "syntax-errors"}},
	}}, change.Hazards{
		Findings:     []change.Hazard{{Class: change.PinWeakened, Path: "p.yml", NewLine: 3}},
		Unknown:      []change.HazardUnknown{{Class: change.PermissionWidened, Path: "h.yml", Reason: "repository-default"}},
		Replacements: []change.Replacement{{Path: "s.yml", Forecast: change.ForecastUnknown}, {Path: "r.yml", Forecast: change.ForecastInPlace}},
	})
	var lines []string
	for _, r := range got {
		lines = append(lines, fmt.Sprintf("%s %s%s %s %d", r.RuleID, r.Level, r.Kind, r.File, r.Line))
	}
	want := []string{
		"review/pin-weakened warning p.yml 3",
		"review/coverage open h.yml 0",
		"review/coverage open s.yml 0",
		"review/test-weakened warning w_test.go 4",
		"review/coverage open u_test.go 0",
	}
	for _, w := range want {
		if !slices.Contains(lines, w) {
			t.Errorf("missing %q in %v", w, lines)
		}
	}
	if len(lines) != len(want) {
		t.Errorf("results = %v", lines)
	}
}

func TestBoundariesSARIFImpliedInitializer(t *testing.T) {
	root := sarifTree(t, map[string]string{
		"ui/main.py": "pass\n", "ui/__init__.py": "import forbidden\n", "forbidden.py": "pass\n",
		"rules.json": `{"schema_version":2,"rules":[{"id":"init","from":["ui/main.py"],"deny_reachable":["forbidden.py"],"reason":"No import through package initialization."}]}`,
	})
	out, stderr, code := runCmd(t, "boundaries", "-sarif", "-root", root, "-rules", filepath.Join(root, "rules.json"))
	if code != 1 || !strings.Contains(stderr, "init: violated") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	got := checkSARIF(t, out)
	if !slices.Contains(got, "init  error ui/main.py") || strings.Contains(out, `"startLine"`) ||
		!strings.Contains(out, "ui/__init__.py") {
		t.Errorf("implied line should locate the file without inventing a region: %s", out)
	}
}

func TestReviewSARIFFileClassUnknowns(t *testing.T) {
	const attr = "*.go linguist-generated=private-value\n"
	old := sarifTree(t, map[string]string{".gitattributes": attr, "a.go": "package a\n"})
	newer := sarifTree(t, map[string]string{".gitattributes": attr, "a.go": "package a\nfunc A() {}\n"})
	out, stderr, code := runCmd(t, "review", "-sarif", old, newer)
	if code != 0 || strings.Contains(out, "private-value") {
		t.Fatalf("review -sarif: exit %d or attribute disclosed: %s", code, stderr)
	}
	results := checkSARIF(t, out)
	for _, side := range []string{"old", "new"} {
		for _, reason := range []string{"file classification unknown", "file classification conflict unknown"} {
			if strings.Count(out, side+" side "+reason) != 1 {
				t.Errorf("missing or repeated %s %s: %v", side, reason, results)
			}
		}
	}
	count := 0
	for _, item := range results {
		if strings.HasPrefix(item, "review/coverage open ") && strings.HasSuffix(item, " a.go") {
			count++
		}
	}
	if count != 4 {
		t.Errorf("got %d open coverage results for a.go, want 4: %v", count, results)
	}
}

func TestReviewSARIFIndependentClassUnknowns(t *testing.T) {
	doc := view.ReviewDoc{Changed: []view.ReviewChanged{
		{Path: "a.go", Old: &view.ReviewSide{Complete: true, FileClass: &view.ReviewFileClass{ConflictUnknown: true}}},
		{Path: "b.go", New: &view.ReviewSide{Complete: true, FileClass: &view.ReviewFileClass{Unknown: []string{"reason"}}}},
		{Path: "c.go", New: &view.ReviewSide{Complete: true, FileClass: &view.ReviewFileClass{Primary: "test"}}},
	}}
	var got []string
	for _, r := range reviewSARIF(doc, change.Hazards{}) {
		if strings.Contains(r.Message, "file classification") {
			got = append(got, r.File+" "+r.Message)
		}
	}
	if !slices.Equal(got, []string{"a.go old side file classification conflict unknown", "b.go new side file classification unknown"}) {
		t.Errorf("class results: %v", got)
	}
}
