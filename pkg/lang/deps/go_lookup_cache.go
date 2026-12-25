package deps

import (
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// goLookupCache keeps the vendor lists and workspaces one batch already read.
// What it returns is shared and must not be changed. A nil cache keeps nothing.
type goLookupCache struct {
	// The manifest beside a vendor folder checks its list, so the folder is key enough.
	vendors    map[string]map[string]module.Version
	workspaces map[string]*goWorkspace
}

func (c *goPackageCache) lookups() *goLookupCache {
	if c == nil {
		return nil
	}
	return &c.found
}

func (c *goLookupCache) vendorList(g goRead, dir string, manifest *modfile.File) map[string]module.Version {
	if c == nil {
		return g.vendorList(dir, manifest)
	}
	list, ok := c.vendors[dir]
	if !ok {
		list = g.vendorList(dir, manifest)
		c.vendors[dir] = list
	}
	return list
}

func (c *goLookupCache) workspace(g goRead, name string) *goWorkspace {
	if c == nil {
		return g.readWorkspace(name)
	}
	model, ok := c.workspaces[name]
	if !ok {
		model = g.readWorkspace(name)
		c.workspaces[name] = model
	}
	return model
}
