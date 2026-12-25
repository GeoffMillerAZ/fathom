package deps

import (
	"context"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/tsjsconfig"
)

// readMergedConfig is MergeTSConfig over the reader's tree: each file it reads
// is a configuration input of the source.
func (g *tsjsRead) readMergedConfig(name string, data []byte) tsjsconfig.Config {
	source := g.configSource()
	read := source.Read
	source.Read = func(file string) ([]byte, bool, bool) {
		if file == name {
			return data, true, true
		}
		return read(file)
	}
	return tsjsconfig.Merge(source, name)
}

func (g *tsjsRead) configSource() tsjsconfig.Source {
	return tsjsconfig.Source{
		Read: func(file string) ([]byte, bool, bool) {
			got, found, code := g.metadata(file)
			return got, found, code == ""
		},
		Member: func(from, pkg string) (string, bool) {
			saved := g.sourceManifest
			defer func() { g.sourceManifest = saved }()
			for dir := from; ; dir = path.Dir(dir) {
				p, code := g.manifest(dir)
				if code != "" {
					return "", false
				}
				if p.file != "" || dir == "." {
					g.sourceManifest = p
					break
				}
			}
			dir, ok, code := g.workspaceMemberBase(path.Dir(g.sourceManifest.file), pkg)
			return dir, ok && code == ""
		},
	}
}

// solution holds a solution file to its projects, since one of them governs the
// source. A project that resolves in another way than the solution file's own
// options, or that was not read, stops the file. A project that only maps names
// leaves the names that are not relative unresolved.
func (g *tsjsRead) solution(dir string, references []string, c *tsjsConfig) {
	own := *c
	var jsx *tsjsConfig
	for _, ref := range references {
		name := tsjsJoin(dir, ref)
		if name != "" && !strings.HasSuffix(name, ".json") {
			name = path.Join(name, "tsconfig.json")
		}
		var project tsjsconfig.Config
		var p tsjsConfig
		read := false
		if name != "" {
			if data, exists, code := g.metadata(name); exists && code == "" {
				project = g.readMergedConfig(name, data)
				p, read = tsjsOptions(path.Dir(name), project)
			}
		}
		for _, parent := range project.Unread {
			g.unknown(UnknownConfigExtendsUnread, parent.Name, 0, DecideToolchain, DecideConfigFile)
		}
		if !read || p.unprovable || len(project.Unread) != 0 || project.Solution ||
			p.resolution != own.resolution ||
			(p.module == "commonjs") != (own.module == "commonjs") ||
			!slices.Equal(p.conditions, own.conditions) {
			g.unknown(UnknownUnsupportedConstruct, name, 0, DecideToolchain, DecideConfigFile)
			c.unprovable = true
		}
		c.unprovable = c.unprovable || p.paths != nil || p.base != ""
		// A JSON import is read only when every project reads it.
		c.json = c.json && p.json
		c.automaticJSX = c.automaticJSX || p.automaticJSX
		// A project that states nothing about JSX compiles none.
		if p.jsx != "" || p.jsxSource != "" {
			if jsx != nil && (jsx.jsx != p.jsx || jsx.jsxSource != p.jsxSource) {
				c.jsxMixed = true
			}
			jsx = &p
		}
	}
	if jsx != nil {
		c.jsx, c.jsxSource, c.automaticJSX = jsx.jsx, jsx.jsxSource, jsx.automaticJSX
	}
}

// ConfigParent gives the tree file that the extends entry spec of the
// configuration file from names, as the reader finds it. It is false when the
// tree does not hold that file or the answer is not known. Provisional.
func ConfigParent(ctx context.Context, fsys fs.FS, from, spec string) (string, bool) {
	repo := repositoryFS{view: fsys, tsPackages: &tsjsPackageInventory{}}
	g := tsjsRead{ctx: ctx, repo: repo, out: &result{}}
	return tsjsconfig.Find(g.configSource(), path.Dir(from), spec)
}
