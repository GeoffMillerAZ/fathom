package langcapgen

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// viewEvidence is the reading behind one view in one dialect. A cap can only
// lower the state derived from the facts. The registry names the dialect; the
// generated table keys by dialect and leaves it out of each entry.
type viewEvidence struct {
	View    string `json:"view"`
	Dialect string `json:"dialect,omitempty"`
	Reading string `json:"reading"`
	Reason  string `json:"reason"`
	Cap     string `json:"cap,omitempty"`
}

// viewFallback limits the view claim made from the generic dialect facts.
// The registry names the view. The generated table uses it as the key.
type viewFallback struct {
	View   string `json:"view,omitempty"`
	Reason string `json:"reason"`
	Cap    string `json:"cap"`
	Row    string `json:"row"`
}

// blockerOrder ranks states from best to worst. A view shows its strongest
// applicable blocker.
var blockerOrder = [...]string{"proven", "partial", "unmeasured", "ceiling", "not-applicable"}

func blockerRank(state string) int { return slices.Index(blockerOrder[:], state) }

// ViewState derives a view's state from the prerequisites that apply. Every
// applicable need must hold, so the weakest one decides. Each any-of group
// takes the lowest state among its applicable members. A view with no
// applicable need or group member is inapplicable. state reports a fact's state
// and must answer "unmeasured" for an unknown fact.
func ViewState(needs []string, anyOf [][]string, state func(name string) string) string {
	rank := -1
	for _, name := range needs {
		if s := state(name); s != "not-applicable" {
			rank = max(rank, blockerRank(s))
		}
	}
	for _, group := range anyOf {
		groupRank := -1
		for _, name := range group {
			if s := state(name); s != "not-applicable" {
				groupRank = max(groupRank, blockerRank(s))
			}
		}
		rank = max(rank, groupRank)
	}
	if rank < 0 {
		return "not-applicable"
	}
	return blockerOrder[rank]
}

// CapViewState applies a view evidence cap to a derived state. A cap lowers a
// proven or partial state and nothing else, so it never raises a state and
// never promotes an unmeasured, ceiling or inapplicable one.
func CapViewState(derived, cap string) string {
	if derived != "proven" && derived != "partial" {
		return derived
	}
	switch cap {
	case "partial":
		return "partial"
	case "unmeasured":
		return "unmeasured"
	}
	return derived
}

func validViewCap(cap string) bool { return cap == "" || cap == "partial" || cap == "unmeasured" }

func validateViews(views []view, facts []string) error {
	names := map[string]bool{}
	for _, v := range views {
		if v.Name == "" || names[v.Name] || len(v.Needs) == 0 || (v.Delivery != "shipped" && v.Delivery != "planned") {
			return fmt.Errorf("invalid view %q", v.Name)
		}
		names[v.Name] = true
		seen := map[string]bool{}
		for _, name := range v.Needs {
			if !slices.Contains(facts, name) {
				return fmt.Errorf("%s needs unknown fact %q", v.Name, name)
			}
			seen[name] = true
		}
		for _, group := range v.AnyOf {
			if len(group) < 2 {
				return fmt.Errorf("%s: an any-of group needs two or more facts", v.Name)
			}
			for _, name := range group {
				if !slices.Contains(facts, name) {
					return fmt.Errorf("%s needs unknown fact %q", v.Name, name)
				}
				if seen[name] {
					return fmt.Errorf("%s: fact %q repeats across needs and any-of groups", v.Name, name)
				}
				seen[name] = true
			}
		}
	}
	return nil
}

// resolveViewEvidence validates the registry entries and keys them by dialect
// in view order, so generation does not depend on the input order.
func resolveViewEvidence(read readSource, views []view, dialects map[string][]fact, entries []viewEvidence) (map[string][]viewEvidence, error) {
	byDialect := map[string][]viewEvidence{}
	seen := map[[2]string]bool{}
	for _, e := range entries {
		key := [2]string{e.Dialect, e.View}
		switch {
		case !slices.ContainsFunc(views, func(v view) bool { return v.Name == e.View }):
			return nil, fmt.Errorf("view evidence for unknown view %q", e.View)
		case dialects[e.Dialect] == nil:
			return nil, fmt.Errorf("%s/%s: view evidence for unknown dialect", e.Dialect, e.View)
		case seen[key]:
			return nil, fmt.Errorf("%s/%s: duplicate view evidence", e.Dialect, e.View)
		case strings.TrimSpace(e.Reason) == "":
			return nil, fmt.Errorf("%s/%s: view evidence is missing reason", e.Dialect, e.View)
		case !validViewCap(e.Cap):
			return nil, fmt.Errorf("%s/%s: invalid cap %q, want partial or unmeasured", e.Dialect, e.View, e.Cap)
		case !isReading(e.Reading):
			return nil, fmt.Errorf("%s/%s: invalid reading path %q", e.Dialect, e.View, e.Reading)
		}
		if _, err := read(e.Reading); err != nil {
			return nil, fmt.Errorf("%s/%s: %w", e.Dialect, e.View, err)
		}
		seen[key] = true
		id := e.Dialect
		e.Dialect = ""
		byDialect[id] = append(byDialect[id], e)
	}
	for id := range byDialect {
		slices.SortFunc(byDialect[id], func(a, b viewEvidence) int {
			return slices.IndexFunc(views, func(v view) bool { return v.Name == a.View }) -
				slices.IndexFunc(views, func(v view) bool { return v.Name == b.View })
		})
	}
	return byDialect, nil
}

func decodeTable(b []byte) (table, error) {
	var t table
	return t, json.Unmarshal(b, &t)
}

func resolveViewFallback(views []view, entries []viewFallback, perDialect []viewEvidence) (map[string]viewFallback, error) {
	fallback := make(map[string]viewFallback, len(entries))
	for _, e := range entries {
		name := e.View
		switch {
		case !slices.ContainsFunc(views, func(v view) bool { return v.Name == name }):
			return nil, fmt.Errorf("view fallback for unknown view %q", name)
		case fallback[name].Cap != "":
			return nil, fmt.Errorf("%s: duplicate view fallback", name)
		case strings.TrimSpace(e.Reason) == "":
			return nil, fmt.Errorf("%s: view fallback is missing reason", name)
		case e.Cap == "" || !validViewCap(e.Cap):
			return nil, fmt.Errorf("%s: view fallback cap must be partial or unmeasured", name)
		case strings.TrimSpace(e.Row) == "":
			return nil, fmt.Errorf("%s: view fallback needs a closing row", name)
		}
		e.View = ""
		fallback[name] = e
	}
	for _, e := range perDialect {
		if e.Cap != "" && fallback[e.View].Cap == "" {
			return nil, fmt.Errorf("%s: a dialect evidence cap needs a view fallback", e.View)
		}
	}
	return fallback, nil
}

// linkLoadDialects moved their tool file loads from deps to links under T22.
var linkLoadDialects = []string{"docker-compose", "github-actions", "kustomize"}

// ViewFacts is the fact lookup a view of the given delivery reads for a
// dialect. Under T22, planned views of the tool dialects whose file loads moved
// to links read an inapplicable deps as unmeasured until their link readings
// exist. Reader.CapabilityMatrix applies the same rule.
func ViewFacts(dialect, delivery string, state func(name string) string) func(name string) string {
	if delivery != "planned" || !slices.Contains(linkLoadDialects, dialect) {
		return state
	}
	return func(name string) string {
		if got := state(name); name != "deps" || got != "not-applicable" {
			return got
		}
		return "unmeasured"
	}
}

// DerivedViewState is the state of a view from one dialect's facts alone.
func (t table) derivedViewState(dialect string, v view) string {
	facts := t.Dialects[dialect]
	if facts == nil {
		facts = t.Builtin
	}
	return ViewState(v.Needs, v.AnyOf, ViewFacts(dialect, v.Delivery, func(name string) string {
		for _, f := range facts {
			if f.Name == name {
				return f.State
			}
		}
		return "unmeasured"
	}))
}

func (t table) viewByName(name string) (view, bool) {
	i := slices.IndexFunc(t.Views, func(v view) bool { return v.Name == name })
	if i < 0 {
		return view{}, false
	}
	return t.Views[i], true
}

func (t table) keepsViewFallback(dialect string) bool {
	return t.Dialects[dialect] == nil || slices.Contains(t.GradedDialects, dialect)
}

// FinalViewState is the derived state with the dialect's view evidence cap.
func (t table) FinalViewState(dialect, name string) string {
	v, ok := t.viewByName(name)
	if !ok {
		return ""
	}
	state := t.derivedViewState(dialect, v)
	for _, e := range t.ViewEvidence[dialect] {
		if e.View == name {
			return CapViewState(state, e.Cap)
		}
	}
	if t.keepsViewFallback(dialect) {
		return CapViewState(state, t.ViewFallback[name].Cap)
	}
	return state
}
