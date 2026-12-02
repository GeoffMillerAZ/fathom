package extractor

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// scriptDefs extracts src as path through lang's dialect and renders each
// definition as "Kind Name" (calls appended when withCalls), sorted.
func scriptDefs(t *testing.T, lang, path, src string, withCalls bool) []string {
	t.Helper()
	e, err := NewTSExtractor(lang)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	nodes, err := e.Extract("svc", path, []byte(src))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	var out []string
	for _, n := range nodes {
		s := fmt.Sprintf("%s %s", n.Kind, n.Name)
		if withCalls {
			calls := append([]string(nil), n.Calls...)
			sort.Strings(calls)
			s += fmt.Sprintf(" %v", calls)
		}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func hasDef(defs []string, want string) bool {
	for _, d := range defs {
		if d == want {
			return true
		}
	}
	return false
}

// TestB10ModuleExportsFunctionIsNoExportsSymbol (#364 B10): `module.exports =
// <function>` declares no binding named exports; the single-level member
// pattern named one. An assignment to a member of another object keeps its
// function.
func TestB10ModuleExportsFunctionIsNoExportsSymbol(t *testing.T) {
	for _, src := range []string{
		"module.exports = function debounce(fn) { return fn }\n",
		"module.exports = async (req, res) => {}\n",
		"module.exports = function () {}\n",
	} {
		defs := scriptDefs(t, "javascript", "src/a.js", src, false)
		if hasDef(defs, "JSFunc exports") {
			t.Errorf("%q: a function named exports was stated: %v", src, defs)
		}
	}
	defs := scriptDefs(t, "javascript", "src/b.js", "app.handle = function () {}\nexports.run = function () {}\n", false)
	for _, want := range []string{"JSFunc handle", "JSFunc run"} {
		if !hasDef(defs, want) {
			t.Errorf("member assignment lost %q: %v", want, defs)
		}
	}
}

// TestB11PlaywrightStepIsNoTest (#364 B11): Playwright's test.step(title, fn)
// is a step inside a test, not a test block, in JavaScript and TypeScript.
// test.only and describe.skip stay test blocks.
func TestB11PlaywrightStepIsNoTest(t *testing.T) {
	src := "test('checkout', async ({ page }) => {\n" +
		"  await test.step('Log in', async () => { await page.goto('/login') })\n" +
		"})\n" +
		"test.only('focused', () => {})\n" +
		"describe.skip('later', () => {})\n"
	for _, c := range []struct{ lang, path string }{{"javascript", "src/d.test.js"}, {"typescript", "src/d.test.ts"}} {
		defs := scriptDefs(t, c.lang, c.path, src, true)
		for _, d := range defs {
			if strings.HasPrefix(d, "JSTest") && strings.Contains(d, "Log in") {
				t.Errorf("%s: test.step stated as a test: %v", c.lang, defs)
			}
		}
		for _, want := range []string{"JSTest \"checkout\" [page.goto test test.step]", "JSTest \"focused\" [test.only]", "JSTest \"later\" [describe.skip]"} {
			if !hasDef(defs, want) {
				t.Errorf("%s: missing %q: %v", c.lang, want, defs)
			}
		}
	}
}

// escapedTitleDefs asserts that a test title holding an escape sequence is
// never split into one test per string fragment (#364 B12, B13): no test is
// named by a fragment, and a plain title beside it stays a test.
func escapedTitleDefs(t *testing.T, lang, path, src string, fragments, keep []string) {
	t.Helper()
	defs := scriptDefs(t, lang, path, src, false)
	for _, d := range defs {
		for _, f := range fragments {
			if strings.HasPrefix(d, "JSTest") && strings.Contains(d, `"`+f+`"`) {
				t.Errorf("%s: a test named by the fragment %q was stated: %v", lang, f, defs)
			}
		}
	}
	for _, k := range keep {
		if !hasDef(defs, k) {
			t.Errorf("%s: missing %q: %v", lang, k, defs)
		}
	}
}

// TestB12EscapedTitleJavaScript (#364 B12).
func TestB12EscapedTitleJavaScript(t *testing.T) {
	escapedTitleDefs(t, "javascript", "src/e.test.js",
		"describe('parser', () => {\n  it('doesn\\'t trim', () => {})\n  it('keeps', () => {})\n})\n",
		[]string{"doesn", "t trim"}, []string{`JSTest "parser"`, `JSTest "parser" "keeps"`})
}

// TestB13EscapedTitleTypeScript (#364 B13).
func TestB13EscapedTitleTypeScript(t *testing.T) {
	escapedTitleDefs(t, "typescript", "src/f.test.ts",
		"it('doesn\\'t crash', () => { expect(1).toBe(1) })\nit('works', () => {})\n",
		[]string{"doesn", "t crash"}, []string{`JSTest "works"`})
}

// TestB14RustAttributeArgumentsAreNoCalls (#364 B14): an attribute's arguments
// (cfg(not(test)), cfg(all(..)), cfg_attr(.., derive(..)), serde(rename(..)))
// are no calls of the enclosing function; a call inside a macro's arguments,
// nested or not, stays one.
func TestB14RustAttributeArgumentsAreNoCalls(t *testing.T) {
	src := "fn build() -> u32 {\n" +
		"    #[cfg(not(test))]\n" +
		"    fn helper() -> u32 { 1 }\n" +
		"    #[cfg(all(unix, any(a, b)))]\n" +
		"    #[cfg_attr(feature = \"x\", derive(Debug))]\n" +
		"    #[serde(rename(serialize = \"n\"))]\n" +
		"    struct S;\n" +
		"    assert_eq!(compute(wrap(inner(1))), helper());\n" +
		"    helper()\n" +
		"}\n"
	defs := scriptDefs(t, "rust", "src/g.rs", src, true)
	want := "RustFn build [assert_eq compute helper inner wrap]"
	if !hasDef(defs, want) {
		t.Errorf("want %q: %v", want, defs)
	}
}

// TestB17RubyConstSingletonMethodOwner (#364 B17): `def Const.x` outside
// Const's own body is a singleton method of Const, never a bare top-level
// method or one of the class around it; inside Const's body it is Const.x,
// and `def self.x` stays its class's.
func TestB17RubyConstSingletonMethodOwner(t *testing.T) {
	src := "module Util\n  def Util.inside(x)\n    x\n  end\nend\n\n" +
		"def Util.helper(x)\n  x\nend\n\n" +
		"class Other\n  def Util.elsewhere; end\n  def self.own; end\nend\n"
	defs := scriptDefs(t, "ruby", "lib/h.rb", src, false)
	for _, bad := range []string{"RubyMethod helper", "RubyMethod Other.elsewhere"} {
		if hasDef(defs, bad) {
			t.Errorf("stated %q: %v", bad, defs)
		}
	}
	for _, want := range []string{"RubyMethod Util.inside", "RubyMethod Other.own"} {
		if !hasDef(defs, want) {
			t.Errorf("missing %q: %v", want, defs)
		}
	}
}

// TestB18RubyInterpolatedDefineMethod (#364 B18): define_method with an
// interpolated name defines methods whose names are known only at run time,
// so no method named by the literal "#{...}" text is stated; a plain string
// or symbol name stays a method.
func TestB18RubyInterpolatedDefineMethod(t *testing.T) {
	src := "class Record\n" +
		"  %w[name email].each do |attr|\n" +
		"    define_method(\"#{attr}=\") { |v| instance_variable_set(\"@#{attr}\", v) }\n" +
		"    define_method(\"x_#{attr}\") { }\n" +
		"  end\n" +
		"  define_method(\"plain\") { }\n" +
		"  define_method(:sym) { }\n" +
		"end\n"
	defs := scriptDefs(t, "ruby", "lib/i.rb", src, false)
	for _, d := range defs {
		if strings.Contains(d, "#{") {
			t.Errorf("stated a method named by an interpolation: %v", defs)
		}
	}
	for _, want := range []string{"RubyMethod Record.plain", "RubyMethod Record.sym"} {
		if !hasDef(defs, want) {
			t.Errorf("missing %q: %v", want, defs)
		}
	}
}

// TestB19RubyImplicitBlockParamIsNoCall (#364 B19): a bare `it` (Ruby 3.4)
// or `_1` in a block is the block's implicit parameter, a local read, never a
// call to a method of that name; the calls around it stay.
func TestB19RubyImplicitBlockParamIsNoCall(t *testing.T) {
	src := "class Names\n" +
		"  def first_names(users)\n    users.map { it.name }\n  end\n" +
		"  def numbered(users)\n    users.map { _1.name + _2 }\n  end\n" +
		"end\n"
	defs := scriptDefs(t, "ruby", "lib/j.rb", src, true)
	for _, want := range []string{"RubyMethod Names.first_names [map name]", "RubyMethod Names.numbered [map name]"} {
		if !hasDef(defs, want) {
			t.Errorf("want %q: %v", want, defs)
		}
	}
}

// TestB20PhpConstValueIsNoConstant (#364 B20): a constant whose value is a
// bare name (PHP_INT_MAX, SOME_BASE) declares only its own name; the value is
// a reference, not a second constant.
func TestB20PhpConstValueIsNoConstant(t *testing.T) {
	src := "<?php\nnamespace Acme;\nclass Box {\n    const LIMIT = PHP_INT_MAX, ALT = 2;\n}\nconst VERSION = SOME_BASE;\n"
	defs := scriptDefs(t, "php", "src/k.php", src, false)
	for _, bad := range []string{"PhpConst PHP_INT_MAX", "PhpConst Box.PHP_INT_MAX", "PhpConst SOME_BASE"} {
		if hasDef(defs, bad) {
			t.Errorf("stated %q: %v", bad, defs)
		}
	}
	for _, want := range []string{"PhpConst Box.LIMIT", "PhpConst Box.ALT", "PhpConst VERSION"} {
		if !hasDef(defs, want) {
			t.Errorf("missing %q: %v", want, defs)
		}
	}
}

// TestB21PhpPromotedPropertyOwner (#364 B21): a promoted constructor
// parameter is a property of the class, Owner.$name as any property is.
func TestB21PhpPromotedPropertyOwner(t *testing.T) {
	src := "<?php\nnamespace Acme;\nclass Box {\n    public function __construct(\n        private readonly int $width,\n    ) {}\n    private $depth;\n}\n"
	defs := scriptDefs(t, "php", "src/l.php", src, false)
	if hasDef(defs, "PhpProperty $width") {
		t.Errorf("a promoted property with no owner was stated: %v", defs)
	}
	for _, want := range []string{"PhpProperty Box.$width", "PhpProperty Box.$depth", "PhpMethod Box.__construct"} {
		if !hasDef(defs, want) {
			t.Errorf("missing %q: %v", want, defs)
		}
	}
}

// TestB9PythonShadowedImportIsNoReference (#364 B9): a parameter, local
// assignment or for target that shares an imported name shadows the import in
// its function (and the functions inside it), so its uses there are no
// references to the import; a use where nothing shadows it stays one.
func TestB9PythonShadowedImportIsNoReference(t *testing.T) {
	src := "from pkg.config import settings\n" + // 1
		"import pkg.flags as flags\n" + // 2
		"\n" + // 3
		"def build(settings):\n" + // 4
		"    return settings\n" + // 5
		"\n" + // 6
		"def local():\n" + // 7
		"    settings = {}\n" + // 8
		"    for flags in []:\n" + // 9
		"        print(flags.debug)\n" + // 10
		"    return settings\n" + // 11
		"\n" + // 12
		"def outer(settings=None):\n" + // 13
		"    def inner():\n" + // 14
		"        return settings\n" + // 15
		"    return inner\n" + // 16
		"\n" + // 17
		"def real():\n" + // 18
		"    return settings, flags.debug\n" + // 19
		"\n" + // 20
		"f = lambda settings: settings\n" // 21
	e, err := NewTSExtractor("python")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	fs, err := e.ExtractFileSpecs("pkg/app.py", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]int{}
	for _, r := range fs.Refs {
		got[r.Name] = r.Lines
	}
	if want := []int{19}; fmt.Sprint(got["settings"]) != fmt.Sprint(want) {
		t.Errorf("settings refs = %v, want %v (all: %v)", got["settings"], want, fs.Refs)
	}
	if want := []int{19}; fmt.Sprint(got["flags"]) != fmt.Sprint(want) {
		t.Errorf("flags refs = %v, want %v (all: %v)", got["flags"], want, fs.Refs)
	}
	if want := []int{19}; fmt.Sprint(got["flags.debug"]) != fmt.Sprint(want) {
		t.Errorf("flags.debug refs = %v, want %v (all: %v)", got["flags.debug"], want, fs.Refs)
	}
}
