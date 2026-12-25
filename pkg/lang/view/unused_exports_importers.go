package view

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// An unread file is a file that can import a module and is not read as one. It may import a module
// when its bytes hold a text that a specifier of that module holds.

type unreadFile struct {
	dir string
	src []byte
}

// importAlias is one alias of tsconfig paths or of package imports or exports. target is a tree
// path and may hold one star. scope is the directory whose files a configuration alias is for.
type importAlias struct{ key, target, scope string }

var computedCall = regexp.MustCompile(`\b(?:require\.context|import\.meta\.glob(?:Eager)?|require|import)\s*\(`)

var literalArgument = regexp.MustCompile("^\\s*(?:/\\*(?s:.*?)\\*/\\s*)*(?:'[^'\\\\\n]*'|\"[^\"\\\\\n]*\"|`[^`$\\\\]*`)\\s*[),]")

// computedImport holds for bytes that import a name they compute.
func computedImport(src []byte) bool {
	for _, at := range computedCall.FindAllIndex(src, -1) {
		call := src[at[0]:at[1]]
		if bytes.HasPrefix(call, []byte("require.")) || bytes.HasPrefix(call, []byte("import.")) || !literalArgument.Match(src[at[1]:]) {
			return true
		}
	}
	return false
}

// dotSpecifier is a specifier made of . and .. only, which names an index file.
var dotSpecifier = regexp.MustCompile("['\"`](\\.{1,2}(?:/\\.\\.)*)/?['\"`]")

// readBounded reads a file that the tree read did not keep.
func readBounded(fsys fs.FS, name string, limit int64) ([]byte, bool) {
	file, err := fsys.Open(name)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	src, err := io.ReadAll(io.LimitReader(file, limit+1))
	return src, err == nil && int64(len(src)) <= limit && bytes.IndexByte(src, 0) < 0
}

func stringsIn(value any, out []string) []string {
	switch value := value.(type) {
	case string:
		out = append(out, value)
	case []any:
		for _, item := range value {
			out = stringsIn(item, out)
		}
	case map[string]any:
		for _, item := range value {
			out = stringsIn(item, out)
		}
	}
	return out
}

type packageNames struct {
	names   map[string]string // manifest directory to package name
	aliases []importAlias
}

func readPackageNames(manifests map[string][]byte) packageNames {
	out := packageNames{names: map[string]string{}}
	for dir, src := range manifests {
		var doc struct {
			Name             any
			Imports, Exports map[string]any
		}
		// A field of another shape leaves the fields that did decode.
		_ = json.Unmarshal(src, &doc)
		name, _ := doc.Name.(string)
		if name != "" {
			out.names[dir] = name
		}
		add := func(key string, value any) {
			for _, target := range stringsIn(value, nil) {
				out.aliases = append(out.aliases, importAlias{key: key, target: path.Join(dir, target)})
			}
		}
		for key, value := range doc.Imports {
			add(key, value)
		}
		for key, value := range doc.Exports {
			if name != "" && strings.HasPrefix(key, "./") {
				add(name+key[1:], value)
			}
		}
	}
	return out
}

type tsConfig struct {
	Extends         any
	CompilerOptions struct {
		BaseURL *string
		Paths   map[string][]string
	}
}

func tsConfigName(name string) bool {
	base := path.Base(name)
	return path.Ext(base) == ".json" && (strings.HasPrefix(base, "tsconfig") || strings.HasPrefix(base, "jsconfig"))
}

// configAliases gives the paths aliases of the configurations. ok is false when one of them, or a
// file it extends by path, was not read.
func configAliases(fsys fs.FS, configs []string, packages map[string]string, limit int64) (out []importAlias, ok bool) {
	ok = true
	// chain gives the base directory and the paths a file has with what it extends.
	var chain func(name, root string, seen map[string]bool) (base, pathsDir string, paths map[string][]string)
	chain = func(name, root string, seen map[string]bool) (base, pathsDir string, paths map[string][]string) {
		if seen[name] {
			return
		}
		seen[name] = true
		src, read := readBounded(fsys, name, limit)
		var doc tsConfig
		if !read || json.Unmarshal(blankComments(bytes.TrimPrefix(src, []byte("\ufeff")), false), &doc) != nil {
			ok = false
			return
		}
		dir := path.Dir(name)
		for _, from := range stringsIn(doc.Extends, nil) {
			file := ""
			if strings.HasPrefix(from, ".") {
				file = path.Join(dir, from)
			} else {
				for packageDir, packageName := range packages {
					if rest, found := strings.CutPrefix(from, packageName+"/"); found {
						file = path.Join(packageDir, rest)
					}
				}
			}
			// A package that is not in the tree holds no path into it.
			if file == "" {
				continue
			}
			if _, err := fs.Stat(fsys, file); err != nil {
				file += ".json"
			}
			b, d, p := chain(file, root, seen)
			if b != "" {
				base = b
			}
			if p != nil {
				pathsDir, paths = d, p
			}
		}
		if url := doc.CompilerOptions.BaseURL; url != nil {
			base = path.Join(dir, strings.Replace(*url, "${configDir}", path.Join(".", root), 1))
		}
		if doc.CompilerOptions.Paths != nil {
			pathsDir, paths = dir, doc.CompilerOptions.Paths
		}
		return
	}
	for _, name := range configs {
		base, dir, paths := chain(name, path.Dir(name), map[string]bool{})
		scope := path.Dir(name)
		if base != "" {
			dir = base
			out = append(out, importAlias{"*", path.Join(base, "*"), scope})
		}
		for key, targets := range paths {
			for _, target := range targets {
				joined := path.Join(dir, target)
				if rest, found := strings.CutPrefix(target, "${configDir}"); found {
					joined = path.Join(path.Dir(name), rest)
				}
				out = append(out, importAlias{key, joined, scope})
			}
		}
	}
	return out, ok
}

// aliased gives the modules a specifier of a file names through an alias. covered says an alias
// with a fixed part matches the specifier.
func aliased(modules map[string]*esModule, aliases []importAlias, from, spec string) (targets []string, covered bool) {
	for _, alias := range aliases {
		if alias.scope != "" && alias.scope != "." && !strings.HasPrefix(from, alias.scope+"/") {
			continue
		}
		before, after, star := strings.Cut(alias.key, "*")
		target := alias.target
		switch {
		case !star && spec != alias.key:
			continue
		case star && (len(spec) < len(before)+len(after) || !strings.HasPrefix(spec, before) || !strings.HasSuffix(spec, after)):
			continue
		case star:
			target = strings.Replace(target, "*", spec[len(before):len(spec)-len(after)], 1)
		}
		covered = covered || before != "" || after != ""
		if name, ok := moduleFile(modules, target); ok {
			targets = append(targets, name)
		}
	}
	return targets, covered
}

// specifierTexts gives, for each module, the texts one of which a file holds when it imports it.
func specifierTexts(modules map[string]*esModule, tree map[string]bool, packages packageNames, aliases []importAlias) map[string][]string {
	out := map[string][]string{}
	for name := range modules {
		stem := strings.TrimSuffix(path.Base(name), path.Ext(name))
		texts := []string{stem}
		plain := strings.TrimSuffix(name, path.Ext(name))
		ways := []string{plain, name}
		if stem == "index" {
			if dir := path.Dir(name); dir != "." {
				texts = append(texts, path.Base(dir))
				ways = append(ways, dir, dir+"/")
			}
		}
		for dir := path.Dir(name); ; dir = path.Dir(dir) {
			if packageName := packages.names[dir]; packageName != "" {
				texts = append(texts, packageName)
				break
			}
			if dir == "." {
				break
			}
		}
		out[name] = texts
		for _, alias := range aliases {
			target := alias.target
			if scriptModuleExt(target) {
				target = strings.TrimSuffix(target, path.Ext(target))
			}
			before, after, star := strings.Cut(target, "*")
			keyBefore, keyAfter, keyStar := strings.Cut(alias.key, "*")
			for _, way := range ways {
				switch {
				case !star && way == target:
					out[name] = append(out[name], cmpText(keyBefore, keyAfter))
				case star && len(way) >= len(before)+len(after) && strings.HasPrefix(way, before) && strings.HasSuffix(way, after):
					text := alias.key
					if keyStar {
						text = keyBefore + way[len(before):len(way)-len(after)] + keyAfter
					}
					out[name] = append(out[name], text)
				}
			}
		}
	}
	// An alias that names no file of the tree, as one into a build does, can lead to every file.
	for _, alias := range aliases {
		if strings.Contains(alias.target, "node_modules") || inTree(tree, alias.target) || dirInTree(tree, alias.target) {
			continue
		}
		keyBefore, keyAfter, _ := strings.Cut(alias.key, "*")
		for name := range out {
			out[name] = append(out[name], cmpText(keyBefore, keyAfter))
		}
	}
	return out
}

func cmpText(before, after string) string {
	if before != "" {
		return before
	}
	return after
}

// dirInTree reports whether a path without its ending, or a directory, names files of the tree.
func dirInTree(tree map[string]bool, name string) bool {
	before, _, star := strings.Cut(name, "*")
	if !star {
		before += "."
	}
	for file := range tree {
		if strings.HasPrefix(file, before) || !star && strings.HasPrefix(file, name+"/") {
			return true
		}
	}
	return false
}

// textsHeld gives the texts that src holds. One pass looks at each position for the texts that start
// with its two bytes, so the time does not grow with the number of texts times the size of src.
func textsHeld(src []byte, texts map[string][]string) map[string]bool {
	held := map[string]bool{"": true}
	wanted := map[string]bool{}
	lengths := map[[2]byte][]int{}
	for _, candidates := range texts {
		for _, text := range candidates {
			switch {
			case wanted[text] || text == "":
			case len(text) == 1:
				held[text] = bytes.IndexByte(src, text[0]) >= 0
			default:
				wanted[text] = true
				start := [2]byte{text[0], text[1]}
				if !slices.Contains(lengths[start], len(text)) {
					lengths[start] = append(lengths[start], len(text))
				}
			}
		}
	}
	for i := 0; i+1 < len(src); i++ {
		for _, n := range lengths[[2]byte{src[i], src[i+1]}] {
			if i+n <= len(src) && wanted[string(src[i:i+n])] {
				held[string(src[i:i+n])] = true
			}
		}
	}
	return held
}

// importedBy gives the modules an unread file may import.
func importedBy(files []unreadFile, texts map[string][]string) []string {
	if len(files) == 0 {
		return nil
	}
	var all []byte
	dots := map[string]bool{} // the directories a . or .. specifier names
	for _, file := range files {
		all = append(append(all, file.src...), 0)
		for _, match := range dotSpecifier.FindAllSubmatch(file.src, -1) {
			dots[path.Join(file.dir, string(match[1]))] = true
		}
	}
	held := textsHeld(all, texts)
	var out []string
	for name, candidates := range texts {
		isIndex := strings.TrimSuffix(path.Base(name), path.Ext(name)) == "index"
		if isIndex && dots[path.Dir(name)] || slices.ContainsFunc(candidates, func(text string) bool { return held[text] }) {
			out = append(out, name)
		}
	}
	return out
}
