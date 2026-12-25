package view

import (
	"bytes"
	"cmp"
	"context"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Why a call cannot bind to the new parameters.
const (
	CallTooManyPositional = "too-many-positional"
	CallUnknownKeyword    = "unknown-keyword"
	CallMissingArgument   = "missing-argument"
	CallMultipleValues    = "multiple-values"
)

// Why a call was not judged.
const (
	CallStarArgs         = "star-args"
	CallStarKwargs       = "star-kwargs"
	CallDecorated        = "decorated"
	CallRebound          = "rebound"
	CallOverload         = "overload"
	CallReceiver         = "receiver"
	CallLocalRebinding   = "local-rebinding"
	CallBoundTwice       = "bound-twice"
	CallAmbiguousImport  = "ambiguous-import"
	CallUnresolvedImport = "unresolved-import"
	CallReExported       = "re-exported"
	CallStarImport       = "star-import"
	CallUnreadTarget     = "unread-file"
)

// CallMisfit is a call that cannot bind to the new parameters. Function is
// PATH#NAME of the changed function.
type CallMisfit struct {
	Path      string `json:"path"`
	Line      int    `json:"line"`
	Function  string `json:"function"`
	Reason    string `json:"reason"`
	FittedOld bool   `json:"fitted_old"`
}

// CallFitUnknown is a call that may reach a changed function and was not judged.
// Function is a bare name where no file was proven.
type CallFitUnknown struct {
	Path     string `json:"path"`
	Line     int    `json:"line"`
	Function string `json:"function"`
	Reason   string `json:"reason"`
}

// CallNotJudged counts changed callables whose calls are not judged.
type CallNotJudged struct {
	Methods      int `json:"methods"`
	Constructors int `json:"constructors"`
}

// CallSkip is a path of one tree that was not read.
type CallSkip struct {
	Tree string `json:"tree"`
	TreeSkip
}

// CallMisfitReport is the answer of ReadCallMisfits. It is complete when every
// Python file of both trees was read. Rows and Unknown are sorted.
type CallMisfitReport struct {
	Complete  bool             `json:"complete"`
	Rows      []CallMisfit     `json:"rows"`
	Unknown   []CallFitUnknown `json:"unknown"`
	NotJudged CallNotJudged    `json:"not_judged"`
	Skipped   []CallSkip       `json:"skipped"`
	FilesRead int              `json:"files_read"`
}

// CallImport is one import arc of a Python file: the written module and a tree
// file it may be.
type CallImport struct{ Raw, To string }

// CallImportReader gives the import arcs of one file of the new tree. pkg/lang/deps
// imports this package, so the caller supplies it.
type CallImportReader func(ctx context.Context, repo fs.FS, path string) ([]CallImport, error)

type callFitFile struct {
	source    []byte
	functions []extractor.PythonCallable
}

func readCallFitTree(ctx context.Context, fsys fs.FS, tree string, opts TreeOptions, report *CallMisfitReport) map[string]*callFitFile {
	python := func(name string) string {
		if path.Ext(name) != ".py" {
			return SkipUnmeasuredDialect
		}
		return ""
	}
	scanned := scanTree(ctx, fsys, opts, python, func() (treeReader[callFitFile], func(), error) {
		return func(ctx context.Context, file lang.File) (*callFitFile, string) {
			functions, reason := extractor.ReadPythonParameters(ctx, file.Src)
			if reason != "" {
				return nil, reason
			}
			return &callFitFile{source: file.Src, functions: functions}, ""
		}, func() {}, nil
	})
	for _, skip := range scanned.skipped {
		switch skip.Reason {
		case SkipUnmeasuredDialect, lang.SkipFolder, "vcs-metadata":
		default:
			report.Skipped = append(report.Skipped, CallSkip{Tree: tree, TreeSkip: skip})
		}
	}
	files := map[string]*callFitFile{}
	for _, file := range scanned.files {
		if file.result != nil {
			files[file.path] = file.result
		}
	}
	report.FilesRead += len(files)
	return files
}

type callRef struct{ path, name string }

// callChange is a module function of the old tree whose calls need a look.
type callChange struct {
	old, new []extractor.PythonParameter
	// unknown says why the parameters cannot be trusted.
	unknown string
	// gone marks a name the new file no longer defines as a module function.
	gone bool
}

func sameCallShape(a, b []extractor.PythonParameter) bool {
	return slices.EqualFunc(a, b, func(x, y extractor.PythonParameter) bool {
		return x.Name == y.Name && x.Kind == y.Kind && x.Required() == y.Required()
	})
}

func callDistrust(f extractor.PythonCallable) string {
	switch {
	case f.Unknown == extractor.PythonParametersRebound:
		return CallRebound
	case f.Unknown == extractor.PythonParametersOverload:
		return CallOverload
	case f.Unknown != "" || f.Decorator != "":
		return CallDecorated
	}
	return ""
}

func callChanges(old, new map[string]*callFitFile, count *CallNotJudged) map[callRef]callChange {
	out := map[callRef]callChange{}
	for name, before := range old {
		after := new[name]
		if after == nil {
			continue
		}
		now := map[string]extractor.PythonCallable{}
		for _, f := range after.functions {
			now[f.Name] = f
		}
		for _, was := range before.functions {
			is, found := now[was.Name]
			if strings.Contains(was.Name, ".") {
				generated := is.Unknown == extractor.PythonParametersGeneratedInit
				switch {
				case !found || !generated && sameCallShape(was.Parameters, is.Parameters):
				case strings.HasSuffix(was.Name, ".__init__"):
					count.Constructors++
				default:
					count.Methods++
				}
				continue
			}
			change := callChange{old: was.Parameters, new: is.Parameters, gone: !found}
			if found {
				first, then := callDistrust(was), callDistrust(is)
				change.unknown = cmp.Or(then, first)
				same := sameCallShape(was.Parameters, is.Parameters)
				// A rebound or overloaded name has more lists than the one compared.
				if same && first == then && then != CallRebound && then != CallOverload {
					continue
				}
			}
			out[callRef{name, was.Name}] = change
		}
	}
	return out
}

// ReadCallMisfits lists each Python call of the new tree that cannot bind to
// the new parameters of a module function whose parameter list differs from the
// old tree. It is provisional.
func ReadCallMisfits(ctx context.Context, oldTree, newTree fs.FS, opts TreeOptions, imports CallImportReader) CallMisfitReport {
	if ctx == nil {
		ctx = context.Background()
	}
	report := CallMisfitReport{Rows: []CallMisfit{}, Unknown: []CallFitUnknown{}, Skipped: []CallSkip{}}
	old := readCallFitTree(ctx, oldTree, "old", opts, &report)
	new := readCallFitTree(ctx, newTree, "new", opts, &report)
	r := &callResolver{
		ctx: ctx, repo: newTree, imports: imports, files: new, parsed: map[string]*callModule{},
		changes: callChanges(old, new, &report.NotJudged), names: map[string]bool{}, stems: map[callRef]bool{},
		aliases: map[*pyScope]map[string]callTarget{}, visiting: map[callRef]bool{},
	}
	for ref := range r.changes {
		r.names[ref.name] = true
		stem := strings.TrimSuffix(path.Base(ref.path), ".py")
		if stem == "__init__" {
			stem = path.Base(path.Dir(ref.path))
		}
		r.stems[callRef{stem, ref.name}] = true
	}
	paths := r.follow(slices.Sorted(maps.Keys(new)))
	for _, name := range paths {
		if ctx.Err() != nil {
			report.Skipped = append(report.Skipped, CallSkip{Tree: "new", TreeSkip: TreeSkip{Path: name, Reason: "time-limit"}})
			continue
		}
		module := r.module(name)
		if module == nil {
			report.Skipped = append(report.Skipped, CallSkip{Tree: "new", TreeSkip: TreeSkip{Path: name, Reason: "unreadable"}})
			continue
		}
		walkCalls(module, module.root, module.scope, func(n *pyNode, scope *pyScope) {
			if n.kind == "call" && len(n.kids) == 2 {
				r.judge(module, scope, n, &report)
			}
		})
	}
	slices.SortFunc(report.Rows, func(a, b CallMisfit) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Function, b.Function), cmp.Compare(a.Reason, b.Reason))
	})
	slices.SortFunc(report.Unknown, func(a, b CallFitUnknown) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Function, b.Function), cmp.Compare(a.Reason, b.Reason))
	})
	slices.SortStableFunc(report.Skipped, func(a, b CallSkip) int {
		return cmp.Or(cmp.Compare(a.Tree, b.Tree), cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	report.Complete = len(report.Skipped) == 0
	return report
}

// callModule is one parsed file of the new tree with its scopes and import arcs.
type callModule struct {
	path  string
	file  pyFile
	root  *pyNode
	scope *pyScope
	stars []string
	arcs  []CallImport
}

type callResolver struct {
	ctx     context.Context
	repo    fs.FS
	imports CallImportReader
	files   map[string]*callFitFile
	parsed  map[string]*callModule
	changes map[callRef]callChange
	names   map[string]bool
	// aliases holds the other names a scope gives a changed function.
	aliases map[*pyScope]map[string]callTarget
	// visiting stops star imports that import each other.
	visiting map[callRef]bool
	// stems pairs the module name of a changed function's file with its name.
	stems map[callRef]bool
}

func (r *callResolver) module(name string) *callModule {
	if m, ok := r.parsed[name]; ok {
		return m
	}
	r.parsed[name] = nil
	file := r.files[name]
	if file == nil {
		return nil
	}
	root, err := parsePythonNodes(r.ctx, file.source)
	if err != nil || r.imports == nil {
		return nil
	}
	arcs, err := r.imports(r.ctx, r.repo, name)
	if err != nil {
		return nil
	}
	wanted := &calleeSet{modules: map[string]bool{}, members: map[string]bool{}}
	m := &callModule{
		path: name, root: root, arcs: arcs,
		file:  pyFile{source: file.source, scopes: map[*pyNode]*pyScope{}, wanted: wanted},
		scope: &pyScope{names: map[string][]string{}},
	}
	m.imports(root)
	m.file.bind(root, m.scope, m.scope)
	r.parsed[name] = m
	return m
}

// imports collects what the file imports, so that bind keeps the written module of each name.
func (m *callModule) imports(n *pyNode) {
	f := &m.file
	switch n.kind {
	case "import_statement":
		for _, kid := range n.kids {
			if kid.kind == "aliased_import" && len(kid.kids) == 2 {
				f.wanted.modules[f.text(kid.kids[0])] = true
			} else if kid.kind == "dotted_name" && len(kid.kids) > 0 {
				f.wanted.modules[f.text(kid)] = true
				f.wanted.modules[f.text(kid.kids[0])] = true
			}
		}
	case "import_from_statement":
		if len(n.kids) == 0 {
			return
		}
		from := f.text(n.kids[0])
		for _, kid := range n.kids[1:] {
			switch {
			case kid.kind == "wildcard_import":
				m.stars = append(m.stars, from)
			case kid.kind == "aliased_import" && len(kid.kids) == 2:
				f.wanted.members[from+"."+f.text(kid.kids[0])] = true
			default:
				f.wanted.members[from+"."+f.text(kid)] = true
			}
		}
	}
	for _, kid := range n.kids {
		m.imports(kid)
	}
}

// targets gives the tree files an imported module may be. member names a
// submodule of raw, or is empty.
func (m *callModule) targets(raw, member string) []string {
	segments := strings.FieldsFunc(raw, func(c rune) bool { return c == '.' })
	if member != "" {
		segments = append(segments, member)
	}
	want := strings.Join(segments, "/")
	matches := func(to string) bool {
		if want == "" {
			return path.Base(to) == "__init__.py"
		}
		at := "/" + to
		return strings.HasSuffix(at, "/"+want+".py") || strings.HasSuffix(at, "/"+want+"/__init__.py")
	}
	var written, any []string
	for _, edge := range m.arcs {
		if edge.To == "" || !matches(edge.To) {
			continue
		}
		any = append(any, edge.To)
		if edge.Raw == raw {
			written = append(written, edge.To)
		}
	}
	if len(written) == 0 {
		written = any
	}
	slices.Sort(written)
	return slices.Compact(written)
}

// callTarget is what a callee names: a changed function, a reason it cannot be
// judged, or neither when both fields are empty.
type callTarget struct {
	ref    callRef
	reason string
}

func (t callTarget) none() bool { return t.ref.name == "" }

func unjudged(name, reason string) callTarget {
	return callTarget{ref: callRef{name: name}, reason: reason}
}

// defined resolves a name of one tree file.
func (r *callResolver) defined(file, name string) callTarget {
	ref := callRef{file, name}
	if r.files[file] == nil {
		if r.names[name] {
			return unjudged(name, CallUnreadTarget)
		}
		return callTarget{}
	}
	change, ok := r.changes[ref]
	switch {
	case !ok:
		return r.passed(file, name)
	case change.gone:
		m := r.module(file)
		if m == nil || len(m.scope.names[name]) == 0 {
			return callTarget{}
		}
		if slices.ContainsFunc(m.scope.names[name], func(v string) bool { return v != pyOther }) {
			return callTarget{ref: ref, reason: CallReExported}
		}
		return callTarget{ref: ref, reason: CallRebound}
	}
	return callTarget{ref: ref, reason: change.unknown}
}

// passed resolves a name that a file may pass on from another file.
func (r *callResolver) passed(file, name string) callTarget {
	ref := callRef{file, name}
	if !r.names[name] || r.visiting[ref] {
		return callTarget{}
	}
	m := r.module(file)
	if m == nil {
		return callTarget{}
	}
	if got, ok := r.aliases[m.scope][name]; ok {
		return got
	}
	values := m.scope.names[name]
	if slices.ContainsFunc(values, func(v string) bool { return v != pyOther }) {
		return unjudged(name, CallReExported)
	}
	if len(values) > 0 {
		return callTarget{}
	}
	r.visiting[ref] = true
	defer delete(r.visiting, ref)
	for _, star := range m.stars {
		if got := r.imported(m, star, "", name); !got.none() {
			return callTarget{ref: got.ref, reason: CallStarImport}
		}
	}
	return callTarget{}
}

// follow records every other name the new tree gives a changed function, and
// lists the files that may call one. A call of a changed function has one of
// its names in the file, at the call or at its import.
func (r *callResolver) follow(files []string) []string {
	for {
		var paths []string
		for _, name := range files {
			for function := range r.names {
				if bytes.Contains(r.files[name].source, []byte(function)) {
					paths = append(paths, name)
					break
				}
			}
		}
		found := false
		for _, name := range paths {
			if m := r.module(name); m != nil && r.ctx.Err() == nil {
				walkCalls(m, m.root, m.scope, func(n *pyNode, scope *pyScope) {
					found = r.alias(m, scope, n) || found
				})
			}
		}
		if !found {
			return paths
		}
	}
}

// alias records the names one assignment or from-import gives a changed
// function, and reports a new one.
func (r *callResolver) alias(m *callModule, scope *pyScope, n *pyNode) bool {
	f := &m.file
	add := func(name string, got callTarget) bool {
		// A method of some value is no proof that the value is the function.
		if _, known := r.aliases[scope][name]; known || got.none() || got.reason == CallReceiver {
			return false
		}
		if r.aliases[scope] == nil {
			r.aliases[scope] = map[string]callTarget{}
		}
		r.aliases[scope][name] = got
		r.names[name] = true
		return true
	}
	switch {
	case n.kind == "assignment" && len(n.kids) > 1 && n.kids[0].kind == "identifier":
		value := n.kids[len(n.kids)-1]
		for value.kind == "assignment" && len(value.kids) > 1 {
			value = value.kids[len(value.kids)-1]
		}
		if value.kind != "identifier" && value.kind != "attribute" {
			return false
		}
		got := r.callee(m, scope, value)
		if got.reason == "" {
			got.reason = CallRebound
		}
		return add(f.text(n.kids[0]), got)
	case n.kind == "import_from_statement" && len(n.kids) > 0:
		from, found := f.text(n.kids[0]), false
		for _, kid := range n.kids[1:] {
			if kid.kind != "aliased_import" || len(kid.kids) != 2 {
				continue
			}
			original := f.text(kid.kids[0])
			if len(m.targets(from, original)) > 0 {
				continue
			}
			got := r.imported(m, from, "", original)
			if got.reason == "" {
				got.reason = CallReExported
			}
			found = add(f.text(kid.kids[1]), got) || found
		}
		return found
	}
	return false
}

// imported resolves a name of an imported module.
func (r *callResolver) imported(m *callModule, raw, member, name string) callTarget {
	targets := m.targets(raw, member)
	if len(targets) == 0 {
		module := raw
		if member != "" {
			module += "." + member
		}
		if r.stems[callRef{module[strings.LastIndexByte(module, '.')+1:], name}] {
			return unjudged(name, CallUnresolvedImport)
		}
		return callTarget{}
	}
	if len(targets) == 1 {
		return r.defined(targets[0], name)
	}
	for _, target := range targets {
		if got := r.defined(target, name); !got.none() {
			return unjudged(name, CallAmbiguousImport)
		}
	}
	return callTarget{}
}

// bindings gives the scope that binds a name and its values.
func bindings(scope *pyScope, name string) (*pyScope, []string) {
	for s := scope; s != nil; s = s.parent {
		if values := s.names[name]; len(values) > 0 && (!s.class || s == scope) {
			return s, values
		}
	}
	return nil, nil
}

// function resolves a bare callee.
func (r *callResolver) function(m *callModule, scope *pyScope, name string) callTarget {
	at, values := bindings(scope, name)
	if at == nil {
		for _, star := range m.stars {
			if got := r.imported(m, star, "", name); !got.none() {
				return unjudged(name, CallStarImport)
			}
		}
		return callTarget{}
	}
	if at == m.scope {
		if _, ok := r.changes[callRef{m.path, name}]; ok && !(len(values) > 1 && slices.ContainsFunc(values, func(v string) bool { return v != pyOther })) {
			return r.defined(m.path, name)
		}
	}
	var found []callTarget
	for _, value := range values {
		rest, ok := strings.CutPrefix(value, pyMember)
		if !ok {
			continue
		}
		from, original, _ := strings.Cut(rest, " ")
		if len(m.targets(from, original)) > 0 {
			continue
		}
		if got := r.imported(m, from, "", original); !got.none() {
			found = append(found, got)
		}
	}
	other := !slices.ContainsFunc(values, func(v string) bool { return v != pyOther })
	alias, aliased := r.aliases[at][name]
	switch {
	case other && aliased:
		if len(values) > 1 {
			alias.reason = CallBoundTwice
		}
		return alias
	case other && at != m.scope:
		if got := r.function(m, m.scope, name); !got.none() {
			return callTarget{ref: got.ref, reason: CallLocalRebinding}
		}
		return callTarget{}
	case other:
		// Another binding of a name that a star import may also provide.
		return callTarget{}
	case at == m.scope && r.changes[callRef{m.path, name}].new != nil:
		return callTarget{ref: callRef{m.path, name}, reason: CallBoundTwice}
	case len(found) == 0:
		return callTarget{}
	case slices.ContainsFunc(values, func(v string) bool { return v != values[0] }):
		return callTarget{ref: found[0].ref, reason: CallBoundTwice}
	}
	return found[0]
}

// receiver gives the imported module an expression names. twice marks a name
// that is bound to a module and to something else.
func (r *callResolver) receiver(m *callModule, scope *pyScope, n *pyNode) (raw, member string, ok, twice bool) {
	f := &m.file
	switch {
	case n.kind == "parenthesized_expression" && len(n.kids) == 1:
		return r.receiver(m, scope, n.kids[0])
	case n.kind == "identifier":
		_, values := bindings(scope, f.text(n))
		for i, value := range values {
			if module, is := strings.CutPrefix(value, pyModule); is {
				raw, member, ok = module, "", true
			} else if rest, is := strings.CutPrefix(value, pyMember); is {
				from, name, _ := strings.Cut(rest, " ")
				if len(m.targets(from, name)) > 0 {
					raw, member, ok = from, name, true
				}
			}
			twice = twice || i > 0 && value != values[0]
		}
		return raw, member, ok, ok && twice
	case n.kind == "attribute" && len(n.kids) == 2:
		outer, inner, is, twice := r.receiver(m, scope, n.kids[0])
		if !is {
			return "", "", false, false
		}
		if inner != "" {
			outer = strings.TrimSuffix(outer, ".") + "." + inner
		}
		full := outer + "." + f.text(n.kids[1])
		return full, "", f.wanted.modules[full], twice
	}
	return "", "", false, false
}

func (r *callResolver) callee(m *callModule, scope *pyScope, n *pyNode) callTarget {
	f := &m.file
	switch {
	case n.kind == "parenthesized_expression" && len(n.kids) == 1:
		return r.callee(m, scope, n.kids[0])
	case n.kind == "identifier":
		return r.function(m, scope, f.text(n))
	case n.kind == "attribute" && len(n.kids) == 2:
		name := f.text(n.kids[1])
		raw, member, ok, twice := r.receiver(m, scope, n.kids[0])
		if !ok {
			if r.names[name] {
				return unjudged(name, CallReceiver)
			}
			return callTarget{}
		}
		got := r.imported(m, raw, member, name)
		if twice && !got.none() {
			got.reason = CallBoundTwice
		}
		return got
	}
	return callTarget{}
}

// walkCalls visits every node with the scope it is evaluated in.
func walkCalls(m *callModule, n *pyNode, scope *pyScope, visit func(*pyNode, *pyScope)) {
	inner := m.file.scopes[n]
	definition := n.kind == "function_definition" || n.kind == "class_definition"
	if inner != nil && !definition {
		scope = inner
	}
	visit(n, scope)
	for _, kid := range n.kids {
		to := scope
		if definition && inner != nil && kid.kind == "block" {
			to = inner
		}
		walkCalls(m, kid, to, visit)
	}
}

// callShape is what a call passes: positional arguments and keyword names.
type callShape struct {
	positional int
	keywords   []string
}

func (r *callResolver) judge(m *callModule, scope *pyScope, n *pyNode, report *CallMisfitReport) {
	target := r.callee(m, scope, n.kids[0])
	if target.none() {
		return
	}
	line := 1 + bytes.Count(m.file.source[:n.start], []byte("\n"))
	function := target.ref.name
	if target.ref.path != "" {
		function = target.ref.path + "#" + function
	}
	var call callShape
	reason := target.reason
	// A generator written as the only argument is one value.
	if list := n.kids[1]; list.kind != "argument_list" {
		call.positional = 1
	} else {
		for _, arg := range list.kids {
			switch {
			case arg.kind == "list_splat":
				reason = cmp.Or(reason, CallStarArgs)
			case arg.kind == "dictionary_splat":
				reason = cmp.Or(reason, CallStarKwargs)
			case arg.kind == "keyword_argument" && len(arg.kids) == 2:
				call.keywords = append(call.keywords, m.file.text(arg.kids[0]))
			default:
				call.positional++
			}
		}
	}
	if reason != "" {
		report.Unknown = append(report.Unknown, CallFitUnknown{Path: m.path, Line: line, Function: function, Reason: reason})
		return
	}
	change := r.changes[target.ref]
	if why := bindCall(change.new, call); why != "" {
		report.Rows = append(report.Rows, CallMisfit{
			Path: m.path, Line: line, Function: function, Reason: why, FittedOld: bindCall(change.old, call) == "",
		})
	}
}

// bindCall says why a call cannot bind to the parameters, or is empty.
func bindCall(parameters []extractor.PythonParameter, call callShape) string {
	filled := make([]bool, len(parameters))
	left, rest, keywordRest := call.positional, false, false
	for i, p := range parameters {
		switch p.Kind {
		case extractor.PythonPositionalOnly, extractor.PythonPositional:
			if left > 0 {
				filled[i] = true
				left--
			}
		case extractor.PythonVarPositional:
			rest = true
		case extractor.PythonVarKeyword:
			keywordRest = true
		}
	}
	if left > 0 && !rest {
		return CallTooManyPositional
	}
	for _, keyword := range call.keywords {
		at := slices.IndexFunc(parameters, func(p extractor.PythonParameter) bool {
			return p.Name == keyword && (p.Kind == extractor.PythonPositional || p.Kind == extractor.PythonKeywordOnly)
		})
		switch {
		case at < 0 && !keywordRest:
			return CallUnknownKeyword
		case at < 0:
		case filled[at]:
			return CallMultipleValues
		default:
			filled[at] = true
		}
	}
	for i, p := range parameters {
		if p.Required() && !filled[i] {
			return CallMissingArgument
		}
	}
	return ""
}
