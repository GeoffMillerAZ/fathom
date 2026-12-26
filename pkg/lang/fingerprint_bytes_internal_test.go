package lang

import (
	"context"
	"slices"
	"testing"
)

func TestFingerprintBytesDialects(t *testing.T) {
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var got []string
	for _, d := range reader.Dialects() {
		if reader.byteTier(d.ID) {
			got = append(got, d.ID)
		}
	}
	if want := []string{"css", "html", "jenkinsfile", "php", "rego"}; !slices.Equal(got, want) {
		t.Errorf("byte tier dialects %v, want %v", got, want)
	}
}

// The byte digest is unkeyed, so a configuration line can be guessed back from
// it. No cell turns it on for a dialect outside the list of code dialects.
func TestByteTierLeavesDocumentDialectsOut(t *testing.T) {
	reader, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	forced := []FactCapability{{Name: "span", State: "proven"}, {Name: "fingerprint", State: "unmeasured"}}
	for i := range reader.dialects {
		reader.dialects[i].Level, reader.dialects[i].Capabilities = "L4", forced
	}
	var got []string
	for _, d := range reader.Dialects() {
		if reader.byteTier(d.ID) {
			got = append(got, d.ID)
		}
	}
	if !slices.Equal(got, byteDigestDialects) {
		t.Errorf("byte tier with every cell forced: %v, want %v", got, byteDigestDialects)
	}
	for _, fixture := range []struct{ path, dialect, src string }{
		{"playbook.yml", "ansible", "- hosts: all\n  vars:\n    password: hunter2\n"},
		{".gitlab-ci.yml", "gitlab-ci", "build:\n  script: make\n  variables:\n    password: hunter2\n"},
		{"policy.yaml", "kyverno", "apiVersion: kyverno.io/v1\nkind: ClusterPolicy\nmetadata:\n  name: a\nspec:\n  rules:\n  - name: b\n    password: hunter2\n"},
		{"plain.yaml", "", "a:\n  password: hunter2\n"},
	} {
		res, err := reader.Extract(context.Background(), File{Path: fixture.path, Src: []byte(fixture.src)})
		if err != nil {
			t.Fatal(err)
		}
		if res.Dialect != fixture.dialect || fixture.dialect != "" && len(res.Symbols) == 0 {
			t.Errorf("%s: dialect %q with %d symbols, want %q", fixture.path, res.Dialect, len(res.Symbols), fixture.dialect)
		}
		for _, s := range res.Symbols {
			if s.ByteFingerprint != "" {
				t.Errorf("%s: %s at line %d takes a byte digest", fixture.path, s.Kind, s.Line)
			}
		}
	}
}
