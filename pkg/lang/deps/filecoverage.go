package deps

import (
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

// ProjectFileCoverage states a file's dependency coverage: one record of file scope per edge kind, in wire value
// order, with the kind as its family. A kind the file proves complete has no ground. Any other kind has the codes of
// the file's unknowns as grounds, with the skip,
// stop, incomplete and syntax error results of a pack reader's engine, and CodeIncomplete when an incomplete file names no unknown. Provisional.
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
		// The meet of a record with itself holds its state to its grounds.
		records = append(records, coverage.MeetCoverage(r, r))
	}
	return records
}

// engineGrounds gives the codes of what an engine read left out. A syntax error adds no unknown of its own, so
// without its code a file could read vouched.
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
