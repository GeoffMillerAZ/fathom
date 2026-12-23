package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSBOMStatementWrapsReadFiles checks that -statement names every file the tree read, with its SHA-256, and
// keeps the plain document as the predicate.
func TestSBOMStatementWrapsReadFiles(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"Dockerfile": "FROM registry.example.invalid/team/base:v2\n",
		"main.tf":    "module \"net\" {\n  source = \"example.test/team/net\"\n}\n",
		"docs/a.txt": "plain text\n",
	}
	for rel, body := range files {
		write(t, root, rel, body)
	}
	plain, stderr, code := runCmd(t, "sbom", "-root", root)
	if code != 0 {
		t.Fatalf("sbom exit %d: %s", code, stderr)
	}
	wire, stderr, code := runCmd(t, "sbom", "-root", root, "-statement")
	if code != 0 {
		t.Fatalf("sbom -statement exit %d: %s", code, stderr)
	}
	var st struct {
		Type          string `json:"_type"`
		PredicateType string `json:"predicateType"`
		Subject       []struct {
			Name   string            `json:"name"`
			Digest map[string]string `json:"digest"`
		} `json:"subject"`
		Predicate json.RawMessage `json:"predicate"`
	}
	if err := json.Unmarshal([]byte(wire), &st); err != nil {
		t.Fatal(err)
	}
	if st.Type != "https://in-toto.io/Statement/v1" || st.PredicateType != "https://cyclonedx.org/bom" {
		t.Fatalf("got type %q predicateType %q", st.Type, st.PredicateType)
	}
	if len(st.Subject) != len(files) {
		t.Fatalf("got %d subjects, want %d", len(st.Subject), len(files))
	}
	for _, s := range st.Subject {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(s.Name)))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(raw)
		if s.Digest["sha256"] != hex.EncodeToString(sum[:]) {
			t.Fatalf("subject %q digest is not the file's SHA-256", s.Name)
		}
	}
	if !bytes.Equal(st.Predicate, []byte(strings.TrimSuffix(plain, "\n"))) {
		t.Fatal("the predicate is not the plain sbom document")
	}
}

// TestSBOMStatementRefusesNoSubject checks that an empty tree prints no Statement and names its reason.
func TestSBOMStatementRefusesNoSubject(t *testing.T) {
	wire, stderr, code := runCmd(t, "sbom", "-root", t.TempDir(), "-statement")
	if code == 0 || wire != "" {
		t.Fatalf("exit %d with %d bytes, want a refusal with no output", code, len(wire))
	}
	if !strings.Contains(stderr, "no-subject") {
		t.Fatalf("stderr %q does not name no-subject", stderr)
	}
}

// TestSBOMStatementRefusesWithheldSubject checks that a credential-shaped path refuses the whole Statement by
// count and never names the path.
func TestSBOMStatementRefusesWithheldSubject(t *testing.T) {
	root := t.TempDir()
	token := "xoxb-" + strings.Repeat("demo-", 3) + "shape"
	write(t, root, token+".tf", "module \"example\" {\n  source = \"example.test/team/example\"\n}\n")
	wire, stderr, code := runCmd(t, "sbom", "-root", root, "-statement")
	if code == 0 || wire != "" {
		t.Fatalf("exit %d with %d bytes, want a refusal with no output", code, len(wire))
	}
	if !strings.Contains(stderr, "subject-withheld") {
		t.Fatalf("stderr %q does not name subject-withheld", stderr)
	}
	if strings.Contains(stderr, token) || strings.Contains(wire, token) {
		t.Fatal("the refusal names the withheld path")
	}
}
