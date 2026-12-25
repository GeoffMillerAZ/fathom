package deps

import (
	"go/ast"
	"io/fs"
	"slices"

	"golang.org/x/mod/module"
)

// goPackageCache keeps what one batch already read of its Go packages. It holds
// reads and parses only, never edges or unknowns. A nil cache keeps nothing.
// The parsed files are shared and must not be changed.
type goPackageCache struct {
	files   map[string]goBuildParse
	listing map[string]goBuildEntries
	found   goLookupCache
}

func newGoPackageCache() *goPackageCache {
	return &goPackageCache{files: map[string]goBuildParse{}, listing: map[string]goBuildEntries{},
		found: goLookupCache{vendors: map[string]map[string]module.Version{}, workspaces: map[string]*goWorkspace{}}}
}

func (c *goPackageCache) parsed(repo repositoryFS, name string) (*ast.File, error, UnknownCode) {
	if c == nil {
		return parseGoPackageFile(repo, name)
	}
	cached, ok := c.files[name]
	if !ok {
		cached.file, cached.err, cached.code = parseGoPackageFile(repo, name)
		c.files[name] = cached
	}
	return cached.file, cached.err, cached.code
}

func (c *goPackageCache) entries(repo repositoryFS, dir string) ([]fs.DirEntry, UnknownCode) {
	if c == nil {
		return packageEntries(repo, dir)
	}
	cached, ok := c.listing[dir]
	if !ok {
		cached.entries, cached.code = packageEntries(repo, dir)
		c.listing[dir] = cached
	}
	return slices.Clone(cached.entries), cached.code
}
