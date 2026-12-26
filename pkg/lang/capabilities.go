package lang

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
)

//go:embed capabilities.json
var capabilitiesJSON []byte

// CapabilityEvidence points to a repository-relative reading or source file,
// or to a named test in that file.
type CapabilityEvidence struct {
	Path string `json:"path"`
	Test string `json:"test,omitempty"`
}

// CapabilityCoverage gives the measured share within the named proof scope.
// OracleTier is present when the reading grades the metric by oracle tier.
type CapabilityCoverage struct {
	Measure     string  `json:"measure"`
	Numerator   int     `json:"numerator"`
	Denominator int     `json:"denominator"`
	Share       float64 `json:"share"`
	OracleTier  string  `json:"oracle_tier,omitempty"`
}

// FactCapability describes the evidence for one dialect fact. State is proven,
// partial, ceiling, unmeasured or not-applicable. This metadata is provisional.
type FactCapability struct {
	Name     string               `json:"name"`
	State    string               `json:"state"`
	Reason   string               `json:"reason"`
	Scope    string               `json:"scope,omitempty"`
	Coverage *CapabilityCoverage  `json:"coverage,omitempty"`
	Evidence []CapabilityEvidence `json:"evidence,omitempty"`
}

// CapabilityRing is an ordered rollout tier from ADR-118.
type CapabilityRing struct {
	Number   int      `json:"number"`
	Dialects []string `json:"dialects"`
}

// CapabilityView declares a view's fact prerequisites and delivery status
// (shipped or planned). Every fact in Needs must hold. Each group in AnyOf
// also needs at least one applicable member, and takes the lowest state among
// its applicable members.
type CapabilityView struct {
	Name     string     `json:"name"`
	Needs    []string   `json:"needs"`
	AnyOf    [][]string `json:"any_of,omitempty"`
	Delivery string     `json:"delivery"`
}

// CapabilityVerb is a verb of the fathom-lang command that has no per-language
// view, with the reason.
type CapabilityVerb struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// ViewEvidence explains the evidence grade for a view. Cap, when set to
// partial or unmeasured, can lower the grade derived from the facts. A
// dialect-specific entry names its Reading. A fallback names its open debt Row.
type ViewEvidence struct {
	Reading string `json:"reading,omitempty"`
	Reason  string `json:"reason"`
	Cap     string `json:"cap,omitempty"`
	Row     string `json:"row,omitempty"`
}

// ViewCapability reports the aggregate evidence of a view's prerequisites,
// lowered by any view evidence cap. Runnable indicates that the view ships and
// the Reader supports the dialect. Runnable views can still return incomplete
// results.
type ViewCapability struct {
	Name     string        `json:"name"`
	State    string        `json:"state"`
	Runnable bool          `json:"runnable"`
	Evidence *ViewEvidence `json:"evidence,omitempty"`
}

// DialectCapabilities is a matrix row. Readable says whether the Reader can
// dispatch this dialect. The matrix also includes ring members it cannot read.
type DialectCapabilities struct {
	ID           string           `json:"id"`
	Readable     bool             `json:"readable"`
	Capabilities []FactCapability `json:"capabilities"`
	Views        []ViewCapability `json:"views"`
}

// CapabilityMatrix describes the fact registry, rollout rings, view
// prerequisites, per-dialect evidence and the verbs with no view. This metadata
// is provisional.
type CapabilityMatrix struct {
	Facts    []string              `json:"facts"`
	Rings    []CapabilityRing      `json:"rings"`
	Views    []CapabilityView      `json:"views"`
	Dialects []DialectCapabilities `json:"dialects"`

	VerbsWithoutView []CapabilityVerb `json:"verbs_without_view"`
}

type capabilityTable struct {
	Facts    []string                    `json:"facts"`
	Rings    []CapabilityRing            `json:"rings"`
	Views    []CapabilityView            `json:"views"`
	Defaults []FactCapability            `json:"defaults"`
	Builtin  []FactCapability            `json:"builtin"`
	Dialects map[string][]FactCapability `json:"dialects"`

	// GradedDialects have a table entry for a graded fact and keep the view
	// caps of a dialect without one.
	GradedDialects []string                            `json:"graded_dialects"`
	ViewEvidence   map[string][]capabilityViewEvidence `json:"view_evidence"`
	ViewFallback   map[string]ViewEvidence             `json:"view_fallback"`

	VerbsWithoutView []CapabilityVerb `json:"verbs_without_view"`
}

type capabilityViewEvidence struct {
	View string `json:"view"`
	ViewEvidence
}

var loadCapabilities = sync.OnceValues(func() (*capabilityTable, error) {
	var table capabilityTable
	if err := json.Unmarshal(capabilitiesJSON, &table); err != nil {
		return nil, fmt.Errorf("lang: capability table: %w", err)
	}
	return &table, nil
})

func (t *capabilityTable) syntaxWithheld(dialect string) bool {
	for _, fact := range t.Dialects[dialect] {
		if fact.Name == "check" {
			return fact.State == "ceiling"
		}
	}
	return false
}

func cloneCapabilities(facts []FactCapability) []FactCapability {
	out := slices.Clone(facts)
	for i := range out {
		out[i].Evidence = slices.Clone(out[i].Evidence)
		if c := out[i].Coverage; c != nil {
			out[i].Coverage = new(*c)
		}
	}
	return out
}

// CapabilityMatrix returns the capability evidence for this Reader, including
// unavailable ring members. The caller owns all returned data.
func (r *Reader) CapabilityMatrix() CapabilityMatrix {
	table := r.capabilities
	out := CapabilityMatrix{
		Facts: slices.Clone(table.Facts),
		Rings: slices.Clone(table.Rings),
		Views: slices.Clone(table.Views),

		VerbsWithoutView: slices.Clone(table.VerbsWithoutView),
	}
	for i := range out.Rings {
		out.Rings[i].Dialects = slices.Clone(out.Rings[i].Dialects)
	}
	for i := range out.Views {
		out.Views[i].Needs = slices.Clone(out.Views[i].Needs)
		out.Views[i].AnyOf = slices.Clone(out.Views[i].AnyOf)
		for j := range out.Views[i].AnyOf {
			out.Views[i].AnyOf[j] = slices.Clone(out.Views[i].AnyOf[j])
		}
	}
	add := func(id string, readable bool, facts []FactCapability) {
		row := DialectCapabilities{ID: id, Readable: readable, Capabilities: cloneCapabilities(facts)}
		plannedFacts := facts
		switch id {
		case "docker-compose", "github-actions", "kustomize":
			// T22 routes tool file loads through links. Keep pending view
			// evidence unmeasured while their prerequisite records are
			// still expressed in terms of the old deps slot.
			if i := slices.IndexFunc(facts, func(f FactCapability) bool {
				return f.Name == "deps" && f.State == "not-applicable"
			}); i >= 0 {
				plannedFacts = slices.Clone(facts)
				plannedFacts[i].State = "unmeasured"
			}
		}
		for _, view := range table.Views {
			viewFacts := facts
			if view.Delivery == "planned" {
				viewFacts = plannedFacts
			}
			vc := ViewCapability{
				Name: view.Name, State: viewStateOf(view, viewFacts), Runnable: readable && view.Delivery == "shipped",
			}
			for _, e := range table.ViewEvidence[id] {
				if e.View == view.Name {
					evidence := e.ViewEvidence
					vc.Evidence = &evidence
					vc.State = capViewState(vc.State, evidence.Cap)
				}
			}
			if vc.Evidence == nil && (table.Dialects[id] == nil || slices.Contains(table.GradedDialects, id)) {
				fallback := table.ViewFallback[view.Name]
				if capped := capViewState(vc.State, fallback.Cap); capped != vc.State {
					vc.State = capped
					vc.Evidence = &fallback
				}
			}
			row.Views = append(row.Views, vc)
		}
		out.Dialects = append(out.Dialects, row)
	}
	seen := make(map[string]bool, len(r.dialects))
	for _, d := range r.dialects {
		add(d.ID, true, d.Capabilities)
		seen[d.ID] = true
	}
	for _, ring := range table.Rings {
		for _, id := range ring.Dialects {
			if !seen[id] {
				add(id, false, table.Dialects[id])
			}
		}
	}
	slices.SortStableFunc(out.Dialects, func(a, b DialectCapabilities) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// viewStateOf derives a view's state from the facts that apply to its dialect.
// Every applicable need must hold, so the strongest blocker shows. An any-of
// group takes the lowest state among its applicable members. A view with no
// applicable need or group member is inapplicable.
func viewStateOf(view CapabilityView, facts []FactCapability) string {
	priority := [...]string{"proven", "partial", "unmeasured", "ceiling", "not-applicable"}
	stateOf := func(name string) string {
		i, ok := slices.BinarySearchFunc(facts, name, func(f FactCapability, name string) int {
			return strings.Compare(f.Name, name)
		})
		if !ok {
			return "unmeasured"
		}
		return facts[i].State
	}
	rank := -1
	for _, name := range view.Needs {
		if state := stateOf(name); state != "not-applicable" {
			rank = max(rank, slices.Index(priority[:], state))
		}
	}
	for _, group := range view.AnyOf {
		groupRank := -1
		for _, name := range group {
			if state := stateOf(name); state != "not-applicable" {
				groupRank = max(groupRank, slices.Index(priority[:], state))
			}
		}
		rank = max(rank, groupRank)
	}
	if rank < 0 {
		return "not-applicable"
	}
	return priority[rank]
}

// capViewState lowers a proven or partial view state to the cap. It never
// raises a state and leaves unmeasured, ceiling and not-applicable alone.
func capViewState(derived, cap string) string {
	if derived != "proven" && derived != "partial" {
		return derived
	}
	switch cap {
	case "partial", "unmeasured":
		return cap
	}
	return derived
}
