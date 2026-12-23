package view

import (
	"cmp"
	"context"
	"slices"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// PythonParameterDoc is the experimental comparison of the written parameters
// of the functions and methods present in both snapshots of a file. A nil
// Functions means nothing was compared and Unknown says why.
type PythonParameterDoc struct {
	Functions []PythonFunctionChange  `json:"functions"`
	Unknown   []PythonFunctionUnknown `json:"unknown"`
}

// PythonFunctionChange lists the parameter changes of one function, named by
// its class path.
type PythonFunctionChange struct {
	Name       string                  `json:"name"`
	BeforeLine int                     `json:"before_line"`
	AfterLine  int                     `json:"after_line"`
	Changes    []PythonParameterChange `json:"changes"`
}

// PythonParameterChange is one change of one parameter. Positions count
// written parameters from one. AbsorbedBy is the variadic kind that still
// accepts a removed parameter's arguments. Compatible marks a kind change
// that keeps every earlier call form.
type PythonParameterChange struct {
	Change         string `json:"change"`
	Name           string `json:"name"`
	BeforeLine     int    `json:"before_line,omitempty"`
	AfterLine      int    `json:"after_line,omitempty"`
	BeforePosition int    `json:"before_position,omitempty"`
	AfterPosition  int    `json:"after_position,omitempty"`
	BeforeKind     string `json:"before_kind,omitempty"`
	AfterKind      string `json:"after_kind,omitempty"`
	Required       bool   `json:"required,omitempty"`
	AbsorbedBy     string `json:"absorbed_by,omitempty"`
	Compatible     bool   `json:"compatible,omitempty"`
}

// PythonFunctionUnknown is a function, or with no name a whole file, whose
// parameter changes are unknown.
type PythonFunctionUnknown struct {
	Name       string `json:"name,omitempty"`
	BeforeLine int    `json:"before_line,omitempty"`
	AfterLine  int    `json:"after_line,omitempty"`
	Reason     string `json:"reason"`
}

// DiffPythonParameters compares the written parameters of the Python
// functions and methods present on both sides. A function is paired by class
// path and name.
func DiffPythonParameters(ctx context.Context, before, after lang.Result, src Sources) PythonParameterDoc {
	doc := PythonParameterDoc{Unknown: []PythonFunctionUnknown{}}
	unread := func(reason string) PythonParameterDoc {
		doc.Unknown = append(doc.Unknown, PythonFunctionUnknown{Reason: reason})
		return doc
	}
	// An empty snapshot has no dialect and no functions.
	python := func(r lang.Result, b []byte) bool { return r.Dialect == "python" || len(b) == 0 }
	switch {
	case before.Incomplete || after.Incomplete || before.Skipped != "" || after.Skipped != "":
		return unread("partial-input")
	case src.Before == nil || src.After == nil:
		return unread("missing-source")
	case !python(before, src.Before) || !python(after, src.After) || before.Dialect != "python" && after.Dialect != "python":
		return unread("not-python")
	}
	old, reason := extractor.ReadPythonParameters(ctx, src.Before)
	if reason != "" {
		return unread(reason)
	}
	new, reason := extractor.ReadPythonParameters(ctx, src.After)
	if reason != "" {
		return unread(reason)
	}
	doc.Functions = []PythonFunctionChange{}
	byName := map[string]extractor.PythonCallable{}
	for _, f := range new {
		byName[f.Name] = f
	}
	for _, f := range old {
		g, ok := byName[f.Name]
		if !ok {
			continue
		}
		reason := cmp.Or(f.Unknown, g.Unknown)
		if reason == "" && f.Decorator != g.Decorator {
			reason = "decorator-changed"
		}
		if reason != "" {
			doc.Unknown = append(doc.Unknown, PythonFunctionUnknown{Name: f.Name, BeforeLine: f.Line, AfterLine: g.Line, Reason: reason})
		} else if changes := pythonParameterChanges(f.Parameters, g.Parameters); len(changes) != 0 {
			doc.Functions = append(doc.Functions, PythonFunctionChange{Name: f.Name, BeforeLine: f.Line, AfterLine: g.Line, Changes: changes})
		}
	}
	return doc
}

func pythonParameterChanges(old, new []extractor.PythonParameter) []PythonParameterChange {
	positional := func(kind string) bool {
		return kind == extractor.PythonPositional || kind == extractor.PythonPositionalOnly
	}
	at := map[string]int{}
	kinds := map[string]bool{}
	for i, p := range new {
		at[p.Name] = i
		kinds[p.Kind] = true
	}
	args, kwargs := kinds[extractor.PythonVarPositional], kinds[extractor.PythonVarKeyword]
	var out []PythonParameterChange
	seen := map[string]bool{}
	for i, p := range old {
		seen[p.Name] = true
		base := PythonParameterChange{Name: p.Name, BeforeLine: p.Line, BeforePosition: i + 1, BeforeKind: p.Kind}
		j, ok := at[p.Name]
		if !ok {
			base.Change = "removed"
			switch {
			case p.Kind == extractor.PythonKeywordOnly && kwargs:
				base.AbsorbedBy = extractor.PythonVarKeyword
			case p.Kind == extractor.PythonPositionalOnly && args:
				base.AbsorbedBy = extractor.PythonVarPositional
			case p.Kind == extractor.PythonPositional && args && kwargs:
				base.AbsorbedBy = "variadic"
			}
			out = append(out, base)
			continue
		}
		q := new[j]
		base.AfterLine, base.AfterPosition, base.AfterKind = q.Line, j+1, q.Kind
		add := func(change string, compatible bool) {
			c := base
			c.Change, c.Compatible = change, compatible
			out = append(out, c)
		}
		if q.Required() && !p.Required() {
			add("made_required", false)
		}
		if p.Required() && !q.Required() {
			add("made_optional", false)
		}
		if positional(p.Kind) && positional(q.Kind) && i != j {
			add("moved", false)
		}
		if p.Kind != q.Kind {
			breaks := p.Kind == extractor.PythonVarPositional || p.Kind == extractor.PythonVarKeyword ||
				p.Kind == extractor.PythonPositionalOnly && q.Kind == extractor.PythonKeywordOnly ||
				p.Kind == extractor.PythonKeywordOnly && q.Kind == extractor.PythonPositionalOnly ||
				p.Kind == extractor.PythonPositional && (q.Kind == extractor.PythonPositionalOnly || q.Kind == extractor.PythonKeywordOnly) ||
				q.Kind == extractor.PythonVarKeyword && p.Kind != extractor.PythonKeywordOnly && !args ||
				q.Kind == extractor.PythonVarPositional && p.Kind != extractor.PythonPositionalOnly && !kwargs
			add("kind_changed", !breaks)
		}
		if p.Default != "" && q.Default != "" && p.Default != q.Default {
			add("default_changed", false)
		}
		if p.Annotation != q.Annotation {
			add("annotation_changed", false)
		}
	}
	for j, q := range new {
		if !seen[q.Name] {
			out = append(out, PythonParameterChange{Change: "added", Name: q.Name, AfterLine: q.Line, AfterPosition: j + 1, AfterKind: q.Kind, Required: q.Required()})
		}
	}
	slices.SortStableFunc(out, func(a, b PythonParameterChange) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Change, b.Change))
	})
	return out
}
