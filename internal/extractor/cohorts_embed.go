package extractor

import (
	"embed"
	"io/fs"
)

// cohortFS embeds the release cohort tables beside the dialect manifests. It is separate from dialectFS because a
// table changes no extraction, so it stays out of EmbeddedDataDigest and the extractor epoch.
//
//go:embed dialects/*/versions.json
var cohortFS embed.FS

// CohortFS holds dialects/<id>/versions.json for each dialect that has a table.
func CohortFS() fs.FS { return cohortFS }
