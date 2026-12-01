package lang

import (
	"bytes"
	"os"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/langcapgen"
)

func TestCapabilitiesTableMatchesEvidence(t *testing.T) {
	want, err := langcapgen.Generate(os.DirFS("../.."))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(capabilitiesJSON, want) {
		t.Fatal("pkg/lang/capabilities.json is stale: run go generate ./pkg/lang")
	}
}

func TestCapabilitiesViewPrerequisites(t *testing.T) {
	for _, tc := range []struct {
		states []string
		want   string
	}{
		{[]string{"proven", "proven"}, "proven"},
		{[]string{"partial", "proven"}, "partial"},
		{[]string{"partial", "unmeasured"}, "unmeasured"},
		{[]string{"unmeasured", "ceiling"}, "ceiling"},
		{[]string{"ceiling", "not-applicable"}, "not-applicable"},
	} {
		facts := []FactCapability{{Name: "read", State: tc.states[0]}, {Name: "span", State: tc.states[1]}}
		if got := viewState([]string{"read", "span"}, facts); got != tc.want {
			t.Errorf("states %v combine to %q, want %q", tc.states, got, tc.want)
		}
	}
}
