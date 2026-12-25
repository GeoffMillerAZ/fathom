// Command lp2-74c prints the shell scripts of a tree's GitLab CI jobs, read with
// a YAML parser and GitLab's documented merge rules, and of its Dockerfile RUN
// lines, read with BuildKit's parser. The argument is the tree.
//
// Merge rules: local includes are merged first and the including file is laid
// over them, maps merging key by key. extends merges the same way, a later
// parent over an earlier one and the job over all, so a list replaces a list.
// default, and the top-level before_script and after_script, apply to a job
// that has no such key. before_script and script run in one shell.
package main

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/patternmatcher"
	"github.com/moby/patternmatcher/ignorefile"
	"gopkg.in/yaml.v3"
)

// part is one YAML item or one instruction, placed where the file writes it.
type part struct {
	Text    string `json:"text"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Extends bool   `json:"extends"`
}

type script struct {
	File  string  `json:"file"`
	Kind  string  `json:"kind"`
	Dir   *string `json:"dir"`
	Parts []part  `json:"parts"`
	// Folders maps each folder of a RUN's image that holds tree files only.
	Folders map[string]string `json:"folders,omitempty"`
	// Leftover scripts are written and no job runs them.
	Leftover bool `json:"leftover"`
}

var out = []script{}
var files = map[string]bool{}
var dirs = map[string]bool{".": true}
var root string

// value is a YAML value that keeps where each scalar is written.
type value struct {
	node      *yaml.Node
	file      string
	keys      []string
	fields    map[string]*value
	list      []*value
	reference bool
	extended  bool
}

func convert(n *yaml.Node, file string, depth int) *value {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	v := &value{node: n, file: file, reference: n.Tag == "!reference"}
	if depth > 40 {
		return v
	}
	switch n.Kind {
	case yaml.SequenceNode:
		for _, c := range n.Content {
			v.list = append(v.list, convert(c, file, depth+1))
		}
	case yaml.MappingNode:
		v.fields = map[string]*value{}
		own := map[string]*value{}
		var order []string
		for i := 0; i+1 < len(n.Content); i += 2 {
			key, child := n.Content[i], convert(n.Content[i+1], file, depth+1)
			if key.Tag == "!!merge" {
				sources := []*value{child}
				if child.list != nil {
					sources = child.list
					slices.Reverse(sources)
				}
				for _, s := range sources {
					for _, k := range s.keys {
						v.set(k, s.fields[k])
					}
				}
				continue
			}
			own[key.Value] = child
			order = append(order, key.Value)
		}
		for _, k := range order {
			v.set(k, own[k])
		}
	}
	return v
}

func (v *value) set(key string, child *value) {
	if _, ok := v.fields[key]; !ok {
		v.keys = append(v.keys, key)
	}
	v.fields[key] = child
}

func merge(base, over *value) *value {
	if base == nil || base.fields == nil || over.fields == nil {
		return over
	}
	v := &value{node: over.node, file: over.file, fields: map[string]*value{}}
	for _, k := range base.keys {
		v.set(k, base.fields[k])
	}
	for _, k := range over.keys {
		v.set(k, merge(v.fields[k], over.fields[k]))
	}
	return v
}

func (v *value) get(key string) *value {
	if v == nil || v.fields == nil {
		return nil
	}
	return v.fields[key]
}

func (v *value) strings() []string {
	if v == nil {
		return nil
	}
	if v.list == nil {
		return []string{v.node.Value}
	}
	var out []string
	for _, c := range v.list {
		out = append(out, c.node.Value)
	}
	return out
}

func load(name string, seen map[string]bool, depth int) *value {
	seen[name] = true
	src, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		return nil
	}
	decoder := yaml.NewDecoder(strings.NewReader(string(src)))
	var last *yaml.Node
	for {
		var document yaml.Node
		if err := decoder.Decode(&document); err != nil {
			if err.Error() != "EOF" {
				return nil
			}
			break
		}
		if len(document.Content) == 1 {
			last = document.Content[0]
		}
	}
	if last == nil || last.Kind != yaml.MappingNode {
		return nil
	}
	own := convert(last, name, 0)
	var merged *value
	include := own.get("include")
	if include != nil {
		entries := []*value{include}
		if include.list != nil {
			entries = include.list
		}
		for _, e := range entries {
			local := e
			if e.fields != nil {
				local = e.get("local")
			}
			if local == nil || strings.Contains(local.node.Value, "://") || depth > 20 {
				continue
			}
			pattern := strings.TrimPrefix(local.node.Value, "/")
			var names []string
			for f := range files {
				if ok, _ := path.Match(pattern, f); ok || f == pattern {
					names = append(names, f)
				}
			}
			slices.Sort(names)
			for _, f := range names {
				if seen[f] {
					continue
				}
				if child := load(f, seen, depth+1); child != nil {
					if merged == nil {
						merged = child
					} else {
						merged = merge(merged, child)
					}
				}
			}
		}
	}
	if merged == nil {
		return own
	}
	return merge(merged, own)
}

func extend(top, job *value, depth int) *value {
	extends := job.get("extends")
	if extends == nil || depth > 20 {
		return job
	}
	var base *value
	for _, name := range extends.strings() {
		parent := top.get(name)
		if parent == nil || parent.fields == nil {
			continue
		}
		parent = mark(extend(top, parent, depth+1))
		if base == nil {
			base = parent
		} else {
			base = merge(base, parent)
		}
	}
	if base == nil {
		return job
	}
	return merge(base, job)
}

// mark notes that a job takes these items through extends.
func mark(v *value) *value {
	c := *v
	c.extended = true
	if v.list != nil {
		c.list = nil
		for _, child := range v.list {
			c.list = append(c.list, mark(child))
		}
	}
	if v.fields != nil {
		c.fields = map[string]*value{}
		for k, child := range v.fields {
			c.fields[k] = mark(child)
		}
	}
	return &c
}

func flatten(top, v *value, parts []*value, depth int) []*value {
	if v == nil || depth > 20 {
		return parts
	}
	switch {
	case v.reference:
		target := top
		for _, key := range v.list {
			target = target.get(key.node.Value)
			if target != nil && target.fields != nil {
				target = extend(top, target, 0)
			}
		}
		return flatten(top, target, parts, depth+1)
	case v.list != nil:
		for _, c := range v.list {
			parts = flatten(top, c, parts, depth+1)
		}
	case v.node.Kind == yaml.ScalarNode:
		parts = append(parts, v)
	}
	return parts
}

var used = map[string]bool{}

func emit(parts []*value, leftover bool) {
	if len(parts) == 0 {
		return
	}
	here := "."
	s := script{File: parts[0].file, Kind: "gitlab", Dir: &here, Leftover: leftover}
	for _, p := range parts {
		if p.file != s.File {
			if len(s.Parts) != 0 {
				out = append(out, s)
			}
			s = script{File: p.file, Kind: "gitlab", Dir: &here, Leftover: leftover}
		}
		s.Parts = append(s.Parts, part{Text: p.node.Value, Line: p.node.Line, Column: p.node.Column, Extends: p.extended})
	}
	out = append(out, s)
}

var reserved = []string{"default", "include", "stages", "variables", "workflow", "spec", "image", "services", "cache",
	"before_script", "after_script", "types"}

func pipeline(top *value) {
	defaults := top.get("default")
	var templates []*value
	for _, name := range top.keys {
		job := top.get(name)
		if slices.Contains(reserved, name) || job.fields == nil {
			continue
		}
		if strings.HasPrefix(name, ".") {
			templates = append(templates, job)
			continue
		}
		job = extend(top, job, 0)
		section := func(key string) []*value {
			v := job.get(key)
			inherit := job.get("inherit").get("default")
			allowed := inherit == nil || inherit.list == nil && inherit.node.Value == "true" ||
				inherit.list != nil && slices.Contains(inherit.strings(), key)
			if v == nil && key != "script" && allowed {
				if v = defaults.get(key); v == nil {
					v = top.get(key)
				}
			}
			return flatten(top, v, nil, 0)
		}
		emit(append(section("before_script"), section("script")...), false)
		emit(section("after_script"), false)
	}
	for _, t := range append(templates, defaults) {
		emit(flatten(top, t.get("script"), flatten(top, t.get("before_script"), nil, 0), 0), true)
		emit(flatten(top, t.get("after_script"), nil, 0), true)
	}
	emit(flatten(top, top.get("before_script"), nil, 0), true)
	emit(flatten(top, top.get("after_script"), nil, 0), true)
}

func gitlab() {
	seen := map[string]bool{}
	var names []string
	for f := range files {
		base := path.Base(f)
		if strings.HasSuffix(base, ".gitlab-ci.yml") || strings.HasSuffix(base, ".gitlab-ci.yaml") ||
			strings.HasPrefix(f, ".gitlab/ci/") && (path.Ext(f) == ".yml" || path.Ext(f) == ".yaml") {
			names = append(names, f)
		}
	}
	// The root pipeline first, so what it includes is read as part of it.
	slices.SortFunc(names, func(a, b string) int {
		if (a == ".gitlab-ci.yml") != (b == ".gitlab-ci.yml") {
			if a == ".gitlab-ci.yml" {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	for _, name := range names {
		if seen[name] {
			continue
		}
		if top := load(name, seen, 0); top != nil && top.fields != nil {
			pipeline(top)
		}
	}
}

// image is what a stage has copied: each image file and the tree file it is, or
// the empty string for a file from elsewhere.
type image struct {
	files   map[string]string
	unsure  []string // paths something unlisted was copied to
	workdir string
	shell   string
}

func (s image) clone() image {
	c := s
	c.files = map[string]string{}
	for k, v := range s.files {
		c.files[k] = v
	}
	c.unsure = slices.Clone(s.unsure)
	return c
}

func under(dir, name string) (string, bool) {
	if dir == name {
		return ".", true
	}
	if dir == "/" || dir == "." {
		return strings.TrimPrefix(name, "/"), true
	}
	return strings.CutPrefix(name, dir+"/")
}

// folder is the tree folder whose files the workdir holds.
func (s image) folder() *string {
	if s.workdir == "" {
		return nil
	}
	for _, u := range s.unsure {
		_, in := under(s.workdir, u)
		_, over := under(u, s.workdir)
		if in || over {
			return nil
		}
	}
	found := map[string]bool{}
	var rests, sources []string
	for at, from := range s.files {
		rest, ok := under(s.workdir, at)
		if !ok {
			continue
		}
		if from == "" {
			return nil
		}
		rests, sources = append(rests, rest), append(sources, from)
		if from == rest {
			found["."] = true
		} else if dir, ok := strings.CutSuffix(from, "/"+rest); ok {
			found[dir] = true
		}
	}
	var fits []string
	for dir := range found {
		ok := true
		for i := range rests {
			ok = ok && path.Join(dir, rests[i]) == sources[i]
		}
		if ok {
			fits = append(fits, dir)
		}
	}
	if len(fits) != 1 {
		return nil
	}
	return &fits[0]
}

func docker(name string) {
	src, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		return
	}
	result, err := parser.Parse(strings.NewReader(string(src)))
	if err != nil {
		return
	}
	stages, _, err := instructions.Parse(result.AST, nil)
	if err != nil {
		return
	}
	var ignore *patternmatcher.PatternMatcher
	for _, f := range []string{name + ".dockerignore"} {
		if files[f] {
			data, _ := os.ReadFile(filepath.Join(root, f))
			patterns, _ := ignorefile.ReadAll(strings.NewReader(string(data)))
			ignore, _ = patternmatcher.New(patterns)
			break
		}
	}
	// A Dockerfile in a folder is built in the root or that folder: the one
	// that has every literal COPY source, when only one does.
	own := path.Dir(name)
	root_, folder := true, true
	for _, stage := range stages {
		for _, command := range stage.Commands {
			var sd instructions.SourcesAndDest
			switch c := command.(type) {
			case *instructions.CopyCommand:
				if c.From != "" {
					continue
				}
				sd = c.SourcesAndDest
			case *instructions.AddCommand:
				sd = c.SourcesAndDest
			}
			for _, source := range sd.SourcePaths {
				from := path.Clean(strings.TrimLeft(source, "/"))
				if from == "." || strings.ContainsAny(source, "$*?[") || strings.Contains(source, "://") {
					continue
				}
				root_ = root_ && (files[from] || dirs[from])
				folder = folder && (files[path.Join(own, from)] || dirs[path.Join(own, from)])
			}
		}
	}
	known := own == "." || root_ != folder
	at := "."
	if own != "." && folder && !root_ {
		at = own
	}
	if shared := path.Join(at, ".dockerignore"); ignore == nil && files[shared] {
		data, _ := os.ReadFile(filepath.Join(root, shared))
		patterns, _ := ignorefile.ReadAll(strings.NewReader(string(data)))
		ignore, _ = patternmatcher.New(patterns)
	}
	// The context's files, by their name in it.
	var context []string
	for f := range files {
		rest, inside := under(at, f)
		if !inside {
			continue
		}
		if ignore != nil {
			if ok, _ := ignore.MatchesOrParentMatches(rest); ok {
				continue
			}
		}
		context = append(context, rest)
	}
	built := map[string]image{}
	for _, stage := range stages {
		s := image{files: map[string]string{}}
		if base, ok := built[strings.ToLower(stage.BaseName)]; ok {
			s = base.clone()
		} else if strings.Contains(strings.ToLower(stage.BaseName), "windows") {
			s.shell = "cmd"
		}
		for _, command := range stage.Commands {
			switch c := command.(type) {
			case *instructions.WorkdirCommand:
				c.Path = strings.Trim(c.Path, `"'`)
				switch {
				case strings.Contains(c.Path, "$"):
					s.workdir = ""
				case path.IsAbs(c.Path):
					s.workdir = path.Clean(c.Path)
				case s.workdir != "":
					s.workdir = path.Join(s.workdir, c.Path)
				}
			case *instructions.ShellCommand:
				s.shell = strings.TrimSuffix(path.Base(c.Shell[0]), ".exe")
			case *instructions.CopyCommand:
				copyInto(&s, at, context, c.SourcesAndDest, c.From != "" || len(c.SourceContents) != 0 || c.Parents || len(c.ExcludePatterns) != 0)
			case *instructions.AddCommand:
				copyInto(&s, at, context, c.SourcesAndDest, len(c.SourceContents) != 0 || len(c.ExcludePatterns) != 0)
			case *instructions.RunCommand:
				if !c.PrependShell || s.shell != "" && s.shell != "sh" && s.shell != "bash" {
					continue
				}
				var dir *string
				folders := map[string]string{}
				// A mount without a type is a bind mount.
				mounted := false
				for _, word := range strings.Fields(c.String()) {
					if options, ok := strings.CutPrefix(word, "--mount="); ok {
						mounted = mounted || !slices.ContainsFunc(strings.Split(options, ","), func(o string) bool {
							return o == "type=cache" || o == "type=secret" || o == "type=ssh" || o == "type=tmpfs"
						})
					}
				}
				if known && !mounted {
					folders = s.folders()
				}
				text := strings.Join(c.CmdLine, " ")
				if len(c.Files) != 0 {
					bare := strings.HasPrefix(strings.TrimSpace(text), "<<") && len(strings.Fields(text)) == 1
					if bare {
						text = c.Files[0].Data
					} else {
						for _, f := range c.Files {
							text += "\n" + f.Data + f.Name
						}
					}
				}
				if s.workdir != "" {
					at := path.Join(".", strings.TrimPrefix(s.workdir, "/"))
					dir = &at
				}
				out = append(out, script{File: name, Kind: "docker", Dir: dir, Folders: folders,
					Parts: []part{{Text: text, Line: c.Location()[0].Start.Line, Column: 1}}})
			}
		}
		if stage.Name != "" {
			built[strings.ToLower(stage.Name)] = s
		}
	}
}

// folders gives the tree folder of the workdir and of every folder that holds a
// copied file, without the leading slash.
func (s image) folders() map[string]string {
	all := map[string]bool{}
	if s.workdir != "" {
		all[s.workdir] = true
	}
	for at := range s.files {
		for dir := path.Dir(at); !all[dir] && dir != "/" && dir != "."; dir = path.Dir(dir) {
			all[dir] = true
		}
	}
	out := map[string]string{}
	for dir := range all {
		s.workdir = dir
		if tree := s.folder(); tree != nil {
			out[path.Join(".", strings.TrimPrefix(dir, "/"))] = *tree
		}
	}
	return out
}

func copyInto(s *image, base string, context []string, sd instructions.SourcesAndDest, elsewhere bool) {
	written := sd.DestPath
	dst := path.Clean(written)
	if strings.Contains(written, "$") || !path.IsAbs(written) && s.workdir == "" {
		s.unsure = append(s.unsure, "/")
		return
	}
	if !path.IsAbs(written) {
		dst = path.Join(s.workdir, written)
	}
	if elsewhere {
		s.unsure = append(s.unsure, dst)
		return
	}
	folder := len(sd.SourcePaths) > 1 || strings.HasSuffix(written, "/") || path.Base(written) == "." || dst == s.workdir
	put := func(from, at string) { s.files[at] = path.Join(base, from) }
	for _, source := range sd.SourcePaths {
		from := path.Clean(strings.TrimLeft(source, "/"))
		if strings.Contains(source, "$") || strings.Contains(source, "://") || strings.HasPrefix(from, "..") {
			s.unsure = append(s.unsure, dst)
			continue
		}
		file := func(f string) {
			at := dst
			if folder {
				at = path.Join(dst, path.Base(f))
			}
			put(f, at)
		}
		switch {
		case strings.ContainsAny(from, "*?["):
			folder = true
			for _, f := range context {
				if ok, _ := path.Match(from, f); ok {
					file(f)
				}
			}
		case dirs[path.Join(base, from)]:
			for _, f := range context {
				if rest, ok := under(from, f); ok {
					put(f, path.Join(dst, rest))
				}
			}
		case slices.Contains(context, from):
			file(from)
		default:
			s.unsure = append(s.unsure, dst)
		}
	}
}

func main() {
	root = os.Args[1]
	var dockerfiles []string
	err := filepath.WalkDir(root, func(full string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, full)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		files[rel] = true
		for dir := path.Dir(rel); dir != "."; dir = path.Dir(dir) {
			dirs[dir] = true
		}
		base := path.Base(rel)
		if !strings.HasSuffix(base, ".dockerignore") && (base == "Dockerfile" || base == "Containerfile" ||
			strings.HasPrefix(base, "Dockerfile.") || strings.HasSuffix(base, ".Dockerfile") || strings.HasSuffix(base, ".dockerfile")) {
			dockerfiles = append(dockerfiles, rel)
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	gitlab()
	slices.Sort(dockerfiles)
	for _, name := range dockerfiles {
		docker(name)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}
