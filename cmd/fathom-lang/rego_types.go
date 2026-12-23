package main

import (
	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// discloseRegoTypes adds the types of input each Rego rule is limited to. A
// fact's entity is the key of the rule at its state fact's line.
func discloseRegoTypes(result *lang.Result, src []byte) {
	if result.Dialect != "rego" || result.Skipped != "" {
		return
	}
	entity := ""
	for _, f := range extractor.ReadRegoTypeTests(src) {
		if f.Key == "rego.type.state" {
			entity = f.Entity
			for _, s := range result.Symbols {
				if s.Line == f.Line && s.Name == f.Entity {
					entity = s.Key
				}
			}
		}
		result.Facts = append(result.Facts, lang.Fact{Entity: entity, Key: f.Key, Value: f.Value, Line: f.Line})
	}
}
