package view

import (
	"cmp"
	"context"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/pelletier/go-toml/v2"
)

// Reasons a Python test file is unknown to test conservation, beside those of
// a Go file.
const (
	// TestsCollectionRules is a pytest config that names its own test files,
	// classes or functions, so a test gone by the default rules may still run.
	TestsCollectionRules = "collection-rules"
	// TestsBaseUnread is a test method of a class whose base is in another
	// file, so what pytest collects from it is not known.
	TestsBaseUnread = "base-unread"
	// TestsSkipUnread is a test that gained a decorator or mark that may be a
	// skip: one imported from a file or package that was not read, or one this
	// file builds from a skip or from such an import.
	TestsSkipUnread = "skip-unread"
)

var pytestConfigs = map[string]bool{"pytest.ini": true, ".pytest.ini": true, "pyproject.toml": true, "tox.ini": true, "setup.cfg": true}

// PythonTestFile says whether pytest reads the path as a test file by its
// default rules.
func PythonTestFile(name string) bool {
	base := path.Base(name)
	return strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py"))
}

// PytestConfigFile says whether the path is a file pytest reads rules from.
func PytestConfigFile(name string) bool { return pytestConfigs[path.Base(name)] }

// pyTest is one test pytest collects from a file, under its symbol key.
type pyTest struct {
	name                    string
	line, assertions, skips int
	// body is the body fingerprint, "" when it was withheld.
	body string
	// unread are the decorators and marks that may be skips.
	unread []string
}

type pyTestFile struct {
	name  string
	tests []pyTest
	// open are the classes with a base this file does not hold: true for one
	// pytest may or may not collect.
	open map[string]bool
	// bases is each open class's written bases.
	bases map[string]string
	// methods are the test methods written in any class, as CLASS.name.
	methods []string
	// held is the written text of each class with test methods that pytest
	// does not collect here, so another file's class may inherit them.
	held map[string]string
}

type pyClass struct {
	node  *pyNode
	name  string
	outer []*pyNode // decorators of the class and of those around it
	bases []string
}

type pyTestReader struct {
	source  []byte
	imports map[string]string // local name to dotted origin
	marks   map[string]bool   // module names bound to a skip mark
	local   map[string]string // module names that may skip to their mark
	defined map[string]bool   // module names this file binds itself
	star    bool              // a star import binds names that are not listed
}

var pySkips = map[string]bool{"pytest.mark.skip": true, "pytest.mark.skipif": true, "pytest.mark.xfail": true,
	"pytest.skip": true, "pytest.xfail": true, "unittest.skip": true, "unittest.skipIf": true,
	"unittest.skipUnless": true, "self.skipTest": true}

func (r *pyTestReader) text(n *pyNode) string { return string(r.source[n.start:n.end]) }

// dotted is the written name of an identifier or attribute chain with its
// imported head replaced, "" for any other expression.
func (r *pyTestReader) dotted(n *pyNode) string {
	switch n.kind {
	case "identifier":
		if origin, ok := r.imports[r.text(n)]; ok {
			return origin
		}
		return r.text(n)
	case "attribute":
		if len(n.kids) == 2 {
			if head := r.dotted(n.kids[0]); head != "" {
				return head + "." + r.text(n.kids[1])
			}
		}
	}
	return ""
}

// pyReadMarks are the packages whose decorators are known to be a skip or not.
var pyReadMarks = map[string]bool{"pytest": true, "unittest": true, "mock": true, "hypothesis": true, "functools": true}

var pyBuiltinDecorators = map[string]bool{"property": true, "classmethod": true, "staticmethod": true}

// unread adds the names n applies as a decorator or mark that may be skips.
func (r *pyTestReader) unread(n *pyNode, t *pyTest) {
	switch n.kind {
	case "list", "tuple":
		for _, kid := range n.kids {
			r.unread(kid, t)
		}
	case "decorator", "call":
		if len(n.kids) > 0 {
			r.unread(n.kids[0], t)
		}
	case "identifier", "attribute":
		head := n
		for head.kind == "attribute" && len(head.kids) > 0 {
			head = head.kids[0]
		}
		if head.kind != "identifier" {
			return
		}
		name := r.text(head)
		origin, imported := r.imports[name]
		switch mark, local := r.local[name]; {
		case local:
			t.unread = append(t.unread, mark)
		case imported:
			if root, _, _ := strings.Cut(origin, "."); !pyReadMarks[root] {
				t.unread = append(t.unread, r.dotted(n))
			}
		case r.star && !r.defined[name] && !pyBuiltinDecorators[name]:
			t.unread = append(t.unread, "*."+name)
		}
	}
}

// delegates adds what the body of a function written in the file may skip
// through: skips of its own and names that were not read.
func (r *pyTestReader) delegates(n *pyNode, skips *bool, t *pyTest) {
	switch n.kind {
	case "identifier", "attribute":
		if name := r.dotted(n); pySkips[name] || r.marks[name] || name == "unittest.SkipTest" {
			*skips = true
		}
	case "call", "decorator":
		r.unread(n, t)
	case "return_statement":
		for _, kid := range n.kids {
			r.unread(kid, t)
		}
	}
	for _, kid := range n.kids {
		r.delegates(kid, skips, t)
	}
}

// count adds the skips and, under assert, the assertions written in n.
func (r *pyTestReader) count(n *pyNode, assert bool, t *pyTest) {
	switch n.kind {
	case "identifier", "attribute":
		if name := r.dotted(n); pySkips[name] || r.marks[name] {
			t.skips++
			return
		}
		if n.kind == "attribute" {
			r.count(n.kids[0], assert, t)
			return
		}
	case "keyword_argument":
		r.count(n.kids[len(n.kids)-1], assert, t)
		return
	case "assert_statement":
		if assert {
			t.assertions++
		}
	case "call":
		if name := r.dotted(n.kids[0]); assert && (name == "pytest.raises" || strings.HasPrefix(name, "self.assert") && strings.Count(name, ".") == 1) {
			t.assertions++
		}
	}
	for _, kid := range n.kids {
		r.count(kid, assert, t)
	}
}

// statements calls fn for every statement of a scope, under if, try, with and
// loops, but not inside a function or a class.
func statements(n *pyNode, decorators []*pyNode, fn func(n *pyNode, decorators []*pyNode)) {
	for _, kid := range n.kids {
		switch kid.kind {
		case "decorated_definition":
			var own []*pyNode
			for _, part := range kid.kids {
				if part.kind == "decorator" {
					own = append(own, part)
				} else {
					fn(part, own)
				}
			}
		case "function_definition", "class_definition", "expression_statement", "import_statement", "import_from_statement":
			fn(kid, decorators)
		default:
			statements(kid, decorators, fn)
		}
	}
}

func (r *pyTestReader) imported(n *pyNode) {
	from, names := "", n.kids
	if n.kind == "import_from_statement" && len(names) > 0 {
		from, names = r.text(names[0])+".", names[1:]
	}
	for _, name := range names {
		switch {
		case name.kind == "wildcard_import":
			r.star = true
		case name.kind == "aliased_import" && len(name.kids) == 2:
			r.imports[r.text(name.kids[1])] = from + r.text(name.kids[0])
		case name.kind == "dotted_name" && from != "":
			r.imports[r.text(name)] = from + r.text(name)
		case name.kind == "dotted_name":
			root, _, _ := strings.Cut(r.text(name), ".")
			r.imports[root] = root
		}
	}
}

// assigned returns the name and value of a NAME = value statement.
func (r *pyTestReader) assigned(n *pyNode) (string, *pyNode) {
	if n.kind != "expression_statement" || len(n.kids) != 1 || n.kids[0].kind != "assignment" {
		return "", nil
	}
	parts := n.kids[0].kids
	if len(parts) < 2 || parts[0].kind != "identifier" {
		return "", nil
	}
	return r.text(parts[0]), parts[len(parts)-1]
}

// readPythonTests reads one file. ok is false when it was not parsed whole.
func readPythonTests(ctx context.Context, reader *lang.Reader, name string, src []byte) (pyTestFile, bool) {
	out := pyTestFile{name: name, open: map[string]bool{}, bases: map[string]string{}, held: map[string]string{}}
	if _, reason := extractor.ScanPythonLexical(ctx, src); reason != "" {
		return out, false
	}
	root, err := parsePythonNodes(ctx, src)
	result, readErr := reader.Extract(ctx, lang.File{Path: name, Src: src})
	if err != nil || readErr != nil || result.Skipped != "" {
		return out, false
	}
	bodies := map[int]string{}
	for _, s := range result.Symbols {
		if s.Node != nil && s.BodyFingerprint != "" {
			bodies[s.Node.StartByte] = s.BodyFingerprint
		}
	}
	r := &pyTestReader{source: src, imports: map[string]string{}, marks: map[string]bool{},
		local: map[string]string{}, defined: map[string]bool{}}
	index := lang.NewSourceIndex(src)

	var module []*pyNode // the values of pytestmark
	var functions []pyTest
	classes := map[string]*pyClass{}
	var order []string
	collected := true

	function := func(n *pyNode, decorators, outer []*pyNode, prefix string) (pyTest, bool) {
		if n.kind != "function_definition" || len(n.kids) < 2 || !strings.HasPrefix(r.text(n.kids[0]), "test") {
			return pyTest{}, false
		}
		at, _ := index.Range(n.start, n.end)
		start := n.start // a symbol's node starts at its first decorator
		if len(decorators) > 0 {
			start = decorators[0].start
		}
		t := pyTest{name: prefix + r.text(n.kids[0]), line: int(at.Line), body: bodies[start]}
		for _, d := range decorators {
			if len(d.kids) > 0 {
				target := d.kids[0]
				if target.kind == "call" {
					target = target.kids[0]
				}
				if r.dotted(target) == "pytest.fixture" {
					return pyTest{}, false
				}
			}
		}
		for _, d := range slices.Concat(decorators, outer) {
			r.count(d, false, &t)
			r.unread(d, &t)
		}
		r.count(n.kids[len(n.kids)-1], true, &t)
		return t, true
	}

	var class func(n *pyNode, decorators []*pyNode, prefix string)
	class = func(n *pyNode, decorators []*pyNode, prefix string) {
		c := &pyClass{node: n.kids[len(n.kids)-1], name: prefix + r.text(n.kids[0]), outer: decorators}
		for _, part := range n.kids[1 : len(n.kids)-1] {
			if part.kind != "argument_list" {
				continue
			}
			for _, base := range part.kids {
				if base.kind == "keyword_argument" {
					continue
				}
				if base.kind == "subscript" && len(base.kids) > 0 {
					base = base.kids[0]
				}
				written := r.dotted(base)
				if written == "" {
					written = r.text(base)
				}
				c.bases = append(c.bases, written)
			}
		}
		if _, ok := classes[c.name]; !ok {
			order = append(order, c.name)
		}
		classes[c.name] = c
		statements(c.node, nil, func(kid *pyNode, own []*pyNode) {
			if kid.kind == "class_definition" {
				class(kid, slices.Concat(decorators, own), c.name+".")
			} else if kid.kind == "function_definition" && len(kid.kids) > 1 && strings.HasPrefix(r.text(kid.kids[0]), "test") {
				out.methods = append(out.methods, c.name+"."+r.text(kid.kids[0]))
			}
		})
	}

	statements(root, nil, func(n *pyNode, decorators []*pyNode) {
		switch n.kind {
		case "import_statement", "import_from_statement":
			r.imported(n)
		case "function_definition":
			if len(n.kids) < 2 {
				return
			}
			name, skips, probe := r.text(n.kids[0]), false, pyTest{}
			r.defined[name] = true
			r.delegates(n.kids[len(n.kids)-1], &skips, &probe)
			switch {
			case skips:
				r.local[name] = "local." + name + "+skip"
			case len(probe.unread) > 0:
				r.local[name] = "local." + name
			}
		case "expression_statement":
			switch name, value := r.assigned(n); {
			case name == "pytestmark":
				module = append(module, value)
			case name == "__test__" && r.text(value) == "False":
				collected = false
			case name != "":
				r.defined[name] = true
				probe := pyTest{}
				if r.count(value, false, &probe); probe.skips > 0 {
					r.marks[name] = true
				} else if r.unread(value, &probe); len(probe.unread) > 0 {
					r.local[name] = probe.unread[0]
				}
			}
		case "class_definition":
			r.defined[r.text(n.kids[0])] = true
			class(n, decorators, "")
		}
	})
	statements(root, nil, func(n *pyNode, decorators []*pyNode) {
		if t, ok := function(n, decorators, module, ""); ok {
			functions = append(functions, t)
		}
	})

	// lineage is a class and its bases held by this file, the class first.
	var lineage func(c *pyClass, seen map[*pyClass]bool) (chain []*pyClass, unittest, open bool)
	lineage = func(c *pyClass, seen map[*pyClass]bool) (chain []*pyClass, unittest, open bool) {
		if seen[c] {
			return nil, false, false
		}
		seen[c] = true
		chain = []*pyClass{c}
		outer := c.name[:strings.LastIndexByte(c.name, '.')+1]
		for _, base := range c.bases {
			held := classes[outer+base]
			if held == nil || held == c {
				held = classes[base]
			}
			switch {
			case held != nil && held != c:
				more, u, o := lineage(held, seen)
				chain, unittest, open = append(chain, more...), unittest || u, open || o
			case strings.HasSuffix(base, "TestCase"):
				unittest = true
			case base != "object":
				open = true
			}
		}
		return chain, unittest, open
	}
	found := map[string]pyTest{}
	for _, t := range functions {
		found[t.name] = t
	}
	for _, name := range order {
		c := classes[name]
		chain, unittest, open := lineage(c, map[*pyClass]bool{})
		var marks []*pyNode
		methods := map[string]pyTest{}
		hasInit, off := false, false
		// Bases are read first, so a class's own method replaces theirs.
		for _, held := range slices.Backward(chain) {
			marks = append(marks, held.outer...)
			statements(held.node, nil, func(n *pyNode, _ []*pyNode) {
				switch name, value := r.assigned(n); name {
				case "pytestmark":
					marks = append(marks, value)
				case "__test__":
					off = r.text(value) == "False"
				}
				if n.kind == "function_definition" && len(n.kids) > 1 {
					hasInit = hasInit || r.text(n.kids[0]) == "__init__" || r.text(n.kids[0]) == "__new__"
				}
			})
		}
		for _, held := range slices.Backward(chain) {
			statements(held.node, nil, func(n *pyNode, decorators []*pyNode) {
				if t, ok := function(n, decorators, slices.Concat(module, marks), name+"."); ok {
					methods[t.name] = t
				}
			})
		}
		// A class with __init__ is no base pytest collects from.
		if hasInit && !unittest {
			continue
		}
		named := !slices.ContainsFunc(strings.Split(name, "."), func(part string) bool { return !strings.HasPrefix(part, "Test") })
		if off || !unittest && !named || !PythonTestFile(path.Base(out.name)) {
			if slices.ContainsFunc(out.methods, func(m string) bool { return strings.HasPrefix(m, name+".") }) {
				var text []string
				for _, d := range c.outer {
					text = append(text, r.text(d))
				}
				out.held[name] = strings.Join(append(append(text, c.bases...), r.text(c.node)), "\n")
			}
		}
		if off {
			continue
		}
		if open {
			out.open[name] = !unittest && !named
			out.bases[name] = strings.Join(c.bases, ",")
		}
		if unittest || named {
			for key, t := range methods {
				found[key] = t
			}
		}
	}
	if collected {
		for _, t := range found {
			out.tests = append(out.tests, t)
		}
	}
	slices.SortFunc(out.tests, func(a, b pyTest) int { return a.line - b.line + strings.Compare(a.name, b.name) })
	return out, true
}

// pytestRules says whether a config sets which files, classes or functions
// pytest collects. ok is false when it does not parse.
func pytestRules(name string, src []byte) (own, ok bool) {
	keys := []string{"python_files", "python_classes", "python_functions"}
	if path.Base(name) == "pyproject.toml" {
		var doc struct {
			Tool struct {
				Pytest map[string]any `toml:"pytest"`
			} `toml:"tool"`
		}
		if toml.Unmarshal(src, &doc) != nil {
			return false, false
		}
		options, _ := doc.Tool.Pytest["ini_options"].(map[string]any)
		return slices.ContainsFunc(keys, func(k string) bool { return doc.Tool.Pytest[k] != nil || options[k] != nil }), true
	}
	section := "[pytest]"
	if path.Base(name) == "setup.cfg" {
		section = "[tool:pytest]"
	}
	in := false
	for line := range strings.Lines(string(src)) {
		if strings.HasPrefix(line, "[") {
			in = strings.TrimSpace(line) == section
			continue
		}
		key := line
		if n := strings.IndexAny(line, "=:"); n >= 0 {
			key = line[:n]
		}
		if in && slices.Contains(keys, strings.TrimRight(key, " \t\r\n")) {
			return true, true
		}
	}
	return false, true
}

// readPythonTestConservation is ReadTestConservation for the tests pytest
// collects by its default rules. unchanged holds the new tree's test files that
// the change does not touch, where a removed test's body may be, and the
// pytest configs.
func readPythonTestConservation(ctx context.Context, sources, unchanged []TestSource) TestConservation {
	out := TestConservation{Removed: []TestPosition{}, Renamed: []TestMove{}, Skipped: []TestPosition{},
		Weakened: []TestAssertions{}, Unknown: []ReviewSectionUnknown{}}
	sources = slices.Clone(sources)
	slices.SortStableFunc(sources, func(a, b TestSource) int { return strings.Compare(a.Path, b.Path) })
	if !slices.ContainsFunc(sources, func(s TestSource) bool { return strings.HasSuffix(s.Path, ".py") }) {
		return out
	}
	unknown := func(path, side, reason string) {
		out.Unknown = append(out.Unknown, ReviewSectionUnknown{Path: path, Side: side, Reason: reason})
	}
	reader, err := lang.New()
	if err != nil {
		for _, s := range sources {
			if PythonTestFile(s.Path) {
				unknown(s.Path, "old", ReviewUnreadable)
			}
		}
		return out
	}

	ownRules := false
	// A config in the context was read as it is written, so it replaces the
	// review's own reading of the same path.
	given := map[string]bool{}
	for _, s := range unchanged {
		given[s.Path] = true
	}
	configs := slices.Clone(unchanged)
	for _, s := range sources {
		if !given[s.Path] {
			configs = append(configs, s)
		}
	}
	for _, s := range configs {
		if !PytestConfigFile(s.Path) {
			continue
		}
		dir := path.Dir(s.Path)
		if dir != "." && !slices.ContainsFunc(sources, func(t TestSource) bool { return strings.HasPrefix(t.Path, dir+"/") }) {
			continue
		}
		for _, c := range []struct {
			side, unread string
			src          []byte
		}{{"old", s.OldUnread, s.Old}, {"new", s.NewUnread, s.New}} {
			own, ok := pytestRules(s.Path, c.src)
			reason := c.unread
			switch {
			case reason != "":
			case !ok:
				reason = TestsUnparsed
			case own:
				reason = TestsCollectionRules
			default:
				continue
			}
			ownRules = true
			unknown(s.Path, c.side, reason)
		}
	}

	newUnread := false
	read := func(name, side string, src []byte, unread string) *pyTestFile {
		if unread == "" && src == nil {
			return nil
		}
		if unread == "" {
			if file, ok := readPythonTests(ctx, reader, name, src); ok {
				return &file
			}
			unread = TestsUnparsed
		}
		newUnread = newUnread || side == "new"
		unknown(name, side, unread)
		return nil
	}

	olds, news := make([]*pyTestFile, len(sources)), make([]*pyTestFile, len(sources))
	for i, s := range sources {
		switch {
		case PythonTestFile(s.Path):
			olds[i] = read(s.Path, "old", s.Old, s.OldUnread)
			news[i] = read(s.Path, "new", s.New, s.NewUnread)
		case strings.HasSuffix(s.Path, ".py"):
			// A class here may be the base of a test class.
			if s.OldUnread != "" || !strings.Contains(string(s.Old), "def test") {
				continue
			}
			was, wasOK := readPythonTests(ctx, reader, s.Path, s.Old)
			now, nowOK := readPythonTests(ctx, reader, s.Path, s.New)
			if !wasOK || s.NewUnread != "" || s.New != nil && !nowOK || heldChanged(was, now) {
				unknown(s.Path, "old", TestsBaseUnread)
			}
		default:
			switch s.NewUnread {
			case ResidualNestedRepo, ResidualUnreadable, ResidualNameInvalid:
				newUnread = true
			}
		}
	}

	bodies := map[string]TestPosition{}
	home := func(name string, file *pyTestFile) {
		for _, t := range file.tests {
			if _, ok := bodies[t.body]; !ok && t.body != "" {
				bodies[t.body] = TestPosition{name, t.line, t.name}
			}
		}
	}
	for i, file := range news {
		if file != nil {
			home(sources[i].Path, file)
		}
	}
	homesRead := false
	readHomes := func() {
		if homesRead {
			return
		}
		homesRead = true
		for _, s := range unchanged {
			if PythonTestFile(s.Path) {
				if file := read(s.Path, "new", s.New, s.NewUnread); file != nil {
					home(s.Path, file)
				}
			}
		}
	}

	for i, old := range olds {
		s := sources[i]
		// An unread new side of this path says nothing about its old tests.
		if old == nil || news[i] == nil && (s.New != nil || s.NewUnread != "") {
			continue
		}
		now := &pyTestFile{}
		if news[i] != nil {
			now = news[i]
		}
		baseUnread, moveUnread, skipUnread := heldChanged(*old, *now), false, false
		for name, maybe := range old.open {
			// Methods inherited from another file leave with their class or base.
			if bases, ok := now.bases[name]; !maybe && (!ok || bases != old.bases[name]) {
				baseUnread = true
			}
		}
		for name, maybe := range old.open {
			if maybe && slices.ContainsFunc(old.methods, func(m string) bool {
				return strings.HasPrefix(m, name+".") && !slices.Contains(now.methods, m)
			}) {
				baseUnread = true
			}
		}
		for _, was := range old.tests {
			at := slices.IndexFunc(now.tests, func(t pyTest) bool { return t.name == was.name })
			if at >= 0 {
				t := now.tests[at]
				position := TestPosition{s.Path, t.line, t.name}
				if t.skips > was.skips {
					out.Skipped = append(out.Skipped, position)
				} else if slices.ContainsFunc(t.unread, func(mark string) bool { return !slices.Contains(was.unread, mark) }) {
					skipUnread = true
				}
				if t.assertions < was.assertions {
					out.Weakened = append(out.Weakened, TestAssertions{position, was.assertions, t.assertions})
				}
				continue
			}
			from := TestPosition{s.Path, was.line, was.name}
			to, ok := bodies[was.body]
			if !ok {
				readHomes()
				to, ok = bodies[was.body]
			}
			class := was.name[:max(strings.LastIndexByte(was.name, '.'), 0)]
			switch _, open := now.open[class]; {
			case ok:
				out.Renamed = append(out.Renamed, TestMove{Old: from, New: to})
			case open:
				baseUnread = true
			case ownRules:
			case newUnread || was.body == "":
				moveUnread = true
			default:
				out.Removed = append(out.Removed, from)
			}
		}
		if baseUnread {
			unknown(s.Path, "old", TestsBaseUnread)
		}
		if skipUnread {
			unknown(s.Path, "new", TestsSkipUnread)
		}
		if moveUnread {
			unknown(s.Path, "old", TestsMoveUnread)
		}
	}
	sortPythonTests(&out)
	return out
}

// heldChanged says whether a class another file may inherit from differs.
func heldChanged(old, now pyTestFile) bool {
	for name, text := range old.held {
		if now.held[name] != text {
			return true
		}
	}
	return false
}

func sortPythonTests(out *TestConservation) {
	at := func(a, b TestPosition) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Name, b.Name))
	}
	slices.SortFunc(out.Removed, at)
	slices.SortFunc(out.Skipped, at)
	slices.SortFunc(out.Renamed, func(a, b TestMove) int { return at(a.Old, b.Old) })
	slices.SortFunc(out.Weakened, func(a, b TestAssertions) int { return at(a.TestPosition, b.TestPosition) })
	slices.SortFunc(out.Unknown, compareUnknown)
}

// AddReviewPythonTests adds to doc's test section what the change in did to the
// tests pytest collects by its default rules. unchanged holds the pytest
// configs as written and the new tree's Python test files that the change does
// not touch, where a removed test's body may be. Review alone reads Go tests
// only.
func AddReviewPythonTests(ctx context.Context, doc *ReviewDoc, in ReviewInput, unchanged []TestSource) {
	python := readPythonTestConservation(ctx, reviewPythonSources(in), unchanged)
	out := &doc.Tests
	out.Removed = append(out.Removed, python.Removed...)
	out.Renamed = append(out.Renamed, python.Renamed...)
	out.Skipped = append(out.Skipped, python.Skipped...)
	out.Weakened = append(out.Weakened, python.Weakened...)
	out.Unknown = append(out.Unknown, python.Unknown...)
	sortPythonTests(out)
	out.Unknown = slices.Compact(out.Unknown)
}

// reviewPythonSources is every path of the tree delta, decided, moved and
// undecided, with what was read of each side.
func reviewPythonSources(in ReviewInput) []TestSource {
	// side is what was read of a side the tree has.
	side := func(read *ReviewRead) ([]byte, string) {
		switch {
		case read == nil:
			return nil, ReviewUnreadable
		case read.Err != "":
			return nil, read.Err
		case read.Result.Skipped != "":
			return nil, read.Result.Skipped
		case read.Source == nil:
			return nil, ReviewUnreadable
		}
		return read.Source, ""
	}
	files := map[string]ReviewFile{}
	for _, f := range in.Files {
		files[f.Path] = f
	}
	var sources []TestSource
	for _, e := range in.Delta.Entries {
		s := TestSource{Path: e.Path}
		if e.Old != nil {
			s.Old, s.OldUnread = side(files[e.Path].Old)
		}
		if e.New != nil {
			s.New, s.NewUnread = side(files[e.Path].New)
		}
		sources = append(sources, s)
	}
	moved := map[[2]string]ReviewMoveFile{}
	for _, m := range in.Moved {
		moved[[2]string{m.From, m.To}] = m
	}
	for _, m := range in.Delta.Moves {
		read := moved[[2]string{m.From, m.To}]
		from, to := TestSource{Path: m.From}, TestSource{Path: m.To}
		from.Old, from.OldUnread = side(read.Old)
		to.New, to.NewUnread = side(read.New)
		sources = append(sources, from, to)
	}
	for _, s := range slices.Concat(in.Delta.Old.Skipped, in.Delta.Old.Residuals) {
		sources = append(sources, TestSource{Path: s.Path, OldUnread: s.Reason})
	}
	for _, s := range slices.Concat(in.Delta.New.Skipped, in.Delta.New.Residuals) {
		sources = append(sources, TestSource{Path: s.Path, NewUnread: s.Reason})
	}
	return sources
}
