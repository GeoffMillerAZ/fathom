package deps

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/tsjsconfig"
)

type tsjsRead struct {
	ctx            context.Context
	repo           repositoryFS
	out            *result
	config         tsjsConfig
	sourceManifest tsjsManifest
	localityInputs bool
	implied        bool // the import being resolved is written nowhere
}

type tsjsMode uint8

const (
	tsjsStatic tsjsMode = iota
	tsjsImport
	tsjsRequire
	tsjsRequireCall
)

type tsjsConfig struct {
	resolution, module string
	dir, base          string
	paths              map[string][]string
	conditions         []string // customConditions
	unprovable         bool
	json               bool
	automaticJSX       bool
	jsx                string
	jsxSource          string // jsxImportSource
	jsxMixed           bool   // the projects of a solution name two sources
}

func (g *tsjsRead) unknown(code UnknownCode, raw string, line int, by ...DecidableBy) {
	g.out.addUnknown(Unknown{Code: code, Raw: raw, Line: line, DecidableBy: by})
}

func (g *tsjsRead) edge(kind Kind, raw, to string, resolution Resolution, version string, line int) {
	g.out.addEdge(Edge{Kind: kind, Raw: raw, To: to, Resolution: resolution, Version: version, Line: line, Provenance: ProvenanceBuiltin, Implied: g.implied && kind == KindImport})
}

// A failed higher-priority probe (including a symlink) must never be
// mistaken for absence and followed by a successful lower-priority probe.
func (g *tsjsRead) probe(name string, dir bool) (bool, UnknownCode) {
	if name == "." && dir {
		return true, ""
	}
	if !validTreePath(name) {
		return false, UnknownUnsupportedConstruct
	}
	info, err := g.repo.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, ""
	}
	if err != nil {
		return false, UnknownUnsupportedConstruct
	}
	if dir {
		return info.IsDir(), ""
	}
	return info.Mode().IsRegular(), ""
}

func (g *tsjsRead) metadata(name string) ([]byte, bool, UnknownCode) {
	exists, code := g.probe(name, false)
	if !exists || code != "" {
		return nil, exists, code
	}
	g.edge(KindConfigRef, name, name, ResolvedFile, "", 0)
	data, code := readSource(g.repo, name)
	return data, true, code
}

func (g *tsjsRead) loadConfig() {
	g.config = tsjsConfig{resolution: "node16", module: "node16"}
	for dir := path.Dir(g.out.Path); ; dir = path.Dir(dir) {
		if g.ctx.Err() != nil {
			return
		}
		for _, name := range []string{"tsconfig.json", "jsconfig.json"} {
			file := path.Join(dir, name)
			data, exists, code := g.metadata(file)
			if code != "" {
				g.unknown(code, file, 0, DecideConfigFile)
				g.config.unprovable = true
				return
			}
			if exists {
				g.parseConfig(dir, file, data)
				return
			}
		}
		if dir == "." {
			return
		}
	}
}

func (g *tsjsRead) parseConfig(dir, file string, data []byte) {
	merged := g.readMergedConfig(file, data)
	c, ok := tsjsOptions(dir, merged)
	if !ok {
		g.config.unprovable = true
		g.unknown(UnknownParseError, file, 0, DecideConfigFile)
		return
	}
	if c.unprovable {
		g.unknown(UnknownUnsupportedConstruct, file, 0, DecideToolchain, DecideConfigFile)
	}
	for _, parent := range merged.Unread {
		g.unknown(UnknownConfigExtendsUnread, parent.Name, 0, DecideToolchain, DecideConfigFile)
		c.unprovable = true
	}
	if merged.Solution {
		g.solution(dir, merged.References, &c)
	}
	g.config = c
}

// tsjsOptions reads the merged options of the configuration in dir. It is false
// when an option has a value of the wrong kind. unprovable is set for an option
// that changes resolution in a way this reader does not follow.
func tsjsOptions(dir string, merged tsjsconfig.Config) (tsjsConfig, bool) {
	values := map[string]json.RawMessage{}
	for key, option := range merged.Options {
		values[key] = option.Value
	}
	var opts struct {
		Module, ModuleResolution, BaseURL, JSX, JSXImportSource string
		Paths                                                   map[string][]string
		CustomConditions                                        []string
		ResolveJSONModule                                       *bool
	}
	encoded, err := json.Marshal(values)
	if merged.Broken || err != nil || json.Unmarshal(encoded, &opts) != nil {
		return tsjsConfig{}, false
	}
	c := tsjsConfig{dir: dir, paths: opts.Paths, conditions: opts.CustomConditions, module: strings.ToLower(opts.Module)}
	c.resolution = strings.ToLower(opts.ModuleResolution)
	if c.resolution == "" {
		switch c.module {
		case "node16", "node18", "node20":
			c.resolution = "node16"
		case "nodenext":
			c.resolution = "nodenext"
		case "", "commonjs", "esnext", "preserve", "es2022", "es2020", "es2015", "es6":
			c.resolution = "bundler"
		}
	}
	switch c.resolution {
	case "node", "node10":
		c.resolution = "node10"
	case "node16", "nodenext", "bundler":
	default:
		c.unprovable = true
	}
	if opts.BaseURL != "" {
		c.base = merged.Options["baseurl"].Join(dir, opts.BaseURL)
		c.unprovable = c.unprovable || c.base != "." && !validTreePath(c.base)
	}
	if opts.Paths != nil {
		c.dir = merged.Options["paths"].Dir
		root := c.dir
		if c.base != "" {
			root = c.base
		}
		for _, targets := range c.paths {
			for i, target := range targets {
				if strings.HasPrefix(target, "${configDir}") {
					rel, err := filepath.Rel(root, merged.Options["paths"].Join(dir, target))
					c.unprovable = c.unprovable || err != nil
					targets[i] = "./" + filepath.ToSlash(rel)
				}
			}
		}
	}
	// The compiler's default: on for node20, nodenext and the bundler resolution,
	// which only a stated name or module preserve gives.
	stated := strings.ToLower(opts.ModuleResolution)
	c.json = c.module == "node20" || c.module == "nodenext" || stated == "bundler" ||
		stated == "" && c.module == "preserve" || c.module == "" && c.resolution == "nodenext"
	if opts.ResolveJSONModule != nil {
		c.json = *opts.ResolveJSONModule
	}
	c.automaticJSX = opts.JSX == "react-jsx" || opts.JSX == "react-jsxdev"
	c.jsx, c.jsxSource = opts.JSX, opts.JSXImportSource
	for key, value := range values {
		switch key {
		case "resolvepackagejsonexports", "resolvepackagejsonimports":
			// true is the default under every resolution that is read.
			c.unprovable = c.unprovable || string(value) != "true" && string(value) != "null"
		case "rootdirs", "modulesuffixes", "resolvemoduleimportsatpackagejson", "allowarbitraryextensions",
			"typeroots", "pathsbasepath":
			c.unprovable = true
		case "noresolve", "importhelpers":
			c.unprovable = c.unprovable || string(value) == "true"
		case "types":
			c.unprovable = c.unprovable || !tsjsPackageTypes(value)
		}
	}
	if len(c.paths) > maxPackageEntries {
		c.unprovable = true
	}
	return c, true
}

// A types entry that names a package adds declarations and loads nothing. An
// entry written as a path, or a value that is no list of names, stays unread.
func tsjsPackageTypes(value []byte) bool {
	var names []*string
	if json.Unmarshal(value, &names) != nil {
		return false
	}
	return !slices.ContainsFunc(names, func(name *string) bool {
		return name == nil || *name == "" || strings.HasPrefix(*name, ".") ||
			strings.HasPrefix(*name, "/") || strings.Contains(*name, `\`)
	})
}

// Join confines candidates before they are presented to the repository view.
func tsjsJoin(dir, operand string) string {
	if operand == "" || strings.HasPrefix(operand, "/") || strings.ContainsAny(operand, "\\:%?#") {
		return ""
	}
	// The operand keeps its written grammar; dir is tree data (LX-63).
	name := path.Join(dir, operand)
	if name == "." || validPath(name) || operandChars(operand) && validTreePath(name) {
		return name
	}
	return ""
}

func (c tsjsConfig) requireMode(req tsjsMode, file, packageType string, esm bool) bool {
	switch req {
	case tsjsRequire, tsjsRequireCall:
		return true
	case tsjsImport:
		return false
	}
	switch path.Ext(file) {
	case ".mts", ".mjs":
		return false
	case ".cts", ".cjs":
		return true
	}
	if c.resolution == "bundler" {
		return c.module == "commonjs" || !esm && packageType != "module"
	}
	return packageType != "module"
}
