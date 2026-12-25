package change

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// ReplacementForecast is what the resource schema and specification state a changed property
// does to its resource. Provisional.
type ReplacementForecast string

// The forecasts. None of them says a change is safe. Provisional.
const (
	ForecastReplaces   ReplacementForecast = "replaces"
	ForecastMayReplace ReplacementForecast = "may-replace"
	ForecastInPlace    ReplacementForecast = "in-place"
	ForecastUnknown    ReplacementForecast = "unknown"
)

// Replacement is the forecast of one changed property of a CloudFormation
// resource. Resource is the logical id. Field is the field that says so, of
// the schema or, as UpdateType, of the resource specification, and Reason says why a forecast is unknown. Property is empty where the
// resource or the file could not be compared, and Resource and Type are empty
// for a file. A line is 0 where that side has no position. Provisional.
type Replacement struct {
	Class    HazardClass         `json:"class"`
	Path     string              `json:"path"`
	Resource string              `json:"resource"`
	Type     string              `json:"type"`
	Property string              `json:"property"`
	Forecast ReplacementForecast `json:"forecast"`
	Field    string              `json:"field"`
	Reason   string              `json:"reason"`
	OldLine  int                 `json:"old_line"`
	NewLine  int                 `json:"new_line"`
}

// forecastReplacements forecasts each changed property of the CloudFormation
// resources of the modified files. A moved file keeps its bytes, and an added
// or removed resource has no changed property. A nil catalog answers unknown.
func forecastReplacements(in view.ReviewInput, catalog *iac.Catalog) []Replacement {
	f := forecaster{catalog: catalog, contracts: map[string]contractRead{}, out: []Replacement{}}
	for _, file := range in.Files {
		f.file(file.Path, file.Old, file.New)
	}
	slices.SortFunc(f.out, func(a, b Replacement) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Resource, b.Resource), cmp.Compare(a.Type, b.Type),
			cmp.Compare(a.Property, b.Property), cmp.Compare(a.Reason, b.Reason))
	})
	return slices.Compact(f.out)
}

type contractRead struct {
	contract *iac.Contract
	reason   string
}

type forecaster struct {
	catalog   *iac.Catalog
	contracts map[string]contractRead
	out       []Replacement
}

func (f *forecaster) add(r Replacement) {
	r.Class = ReplacementForecasted
	if r.Forecast == "" {
		r.Forecast = ForecastUnknown
	}
	f.out = append(f.out, r)
}

func holdsCloudFormation(r *view.ReviewRead) bool {
	return r.Resources != nil && slices.ContainsFunc(r.Resources.Resources, func(res view.ReviewResource) bool {
		return res.Tool == iac.ToolCloudFormation
	})
}

// file compares one modified file. It parses again only bytes the review's
// reader already parsed within its limits.
func (f *forecaster) file(name string, before, after *view.ReviewRead) {
	if before == nil || after == nil || !holdsCloudFormation(before) && !holdsCloudFormation(after) {
		return
	}
	var sets [2]*iac.ResourceSet
	for i, side := range []*view.ReviewRead{before, after} {
		skipped := side.Result.Skipped
		// The resource reader found these resources in a file no symbol reader takes.
		if skipped == lang.SkipUnclassified && holdsCloudFormation(side) {
			skipped = ""
		}
		if reason := cmp.Or(side.Err, skipped); reason != "" {
			f.add(Replacement{Path: name, Reason: reason})
			return
		}
		set, err := iac.ReadFile(context.Background(), name, side.Source)
		if err != nil {
			f.add(Replacement{Path: name, Reason: "read-failed"})
			return
		}
		sets[i] = set
	}
	changes := iac.DiffResources(sets[0], sets[1], iac.ResourceSources{
		Before: map[string][]byte{name: before.Source}, After: map[string][]byte{name: after.Source}})
	sides := [2]map[string][]iac.Resource{byLogicalID(sets[0]), byLogicalID(sets[1])}
	rows := map[[2]string]bool{}
	for _, c := range changes.Changes {
		if c.Address.Tool != iac.ToolCloudFormation || c.Status == "added" || c.Status == "removed" {
			continue
		}
		id := c.Address.Type + "\x00" + c.Address.Name
		row := Replacement{Path: name, Resource: c.Address.Name, Type: c.Address.Type}
		// An unread or opaque resource has no property to name.
		if len(c.Attrs) == 0 {
			if c.Status == "unknown" && c.Reason != "multiplicity-change-undecided" {
				row.Reason = c.Reason
				f.add(row)
			}
			continue
		}
		groups := map[string][]iac.AttributeChange{}
		for _, a := range c.Attrs {
			groups[topProperty(a.Path)] = append(groups[topProperty(a.Path)], a)
		}
		was, is := spellingsOf(sides[0][id], before.Source), spellingsOf(sides[1][id], after.Source)
		for property, attrs := range groups {
			row := row
			row.Property = property
			row.OldLine = propertyLine(sides[0][id], property)
			row.NewLine = propertyLine(sides[1][id], property)
			row.Forecast, row.Field, row.Reason = f.property(row.Type, property, attrs)
			if row.Forecast != ForecastUnknown && spellingOnly(attrs, was, is) {
				row.Forecast, row.Field, row.Reason = ForecastUnknown, "", "spelling-only"
			}
			rows[[2]string{id, property}] = true
			f.add(row)
		}
	}
	// The change set compares the values at a path as a set, so a list whose
	// order changed has no entry there. It compares an intrinsic by what it
	// reads, so other edits to its text have none either.
	// A property may read its value from a mapping or through a condition, which
	// no comparison of the property's own text sees.
	lookups, lookupReason := !slices.Equal(lookupTables(before), lookupTables(after)), "lookup-table-changed"
	// Without a symbol read the tables are unknown, so a changed file may have
	// changed them.
	if (before.Result.Skipped != "" || after.Result.Skipped != "") && !bytes.Equal(before.Source, after.Source) {
		lookups, lookupReason = true, "lookup-table-unread"
	}
	for id, old := range sides[0] {
		now := sides[1][id]
		if len(old) != 1 || len(now) != 1 {
			continue
		}
		unsaid := func(property, reason string) {
			if rows[[2]string{id, property}] {
				return
			}
			rows[[2]string{id, property}] = true
			f.add(Replacement{Path: name, Resource: now[0].Name, Type: now[0].Type, Property: property,
				Reason: reason, OldLine: propertyLine(old, property), NewLine: propertyLine(now, property)})
		}
		was, is := spellings(old[0], before.Source), spellings(now[0], after.Source)
		for path, values := range was {
			if !slices.Equal(values, is[path]) &&
				slices.Equal(slices.Sorted(slices.Values(values)), slices.Sorted(slices.Values(is[path]))) {
				unsaid(topProperty(path), "order-changed")
			}
		}
		raw, rawNow := written(old[0], before.Source), written(now[0], after.Source)
		for _, a := range now[0].Attrs {
			if lookups && a.Class != iac.ClassLiteral && slices.ContainsFunc(rawNow[a.Path], readsLookup) {
				unsaid(topProperty(a.Path), lookupReason)
			}
			if a.Class != iac.ClassLiteral && !slices.Equal(raw[a.Path], rawNow[a.Path]) {
				unsaid(topProperty(a.Path), "intrinsic-text-changed")
			}
		}
	}
	f.carried(name, sides, rows)
}

// carried adds an unknown row for each property that reads a changed resource.
// A replacement of that resource carries over to an unchanged property, and it
// is not read: the catalog of one source may call it in place where another
// does not. A resource so reached is changed too.
func (f *forecaster) carried(name string, sides [2]map[string][]iac.Resource, rows map[[2]string]bool) {
	changed := map[string]bool{}
	for _, r := range f.out {
		if r.Path == name && r.Resource != "" {
			changed[r.Resource] = true
		}
	}
	// A resource whose type changed is a new one under the same logical id.
	old := map[string]bool{}
	for _, resources := range sides[0] {
		old[resources[0].Name] = true
	}
	for id, resources := range sides[1] {
		if _, ok := sides[0][id]; !ok && old[resources[0].Name] {
			changed[resources[0].Name] = true
		}
	}
	for grew := true; grew; {
		grew = false
		for id, resources := range sides[1] {
			for _, res := range resources {
				for _, a := range res.Attrs {
					if !slices.ContainsFunc(a.Refs, func(ref string) bool {
						target, _, _ := strings.Cut(ref, ".")
						return changed[target]
					}) {
						continue
					}
					property := topProperty(a.Path)
					if rows[[2]string{id, property}] {
						continue
					}
					rows[[2]string{id, property}] = true
					f.add(Replacement{Path: name, Resource: res.Name, Type: res.Type, Property: property,
						Reason: "referenced-replacement-not-read", OldLine: propertyLine(sides[0][id], property),
						NewLine: propertyLine(resources, property)})
					grew = grew || !changed[res.Name]
					changed[res.Name] = true
				}
			}
		}
	}
}

// lookupTables is each mapping and condition of a template with its text,
// sorted. A table with no known end holds the rest of the file.
func lookupTables(r *view.ReviewRead) []string {
	lines := strings.Split(string(r.Source), "\n")
	out := []string{}
	for _, s := range r.Result.Symbols {
		if s.Kind != "CFNMapping" && s.Kind != "CFNCondition" {
			continue
		}
		from, to := max(s.Line-1, 0), len(lines)
		if s.EndLine >= s.Line && s.EndLine <= to {
			to = s.EndLine
		}
		// The end line is where the last value starts. A block or folded value goes on below it.
		indent := func(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }
		for from < to && to < len(lines) && (strings.TrimSpace(lines[to]) == "" || indent(lines[to]) > indent(lines[from])) {
			to++
		}
		out = append(out, s.Kind+" "+s.Name+"\n"+strings.Join(lines[min(from, to):to], "\n"))
	}
	slices.Sort(out)
	return out
}

// readsLookup reports whether a written value reads a mapping or a condition.
func readsLookup(text string) bool {
	return strings.Contains(text, "FindInMap") || strings.Contains(text, "!If") || strings.Contains(text, "Fn::If")
}

func spellingsOf(resources []iac.Resource, src []byte) map[string][]string {
	if len(resources) != 1 {
		return nil
	}
	return spellings(resources[0], src)
}

// spellingOnly reports whether every changed path writes the same booleans in
// another case.
func spellingOnly(attrs []iac.AttributeChange, was, is map[string][]string) bool {
	// A span holds the key and the value, or the value alone.
	boolean := func(x, y string) bool {
		i := strings.LastIndexByte(x, ' ') + 1
		spelled := []string{"true", "True", "TRUE", "false", "False", "FALSE"}
		return len(y) > i && x[:i] == y[:i] && slices.Contains(spelled, x[i:]) && slices.Contains(spelled, y[i:]) &&
			strings.EqualFold(x[i:], y[i:])
	}
	return !slices.ContainsFunc(attrs, func(a iac.AttributeChange) bool {
		before, after := was[a.Path], is[a.Path]
		return len(before) == 0 || !slices.EqualFunc(before, after, boolean)
	})
}

func byLogicalID(set *iac.ResourceSet) map[string][]iac.Resource {
	out := map[string][]iac.Resource{}
	for _, r := range set.Resources {
		if r.Tool == iac.ToolCloudFormation {
			id := r.Type + "\x00" + r.Name
			out[id] = append(out[id], r)
		}
	}
	return out
}

func topProperty(path string) string {
	if i := strings.IndexAny(path, ".["); i >= 0 {
		return path[:i]
	}
	return path
}

func propertyLine(resources []iac.Resource, property string) int {
	line := 0
	for _, r := range resources {
		for _, a := range r.Attrs {
			if topProperty(a.Path) == property && (line == 0 || a.Span.StartLine < line) {
				line = a.Span.StartLine
			}
		}
	}
	return line
}

// spellings is the source text of each value a resource writes, by path, in
// source order, without the layout. It is compared and never printed.
func spellings(r iac.Resource, src []byte) map[string][]string {
	out := written(r, src)
	for _, values := range out {
		for i, value := range values {
			lines := strings.Split(value, "\n")
			for n := range lines {
				lines[n] = strings.TrimSpace(lines[n])
			}
			values[i] = strings.Join(lines, "")
		}
	}
	return out
}

// written is spellings with the layout kept.
func written(r iac.Resource, src []byte) map[string][]string {
	lines := bytes.Split(src, []byte("\n"))
	attrs := slices.Clone(r.Attrs)
	slices.SortStableFunc(attrs, func(a, b iac.Attr) int {
		return cmp.Or(cmp.Compare(a.Span.StartLine, b.Span.StartLine), cmp.Compare(a.Span.StartCol, b.Span.StartCol))
	})
	out := map[string][]string{}
	for _, a := range attrs {
		var text []byte
		for n := a.Span.StartLine; n <= a.Span.EndLine && n >= 1 && n <= len(lines); n++ {
			line := lines[n-1]
			from, to := 0, len(line)
			if n == a.Span.StartLine {
				from = max(0, min(a.Span.StartCol-1, to))
			}
			if n == a.Span.EndLine {
				to = max(from, min(a.Span.EndCol-1, to))
			}
			text = append(append(text, line[from:to]...), '\n')
		}
		out[a.Path] = append(out[a.Path], string(text))
	}
	return out
}

func (f *forecaster) contract(typ string) contractRead {
	if c, ok := f.contracts[typ]; ok {
		return c
	}
	var out contractRead
	versions := f.catalog.Versions()
	switch {
	case len(versions) == 0:
		out.reason = "catalog-unreadable"
	default:
		contract, err := f.catalog.KindContract(f.catalog.Source(), versions[len(versions)-1], iac.KindResource, typ)
		switch {
		case errors.Is(err, iac.ErrNotFound):
			out.reason = "type-not-in-catalog"
		case err != nil:
			out.reason = "catalog-unreadable"
		default:
			out.contract = contract
		}
	}
	f.contracts[typ] = out
	return out
}

// property forecasts one changed property from the changed paths under it.
func (f *forecaster) property(typ, property string, attrs []iac.AttributeChange) (ReplacementForecast, string, string) {
	unknown := func(reason string) (ReplacementForecast, string, string) { return ForecastUnknown, "", reason }
	switch {
	case f.catalog == nil:
		return unknown("no-catalog")
	case f.catalog.ReplacementFacts() == "absent":
		return unknown("replacement-facts-absent")
	case strings.HasPrefix(typ, "AWS::Serverless::"):
		return unknown("transform-type")
	}
	read := f.contract(typ)
	if read.reason != "" {
		return unknown(read.reason)
	}
	for _, a := range attrs {
		if a.Status == "unknown" {
			return unknown(a.Reason)
		}
		notLiteral := func(c iac.Class) bool { return c != iac.ClassLiteral }
		if slices.ContainsFunc(a.Before, notLiteral) || slices.ContainsFunc(a.After, notLiteral) ||
			strings.Contains(a.Path, "Fn::") {
			return unknown("intrinsic")
		}
	}
	top := slices.IndexFunc(read.contract.Attributes, func(c iac.ContractAttr) bool { return c.Path == property })
	if top < 0 {
		return unknown("property-not-in-schema")
	}
	var replaces, may string
	var undecided, below bool
	for _, a := range attrs {
		for _, c := range read.contract.Attributes {
			// The forecast is the property's, so a nested update type that is not
			// Mutable only says it was not decided.
			// "unknown" is such a mark on the property itself too.
			if (c.Path != property || c.UpdateType == "unknown") && c.UpdateType != "" && c.UpdateType != "Mutable" &&
				(within(a.Path, c.Path) || within(c.Path, a.Path)) {
				below = true
			}
			switch {
			case c.Replacement == nil:
			case within(a.Path, c.Path):
				// A provenance ends in the name of the field.
				field := c.Replacement.Provenance[strings.LastIndexByte(c.Replacement.Provenance, ' ')+1:]
				switch c.Replacement.Class {
				case "replace":
					replaces = cmp.Or(replaces, field)
				case "conditional":
					may = cmp.Or(may, field)
				}
				undecided = undecided || c.Replacement.Class == "unknown"
			case within(c.Path, a.Path):
				below = true
			}
		}
	}
	switch {
	case replaces != "":
		return ForecastReplaces, replaces, ""
	// The changed value holds a path that replaces, and whether that path
	// changed is not read.
	case below:
		return unknown("nested-replacement")
	case undecided:
		return unknown("replacement-undecided")
	case may != "":
		return ForecastMayReplace, may, ""
	// In place takes both sources: the specification says so and the schema
	// lists nothing.
	case read.contract.Attributes[top].UpdateType != "Mutable":
		return unknown("one-source-only")
	}
	return ForecastInPlace, "UpdateType", ""
}

// within reports whether path is at or under root.
func within(path, root string) bool {
	rest, ok := strings.CutPrefix(path, root)
	return ok && (rest == "" || rest[0] == '.' || rest[0] == '[')
}
