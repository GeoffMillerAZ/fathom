package main

import (
	"maps"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// coverageByPath holds one record per path. Two records of a path meet.
type coverageByPath map[string]iac.ResourceCoverage

func (m coverageByPath) add(c iac.ResourceCoverage) {
	if seen, ok := m[c.Path]; ok {
		c.Record = coverage.MeetCoverage(seen.Record, c.Record)
	}
	m[c.Path] = c
}

// unread records a path that gave no result, so its missing resources are not read as absent.
func (m coverageByPath) unread(path string, scope coverage.Scope, ground coverage.Code) {
	r := coverage.Record{Scope: scope, Family: iac.FamilyResources, State: coverage.Unvouched, Grounds: []coverage.Code{ground}}
	m.add(iac.ResourceCoverage{Path: path, Record: coverage.MeetCoverage(r, r)})
}

// read records one entry. A module's evidence names its files. A file's record takes the path the entry shows.
func (m coverageByPath) read(fr resourceResult, module bool) {
	scope := coverage.ScopeFile
	if module {
		scope = coverage.ScopeUnit
	}
	if fr.Error != "" || fr.Result == nil {
		m.unread(fr.Path, scope, resourceErrorGround(fr.Error))
		return
	}
	for _, c := range iac.ProjectResourceCoverage(fr.Result) {
		// An empty path is a read whose evidence names no file.
		if !module || c.Path == "" {
			c.Path, c.Scope = fr.Path, scope
		}
		m.add(c)
	}
}

func (m coverageByPath) sorted() []iac.ResourceCoverage {
	out := make([]iac.ResourceCoverage, 0, len(m))
	for _, p := range slices.Sorted(maps.Keys(m)) {
		out = append(out, m[p])
	}
	return out
}

// resourceErrorGround reads the ground from an entry's error, which is all the supervised child returns of it.
func resourceErrorGround(text string) coverage.Code {
	switch {
	case text == factsResourceDeadline, strings.HasPrefix(text, "read-deadline:"):
		return coverage.CodeReadDeadline
	case strings.HasPrefix(text, "read-busy:"):
		return coverage.CodeBusy
	case text == factsResourceCanceled, text == factsResourceUnread:
		return coverage.CodeUnreadInput
	case text == factsResourceLimit, strings.HasPrefix(text, iac.ErrLimit.Error()):
		return coverage.CodeReadLimit
	case strings.HasPrefix(text, "iac: no reader for "):
		return coverage.CodeUnclassified
	}
	return coverage.CodeUnrecognized
}

// factsCoverage records every resource row, every path the tree read skipped and every file factsResources passes
// over. A skipped path that has a row was read by the resource reader, so its row speaks for it. unread names the
// files that hold a manifest no resource reader takes.
func factsCoverage(files []view.FileResult, skipped []linkSkip, rows []resourceResult, unread []string) []iac.ResourceCoverage {
	out := coverageByPath{}
	for _, row := range rows {
		out.read(row, false)
	}
	gap := func(path string, scope coverage.Scope, reason string) {
		if _, ok := out[path]; !ok {
			out.unread(path, scope, skipGround(reason))
		}
	}
	incomplete := map[string]bool{}
	for _, file := range files {
		incomplete[file.Path] = file.Result.Incomplete
		if file.Result.Skipped != "" && maybeResourcePath(file.Path) {
			gap(file.Path, coverage.ScopeFile, file.Result.Skipped)
		}
	}
	for _, skip := range skipped {
		reason := skip.Reason
		if incomplete[skip.Path] && reason == "unreadable" {
			reason = string(coverage.CodeIncomplete)
		}
		switch {
		case reason == "vcs-metadata":
		case skip.Subtree:
			gap(skip.Path, coverage.ScopeTree, reason)
		// A path that is not a regular file may stand for a directory, whatever its name.
		case reason == "not-regular" || maybeResourcePath(skip.Path):
			gap(skip.Path, coverage.ScopeFile, reason)
		}
	}
	for _, name := range unread {
		gap(name, coverage.ScopeFile, string(coverage.CodeUnclassified))
	}
	return out.sorted()
}

// skipGround gives a tree read's skip reason its ground. A reason spelled as a ground keeps it.
func skipGround(reason string) coverage.Code {
	switch {
	case slices.Contains(coverage.Codes(), coverage.Code(reason)):
		return coverage.Code(reason)
	case strings.HasSuffix(reason, "-limit"):
		return coverage.CodeReadLimit
	}
	return coverage.CodeUnrecognized
}
