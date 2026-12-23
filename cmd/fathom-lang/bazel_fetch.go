package main

import (
	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// discloseBazelFetches adds what a Starlark file downloads. The bazel reader
// is the tags engine, which has no facts of its own. A generated file is read
// too: it is where many workspaces declare what they download.
func discloseBazelFetches(path string, result *lang.Result, src []byte) {
	if result.Language != "bazel" || result.Skipped != "" && result.Skipped != lang.SkipGenerated {
		return
	}
	facts, unresolved := extractor.ReadBazelFetches(path, src)
	// A skipped file names no dialect. The facts it now carries need one.
	if len(facts)+len(unresolved) > 0 {
		result.Dialect = "bazel"
	}
	for _, f := range facts {
		result.Facts = append(result.Facts, lang.Fact{Key: f.Key, Value: f.Value, Line: f.Line})
	}
	for _, u := range unresolved {
		result.Unresolved = append(result.Unresolved, lang.Unresolved{Edge: u.Edge, Reason: u.Reason, Line: u.Line})
		result.Incomplete = true
	}
}
