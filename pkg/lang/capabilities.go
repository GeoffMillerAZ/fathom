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
// (shipped or planned).
type CapabilityView struct {
	Name     string   `json:"name"`
	Needs    []string `json:"needs"`
	Delivery string   `json:"delivery"`
}

// ViewCapability reports the aggregate evidence of a view's prerequisites.
// Runnable indicates that the view ships and the Reader supports the dialect.
// Runnable views can still return incomplete results.
type ViewCapability struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Runnable bool   `json:"runnable"`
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
// prerequisites and per-dialect evidence. This metadata is provisional.
type CapabilityMatrix struct {
	Facts    []string              `json:"facts"`
	Rings    []CapabilityRing      `json:"rings"`
	Views    []CapabilityView      `json:"views"`
	Dialects []DialectCapabilities `json:"dialects"`
}

type capabilityTable struct {
	Facts    []string                    `json:"facts"`
	Rings    []CapabilityRing            `json:"rings"`
	Views    []CapabilityView            `json:"views"`
	Defaults []FactCapability            `json:"defaults"`
	Builtin  []FactCapability            `json:"builtin"`
	Dialects map[string][]FactCapability `json:"dialects"`
}

var loadCapabilities = sync.OnceValues(func() (*capabilityTable, error) {
	var table capabilityTable
	if err := json.Unmarshal(capabilitiesJSON, &table); err != nil {
		return nil, fmt.Errorf("lang: capability table: %w", err)
	}
	return &table, nil
})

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
	}
	for i := range out.Rings {
		out.Rings[i].Dialects = slices.Clone(out.Rings[i].Dialects)
	}
	for i := range out.Views {
		out.Views[i].Needs = slices.Clone(out.Views[i].Needs)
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
			row.Views = append(row.Views, ViewCapability{
				Name: view.Name, State: viewState(view.Needs, viewFacts), Runnable: readable && view.Delivery == "shipped",
			})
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

func viewState(needs []string, facts []FactCapability) string {
	// An inapplicable prerequisite makes the full view inapplicable. For
	// applicable views, report the strongest blocker before measured gaps.
	priority := [...]string{"proven", "partial", "unmeasured", "ceiling", "not-applicable"}
	rank := 0
	for _, name := range needs {
		i, ok := slices.BinarySearchFunc(facts, name, func(f FactCapability, name string) int {
			return strings.Compare(f.Name, name)
		})
		state := "unmeasured"
		if ok {
			state = facts[i].State
		}
		rank = max(rank, slices.Index(priority[:], state))
	}
	return priority[rank]
}
