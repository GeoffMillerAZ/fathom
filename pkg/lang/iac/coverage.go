package iac

import (
	"maps"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// FamilyResources is the coverage family of the resources, declarations and attributes a read returns.
const FamilyResources coverage.Family = "resources"

// ResourceCoverage is one file's coverage record for one resource family.
type ResourceCoverage struct {
	Path string `json:"path"`
	coverage.Record
}

// unknownGrounds gives each unknown reason its one ground.
var unknownGrounds = map[UnknownCode]coverage.Code{
	UnknownExpression:      coverage.CodeExpression,
	UnknownSyntax:          coverage.CodeSyntaxError,
	UnknownUnreadInput:     coverage.CodeUnreadInput,
	UnknownUnboundCatalog:  coverage.CodeUnboundCatalog,
	UnknownUnsupportedForm: coverage.CodeUnsupportedForm,
	UnknownReadLimit:       coverage.CodeReadLimit,
}

// ProjectResourceCoverage projects a read's gaps into one record per file its evidence names, sorted by path. A gap
// that names no such file counts against every file. A nil set, or one whose evidence names no file, gives one
// Unvouched record with an empty path.
func ProjectResourceCoverage(set *ResourceSet) []ResourceCoverage {
	files := map[string][]coverage.Code{}
	if set != nil {
		for _, p := range set.Evidence.Read {
			files[p] = nil
		}
		for _, p := range set.Evidence.Unread {
			files[p] = []coverage.Code{coverage.CodeUnreadInput}
		}
	}
	if len(files) == 0 {
		return []ResourceCoverage{resourceRecord("", []coverage.Code{coverage.CodeUnrecognized})}
	}
	add := func(file string, ground coverage.Code) {
		if _, ok := files[file]; ok {
			files[file] = append(files[file], ground)
			return
		}
		for p := range files {
			files[p] = append(files[p], ground)
		}
	}
	syntaxPlaced := false
	for _, u := range set.Evidence.Unknowns {
		ground, ok := unknownGrounds[u.Code]
		if !ok {
			ground = coverage.CodeUnrecognized
		}
		syntaxPlaced = syntaxPlaced || u.Code == UnknownSyntax
		add(u.Span.File, ground)
	}
	class := func(c Class, span Span) {
		if c == ClassUnknown {
			add(span.File, coverage.CodeUnsupportedForm)
		}
	}
	attrs := func(list []Attr) {
		for _, a := range list {
			class(a.Class, a.Span)
		}
	}
	for _, r := range set.Resources {
		attrs(r.Attrs)
		class(r.Multiplicity.Class, r.Multiplicity.Span)
	}
	for _, d := range set.Declarations {
		attrs(d.Attrs)
	}
	// A dropped entry names no file, and a syntax error may have no reason of its own.
	if len(set.Dropped) != 0 {
		add("", coverage.CodeDroppedEntry)
	}
	if set.SyntaxErrors != 0 && !syntaxPlaced {
		add("", coverage.CodeSyntaxError)
	}
	out := make([]ResourceCoverage, 0, len(files))
	for _, p := range slices.Sorted(maps.Keys(files)) {
		out = append(out, resourceRecord(p, files[p]))
	}
	return out
}

func resourceRecord(path string, grounds []coverage.Code) ResourceCoverage {
	r := coverage.Record{Scope: coverage.ScopeFile, Family: FamilyResources, State: coverage.Vouched, Grounds: grounds}
	// The meet of a record with itself holds its state to its grounds and sorts them.
	return ResourceCoverage{Path: path, Record: coverage.MeetCoverage(r, r)}
}
