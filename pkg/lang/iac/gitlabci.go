package iac

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// GitLabPipeline is what the CI files of one repository write: the links
// between jobs and files, and the variable names each job's configuration
// writes. Nothing is run or fetched, and no variable value is reported.
type GitLabPipeline struct {
	Root string `json:"root"`
	// Complete is false while any part of the pipeline was not read. A link
	// or a job may then be missing or overridden.
	Complete bool            `json:"complete"`
	Files    []string        `json:"files"`
	Links    []GitLabLink    `json:"links"`
	Jobs     []GitLabJob     `json:"jobs"`
	Unknowns []GitLabUnknown `json:"unknowns"`
}

// GitLabLink is one include, extends, needs, dependencies, !reference or
// trigger. From is the job or hidden template, empty for an include.
// State is resolved, conditional, absent or unknown.
type GitLabLink struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	From   string `json:"from"`
	Kind   string `json:"kind"`
	Target string `json:"target"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

// GitLabVariable is a name written as $NAME, ${NAME} or %NAME%. Source is
// declared (a variables: key that applies to the job), predefined (a CI_ or
// GITLAB_ prefix), script-assigned or not-in-files.
type GitLabVariable struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

// GitLabJob is one job after include, extends and !reference. Complete false
// means the job may read more variables than listed, for the Reasons given.
type GitLabJob struct {
	Name      string           `json:"name"`
	Path      string           `json:"path"`
	Line      int              `json:"line"`
	Variables []GitLabVariable `json:"variables"`
	Complete  bool             `json:"complete"`
	Reasons   []string         `json:"reasons"`
}

// GitLabUnknown is a part of the pipeline that was not read.
type GitLabUnknown struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Reason string `json:"reason"`
}

const (
	gitlabMaxFileBytes = 2 << 20
	gitlabMaxIncludes  = 150
	gitlabMaxNodes     = 200_000
	gitlabMaxDepth     = 100
	gitlabMaxExtends   = 11
	// gitlabMaxWork bounds merged keys, visited values, scanned bytes (64 to
	// a unit) and reported names over the whole read.
	gitlabMaxWork = 2_000_000
)

var (
	gitlabVariable = regexp.MustCompile(`\$\$|\\\$|\$(?:env:)?([a-zA-Z_]\w*)|\$\{(?:env:)?([a-zA-Z_]\w*)|%([a-zA-Z_]\w*)%`)
	gitlabAssigned = regexp.MustCompile(`(?m)(?:^|[;&|({]|\b(?:do|then|else|export|local|readonly)\s)\s*([a-zA-Z_]\w*)\+?=|\bfor\s+([a-zA-Z_]\w*)\s+in\b|\bread\s+(?:-\w+\s+)*([a-zA-Z_]\w*)`)
	gitlabSecret   = regexp.MustCompile(`(?i)token|pass|pwd|secret|key|cred|auth|(^|_)pat(_|$)`)
	// gitlabUserinfo is a URL that carries a password.
	gitlabUserinfo = regexp.MustCompile(`://[^/\s:]*:[^/\s]*@`)
)

// gitlabReserved are the top-level keys that are not jobs.
var gitlabReserved = []string{"after_script", "before_script", "cache", "default", "image", "include",
	"services", "spec", "stages", "types", "variables", "workflow"}

// gitlabDefaults are the keys a job takes from default: or the top level.
var gitlabDefaults = []string{"after_script", "artifacts", "before_script", "cache", "hooks", "id_tokens",
	"image", "interruptible", "retry", "services", "tags", "timeout"}

// glNode is a YAML value with the file and line that wrote it.
type glNode struct {
	kind string // map, seq, scalar, ref
	str  string
	keys []string
	vals map[string]*glNode
	seq  []*glNode
	file string
	line int
}

func (n *glNode) get(key string) *glNode {
	if n == nil || n.kind != "map" {
		return nil
	}
	return n.vals[key]
}

func (n *glNode) set(key string, v *glNode) {
	if _, ok := n.vals[key]; !ok {
		n.keys = append(n.keys, key)
	}
	n.vals[key] = v
}

// spend takes n units of work and reports whether the read may go on.
func (r *glReader) spend(n int) bool {
	r.work += n
	if r.work <= gitlabMaxWork && r.ctx.Err() == nil {
		return true
	}
	if !r.exhausted {
		r.exhausted = true
		r.unknown(r.out.Root, 0, "expansion-limit")
	}
	return false
}

// merge is GitLab's deep_merge: maps merge key by key and anything else is
// replaced by the later value.
func (r *glReader) merge(base, over *glNode) *glNode {
	if base == nil || over == nil || base.kind != "map" || over.kind != "map" {
		return over
	}
	if !r.spend(len(base.keys) + len(over.keys)) {
		return over
	}
	out := &glNode{kind: "map", vals: map[string]*glNode{}, file: over.file, line: over.line}
	for _, k := range base.keys {
		out.set(k, base.vals[k])
	}
	for _, k := range over.keys {
		out.set(k, r.merge(out.vals[k], over.vals[k]))
	}
	return out
}

type glReader struct {
	ctx      context.Context
	fsys     fs.FS
	out      *GitLabPipeline
	nodes    int
	includes int
	open     map[string]bool
	seen     map[string]bool
	// unread is set when a part of the pipeline was not read; conditional when
	// a file was included under rules.
	unread      bool
	conditional bool
	work        int
	exhausted   bool
	// scans holds what each string already read as, so a string many jobs
	// share through an alias is scanned once.
	scans map[glScanKey]glFound
	// sure holds the top-level keys written by a file included without rules.
	sure map[string]bool
}

// ReadGitLabCI reads the pipeline whose root file is root, following local
// includes inside fsys. A remote, project, template or component include is
// never fetched: it reads as an unknown link and leaves the result incomplete.
// The error is set only when the root file cannot be opened or ctx ends.
func ReadGitLabCI(ctx context.Context, fsys fs.FS, root string) (*GitLabPipeline, error) {
	if !fs.ValidPath(root) {
		return nil, errors.New("iac: invalid GitLab CI path")
	}
	f, err := fsys.Open(root)
	if err != nil {
		return nil, fmt.Errorf("iac: GitLab CI file: %w", err)
	}
	_ = f.Close()
	r := &glReader{ctx: ctx, fsys: fsys, open: map[string]bool{}, scans: map[glScanKey]glFound{}, seen: map[string]bool{}, sure: map[string]bool{},
		out: &GitLabPipeline{Root: root, Files: []string{}, Links: []GitLabLink{}, Jobs: []GitLabJob{}, Unknowns: []GitLabUnknown{}}}
	merged := r.file(root, false)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if merged != nil {
		r.pipeline(merged)
	}
	r.out.Complete = !r.unread && !r.conditional && len(r.out.Unknowns) == 0
	for f := range r.seen {
		r.out.Files = append(r.out.Files, f)
	}
	slices.Sort(r.out.Files)
	slices.SortFunc(r.out.Links, func(a, b GitLabLink) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.From, b.From),
			cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Target, b.Target))
	})
	r.out.Links = slices.Compact(r.out.Links)
	slices.SortFunc(r.out.Jobs, func(a, b GitLabJob) int { return cmp.Compare(a.Name, b.Name) })
	slices.SortFunc(r.out.Unknowns, func(a, b GitLabUnknown) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Reason, b.Reason))
	})
	r.out.Unknowns = slices.Compact(r.out.Unknowns)
	return r.out, nil
}

func (r *glReader) unknown(file string, line int, reason string) {
	r.unread = true
	r.out.Unknowns = append(r.out.Unknowns, GitLabUnknown{Path: file, Line: line, Reason: reason})
}

// parse returns the configuration document of one file, nil when it was not
// read. A first document holding spec: is a component or input header.
func (r *glReader) parse(name string) *glNode {
	f, err := r.fsys.Open(name)
	if err != nil {
		r.unknown(name, 0, "unreadable")
		return nil
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		r.unknown(name, 0, "unreadable")
		return nil
	}
	src, err := io.ReadAll(io.LimitReader(f, gitlabMaxFileBytes+1))
	switch {
	case err != nil:
		r.unknown(name, 0, "unreadable")
		return nil
	case len(src) > gitlabMaxFileBytes:
		r.unknown(name, 0, "file-too-large")
		return nil
	}
	r.seen[name] = true
	dec := yaml.NewDecoder(bytes.NewReader(src))
	var docs []*yaml.Node
	for {
		var doc yaml.Node
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// The decoder's message can quote the file, so it is not reported.
			r.unknown(name, 0, "syntax-error")
			return nil
		}
		if len(doc.Content) == 1 && doc.Content[0].Tag != "!!null" {
			docs = append(docs, doc.Content[0])
		}
		if len(docs) > 2 {
			break
		}
	}
	if len(docs) == 2 && docs[0].Kind == yaml.MappingNode && glHasKey(docs[0], "spec") {
		docs = docs[1:]
	}
	if len(docs) == 0 {
		return &glNode{kind: "map", vals: map[string]*glNode{}, file: name, line: 1}
	}
	if len(docs) > 1 || docs[0].Kind != yaml.MappingNode {
		r.unknown(name, docs[0].Line, "not-a-mapping")
		return nil
	}
	n, ok := r.convert(name, docs[0], 0)
	if !ok {
		r.unknown(name, 0, "expansion-limit")
		return nil
	}
	return n
}

func glHasKey(m *yaml.Node, key string) bool {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return true
		}
	}
	return false
}

// convert expands aliases and merge keys under a node budget.
func (r *glReader) convert(file string, y *yaml.Node, depth int) (*glNode, bool) {
	r.nodes++
	if r.nodes > gitlabMaxNodes || depth > gitlabMaxDepth {
		return nil, false
	}
	n := &glNode{file: file, line: y.Line}
	switch y.Kind {
	case yaml.AliasNode:
		return r.convert(file, y.Alias, depth+1)
	case yaml.ScalarNode:
		n.kind, n.str = "scalar", y.Value
	case yaml.SequenceNode:
		n.kind = "seq"
		if y.Tag == "!reference" {
			n.kind = "ref"
		}
		for _, c := range y.Content {
			v, ok := r.convert(file, c, depth+1)
			if !ok {
				return nil, false
			}
			n.seq = append(n.seq, v)
		}
	case yaml.MappingNode:
		n.kind, n.vals = "map", map[string]*glNode{}
		var merged []*glNode
		own := map[string]*glNode{}
		var order []string
		for i := 0; i+1 < len(y.Content); i += 2 {
			k := y.Content[i]
			v, ok := r.convert(file, y.Content[i+1], depth+1)
			if !ok {
				return nil, false
			}
			switch {
			case k.Tag == "!!merge":
				if v.kind == "seq" {
					// The first of several merged maps wins.
					for _, m := range slices.Backward(v.seq) {
						merged = append(merged, m)
					}
				} else {
					merged = append(merged, v)
				}
			default:
				if k.Kind == yaml.AliasNode {
					k = k.Alias
				}
				if _, dup := own[k.Value]; !dup {
					order = append(order, k.Value)
				}
				// A job's line is its key's line.
				v.line = cmp.Or(k.Line, v.line)
				own[k.Value] = v
			}
		}
		for _, m := range merged {
			for _, k := range m.keys {
				n.set(k, m.vals[k])
			}
		}
		for _, k := range order {
			n.set(k, own[k])
		}
	default:
		n.kind = "scalar"
	}
	return n, true
}

// file reads one file and everything it includes, merged as GitLab merges
// them: includes in order, then the file's own keys over them.
func (r *glReader) file(name string, conditional bool) *glNode {
	if r.ctx.Err() != nil {
		return nil
	}
	doc := r.parse(name)
	if doc == nil {
		return nil
	}
	if !conditional {
		for _, k := range doc.keys {
			r.sure[k] = true
		}
	}
	r.open[name] = true
	defer delete(r.open, name)
	var acc *glNode = &glNode{kind: "map", vals: map[string]*glNode{}, file: name, line: 1}
	if inc := doc.get("include"); inc != nil {
		entries := []*glNode{inc}
		if inc.kind == "seq" {
			entries = inc.seq
		}
		for _, e := range entries {
			for _, child := range r.include(name, e, conditional) {
				acc = r.merge(acc, child)
			}
		}
	}
	own := &glNode{kind: "map", vals: map[string]*glNode{}, file: name, line: doc.line}
	for _, k := range doc.keys {
		if k != "include" {
			own.set(k, doc.vals[k])
		}
	}
	return r.merge(acc, own)
}

func (r *glReader) link(n *glNode, from, kind, target, state, reason string) {
	r.out.Links = append(r.out.Links, GitLabLink{Path: n.file, Line: n.line, From: from, Kind: kind,
		Target: target, State: state, Reason: reason})
}

// glRemote drops the parts of a URL that can carry a credential.
func glRemote(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || strings.Contains(u.Path, "@") {
		return "(withheld)"
	}
	u.User, u.RawQuery, u.Fragment, u.ForceQuery = nil, "", "", false
	return u.String()
}

func glScalar(n *glNode) string {
	if n == nil || n.kind != "scalar" {
		return ""
	}
	return n.str
}

func glStrings(n *glNode) []*glNode {
	switch {
	case n == nil:
		return nil
	case n.kind == "seq":
		return n.seq
	default:
		return []*glNode{n}
	}
}

func (r *glReader) include(from string, e *glNode, conditional bool) []*glNode {
	local, remote := e.get("local"), e.get("remote")
	if e.kind == "scalar" {
		if strings.Contains(e.str, "://") {
			remote = e
		} else {
			local = e
		}
	}
	ruled := e.get("rules") != nil
	conditional = conditional || ruled
	r.conditional = r.conditional || ruled
	unread := func(kind, target, reason string) {
		r.link(e, "", kind, target, "unknown", reason)
		r.unknown(from, e.line, reason)
	}
	switch {
	case local != nil && local.kind == "scalar":
		return r.local(from, e, local.str, "include-local", "", conditional)
	case remote != nil:
		unread("include-remote", glRemote(glScalar(remote)), "remote")
	case e.get("project") != nil:
		suffix := ""
		if ref := glScalar(e.get("ref")); ref != "" {
			suffix = "@" + ref
		}
		for _, f := range glStrings(e.get("file")) {
			unread("include-project", glScalar(e.get("project"))+":"+strings.TrimPrefix(glScalar(f), "/")+suffix, "other-project")
		}
	case e.get("template") != nil:
		unread("include-template", glScalar(e.get("template")), "gitlab-template")
	case e.get("component") != nil:
		// A component is host/path@version. A URL there can carry a credential.
		written := glScalar(e.get("component"))
		at := strings.Index(written, "@")
		if strings.Contains(written, "://") || strings.Contains(written, "?") ||
			(at >= 0 && strings.Contains(written[:at], ":")) {
			written = "(withheld)"
		}
		unread("include-component", written, "component")
	case e.get("artifact") != nil:
		unread("include-artifact", glScalar(e.get("artifact")), "generated-artifact")
	default:
		unread("include", "", "unreadable-include")
	}
	return nil
}

// local resolves one local include, with GitLab's wildcards: * stays inside a
// directory and ** crosses them.
func (r *glReader) local(from string, at *glNode, written, kind, job string, conditional bool) []*glNode {
	target := strings.TrimLeft(written, "/")
	if strings.ContainsAny(target, "$") {
		r.link(at, job, kind, target, "unknown", "variable-in-path")
		r.unknown(from, at.line, "variable-in-path")
		return nil
	}
	matches := []string{target}
	if strings.Contains(target, "*") {
		expr := regexp.QuoteMeta(target)
		expr = strings.ReplaceAll(expr, `\*\*`, `.*`)
		expr = strings.ReplaceAll(expr, `\*`, `[^/]*`)
		re, err := regexp.Compile("^" + expr + "$")
		if err != nil {
			r.link(at, job, kind, target, "unknown", "bad-pattern")
			r.unknown(from, at.line, "bad-pattern")
			return nil
		}
		var complete bool
		if matches, complete = r.match(re); !complete {
			r.link(at, job, kind, target, "unknown", "tree-limit")
			r.unknown(from, at.line, "tree-limit")
			return nil
		}
		matches = slices.DeleteFunc(matches, func(m string) bool { return m == from })
		if len(matches) == 0 {
			r.link(at, job, kind, target, "absent", "no-match")
		}
	}
	var out []*glNode
	for _, m := range matches {
		info, err := fs.Stat(r.fsys, m)
		ext := strings.ToLower(path.Ext(m))
		switch {
		case !fs.ValidPath(m) || err != nil || info.IsDir():
			// A path the tree does not hold is an error in GitLab, unless it
			// could not be looked at.
			if fs.ValidPath(m) && err != nil && !errors.Is(err, fs.ErrNotExist) {
				r.link(at, job, kind, m, "unknown", "unreadable")
				r.unknown(from, at.line, "unreadable")
				continue
			}
			r.link(at, job, kind, m, "absent", "no-such-file")
			r.unread = true
		case ext != ".yml" && ext != ".yaml":
			r.link(at, job, kind, m, "absent", "not-yaml")
			r.unread = true
		case r.open[m]:
			r.link(at, job, kind, m, "unknown", "include-cycle")
			r.unknown(from, at.line, "include-cycle")
		case r.includes >= gitlabMaxIncludes:
			r.link(at, job, kind, m, "unknown", "include-limit")
			r.unknown(from, at.line, "include-limit")
		default:
			state, reason := "resolved", ""
			if conditional && kind == "include-local" {
				state, reason = "conditional", "include-rules"
			}
			r.link(at, job, kind, m, state, reason)
			if kind != "include-local" {
				continue
			}
			r.includes++
			if n := r.file(m, conditional); n != nil {
				out = append(out, n)
			}
		}
	}
	return out
}

func (r *glReader) match(re *regexp.Regexp) ([]string, bool) {
	var out []string
	visited := 0
	err := fs.WalkDir(r.fsys, ".", func(p string, d fs.DirEntry, err error) error {
		visited++
		switch {
		case err != nil || visited > 100_000 || r.ctx.Err() != nil:
			return fs.SkipAll
		case d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		case d.Type().IsRegular() && re.MatchString(p):
			out = append(out, p)
		}
		return nil
	})
	return out, err == nil && visited <= 100_000 && r.ctx.Err() == nil
}

// extend applies extends: as GitLab does, bases in order and then the job.
func (r *glReader) extend(root *glNode, name string, chain []string, memo map[string]*glNode, fail map[string]string) *glNode {
	if n, ok := memo[name]; ok {
		return n
	}
	n := root.vals[name]
	ext := n.get("extends")
	if ext == nil {
		memo[name] = n
		return n
	}
	chain = append(chain, name)
	acc := &glNode{kind: "map", vals: map[string]*glNode{}, file: n.file, line: n.line}
	for _, b := range glStrings(ext) {
		base := glScalar(b)
		switch {
		case root.get(base) == nil || root.get(base).kind != "map":
			fail[name] = "unresolved-extends"
		case slices.Contains(chain, base):
			fail[name] = "extends-cycle"
		case len(chain) > gitlabMaxExtends:
			fail[name] = "extends-depth"
		default:
			merged := r.extend(root, base, chain, memo, fail)
			if reason := fail[base]; reason != "" {
				fail[name] = reason
			}
			acc = r.merge(acc, merged)
		}
	}
	out := r.merge(acc, n)
	memo[name] = out
	return out
}

func (r *glReader) pipeline(root *glNode) {
	var names []string
	for _, k := range root.keys {
		if !slices.Contains(gitlabReserved, k) && root.vals[k].kind == "map" {
			names = append(names, k)
		}
	}
	memo, fail := map[string]*glNode{}, map[string]string{}
	// GitLab applies extends first and resolves !reference in the result.
	full := &glNode{kind: "map", vals: map[string]*glNode{}}
	for _, k := range root.keys {
		full.set(k, root.vals[k])
	}
	listed := map[string]bool{}
	for _, name := range names {
		if !r.spend(1) {
			return
		}
		listed[name] = true
		full.set(name, r.extend(root, name, nil, memo, fail))
	}
	for _, k := range root.keys {
		if !slices.Contains(gitlabReserved, k) && root.vals[k].kind == "ref" {
			r.unknown(root.vals[k].file, root.vals[k].line, "job-by-reference")
		}
		if strings.Contains(k, "$[[") {
			r.unknown(root.vals[k].file, root.vals[k].line, "interpolated-inputs")
		}
	}
	// found is how a name that was looked up reads.
	found := func(name string, ok bool) (string, string) {
		switch {
		case !ok && r.unread:
			return "unknown", "may-be-in-unread-include"
		case !ok:
			return "absent", ""
		case r.conditional && !r.sure[name]:
			return "conditional", "include-rules"
		default:
			return "resolved", ""
		}
	}
	isJob := func(name string) bool { return listed[name] && !strings.HasPrefix(name, ".") }
	for _, name := range names {
		if !r.spend(1) {
			return
		}
		written, job := root.vals[name], memo[name]
		for _, b := range glStrings(written.get("extends")) {
			base := glScalar(b)
			state, reason := found(base, listed[base])
			if f := fail[name]; f == "extends-cycle" || f == "extends-depth" {
				state, reason = "unknown", f
			}
			if strings.Contains(base, "$[[") {
				state, reason = "unknown", "interpolated-inputs"
			}
			r.link(b, name, "extends", base, state, reason)
		}
		r.needs(full, name, job, isJob, found)
		r.references(full, name, written, found, 0)
		if isJob(name) && slices.ContainsFunc([]string{"script", "run", "trigger", "extends", "stage"}, func(k string) bool { return job.get(k) != nil }) {
			r.variables(full, name, job, fail[name])
		}
	}
	for _, k := range gitlabReserved {
		// References are not read in an include, and spec is the header.
		if k != "include" && k != "spec" {
			r.references(full, k, root.get(k), found, 0)
		}
	}
}

func (r *glReader) needs(root *glNode, name string, job *glNode, isJob func(string) bool, found func(string, bool) (string, string)) {
	// ruled marks the links of a rules:needs, which holds only when its rule does.
	ruled := false
	local := func(at *glNode, kind, target string, optional bool) {
		if strings.Contains(target, "$") {
			r.link(at, name, kind, target, "unknown", "variable-in-name")
			return
		}
		// A parallel:matrix job can be needed as "name: [a, b]".
		base := target
		if i := strings.Index(base, ": ["); i > 0 && !isJob(base) {
			base = base[:i]
		}
		if i := strings.LastIndex(base, " "); i > 0 && !isJob(base) && r.instance(root, base[:i], base[i+1:]) {
			base = base[:i]
		}
		state, reason := found(base, isJob(base))
		if ruled && state == "resolved" {
			state, reason = "conditional", "rules-needs"
		}
		if optional && state == "absent" {
			reason = "optional"
		}
		r.link(at, name, kind, target, state, reason)
	}
	each := func(list *glNode) {
		for _, n := range r.flatten(root, list, 0) {
			switch {
			case n.kind == "scalar":
				local(n, "needs", n.str, false)
			case n.get("project") != nil:
				ref := glScalar(n.get("ref"))
				r.link(n, name, "needs", glScalar(n.get("project"))+":"+glScalar(n.get("job"))+"@"+ref, "unknown", "other-project")
			case n.get("pipeline") != nil:
				r.link(n, name, "needs", cmp.Or(glScalar(n.get("job")), glScalar(n.get("pipeline"))), "unknown", "other-pipeline")
			case n.get("job") != nil:
				local(n, "needs", glScalar(n.get("job")), glScalar(n.get("optional")) == "true")
			}
		}
	}
	each(job.get("needs"))
	for _, n := range r.flatten(root, job.get("dependencies"), 0) {
		if n.kind == "scalar" {
			local(n, "dependencies", n.str, false)
		}
	}
	ruled = true
	for _, rule := range r.flatten(root, job.get("rules"), 0) {
		each(rule.get("needs"))
	}
	trigger := r.deref(root, job.get("trigger"))
	if trigger == nil {
		return
	}
	project := trigger.get("project")
	if trigger.kind == "scalar" {
		project = trigger
	}
	if project != nil {
		r.link(project, name, "trigger-project", glScalar(project), "unknown", "other-project")
	}
	for _, inc := range r.flatten(root, trigger.get("include"), 0) {
		switch {
		case inc.kind == "scalar" && strings.Contains(inc.str, "://"):
			r.link(inc, name, "trigger-include", glRemote(inc.str), "unknown", "remote")
		case inc.kind == "scalar" || inc.get("local") != nil:
			written := inc.str
			if inc.kind != "scalar" {
				written = glScalar(inc.get("local"))
			}
			// A child pipeline's file is a link; it is not merged here, so an
			// unread one hides no name of this pipeline.
			before := r.unread
			r.local(inc.file, inc, written, "trigger-include", name, false)
			r.unread = before
		case inc.get("artifact") != nil:
			r.link(inc, name, "trigger-include", glScalar(inc.get("artifact")), "unknown", "generated-artifact")
		default:
			r.link(inc, name, "trigger-include", "", "unknown", "not-a-local-file")
		}
	}
}

// deref follows a value that is itself a !reference. An unresolved one is nil
// and leaves the pipeline incomplete.
func (r *glReader) deref(root, n *glNode) *glNode {
	for range 10 {
		if n == nil || n.kind != "ref" {
			return n
		}
		target, _ := glLookup(root, n)
		if target == nil {
			break
		}
		n = target
	}
	if n != nil {
		r.unknown(n.file, n.line, "unresolved-reference")
	}
	return nil
}

// flatten lists the items of a value, through references and nested lists.
func (r *glReader) flatten(root, n *glNode, depth int) []*glNode {
	n = r.deref(root, n)
	if n == nil || depth > 10 || !r.spend(1) {
		return nil
	}
	if n.kind != "seq" {
		return []*glNode{n}
	}
	var out []*glNode
	for _, v := range n.seq {
		out = append(out, r.flatten(root, v, depth+1)...)
	}
	return out
}

// instance reports whether suffix names one of the "i/N" copies of a job with
// parallel: N.
func (r *glReader) instance(root *glNode, name, suffix string) bool {
	i, n, ok := strings.Cut(suffix, "/")
	index, err := strconv.Atoi(i)
	total, err2 := strconv.Atoi(n)
	return ok && err == nil && err2 == nil && index >= 1 && index <= total &&
		glScalar(root.get(name).get("parallel")) == n
}

// glLookup follows a !reference path, through other references on the way.
func glLookup(root *glNode, ref *glNode) (*glNode, string) {
	parts := []string{}
	for _, p := range ref.seq {
		parts = append(parts, glScalar(p))
	}
	return glFollow(root, parts, 0), strings.Join(parts, ".")
}

func glFollow(root *glNode, parts []string, depth int) *glNode {
	cur := root
	for _, p := range parts {
		if cur != nil && cur.kind == "ref" && depth < 10 {
			var next []string
			for _, q := range cur.seq {
				next = append(next, glScalar(q))
			}
			cur = glFollow(root, next, depth+1)
		}
		cur = cur.get(p)
	}
	return cur
}

func (r *glReader) references(root *glNode, from string, n *glNode, found func(string, bool) (string, string), depth int) {
	if n == nil || depth > gitlabMaxDepth {
		return
	}
	if n.kind == "ref" {
		// The path is read after include and extends, as GitLab resolves it.
		target, text := glLookup(root, n)
		first := ""
		if len(n.seq) > 0 {
			first = glScalar(n.seq[0])
		}
		state, reason := found(first, target != nil)
		// A conditional include can add or replace any key under a name.
		if r.conditional && state != "unknown" {
			state, reason = "conditional", "include-rules"
		}
		r.link(n, from, "reference", text, state, reason)
		return
	}
	for _, k := range n.keys {
		r.references(root, from, n.vals[k], found, depth+1)
	}
	for _, v := range n.seq {
		r.references(root, from, v, found, depth+1)
	}
}

type glScan struct {
	r       *glReader
	root    *glNode
	names   map[string]bool
	assign  map[string]bool
	reasons map[string]bool
	budget  int
}

// walk collects the names written under n. key is the nearest mapping key.
func (s *glScan) walk(n *glNode, key string, script bool, depth int) {
	s.budget--
	if n == nil {
		return
	}
	if s.budget < 0 || depth > gitlabMaxDepth || !s.r.spend(1) {
		s.reasons["expansion-limit"] = true
		return
	}
	switch n.kind {
	case "ref":
		target, _ := glLookup(s.root, n)
		if target == nil {
			s.reasons["unresolved-reference"] = true
		}
		s.walk(target, key, script, depth+1)
	case "seq":
		for _, v := range n.seq {
			s.walk(v, key, script, depth+1)
		}
	case "map":
		for _, k := range n.keys {
			v := n.vals[k]
			// expand: false keeps the text as written.
			if glScalar(v.get("expand")) == "false" {
				continue
			}
			sub := script || k == "script" || k == "before_script" || k == "after_script" || k == "run"
			next := k
			if key == "variables" && k == "value" {
				next = key
			}
			// What lies under a secret is secret too: its long form holds a value: key.
			if key == "secret" || (key == "variables" || key == "matrix") && (gitlabSecret.MatchString(k) || gitlabUserinfo.MatchString(cmp.Or(glScalar(v), glScalar(v.get("value"))))) {
				next = "secret"
			}
			s.walk(v, next, sub, depth+1)
		}
	case "scalar":
		cacheKey := glScanKey{text: n.str, script: script, secret: key == "secret"}
		got, ok := s.r.scans[cacheKey]
		if !ok {
			if !s.r.spend(1 + len(n.str)/16) {
				s.reasons["expansion-limit"] = true
				return
			}
			got = glRead(n.str, script, key == "secret")
			s.r.scans[cacheKey] = got
		}
		if !s.r.spend(len(got.names) + len(got.assigned)) {
			return
		}
		for _, name := range got.names {
			s.names[name] = true
		}
		for _, name := range got.assigned {
			s.assign[name] = true
		}
		for _, reason := range got.reasons {
			s.reasons[reason] = true
		}
	}
}

type glScanKey struct {
	text           string
	script, secret bool
}

type glFound struct{ names, assigned, reasons []string }

// glRead is what one written string reads.
func glRead(written string, script, secret bool) glFound {
	var out glFound
	text := written
	if script {
		var quoted bool
		if text, quoted = glUnquoted(text); quoted {
			out.reasons = append(out.reasons, "single-quoted-text-not-read")
		}
	}
	if strings.Contains(written, "$[[") {
		out.reasons = append(out.reasons, "interpolated-inputs")
	}
	found := gitlabVariable.FindAllStringSubmatch(text, -1)
	if secret {
		// A literal secret can hold a $ of its own, so a name is read only
		// from a value that is nothing but one reference.
		whole := gitlabVariable.FindStringSubmatch(written)
		if len(found) != 1 || len(whole) == 0 || (written != whole[0] && written != whole[0]+"}") {
			if len(found) > 0 {
				out.reasons = append(out.reasons, "secret-value-not-read")
			}
			return out
		}
	}
	names, assigned, reasons := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, m := range found {
		// $$ is GitLab's literal dollar; what a shell then reads is not
		// decided here.
		switch {
		case m[0] == "$$":
			reasons["escaped-dollar"] = true
		case m[3] != "" && script:
			reasons["percent-form-in-script"] = true
		default:
			if name := cmp.Or(m[1], m[2], m[3]); name != "" {
				names[name] = true
			}
		}
	}
	if script {
		for _, m := range gitlabAssigned.FindAllStringSubmatch(text, -1) {
			assigned[cmp.Or(m[1], m[2], m[3])] = true
		}
	}
	out.names, out.assigned = slices.Sorted(maps.Keys(names)), slices.Sorted(maps.Keys(assigned))
	out.reasons = append(out.reasons, slices.Sorted(maps.Keys(reasons))...)
	return out
}

// glUnquoted blanks the single-quoted spans of a shell text, which a shell
// does not expand and which often hold a literal password.
func glUnquoted(s string) (string, bool) {
	out := []byte(s)
	double, comment, found := false, false, false
	for i := 0; i < len(out); i++ {
		switch c := out[i]; {
		case c == '\n':
			comment = false
		case comment:
		case c == '\\':
			i++
		case c == '"':
			double = !double
		case c == '#' && !double && (i == 0 || out[i-1] == ' ' || out[i-1] == '\t' || out[i-1] == '\n'):
			comment = true
		case c == '\'' && !double:
			end := strings.IndexByte(s[i+1:], '\'')
			if end < 0 {
				return string(out), found
			}
			for j := i + 1; j <= i+end; j++ {
				found = found || out[j] == '$'
				out[j] = ' '
			}
			i += end + 1
		}
	}
	return string(out), found
}

func (r *glReader) variables(root *glNode, name string, job *glNode, failed string) {
	s := &glScan{r: r, root: root, names: map[string]bool{}, assign: map[string]bool{}, reasons: map[string]bool{},
		budget: 20_000}
	if failed != "" {
		s.reasons[failed] = true
	}
	if r.unread {
		s.reasons["unresolved-include"] = true
	}
	if r.conditional {
		s.reasons["conditional-include"] = true
	}
	inherit := func(kind, key string) bool {
		v := job.get("inherit").get(kind)
		switch {
		case v == nil:
			return true
		case v.kind == "seq":
			return slices.ContainsFunc(v.seq, func(n *glNode) bool { return glScalar(n) == key })
		default:
			return glScalar(v) != "false"
		}
	}
	effective := &glNode{kind: "map", vals: map[string]*glNode{}}
	defaults := r.deref(root, root.get("default"))
	for _, k := range gitlabDefaults {
		v := defaults.get(k)
		if v == nil {
			v = root.get(k)
		}
		if v != nil && inherit("default", k) {
			effective.set(k, v)
		}
	}
	declared := map[string]bool{}
	variables := &glNode{kind: "map", vals: map[string]*glNode{}}
	if g := r.deref(root, root.get("variables")); g != nil && r.spend(len(g.keys)) {
		for _, k := range g.keys {
			if inherit("variables", k) {
				variables.set(k, g.vals[k])
			}
		}
	}
	for _, k := range job.keys {
		if k != "variables" && k != "extends" && k != "needs" && k != "dependencies" && k != "inherit" {
			effective.set(k, job.vals[k])
		}
	}
	if v := r.deref(root, job.get("variables")); v != nil {
		variables = r.merge(variables, v)
	}
	if variables.kind == "map" {
		for _, k := range variables.keys {
			declared[k] = true
		}
	}
	effective.set("variables", variables)
	// Rules and a parallel matrix define variables too.
	for _, list := range []*glNode{job.get("rules"), root.get("workflow").get("rules")} {
		for _, rule := range r.flatten(root, list, 0) {
			if v := r.deref(root, rule.get("variables")); v != nil && r.spend(len(v.keys)) {
				for _, k := range v.keys {
					declared[k] = true
				}
			}
		}
	}
	for _, m := range r.flatten(root, job.get("parallel").get("matrix"), 0) {
		for _, k := range m.keys {
			declared[k] = true
		}
	}
	for _, k := range effective.keys {
		script := k == "script" || k == "before_script" || k == "after_script" || k == "run"
		s.walk(effective.vals[k], k, script, 0)
		if script {
			s.reasons["program-may-read-environment"] = true
		}
	}
	if job.get("trigger") != nil {
		s.reasons["downstream-pipeline-not-read"] = true
	}
	out := GitLabJob{Name: name, Path: job.file, Line: job.line, Variables: []GitLabVariable{}, Reasons: []string{}}
	for v := range s.names {
		if !r.spend(1) {
			break
		}
		source := "not-in-files"
		switch {
		case declared[v]:
			source = "declared"
		case strings.HasPrefix(v, "CI_") || strings.HasPrefix(v, "GITLAB_") || v == "CI":
			source = "predefined"
		case s.assign[v]:
			source = "script-assigned"
		}
		out.Variables = append(out.Variables, GitLabVariable{Name: v, Source: source})
	}
	slices.SortFunc(out.Variables, func(a, b GitLabVariable) int { return cmp.Compare(a.Name, b.Name) })
	if r.exhausted {
		s.reasons["expansion-limit"] = true
	}
	for reason := range s.reasons {
		out.Reasons = append(out.Reasons, reason)
	}
	slices.Sort(out.Reasons)
	out.Complete = len(out.Reasons) == 0
	r.out.Jobs = append(r.out.Jobs, out)
}
