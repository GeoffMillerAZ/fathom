package deps

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// TestRustEditionMatchesCargoMetadata is the opt-in native check of round 2
// item 7: for every package `cargo metadata --no-deps` names in a subject,
// the edition the reader decides (literal or inherited) equals cargo's.
// FATHOM_LX14_METADATA holds comma-separated <subject-copy>=<metadata.json>
// pairs, produced by calibration/oracles/deps-rust/oracle.py metadata
// --no-deps under rustc 1.98.1. A package the reader leaves undecided is
// counted, never compared.
func TestRustEditionMatchesCargoMetadata(t *testing.T) {
	spec := os.Getenv("FATHOM_LX14_METADATA")
	if spec == "" {
		t.Skip("opt-in: set FATHOM_LX14_METADATA=<subject>=<metadata.json>[,...]")
	}
	for _, pair := range strings.Split(spec, ",") {
		subject, meta, ok := strings.Cut(pair, "=")
		if !ok {
			t.Fatalf("bad pair %q", pair)
		}
		data, err := os.ReadFile(meta)
		if err != nil {
			t.Fatal(err)
		}
		var raw struct {
			Packages []map[string]any `json:"packages"`
		}
		if err := json.Unmarshal(data, &raw); err != nil {
			t.Fatal(err)
		}
		root, err := filepath.EvalSymlinks(subject)
		if err != nil {
			t.Fatal(err)
		}
		repo := repositoryFS{view: os.DirFS(root), tsPackages: &tsjsPackageInventory{}}
		var decided, inherited, undecided, differ int
		for _, p := range raw.Packages {
			manifest, _ := p["manifest_path"].(string)
			want, _ := p["edition"].(string)
			rel, err := filepath.Rel(root, filepath.Dir(manifest))
			if err != nil || strings.HasPrefix(rel, "..") {
				t.Fatalf("package outside the subject: %s", manifest)
			}
			dir := filepath.ToSlash(rel)
			tm, code := rustReadTOML(repo, path.Join(dir, "Cargo.toml"))
			if code != "" {
				undecided++
				continue
			}
			pkg := rustLoadPackage(repo, dir, tm)
			got := ""
			switch {
			case pkg.editionOK:
				got = pkg.edition
			case pkg.inherited:
				if ws := rustLoadWorkspace(repo, pkg, tm); !ws.gap {
					got = ws.edition
				}
				if got != "" {
					inherited++
				}
			}
			if got == "" {
				undecided++
				continue
			}
			decided++
			if got != want {
				differ++
				t.Errorf("%s %s: reader edition %s, cargo %s", subject, dir, got, want)
			}
		}
		t.Logf("%s: %d packages, %d decided (%d inherited), %d undecided, %d differ",
			filepath.Base(subject), len(raw.Packages), decided, inherited, undecided, differ)
	}
}
