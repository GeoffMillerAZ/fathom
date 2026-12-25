package view

import (
	"cmp"
	"encoding/json"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	manifestFamily = "manifest"
	// manifestMatchLimit bounds the files one exports pattern may name.
	manifestMatchLimit = 256

	reasonPackageName = "package-name"
	reasonBuiltOutput = "built-output"
	reasonNoMatch     = "pattern-matches-nothing"
)

// outputFolders are the usual names of the folder a build writes.
var outputFolders = map[string]bool{
	"build": true, "cjs": true, "dist": true, "es": true, "esm": true,
	"lib": true, "out": true, "output": true, ".output": true, "types": true, "umd": true,
}

func isTSConfigName(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(base, "tsconfig") && strings.HasSuffix(base, ".json")
}

// manifestTree is what the joiner looks paths up in.
type manifestTree struct {
	byPath map[string][]FileResult
	// dirs holds each folder that has a file below it.
	dirs map[string]bool
	// files and packages are sorted: every file, and each folder with a
	// package.json outside node_modules.
	files, packages []string
	// scripted holds each folder whose package.json has scripts.
	scripted map[string]bool
}

// manifestPathLinks links each tsconfig*.json and package.json to the files it
// names by path. A path resolves from the folder of the file that writes it.
func manifestPathLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	tree := manifestTree{byPath: byPath, dirs: map[string]bool{}, scripted: map[string]bool{}}
	docs, reasons := map[string]*jsonNode{}, map[string]string{}
	var manifests []FileResult
	for _, file := range files {
		for dir := path.Dir(file.Path); dir != "." && !tree.dirs[dir]; dir = path.Dir(dir) {
			tree.dirs[dir] = true
		}
		// A skipped folder is listed as a path of its own.
		if file.Err != lang.SkipFolder {
			tree.files = append(tree.files, file.Path)
		}
		pkg := path.Base(file.Path) == "package.json"
		if !pkg && !isTSConfigName(file.Path) {
			continue
		}
		manifests = append(manifests, file)
		if pkg && !slices.Contains(strings.Split(file.Path, "/"), "node_modules") {
			tree.packages = append(tree.packages, path.Dir(file.Path))
		}
		if file.Src == nil {
			continue
		}
		// npm reads strict JSON, and tsc takes comments and trailing commas.
		var doc *jsonNode
		reason := "parse-error"
		if !pkg || json.Valid(file.Src) {
			doc, reason = positionedJSON(file.Src)
		}
		if doc == nil || doc.keys == nil {
			if reason == "duplicate-key" {
				reasons[file.Path] = "ambiguous"
			}
			continue
		}
		docs[file.Path] = doc
		if pkg && len(jsonNames(jsonAt(doc, "scripts"))) > 0 {
			tree.scripted[path.Dir(file.Path)] = true
		}
	}
	slices.Sort(tree.files)
	slices.Sort(tree.packages)
	for _, file := range manifests {
		w := manifestWalk{tree: &tree, file: file.Path, dir: path.Dir(file.Path)}
		doc := docs[file.Path]
		switch {
		case file.Src == nil:
			if file.Err != "" {
				w.add("names", "", 1, "unknown", "unreadable", "")
			}
		case doc == nil:
			w.add("names", "", 1, "unknown", cmp.Or(reasons[file.Path], "parse-error"), "")
		case path.Base(file.Path) == "package.json":
			w.packageJSON(doc)
		default:
			w.tsconfig(doc)
		}
		out = append(out, w.out...)
	}
	return out
}

type manifestWalk struct {
	tree      *manifestTree
	file, dir string
	out       []Link
}

func (w *manifestWalk) add(edge, key string, line int, status, reason, target string) {
	l := Link{
		Family: manifestFamily, Edge: edge, From: LinkEnd{Path: w.file, Key: key},
		Strategy: "repo-path", Line: line, Status: status, Reason: reason,
	}
	switch status {
	case "linked":
		l.To = &LinkEnd{Path: target}
	case "missing":
		l.missing(target)
	}
	w.out = append(w.out, l)
}

// resolve is the tree path of a written path, or the reason it has none.
func (w *manifestWalk) resolve(written string) (string, string) {
	written = strings.ReplaceAll(written, `\`, "/")
	switch {
	case strings.Contains(written, "${") || strings.Contains(written, "{{") || strings.Contains(written, "<%"):
		return "", "needs-render"
	case strings.HasPrefix(written, "/"):
		return "", "outside-tree"
	}
	target := path.Join(w.dir, written)
	if !fs.ValidPath(target) {
		return "", "outside-tree"
	}
	return target, ""
}

// blocked is why the tree cannot say that name is absent, or empty.
func (t *manifestTree) blocked(name string) string {
	for dir := name; dir != "."; dir = path.Dir(dir) {
		for _, file := range t.byPath[dir] {
			if file.Err == lang.SkipFolder {
				return lang.SkipFolder
			}
		}
	}
	if unreadableLinkParent(t.byPath, name) {
		return "unreadable"
	}
	return ""
}

// found adds the row for the first candidate that is a file, and reports
// whether it added one.
func (w *manifestWalk) found(edge, key string, line int, candidates ...string) bool {
	for _, name := range candidates {
		matches := w.tree.byPath[name]
		switch {
		case len(matches) == 0 || w.tree.dirs[name]:
			continue
		case len(matches) > 1:
			w.add(edge, key, line, "unknown", "ambiguous", "")
		case matches[0].Err == lang.SkipFolder:
			w.add(edge, key, line, "unknown", lang.SkipFolder, "")
		case matches[0].Err == "unreadable":
			w.add(edge, key, line, "unknown", "unreadable", "")
		default:
			w.add(edge, key, line, "linked", "", name)
		}
		return true
	}
	return false
}

// absent adds the row of a path that no candidate holds.
func (w *manifestWalk) absent(edge, key string, line int, target string) {
	switch reason := w.tree.blocked(target); {
	// tsc and npm take a "*" here as text, which a script may replace.
	case strings.Contains(target, "*"):
		w.add(edge, key, line, "unknown", "bad-pattern", "")
	case reason != "":
		w.add(edge, key, line, "unknown", reason, "")
	case w.tree.dirs[target]:
		w.add(edge, key, line, "unknown", "directory-target", "")
	default:
		w.add(edge, key, line, "missing", "", target)
	}
}

// built reports that target lies in an output folder the tree holds nothing
// of, and that a script here or above may write it.
func (w *manifestWalk) built(target string) bool {
	scripted := false
	for dir := w.dir; ; dir = path.Dir(dir) {
		scripted = scripted || w.tree.scripted[dir]
		if dir == "." {
			break
		}
	}
	if !scripted {
		return false
	}
	parts := strings.Split(target, "/")
	for i, part := range parts[:len(parts)-1] {
		if outputFolders[part] && !w.tree.dirs[strings.Join(parts[:i+1], "/")] {
			return true
		}
	}
	return false
}

func (w *manifestWalk) tsconfig(doc *jsonNode) {
	extends := []*jsonNode{jsonAt(doc, "extends")}
	if items := jsonItems(extends[0]); items != nil {
		extends = items
	}
	for _, n := range extends {
		written := strings.ReplaceAll(jsonText(n), `\`, "/")
		if written == "" {
			continue
		}
		if !strings.HasPrefix(written, "./") && !strings.HasPrefix(written, "../") && !strings.HasPrefix(written, "/") && !strings.HasPrefix(written, "${") {
			w.add("extends", "extends", n.line, "unknown", reasonPackageName, "")
			continue
		}
		target, reason := w.resolve(written)
		if reason != "" {
			w.add("extends", "extends", n.line, "unknown", reason, "")
			continue
		}
		candidates := []string{target}
		if !strings.HasSuffix(target, ".json") {
			candidates = append(candidates, target+".json")
		}
		if !w.found("extends", "extends", n.line, candidates...) {
			w.absent("extends", "extends", n.line, candidates[len(candidates)-1])
		}
	}
	for _, n := range jsonItems(jsonAt(doc, "files")) {
		w.path("files", "files", n, nil)
	}
	for _, n := range jsonItems(jsonAt(doc, "references")) {
		ref := jsonAt(n, "path")
		if jsonText(ref) == "" {
			continue
		}
		target, reason := w.resolve(jsonText(ref))
		if reason != "" {
			w.add("references", "references.path", ref.line, "unknown", reason, "")
			continue
		}
		if !strings.HasSuffix(target, ".json") {
			target = path.Join(target, "tsconfig.json")
		}
		if !w.found("references", "references.path", ref.line, target) {
			w.absent("references", "references.path", ref.line, target)
		}
	}
}

// path adds the row of one written file path. suffixes gives the other names
// that the reader of the field tries.
func (w *manifestWalk) path(edge, key string, n *jsonNode, suffixes []string) {
	if jsonText(n) == "" {
		return
	}
	target, reason := w.resolve(jsonText(n))
	if reason != "" {
		w.add(edge, key, n.line, "unknown", reason, "")
		return
	}
	candidates := []string{target}
	for _, suffix := range suffixes {
		if strings.HasPrefix(suffix, "/") {
			candidates = append(candidates, path.Join(target, suffix))
		} else {
			candidates = append(candidates, target+suffix)
		}
	}
	if edge == "types" {
		// The compiler reads the declarations beside a script before the script.
		ext := path.Ext(target)
		var swapped []string
		for _, name := range scriptTypes[ext] {
			swapped = append(swapped, strings.TrimSuffix(target, ext)+name)
		}
		candidates = append(swapped, candidates...)
	}
	switch {
	case w.found(edge, key, n.line, candidates...):
	case edge != "files" && w.built(target):
		w.add(edge, key, n.line, "unknown", reasonBuiltOutput, "")
	case suffixes != nil && w.tree.dirs[target] && w.tree.blocked(target) == "":
		// The folder is there and holds no index, so the entry is gone.
		w.add(edge, key, n.line, "missing", "", target)
	default:
		w.absent(edge, key, n.line, target)
	}
}

var (
	mainSuffixes  = []string{".js", ".json", ".node", "/index.js", "/index.json", "/index.node"}
	typesSuffixes = []string{".d.ts", ".ts", "/index.d.ts"}
	// scriptTypes gives the extensions the compiler puts in place of a script's.
	scriptTypes = map[string][]string{
		".js": {".ts", ".tsx", ".d.ts"}, ".mjs": {".mts", ".d.mts"}, ".cjs": {".cts", ".d.cts"},
	}
)

func (w *manifestWalk) packageJSON(doc *jsonNode) {
	w.path("main", "main", jsonAt(doc, "main"), mainSuffixes)
	w.path("module", "module", jsonAt(doc, "module"), mainSuffixes)
	w.path("types", "types", jsonAt(doc, "types"), typesSuffixes)
	bin := jsonAt(doc, "bin")
	w.path("bin", "bin", bin, nil)
	for _, name := range jsonNames(bin) {
		w.path("bin", "bin."+name, jsonAt(bin, name), nil)
	}
	w.exports("exports", jsonAt(doc, "exports"), false)
	w.workspaces(jsonAt(doc, "workspaces"))
}

// exports adds a row for each string leaf that starts with "./". Below a list,
// an absent leaf may be passed over for the next one.
func (w *manifestWalk) exports(key string, n *jsonNode, listed bool) {
	if n == nil {
		return
	}
	for _, name := range jsonNames(n) {
		w.exports(key+"."+name, jsonAt(n, name), listed)
	}
	for _, item := range jsonItems(n) {
		w.exports(key, item, true)
	}
	written := jsonText(n)
	if !strings.HasPrefix(written, "./") {
		return
	}
	target, reason := w.resolve(written)
	switch {
	case reason != "":
		w.add("exports", key, n.line, "unknown", reason, "")
	case strings.Count(target, "*") > 1 || strings.HasSuffix(written, "/"):
		w.add("exports", key, n.line, "unknown", "bad-pattern", "")
	case strings.Contains(target, "*"):
		w.pattern(key, n.line, target)
	case w.found("exports", key, n.line, target):
	case w.built(target):
		w.add("exports", key, n.line, "unknown", reasonBuiltOutput, "")
	case listed:
		w.add("exports", key, n.line, "unknown", "fallback", "")
	default:
		w.absent("exports", key, n.line, target)
	}
}

// pattern links an exports target with one "*" to each file it can name. The
// "*" stands for any text, slashes included.
func (w *manifestWalk) pattern(key string, line int, target string) {
	prefix, suffix, _ := strings.Cut(target, "*")
	var matches []string
	at, _ := slices.BinarySearch(w.tree.files, prefix)
	for _, name := range w.tree.files[at:] {
		if !strings.HasPrefix(name, prefix) {
			break
		}
		if len(name) > len(prefix)+len(suffix) && strings.HasSuffix(name, suffix) &&
			!slices.Contains(strings.Split(name[len(prefix):], "/"), "node_modules") {
			matches = append(matches, name)
		}
	}
	switch {
	case len(matches) > manifestMatchLimit:
		w.add("exports", key, line, "unknown", "too-many-matches", "")
	case len(matches) > 0:
		for _, name := range matches {
			w.found("exports", key, line, name)
		}
	case w.built(target):
		w.add("exports", key, line, "unknown", reasonBuiltOutput, "")
	default:
		w.add("exports", key, line, "unknown", reasonNoMatch, "")
	}
}

// workspaces links each package.json that the patterns select. A later "!"
// pattern takes folders away. A literal pattern with no package.json is a
// missing path, and a wildcard that selects nothing is unknown.
func (w *manifestWalk) workspaces(n *jsonNode) {
	if n == nil {
		return
	}
	if packages := jsonAt(n, "packages"); packages != nil {
		n = packages
	}
	selected := map[string]int{} // folder to the line that selected it
	for _, item := range jsonItems(n) {
		written, negated := strings.CutPrefix(jsonText(item), "!")
		if written == "" {
			continue
		}
		pattern, reason := w.resolve(strings.TrimSuffix(written, "/"))
		globs, ok := expandBraces(pattern)
		if reason == "" && (!ok || strings.ContainsAny(pattern, "()")) {
			reason = "bad-pattern"
		}
		if reason != "" {
			w.add("workspaces", "workspaces", item.line, "unknown", reason, "")
			if negated {
				// What it takes away is not known, so no earlier folder is sure.
				for dir, line := range selected {
					w.add("workspaces", "workspaces", line, "unknown", reason, "")
					delete(selected, dir)
				}
			}
			continue
		}
		for _, glob := range globs {
			matched := false
			for _, dir := range w.tree.packages {
				if dir != w.dir && dotsWritten(glob, dir) && matchSegments(strings.Split(glob, "/"), strings.Split(dir, "/")) {
					matched = true
					if negated {
						delete(selected, dir)
					} else {
						selected[dir] = item.line
					}
				}
			}
			switch {
			case matched || negated:
			case strings.ContainsAny(glob, "*?["):
				w.add("workspaces", "workspaces", item.line, "unknown", reasonNoMatch, "")
			case w.tree.blocked(path.Join(glob, "package.json")) != "":
				w.add("workspaces", "workspaces", item.line, "unknown", w.tree.blocked(path.Join(glob, "package.json")), "")
			default:
				w.add("workspaces", "workspaces", item.line, "missing", "", path.Join(glob, "package.json"))
			}
		}
	}
	for dir, line := range selected {
		w.found("workspaces", "workspaces", line, path.Join(dir, "package.json"))
	}
}

// dotsWritten reports that glob writes each dot folder of dir, which no
// wildcard takes.
func dotsWritten(glob, dir string) bool {
	written := strings.Split(glob, "/")
	for part := range strings.SplitSeq(dir, "/") {
		if strings.HasPrefix(part, ".") && part != "." && !slices.Contains(written, part) {
			return false
		}
	}
	return true
}

// jsonAt is the value of key in n, or nil.
func jsonAt(n *jsonNode, key string) *jsonNode {
	if n == nil {
		return nil
	}
	return n.keys[key].value
}

// jsonItems is the items of an array, or nil.
func jsonItems(n *jsonNode) []*jsonNode {
	if n == nil {
		return nil
	}
	return n.items
}

// jsonText is the string value of n, or empty.
func jsonText(n *jsonNode) string {
	if n == nil {
		return ""
	}
	s, _ := n.scalar.(string)
	return s
}

// jsonNames is the sorted keys of an object.
func jsonNames(n *jsonNode) []string {
	if n == nil {
		return nil
	}
	return slices.Sorted(maps.Keys(n.keys))
}
