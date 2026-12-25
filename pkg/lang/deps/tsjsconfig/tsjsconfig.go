// Package tsjsconfig reads a tsconfig.json or jsconfig.json with its extends
// chain, merged by the compiler's rules. It is provisional.
package tsjsconfig

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"path"
	"strings"
)

const maxChain = 64

// Config is one tsconfig.json or jsconfig.json with its extends chain merged
// by the compiler's rules. Provisional.
type Config struct {
	// Options holds compilerOptions under lower-case names.
	Options map[string]Option
	// References and Solution are of the file itself: neither is inherited.
	// A solution file states no source of its own.
	References []string
	Solution   bool
	// Broken is set when the file itself was not read.
	Broken bool
	Unread []Parent
}

// Option is one option and the folder of the file that states it. Provisional.
type Option struct {
	Value json.RawMessage
	Dir   string
}

// Parent is a parent that was not read, a tree path or a package name. Outside is a package that is not in
// the tree. Provisional.
type Parent struct {
	Name           string
	Outside, Cycle bool
}

// Source reads the tree for Merge. Provisional.
type Source struct {
	// Read gives a file. A file that is absent is not an error: ok is true and
	// found is false. ok is false when the answer is not known.
	Read func(name string) (data []byte, found, ok bool)
	// Member gives the folder of a tree package that a file in folder from
	// names and no node_modules folder of the tree holds.
	Member func(from, pkg string) (dir string, ok bool)
}

// Join resolves a value of an option from the folder that states it. The
// compiler's ${configDir} is child, the folder of the merged file. Provisional.
func (o Option) Join(child, value string) string {
	if rest, ok := strings.CutPrefix(value, "${configDir}"); ok {
		return path.Join(child, "./"+rest)
	}
	return path.Join(o.Dir, value)
}

// Merge merges the file name with what it extends: later entries win,
// the child wins per option, and paths is replaced whole. Provisional.
func Merge(src Source, name string) Config {
	m := merger{src: src, stack: map[string]bool{}}
	data, found, ok := src.Read(name)
	if !found || !ok {
		return Config{Broken: true}
	}
	out := Config{Options: map[string]Option{}}
	out.Broken = !m.merge(&out, name, data, true)
	out.Unread = m.unread
	return out
}

type merger struct {
	src    Source
	stack  map[string]bool
	reads  int
	unread []Parent
}

func (m *merger) merge(out *Config, name string, data []byte, root bool) bool {
	var doc struct {
		Extends, References, Files, Include json.RawMessage
		CompilerOptions                     map[string]json.RawMessage
	}
	clean := Clean(data)
	if !bytes.HasPrefix(bytes.TrimSpace(clean), []byte("{")) || json.Unmarshal(clean, &doc) != nil {
		return false
	}
	var parents []string
	if len(doc.Extends) != 0 {
		var one string
		if json.Unmarshal(doc.Extends, &one) == nil {
			parents = []string{one}
		} else if json.Unmarshal(doc.Extends, &parents) != nil {
			return false
		}
	}
	dir := path.Dir(name)
	m.stack[name] = true
	for _, spec := range parents {
		m.parent(out, dir, spec)
	}
	delete(m.stack, name)
	for key, value := range doc.CompilerOptions {
		out.Options[strings.ToLower(key)] = Option{value, dir}
	}
	if root {
		var refs []struct{ Path string }
		if len(doc.References) != 0 && json.Unmarshal(doc.References, &refs) != nil {
			return false
		}
		for _, ref := range refs {
			out.References = append(out.References, ref.Path)
		}
		files, include := string(bytes.TrimSpace(doc.Files)), string(bytes.TrimSpace(doc.Include))
		out.Solution = (files == "[]" || include == "[]") && (files == "" || files == "[]") && (include == "" || include == "[]")
	}
	return true
}

func (m *merger) parent(out *Config, dir, spec string) {
	file, data, outside := m.find(dir, spec)
	// A relative parent is named by its tree path.
	if strings.HasPrefix(spec, ".") {
		spec = path.Join(dir, spec)
	}
	switch {
	case file == "":
		m.unread = append(m.unread, Parent{Name: spec, Outside: outside})
	case m.stack[file]:
		m.unread = append(m.unread, Parent{Name: spec, Cycle: true})
	case m.reads >= maxChain || !m.merge(out, file, data, false):
		m.unread = append(m.unread, Parent{Name: spec})
	}
}

// Find gives the file that the extends entry spec names in a configuration
// file of folder dir. It is false when no file was found. Provisional.
func Find(src Source, dir, spec string) (string, bool) {
	m := merger{src: src}
	file, _, _ := m.find(dir, spec)
	return file, file != ""
}

// load reads the first of the names that is there. A name whose answer is not
// known ends the search.
func (m *merger) load(names ...string) (string, []byte) {
	for _, name := range names {
		if !fs.ValidPath(name) {
			return "", nil
		}
		data, found, ok := m.src.Read(name)
		if !ok {
			return "", nil
		}
		if found {
			m.reads++
			return name, data
		}
	}
	return "", nil
}

func jsonNames(name string) []string {
	if strings.HasSuffix(name, ".json") {
		return []string{name}
	}
	return []string{name, name + ".json"}
}

func (m *merger) find(dir, spec string) (file string, data []byte, outside bool) {
	if strings.HasPrefix(spec, "/") || spec == "" {
		return "", nil, false
	}
	if strings.HasPrefix(spec, ".") {
		file, data = m.load(jsonNames(path.Join(dir, spec))...)
		return file, data, false
	}
	pkg, sub, _ := strings.Cut(spec, "/")
	if strings.HasPrefix(pkg, "@") {
		var name string
		name, sub, _ = strings.Cut(sub, "/")
		pkg = path.Join(pkg, name)
	}
	if !fs.ValidPath(spec) {
		return "", nil, false
	}
	for from := dir; ; from = path.Dir(from) {
		base := path.Join(from, "node_modules", pkg)
		manifest, found, ok := m.src.Read(path.Join(base, "package.json"))
		if !ok {
			return "", nil, false
		}
		if found {
			file, data = m.packageFile(base, sub, manifest)
			return file, data, false
		}
		if from == "." {
			break
		}
	}
	if m.src.Member == nil {
		return "", nil, true
	}
	base, ok := m.src.Member(dir, pkg)
	if !ok {
		return "", nil, true
	}
	manifest, found, ok := m.src.Read(path.Join(base, "package.json"))
	if !found || !ok {
		return "", nil, false
	}
	file, data = m.packageFile(base, sub, manifest)
	return file, data, false
}

// packageFile picks the file of a package. An exports map changes the pick by
// conditions this reader does not follow.
func (m *merger) packageFile(base, sub string, manifest []byte) (string, []byte) {
	var doc struct {
		Exports json.RawMessage
		Config  string `json:"tsconfig"`
	}
	if json.Unmarshal(manifest, &doc) != nil || doc.Exports != nil {
		return "", nil
	}
	if sub == "" {
		sub = doc.Config
	}
	if sub == "" {
		sub = "tsconfig.json"
	}
	name := path.Join(base, sub)
	if !strings.HasPrefix(name, base+"/") {
		return "", nil
	}
	return m.load(append(jsonNames(name), path.Join(name, "tsconfig.json"))...)
}

// Clean removes JSONC comments and optional trailing commas outside quoted
// strings. It keeps line breaks and replace comments with spaces so adjacent tokens never
// become a different valid token. Provisional.
func Clean(data []byte) []byte {
	b := bytes.Clone(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	for i := 0; i < len(b); i++ {
		if b[i] == '"' {
			i = stringEnd(b, i)
			continue
		}
		if b[i] != '/' || i+1 >= len(b) {
			continue
		}
		switch b[i+1] {
		case '/':
			for ; i < len(b) && b[i] != '\n' && b[i] != '\r'; i++ {
				b[i] = ' '
			}
		case '*':
			end := bytes.Index(b[i+2:], []byte("*/"))
			if end < 0 {
				return nil
			}
			end += i + 4
			for ; i < end; i++ {
				if b[i] != '\n' && b[i] != '\r' {
					b[i] = ' '
				}
			}
			i--
		}
	}
	for i := 0; i < len(b); i++ {
		switch b[i] {
		case '"':
			i = stringEnd(b, i)
		case ',':
			for _, c := range b[i+1:] {
				if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
					continue
				}
				if c == '}' || c == ']' {
					b[i] = ' '
				}
				break
			}
		}
	}
	return b
}

func stringEnd(b []byte, i int) int {
	for i++; i < len(b); i++ {
		if b[i] == '\\' {
			i++
		} else if b[i] == '"' {
			break
		}
	}
	return i
}
