package coverage

import (
	"fmt"
	"strings"
	"testing"
)

func factsDoc(dialect, key, value string, line int) []byte {
	return fmt.Appendf(nil, `{"schema_version":1,"files":[{"path":"f","dialect":%q,"facts":[{"key":%q,"value":%s,"line":%d}]}]}`,
		dialect, key, value, line)
}

func TestValidateFactsRejectsOneViolationPerDomainKind(t *testing.T) {
	digest := `"sha256:` + strings.Repeat("a", 64) + `"`
	for _, tc := range []struct {
		kind, dialect, key, good, bad string
		badLine                       int
	}{
		{DomainSet, "docker-compose", "compose.depends_on.a.required", `"true"`, `"maybe"`, 1},
		{DomainClass, "github-actions", "gha.uses.pin_class", `"tag"`, `"literal"`, 1},
		{DomainRange, "dockerfile", "docker.stage.index", `"0"`, `"-1"`, 1},
		{DomainSpan, "kustomize", "kustomize.resources.0.path", `"a.yaml"`, `"a.yaml"`, 0},
		{DomainDigest, "dockerfile", "image.digest", digest, `"sha256:short"`, 1},
	} {
		catalog, err := LoadFactCatalog()
		if err != nil {
			t.Fatal(err)
		}
		if entry, ok := catalog.Lookup(SurfaceFact, tc.dialect, tc.key); !ok || entry.Domain.Kind != tc.kind {
			t.Fatalf("%s: domain %q", tc.key, entry.Domain.Kind)
		}
		good, err := ValidateFacts(factsDoc(tc.dialect, tc.key, tc.good, 1))
		if err != nil || good.Checked != 1 || len(good.Violations) != 0 {
			t.Errorf("%s: good value refused: %v %+v", tc.kind, err, good)
		}
		bad, err := ValidateFacts(factsDoc(tc.dialect, tc.key, tc.bad, tc.badLine))
		if err != nil || len(bad.Violations) != 1 || bad.Violations[0].Reason != "outside-"+tc.kind {
			t.Errorf("%s: seeded violation not rejected: %v %+v", tc.kind, err, bad)
		}
	}
}

func TestValidateFactsReadsMasksGapsAndResources(t *testing.T) {
	got, err := ValidateFacts([]byte(`{"schema_version":1,"files":[
		{"path":"b","dialect":"dockerfile","incomplete":true,"facts":[{"key":"docker.stage.index","value":"***","line":2},{"key":"no.such","value":"x","line":3},{"key":"docker.stage.index","value":1,"line":1}]},
		{"path":"a","dialect":"custom-pack","facts":[{"key":"k","value":"v","line":1}]}],
		"resources":[{"path":"r","result":{"resources":[{"tool":"pulumi","attrs":[{"path":"","span":{"start_line":1}},{"path":"x","span":{"start_line":1}}]}]}},{"path":"s","error":"text"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := "{2 [{b dockerfile fact docker.stage.index 1 outside-range} {b dockerfile fact no.such 3 unlisted-key}]" +
		" [{a dialect-not-cataloged} {b incomplete} {r incomplete} {s error}]}"
	if have := fmt.Sprint(struct {
		C int
		V []Violation
		U []Unchecked
	}{got.Checked - 2, got.Violations, got.Unchecked}); have != want {
		t.Fatalf("got %s", have)
	}
}

func TestValidateFactsRefusesWhatIsNotAFactsOutput(t *testing.T) {
	for _, data := range []string{``, `{}`, `[]`, `{"schema_version":2,"files":[]}`, `{"schema_version":1}`, `{"schema_version":1,"files":[]} x`} {
		if _, err := ValidateFacts([]byte(data)); err == nil {
			t.Errorf("%q: accepted", data)
		}
	}
}

func TestValidateFactsCatalogCitesMayHideGrounds(t *testing.T) {
	catalog, err := LoadFactCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range catalog.Keys {
		for _, code := range entry.Absent.Grounds {
			if _, known := ceilings[code]; !known || code.Class() != MayHide {
				t.Errorf("%s cites %q", entry.Template, code)
			}
		}
	}
}

func TestValidateFactsNamesWhatTheStoredReadPassedOver(t *testing.T) {
	got, err := ValidateFacts([]byte(`{"schema_version":1,"files":[],
		"skipped":[{"path":"big","reason":"oversize"},{"path":".git","reason":"vcs-metadata"}],
		"resources":[{"path":"a","result":{"syntax_errors":1,"resources":[]}},
		{"path":"b","result":{"dropped":[{}],"resources":[]}},
		{"path":"c","result":{"resources":[{"tool":"terraform","attrs":[{"path":""}]}]}},
		{"path":"d","result":{"evidence":{"unread":["d"]},"resources":[]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := "[{a incomplete} {b incomplete} {big skipped} {c incomplete} {d incomplete}]"
	if have := fmt.Sprint(got.Unchecked); have != want {
		t.Fatalf("got %s", have)
	}
}
