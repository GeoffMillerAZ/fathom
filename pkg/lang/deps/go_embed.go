package deps

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/module"
)

const maxEmbedDepth = 64

// resolveEmbed reads one //go:embed operand. A plain file name is one edge. A
// glob or a directory is one edge per file it embeds.
func (g goRead) resolveEmbed(dir, raw string, line int) {
	name, all := strings.CutPrefix(raw, "all:")
	isGlob := strings.ContainsAny(name, "*?[\\")
	if isGlob {
		if _, err := path.Match(name, ""); err != nil || name == "." || !fs.ValidPath(name) {
			g.unknown(UnknownUnboundedGlob, raw, line, DecideToolchain)
			return
		}
	} else if !validPath(name) || module.CheckFilePath(name) != nil {
		g.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
		return
	}
	if slices.ContainsFunc(strings.Split(name, "/"), refusedEmbedElement) {
		g.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
		return
	}
	if !isGlob {
		target := path.Join(dir, name)
		info, err := g.repo.Stat(target)
		switch {
		case err != nil:
			g.unknown(UnknownMissingConfig, raw, line, DecideObservation)
			return
		case info.IsDir():
		case !info.Mode().IsRegular() || !g.withinPackage(dir, path.Dir(target)):
			g.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
			return
		default:
			g.edge(KindEmbed, raw, target, ResolvedFile, "", line)
			return
		}
	}
	files, code := g.expandGoEmbed(dir, name, all)
	if code != "" {
		g.unknown(code, raw, line, DecideToolchain)
		return
	}
	for _, file := range files {
		g.edge(KindEmbed, raw, file, ResolvedFile, "", line)
	}
}

func refusedEmbedElement(name string) bool {
	switch name {
	case ".git", ".hg", ".svn", ".bzr", "vendor":
		return true
	}
	return false
}

// expandGoEmbed lists the files a glob or directory pattern embeds from the
// package directory dir, as cmd/go's resolveEmbed does. The answer is sorted.
// A code means the list could be wrong, and then there are no files.
func (g goRead) expandGoEmbed(dir, pattern string, all bool) ([]string, UnknownCode) {
	seen := 0
	list := func(name string) ([]fs.DirEntry, UnknownCode) {
		entries, code := g.repo.goPackages.entries(g.repo, name)
		if seen += len(entries); code == UnknownReadLimit || seen > maxPackageEntries {
			return nil, UnknownReadLimit
		}
		if code != "" {
			return nil, UnknownUnboundedGlob
		}
		return entries, ""
	}

	matches := []string{dir}
	parts := strings.Split(pattern, "/")
	for i, part := range parts {
		var next []string
		for _, parent := range matches {
			if !strings.ContainsAny(part, "*?[\\") {
				name := path.Join(parent, part)
				info, err := g.repo.Stat(name)
				switch {
				case errors.Is(err, fs.ErrNotExist):
				case err != nil:
					return nil, UnknownUnboundedGlob
				case i == len(parts)-1 || info.IsDir():
					next = append(next, name)
				}
				continue
			}
			entries, code := list(parent)
			if code != "" {
				return nil, code
			}
			for _, entry := range entries {
				ok, err := path.Match(part, entry.Name())
				switch {
				case err != nil:
					return nil, UnknownUnboundedGlob
				case !ok:
				// A link may name a directory the rest of the pattern is in.
				case i == len(parts)-1 || entry.IsDir() || entry.Type()&fs.ModeSymlink != 0:
					next = append(next, path.Join(parent, entry.Name()))
				}
			}
		}
		matches = next
	}

	var files []string
	var walk func(string, int) UnknownCode
	walk = func(parent string, depth int) UnknownCode {
		if depth > maxEmbedDepth {
			return UnknownReadLimit
		}
		if g.ctx.Err() != nil {
			return UnknownUnboundedGlob
		}
		entries, code := list(parent)
		if code != "" {
			return code
		}
		for _, entry := range entries {
			base := entry.Name()
			name := path.Join(parent, base)
			bad := module.CheckFilePath(base) != nil || base != "vendor" && refusedEmbedElement(base)
			hidden := strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_")
			switch {
			case hidden && (bad || !all), bad && entry.IsDir():
			case bad:
				return UnknownUnboundedGlob
			case entry.IsDir():
				if base == "vendor" {
					return UnknownUnboundedGlob
				}
				_, err := g.repo.Stat(path.Join(name, "go.mod"))
				if err == nil {
					continue
				}
				if !errors.Is(err, fs.ErrNotExist) {
					return UnknownUnboundedGlob
				}
				if code := walk(name, depth+1); code != "" {
					return code
				}
			case !entry.Type().IsRegular():
				return UnknownUnboundedGlob
			default:
				files = append(files, name)
			}
		}
		return ""
	}

	if len(matches) == 0 {
		return nil, UnknownUnboundedGlob
	}
	for _, match := range matches {
		info, err := g.repo.Stat(match)
		if err != nil {
			return nil, UnknownUnboundedGlob
		}
		relative := match
		if dir != "." {
			relative = strings.TrimPrefix(match, dir+"/")
		}
		for _, part := range strings.Split(relative, "/") {
			if refusedEmbedElement(part) || module.CheckFilePath(part) != nil {
				return nil, UnknownUnboundedGlob
			}
		}
		switch {
		case info.IsDir():
			before := len(files)
			if !g.withinPackage(dir, match) {
				return nil, UnknownUnboundedGlob
			}
			if code := walk(match, 0); code != "" {
				return nil, code
			}
			if len(files) == before {
				return nil, UnknownUnboundedGlob
			}
		case !info.Mode().IsRegular() || !g.withinPackage(dir, path.Dir(match)):
			return nil, UnknownUnboundedGlob
		default:
			files = append(files, match)
		}
		if len(files) > maxPackageEntries {
			return nil, UnknownReadLimit
		}
	}
	slices.Sort(files)
	return slices.Compact(files), ""
}
