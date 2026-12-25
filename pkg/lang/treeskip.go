package lang

import (
	"context"
	"path"
)

// SkipFolder is the reason of a folder a tree read did not walk, and of a
// reference into one. Provisional.
const SkipFolder = "skipped-folder"

type includeIgnoredKey struct{}

// IncludeIgnored returns a context under which tree reads walk the folders
// that git ignores and those a package manager installs into. Provisional.
func IncludeIgnored(ctx context.Context) context.Context {
	return context.WithValue(ctx, includeIgnoredKey{}, true)
}

// SkippedFolders returns the test one tree walk under ctx puts to each folder
// before it lists it. A folder is skipped when a package manager installs into
// it, known by its name, or when ignored says an ignore pattern matches the
// folder itself. The git index is not read, so such a folder is skipped even
// when it holds a tracked file. vendor is left to the patterns: it is often
// committed. Provisional.
func SkippedFolders(ctx context.Context, ignored func(dir string) bool) func(dir string) bool {
	return skippedFolders(ctx, ignored)
}

func skippedFolders(ctx context.Context, ignored func(string) bool) func(string) bool {
	if ctx != nil && ctx.Value(includeIgnoredKey{}) != nil {
		return func(string) bool { return false }
	}
	return func(dir string) bool {
		switch path.Base(dir) {
		case "node_modules", "bower_components", "site-packages", ".terraform":
			return true
		}
		return ignored(dir)
	}
}
