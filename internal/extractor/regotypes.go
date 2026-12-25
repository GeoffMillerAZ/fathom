package extractor

// regotypes.go reads the resource type a Rego rule body is limited to
// (LP2-68b): a top-level statement that compares a type field of input with a
// literal, or tests it against a literal collection. It reads one file's
// tokens. What it cannot follow reads unknown, and a body with no test reads
// not-limited-here, which says nothing about what the rule matches.

import (
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	regoLimited    = "limited"
	regoUnknown    = "unknown"
	regoNotLimited = "not-limited-here"

	regoTerraformField = "resource_changes[].type"
)

var regoTypeShapes = map[bool]*regexp.Regexp{
	false: regexp.MustCompile(`^[A-Z][A-Za-z0-9]{0,62}$`),                     // a Kubernetes kind
	true:  regexp.MustCompile(`^[a-z][a-z0-9]{0,30}(_[a-z0-9]{1,40}){1,12}$`), // a Terraform type
}

// ReadRegoTypeTests reads, for each rule of a Rego file, the types of input it
// is limited to. Every fact's Entity is the rule's name, and its state fact is
// at the rule's line.
func ReadRegoTypeTests(src []byte) []DocFact { return readRegoTypeTests(src) }

// regoVerdict is what one body, or a whole rule, says about the type.
type regoVerdict struct {
	state, reason, field string
	types                []string // sorted, distinct
	line                 int      // the first test's line
}

func regoUnread(reason string) regoVerdict { return regoVerdict{state: regoUnknown, reason: reason} }

type regoTypes struct {
	f       *regoFile
	imports map[string][]string // an import of an input path, by its local name
	helpers map[string]bool     // the file's rules that mention a type, or may
	top     map[string][]string // a name the file binds once, to a literal collection
}

type regoStmtRule struct {
	name     string
	fn       bool
	line     int
	branches [][]regoTok // nil for a branch with no body
}

func readRegoTypeTests(src []byte) []DocFact {
	toks, _ := lexRego(src)
	stmts, _, ok := splitRego(toks, false)
	if !ok {
		stmts, _, _ = splitRego(toks, true)
	}
	t := &regoTypes{f: parseRego(src), imports: map[string][]string{}, helpers: map[string]bool{}, top: map[string][]string{}}
	var rules []regoStmtRule
	heads := map[string]int{}
	for _, s := range stmts {
		ts := toks[s[0]:s[1]]
		switch {
		case ts[0].ident("import"):
			t.inputImport(ts)
		case !ts[0].ident("package"):
			one := regoRuleBodies(ts)
			rules = append(rules, one...)
			for _, r := range one {
				heads[r.name]++
			}
			if len(ts) > 2 && (ts[1].is(":=") || ts[1].is("=")) {
				if set, ok := regoLiterals(ts[2:]); ok {
					t.top[ts[0].text] = set
				}
			}
		}
	}
	for name := range t.top {
		if heads[name] != 1 {
			delete(t.top, name)
		}
	}
	// A rule is a helper when its body mentions a type or names a helper.
	for changed := true; changed; {
		changed = false
		for _, r := range rules {
			if !t.helpers[r.name] && slices.ContainsFunc(r.branches, t.mayTestType) {
				t.helpers[r.name], changed = true, true
			}
		}
	}
	var out []DocFact
	for _, r := range rules {
		if r.fn {
			continue
		}
		v := t.rule(r)
		add := func(key, value string, line int) {
			out = append(out, DocFact{Entity: r.name, Key: "rego.type." + key, Value: value, Line: line})
		}
		add("state", v.state, r.line)
		if v.state == regoUnknown {
			add("reason", v.reason, r.line)
		}
		if v.state != regoLimited {
			continue
		}
		add("field", v.field, v.line)
		withheld, shape := 0, regoTypeShapes[v.field == regoTerraformField]
		n := 0
		for _, name := range v.types {
			if !shape.MatchString(name) {
				withheld++
				continue
			}
			add("name."+strconv.Itoa(n), name, v.line)
			n++
		}
		if withheld > 0 {
			add("withheld", strconv.Itoa(withheld), v.line)
		}
	}
	return out
}

func (t *regoTypes) inputImport(ts []regoTok) {
	if len(ts) < 2 || !ts[1].ident("input") {
		return
	}
	terms, j := regoRef(ts, 1)
	path := regoStaticPath(terms)
	if len(path) != len(terms) || len(path) < 2 {
		return
	}
	local := path[len(path)-1]
	if j+1 < len(ts) && ts[j].ident("as") {
		local = ts[j+1].text
	}
	t.imports[local] = path[1:]
}

// regoRuleBodies reads a rule statement's head and the body of each of its
// branches: the rule's own, then each else.
func regoRuleBodies(ts []regoTok) []regoStmtRule {
	i := 0
	isDefault := ts[0].ident("default")
	if isDefault {
		i = 1
	}
	if i >= len(ts) || ts[i].kind != regoIdent || regoKeywords[ts[i].text] {
		return nil
	}
	terms, j := regoRef(ts, i)
	r := regoStmtRule{fn: j < len(ts) && ts[j].is("(")}
	after := j
	if r.fn {
		after = min(regoClose(ts, j)+1, len(ts))
	}
	valued := after < len(ts) && (ts[after].is(":=") || ts[after].is("="))
	r.name = regoRuleName(terms, valued || r.fn)
	var out []regoStmtRule
	from := after
	for _, seg := range regoChains(ts) {
		one := r
		one.line = ts[seg[0]].line
		if !isDefault {
			one.branches = regoBranches(ts[max(seg[0], from):seg[1]])
		} else {
			one.branches = [][]regoTok{nil}
		}
		out = append(out, one)
	}
	return out
}

// regoBranches cuts a rule's tokens after its head at each else and returns
// each branch's body.
func regoBranches(ts []regoTok) [][]regoTok {
	var out [][]regoTok
	var body []regoTok
	for k := 0; k < len(ts); k++ {
		t := ts[k]
		switch {
		case t.ident("else"):
			out, body = append(out, body), nil
		case t.ident("if") && k+1 < len(ts) && ts[k+1].is("{"):
		case t.ident("if"):
			end, depth := k+1, 0
			for ; end < len(ts) && !(depth == 0 && ts[end].ident("else")); end++ {
				depth, _ = regoDepth(ts[end], depth)
			}
			body, k = ts[k+1:end], end-1
		case t.is("(") || t.is("["):
			k = regoClose(ts, k)
		case t.is("{"):
			end := regoClose(ts, k)
			if k == 0 || !(ts[k-1].is(":=") || ts[k-1].is("=") || ts[k-1].ident("contains")) {
				body = ts[k+1 : min(end, len(ts))]
			}
			k = end
		}
	}
	return append(out, body)
}

// regoStatements cuts a body at `;` and at each line that starts a new
// expression.
func regoStatements(body []regoTok) [][]regoTok {
	var out [][]regoTok
	depth, start := 0, 0
	cut := func(end int) {
		if end > start {
			out = append(out, body[start:end])
		}
	}
	for i, t := range body {
		if depth == 0 && t.is(";") {
			cut(i)
			start = i + 1
			continue
		}
		if depth == 0 && i > start && t.lineStart && !regoContinuesAfter(body, i-1) && !regoInfix(t) {
			cut(i)
			start = i
		}
		depth, _ = regoDepth(t, depth)
	}
	cut(len(body))
	return out
}

func regoInfix(t regoTok) bool {
	if t.kind == regoIdent {
		return t.text == "with" || t.text == "in"
	}
	if t.kind != regoPunct {
		return false
	}
	switch t.text {
	case "==", "=", ":=", "!=", "<", ">", "<=", ">=", "+", "-", "*", "/", "|", "&", ".", ",":
		return true
	}
	return false
}

// regoPath is a path of input: its names, with "[]" for an index, and the
// variable that names the element (empty for none).
type regoPath struct {
	segs []string
	elem string
}

func (p regoPath) field() string {
	switch strings.Join(p.segs, ".") {
	case "kind", "request.kind.kind", "request.object.kind":
		return strings.Join(p.segs, ".")
	case "resource_changes.[].type":
		return regoTerraformField
	}
	return ""
}

// regoBody is what a body has bound so far.
type regoBody struct {
	alias map[string]regoPath
	lost  map[string]bool     // bound through more than one alias
	sets  map[string][]string // a name that reads as a literal collection
}

// path reads ts as one reference into input: from input itself, an import of
// an input path, or one alias. lost is true when it goes through more.
func (t *regoTypes) path(b regoBody, ts []regoTok) (p regoPath, ok, lost bool) {
	if len(ts) == 0 || ts[0].kind != regoIdent {
		return p, false, false
	}
	terms, n := regoRef(ts, 0)
	if n != len(ts) {
		return p, false, false
	}
	head := terms[0].text
	if a, found := b.alias[head]; found {
		p = regoPath{slices.Clone(a.segs), a.elem}
	} else if imp, found := t.imports[head]; found {
		p.segs = slices.Clone(imp)
	} else if head != "input" {
		return p, false, b.lost[head]
	}
	for i, term := range terms[1:] {
		switch term.kind {
		case regoTermDot, regoTermStr:
			p.segs = append(p.segs, term.text)
		case regoTermVar:
			p.segs = append(p.segs, "[]")
			p.elem = term.text
			if term.text == "_" {
				p.elem = "_" + strconv.Itoa(ts[0].off+i)
			}
		default:
			return p, false, true
		}
	}
	return p, true, false
}

// mentions reports the type fields ts refers to anywhere, and whether it
// refers to something that may test a type and was not read.
func (t *regoTypes) mentions(b regoBody, ts []regoTok) (fields []string, unread string) {
	for k := 0; k < len(ts); k++ {
		tok := ts[k]
		if tok.kind != regoIdent || k > 0 && ts[k-1].is(".") || regoKeywords[tok.text] {
			continue
		}
		_, n := regoRef(ts, k)
		p, ok, lost := t.path(b, ts[k:n])
		switch {
		case ok && p.field() != "":
			fields = append(fields, p.field())
		case lost:
			unread = "alias"
		case tok.text == "data" || t.f.bindings[tok.text]:
			unread = "helper-rule"
		case t.helpers[tok.text]:
			unread = "helper-rule"
		}
	}
	return fields, unread
}

func (t *regoTypes) mayTestType(body []regoTok) bool {
	stmts := regoStatements(body)
	b := t.bindAll(stmts)
	for _, s := range stmts {
		if fields, unread := t.mentions(b, s); len(fields) > 0 || unread != "" {
			return true
		}
	}
	return false
}

// bindAll binds a body's aliases before any test is read: a rule body does not
// depend on the order of its statements.
func (t *regoTypes) bindAll(stmts [][]regoTok) regoBody {
	b := regoBody{alias: map[string]regoPath{}, lost: map[string]bool{}}
	for had := -1; had != len(b.alias)+len(b.lost); {
		had = len(b.alias) + len(b.lost)
		for _, s := range stmts {
			t.bind(b, s)
		}
	}
	b.sets = t.literalNames(stmts)
	return b
}

// literalNames is the file's literal names, less each one the body binds, plus
// each one the body binds once, to a literal collection.
func (t *regoTypes) literalNames(stmts [][]regoTok) map[string][]string {
	bound, local := map[string]int{}, map[string][]string{}
	for _, s := range stmts {
		some := s[0].ident("some")
		// Every variable left of `:=` is bound, also inside a pattern.
		assign := slices.IndexFunc(s, func(x regoTok) bool { return x.is(":=") })
		for i, x := range s {
			if some && x.ident("in") {
				break
			}
			if x.kind == regoIdent && (some || i < assign || i+1 < len(s) && s[i+1].is("=")) {
				bound[x.text]++
			}
		}
		if len(s) > 2 && (s[1].is(":=") || s[1].is("=")) {
			if set, ok := regoLiterals(s[2:]); ok {
				local[s[0].text] = set
			}
		}
	}
	out := maps.Clone(t.top)
	for name, n := range bound {
		delete(out, name)
		if set, ok := local[name]; ok && n == 1 {
			out[name] = set
		}
	}
	return out
}

// literals reads ts as a literal collection, or as a name of one.
func (b regoBody) literals(ts []regoTok) ([]string, bool) {
	if len(ts) == 1 && ts[0].kind == regoIdent {
		set, ok := b.sets[ts[0].text]
		return slices.Clone(set), ok
	}
	return regoLiterals(ts)
}

// bind records `x := <input path>`, `x = <input path>` and `some x in <input
// array>`.
func (t *regoTypes) bind(b regoBody, s []regoTok) {
	if len(s) > 3 && s[0].ident("some") {
		in := slices.IndexFunc(s, func(x regoTok) bool { return x.ident("in") })
		if in < 2 {
			return
		}
		name := s[in-1].text
		if p, ok, lost := t.path(b, s[in+1:]); ok {
			b.alias[name] = regoPath{append(p.segs, "[]"), name}
		} else if lost {
			b.lost[name] = true
		}
		return
	}
	if len(s) < 3 || s[0].kind != regoIdent || !(s[1].is(":=") || s[1].is("=")) || s[0].text == "input" {
		return
	}
	name, rhs := s[0].text, s[2:]
	p, ok, lost := t.path(b, rhs)
	_, known := b.alias[rhs[0].text]
	switch {
	case ok && known, lost:
		b.lost[name] = true
	case ok:
		if len(p.segs) > 0 && p.segs[len(p.segs)-1] == "[]" {
			p.elem = name
		}
		b.alias[name] = p
	}
}

// regoLiterals reads a literal set or array of strings.
func regoLiterals(ts []regoTok) ([]string, bool) {
	if len(ts) < 2 || !(ts[0].is("{") || ts[0].is("[")) || regoClose(ts, 0) != len(ts)-1 {
		return nil, false
	}
	var out []string
	for i, x := range ts[1 : len(ts)-1] {
		switch {
		case i%2 == 0 && x.kind == regoString:
			out = append(out, x.text)
		case i%2 == 1 && x.is(","):
		default:
			return nil, false
		}
	}
	return out, len(out) > 0
}

// test reads one statement as a type test: the field's path and the literals.
func (t *regoTypes) test(b regoBody, s []regoTok) (regoPath, []string, bool) {
	side := func(ref, lit []regoTok) (regoPath, []string, bool) {
		p, ok, _ := t.path(b, ref)
		if !ok || p.field() == "" {
			return p, nil, false
		}
		if len(lit) == 1 && lit[0].kind == regoString {
			return p, []string{lit[0].text}, true
		}
		// {"A", "B"}[_] or names[_]
		if n := len(lit); n > 3 && lit[n-1].is("]") && lit[n-2].ident("_") && lit[n-3].is("[") {
			if set, ok := b.literals(lit[:n-3]); ok {
				return p, set, true
			}
		}
		return p, nil, false
	}
	depth := 0
	for i, x := range s {
		if depth == 0 && (x.is("==") || x.is("=")) {
			if p, set, ok := side(s[:i], s[i+1:]); ok {
				return p, set, true
			}
			return side(s[i+1:], s[:i])
		}
		if depth == 0 && x.ident("in") && !s[0].ident("some") {
			p, ok, _ := t.path(b, s[:i])
			set, literal := b.literals(s[i+1:])
			return p, set, ok && literal && p.field() != ""
		}
		depth, _ = regoDepth(x, depth)
	}
	// {"A", "B"}[input.kind]
	if n := len(s); n > 3 && s[0].is("{") {
		open := regoClose(s, 0)
		if open+1 < n && s[open+1].is("[") && s[n-1].is("]") {
			set, literal := regoLiterals(s[:open+1])
			p, ok, _ := t.path(b, s[open+2:n-1])
			return p, set, ok && literal && p.field() != ""
		}
	}
	return regoPath{}, nil, false
}

func (t *regoTypes) body(body []regoTok) regoVerdict {
	type found struct {
		types []string
		line  int
	}
	stmts := regoStatements(body)
	b := t.bindAll(stmts)
	tests := map[string]map[string]found{} // by field, then element
	var order []string
	excluded, other := map[string]bool{}, map[string]bool{}
	reason := ""
	note := func(r string) {
		if reason == "" {
			reason = r
		}
	}
	for _, s := range stmts {
		if s[0].ident("every") {
			if fields, unread := t.mentions(b, s); len(fields) > 0 || unread != "" {
				note("every")
			}
			continue
		}
		negated := s[0].ident("not")
		with := slices.ContainsFunc(s, func(x regoTok) bool { return x.ident("with") })
		if !negated && !with {
			if p, set, ok := t.test(b, s); ok {
				field := p.field()
				if tests[field] == nil {
					tests[field] = map[string]found{}
					order = append(order, field)
				}
				slices.Sort(set)
				set = slices.Compact(set)
				if had, seen := tests[field][p.elem]; seen {
					set = slices.DeleteFunc(set, func(n string) bool { return !slices.Contains(had.types, n) })
					tests[field][p.elem] = found{set, had.line}
				} else {
					tests[field][p.elem] = found{set, s[0].line}
				}
				continue
			}
		}
		fields, unread := t.mentions(b, s)
		if unread != "" {
			note(unread)
		}
		assigns := len(s) > 1 && s[1].is(":=") || s[0].ident("some")
		for _, f := range fields {
			switch {
			case with:
				note("with")
			case negated:
				note("negation")
				excluded[f] = true
			case slices.ContainsFunc(s, func(x regoTok) bool { return x.is("!=") }):
				note("unread-test")
				excluded[f] = true
			case !assigns:
				note("unread-test")
				other[f] = true
			}
		}
		if with {
			note("with")
		}
	}
	if len(order) == 0 {
		if reason != "" {
			return regoUnread(reason)
		}
		return regoVerdict{state: regoNotLimited}
	}
	field := order[0]
	v := regoVerdict{state: regoLimited, field: field}
	for _, one := range tests[field] {
		if v.types != nil && !slices.Equal(v.types, one.types) {
			return regoUnread("several-resources")
		}
		v.types = one.types
		if v.line == 0 || one.line < v.line {
			v.line = one.line
		}
	}
	switch {
	case len(v.types) == 0:
		return regoUnread("contradiction")
	case excluded[field]:
		return regoUnread("negation")
	case other[field] && len(v.types) > 1:
		return regoUnread("unread-test")
	}
	return v
}

// rule joins a rule's branches: limited only when every branch is, on one
// field.
func (t *regoTypes) rule(r regoStmtRule) regoVerdict {
	var out regoVerdict
	open := false
	for i, body := range r.branches {
		v := regoVerdict{state: regoNotLimited}
		if body != nil {
			v = t.body(body)
		}
		switch {
		case v.state == regoUnknown:
			return v
		case v.state == regoNotLimited:
			open = true
		case i == 0 || out.state != regoLimited:
			out = v
		case out.field != v.field:
			return regoUnread("several-fields")
		default:
			out.types = append(out.types, v.types...)
			slices.Sort(out.types)
			out.types = slices.Compact(out.types)
		}
	}
	if open {
		return regoVerdict{state: regoNotLimited}
	}
	return out
}
