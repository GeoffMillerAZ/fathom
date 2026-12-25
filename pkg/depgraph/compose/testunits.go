package compose

import (
	"context"
	"encoding/json"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
	"github.com/pelletier/go-toml/v2"
)

// TestUnit is the runner configuration that collects a test file. Dir is where
// the runner starts and Config is the file that configures it.
type TestUnit struct {
	Runner string `json:"runner"`
	Dir    string `json:"dir"`
	Config string `json:"config"`
}

// TestMembership is the unit of one file, or the reason it was not decided.
type TestMembership struct {
	Unit    *TestUnit
	Unknown string
}

// FindTestUnits reads the pytest unit of Python files and the jest unit of
// TypeScript files, by path. A file is a member only when the configuration
// that would collect it was read in full. A file that may be a test but is not
// proven one is unknown. Other files have no entry. No configuration is run.
// Provisional.
func FindTestUnits(ctx context.Context, fsys fs.FS, files []view.FileRole, maxFileBytes int64) map[string]TestMembership {
	r := &testUnitReader{ctx: ctx, fsys: fsys, limit: maxFileBytes, pytest: map[string]*pytestUnit{}, jest: map[string]*jestUnit{}}
	out := map[string]TestMembership{}
	modules := map[string][]string{} // unit and module name to paths
	for _, file := range files {
		var m TestMembership
		switch path.Ext(file.Path) {
		case ".py":
			m = r.python(file)
			if key := r.moduleKey(file.Path); key != "" {
				modules[key] = append(modules[key], file.Path)
			}
		case ".ts", ".tsx":
			m = r.typescript(file)
		}
		if m != (TestMembership{}) {
			out[file.Path] = m
		}
	}
	for _, paths := range modules {
		if len(paths) > 1 {
			for _, p := range paths {
				if out[p].Unit != nil {
					out[p] = TestMembership{Unknown: "another test module has the same import name"}
				}
			}
		}
	}
	return out
}

type testUnitReader struct {
	ctx    context.Context
	fsys   fs.FS
	limit  int64
	pytest map[string]*pytestUnit // by directory, nil where none
	jest   map[string]*jestUnit
}

func (r *testUnitReader) exists(name string) bool {
	_, err := fs.Stat(r.fsys, name)
	return err == nil
}

func (r *testUnitReader) read(name string) ([]byte, bool) {
	return readEntrySource(r.ctx, r.fsys, name, r.limit)
}

// Python.

type pytestUnit struct {
	TestUnit
	unknown   string
	testpaths []string
	norecurse []string
	importlib bool
}

var pytestConfigs = []string{"pytest.toml", ".pytest.toml", "pytest.ini", ".pytest.ini", "pyproject.toml", "tox.ini", "setup.cfg"}

// pytestValueOptions take the next word as their value and do not select tests.
var pytestValueOptions = strings.Fields("-n -p -r -W --asyncio-mode --capture --color --cov --cov-config --cov-report " +
	"--dist --doctest-glob --durations --durations-min --import-mode --junitxml --log-cli-level --log-level " +
	"--maxfail --numprocesses --reruns --show-capture --tb --timeout --verbosity")

var pytestNoRecurse = []string{"*.egg", ".*", "_darcs", "build", "CVS", "dist", "node_modules", "venv", "{arch}"}

func (r *testUnitReader) pytestAt(dir string) *pytestUnit {
	if u, ok := r.pytest[dir]; ok {
		return u
	}
	var unit *pytestUnit
	for _, name := range pytestConfigs {
		config := path.Join(dir, name)
		if !r.exists(config) {
			continue
		}
		u := &pytestUnit{TestUnit: TestUnit{Runner: "pytest", Dir: dir, Config: config}, norecurse: pytestNoRecurse}
		src, ok := r.read(config)
		if !ok {
			u.unknown, unit = "pytest configuration not read", u
			break
		}
		options, found, why := pytestOptions(name, src)
		if !found && why == "" {
			continue
		}
		u.unknown, unit = why, u
		if why == "" {
			u.apply(options)
		}
		break
	}
	if unit == nil && dir != "." {
		unit = r.pytestAt(path.Dir(dir))
	}
	r.pytest[dir] = unit
	return unit
}

// pytestOptions returns the pytest table of one configuration file. A list
// value is joined by spaces.
func pytestOptions(name string, src []byte) (map[string]string, bool, string) {
	const unread = "pytest configuration not parsed"
	out := map[string]string{}
	if path.Ext(name) == ".toml" {
		var doc map[string]any
		if toml.Unmarshal(src, &doc) != nil {
			return nil, false, unread
		}
		table, found := doc["pytest"].(map[string]any)
		if name == "pyproject.toml" {
			tool, _ := doc["tool"].(map[string]any)
			table, found = tool["pytest"].(map[string]any)
			if ini, ok := table["ini_options"].(map[string]any); ok {
				table = ini
			}
		} else {
			found = true
		}
		for key, value := range table {
			switch v := value.(type) {
			case string:
				out[key] = v
			case []any:
				for _, item := range v {
					s, _ := item.(string)
					out[key] += s + " "
				}
			default:
				out[key] = ""
			}
		}
		return out, found, ""
	}
	section := "[pytest]"
	if name == "setup.cfg" {
		section = "[tool:pytest]"
	}
	found, inside, key := strings.HasSuffix(name, "pytest.ini"), false, ""
	for _, raw := range strings.Split(string(src), "\n") {
		text := strings.TrimSpace(raw)
		switch {
		case text == "" || text[0] == '#' || text[0] == ';':
		case raw[0] == ' ' || raw[0] == '\t':
			if inside && key != "" {
				out[key] += " " + text
			}
		case text[0] == '[':
			inside, key = text == section, ""
			found = found || inside
		case inside:
			k, v, ok := strings.Cut(text, "=")
			if !ok {
				return nil, false, unread
			}
			key = strings.TrimSpace(k)
			out[key] = strings.TrimSpace(v)
		}
	}
	return out, found, ""
}

func (u *pytestUnit) apply(options map[string]string) {
	for _, key := range []string{"python_files", "python_classes", "python_functions"} {
		if _, ok := options[key]; ok {
			u.unknown = "custom " + key
			return
		}
	}
	previous := ""
	for _, arg := range strings.Fields(options["addopts"]) {
		arg = strings.Trim(arg, `"'`)
		// A bare word that no option takes is a path that narrows collection.
		positional := !strings.HasPrefix(arg, "-") && !slices.Contains(pytestValueOptions, previous)
		previous = arg
		switch {
		case strings.HasSuffix(arg, "importlib"):
			u.importlib = true
		case strings.HasPrefix(arg, "--ignore"), strings.HasPrefix(arg, "--deselect"), strings.HasPrefix(arg, "-k"),
			strings.HasPrefix(arg, "-m"), strings.HasPrefix(arg, "-o"), strings.HasPrefix(arg, "-c"),
			strings.HasPrefix(arg, "--override-ini"), strings.HasPrefix(arg, "--config-file"),
			strings.HasPrefix(arg, "--rootdir"), strings.HasPrefix(arg, "--pyargs"), strings.HasPrefix(arg, "@"),
			positional:
			u.unknown = "addopts changes what is collected"
			return
		}
	}
	for _, p := range strings.Fields(options["testpaths"]) {
		if strings.ContainsAny(p, "*?[") {
			u.unknown = "testpaths holds a glob"
			return
		}
		u.testpaths = append(u.testpaths, path.Join(u.Dir, p))
	}
	if value, ok := options["norecursedirs"]; ok {
		u.norecurse = strings.Fields(value)
	}
}

func within(dir, name string) bool {
	return dir == "." || name == dir || strings.HasPrefix(name, dir+"/")
}

// pythonTestName reports the default python_files.
func pythonTestName(base string) bool {
	return strings.HasSuffix(base, ".py") && (strings.HasPrefix(base, "test_") || strings.HasSuffix(base, "_test.py"))
}

// moduleKey is the unit and import name of a python_files match, or "" where
// import names need not be unique. A file that is not proven a member still
// takes its name.
func (r *testUnitReader) moduleKey(name string) string {
	u := r.pytestAt(path.Dir(name))
	base := path.Base(name)
	if u == nil || u.unknown != "" || u.importlib || !pythonTestName(base) {
		return ""
	}
	module, dir := strings.TrimSuffix(base, ".py"), path.Dir(name)
	for dir != "." && r.exists(path.Join(dir, "__init__.py")) {
		module, dir = path.Base(dir)+"."+module, path.Dir(dir)
	}
	return u.Dir + "\x00" + module
}

func (r *testUnitReader) python(file view.FileRole) TestMembership {
	name := file.Path
	named := pythonTestName(path.Base(name))
	candidate := named || file.Role == view.RoleTest
	unknown := func(why string) TestMembership { return TestMembership{Unknown: why} }
	u := r.pytestAt(path.Dir(name))
	switch {
	case u == nil && candidate:
		return unknown("no pytest configuration found")
	case u == nil:
		return TestMembership{}
	case u.unknown != "":
		// A configuration that was not read may name any file.
		return unknown(u.unknown)
	case !candidate:
		return TestMembership{}
	case !named:
		return unknown("the name does not match python_files")
	case len(u.testpaths) > 0 && !slices.ContainsFunc(u.testpaths, func(p string) bool { return within(p, name) }):
		return unknown("outside testpaths")
	}
	for dir := path.Dir(name); ; dir = path.Dir(dir) {
		conftest := path.Join(dir, "conftest.py")
		if r.exists(conftest) {
			src, ok := r.read(conftest)
			if !ok {
				return unknown("conftest.py not read")
			}
			if conftestCollects.Match(src) {
				return unknown("conftest.py changes collection")
			}
		}
		if dir == u.Dir {
			break
		}
		for _, pattern := range u.norecurse {
			subject := path.Base(dir)
			if strings.Contains(pattern, "/") {
				subject = dir
			}
			if ok, err := path.Match(pattern, subject); ok || err != nil {
				return unknown("under a directory pytest does not recurse into")
			}
		}
		if r.exists(path.Join(dir, "pyvenv.cfg")) {
			return unknown("inside a virtual environment")
		}
	}
	src, ok := r.read(name)
	if !ok {
		return unknown("not read")
	}
	if pythonSkips.Match(src) || !hasPythonTest(pythonCode(src)) {
		return unknown("no test that is certainly collected")
	}
	return TestMembership{Unit: &u.TestUnit}
}

var (
	conftestCollects = regexp.MustCompile(`collect_ignore|pytest_ignore_collect|pytest_collect|pytest_pycollect|pytest_plugins`)
	pythonSkips      = regexp.MustCompile(`importorskip|allow_module_level|__test__|SkipTest`)
	pythonTestDef    = regexp.MustCompile(`^(async\s+)?def\s+test`)
	pythonClass      = regexp.MustCompile(`^class\s+(\w+)\s*(?:\(([^)]*)\))?\s*:`)
)

// pythonCode drops comments and the content of string literals.
func pythonCode(src []byte) string {
	var b strings.Builder
	s := string(src)
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '#':
			for i+1 < len(s) && s[i+1] != '\n' {
				i++
			}
		case '"', '\'':
			quote := s[i : i+1]
			if triple := strings.Repeat(quote, 3); strings.HasPrefix(s[i:], triple) {
				quote = triple
			}
			b.WriteString(`""`)
			for i += len(quote); i < len(s) && !strings.HasPrefix(s[i:], quote); i++ {
				if s[i] == '\\' {
					i++
				} else if s[i] == '\n' {
					if len(quote) == 1 {
						break
					}
					b.WriteString("\n ") // never a new top-level line
				}
			}
			i += len(quote) - 1
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// hasPythonTest reports a test that pytest collects under its default names:
// a top-level test function, or a method of a top-level unittest case or of a
// plain Test class without a constructor. Fixtures do not count.
func hasPythonTest(code string) bool {
	lines := strings.Split(code, "\n")
	fixture := false
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "@"):
			fixture = fixture || strings.Contains(line, "fixture")
			continue
		case line == "" || line[0] == ' ' || line[0] == '\t' || line[0] == ')':
			continue
		case pythonTestDef.MatchString(line) && !fixture:
			return true
		}
		fixture = false
		class := pythonClass.FindStringSubmatch(strings.Join(lines[i:min(i+8, len(lines))], "\n"))
		if class == nil {
			continue
		}
		unit := slices.ContainsFunc(strings.Split(class[2], ","), func(b string) bool {
			b = strings.TrimSpace(b)
			last := b[strings.LastIndex(b, ".")+1:]
			return last == "TestCase" || last == "IsolatedAsyncioTestCase"
		})
		plain := strings.HasPrefix(class[1], "Test") && slices.Contains([]string{"", "object"}, strings.TrimSpace(class[2]))
		if (unit || plain) && classHasTest(lines[i+strings.Count(class[0], "\n")+1:], unit) {
			return true
		}
	}
	return false
}

func classHasTest(lines []string, unit bool) bool {
	indent, test, fixture := "", false, false
	for _, line := range lines {
		text := strings.TrimLeft(line, " \t")
		if text == "" {
			continue
		}
		lead := line[:len(line)-len(text)]
		if lead == "" {
			break
		}
		if indent == "" {
			indent = lead
		}
		if lead != indent {
			continue
		}
		if strings.HasPrefix(text, "@") {
			fixture = fixture || strings.Contains(text, "fixture")
			continue
		}
		if !unit && (strings.HasPrefix(text, "def __init__") || strings.HasPrefix(text, "def __new__")) {
			return false
		}
		test = test || pythonTestDef.MatchString(text) && !fixture
		fixture = false
	}
	return test
}

// TypeScript.

type jestUnit struct {
	TestUnit
	unknown       string
	roots         []string
	match, ignore []*regexp.Regexp
}

var jestConfigs = []string{"jest.config.js", "jest.config.ts", "jest.config.mjs", "jest.config.cjs", "jest.config.cts", "jest.config.json"}

// jestRoot stands for the absolute directory of the tree.
const jestRoot = "/ROOT"

var (
	jestDefaultName  = regexp.MustCompile(`(^|/)__tests__/|(^|[./])(test|spec)\.tsx?$`)
	jestDefaultMatch = []string{"**/__tests__/**/*.[jt]s?(x)", "**/?(*.)+(spec|test).[jt]s?(x)"}
)

func (r *testUnitReader) jestAt(dir string) *jestUnit {
	if u, ok := r.jest[dir]; ok {
		return u
	}
	var found []string
	for _, name := range jestConfigs {
		if config := path.Join(dir, name); r.exists(config) {
			found = append(found, config)
		}
	}
	var options map[string]any
	why := ""
	if manifest := path.Join(dir, "package.json"); r.exists(manifest) {
		src, ok := r.read(manifest)
		var doc map[string]any
		switch {
		case !ok || json.Unmarshal(src, &doc) != nil:
			found, why = append(found, manifest), "package.json not read"
		case doc["jest"] != nil:
			found = append(found, manifest)
			if options, ok = doc["jest"].(map[string]any); !ok {
				why = "jest configuration is not an object"
			}
		}
	}
	var unit *jestUnit
	switch {
	case len(found) == 0 && dir != ".":
		unit = r.jestAt(path.Dir(dir))
	case len(found) > 0:
		unit = &jestUnit{TestUnit: TestUnit{Runner: "jest", Dir: dir, Config: found[0]}, unknown: why}
		switch {
		case len(found) > 1:
			unit.unknown = "more than one jest configuration"
		case why == "" && path.Base(found[0]) != "package.json":
			src, ok := r.read(found[0])
			if ok {
				options, ok = jestLiteral(src, path.Ext(found[0]) == ".json")
			}
			if !ok {
				unit.unknown = "jest configuration is computed or not read"
			}
		}
		if unit.unknown == "" {
			unit.unknown = unit.apply(options)
		}
	}
	r.jest[dir] = unit
	return unit
}

// apply returns why the options cannot be followed, or "".
func (u *jestUnit) apply(options map[string]any) string {
	base := path.Join(jestRoot, u.Dir)
	if v, ok := options["rootDir"]; ok {
		s, ok := v.(string)
		if !ok || path.IsAbs(s) {
			return "rootDir not read"
		}
		base = path.Join(base, s)
	}
	for _, key := range []string{"projects", "runner", "testSequencer", "filter", "haste"} {
		if _, ok := options[key]; ok {
			return key + " is set"
		}
	}
	if v, ok := options["preset"]; ok {
		if s, _ := v.(string); s != "ts-jest" && !strings.HasPrefix(s, "ts-jest/") {
			return "a preset that was not read"
		}
	}
	bad := false
	list := func(key string, fallback ...string) []string {
		v, ok := options[key]
		if !ok {
			return fallback
		}
		if s, ok := v.(string); ok {
			v = []any{s}
		}
		items, ok := v.([]any)
		bad = bad || !ok
		var out []string
		for _, item := range items {
			s, ok := item.(string)
			bad = bad || !ok
			out = append(out, strings.ReplaceAll(s, "<rootDir>", base))
		}
		return out
	}
	extensions := list("moduleFileExtensions", "ts", "tsx")
	u.roots = list("roots", base)
	compile := func(expr string) *regexp.Regexp {
		re, err := regexp.Compile(expr)
		bad = bad || err != nil
		return re
	}
	if _, ok := options["testRegex"]; ok {
		if _, both := options["testMatch"]; both {
			return "testMatch and testRegex are both set"
		}
		for _, s := range list("testRegex") {
			u.match = append(u.match, compile(s))
		}
	} else {
		for _, s := range list("testMatch", jestDefaultMatch...) {
			expr, ok := globRegexp(s)
			if !ok {
				return "a testMatch pattern that is not read"
			}
			u.match = append(u.match, compile(expr))
		}
	}
	for _, s := range append(list("testPathIgnorePatterns", "/node_modules/"), list("modulePathIgnorePatterns")...) {
		u.ignore = append(u.ignore, compile(s))
	}
	switch {
	case bad:
		return "a jest option that is not read"
	case !slices.Contains(extensions, "ts") || !slices.Contains(extensions, "tsx"):
		return "moduleFileExtensions leaves out TypeScript"
	}
	return ""
}

// globRegexp turns a testMatch glob into an anchored expression. Negations and
// character classes it does not know are refused.
func globRegexp(glob string) (string, bool) {
	if strings.HasPrefix(glob, "!") || strings.Contains(glob, "[:") || strings.Contains(glob, `\`) {
		return "", false
	}
	b := strings.Builder{}
	b.WriteString("^")
	var closers []string
	for i := 0; i < len(glob); i++ {
		c := glob[i]
		switch {
		case strings.HasPrefix(glob[i:], "**/"):
			b.WriteString(`(?:(?:[^./][^/]*)?/)*`)
			i += 2
		case strings.IndexByte("?*+@!", c) >= 0 && i+1 < len(glob) && glob[i+1] == '(':
			if c == '!' {
				return "", false
			}
			suffix := map[byte]string{'?': "?", '*': "*", '+': "+", '@': ""}[c]
			closers = append(closers, ")"+suffix)
			b.WriteString("(?:")
			i++
		case c == '{':
			closers = append(closers, ")")
			b.WriteString("(?:")
		case (c == '}' || c == ')') && len(closers) > 0:
			b.WriteString(closers[len(closers)-1])
			closers = closers[:len(closers)-1]
		case (c == '|' || c == ',') && len(closers) > 0:
			b.WriteString("|")
		case c == '*':
			b.WriteString(`[^/]*`)
		case c == '?':
			b.WriteString(`[^/]`)
		case c == '[':
			end := strings.IndexByte(glob[i:], ']')
			if end < 0 || strings.HasPrefix(glob[i:], "[!") {
				return "", false
			}
			b.WriteString(glob[i : i+end+1])
			i += end
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	b.WriteString("$")
	return b.String(), len(closers) == 0
}

var jestToken = regexp.MustCompile(`^(\s+|//[^\n]*|/\*(?s:.*?)\*/|'(?:[^'\\\n]|\\.)*'|"(?:[^"\\\n]|\\.)*"|[A-Za-z_$][\w$]*|-?\d[\d_.]*|[{}\[\],:;=.])`)

// jestLiteral reads a configuration that is one literal object, exported
// directly or through one constant. Anything computed is refused.
func jestLiteral(src []byte, isJSON bool) (map[string]any, bool) {
	if isJSON {
		var out map[string]any
		return out, json.Unmarshal(src, &out) == nil && out != nil
	}
	var tokens []string
	for rest := string(src); rest != ""; {
		t := jestToken.FindString(rest)
		if t == "" {
			return nil, false
		}
		rest = rest[len(t):]
		if strings.TrimSpace(t) != "" && !strings.HasPrefix(t, "//") && !strings.HasPrefix(t, "/*") {
			tokens = append(tokens, t)
		}
	}
	text := strings.Join(tokens, " ")
	// Type imports and the directive prologue carry no value.
	text = jestPreamble.ReplaceAllString(text, "")
	name := ""
	if m := jestConst.FindStringSubmatch(text); m != nil {
		name, text = m[1], text[len(m[0]):]
	} else if m := jestExport.FindString(text); m != "" {
		text = text[len(m):]
	} else {
		return nil, false
	}
	p := &literalParser{ok: true}
	for text != "" {
		t := jestToken.FindString(text)
		text = text[len(t):]
		if strings.TrimSpace(t) != "" {
			p.tokens = append(p.tokens, t)
		}
	}
	value, _ := p.value(0).(map[string]any)
	tail := strings.TrimPrefix(strings.Join(p.tokens, " "), "; ")
	tail = strings.TrimSuffix(tail, " ;")
	if tail == ";" {
		tail = ""
	}
	exported := name == "" && tail == "" || name != "" && (tail == "module . exports = "+name || tail == "export default "+name)
	return value, p.ok && value != nil && exported
}

var (
	jestPreamble = regexp.MustCompile(`^(?:(?:' use strict '|'use strict'|"use strict") (?:; )?|import (?:type )?(?:\{ [\w$ ,]+ \}|[\w$]+) from (?:'[^']*'|"[^"]*") (?:; )?)*`)
	jestConst    = regexp.MustCompile(`^const ([\w$]+) (?:: [\w$]+ (?:\. [\w$]+ )?)?= `)
	jestExport   = regexp.MustCompile(`^(?:module \. exports =|export default) `)
)

type literalParser struct {
	tokens []string
	ok     bool
}

func (p *literalParser) next() string {
	if len(p.tokens) == 0 {
		p.ok = false
		return ""
	}
	t := p.tokens[0]
	p.tokens = p.tokens[1:]
	return t
}

func (p *literalParser) peek(t string) bool { return len(p.tokens) > 0 && p.tokens[0] == t }

func unquoteJS(t string) string {
	var b strings.Builder
	for i := 1; i < len(t)-1; i++ {
		if t[i] == '\\' {
			i++
		}
		b.WriteByte(t[i])
	}
	return b.String()
}

func (p *literalParser) value(depth int) any {
	t := p.next()
	switch {
	case !p.ok || depth > 16:
		p.ok = false
	case t == "{":
		out := map[string]any{}
		for p.ok && !p.peek("}") {
			key := p.next()
			if strings.HasPrefix(key, "'") || strings.HasPrefix(key, `"`) {
				key = unquoteJS(key)
			}
			if p.next() != ":" {
				p.ok = false
			}
			out[key] = p.value(depth + 1)
			if !p.peek("}") && p.next() != "," {
				p.ok = false
			}
		}
		p.next()
		return out
	case t == "[":
		out := []any{}
		for p.ok && !p.peek("]") {
			out = append(out, p.value(depth+1))
			if !p.peek("]") && p.next() != "," {
				p.ok = false
			}
		}
		p.next()
		return out
	case t[0] == '\'' || t[0] == '"':
		return unquoteJS(t)
	case t == "true" || t == "false":
		return t == "true"
	case t == "null":
		return nil
	case t[0] == '-' || t[0] >= '0' && t[0] <= '9':
		return 0.0
	default:
		p.ok = false
	}
	return nil
}

func (r *testUnitReader) typescript(file view.FileRole) TestMembership {
	name := file.Path
	candidate := jestDefaultName.MatchString(name) || file.Role == view.RoleTest
	u := r.jestAt(path.Dir(name))
	if u == nil {
		if candidate {
			return TestMembership{Unknown: "no jest configuration found"}
		}
		return TestMembership{}
	}
	if u.unknown != "" {
		return TestMembership{Unknown: u.unknown}
	}
	full := jestRoot + "/" + name
	matches := func(re *regexp.Regexp) bool { return re.MatchString(full) }
	rooted := slices.ContainsFunc(u.roots, func(root string) bool { return strings.HasPrefix(full, path.Clean(root)+"/") })
	if slices.ContainsFunc(u.match, matches) && rooted && !slices.ContainsFunc(u.ignore, matches) {
		return TestMembership{Unit: &u.TestUnit}
	}
	if candidate {
		return TestMembership{Unknown: "not matched by the jest configuration"}
	}
	return TestMembership{}
}
