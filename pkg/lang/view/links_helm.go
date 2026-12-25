package view

import (
	"bytes"
	"path"
	"slices"
	"strings"
	"text/template/parse"

	"gopkg.in/yaml.v3"
)

const (
	helmValuesFamily = "helm-values"
	// helmPathLimit bounds a path grown through variables.
	helmPathLimit = 64
	// helmIncludeLimit bounds the define bodies open at once.
	helmIncludeLimit = 8
)

// NeedsSource reports whether Links reads the bytes of the file at name, so
// its caller sets FileResult.Src. Helm templates, Makefiles, Taskfiles,
// .gitignore, .gitmodules, tsconfig*.json, workflows, action files, Go templates, Go files, HTML pages, CSS files, scripts, SVG files, package.json, pyproject.toml, go.mod, .tf files, Python files and each file that may hold a Kubernetes List do.
// Without the bytes, the selector of a Service inside a List has no row.
func NeedsSource(name string) bool {
	base := path.Base(name)
	return helmTemplate(name) || k8sManifestName(name) || isMakefileName(name) || isTaskfileName(name) || base == ".gitignore" || base == ".gitmodules" || base == "package.json" || isTSConfigName(name) || base == "pyproject.toml" || base == "go.mod" || goTemplateExt(name) || templFile(name) || path.Ext(name) == ".go" || path.Ext(name) == ".tf" || path.Ext(name) == ".py" || isWorkflowName(name) || htmlPage(name) || cssSheet(name) || cssScript(name) || cssMarkup(name)
}

func helmTemplate(name string) bool {
	return strings.HasPrefix(name, "templates/") || strings.Contains(name, "/templates/")
}

// helmValuesLinks links each template of a chart to the keys of the chart's
// values.yaml that it reads. A chart is a directory with a Chart.yaml. A site
// whose keys only a render decides is unknown.
//
// A subchart under charts/ also takes values from each parent: the parent's
// key under the dependency's alias or name, and the parent's global keys. Both
// files that declare a key get a row, because the parent's value wins only
// where the render is given no other one.
//
// The family is experimental. A link means that the template writes this read,
// not that a change to the key renders differently. A condition can turn the
// read off. A link is marked off_by_default where every site of its key in that
// file sits under a condition that the chart's default values make false. A
// condition that they do not decide marks nothing. A declared key is a
// candidate, never linked.
func helmValuesLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	return helmValuesReads(files, byPath, out, nil)
}

// helmValuesReads is helmValuesLinks that also sets in roots, unless it is nil,
// each template that uses the top object whole. Such a use reads every value
// and links no key.
func helmValuesReads(files []FileResult, byPath map[string][]FileResult, out []Link, roots map[string]bool) []Link {
	parsed := map[string]map[string]*parse.Tree{}
	defines := map[string]map[string][]*parse.Tree{} // by chart
	defaults := map[string]*helmDefaults{}           // by chart
	for _, file := range files {
		if !helmTemplate(file.Path) {
			continue
		}
		chart, ok := helmChart(file.Path, byPath)
		if !ok {
			continue
		}
		if defines[chart] == nil {
			defines[chart] = helmDefines(chart, files, parsed)
			defaults[chart] = helmChartDefaults(chart, files, byPath, defines[chart], parsed)
		}
		w := &helmWalk{file: file.Path, src: file.Src, defines: defines[chart], seen: map[helmSite]bool{}, walked: map[helmVisit]int{}, defaults: defaults[chart], live: map[string]bool{}}
		w.valuesFile, w.declared, w.reason = helmValues(path.Join(chart, "values.yaml"), byPath)
		w.parents = helmParents(chart, byPath)
		switch {
		case file.Err != "":
			w.add(0, "", "unreadable")
		case file.Src != nil:
			w.parse(parsed)
		}
		if w.root && roots != nil {
			roots[file.Path] = true
		}
		out = append(out, helmGuardMarks(w.out, w.live, w.hidden, w.opaque)...)
	}
	return out
}

// helmChart is the nearest directory above name's templates directory that
// holds a Chart.yaml.
func helmChart(name string, byPath map[string][]FileResult) (string, bool) {
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if path.Base(dir) == "templates" {
			if chart := path.Dir(dir); len(byPath[path.Join(chart, "Chart.yaml")]) > 0 {
				return chart, true
			}
		}
	}
	return "", false
}

// helmValues is the declared keys of one values file, or why they are unknown.
func helmValues(name string, byPath map[string][]FileResult) (string, map[string]bool, string) {
	matches := byPath[name]
	switch {
	case len(matches) == 0:
		return name, nil, "target-not-in-tree"
	case len(matches) > 1:
		return name, nil, "ambiguous"
	case unreadableLinkFile(matches[0]):
		return name, nil, "unreadable"
	}
	declared := map[string]bool{}
	for _, symbol := range matches[0].Result.Symbols {
		declared[symbol.Key] = true
	}
	return name, declared, ""
}

// helmParent is one place a chart above a subchart may set its values.
type helmParent struct {
	valuesFile string
	// prefix is the path of the subchart's values in this file.
	prefix   string
	declared map[string]bool
	// reason says why the keys this file sets are unknown.
	reason string
}

// helmParents lists, nearest first, the values of each chart that holds chart
// under charts/. A subchart takes a parent's key under its alias, or its chart
// name when the parent names no alias, so two aliases give two entries.
func helmParents(chart string, byPath map[string][]FileResult) []helmParent {
	var out []helmParent
	prefixes := []string{""}
	for dir := chart; path.Base(path.Dir(dir)) == "charts"; {
		parent := path.Dir(path.Dir(dir))
		if len(byPath[path.Join(parent, "Chart.yaml")]) == 0 {
			break
		}
		keys, keyReason := helmKeys(parent, dir, byPath)
		var next []string
		for _, key := range keys {
			for _, below := range prefixes {
				next = append(next, strings.TrimSuffix(key+"."+below, "."))
			}
		}
		prefixes = next
		name, declared, reason := helmValues(path.Join(parent, "values.yaml"), byPath)
		// A parent with no values file declares nothing.
		if reason == "target-not-in-tree" {
			reason = ""
		}
		if reason == "" {
			reason = keyReason
		}
		for _, prefix := range prefixes {
			out = append(out, helmParent{name, prefix, declared, reason})
		}
		dir = parent
	}
	return out
}

// helmKeys is the keys a parent's values set the subchart in dir under.
func helmKeys(parent, dir string, byPath map[string][]FileResult) ([]string, string) {
	name, reason := path.Base(dir), ""
	if charts := byPath[path.Join(dir, "Chart.yaml")]; len(charts) == 1 {
		for _, symbol := range charts[0].Result.Symbols {
			if symbol.Kind == "HelmChart" {
				name = symbol.Name
			}
		}
	}
	var chart struct {
		Dependencies []struct {
			Name  string `yaml:"name"`
			Alias string `yaml:"alias"`
		} `yaml:"dependencies"`
	}
	matches := byPath[path.Join(parent, "Chart.yaml")]
	if len(matches) != 1 || matches[0].Src == nil || yaml.Unmarshal(matches[0].Src, &chart) != nil {
		return []string{name}, "unreadable"
	}
	var keys []string
	for _, dependency := range chart.Dependencies {
		if dependency.Name != name {
			continue
		}
		key := dependency.Alias
		if key == "" {
			key = dependency.Name
		}
		if !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}
	// Helm loads a chart under charts/ that no dependency names.
	if len(keys) == 0 {
		keys = []string{name}
	}
	slices.Sort(keys)
	return keys, reason
}

// helmParse is the file's templates by name, or nil when it does not parse.
// The file's own text has the empty name.
func helmParse(file FileResult, parsed map[string]map[string]*parse.Tree) map[string]*parse.Tree {
	if trees, ok := parsed[file.Path]; ok {
		return trees
	}
	trees := map[string]*parse.Tree{}
	tree := parse.New("")
	tree.Mode = parse.SkipFuncCheck
	if _, err := tree.Parse(string(file.Src), "", "", trees); err != nil {
		trees = nil
	}
	parsed[file.Path] = trees
	return trees
}

// helmDefines is every define of a chart and of its unpacked dependencies. A
// name maps to one body for each file that defines it.
func helmDefines(chart string, files []FileResult, parsed map[string]map[string]*parse.Tree) map[string][]*parse.Tree {
	prefix := ""
	if chart != "." {
		prefix = chart + "/"
	}
	defines := map[string][]*parse.Tree{}
	for _, file := range files {
		rest, ok := strings.CutPrefix(file.Path, prefix)
		dependency := strings.HasPrefix(rest, "charts/") && helmTemplate(rest)
		if !ok || file.Src == nil || !dependency && !strings.HasPrefix(rest, "templates/") {
			continue
		}
		for name, tree := range helmParse(file, parsed) {
			if name != "" {
				defines[name] = append(defines[name], tree)
			}
		}
	}
	return defines
}

type helmVisit struct {
	name, path string
	kind       helmKind
	line       int
	used       *bool
	off, blind bool
}

type helmSite struct {
	line        int
	key, reason string
	to          LinkEnd
}

type helmWalk struct {
	parents    []helmParent
	file       string
	src        []byte
	valuesFile string
	declared   map[string]bool
	reason     string // why no key of values can be looked up
	seen       map[helmSite]bool
	defines    map[string][]*parse.Tree
	stack      []string          // the defines being followed
	at         int               // the line of the include being followed, or 0
	walked     map[helmVisit]int // the least depth each body was walked at
	out        []Link
	defaults   *helmDefaults
	off        bool // the defaults turn off the place being walked
	blind      bool // the dot is a guess, so no condition is decided
	live       map[string]bool
	hidden     []string // keys a body that was not followed may read
	opaque     bool     // a live read of this file may reach any key
	root       bool     // the top object is used whole
}

// add records one link. An empty reason asks for the key to be looked up.
func (w *helmWalk) add(line int, key, reason string) {
	lookup := reason == "" && strings.HasPrefix(key, "values.")
	if reason == "" {
		reason = w.reason
	}
	if reason == "" && !helmDeclares(w.declared, key) {
		reason = "key-not-declared"
	}
	above := false
	if lookup {
		for _, parent := range w.parents {
			// A global key keeps its path in every chart.
			from := key
			if rest := strings.TrimPrefix(key, "values."); rest != "global" && !strings.HasPrefix(rest, "global.") {
				from = "values." + parent.prefix + "." + rest
			}
			switch {
			case parent.reason != "":
				w.record(line, key, parent.reason, nil)
			case helmDeclares(parent.declared, from):
				above = true
				w.record(line, key, "", &LinkEnd{Path: parent.valuesFile, Key: from})
			}
		}
	}
	// A key only a parent declares has no row of the chart's own.
	if above && (reason == "key-not-declared" || reason == "target-not-in-tree") {
		return
	}
	if reason == "" {
		w.record(line, key, "", &LinkEnd{Path: w.valuesFile, Key: key})
		return
	}
	w.record(line, key, reason, nil)
}

// helmDeclares reports whether key and every prefix of it are declared, so a
// dotted key is not read as a path.
func helmDeclares(declared map[string]bool, key string) bool {
	for i := len("values."); i <= len(key); i++ {
		if (i == len(key) || key[i] == '.') && !declared[key[:i]] {
			return false
		}
	}
	return true
}

func (w *helmWalk) record(line int, key, reason string, to *LinkEnd) {
	site := helmSite{line: line, key: key, reason: reason}
	if to != nil {
		site.to = *to
	}
	w.live[key] = w.live[key] || !w.off
	if w.seen[site] {
		return
	}
	w.seen[site] = true
	link := Link{
		Family: helmValuesFamily, Edge: "reads", From: LinkEnd{Path: w.file, Key: key},
		Strategy: "template-path", Line: line, Status: "unknown", Reason: reason,
	}
	if w.at > 0 {
		link.Strategy = "template-include"
	}
	if to != nil {
		link.Status, link.To = "candidate", to
	}
	w.out = append(w.out, link)
}

// line is where a site is reported: its own line, or the include that led to it.
func (w *helmWalk) line(pos parse.Pos) int {
	if w.at > 0 {
		return w.at
	}
	return 1 + bytes.Count(w.src[:min(int(pos), len(w.src))], []byte("\n"))
}

func (w *helmWalk) parse(parsed map[string]map[string]*parse.Tree) {
	trees := helmParse(FileResult{Path: w.file, Src: w.src}, parsed)
	if trees == nil {
		w.add(1, "", "unreadable")
		return
	}
	names := make([]string, 0, len(trees))
	for name := range trees {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		// A define's argument is taken to be the root, as it is by convention.
		root := helmValue{kind: helmRoot}
		w.blind = name != ""
		w.walk(trees[name].Root, root, &helmScope{vars: map[string]helmValue{"$": root}})
	}
}

// include follows a literal name into its define, with the argument as the dot.
// Any other include is unknown.
func (w *helmWalk) include(pos parse.Pos, args []parse.Node, dot helmValue, scope *helmScope) {
	line := w.line(pos)
	values := make([]helmValue, len(args))
	for i, a := range args {
		values[i] = w.arg(a, dot, scope)
	}
	reason := "needs-render"
	if len(args) == 2 {
		if name, ok := args[0].(*parse.StringNode); ok {
			reason = w.follow(name.Text, line, values[1])
		}
	}
	if reason == "" {
		return
	}
	if !w.off {
		name := ""
		if len(args) > 0 {
			if n, ok := args[0].(*parse.StringNode); ok {
				name = n.Text
			}
		}
		w.hide(name)
	}
	w.add(line, "include", reason)
	for i, v := range values {
		w.use(v, args[i].Position())
	}
}

// follow walks the body of one define, or says why it cannot.
func (w *helmWalk) follow(name string, line int, dot helmValue) string {
	trees := w.defines[name]
	switch {
	case len(trees) == 0:
		return "target-not-in-tree"
	case len(trees) > 1:
		return "ambiguous"
	case dot.kind == helmOther || dot.kind == helmMixed || len(w.stack) >= helmIncludeLimit || slices.Contains(w.stack, name):
		return "needs-render"
	}
	visit := helmVisit{name: name, path: strings.Join(dot.path, "\x00"), kind: dot.kind, line: line, used: dot.used, off: w.off, blind: w.blind}
	if depth, ok := w.walked[visit]; ok && depth <= len(w.stack) {
		return ""
	}
	w.walked[visit] = len(w.stack)
	at := w.at
	w.at, w.stack = line, append(w.stack, name)
	w.walk(trees[0].Root, dot, &helmScope{vars: map[string]helmValue{"$": dot}})
	w.at, w.stack = at, w.stack[:len(w.stack)-1]
	return ""
}

type helmKind int

const (
	helmOther helmKind = iota
	helmRoot           // the chart's top object
	helmPath           // .Values, or a path below it
	helmMixed          // a variable whose value depends on the branch taken
)

type helmValue struct {
	kind helmKind
	path []string
	used *bool // set when a with's subject is read in its body
	// element marks an element of the list at path, not the list.
	element bool
}

func (v helmValue) field(names []string) helmValue {
	if len(names) == 0 {
		return v
	}
	switch {
	case v.kind == helmMixed:
		return v
	case v.kind == helmRoot && names[0] == "Values":
		return helmValue{kind: helmPath, path: names[1:]}
	case v.kind == helmPath && len(v.path)+len(names) <= helmPathLimit:
		return helmValue{kind: helmPath, path: append(slices.Clip(v.path), names...), used: v.used, element: v.element}
	}
	return helmValue{}
}

type helmScope struct {
	parent *helmScope
	vars   map[string]helmValue
}

func (s *helmScope) child() *helmScope {
	return &helmScope{parent: s, vars: map[string]helmValue{}}
}

func (s *helmScope) find(name string) *helmScope {
	for ; s != nil; s = s.parent {
		if _, ok := s.vars[name]; ok {
			return s
		}
	}
	return nil
}

// helmVars is the value of every variable in scope at one point.
type helmVars map[helmRef]helmValue

type helmRef struct {
	scope *helmScope
	name  string
}

func (s *helmScope) save() helmVars {
	vars := helmVars{}
	for ; s != nil; s = s.parent {
		for name, v := range s.vars {
			vars[helmRef{s, name}] = v
		}
	}
	return vars
}

func (vars helmVars) restore() {
	for ref, v := range vars {
		ref.scope.vars[ref.name] = v
	}
}

// join is the variables after either of two paths. It reports whether it
// differs from a.
func (a helmVars) join(b helmVars) (helmVars, bool) {
	out, changed := helmVars{}, false
	for ref, v := range a {
		other := b[ref]
		if v.kind != other.kind || v.element != other.element || !slices.Equal(v.path, other.path) {
			changed = changed || v.kind != helmMixed
			v = helmValue{kind: helmMixed}
		}
		out[ref] = v
	}
	return out, changed
}

// branch walks two bodies of which one runs, each from the same variables.
func (w *helmWalk) branch(scope *helmScope, first, second func()) {
	before := scope.save()
	first()
	after := scope.save()
	before.restore()
	second()
	joined, _ := after.join(scope.save())
	joined.restore()
}

// choose is branch where the defaults may settle which body runs. The other
// body is walked turned off, and what it assigns is dropped.
func (w *helmWalk) choose(scope *helmScope, on helmTruth, first, second func()) {
	before := scope.save()
	w.under(on == helmFalse, first)
	after := scope.save()
	before.restore()
	w.under(on == helmTrue, second)
	switch on {
	case helmTrue:
		after.restore()
	case helmUndecided:
		joined, _ := after.join(scope.save())
		joined.restore()
	}
}

// repeat walks a body that runs any number of times, until the variables it
// can start with stop changing.
func (w *helmWalk) repeat(scope *helmScope, body func()) {
	for state, changed := scope.save(), true; changed; {
		state.restore()
		body()
		state, changed = state.join(scope.save())
		state.restore()
	}
}

// use records that the template reads the value here.
func (w *helmWalk) use(v helmValue, pos parse.Pos) {
	// The dot of a define walked alone is only a guess at the top object.
	if v.kind == helmRoot && !w.blind {
		w.root = true
	}
	if v.kind == helmMixed {
		w.add(w.line(pos), "variable", "needs-render")
	}
	if v.kind != helmPath {
		return
	}
	if v.used != nil {
		*v.used = true
	}
	if len(v.path) == 0 {
		w.add(w.line(pos), "values", "needs-render")
		return
	}
	w.add(w.line(pos), "values."+strings.Join(v.path, "."), "")
}

func (w *helmWalk) walk(node parse.Node, dot helmValue, scope *helmScope) {
	switch n := node.(type) {
	case *parse.ListNode:
		if n == nil {
			return
		}
		for _, child := range n.Nodes {
			w.walk(child, dot, scope)
		}
	case *parse.ActionNode:
		v := w.pipe(n.Pipe, dot, scope)
		if len(n.Pipe.Decl) == 0 {
			w.use(v, n.Pipe.Position())
		}
	case *parse.IfNode:
		inner := scope.child()
		w.use(w.pipe(n.Pipe, dot, inner), n.Pipe.Position())
		on := w.decide(n.Pipe, dot, inner)
		w.choose(inner, on,
			func() { w.walk(n.List, dot, inner.child()) },
			func() { w.walk(n.ElseList, dot, inner.child()) })
	case *parse.WithNode:
		inner := scope.child()
		v := w.pipe(n.Pipe, dot, inner)
		used := false
		bound := v
		bound.used = &used
		for _, decl := range n.Pipe.Decl {
			inner.vars[decl.Ident[0]] = bound
		}
		on, outer := w.decide(n.Pipe, dot, inner), w.off
		w.choose(inner, on, func() {
			w.walk(n.List, bound, inner.child())
			// A body that reads nothing of its subject still depends on it,
			// and so does a body that the subject turns off.
			if !used || on == helmFalse {
				off := w.off
				w.off = outer
				w.use(v, n.Pipe.Position())
				w.off = off
			}
		}, func() { w.walk(n.ElseList, dot, inner.child()) })
	case *parse.RangeNode:
		inner := scope.child()
		w.use(w.pipe(n.Pipe, dot, inner), n.Pipe.Position())
		// An element of a collection is not a declared key.
		for _, decl := range n.Pipe.Decl {
			inner.vars[decl.Ident[0]] = helmValue{}
		}
		// A range over an empty default runs only its else.
		w.choose(inner, w.decide(n.Pipe, dot, inner),
			func() { w.repeat(inner, func() { w.walk(n.List, helmValue{}, inner.child()) }) },
			func() { w.walk(n.ElseList, dot, inner.child()) })
	case *parse.TemplateNode:
		w.add(w.line(n.Position()), "template", "needs-render")
		if !w.off {
			w.hide(n.Name)
		}
		if n.Pipe != nil {
			w.use(w.pipe(n.Pipe, dot, scope), n.Pipe.Position())
		}
	}
}

// pipe is the value of a pipeline. A pipeline that only names a path yields it
// unread. Any other one reads its arguments.
func (w *helmWalk) pipe(p *parse.PipeNode, dot helmValue, scope *helmScope) helmValue {
	var v helmValue
	for i, cmd := range p.Cmds {
		if i > 0 {
			w.use(v, p.Position())
		}
		v = w.command(cmd, dot, scope)
	}
	for _, decl := range p.Decl {
		name := decl.Ident[0]
		if !p.IsAssign {
			scope.vars[name] = v
		} else if owner := scope.find(name); owner != nil {
			owner.vars[name] = v
		}
	}
	return v
}

func (w *helmWalk) command(cmd *parse.CommandNode, dot helmValue, scope *helmScope) helmValue {
	name, call := cmd.Args[0].(*parse.IdentifierNode)
	if !call {
		if len(cmd.Args) == 1 {
			return w.arg(cmd.Args[0], dot, scope)
		}
		// A method call reads its receiver and arguments.
		for _, a := range cmd.Args {
			w.use(w.arg(a, dot, scope), a.Position())
		}
		return helmValue{}
	}
	args := cmd.Args[1:]
	switch name.Ident {
	case "include":
		w.include(name.Position(), args, dot, scope)
		return helmValue{}
	case "tpl":
		w.add(w.line(name.Position()), name.Ident, "needs-render")
		// A default that holds a template may read any key through tpl.
		if !w.off && (w.defaults == nil || w.defaults.templated) {
			w.opaque = true
		}
	case "index", "hasKey":
		// hasKey with a literal key reads that key, not the whole map.
		if len(args) > 0 && (name.Ident == "index" || len(args) == 2 && args[1].Type() == parse.NodeString) {
			v := w.index(name.Position(), args, dot, scope)
			if name.Ident == "hasKey" {
				w.use(v, name.Position())
				return helmValue{}
			}
			return v
		}
	}
	// An and or an or stops at the operand that settles it.
	off := w.off
	for _, a := range args {
		w.use(w.arg(a, dot, scope), a.Position())
		if on := w.decide(a, dot, scope); name.Ident == "and" && on == helmFalse || name.Ident == "or" && on == helmTrue {
			w.off = true
		}
	}
	w.off = off
	return helmValue{}
}

// index follows literal keys. A number names a list element, which is no key.
func (w *helmWalk) index(pos parse.Pos, args []parse.Node, dot helmValue, scope *helmScope) helmValue {
	v := w.arg(args[0], dot, scope)
	element := false
	for _, a := range args[1:] {
		switch key := a.(type) {
		case *parse.StringNode:
			if !element {
				v = v.field([]string{key.Text})
			}
		case *parse.NumberNode:
			element, v.element = true, true
		default:
			w.use(w.arg(a, dot, scope), a.Position())
			if v.kind == helmPath {
				w.add(w.line(pos), "index", "needs-render")
			}
			v, element = helmValue{}, true
		}
	}
	return v
}

func (w *helmWalk) arg(node parse.Node, dot helmValue, scope *helmScope) helmValue {
	switch n := node.(type) {
	case *parse.DotNode:
		return dot
	case *parse.FieldNode:
		return dot.field(n.Ident)
	case *parse.VariableNode:
		if owner := scope.find(n.Ident[0]); owner != nil {
			return owner.vars[n.Ident[0]].field(n.Ident[1:])
		}
	case *parse.ChainNode:
		return w.arg(n.Node, dot, scope).field(n.Field)
	case *parse.PipeNode:
		return w.pipe(n, dot, scope)
	}
	return helmValue{}
}
