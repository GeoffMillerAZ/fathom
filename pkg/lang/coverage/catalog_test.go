package coverage

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestFactCatalogDigestIsStableAndCanonical(t *testing.T) {
	a, err := LoadFactCatalog()
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadFactCatalog()
	if err != nil {
		t.Fatal(err)
	}
	first, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := json.Marshal(b)
	if !bytes.Equal(first, second) || !strings.HasPrefix(a.Digest, "sha256:") || len(a.Digest) != 71 {
		t.Fatalf("catalog is not byte-stable or has no digest: %q %q", a.Digest, b.Digest)
	}
}

func TestFactCatalogRefusesBrokenData(t *testing.T) {
	ok := `{"template":"a.b","surface":"fact","dialects":["x"],"tier":"provisional"}`
	for name, keys := range map[string]string{
		"duplicate":     ok + "," + ok,
		"no template":   `{"template":"","surface":"fact","dialects":["x"],"tier":"provisional"}`,
		"no dialect":    `{"template":"a","surface":"fact","dialects":[],"tier":"provisional"}`,
		"bad surface":   `{"template":"a","surface":"z","dialects":["x"],"tier":"provisional"}`,
		"bad tier":      `{"template":"a","surface":"fact","dialects":["x"],"tier":"z"}`,
		"open segment":  `{"template":"a.{b","surface":"fact","dialects":["x"],"tier":"provisional"}`,
		"unknown field": `{"template":"a","surface":"fact","dialects":["x"],"tier":"provisional","more":1}`,
	} {
		if _, err := parseCatalog([]byte(`{"schema_version":1,"keys":[` + keys + `]}`)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestFactCatalogLookupMatchesInstanceKeys(t *testing.T) {
	c, err := LoadFactCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		dialect, key, template string
	}{
		{"kustomize", "kustomize.resources.0.path", "kustomize.resources[].path"},
		{"kustomize", "kustomize.labels.12.pairs.app.kubernetes.io/name", "kustomize.labels[].pairs.{label...}"},
		{"github-actions", "gha.with.ref.class", "gha.with.{name...}.class"},
		{"docker-compose", "compose.depends_on.a.b.condition", "compose.depends_on.{service...}.condition"},
		{"kustomize", "kustomize.resources.x.path", ""},
		{"kustomize", "kustomize.resources.0.other", ""},
		{"terraform", "kustomize.resources.0.path", ""},
	} {
		got, ok := c.Lookup(SurfaceFact, tc.dialect, tc.key)
		if ok != (tc.template != "") || got.Template != tc.template {
			t.Errorf("%s %s: got %q %v, want %q", tc.dialect, tc.key, got.Template, ok, tc.template)
		}
	}
}

func TestFactCatalogImportsTheStandardLibraryOnly(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{join .Imports "\n"}}`, ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, imp := range strings.Fields(string(out)) {
		if strings.Contains(strings.SplitN(imp, "/", 2)[0], ".") {
			t.Errorf("imports %s", imp)
		}
	}
}
