package view

import (
	"bytes"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/pathrules"
)

// reasonAbsent is the reason of a path the tree does not hold.
const reasonAbsent = "target-not-in-tree"

// missing states that the tree was read at target and holds nothing there.
// GateMissingLinks may take it back.
func (l *Link) missing(target string) {
	l.Status, l.Reason, l.Target = "missing", reasonAbsent, &LinkEnd{Path: target}
}

// missingIfAbsent states a missing target where a lookup of it found no file.
func (l *Link) missingIfAbsent(byPath map[string][]FileResult, target string) {
	if l.Reason == reasonAbsent && len(byPath[target]) == 0 {
		l.missing(target)
	}
}

// GateMissingLinks takes back, in place, each missing status that something
// else may explain: the path is in the tree after all, a .gitignore rule
// matches or may match it, or it is under or above a submodule. An ignore or
// submodule file that was not read takes back every status below it.
func GateMissingLinks(links []Link, files []FileResult) []Link {
	var targets []string
	for _, l := range links {
		// A missing anchor or name is in a file that was read, so no path rule explains it.
		if l.Status == "missing" && l.Reason != reasonNoAnchor && l.Reason != reasonNoTemplate && l.Reason != reasonNoDefinition && l.Reason != reasonNoName && l.Reason != reasonNoPort {
			targets = append(targets, l.Target.Path)
		}
	}
	if len(targets) == 0 {
		return links
	}
	tree := ignoreFS{dirs: map[string][]fs.DirEntry{".": nil}, files: map[string][]byte{}}
	held := map[string]bool{}
	var modules, unreadModules []string
	for _, file := range files {
		for name := file.Path; name != "." && !held[name]; name = path.Dir(name) {
			held[name] = true
		}
		if !fs.ValidPath(file.Path) || file.Path == "." {
			continue
		}
		unread := file.Err != "" || file.Src == nil
		tree.add(file.Path)
		switch path.Base(file.Path) {
		case ".gitignore":
			if !unread {
				tree.files[file.Path] = file.Src
			}
		case ".gitmodules":
			if unread {
				unreadModules = append(unreadModules, path.Dir(file.Path))
			}
			modules = append(modules, submodulePaths(path.Dir(file.Path), file.Src)...)
		}
	}
	open := map[string]string{}
	for _, answer := range pathrules.MatchIgnored(tree, targets...).Paths {
		switch {
		case answer.Status == pathrules.StatusNotIgnored:
		case answer.Reason == "unreadable" || answer.Reason == "too-large":
			open[answer.Path] = "unreadable"
		default:
			open[answer.Path] = reasonAbsent
		}
	}
	for i := range links {
		l := &links[i]
		if l.Status != "missing" || l.Reason == reasonNoAnchor || l.Reason == reasonNoTemplate || l.Reason == reasonNoDefinition || l.Reason == reasonNoName || l.Reason == reasonNoPort {
			continue
		}
		target := l.Target.Path
		reason := open[target]
		if held[target] {
			reason = reasonAbsent
		}
		for _, dir := range modules {
			if within(target, dir) || within(dir, target) {
				reason = reasonAbsent
			}
		}
		for _, dir := range unreadModules {
			if within(target, dir) {
				reason = "unreadable"
			}
		}
		if reason != "" {
			l.Status, l.Reason, l.Target = "unknown", reason, nil
		}
	}
	return links
}

// within reports that name is dir or lies under it.
func within(name, dir string) bool {
	return dir == "." || name == dir || strings.HasPrefix(name, dir+"/")
}

// submodulePaths reads the path lines of a .gitmodules file in dir.
func submodulePaths(dir string, src []byte) []string {
	var out []string
	for line := range strings.SplitSeq(string(src), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), "path") {
			out = append(out, path.Join(dir, strings.Trim(strings.TrimSpace(value), `"`)))
		}
	}
	return out
}

// ignoreFS is the tree listing with the ignore files that were read. Opening
// an unread one fails, which makes its answers unknown.
type ignoreFS struct {
	dirs  map[string][]fs.DirEntry
	files map[string][]byte
}

// add lists name and the directories above it.
func (f ignoreFS) add(name string) {
	var mode fs.FileMode
	for name != "." {
		dir := path.Dir(name)
		_, listed := f.dirs[dir]
		f.dirs[dir] = append(f.dirs[dir], listedEntry{path.Base(name), mode})
		if listed {
			return
		}
		name, mode = dir, fs.ModeDir
	}
}

func (f ignoreFS) ReadDir(name string) ([]fs.DirEntry, error) {
	entries, ok := f.dirs[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return entries, nil
}

func (f ignoreFS) Open(name string) (fs.File, error) {
	src, ok := f.files[name]
	if !ok {
		return nil, fs.ErrPermission
	}
	return listedFile{bytes.NewReader(src)}, nil
}

type listedEntry struct {
	name string
	mode fs.FileMode
}

func (e listedEntry) Name() string             { return e.name }
func (e listedEntry) IsDir() bool              { return e.mode.IsDir() }
func (e listedEntry) Type() fs.FileMode        { return e.mode }
func (listedEntry) Info() (fs.FileInfo, error) { return nil, fs.ErrInvalid }

type listedFile struct{ io.Reader }

func (listedFile) Stat() (fs.FileInfo, error) { return nil, fs.ErrInvalid }
func (listedFile) Close() error               { return nil }

// siteRoots lists the directories that a static site generator builds from.
func siteRoots(byPath map[string][]FileResult, dirs map[string]bool) []string {
	var roots []string
	for name := range byPath {
		dir, base := path.Dir(name), path.Base(name)
		switch {
		case base == "mkdocs.yml" || base == "mkdocs.yaml" || base == "_config.yml" ||
			base == "hugo.toml" || base == "hugo.yaml" || strings.HasPrefix(base, "docusaurus.config."),
			base == "config.toml" && dirs[path.Join(dir, "content")]:
			roots = append(roots, dir)
		}
	}
	for dir := range dirs {
		if path.Base(dir) == ".vitepress" {
			roots = append(roots, path.Dir(dir))
		}
	}
	return roots
}

// NewlyMissing returns the missing links of new that old does not have, in
// the order of new. Links are matched by family, edge, source and target,
// never by line, and each old link matches one new link.
func NewlyMissing(old, new []Link) []Link {
	type reference struct {
		family, edge string
		from, target LinkEnd
	}
	had := map[reference]int{}
	for _, l := range old {
		if l.Status == "missing" {
			had[reference{l.Family, l.Edge, l.From, *l.Target}]++
		}
	}
	out := []Link{}
	for _, l := range new {
		if l.Status != "missing" {
			continue
		}
		key := reference{l.Family, l.Edge, l.From, *l.Target}
		if had[key] > 0 {
			had[key]--
			continue
		}
		out = append(out, l)
	}
	return out
}
