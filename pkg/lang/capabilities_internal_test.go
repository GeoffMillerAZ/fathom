package lang

import (
	"bytes"
	"os"
	"slices"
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
		if got := viewStateOf(CapabilityView{Needs: []string{"read", "span"}}, facts); got != tc.want {
			t.Errorf("states %v combine to %q, want %q", tc.states, got, tc.want)
		}
	}
}

func TestCapabilitiesViewAnyOfAgreesWithGenerator(t *testing.T) {
	states := []string{"proven", "partial", "unmeasured", "ceiling", "not-applicable"}
	needs, anyOf := []string{"read"}, [][]string{{"deps", "links"}}
	for _, read := range states {
		for _, deps := range states {
			for _, links := range states {
				facts := []FactCapability{
					{Name: "deps", State: deps}, {Name: "links", State: links}, {Name: "read", State: read},
				}
				got := viewStateOf(CapabilityView{Needs: needs, AnyOf: anyOf}, facts)
				want := langcapgen.ViewState(needs, anyOf, func(name string) string {
					for _, f := range facts {
						if f.Name == name {
							return f.State
						}
					}
					return "unmeasured"
				})
				if got != want {
					t.Errorf("read=%s deps=%s links=%s: runtime %s, generator %s", read, deps, links, got, want)
				}
			}
		}
	}
	// Python reads proven, deps partial and links not-applicable.
	python := []FactCapability{{Name: "deps", State: "partial"}, {Name: "links", State: "not-applicable"}, {Name: "read", State: "proven"}}
	if got := viewStateOf(CapabilityView{Needs: needs, AnyOf: anyOf}, python); got != "partial" {
		t.Fatalf("python closure = %s", got)
	}
}

func TestCapabilitiesViewCapOnlyLowers(t *testing.T) {
	states := []string{"proven", "partial", "unmeasured", "ceiling", "not-applicable"}
	rank := map[string]int{"proven": 0, "partial": 1, "unmeasured": 2}
	for _, derived := range states {
		for _, cap := range append(slices.Clone(states), "", "junk") {
			got, want := capViewState(derived, cap), langcapgen.CapViewState(derived, cap)
			if got != want {
				t.Errorf("cap %q on %s: runtime %s, generator %s", cap, derived, got, want)
			}
			if r, measured := rank[derived]; measured && rank[got] < r {
				t.Errorf("cap %q raised %s to %s", cap, derived, got)
			}
			if _, measured := rank[derived]; !measured && got != derived {
				t.Errorf("cap %q changed %s to %s", cap, derived, got)
			}
		}
	}
	if capViewState("unmeasured", "partial") != "unmeasured" {
		t.Fatal("a cap promoted an unmeasured view")
	}
}

func TestCapabilitiesGraphViewStates(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	want := map[string]string{
		"python": "partial", "typescript": "partial", "javascript": "partial",
		"go": "unmeasured", "java": "unmeasured", "rust": "unmeasured",
		"dockerfile": "unmeasured", "kubernetes": "unmeasured",
	}
	for _, d := range r.CapabilityMatrix().Dialects {
		for _, v := range d.Views {
			if v.Name != "closure" && v.Name != "cycles" && v.Name != "paths" {
				continue
			}
			if w, ok := want[d.ID]; ok && v.State != w {
				t.Errorf("%s %s = %s, want %s", d.ID, v.Name, v.State, w)
			}
			if v.Evidence != nil && v.State == "proven" && v.Evidence.Cap != "" {
				t.Errorf("%s %s evidence %+v with state %s", d.ID, v.Name, v.Evidence, v.State)
			}
		}
	}
}

// Every real dialect and view: the runtime state equals the generator's
// derivation plus its cap.
func TestCapabilitiesMatrixAgreesWithGenerator(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	m := r.CapabilityMatrix()
	for _, d := range m.Dialects {
		state := func(name string) string {
			for _, f := range d.Capabilities {
				if f.Name == name {
					return f.State
				}
			}
			return "unmeasured"
		}
		for i, v := range d.Views {
			cv := m.Views[i]
			viewFacts := langcapgen.ViewFacts(d.ID, cv.Delivery, state)
			want := langcapgen.ViewState(cv.Needs, cv.AnyOf, viewFacts)
			if v.Evidence != nil {
				want = langcapgen.CapViewState(want, v.Evidence.Cap)
			}
			if v.State != want {
				t.Errorf("%s %s = %s, generator %s", d.ID, v.Name, v.State, want)
			}
		}
	}
}
