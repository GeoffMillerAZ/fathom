package lang

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/langcapgen"
)

func TestCapabilitiesFallbackViewEvidence(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var checkedRows int
	for _, d := range r.CapabilityMatrix().Dialects {
		if !d.Readable || r.capabilities.Dialects[d.ID] != nil {
			continue
		}
		i := slices.IndexFunc(d.Views, func(v ViewCapability) bool { return v.Name == "rows" })
		if i < 0 {
			t.Fatalf("%s: public matrix has no rows view", d.ID)
		}
		read := slices.IndexFunc(d.Capabilities, func(f FactCapability) bool { return f.Name == "read" })
		if read < 0 {
			t.Fatalf("%s: public matrix has no read fact", d.ID)
		}
		rows := d.Views[i]
		if rows.State != d.Capabilities[read].State || !rows.Runnable || rows.Evidence != nil {
			t.Errorf("%s: public rows must read at the read state %q with no fallback evidence: %+v",
				d.ID, d.Capabilities[read].State, rows)
		}
		checkedRows++
	}
	if checkedRows == 0 {
		t.Fatal("public matrix has no readable dialect outside the matrix")
	}
	fixture := *r.capabilities
	fixture.Views = nil
	fixture.ViewEvidence = nil
	const reading = "docs/bench/readings/library-excellence/fixture-occurrences.md"
	const reason = "The fixture has no native identifier reading for unregistered dialects."
	data := `{
        "views":[{"name":"occurrences","needs":["read"],"delivery":"shipped"}],
        "view_evidence":{
          "go":[{"view":"occurrences","reading":"` + reading + `","reason":"Go fixture reading."}],
          "javascript":[{"view":"occurrences","reading":"` + reading + `","reason":"JavaScript precheck.","cap":"unmeasured"}],
          "python":[{"view":"occurrences","reading":"` + reading + `","reason":"Python precheck.","cap":"unmeasured"}],
          "typescript":[{"view":"occurrences","reading":"` + reading + `","reason":"TypeScript precheck.","cap":"unmeasured"}]
        },
        "view_fallback":{"occurrences":{"cap":"unmeasured","reason":"` + reason + `","row":"LX-55"}}
      }`
	if err := json.Unmarshal([]byte(data), &fixture); err != nil {
		t.Fatal(err)
	}
	r.capabilities = &fixture
	named := map[string]bool{"ada": false, "alertmanager": false, "argo": false, "go": false,
		"javascript": false, "python": false, "typescript": false}
	for _, d := range r.CapabilityMatrix().Dialects {
		if _, ok := named[d.ID]; ok {
			named[d.ID] = true
		}
		if len(d.Views) != 1 {
			t.Fatalf("fixture view list for %s: %+v", d.ID, d.Views)
		}
		v := d.Views[0]
		if v.Runnable != d.Readable {
			t.Errorf("%s: fallback changed runnable", d.ID)
		}
		switch {
		case d.ID == "go":
			if v.State != "proven" || v.Evidence == nil || v.Evidence.Reading != reading || v.Evidence.Cap != "" {
				t.Errorf("%s: specific evidence must win: %+v", d.ID, v)
			}
		case named[d.ID] && fixture.Dialects[d.ID] != nil:
			if v.State != "unmeasured" || v.Evidence == nil || v.Evidence.Reading != reading || v.Evidence.Cap != "unmeasured" {
				t.Errorf("%s: missing specific cap: %+v", d.ID, v)
			}
		case fixture.Dialects[d.ID] == nil && d.Readable:
			if v.State != "unmeasured" || v.Evidence == nil || v.Evidence.Reason != reason ||
				v.Evidence.Cap != "unmeasured" || v.Evidence.Row != "LX-55" {
				t.Errorf("%s: generic built-in read must not prove the occurrence view: %+v", d.ID, v)
			}
		}
	}
	for id, present := range named {
		if !present {
			t.Errorf("missing named fixture dialect %s", id)
		}
	}
}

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
			w, ok := want[d.ID]
			if d.ID == "go" && v.Name == "closure" {
				// F148 grades the forward import and optional embed scope.
				w = "partial"
			}
			if ok && v.State != w {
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

// The dialects whose check cell reads ceiling are the ones the reader withholds
// syntax findings for. The set changes only by a ruling, so the gate pins it.
func TestSyntaxWithheldDialectsArePinned(t *testing.T) {
	table, err := loadCapabilities()
	if err != nil {
		t.Fatal(err)
	}
	for _, fallback := range [][]FactCapability{table.Defaults, table.Builtin} {
		for _, fact := range fallback {
			if fact.Name == "check" && fact.State == "ceiling" {
				t.Fatalf("a fallback check cell reads ceiling: %+v", fact)
			}
		}
	}
	var got []string
	for dialect := range table.Dialects {
		if table.syntaxWithheld(dialect) {
			got = append(got, dialect)
		}
	}
	slices.Sort(got)
	if want := []string{"cmake", "dockerfile", "templ", "typescript"}; !slices.Equal(got, want) {
		t.Fatalf("check cells reading ceiling = %v, want %v", got, want)
	}
}
