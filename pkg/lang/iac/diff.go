package iac

import (
	"cmp"
	"context"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"

	"github.com/geoffmilleraz/fathom/internal/iacfacts"
)

// ResourceAddress identifies a source declaration within its module or document.
type ResourceAddress struct {
	Tool  string `json:"tool"`
	Scope string `json:"scope"`
	Mode  string `json:"mode"`
	Type  string `json:"type"`
	Name  string `json:"name"`
}

// AttributeChange records source evidence by attribute path. Before and
// After carry the classes, including repeated occurrences at one path.
type AttributeChange struct {
	Path   string  `json:"path"`
	Status string  `json:"status"`
	Before []Class `json:"before"`
	After  []Class `json:"after"`
	Reason string  `json:"reason,omitempty"`
}

// MultiplicityChange records the written instance kinds and classes. A class
// is empty for a single declaration without a count or condition.
type MultiplicityChange struct {
	Status      string           `json:"status"`
	BeforeKind  MultiplicityKind `json:"before_kind"`
	AfterKind   MultiplicityKind `json:"after_kind"`
	BeforeClass Class            `json:"before_class,omitempty"`
	AfterClass  Class            `json:"after_class,omitempty"`
	Reason      string           `json:"reason,omitempty"`
}

// ResourceChange holds the changes the supplied reads can establish.
type ResourceChange struct {
	Address      ResourceAddress     `json:"address"`
	Status       string              `json:"status"`
	Attrs        []AttributeChange   `json:"attrs"`
	Multiplicity *MultiplicityChange `json:"multiplicity,omitempty"`
	Reason       string              `json:"reason,omitempty"`
}

// ChangeSet compares the declaration addresses in two supplied reads.
// Incomplete reports a read, scope, address or source obstacle. Individual
// attribute changes may still be unknown when their classes are available.
type ChangeSet struct {
	Changes    []ResourceChange `json:"changes"`
	Incomplete bool             `json:"incomplete"`
}

// ResourceSources supplies CloudFormation snapshots keyed by the input paths.
// The complete declaration inventory and value-free evidence of each supplied
// document under comparison must agree with the corresponding read. The
// comparison retains no source bytes.
type ResourceSources struct {
	Before map[string][]byte
	After  map[string][]byte
}

// DiffResources compares resource and attribute facts by source address.
// Each set describes the caller's chosen collection of files. An absence
// requires a complete read of that collection. Input names must be
// repository-relative to establish declaration scope. Resource instances are
// represented by their declarations.
//
// Equal classes leave the value change unknown, including the value of a
// count or condition. A single optional pair of CloudFormation snapshots
// enables the IF-C4 source spelling comparison for documents supplied on
// both sides. Attr.Value is always ignored.
func DiffResources(before, after *ResourceSet, source ...ResourceSources) ChangeSet {
	beforeComplete, afterComplete := completeSet(before), completeSet(after)
	out := ChangeSet{Changes: []ResourceChange{}, Incomplete: !beforeComplete || !afterComplete}
	bases, heads := resourcesByAddress(before), resourcesByAddress(after)
	var oldSource, newSource cloudFormationSnapshots
	if len(source) == 1 {
		oldSource = newCloudFormationSnapshots(source[0].Before, before, bases)
		newSource = newCloudFormationSnapshots(source[0].After, after, heads)
	}
	keys := make(map[ResourceAddress]bool, len(bases)+len(heads))
	for addr := range bases {
		keys[addr] = true
	}
	for addr := range heads {
		keys[addr] = true
	}
	order := slices.SortedFunc(maps.Keys(keys), compareResourceAddresses)
	for _, addr := range order {
		b, h := bases[addr], heads[addr]
		delta := ResourceChange{Address: addr, Attrs: []AttributeChange{}}
		unknownScope := addr
		unknownScope.Scope = ""
		switch {
		case addr.Scope == "":
			delta.Status, delta.Reason = "unknown", "scope-unavailable"
			out.Incomplete = true
		case len(b) > 1 || len(h) > 1:
			delta.Status, delta.Reason = "unknown", "ambiguous-address"
			out.Incomplete = true
		case len(b) == 0 && len(bases[unknownScope]) != 0 || len(h) == 0 && len(heads[unknownScope]) != 0:
			delta.Status, delta.Reason = "unknown", "scope-unavailable"
		case len(b) == 0 && !beforeComplete:
			delta.Status, delta.Reason = "unknown", "before-unread"
		case len(h) == 0 && !afterComplete:
			delta.Status, delta.Reason = "unknown", "after-unread"
		default:
			var spellingChanges map[string]string
			if addr.Tool == ToolCloudFormation {
				spellingChanges, delta.Reason = diffCloudFormationSnapshots(addr.Scope, b, h, &oldSource, &newSource)
			}
			switch {
			case delta.Reason != "":
				delta.Status = "unknown"
				out.Incomplete = true
			case len(b) == 0:
				delta.Status = "added"
			case len(h) == 0:
				delta.Status = "removed"
			default:
				delta.Attrs = diffResourceAttrs(b[0].Attrs, h[0].Attrs, spellingChanges, beforeComplete, afterComplete)
				delta.Multiplicity = diffMultiplicity(b[0].Multiplicity, h[0].Multiplicity)
				delta.Status, delta.Reason = resourceChangeStatus(delta.Attrs, delta.Multiplicity)
			}
		}
		if delta.Status != "" {
			out.Changes = append(out.Changes, delta)
		}
	}
	return out
}

func completeSet(set *ResourceSet) bool {
	return set != nil && set.SyntaxErrors == 0 && len(set.Dropped) == 0 &&
		len(set.Evidence.Read) != 0 && len(set.Evidence.Unread) == 0
}

func resourcesByAddress(set *ResourceSet) map[ResourceAddress][]Resource {
	out := make(map[ResourceAddress][]Resource)
	if set == nil {
		return out
	}
	for _, r := range set.Resources {
		scope := filepath.ToSlash(r.Span.File)
		switch {
		case iacfacts.IsAbsoluteInputPath(r.Span.File) || !fs.ValidPath(scope):
			scope = ""
		case r.Tool == ToolTerraform:
			scope = path.Dir(scope)
		}
		addr := ResourceAddress{Tool: r.Tool, Scope: scope, Mode: r.Mode, Type: r.Type, Name: r.Name}
		out[addr] = append(out[addr], r)
	}
	return out
}

func compareResourceAddresses(a, b ResourceAddress) int {
	return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Scope, b.Scope), cmp.Compare(a.Mode, b.Mode),
		cmp.Compare(a.Type, b.Type), cmp.Compare(a.Name, b.Name))
}

// Addresses group resources by document. Retain the latest read and source
// index to validate each declaration before using its spans.
type cloudFormationSnapshots struct {
	sources map[string][]byte
	facts   map[string]map[ResourceAddress][]Resource
	read    []string
	last    cloudFormationRead
}

type cloudFormationRead struct {
	path   string
	source *iacfacts.CloudFormationSource
}

func newCloudFormationSnapshots(sources map[string][]byte, set *ResourceSet, inventory map[ResourceAddress][]Resource) cloudFormationSnapshots {
	s := cloudFormationSnapshots{sources: sources}
	if set == nil || len(sources) == 0 {
		return s
	}
	s.read = set.Evidence.Read
	s.facts = make(map[string]map[ResourceAddress][]Resource)
	for addr, declarations := range inventory {
		if _, supplied := sources[addr.Scope]; addr.Tool != ToolCloudFormation || !supplied {
			continue
		}
		if s.facts[addr.Scope] == nil {
			s.facts[addr.Scope] = make(map[ResourceAddress][]Resource)
		}
		s.facts[addr.Scope][addr] = declarations
	}
	return s
}

// A nil source with a true match indicates that the caller supplied no snapshot.
func (s *cloudFormationSnapshots) matchingSource(file string) (*iacfacts.CloudFormationSource, bool) {
	src, supplied := s.sources[file]
	if !supplied {
		return nil, true
	}
	if s.last.path != file {
		s.last = cloudFormationRead{path: file}
		if slices.Contains(s.read, file) {
			set, err := ReadFile(context.Background(), file, src)
			if err == nil && completeSet(set) && maps.EqualFunc(resourcesByAddress(set), s.facts[file], sameDeclarations) {
				source := iacfacts.IndexCloudFormationSource(src)
				s.last.source = &source
			}
		}
	}
	return s.last.source, s.last.source != nil
}

func sameDeclarations(before, after []Resource) bool {
	if len(before) != 1 || len(after) != 1 {
		return false
	}
	b, h := before[0], after[0]
	bm, hm := b.Multiplicity, h.Multiplicity
	return b.Span == h.Span && b.Provider == h.Provider &&
		bm.Kind == hm.Kind && bm.Class == hm.Class && bm.Span == hm.Span && slices.Equal(bm.Refs, hm.Refs) &&
		slices.EqualFunc(b.Attrs, h.Attrs, func(a, b Attr) bool {
			return a.Path == b.Path && a.Class == b.Class && a.Span == b.Span && slices.Equal(a.Refs, b.Refs)
		})
}

func diffCloudFormationSnapshots(file string, before, after []Resource, oldSource, newSource *cloudFormationSnapshots) (map[string]string, string) {
	var base, head iacfacts.Resource
	matched := len(before) != 0 && len(after) != 0
	if matched {
		base, head = toFactResource(before[0]), toFactResource(after[0])
		if iacfacts.HasOpaqueCloudFormationProperties(base) || iacfacts.HasOpaqueCloudFormationProperties(head) {
			return nil, "opaque-property"
		}
	}
	oldSpelling, oldMatches := oldSource.matchingSource(file)
	newSpelling, newMatches := newSource.matchingSource(file)
	if !oldMatches || !newMatches {
		return nil, "source-mismatch"
	}
	if !matched || oldSpelling == nil || newSpelling == nil {
		return nil, ""
	}
	changed, _, _ := iacfacts.DiffCloudFormationAttrs(base, head, *oldSpelling, *newSpelling)
	return changed, ""
}

func toFactResource(r Resource) iacfacts.Resource {
	out := iacfacts.Resource{Tool: r.Tool, Mode: r.Mode, Type: r.Type, Name: r.Name, Provider: r.Provider}
	for _, a := range r.Attrs {
		out.Attrs = append(out.Attrs, iacfacts.Attr{Path: a.Path, Class: iacfacts.Class(a.Class), Refs: refs(a.Refs), Span: iacfacts.Span(a.Span)})
	}
	return out
}

func diffResourceAttrs(before, after []Attr, spellingChanges map[string]string, beforeComplete, afterComplete bool) []AttributeChange {
	buckets := make(map[string][2][]Attr)
	for i, side := range [2][]Attr{before, after} {
		for _, a := range side {
			pair := buckets[a.Path]
			pair[i] = append(pair[i], a)
			buckets[a.Path] = pair
		}
	}
	out := []AttributeChange{}
	for _, p := range slices.Sorted(maps.Keys(buckets)) {
		b, h := buckets[p][0], buckets[p][1]
		change := AttributeChange{Path: p, Before: attrClasses(b), After: attrClasses(h)}
		switch {
		case len(b) == 0 && !beforeComplete:
			change.Status, change.Reason = "unknown", "before-unread"
		case len(h) == 0 && !afterComplete:
			change.Status, change.Reason = "unknown", "after-unread"
		case spellingChanges != nil:
			change.Status = spellingChanges[p]
		case len(b) == 0:
			change.Status = "added"
		case len(h) == 0:
			change.Status = "removed"
		case !slices.Equal(change.Before, change.After):
			change.Status = "changed"
		default:
			change.Status, change.Reason = "unknown", "value-not-comparable"
		}
		if change.Status != "" {
			out = append(out, change)
		}
	}
	return out
}

func attrClasses(values []Attr) []Class {
	out := make([]Class, 0, len(values))
	for _, a := range values {
		out = append(out, a.Class)
	}
	slices.Sort(out)
	return out
}

func diffMultiplicity(before, after Multiplicity) *MultiplicityChange {
	if before.Kind == MultiSingle && after.Kind == MultiSingle {
		return nil
	}
	change := &MultiplicityChange{
		BeforeKind: before.Kind, AfterKind: after.Kind, BeforeClass: before.Class, AfterClass: after.Class,
	}
	switch {
	case before.Kind == "" || after.Kind == "":
		change.Status, change.Reason = "unknown", "multiplicity-unavailable"
	case before.Kind != after.Kind || before.Class != after.Class:
		change.Status = "changed"
	default:
		change.Status, change.Reason = "unknown", "value-not-comparable"
	}
	return change
}

func resourceChangeStatus(attrs []AttributeChange, multiplicity *MultiplicityChange) (string, string) {
	if multiplicity != nil && multiplicity.Status == "changed" {
		return "changed", ""
	}
	for _, a := range attrs {
		if a.Status != "unknown" {
			return "changed", ""
		}
	}
	if len(attrs) > 0 {
		return "unknown", "attribute-change-undecided"
	}
	if multiplicity != nil {
		return "unknown", "multiplicity-change-undecided"
	}
	return "", ""
}
