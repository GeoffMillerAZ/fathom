package cue

import (
	"context"

	"github.com/geoffmilleraz/fathom/internal/extractor/cuelang"
)

// SchemaDiff, SchemaUnread and SchemaChange are the provisional comparison of two CUE schema files or folders.
type (
	SchemaDiff   = cuelang.SchemaDiff
	SchemaUnread = cuelang.SchemaUnread
	SchemaChange = cuelang.SchemaChange
)

// The states of a SchemaDiff.
const (
	SchemaCompared = cuelang.SchemaCompared
	SchemaUnknown  = cuelang.SchemaUnknown
)

// DiffSchema says for each exported definition of before whether data it accepted is still accepted by after.
// A break carries a counterexample. An unchanged definition is safe. Anything else is unknown with its reason.
func DiffSchema(ctx context.Context, before, after []byte) SchemaDiff {
	return cuelang.DiffSchema(ctx, before, after)
}
