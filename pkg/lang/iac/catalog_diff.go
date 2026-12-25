package iac

import (
	"errors"
	"fmt"
	"slices"
	"sort"

	"github.com/geoffmilleraz/fathom/internal/iacfacts"
)

// The changes an CatalogAttributeChange lists, in the order it lists them.
const (
	ChangeAdded              = "added"
	ChangeRemoved            = "removed"
	ChangeNewlyRequired      = "newly_required"
	ChangeRequiredUnknown    = "required_unknown"
	ChangeNewlyDeprecated    = "newly_deprecated"
	ChangeSensitivity        = "sensitivity_changed"
	ChangeReplacement        = "replacement_changed"
	ChangeReplacementUnknown = "replacement_unknown"
	ChangeBlock              = "block_changed"
	ChangeType               = "type_changed"
	ChangeSettability        = "settability_changed"
	ChangeNoLongerDeprecated = "no_longer_deprecated"
	ChangeWriteOnly          = "write_only_changed"
	ChangeNesting            = "nesting_changed"
	ChangeMinItems           = "min_items_changed"
	ChangeMaxItems           = "max_items_changed"
)

// catalogFieldRule says what a difference in one ContractAttr field, named by its JSON tag or else its Go name, is
// reported as.
type catalogFieldRule struct {
	field string
	// added is true for a rule that also reads an attribute only the newer side holds, where a is nil.
	added bool
	// change is nil for a field that is not part of the contract, or that pairs the two sides.
	change func(a, b *ContractAttr, r *CatalogAttributeChange) string
}

// catalogFieldRules holds a rule for every field of ContractAttr, in the order a row lists its changes.
var catalogFieldRules = []catalogFieldRule{
	// path pairs the sides: a path on one side only reads added or removed.
	{field: "path"},
	// json_path is where the entry was read.
	{field: "json_path"},
	// update_type is one source's statement. What it makes stricter is in replacement, which is compared.
	{field: "update_type"},
	{field: "block", change: differs(ChangeBlock, func(a *ContractAttr) any { return a.Block })},
	{field: "type", change: differs(ChangeType, func(a *ContractAttr) any { return a.Type })},
	{field: "required", added: true, change: requiredChange},
	{field: "optional", change: settability(func(a *ContractAttr) bool { return a.Optional })},
	{field: "computed", change: settability(func(a *ContractAttr) bool { return a.Computed })},
	{field: "deprecated", added: true, change: func(a, b *ContractAttr, _ *CatalogAttributeChange) string {
		switch was := a != nil && a.Deprecated; {
		case b.Deprecated && !was:
			return ChangeNewlyDeprecated
		case was && !b.Deprecated:
			return ChangeNoLongerDeprecated
		}
		return ""
	}},
	{field: "sensitive", change: differs(ChangeSensitivity, func(a *ContractAttr) any { return a.Sensitive })},
	{field: "write_only", change: differs(ChangeWriteOnly, func(a *ContractAttr) any { return a.WriteOnly })},
	{field: "nesting", change: differs(ChangeNesting, func(a *ContractAttr) any { return a.nesting })},
	{field: "min_items", change: func(a, b *ContractAttr, _ *CatalogAttributeChange) string {
		// A minimum that goes from none to one is exactly newly_required.
		if a.MinItems == b.MinItems || a.MinItems == 0 && b.MinItems == 1 {
			return ""
		}
		return ChangeMinItems
	}},
	{field: "max_items", change: differs(ChangeMaxItems, func(a *ContractAttr) any { return a.MaxItems })},
	{field: "replacement", change: func(_, _ *ContractAttr, r *CatalogAttributeChange) string {
		switch {
		case r.ReplacementFrom == "unknown" || r.ReplacementTo == "unknown":
			return ChangeReplacementUnknown
		case r.ReplacementFrom != r.ReplacementTo:
			return ChangeReplacement
		}
		return ""
	}},
}

func differs(change string, of func(*ContractAttr) any) func(a, b *ContractAttr, r *CatalogAttributeChange) string {
	return func(a, b *ContractAttr, _ *CatalogAttributeChange) string {
		if of(a) != of(b) {
			return change
		}
		return ""
	}
}

// requiredChange reports settability_changed only for what newly_required and required_unknown do not already say. A
// block's requiredness is read from its min_items.
func requiredChange(a, b *ContractAttr, _ *CatalogAttributeChange) string {
	was, is := "no", requiredness(b)
	if a != nil {
		was = requiredness(a)
	}
	switch {
	case was == "no" && is == "yes":
		return ChangeNewlyRequired
	case was != "yes" && (was == "unknown" || is == "unknown"):
		return ChangeRequiredUnknown
	case a != nil && !b.Block && a.Required != b.Required:
		return ChangeSettability
	}
	return ""
}

func settability(of func(*ContractAttr) bool) func(a, b *ContractAttr, r *CatalogAttributeChange) string {
	return func(a, b *ContractAttr, r *CatalogAttributeChange) string {
		if b.Block || of(a) == of(b) || slices.Contains(r.Changes, ChangeNewlyRequired) ||
			slices.Contains(r.Changes, ChangeRequiredUnknown) || slices.Contains(r.Changes, ChangeSettability) {
			return ""
		}
		return ChangeSettability
	}
}

// DiffSide names one side of a CatalogDiff.
type DiffSide struct {
	Catalog          string `json:"catalog"`
	Version          string `json:"version"`
	ReplacementFacts string `json:"replacement_facts"`
}

// TypeRef names one type of one kind.
type TypeRef struct {
	Kind Kind   `json:"kind"`
	Type string `json:"type"`
}

// UnreadType is a type on both sides whose attributes were not compared, so it may hold any change.
type UnreadType struct {
	Kind Kind   `json:"kind"`
	Type string `json:"type"`
	// Side is "from" or "to".
	Side string `json:"side"`
	// Code is the CatalogError code of the refusal.
	Code string `json:"code"`
}

// CatalogAttributeChange is what differs about one attribute or block. ReplacementFrom and ReplacementTo are "replace",
// "conditional" or "unknown", and are empty on a side that lacks the attribute. An attribute with no stated fact is
// "unknown", which never means a change is made in place.
type CatalogAttributeChange struct {
	Kind            Kind     `json:"kind"`
	Type            string   `json:"type"`
	Path            string   `json:"path"`
	Changes         []string `json:"changes"`
	ReplacementFrom string   `json:"replacement_from"`
	ReplacementTo   string   `json:"replacement_to"`
}

// CatalogDiff is what changed between two versions of one provider. A type that was added or removed is listed once
// and its attributes are not repeated.
type CatalogDiff struct {
	Source       string                   `json:"source"`
	From         DiffSide                 `json:"from"`
	To           DiffSide                 `json:"to"`
	TypesAdded   []TypeRef                `json:"types_added"`
	TypesRemoved []TypeRef                `json:"types_removed"`
	Unread       []UnreadType             `json:"unread"`
	Attributes   []CatalogAttributeChange `json:"attributes"`
}

// Types lists the types the catalog holds at an exact version, sorted by kind and then type.
func (c *Catalog) Types(version string) ([]TypeRef, error) {
	// check refuses a version the catalog does not hold. The type is a placeholder, as no type is looked up.
	if err := c.check(c.m.Source, version, "*"); err != nil {
		return nil, err
	}
	sections, err := iacfacts.ListIaCCatalogTypes(c.path, version)
	if err != nil {
		return nil, catalogErr(err)
	}
	out := []TypeRef{}
	for _, s := range []struct {
		kind    Kind
		section string
	}{{KindDataSource, iacfacts.SectionData}, {KindEphemeral, iacfacts.SectionEphemeral}, {KindResource, iacfacts.SectionResource}} {
		for _, t := range sections[s.section] {
			out = append(out, TypeRef{Kind: s.kind, Type: t})
		}
	}
	return out, nil
}

// DiffCatalog compares version av of catalog a with version bv of catalog b, which may be the same catalog. The two
// must be built for one provider. The provider's own configuration schema is not compared.
func DiffCatalog(a *Catalog, av string, b *Catalog, bv string) (*CatalogDiff, error) {
	if !iacfacts.SameProviderSource(a.m.Source, b.m.Source) {
		return nil, fmt.Errorf("iac: the catalogs are built for two providers, %s and %s", a.m.Source, b.m.Source)
	}
	before, err := a.Types(av)
	if err != nil {
		return nil, err
	}
	after, err := b.Types(bv)
	if err != nil {
		return nil, err
	}
	d := &CatalogDiff{
		Source:     a.m.Source,
		From:       DiffSide{Catalog: a.name(), Version: av, ReplacementFacts: a.m.Replacement},
		To:         DiffSide{Catalog: b.name(), Version: bv, ReplacementFacts: b.m.Replacement},
		TypesAdded: []TypeRef{}, TypesRemoved: []TypeRef{}, Unread: []UnreadType{}, Attributes: []CatalogAttributeChange{},
	}
	in := map[TypeRef]bool{}
	for _, t := range after {
		in[t] = true
	}
	for _, t := range before {
		if !in[t] {
			d.TypesRemoved = append(d.TypesRemoved, t)
			continue
		}
		delete(in, t)
		if err := d.diffType(a, b, t); err != nil {
			return nil, err
		}
	}
	for _, t := range after {
		if in[t] {
			d.TypesAdded = append(d.TypesAdded, t)
		}
	}
	return d, nil
}

func (d *CatalogDiff) diffType(a, b *Catalog, t TypeRef) error {
	var sides [2]*Contract
	for i, s := range []struct {
		c             *Catalog
		version, name string
	}{{a, d.From.Version, "from"}, {b, d.To.Version, "to"}} {
		ct, err := s.c.KindContract(s.c.m.Source, s.version, t.Kind, t.Type)
		var ce *CatalogError
		if errors.As(err, &ce) && ce.Scope == iacfacts.ScopeAnswer {
			d.Unread = append(d.Unread, UnreadType{Kind: t.Kind, Type: t.Type, Side: s.name, Code: ce.Code})
			return nil
		}
		if err != nil {
			return err
		}
		sides[i] = ct
	}
	old := map[string]*ContractAttr{}
	for i := range sides[0].Attributes {
		old[sides[0].Attributes[i].Path] = &sides[0].Attributes[i]
	}
	paths := []string{}
	cur := map[string]*ContractAttr{}
	for i := range sides[1].Attributes {
		cur[sides[1].Attributes[i].Path] = &sides[1].Attributes[i]
		paths = append(paths, sides[1].Attributes[i].Path)
	}
	for p := range old {
		if cur[p] == nil {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range slices.Compact(paths) {
		r := catalogAttributeChange(old[p], cur[p], a.m.Replacement, b.m.Replacement)
		if len(r.Changes) > 0 {
			r.Kind, r.Type, r.Path = t.Kind, t.Type, p
			d.Attributes = append(d.Attributes, r)
		}
	}
	return nil
}

// catalogAttributeChange compares one path. A nil side lacks the attribute.
func catalogAttributeChange(a, b *ContractAttr, factsA, factsB string) CatalogAttributeChange {
	var r CatalogAttributeChange
	if a != nil {
		r.ReplacementFrom = replacementClass(a, factsA)
	}
	if b == nil {
		r.Changes = []string{ChangeRemoved}
		return r
	}
	r.ReplacementTo = replacementClass(b, factsB)
	if a == nil {
		r.Changes = append(r.Changes, ChangeAdded)
	}
	for _, rule := range catalogFieldRules {
		if rule.change == nil || a == nil && !rule.added {
			continue
		}
		if c := rule.change(a, b, &r); c != "" {
			r.Changes = append(r.Changes, c)
		}
	}
	return r
}

// requiredness is "yes", "no" or "unknown": an entry that is not a block and states none of required, optional and
// computed states nothing.
func requiredness(a *ContractAttr) string {
	switch {
	case a.Required:
		return "yes"
	case !a.Block && !a.Optional && !a.Computed:
		return "unknown"
	}
	return "no"
}

func replacementClass(a *ContractAttr, facts string) string {
	if facts == iacfacts.ReplacementAbsent || a.Replacement == nil {
		return "unknown"
	}
	return a.Replacement.Class
}
