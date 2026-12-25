package view

import (
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	readsEdge = "reads"
	// maxSourceMatches caps the links of one sources entry.
	maxSourceMatches = 500
)

// taskReadSites reads the dotenv files and the sources of one Taskfile. A
// task's dotenv and sources are read from its dir, the others from the
// Taskfile's own directory.
func taskReadSites(file FileResult, root *yaml.Node) []runSite {
	var sites []runSite
	dotenv := func(key, dir, strategy string, list *yaml.Node) {
		list = yamlTarget(list)
		switch {
		case list == nil || list.Tag == "!!null":
			return
		case list.Kind != yaml.SequenceNode:
			sites = append(sites, runSite{key: key, edge: readsEdge, line: list.Line, strategy: strategy, reason: "not-read"})
			return
		}
		for _, item := range list.Content {
			s := runSite{key: key, edge: readsEdge, dir: dir, line: item.Line, strategy: strategy}
			if v := yamlTarget(item); v == nil || v.Kind != yaml.ScalarNode {
				s.reason = "not-read"
			} else {
				s.target = v.Value
				if s.reason = wordReason(dir, false); s.reason == "" {
					s.reason = wordReason(v.Value, false)
				}
			}
			sites = append(sites, s)
		}
	}
	budget := maxTaskNodes
	top, _ := yamlMembers(root, &budget)
	dotenv("", "", "taskfile-dir", yamlField(top, "dotenv"))
	tasks, _ := yamlMembers(yamlField(top, "tasks"), &budget)
	for _, pair := range tasks {
		task, _ := yamlMembers(pair[1], &budget)
		key, dir := symbolKey(file, pair[0].Value), ""
		if d := yamlTarget(yamlField(task, "dir")); d != nil {
			dir = d.Value
		}
		dotenv(key, dir, "", yamlField(task, "dotenv"))
		sources := yamlTarget(yamlField(task, "sources"))
		if sources == nil || sources.Tag == "!!null" {
			continue
		}
		ignore := yamlField(task, "use_gitignore")
		if ignore == nil {
			ignore = yamlField(top, "use_gitignore")
		}
		sites = append(sites, runSite{key: key, edge: readsEdge, dir: dir, line: sources.Line,
			sources: sources, ignores: yamlTrue(ignore)})
	}
	return sites
}

// sourceTree is what a sources entry can match.
type sourceTree struct {
	// files and dirs are sorted and the set of folders that hold them.
	files []string
	dirs  map[string]bool
	// folders were not listed and others may be files that were not read.
	folders, others []string
}

func newSourceTree(byPath map[string][]FileResult) *sourceTree {
	t := &sourceTree{dirs: map[string]bool{".": true}}
	for name, results := range byPath {
		// Any other reason is a file the reader skipped, which go-task reads.
		switch err := results[0].Err; {
		case err == "vcs-metadata":
		case name != "." && err != lang.SkipFolder && err != "unreadable" && err != "not-regular":
			t.files = append(t.files, name)
			for dir := path.Dir(name); !t.dirs[dir]; dir = path.Dir(dir) {
				t.dirs[dir] = true
			}
		default:
			t.others = append(t.others, name)
			if err != "not-regular" {
				t.folders = append(t.folders, name)
			}
		}
	}
	slices.Sort(t.files)
	return t
}

// hides reports whether something that was not read may match the word.
func (t *sourceTree) hides(word sourceWord) bool {
	return slices.ContainsFunc(t.others, word.matches) ||
		slices.ContainsFunc(t.folders, word.reaches)
}

// reaches reports whether the word may match a file below the folder.
func (w sourceWord) reaches(folder string) bool {
	if folder == "." {
		return true
	}
	names := strings.Split(folder, "/")
	for i, name := range names {
		switch {
		case i >= len(w.parts):
			return false
		case w.parts[i] == "**":
			return w.walked || !slices.ContainsFunc(names[i:], func(n string) bool { return strings.HasPrefix(n, ".") })
		case i == len(w.parts)-1 || !shellMatch(w.parts[i], name):
			return false
		}
	}
	return true
}

// patternReason is a source pattern's unknown reason as a link states it.
func patternReason(item *yaml.Node, unknown string) string {
	switch {
	case unknown == "templated-pattern" && strings.Contains(item.Value, "{{"):
		return "needs-render"
	case unknown == "templated-pattern":
		return "computed-path"
	case unknown == "pattern-outside-root":
		return "outside-tree"
	}
	return "not-read"
}

// braced reads a brace list that has a word with no wildcard, which the tree
// can decide: go-task drops the whole pattern when such a word names nothing.
// Any other unread pattern stays as it is.
func (t *sourceTree) braced(p sourcePattern, dir string, value *yaml.Node) sourcePattern {
	if value == nil || value.Kind != yaml.ScalarNode {
		return p
	}
	words, ok := expandBraces(path.Join(dir, value.Value))
	if !ok || len(words) < 2 {
		return p
	}
	read := p
	read.unknown, read.words = "", nil
	for _, word := range words {
		if !strings.ContainsAny(word, "*?[") && !t.dirs[word] && !slices.Contains(t.files, word) {
			read.words = nil
			return read
		}
		one := readSourcePattern("", &yaml.Node{Kind: yaml.ScalarNode, Value: word})
		if one.unknown != "" {
			return p
		}
		// go-task does not walk a folder for a pattern written with braces.
		one.words[0].walked = false
		read.words = append(read.words, one.words[0])
	}
	return read
}

// links expands one sources list in order, as go-task does: the last entry
// that matches a file decides it. A file that an unread exclude or a
// gitignore rule may drop is a candidate. base gives each link its ends.
func (t *sourceTree) links(base Link, dir string, s runSite) []Link {
	var out []Link
	row := func(line int, status, reason string) {
		l := base
		l.Line, l.Status, l.Reason = line, status, reason
		out = append(out, l)
	}
	if s.sources.Kind != yaml.SequenceNode {
		row(s.line, "unknown", "not-read")
		return out
	}
	type match struct {
		line            int
		literal, unsure bool
	}
	matched := map[string]match{}
	for _, item := range s.sources.Content {
		p := readSourcePattern(dir, item)
		value := yamlTarget(item)
		if p.exclude {
			value = yamlTarget(value.Content[1])
		}
		if p.unknown == "pattern-not-read" {
			p = t.braced(p, dir, value)
		}
		if p.unknown != "" {
			row(p.line, "unknown", patternReason(value, p.unknown))
			if p.exclude {
				for name, m := range matched {
					m.unsure = true
					matched[name] = m
				}
			}
			continue
		}
		var names []string
		for _, name := range t.files {
			if slices.ContainsFunc(p.words, func(w sourceWord) bool { return w.matches(name) }) {
				names = append(names, name)
			}
		}
		if p.exclude {
			for _, name := range names {
				delete(matched, name)
			}
			continue
		}
		literal := !strings.ContainsAny(value.Value, "*?[{")
		hidden := slices.ContainsFunc(p.words, t.hides)
		if hidden {
			row(p.line, "unknown", "unreadable")
		}
		if len(names) > maxSourceMatches {
			row(p.line, "unknown", "too-many-matches")
			continue
		}
		if literal && !hidden && len(names) == 0 {
			row(p.line, "unmatched", "")
		}
		for _, name := range names {
			if m, ok := matched[name]; !ok || literal && !m.literal {
				matched[name] = match{line: p.line, literal: literal}
			} else if m.unsure {
				m.unsure = false
				matched[name] = m
			}
		}
	}
	for name, m := range matched {
		l := base
		l.Line, l.Status, l.To = m.line, "linked", &LinkEnd{Path: name}
		if m.unsure || s.ignores {
			l.Status = "candidate"
		}
		out = append(out, l)
	}
	slices.SortFunc(out, compareLinks)
	return slices.CompactFunc(out, func(a, b Link) bool { return compareLinks(a, b) == 0 })
}
