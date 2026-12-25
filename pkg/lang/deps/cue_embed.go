package deps

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/langlink"
)

// readCUEEmbeds gives one edge for each file the embed attributes of src name,
// as cue expands them. An unknown holds a line and no written text.
func readCUEEmbeds(repo repositoryFS, src []byte, out *result) {
	family, ok := langlink.Lookup("cue")
	if !ok || family.Embeds == nil {
		return
	}
	embeds, reason := family.Embeds(out.Path, src)
	unknown := func(code UnknownCode, line int) {
		out.addUnknown(Unknown{Code: code, Line: line, DecidableBy: []DecidableBy{DecideToolchain}})
	}
	if reason != "" {
		unknown(UnknownParseError, 0)
	}
	for _, e := range embeds {
		written := e.File + e.Glob
		isGlob := e.Glob != ""
		parts := strings.Split(written, "/")
		switch {
		case e.Unread:
			unknown(UnknownUnsupportedConstruct, e.Line)
			continue
		case path.IsAbs(written) || slices.Contains(parts, ".."):
			unknown(UnknownOutsideTree, e.Line)
			continue
		case written == "." || path.Clean(written) != written || isGlob && !cuePattern(written):
			unknown(UnknownUnsupportedConstruct, e.Line)
			continue
		}
		matched := false
		// walk matches parts[i:] under dir. nested says dir is in another module.
		var walk func(dir string, i int, nested bool)
		walk = func(dir string, i int, nested bool) {
			entries, err := fs.ReadDir(repo.view, dir)
			if err != nil {
				matched = true
				unknown(UnknownUnboundedGlob, e.Line)
				return
			}
			for _, entry := range entries {
				name := entry.Name()
				if isGlob {
					// A dot name matches only a pattern element that writes the dot.
					ok, _ := path.Match(parts[i], name)
					if !ok || strings.HasPrefix(name, ".") && !strings.HasPrefix(parts[i], ".") {
						continue
					}
				} else if name != parts[i] {
					continue
				}
				target := path.Join(dir, name)
				switch mode := entry.Type(); {
				case i < len(parts)-1 && mode.IsDir():
					inside := nested || name == "cue.mod"
					if !inside {
						below, _ := fs.ReadDir(repo.view, target)
						inside = slices.ContainsFunc(below, func(d fs.DirEntry) bool { return d.Name() == "cue.mod" })
					}
					walk(target, i+1, inside)
				case i < len(parts)-1 && mode.IsRegular():
				case mode.IsDir() && isGlob:
					matched = true // cue skips a directory a glob matches
				case !mode.IsRegular():
					matched = true
					unknown(UnknownUnsupportedConstruct, e.Line)
				case nested:
					matched = true
					unknown(UnknownOutsideTree, e.Line)
				default:
					matched = true
					if target != out.Path {
						out.addEdge(Edge{Kind: KindEmbed, Raw: written, To: target, Resolution: ResolvedFile, Line: e.Line, Provenance: ProvenanceBuiltin})
					}
				}
			}
		}
		walk(path.Dir(out.Path), 0, false)
		if !matched && !e.AllowEmpty {
			unknown(UnknownMissingConfig, e.Line)
		}
	}
}

// cuePattern reports whether cue and path.Match read the glob alike.
func cuePattern(glob string) bool {
	_, err := path.Match(glob, "")
	return err == nil && !strings.Contains(glob, "**") && !strings.Contains(glob, `\`)
}
