package deps

import (
	"encoding/json"
	"path"
	"strings"
)

// Type resolution prefers a declaration file, and a TypeScript source, over
// the JavaScript beside it. Node still loads the JavaScript, so a value
// import depends on both. A type-only import, and a declaration file's own
// imports, never load it.

func tsjsDeclaration(name string) bool {
	return strings.HasSuffix(name, ".d.json.ts") || strings.HasSuffix(name, ".d.ts") || strings.HasSuffix(name, ".d.mts") || strings.HasSuffix(name, ".d.cts")
}

// runtimeSibling adds the JavaScript a value import loads when type
// resolution chose another file. base is the path the operand names, which
// Node resolves itself. It is empty for an alias, where only the file beside
// a declaration can be derived. A declaration reached through an alias or a
// package with no such file found is unknown: something else loads.
func (g *tsjsRead) runtimeSibling(r tsjsRequest, base, to string) {
	if !g.loadsBeside(r, to) {
		return
	}
	var name string
	var code UnknownCode
	switch {
	case base != "":
		name, code = g.nodeTarget(r, base)
	case tsjsDeclaration(to):
		stem, extension := strings.TrimSuffix(strings.TrimSuffix(to, path.Ext(to)), ".d"), path.Ext(to)
		switch extension {
		case ".mts":
			name, code = g.firstFile(stem + ".mjs")
		case ".cts":
			name, code = g.firstFile(stem + ".cjs")
		default:
			name, code = g.firstFile(stem+".js", stem+".jsx")
		}
	}
	relative := r.raw == "." || r.raw == ".." || strings.HasPrefix(r.raw, "./") || strings.HasPrefix(r.raw, "../")
	if code == "" && name == "" && !relative && tsjsDeclaration(to) {
		code = UnknownUnresolvedAlias
	}
	g.runtimeTarget(r, to, name, code)
}

// runtimeExport is runtimeSibling for a package export, where Node's own
// conditions name the file.
func (g *tsjsRead) runtimeExport(r tsjsRequest, dir string, exports json.RawMessage, sub string, require bool, to string) {
	if !g.loadsBeside(r, to) {
		return
	}
	name, code := g.packageExport(dir, exports, sub, require, true)
	if code == "" && name == "" {
		code = UnknownUnresolvedAlias
	}
	g.runtimeTarget(r, to, name, code)
}

// loadsBeside reports that the import may load another file than to.
// TypeScript compiles its own sources: only a declaration, or an uncompiled
// JavaScript importer, loads something else.
func (g *tsjsRead) loadsBeside(r tsjsRequest, to string) bool {
	return to != "" && !r.typeOnly && !tsjsDeclaration(g.out.Path) && !tsjsDeclaration(r.raw) &&
		(g.out.Dialect == "javascript" || tsjsDeclaration(to))
}

func (g *tsjsRead) runtimeTarget(r tsjsRequest, to, name string, code UnknownCode) {
	if code != "" {
		g.unknown(code, r.raw, r.line, DecideToolchain, DecideConfigFile)
		return
	}
	if name != "" && name != to {
		g.edge(KindImport, r.raw, name, ResolvedFile, "", r.line)
	}
}

func (g *tsjsRead) firstFile(names ...string) (string, UnknownCode) {
	for _, name := range names {
		if ok, code := g.probe(name, false); ok || code != "" {
			return tsjsProbeResult(name, ok, code)
		}
	}
	return "", ""
}

// nodeTarget follows Node's require order for a path: the file, the file
// with an extension, then the directory's main or index. A static import in
// an .mjs file does no search.
func (g *tsjsRead) nodeTarget(r tsjsRequest, base string) (string, UnknownCode) {
	exact := path.Ext(g.out.Path) == ".mjs" && r.mode != tsjsRequire && r.mode != tsjsRequireCall
	if exact {
		return g.firstFile(base)
	}
	if !strings.HasSuffix(base, "/") {
		if name, code := g.firstFile(base, base+".js", base+".json", base+".jsx"); name != "" || code != "" {
			return name, code
		}
	}
	base = strings.TrimSuffix(base, "/")
	if isDir, code := g.probe(base, true); !isDir || code != "" {
		return "", code
	}
	p, code := g.manifest(base)
	if code != "" {
		return "", code
	}
	if main := tsjsJoin(base, p.main); p.main != "" && main != "" && tsjsWithin(base, main) {
		if name, code := g.firstFile(main, main+".js", main+".json", path.Join(main, "index.js")); name != "" || code != "" {
			return name, code
		}
	}
	return g.firstFile(path.Join(base, "index.js"), path.Join(base, "index.json"), path.Join(base, "index.jsx"))
}
