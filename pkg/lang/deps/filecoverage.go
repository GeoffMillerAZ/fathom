package deps

import (
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// unvouchedKinds holds the ground of each kind that is not vouched, whatever the file holds. The LP2-13 reading
// measured false vouched records for exec: no reader reads a program start. It did not measure the other kinds
// here on enough arcs.
var unvouchedKinds = map[Kind]coverage.Code{
	KindBuildInput: coverage.CodeUnmeasuredReader,
	KindConfigRef:  coverage.CodeUnmeasuredReader,
	KindEmbed:      coverage.CodeUnmeasuredReader,
	KindExec:       coverage.CodeUnsupportedConstruct,
	KindInclude:    coverage.CodeUnmeasuredReader,
}

// ProjectFileCoverage states a file's dependency coverage: one record of file scope per edge kind, in wire value
// order, with the kind as its family. Only import can read vouched: build-input, config-ref, embed and include also
// have the ground unmeasured-reader, and exec has unsupported-construct. A kind the file does not prove complete has
// the codes of the file's unknowns as grounds, with the skip,
// stop, incomplete and syntax error results of a pack reader's engine, and CodeIncomplete when an incomplete file names no unknown.
// Engine grounds are not serialized in FileDeps. Preserve the explicit coverage records when transporting them;
// projecting a decoded FileDeps may lose those grounds. Provisional.
func ProjectFileCoverage(f FileDeps) []coverage.Record {
	grounds := append([]coverage.Code{}, f.engineGrounds...)
	for _, u := range f.Unknowns {
		grounds = append(grounds, coverage.Code(u.Code))
	}
	if !f.Complete && len(grounds) == 0 {
		grounds = []coverage.Code{coverage.CodeIncomplete}
	}
	kinds := []Kind{KindBuildInput, KindConfigRef, KindEmbed, KindExec, KindImport, KindInclude}
	records := make([]coverage.Record, 0, len(kinds))
	for _, kind := range kinds {
		r := coverage.Record{Scope: coverage.ScopeFile, Family: coverage.Family(kind), State: coverage.Vouched}
		if !slices.Contains(f.CompleteKinds, kind) {
			r.Grounds = grounds
		}
		if code, ok := unvouchedKinds[kind]; ok {
			r.Grounds = append(slices.Clone(r.Grounds), code)
		}
		// The meet of a record with itself holds its state to its grounds.
		records = append(records, coverage.MeetCoverage(r, r))
	}
	return records
}

// engineGrounds gives the codes of what an engine read left out.
func engineGrounds(got lang.Result, err error) []coverage.Code {
	var grounds []coverage.Code
	if err != nil {
		grounds = append(grounds, coverage.CodeExtractorError)
	}
	for _, reason := range []string{got.Skipped, got.Stop} {
		if reason != "" {
			grounds = append(grounds, coverage.Code(reason))
		}
	}
	if got.Incomplete {
		grounds = append(grounds, coverage.CodeIncomplete)
	}
	if got.SyntaxErrorCount > 0 {
		grounds = append(grounds, coverage.CodeSyntaxError)
	}
	return grounds
}

// CoverageRows returns a file's coverage rows, one for each record of ProjectFileCoverage. Rows does not hold
// them: a writer appends them after it. Provisional.
func CoverageRows(f FileDeps) []Row {
	rows := []Row{}
	for i, record := range ProjectFileCoverage(f) {
		rows = append(rows, Row{Kind: RowCoverage, Path: f.Path, I: i, Coverage: record})
	}
	return rows
}
