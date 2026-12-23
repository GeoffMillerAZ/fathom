package view

import (
	"cmp"
	"context"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// ScriptParameterSide is one snapshot of a JavaScript or TypeScript file. The
// suffix of Path selects the grammar.
type ScriptParameterSide struct {
	Path   string
	Result lang.Result
	Source []byte
}

// IsScriptParameterPath reports a suffix DiffScriptParameters reads.
func IsScriptParameterPath(name string) bool { return scriptFamily(name) != "" }

func scriptFamily(name string) string {
	switch path.Ext(name) {
	case ".ts", ".tsx", ".mts", ".cts":
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	}
	return ""
}

// DiffScriptParameters compares the written parameters of the JavaScript or
// TypeScript functions present on both sides. A function is paired by
// namespace and class path and name. It answers in the shape of the Python
// comparison. Every parameter is positional-only or, for a rest parameter,
// var-positional. A destructured parameter has an empty name.
func DiffScriptParameters(ctx context.Context, before, after ScriptParameterSide) PythonParameterDoc {
	doc := PythonParameterDoc{Unknown: []PythonFunctionUnknown{}}
	unread := func(reason string) PythonParameterDoc {
		doc.Unknown = append(doc.Unknown, PythonFunctionUnknown{Reason: reason})
		return doc
	}
	for _, side := range []ScriptParameterSide{before, after} {
		switch {
		case side.Result.Incomplete || side.Result.Skipped != "":
			return unread("partial-input")
		case side.Source == nil:
			return unread("missing-source")
		case len(side.Source) != 0 && scriptFamily(side.Path) == "":
			return unread("not-script")
		}
	}
	// An empty snapshot has no dialect and no functions.
	if len(before.Source) != 0 && len(after.Source) != 0 && scriptFamily(before.Path) != scriptFamily(after.Path) {
		return unread("dialect-changed")
	}
	var sides [2][]extractor.ScriptCallable
	var computed [2]bool
	for i, side := range []ScriptParameterSide{before, after} {
		if len(side.Source) == 0 {
			continue
		}
		rows, named, reason := extractor.ReadScriptParameters(ctx, side.Path, side.Source)
		if reason != "" {
			return unread(reason)
		}
		sides[i], computed[i] = rows, named
	}
	doc.Functions = []PythonFunctionChange{}
	if computed[0] || computed[1] {
		doc.Unknown = append(doc.Unknown, PythonFunctionUnknown{Reason: extractor.ScriptComputedName})
	}
	byName := map[string]extractor.ScriptCallable{}
	for _, f := range sides[1] {
		byName[f.Name] = f
	}
	scriptConstructors(&doc, sides[0], sides[1])
	for _, f := range sides[0] {
		g, ok := byName[f.Name]
		// Two sides that are both no function have no parameters to compare.
		if !ok || f.Form == g.Form && f.Form != extractor.ScriptFunction {
			continue
		}
		unknown := func(reason string) {
			doc.Unknown = append(doc.Unknown, PythonFunctionUnknown{Name: f.Name, BeforeLine: f.Line, AfterLine: g.Line, Reason: reason})
		}
		reason := cmp.Or(f.Unknown, g.Unknown)
		if reason == "" && f.Static != g.Static {
			reason = "static-changed"
		}
		if reason != "" {
			unknown(reason)
			continue
		}
		changes, unsure := scriptParameterChanges(f.Parameters, g.Parameters)
		if unsure {
			unknown("destructured-parameter")
		}
		if len(changes) != 0 {
			doc.Functions = append(doc.Functions, PythonFunctionChange{Name: f.Name, BeforeLine: f.Line, AfterLine: g.Line, Changes: changes})
		}
	}
	slices.SortStableFunc(doc.Functions, func(a, b PythonFunctionChange) int { return cmp.Compare(a.Name, b.Name) })
	return doc
}

// scriptConstructors compares a constructor written on one side only with an
// empty parameter list. A class that extends another inherits the signature it
// does not write, so that reads unknown.
func scriptConstructors(doc *PythonParameterDoc, before, after []extractor.ScriptCallable) {
	index := func(rows []extractor.ScriptCallable) map[string]extractor.ScriptCallable {
		out := map[string]extractor.ScriptCallable{}
		for _, row := range rows {
			out[row.Name] = row
		}
		return out
	}
	sides := [2]map[string]extractor.ScriptCallable{index(before), index(after)}
	for i, rows := range [2][]extractor.ScriptCallable{before, after} {
		for _, f := range rows {
			class, member := strings.CutSuffix(f.Name, ".constructor")
			if _, both := sides[1-i][f.Name]; both || !member {
				continue
			}
			other, ok := sides[1-i][class]
			own := sides[i][class]
			if !ok || other.Form != extractor.ScriptOpaque {
				continue
			}
			var old, new []extractor.ScriptParameter
			row := PythonFunctionUnknown{Name: f.Name}
			if i == 0 {
				old, row.BeforeLine, row.AfterLine = f.Parameters, f.Line, other.Line
			} else {
				new, row.BeforeLine, row.AfterLine = f.Parameters, other.Line, f.Line
			}
			switch {
			case own.Extends || other.Extends:
				row.Reason = "inherited-constructor"
			case other.Decorated:
				row.Reason = extractor.ScriptParametersDecorator
			default:
				row.Reason = f.Unknown
			}
			if row.Reason != "" {
				doc.Unknown = append(doc.Unknown, row)
			} else if changes, _ := scriptParameterChanges(old, new); len(changes) != 0 {
				doc.Functions = append(doc.Functions, PythonFunctionChange{Name: f.Name, BeforeLine: row.BeforeLine, AfterLine: row.AfterLine, Changes: changes})
			}
		}
	}
}

// restTakes reports that the arguments of p still fit the rest parameter q:
// neither is annotated, or q is an array of p's plain type.
func restTakes(p, q extractor.ScriptParameter) bool {
	switch {
	case p.Annotation == "" || q.Annotation == "":
		return p.Annotation == q.Annotation
	case p.Rest:
		return p.Annotation == q.Annotation
	case strings.ContainsAny(p.Annotation, "|&>"):
		return false
	}
	return q.Annotation == p.Annotation+" [ ]"
}

func scriptParameterKind(p extractor.ScriptParameter) string {
	if p.Rest {
		return extractor.PythonVarPositional
	}
	return extractor.PythonPositionalOnly
}

// scriptParameterChanges pairs named parameters by name and destructured ones
// by position. unsure reports a destructured parameter whose contents may have
// changed.
func scriptParameterChanges(old, new []extractor.ScriptParameter) (out []PythonParameterChange, unsure bool) {
	find := func(list []extractor.ScriptParameter, p extractor.ScriptParameter, i int) int {
		if p.Name == "" {
			if i < len(list) && list[i].Name == "" {
				return i
			}
			return -1
		}
		return slices.IndexFunc(list, func(q extractor.ScriptParameter) bool { return q.Name == p.Name })
	}
	rest := slices.IndexFunc(new, func(p extractor.ScriptParameter) bool { return p.Rest })
	// renamed reports a new name in an old place that every earlier call
	// still fits.
	renamed := func(i int) bool {
		if i >= len(old) || i >= len(new) {
			return false
		}
		p, q := old[i], new[i]
		return p.Name != "" && q.Name != "" && find(new, p, i) < 0 && find(old, q, i) < 0 &&
			p.Rest == q.Rest && p.Annotation == q.Annotation && p.Default == q.Default && (p.Required() || !q.Required())
	}
	seen := make([]bool, len(new))
	for i, p := range old {
		base := PythonParameterChange{Name: p.Name, BeforeLine: p.Line, BeforePosition: i + 1, BeforeKind: scriptParameterKind(p)}
		j := find(new, p, i)
		if j < 0 {
			base.Change, base.Compatible = "removed", renamed(i)
			// The argument in this place still lands in a rest parameter.
			if !base.Compatible && rest >= 0 && i >= rest && restTakes(p, new[rest]) {
				base.AbsorbedBy = extractor.PythonVarPositional
			}
			unsure = unsure || p.Name == ""
			out = append(out, base)
			continue
		}
		seen[j] = true
		q := new[j]
		base.AfterLine, base.AfterPosition, base.AfterKind = q.Line, j+1, scriptParameterKind(q)
		add := func(change string, compatible bool) {
			c := base
			c.Change, c.Compatible = change, compatible
			out = append(out, c)
		}
		unsure = unsure || p.Pattern != q.Pattern
		if q.Required() && !p.Required() {
			add("made_required", false)
		}
		if p.Required() && !q.Required() {
			add("made_optional", false)
		}
		if i != j {
			add("moved", false)
		}
		if p.Rest != q.Rest {
			add("kind_changed", q.Rest && restTakes(p, q))
		}
		// A default that is lost, replaced or newly given to an optional
		// parameter changes what an omitted argument means.
		if p.Default != q.Default && (p.Default != "" && (q.Default != "" || q.Optional || q.Rest) || p.Optional && q.Default != "") {
			add("default_changed", false)
		}
		if p.Annotation != q.Annotation {
			add("annotation_changed", false)
		}
	}
	for j, q := range new {
		if !seen[j] {
			unsure = unsure || q.Name == ""
			out = append(out, PythonParameterChange{Change: "added", Name: q.Name, AfterLine: q.Line, AfterPosition: j + 1,
				AfterKind: scriptParameterKind(q), Required: q.Required(), Compatible: renamed(j)})
		}
	}
	slices.SortStableFunc(out, func(a, b PythonParameterChange) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Change, b.Change))
	})
	return out, unsure
}
