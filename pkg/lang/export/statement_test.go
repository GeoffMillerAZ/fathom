package export_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/export"
)

// statementFixture is one pinned subject: a document and the files it covers.
type statementFixture struct {
	name      string
	subjects  []export.Subject
	predicate []byte
}

// statementFixtures returns 20 subjects holding 390 files. File j of subject k has the bytes
// "fixture k file j\n", so the validator can hash the same bytes with an outside tool.
func statementFixtures(t *testing.T) []statementFixture {
	t.Helper()
	var out []statementFixture
	for k := range 20 {
		fx := statementFixture{name: fmt.Sprintf("fixture-%02d", k)}
		for j := range 10 + k {
			fx.subjects = append(fx.subjects, export.Subject{
				Path:   fmt.Sprintf("tree-%02d/file-%03d.txt", k, j),
				SHA256: sha256Hex([]byte(fmt.Sprintf("fixture %d file %d\n", k, j))),
			})
		}
		var doc bytes.Buffer
		in := export.Input{Provenance: fmt.Sprintf(`{"schema_version":1,"fixture":%d}`, k)}
		if err := export.WriteCycloneDX(&doc, in); err != nil {
			t.Fatal(err)
		}
		fx.predicate = doc.Bytes()
		out = append(out, fx)
	}
	return out
}

// statementWire is the Statement shape the reference package reads.
type statementWire struct {
	Type          string `json:"_type"`
	PredicateType string `json:"predicateType"`
	Subject       []struct {
		Name   string            `json:"name"`
		Digest map[string]string `json:"digest"`
	} `json:"subject"`
	Predicate json.RawMessage `json:"predicate"`
}

// TestWriteStatement checks the Statement fields, the sort order and the digests against crypto/sha256 directly.
func TestWriteStatement(t *testing.T) {
	fx := statementFixtures(t)[3]
	var out bytes.Buffer
	if err := export.WriteStatement(&out, fx.subjects, fx.predicate); err != nil {
		t.Fatal(err)
	}
	var st statementWire
	if err := json.Unmarshal(out.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Type != "https://in-toto.io/Statement/v1" || st.PredicateType != "https://cyclonedx.org/bom" {
		t.Fatalf("got type %q predicateType %q", st.Type, st.PredicateType)
	}
	if len(st.Subject) != len(fx.subjects) {
		t.Fatalf("got %d subjects, want %d", len(st.Subject), len(fx.subjects))
	}
	for i := 1; i < len(st.Subject); i++ {
		if st.Subject[i-1].Name >= st.Subject[i].Name {
			t.Fatal("subjects are not sorted by path")
		}
	}
	for _, s := range st.Subject {
		if s.Name == "" || len(s.Digest) != 1 {
			t.Fatalf("subject %q has no name or no single digest", s.Name)
		}
	}
	byPath := map[string]string{}
	for _, s := range fx.subjects {
		byPath[s.Path] = s.SHA256
	}
	for _, s := range st.Subject {
		if byPath[s.Name] != s.Digest["sha256"] {
			t.Fatalf("subject %q digest differs from the input", s.Name)
		}
	}
}

// TestWriteStatementPredicateIsUnchanged checks that the predicate is the plain document, byte for byte.
func TestWriteStatementPredicateIsUnchanged(t *testing.T) {
	for _, fx := range statementFixtures(t) {
		var out bytes.Buffer
		if err := export.WriteStatement(&out, fx.subjects, fx.predicate); err != nil {
			t.Fatal(err)
		}
		var st statementWire
		if err := json.Unmarshal(out.Bytes(), &st); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(st.Predicate, bytes.TrimSuffix(fx.predicate, []byte("\n"))) {
			t.Fatalf("%s: predicate differs from the plain document", fx.name)
		}
	}
}

// TestWriteStatementRefusals checks the two named refusals print nothing and never name a withheld path.
func TestWriteStatementRefusals(t *testing.T) {
	predicate := statementFixtures(t)[0].predicate
	good := export.Subject{Path: "a.txt", SHA256: sha256Hex([]byte("a"))}
	cases := []struct {
		name     string
		subjects []export.Subject
		want     error
		count    int
	}{
		{name: "no subject", subjects: nil, want: export.ErrNoSubject},
		{name: "withheld path", subjects: []export.Subject{good,
			{Path: credentialLiteral + ".txt", SHA256: sha256Hex([]byte("b"))}}, count: 1},
		{name: "empty path", subjects: []export.Subject{{Path: "", SHA256: sha256Hex([]byte("c"))}}, count: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := export.WriteStatement(&out, tc.subjects, predicate)
			if err == nil {
				t.Fatal("want a refusal")
			}
			if out.Len() != 0 {
				t.Fatal("a refusal wrote bytes")
			}
			if strings.Contains(err.Error(), credentialLiteral) {
				t.Fatal("the refusal names a withheld path")
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			var withheld export.SubjectWithheldError
			if tc.count > 0 && (!errors.As(err, &withheld) || withheld.Count != tc.count) {
				t.Fatalf("got %v, want subject-withheld with count %d", err, tc.count)
			}
		})
	}
}

// TestWriteStatementRefusesBadDigest checks that a digest which is not 64 lowercase hex digits is refused.
func TestWriteStatementRefusesBadDigest(t *testing.T) {
	var out bytes.Buffer
	subjects := []export.Subject{{Path: "a.txt", SHA256: strings.Repeat("A", 64)}}
	if err := export.WriteStatement(&out, subjects, statementFixtures(t)[0].predicate); err == nil || out.Len() != 0 {
		t.Fatalf("got err %v and %d bytes, want a refusal", err, out.Len())
	}
}

// statementRecord is calibration/oracles/lang-library/lp2-65c/records.json: what the reference package accepted,
// written by validate.py from the statements of TestDumpStatementFixtures. Each statement carries the digest of
// its subject list, not the list, to keep the record small.
type statementRecord struct {
	Reference  string `json:"reference"`
	Statements []struct {
		Name           string `json:"name"`
		SHA256         string `json:"sha256"`
		SubjectsSHA256 string `json:"subjects_sha256"`
	} `json:"statements"`
	Faults []struct {
		Field    string `json:"field"`
		Rejected bool   `json:"rejected"`
	} `json:"faults"`
}

// subjectsDigest hashes the subject list as validate.py does: one "path<TAB>sha256" line per subject, in order.
func subjectsDigest(subjects []export.Subject) string {
	var b strings.Builder
	for _, s := range subjects {
		b.WriteString(s.Path + "\t" + s.SHA256 + "\n")
	}
	return sha256Hex([]byte(b.String()))
}

// TestStatementsPassReferenceValidator checks that each fixture's Statement is the one the reference package
// accepted, with the subjects and digests an outside SHA-256 tool computed. It also checks that every required
// field has a seeded fault the reference rejected.
func TestStatementsPassReferenceValidator(t *testing.T) {
	const recordPath = "../../../calibration/oracles/lang-library/lp2-65c/records.json"
	raw, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	var record statementRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	if record.Reference != "in-toto-attestation==0.9.3" {
		t.Fatalf("reference %q: want the pinned in-toto-attestation package", record.Reference)
	}
	fixtures := statementFixtures(t)
	if len(record.Statements) != len(fixtures) {
		t.Fatalf("record has %d statements, fixtures are %d: rerun validate.py", len(record.Statements), len(fixtures))
	}
	files := 0
	for i, fx := range fixtures {
		files += len(fx.subjects)
		var out bytes.Buffer
		if err := export.WriteStatement(&out, fx.subjects, fx.predicate); err != nil {
			t.Fatal(err)
		}
		want := record.Statements[i]
		if want.Name != fx.name {
			t.Fatalf("statement %d is %s, record has %s: rerun validate.py", i, fx.name, want.Name)
		}
		if got := sha256Hex(out.Bytes()); got != want.SHA256 {
			t.Errorf("%s: statement digest %s is not the validated %s: rerun validate.py", fx.name, got, want.SHA256)
		}
		if got := subjectsDigest(fx.subjects); got != want.SubjectsSHA256 {
			t.Errorf("%s: subject list digest %s is not the validated %s: rerun validate.py", fx.name, got, want.SubjectsSHA256)
		}
	}
	if len(fixtures) < 20 || files < 200 {
		t.Fatalf("fixtures cover %d subjects and %d files, want at least 20 and 200", len(fixtures), files)
	}
	fields := map[string]bool{}
	for _, f := range record.Faults {
		if f.Rejected {
			fields[f.Field] = true
		}
	}
	for _, field := range []string{"_type", "subject", "subject.name", "subject.digest.sha256", "predicateType", "predicate"} {
		if !fields[field] {
			t.Errorf("no rejected seeded fault for %s", field)
		}
	}
}

// TestDumpStatementFixtures writes the fixture statements to the directory named by FATHOM_LP2_65C_DUMP, for
// validate.py. It does nothing when the variable is unset.
func TestDumpStatementFixtures(t *testing.T) {
	dir := os.Getenv("FATHOM_LP2_65C_DUMP")
	if dir == "" {
		t.Skip("FATHOM_LP2_65C_DUMP is unset")
	}
	for _, fx := range statementFixtures(t) {
		var out bytes.Buffer
		if err := export.WriteStatement(&out, fx.subjects, fx.predicate); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fx.name+".json"), out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
