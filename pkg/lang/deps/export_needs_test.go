package deps

import (
	"context"
	"io/fs"
)

// NeedsUnionFile exposes the union read's header rule to the external tests
// (bar B4) without adding it to the package's API.
func NeedsUnionFile(ctx context.Context, fsys fs.FS, name string) (admitted, ignore bool) {
	f := newGoUnion(ctx, fsys).File(name)
	return f.Admitted, f.Ignore
}
