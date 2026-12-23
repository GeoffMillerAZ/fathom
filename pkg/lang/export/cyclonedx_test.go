package export_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/export"
)

// cycloneDXFixture is one input whose document the schema record covers.
type cycloneDXFixture struct {
	name string
	in   export.Input
}

const (
	credentialLiteral = "AKIAIOSFODNN7EXAMPLE"
	imageDigest       = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
)

func cycloneDXFixtures() []cycloneDXFixture {
	site := func(path string, line int) export.InputSite {
		return export.InputSite{Path: path, Entity: "service.web", Fact: "image.pin_class", Line: line}
	}
	return []cycloneDXFixture{
		{name: "empty", in: export.Input{}},
		{name: "inputs", in: export.Input{
			Inventory: []export.InventoryEntry{
				{Kind: "image", Reference: "registry.example.invalid/team/api@" + imageDigest, PinClass: "digest",
					ValueClass: "literal", Registry: "registry.example.invalid", Repository: "team/api", Source: site("compose.yml", 4)},
				{Kind: "image", Reference: "registry.example.invalid/team/api@" + imageDigest, PinClass: "digest",
					ValueClass: "literal", Registry: "registry.example.invalid", Repository: "team/api", Source: site("Dockerfile", 1)},
				{Kind: "github-actions-use", Reference: "actions/checkout@v4", PinClass: "tag",
					Source: export.InputSite{Path: ".github/workflows/ci.yml", Entity: "job.build", Fact: "gha.uses.reference", Line: 9}},
				{Kind: "terraform-module", Reference: "terraform-aws-modules/vpc/aws", PinClass: "unknown",
					Constraint: "~> 5.0", Source: export.InputSite{Path: "main.tf", Entity: "module.vpc", Fact: "terraform.module.source", Line: 2}},
				{Kind: "helm-chart", Reference: "nginx", PinClass: "unknown",
					Source: export.InputSite{Path: "Chart.yaml", Entity: "dependency.nginx", Fact: "helm.dependency", Line: 3}},
				{Kind: "terraform-module", Reference: credentialLiteral, PinClass: "unknown",
					Source: export.InputSite{Path: "main.tf", Entity: "module.keys", Fact: "terraform.module.source", Line: 7}},
			},
			Stops: []export.CoverageStop{
				{Path: "compose.yml", Reason: "input-capability-unproven"},
				{Path: "secrets/" + credentialLiteral + ".txt", Reason: "outside-inventory-dialects"},
			},
			Provenance: `{"schema_version":1}`,
		}},
	}
}

// TestWriteCycloneDX holds the writer to the verb's output rules: a credential-shaped literal never reaches the
// bytes, withheld inputs are counted and the composition names the stops.
func TestWriteCycloneDX(t *testing.T) {
	fixtures := cycloneDXFixtures()
	in := fixtures[1].in
	var out bytes.Buffer
	if err := export.WriteCycloneDX(&out, in); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.Bytes(), []byte(credentialLiteral)) {
		t.Fatal("the output carries a credential-shaped literal")
	}
	var doc struct {
		BomFormat    string `json:"bomFormat"`
		SpecVersion  string `json:"specVersion"`
		Components   []map[string]any
		Compositions []struct {
			Aggregate string `json:"aggregate"`
		}
		Metadata struct {
			Properties []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"properties"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.BomFormat != "CycloneDX" || doc.SpecVersion != "1.6" {
		t.Fatalf("got %s %s, want CycloneDX 1.6", doc.BomFormat, doc.SpecVersion)
	}
	if len(doc.Components) != 4 {
		t.Fatalf("got %d components, want 4: the credential-shaped input is withheld", len(doc.Components))
	}
	if len(doc.Compositions) != 1 || doc.Compositions[0].Aggregate != "incomplete" {
		t.Fatalf("composition = %+v, want incomplete", doc.Compositions)
	}
	props := map[string]string{}
	for _, p := range doc.Metadata.Properties {
		if p.Name != "fathom:coverage-stop" && p.Name != "fathom:withheld" {
			props[p.Name] = p.Value
		}
	}
	if props["fathom:withheld-count"] != "1" {
		t.Fatalf("withheld-count = %q, want 1", props["fathom:withheld-count"])
	}
	if props["fathom:provenance"] != in.Provenance {
		t.Fatalf("provenance = %q, want the input header", props["fathom:provenance"])
	}
}

func TestWriteCycloneDXIsDeterministic(t *testing.T) {
	for _, f := range cycloneDXFixtures() {
		var first, second bytes.Buffer
		if err := export.WriteCycloneDX(&first, f.in); err != nil {
			t.Fatal(err)
		}
		if err := export.WriteCycloneDX(&second, f.in); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first.Bytes(), second.Bytes()) {
			t.Fatalf("%s: two writes differ", f.name)
		}
	}
}

// cycloneDXRecord is calibration/oracles/lang-library/lp2-65a/records.json: the digests of the documents the
// CycloneDX 1.6 validator passed, written by validate.py from the same fixtures.
type cycloneDXRecord struct {
	SchemaSHA256 string `json:"schema_sha256"`
	Documents    []struct {
		Name   string `json:"name"`
		SHA256 string `json:"sha256"`
	} `json:"documents"`
}

// TestCycloneDXPassesSchemaValidator checks that each fixture's document is the one the validator passed. It
// fails when the writer's bytes change without a new validator run, and when the pinned schema is not the one
// that was checked.
func TestCycloneDXPassesSchemaValidator(t *testing.T) {
	const recordPath = "../../../calibration/oracles/lang-library/lp2-65a/records.json"
	const schemaPath = "../../../calibration/oracles/lang-library/lx47-sbom/schema/bom-1.6.schema.json"
	const pinnedSchema = "18f57f7482593bad9f21b4feed09084640cbeff419d62ad5090c5ceccca5b37d"
	raw, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	var record cycloneDXRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	schema, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if got := sha256Hex(schema); got != pinnedSchema || record.SchemaSHA256 != pinnedSchema {
		t.Fatalf("schema digest %s, record %s: want the pinned CycloneDX 1.6 schema", got, record.SchemaSHA256)
	}
	fixtures := cycloneDXFixtures()
	if len(record.Documents) != len(fixtures) {
		t.Fatalf("record has %d documents, fixtures are %d: rerun validate.py", len(record.Documents), len(fixtures))
	}
	validated := map[string]string{}
	for _, doc := range record.Documents {
		validated[doc.Name] = doc.SHA256
	}
	for _, f := range fixtures {
		var out bytes.Buffer
		if err := export.WriteCycloneDX(&out, f.in); err != nil {
			t.Fatal(err)
		}
		want, ok := validated[f.name]
		if !ok {
			t.Fatalf("%s: no validated document in the record: rerun validate.py", f.name)
		}
		if got := sha256Hex(out.Bytes()); got != want {
			t.Errorf("%s: document digest %s is not the validated %s: rerun validate.py", f.name, got, want)
		}
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
