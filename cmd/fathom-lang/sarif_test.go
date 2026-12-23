package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	cuejson "cuelang.org/go/encoding/json"
	"cuelang.org/go/encoding/jsonschema"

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
	got := reviewSARIF(doc)
	if len(got) != 2 || got[0].Level != "warning" || got[0].File != "a%20b.yml" || got[1].Kind != "open" || got[1].File != "c.yml" {
		t.Errorf("results = %+v", got)
	}
}
