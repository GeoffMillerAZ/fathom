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
	const rest = `"domain":{"kind":"span"},"absent":{"meaning":"not_present","grounds":[]}`
	ok := `{"template":"a.b","surface":"fact","dialects":["x"],"tier":"provisional",` + rest + `}`
	if _, err := parseCatalog([]byte(`{"schema_version":1,"keys":[` + ok + `]}`)); err != nil {
		t.Fatal(err)
	}
	for name, keys := range map[string]string{
		"no domain":     strings.Replace(ok, `"span"`, `""`, 1),
		"empty set":     strings.Replace(ok, `"span"`, `"set"`, 1),
		"bad meaning":   strings.Replace(ok, "not_present", "z", 1),
		"no ground":     strings.Replace(ok, "not_present", "not_read", 1),
		"cannot hide":   strings.Replace(strings.Replace(ok, "not_present", "not_read", 1), "[]}", `["outside-tree"]}`, 1),
		"duplicate":     ok + "," + ok,
		"no template":   `{"template":"","surface":"fact","dialects":["x"],"tier":"provisional","domain":{"kind":"span"},"absent":{"meaning":"not_present","grounds":[]}}`,
		"no dialect":    `{"template":"a","surface":"fact","dialects":[],"tier":"provisional","domain":{"kind":"span"},"absent":{"meaning":"not_present","grounds":[]}}`,
		"bad surface":   `{"template":"a","surface":"z","dialects":["x"],"tier":"provisional","domain":{"kind":"span"},"absent":{"meaning":"not_present","grounds":[]}}`,
		"bad tier":      `{"template":"a","surface":"fact","dialects":["x"],"tier":"z","domain":{"kind":"span"},"absent":{"meaning":"not_present","grounds":[]}}`,
		"open segment":  `{"template":"a.{b","surface":"fact","dialects":["x"],"tier":"provisional","domain":{"kind":"span"},"absent":{"meaning":"not_present","grounds":[]}}`,
		"unknown field": `{"template":"a","surface":"fact","dialects":["x"],"tier":"provisional","domain":{"kind":"span"},"absent":{"meaning":"not_present","grounds":[]},"more":1}`,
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
		{"cloudformation", "cloudformation.Location", "cloudformation.Location"},
		{"cloudformation", "cloudformation.TemplateURL", "cloudformation.TemplateURL"},
		{"kustomize", "cloudformation.Location", ""},
		{"kustomize", "kustomize.images.pin_class", "kustomize.images.pin_class"},
		{"kustomize", "kustomize.imageTags.1.pin_class", "kustomize.imageTags[].pin_class"},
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
