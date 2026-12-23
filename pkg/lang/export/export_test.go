package export_test

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/cuecontext"
	cuejson "cuelang.org/go/encoding/json"
	"cuelang.org/go/encoding/jsonschema"

	"github.com/geoffmilleraz/fathom/pkg/lang/export"
)

// schemaValidator compiles the vendored OASIS SARIF 2.1.0 schema with no network.
func schemaValidator(t *testing.T) func([]byte) error {
	t.Helper()
	raw, err := os.ReadFile("../../../internal/verify/testdata/sarif/sarif-schema-2.1.0.json")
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
	schema := ctx.BuildFile(f)
	if schema.Err() != nil {
		t.Fatal(schema.Err())
	}
	return func(doc []byte) error {
		e, err := cuejson.Extract("doc.json", doc)
		if err != nil {
			return err
		}
		return schema.Unify(ctx.BuildExpr(e)).Validate(cue.Concrete(true))
	}
}

func write(t *testing.T, run export.Run) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := export.WriteSARIF(&out, run); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestWriteSARIFPassesSchemaValidator(t *testing.T) {
	validate := schemaValidator(t)
	full := export.Run{
		Tool: "a tool", Version: "v1", AutomationID: "a-tool/abc", RepositoryURI: "https://example.invalid/r.git", Revision: "abc",
		Properties: map[string]any{"provenance": map[string]any{"trees": []string{}}},
		Results: []export.Result{
			{RuleID: "r", Message: "m", File: "a.go", Line: 2, EndLine: 3, Fingerprint: "ab"},
			{RuleID: "u", Kind: export.KindOpen, Message: "not read", NoLocation: true},
		},
	}
	for name, run := range map[string]export.Run{"full": full, "empty": {Tool: "a tool"}} {
		if err := validate(write(t, run)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	got := string(write(t, full))
	for _, want := range []string{`"kind": "open"`, `"level": "none"`, `"level": "error"`, `"provenance"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s:\n%s", want, got)
		}
	}
	if strings.Count(got, `"locations"`) != 1 {
		t.Errorf("a result with NoLocation wrote one:\n%s", got)
	}
	bad := strings.Replace(got, `"level": "none"`, `"level": "fatal"`, 1)
	if validate([]byte(bad)) == nil {
		t.Error("the validator does not bite")
	}
}

func TestWriteSARIFRefusesUnencodableProperties(t *testing.T) {
	var out bytes.Buffer
	err := export.WriteSARIF(&out, export.Run{Tool: "a", Properties: map[string]any{"f": func() {}}})
	if err == nil || out.Len() != 0 {
		t.Fatalf("err = %v, wrote %d bytes", err, out.Len())
	}
}
