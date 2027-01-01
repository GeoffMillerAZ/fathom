package deps

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestReadPackageURL(t *testing.T) {
	data, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-49a/fixtures.json")
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Parser string
		URLs   map[string]string
	}
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	if record.Parser != "packageurl-python 0.17.6" {
		t.Fatalf("fixture parser = %q", record.Parser)
	}
	for _, tc := range []struct{ to, version, url, withheld string }{
		{"npm:JSONStream", "1.3.5", "pkg:npm/jsonstream@1.3.5", ""},
		{"npm:@Scope/Name", "1.0.0", "pkg:npm/%40Scope/name@1.0.0", ""},
		{"npm:@scope/name/lib/x.js", "1.0.0-rc.1+build", "pkg:npm/%40scope/name@1.0.0-rc.1%2Bbuild#lib/x.js", ""},
		{"npm:lodash/fp/map!", "4.17.21", "pkg:npm/lodash@4.17.21#fp/map%21", ""},
		{"go:github.com/a/b/v2+github.com/a/b/v2", "v2.1.0", "pkg:golang/github.com/a/b/v2@v2.1.0", ""},
		{"go:github.com/a/b+github.com/a/b/pkg/sub", "v2.0.0+incompatible", "pkg:golang/github.com/a/b@v2.0.0%2Bincompatible#pkg/sub", ""},
		{"go:github.com/BurntSushi/toml+github.com/BurntSushi/toml", "v1.0.0", "pkg:golang/github.com/BurntSushi/toml@v1.0.0", ""},
		{"cargo:Serde_json", "1.0.0+x", "", "ecosystem-unmeasured"},
		{"npm:left-pad", "", "", "unpinned"},
		{"go:github.com/a/b/c", "", "", "unpinned"},
		{"cargo:serde", "", "", "ecosystem-unmeasured"},
		{"pypi:requests", "1.0.0", "", "ecosystem-unmeasured"},
		{"node:fs", "", "", "ecosystem-unmeasured"},
		{"docker:alpine", "sha256:00", "", "ecosystem-unmeasured"},
		{"go:github.com/a/b", "v1.0.0", "", "target-shape"},
		{"go:github.com/a/b+github.com/c/d", "v1.0.0", "", "target-shape"},
		{"npm:@scope", "1.0.0", "", "target-shape"},
		{"npm:a//b", "1.0.0", "", "target-shape"},
		{"npm:a/../b", "1.0.0", "", "target-shape"},
	} {
		url, withheld := ReadPackageURL(tc.to, tc.version)
		if url != "" {
			if printed := record.URLs[url]; printed != url {
				t.Errorf("reference parser printed %q for %q", printed, url)
			}
			delete(record.URLs, url)
		}
		if url != tc.url || withheld != tc.withheld {
			t.Errorf("ReadPackageURL(%q, %q) = %q, %q want %q, %q", tc.to, tc.version, url, withheld, tc.url, tc.withheld)
		}
	}

	if len(record.URLs) > 0 {
		t.Errorf("unused parser fixtures: %v", record.URLs)
	}

	out := newResult("a.js", "javascript")
	for _, e := range []Edge{
		{To: "npm:a", Version: "1.0.0", Resolution: ResolvedExternal},
		{To: "npm:b", Resolution: ResolvedExternal},
		{To: "x.js", Resolution: ResolvedFile, PackageURL: "pkg:npm/x@1", PackageWithheld: "unpinned"},
	} {
		e.Kind, e.Provenance = KindImport, ProvenanceExtension
		out.addEdge(e)
	}
	for i, want := range [][2]string{{"pkg:npm/a@1.0.0", ""}, {"", "unpinned"}, {"", ""}} {
		if got := [2]string{out.Edges[i].PackageURL, out.Edges[i].PackageWithheld}; got != want {
			t.Errorf("edge %d = %q want %q", i, got, want)
		}
	}
}

// The record holds what packageurl-python 0.17.6 printed back for each URL.
func TestPackageURLsRoundTripReferenceParser(t *testing.T) {
	data, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-49a/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var record struct {
		Parser string
		URLs   []struct{ Subject, To, Version, URL, Printed string }
	}
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	if record.Parser != "packageurl-python 0.17.6" {
		t.Fatalf("parser = %q", record.Parser)
	}
	seen, count := map[string]bool{}, map[string]int{}
	for _, r := range record.URLs {
		url, withheld := ReadPackageURL(r.To, r.Version)
		// LP2-49b moved Cargo to ecosystem-unmeasured. Its recorded URLs stay.
		want, reason := r.URL, ""
		if strings.HasPrefix(r.To, "cargo:") {
			want, reason = "", "ecosystem-unmeasured"
		}
		if url != want || r.Printed != r.URL || withheld != reason || r.Subject == "" {
			t.Errorf("%q %q = %q, %q; recorded %q printed %q", r.To, r.Version, url, withheld, r.URL, r.Printed)
		}
		if !seen[r.URL] {
			seen[r.URL] = true
			eco, _, _ := strings.Cut(r.To, ":")
			count[eco]++
		}
	}
	if len(seen) < 300 || count["go"] < 50 || count["npm"] < 50 || count["cargo"] < 50 {
		t.Fatalf("distinct = %d, per ecosystem = %v", len(seen), count)
	}
}
