package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestProvenanceHeader(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.go"), []byte("package a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("package a\n")))
	for verb, args := range map[string][]string{
		"facts":   {"facts", "-root", root},
		"review":  {"review", root, root},
		"sbom":    {"sbom", "-root", root},
		"closure": {"closure", "-root", root, "a.go"},
	} {
		out, errw, _ := runCmd(t, args...)
		if again, _, _ := runCmd(t, args...); again != out {
			t.Errorf("%s: bytes changed on rerun", verb)
		}
		var doc struct {
			Provenance *provenance `json:"provenance"`
			Metadata   struct {
				Properties []sbomProperty `json:"properties"`
			} `json:"metadata"`
		}
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatalf("%s: %v: %s", verb, err, errw)
		}
		for _, p := range doc.Metadata.Properties {
			if p.Name == "fathom:provenance" {
				if err := json.Unmarshal([]byte(p.Value), &doc.Provenance); err != nil {
					t.Fatal(err)
				}
			}
		}
		h := doc.Provenance
		if h == nil {
			t.Fatalf("%s: no provenance: %s", verb, errw)
		}
		if h.ReaderIdentity.CapabilityMatrixDigest == "" || h.ReaderIdentity.CatalogDigest == "" ||
			h.ReaderIdentity.OptionsDigest == "" || h.BinaryDigest == "" {
			t.Errorf("%s: identity is missing a component: %+v", verb, h)
		}
		// A test binary names no released version, so the identity is unknown.
		if h.ReaderIdentity.Digest != "" || h.ReaderIdentity.Unknown != "library-version-unknown" {
			t.Errorf("%s: unversioned build claims an identity: %+v", verb, h.ReaderIdentity)
		}
		want := 1
		if verb == "review" {
			want = 2
		}
		if len(h.Trees) != want {
			t.Fatalf("%s: %d trees, want %d", verb, len(h.Trees), want)
		}
		for _, tree := range h.Trees {
			if tree.TreeDigest == "" || tree.Inputs == nil || len(*tree.Inputs) != 1 ||
				(*tree.Inputs)[0] != (provenanceInput{Path: "a.go", Digest: content}) {
				t.Errorf("%s: tree %+v", verb, tree)
			}
		}
		if strings.Contains(out, root) {
			t.Errorf("%s: output holds the root directory", verb)
		}
	}
}

func TestProvenanceUnreadTreeIsUnknown(t *testing.T) {
	got := readProvenanceTree(t.Context(), provenanceSource{dir: filepath.Join(t.TempDir(), "absent")})
	if got.Unknown == "" || got.TreeDigest != "" || got.Inputs != nil {
		t.Fatalf("an unread tree claims a digest or an input list: %+v", got)
	}
}

// pinProvenanceForGolden fixes the values that move with each commit or
// platform. Tree and content digests of a fixture stay real.
func pinProvenanceForGolden(t *testing.T) {
	t.Helper()
	pinProvenance = func(p *provenance) {
		p.ReaderIdentity = lang.ReaderIdentity{LibraryVersion: "<version>", CapabilityMatrixDigest: "<digest>",
			CatalogDigest: "<digest>", OptionsDigest: "<digest>", Digest: "<digest>"}
		p.BinaryDigest, p.BinaryDigestUnknown = "<digest>", ""
	}
	t.Cleanup(func() { pinProvenance = nil })
}
