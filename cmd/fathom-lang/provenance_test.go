package main

import (
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	old := t.TempDir()
	if err := os.WriteFile(filepath.Join(old, "a.go"), []byte("package b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldContent := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("package b\n")))
	for verb, args := range map[string][]string{
		"facts":   {"facts", "-root", root},
		"review":  {"review", old, root},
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
		for i, tree := range h.Trees {
			wantDigest := content
			if verb == "review" {
				if tree.Name != []string{"new", "old"}[i] {
					t.Fatalf("review tree %d: %q", i, tree.Name)
				}
				if tree.Name == "old" {
					wantDigest = oldContent
				}
			}
			if tree.TreeDigest == "" || tree.Inputs == nil || len(*tree.Inputs) != 1 ||
				(*tree.Inputs)[0] != (provenanceInput{Path: "a.go", Digest: wantDigest}) {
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

func TestProvenanceRegularInputs(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{".git/HEAD": "untracked", "a": "a", "empty": ""} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(dir, "alias")
	if err := os.Symlink("a", link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	read := func() provenanceTree { return readProvenanceTree(t.Context(), provenanceSource{dir: dir}) }
	first := read()
	want := []provenanceInput{
		{Path: "a", Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte("a")))},
		{Path: "empty", Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(nil))},
	}
	if first.TreeDigest == "" || first.Inputs == nil || !slices.Equal(*first.Inputs, want) {
		t.Fatalf("regular input list: %+v", first)
	}
	if err := os.WriteFile(filepath.Join(dir, ".git", "HEAD"), []byte("different"), 0o600); err != nil {
		t.Fatal(err)
	}
	if read().TreeDigest != first.TreeDigest {
		t.Fatal("root .git changed the digest")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("empty", link); err != nil {
		t.Fatal(err)
	}
	if second := read(); second.TreeDigest == "" || first.TreeDigest == second.TreeDigest ||
		second.Inputs == nil || !slices.Equal(*second.Inputs, want) {
		t.Fatal("symlink target must affect only the tree digest")
	}
}

func TestProvenanceNamedRootsAndOptions(t *testing.T) {
	left, right := t.TempDir(), t.TempDir()
	for dir, src := range map[string]string{left: "package a\n", right: "package b\n"} {
		if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(a, b, depth string) string {
		t.Helper()
		out, stderr, code := runCmd(t, "closure", "-root", a, "-root", b, "-depth", depth, "app:a.go")
		var report struct{ Provenance *provenance }
		if err := json.Unmarshal([]byte(out), &report); err != nil || code != 0 || report.Provenance == nil {
			t.Fatalf("closure: exit %d, %v: %s", code, err, stderr)
		}
		h := report.Provenance
		if len(h.Trees) != 2 || h.Trees[0].Name != "app" || h.Trees[1].Name != "lib" ||
			h.Trees[0].TreeDigest != readProvenanceTree(t.Context(), provenanceSource{dir: left}).TreeDigest ||
			h.Trees[1].TreeDigest != readProvenanceTree(t.Context(), provenanceSource{dir: right}).TreeDigest {
			t.Fatalf("named roots: %+v", h.Trees)
		}
		return h.ReaderIdentity.OptionsDigest
	}
	a, b := "app="+left, "lib="+right
	if got := run(b, a, "1"); got == "" || got != run(a, b, "1") || got == run(b, a, "2") {
		t.Fatal("options digest must be invariant to root order and sensitive to depth")
	}
}

func TestProvenanceChangeDuringRead(t *testing.T) {
	ctx := t.Context()
	old, current := t.TempDir(), t.TempDir()
	file := filepath.Join(current, "a.go")
	write := func(src string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("package a\n")
	reading := beginProvenance(ctx, provenanceSource{name: "old", dir: old}, provenanceSource{name: "new", dir: current})
	// Same length, different bytes, after the command has read its input.
	write("package b\n")
	header, err := reading.finish(ctx, flag.NewFlagSet("review", flag.ContinueOnError))
	if err != nil {
		t.Fatal(err)
	}
	if len(header.Trees) != 2 {
		t.Fatalf("trees: %+v", header.Trees)
	}
	got, stable := header.Trees[0], header.Trees[1]
	if got.Name != "new" || got.Unknown != "tree-changed-during-read" || got.Inputs != nil || got.TreeDigest != "" {
		t.Fatalf("changed input signed as stable: %+v", got)
	}
	if stable.Name != "old" || stable.Unknown != "" || stable.TreeDigest == "" || stable.Inputs == nil {
		t.Fatalf("unchanged side: %+v", stable)
	}
}

func TestProvenanceNeedsTwoReadableObservations(t *testing.T) {
	ctx := t.Context()
	parent := t.TempDir()
	appears, disappears := filepath.Join(parent, "new"), filepath.Join(parent, "old")
	if err := os.Mkdir(disappears, 0o700); err != nil {
		t.Fatal(err)
	}
	reading := beginProvenance(ctx, provenanceSource{name: "old", dir: disappears}, provenanceSource{name: "new", dir: appears})
	if err := os.Rename(disappears, appears); err != nil {
		t.Fatal(err)
	}
	h, err := reading.finish(ctx, flag.NewFlagSet("review", flag.ContinueOnError))
	if err != nil {
		t.Fatal(err)
	}
	if len(h.Trees) != 2 {
		t.Fatalf("trees: %+v", h.Trees)
	}
	for _, tree := range h.Trees {
		if tree.Unknown == "" || tree.TreeDigest != "" || tree.Inputs != nil {
			t.Errorf("tree read at only one endpoint: %+v", tree)
		}
	}
}
