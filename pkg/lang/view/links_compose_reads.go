package view

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// composeTreeLinks joins each Compose file, with what only the whole tree
// shows: its folders, and the files an include reads under another project
// directory.
func composeTreeLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	dirs := map[string]bool{".": true}
	for _, file := range files {
		for dir := path.Dir(file.Path); !dirs[dir] && fs.ValidPath(dir); dir = path.Dir(dir) {
			dirs[dir] = true
		}
	}
	rebased := composeRebased(files)
	for _, file := range files {
		if file.Result.Dialect == "docker-compose" {
			out = composeLinks(file, byPath, out)
			out = composeReadLinks(file, byPath, dirs, rebased[file.Path], out)
		}
	}
	return out
}

// composeDocs parses every document of a Compose file, and reports false
// where one does not parse or the bytes were not read.
func composeDocs(file FileResult) ([]*yaml.Node, bool) {
	if file.Src == nil || file.Result.Skipped != "" || !utf8.Valid(file.Src) {
		return nil, false
	}
	var docs []*yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(file.Src))
	for {
		doc := &yaml.Node{}
		if err := decoder.Decode(doc); errors.Is(err, io.EOF) {
			return docs, true
		} else if err != nil {
			return nil, false
		}
		docs = append(docs, doc)
	}
}

// composeMapping reads a mapping with its merge keys applied: a written key
// wins, then the merged mappings in order.
func composeMapping(n *yaml.Node) (keys []string, values map[string]*yaml.Node) {
	values = map[string]*yaml.Node{}
	seen := map[*yaml.Node]bool{}
	var add func(*yaml.Node)
	add = func(n *yaml.Node) {
		if n = yamlDeref(n); n == nil || n.Kind != yaml.MappingNode || seen[n] {
			return
		}
		seen[n] = true
		var merges []*yaml.Node
		yamlPairs(n, func(key, value *yaml.Node) {
			switch {
			case key.Value == "<<":
				merges = append(merges, value)
			case values[key.Value] == nil:
				keys = append(keys, key.Value)
				values[key.Value] = value
			}
		})
		for _, merge := range merges {
			if items := yamlItems(merge); items != nil {
				for _, item := range items {
					add(item)
				}
			} else {
				add(merge)
			}
		}
	}
	add(n)
	return keys, values
}

func composeValue(n *yaml.Node, key string) *yaml.Node {
	_, values := composeMapping(n)
	return yamlDeref(values[key])
}

// composeRead is one path a Compose file writes.
type composeRead struct {
	// section is env_file, label_file, volumes, configs or secrets. name is
	// the service, config or secret. target is where a volume is mounted.
	section, name, target string
	// at is the written path, or the entry that should hold one.
	at             *yaml.Node
	optional, bind bool
}

// composeReads lists the paths one document writes, in no set order.
func composeReads(doc *yaml.Node) []composeRead {
	var out []composeRead
	names, services := composeMapping(composeValue(doc, "services"))
	for _, name := range names {
		_, service := composeMapping(services[name])
		for _, section := range []string{"env_file", "label_file"} {
			value := yamlDeref(service[section])
			if value == nil || value.Tag == "!reset" || value.Tag == "!!null" {
				continue
			}
			items := []*yaml.Node{value}
			if value.Kind == yaml.SequenceNode {
				items = value.Content
			}
			for _, item := range items {
				read := composeRead{section: section, name: name, at: yamlDeref(item)}
				if section == "env_file" && read.at.Kind == yaml.MappingNode {
					required := composeValue(read.at, "required")
					read.optional = required != nil && required.Value != "true"
					if written := composeValue(read.at, "path"); written != nil {
						read.at = written
					}
				}
				out = append(out, read)
			}
		}
		for _, item := range yamlItems(service["volumes"]) {
			if read, ok := composeBind(yamlDeref(item)); ok {
				read.name = name
				out = append(out, read)
			}
		}
	}
	for _, section := range []string{"configs", "secrets"} {
		names, declared := composeMapping(composeValue(doc, section))
		for _, name := range names {
			if written := composeValue(declared[name], "file"); written != nil {
				out = append(out, composeRead{section: section, name: name, at: written})
			}
		}
	}
	return out
}

// composeBind reads a volume entry that mounts a path, and reports false for
// a named or anonymous volume. A short source is a path when it starts with a
// dot, a slash or a tilde. One that starts with a variable may be.
func composeBind(item *yaml.Node) (composeRead, bool) {
	read := composeRead{section: "volumes", at: item, bind: true}
	switch item.Kind {
	case yaml.MappingNode:
		kind, source, target := composeValue(item, "type"), composeValue(item, "source"), composeValue(item, "target")
		if target != nil {
			read.target = target.Value
		}
		if source == nil || kind == nil || (kind.Value != "bind" && !strings.Contains(kind.Value, "$")) {
			return read, false
		}
		read.at = source
		return read, true
	case yaml.ScalarNode:
		source, target, mounted := composeShortVolume(item.Value)
		if rootedComposeInclude(item.Value) {
			source = item.Value
		}
		read.target = target
		if source == "" || !strings.ContainsRune("./~$\\", rune(source[0])) && !rootedComposeInclude(source) {
			return read, false
		}
		// A lone path is where an anonymous volume is mounted.
		if !mounted && source[0] != '$' {
			return read, false
		}
		written := *item
		written.Value = source
		read.at = &written
		return read, true
	}
	return read, false
}

// composeShortVolume splits SOURCE:TARGET[:MODE] at the colons outside ${}.
func composeShortVolume(value string) (source, target string, mounted bool) {
	depth, start := 0, -1
	for i, c := range value {
		switch {
		case c == '{':
			depth++
		case c == '}':
			depth--
		case c == ':' && depth == 0 && start < 0:
			source, start, mounted = value[:i], i+1, true
		case c == ':' && depth == 0:
			return source, value[start:i], true
		}
	}
	if !mounted {
		return value, value, false
	}
	return source, value[start:], true
}

// composeReadLinks links each file or folder a Compose file reads: env_file,
// label_file, the file of a config or secret, and the source of a bind mount.
// A path is relative to the Compose file's folder.
func composeReadLinks(file FileResult, byPath map[string][]FileResult, dirs map[string]bool, rebased bool, out []Link) []Link {
	docs, parsed := composeDocs(file)
	if !parsed {
		if file.Src != nil && file.Result.Skipped == "" {
			link := composeSourceLink(file, "", "reads", "repo-path", 1)
			link.Reason = "parse-error"
			out = append(out, link)
		}
		return out
	}
	overridden := composeOverridden(file, byPath)
	for _, doc := range docs {
		for _, read := range composeReads(doc) {
			from := read.name
			if read.section != "configs" && read.section != "secrets" {
				from = namedSymbolKey(file, "ComposeService", read.name)
			}
			link := composeSourceLink(file, from, "reads", "repo-path", read.at.Line)
			written := read.at.Value
			target := path.Join(path.Dir(file.Path), written)
			switch {
			case unreadableLinkFile(file):
				link.Reason = "unreadable"
			case rebased || overridden(read):
				link.Reason = "merged-configuration"
			case read.at.Kind != yaml.ScalarNode || written == "":
				link.Reason = "unreadable"
			case strings.Contains(written, "$"):
				link.Reason = "needs-render"
			case strings.HasPrefix(written, "~") || rootedComposeInclude(written) || !fs.ValidPath(target):
				link.Reason = "outside-tree"
			default:
				composeReadTarget(&link, byPath, dirs, target, read)
			}
			out = append(out, link)
		}
	}
	return out
}

func composeReadTarget(link *Link, byPath map[string][]FileResult, dirs map[string]bool, target string, read composeRead) {
	matches := byPath[target]
	switch {
	case len(matches) > 1:
		link.Reason = "ambiguous"
	// A file that is there but has no reader is still the file that is read.
	case len(matches) == 1 && matches[0].Err == "":
		link.Status, link.To = "linked", &LinkEnd{Path: target}
	case len(matches) == 1:
		link.Reason = "unreadable"
	case dirs[target] && read.bind:
		link.Status, link.To = "linked", &LinkEnd{Path: target}
	case dirs[target]:
		link.Reason = "directory-target"
	case unreadableLinkParent(byPath, target):
		link.Reason = "unreadable"
	case read.bind || read.optional:
		// Compose creates an absent bind source and skips an optional file.
		link.Reason = reasonAbsent
	default:
		link.missing(target)
	}
}

// composeOverridden says whether an override file beside a base file may
// replace one of its reads. Compose appends env_file and label_file, replaces
// a volume by its mount target and a config or secret by its name.
func composeOverridden(file FileResult, byPath map[string][]FileResult) func(composeRead) bool {
	var docs []*yaml.Node
	unread := false
	switch path.Base(file.Path) {
	case "compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml":
		for _, name := range []string{"compose.override.yml", "compose.override.yaml", "docker-compose.override.yml", "docker-compose.override.yaml"} {
			for _, sibling := range byPath[path.Join(path.Dir(file.Path), name)] {
				read, ok := composeDocs(sibling)
				docs, unread = append(docs, read...), unread || !ok
			}
		}
	}
	replaces := func(n *yaml.Node) bool { return n != nil && (n.Tag == "!reset" || n.Tag == "!override") }
	return func(read composeRead) bool {
		return unread || slices.ContainsFunc(docs, func(doc *yaml.Node) bool {
			if read.section == "configs" || read.section == "secrets" {
				return composeValue(composeValue(doc, read.section), read.name) != nil
			}
			service := composeValue(composeValue(doc, "services"), read.name)
			value := composeValue(service, read.section)
			if replaces(service) || replaces(value) {
				return true
			}
			return read.section == "volumes" && slices.ContainsFunc(yamlItems(value), func(item *yaml.Node) bool {
				item = yamlDeref(item)
				target := composeValue(item, "target")
				if item.Kind == yaml.ScalarNode {
					_, short, _ := composeShortVolume(item.Value)
					return short == read.target || strings.Contains(short, "$")
				}
				return target == nil || target.Value == read.target || strings.Contains(target.Value, "$")
			})
		})
	}
}

// composeRebased lists the files that an include reads under a project
// directory that is not their own folder, so their relative paths start there.
func composeRebased(files []FileResult) map[string]bool {
	out := map[string]bool{}
	for _, file := range files {
		if file.Result.Dialect != "docker-compose" || !bytes.Contains(file.Src, []byte("include")) {
			continue
		}
		docs, _ := composeDocs(file)
		dir := path.Dir(file.Path)
		for _, doc := range docs {
			for _, entry := range yamlItems(composeValue(doc, "include")) {
				written := composeValue(entry, "path")
				if written == nil {
					continue
				}
				paths := []*yaml.Node{written}
				if written.Kind == yaml.SequenceNode {
					paths = written.Content
				}
				project := ""
				if at := composeValue(entry, "project_directory"); at != nil {
					project = path.Join(dir, at.Value)
				} else if len(paths) > 0 {
					project = path.Dir(path.Join(dir, yamlDeref(paths[0]).Value))
				}
				for _, p := range paths {
					if name := path.Join(dir, yamlDeref(p).Value); path.Dir(name) != project {
						out[name] = true
					}
				}
			}
		}
	}
	return out
}
