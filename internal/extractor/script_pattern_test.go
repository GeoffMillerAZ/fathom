package extractor

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// The forms that wrap one inner binding target, and those that bind one name.
var (
	bindingWrappers = []string{
		"{k: %s}", "{k: %s = 1}", "{[key]: %s}", "{[key + other]: %s = fallback}", `{"s t": %s}`, "{1: %s}",
		"{k: %s, ...%s}", "[%s]", "[%s = 1]", "[, %s, ]", "[...%s]", "[/* note */ %s, ...%s]",
	}
	bindingLeaves = []string{"%s", "{%s}", "{%s = 1}", "{...%s}", "{%s, ...%s}", "[%s, %s = other]"}
)

// bindingForms is every target nested to depth levels of patterns.
func bindingForms(depth int) []string {
	out := slices.Clone(bindingLeaves)
	if depth <= 1 {
		return out
	}
	for _, inner := range bindingForms(depth - 1) {
		for _, w := range bindingWrappers {
			// The first hole takes the nested target, a second one a name.
			out = append(out, strings.Replace(w, "%s", inner, 1))
		}
	}
	return out
}

// bindingSource declares every form once under head and lists the names bound.
func bindingSource(head, tail string, forms []string) (string, []string) {
	var src strings.Builder
	var names []string
	for _, form := range forms {
		for {
			at := strings.Index(form, "%s")
			if at < 0 {
				break
			}
			name := fmt.Sprintf("n%d", len(names))
			names = append(names, name)
			form = form[:at] + name + form[at+2:]
		}
		// A name alone takes no pattern declaration.
		fmt.Fprintf(&src, "%s %s%s;\n", head, form, tail)
	}
	slices.Sort(names)
	return src.String(), names
}

// The names the compiler binds at module level: in the variable statements, and
// by a var in any block or loop head outside a function or namespace.
const typeScriptBindings = `
const ts = require(process.argv[1]), src = require("fs").readFileSync(0, "utf8");
const file = ts.createSourceFile(process.argv[2], src, ts.ScriptTarget.Latest, true);
const out = [];
function bound(name) {
  if (ts.isIdentifier(name)) return out.push(name.text);
  for (const e of name.elements) if (!ts.isOmittedExpression(e)) bound(e.name);
}
function walk(n) {
  if (ts.isFunctionLike(n) || ts.isClassLike(n) || ts.isModuleDeclaration(n)) return;
  if (ts.isVariableDeclarationList(n) && (!(n.flags & ts.NodeFlags.BlockScoped) ||
    ts.isVariableStatement(n.parent) && n.parent.parent === file))
    for (const d of n.declarations) bound(d.name);
  ts.forEachChild(n, walk);
}
walk(file);
process.stdout.write(JSON.stringify(out));
`

func TestScriptBindingFormsAgreeWithCompiler(t *testing.T) {
	forms := bindingForms(3)
	cases := []struct {
		dialect, path, head, tail string
	}{
		{"javascript", "a.js", "const", " = source"},
		{"javascript", "a.mjs", "export let", " = source"},
		{"javascript", "a.cjs", "var", " = source"},
		{"javascript", "a.jsx", "export const", " = <A/>"},
		{"typescript", "a.ts", "let", ": any = source"},
		{"typescript", "a.ts", "export var", " = source"},
		{"typescript", "a.ts", "declare const", ": any"},
		{"typescript", "a.ts", "export declare let", ": any"},
		{"typescript", "a.tsx", "export const", " = <A/>"},
	}
	for _, c := range cases {
		t.Run(c.head+" "+c.path, func(t *testing.T) {
			// A declaration of a bare name is the tags queries' own.
			src, want := bindingSource(c.head, c.tail, forms)
			e, err := NewTSExtractor(c.dialect)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			nodes, why, err := e.ExtractReport("s", c.path, []byte(src))
			if err != nil || why != "" {
				t.Fatalf("read: %v %q", err, why)
			}
			var got []string
			for _, n := range nodes {
				if n.Name != "<module>" {
					got = append(got, n.Name)
				}
			}
			slices.Sort(got)
			compareNames(t, "generator", got, want)
			t.Run("compiler", func(t *testing.T) {
				compareNames(t, "compiler", got, runTypeScript(t, typeScriptBindings, c.path, src))
			})
		})
	}
}

func compareNames(t *testing.T, from string, got, want []string) {
	t.Helper()
	count := map[string]int{}
	for _, n := range want {
		count[n]++
	}
	for _, n := range got {
		count[n]--
	}
	missing, extra := 0, 0
	for _, c := range count {
		missing += max(c, 0)
		extra += max(-c, 0)
	}
	if missing != 0 || extra != 0 {
		t.Errorf("%s: %d names, %d missing and %d extra", from, len(want), missing, extra)
	}
}

func TestScriptBindingFormUnknownReadsIncomplete(t *testing.T) {
	e, err := NewTSExtractor("javascript")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for _, src := range []string{"var [a.b] = c;\n", "const {k: a[0]} = c;\n"} {
		_, why, err := e.ExtractReport("s", "a.js", []byte(src))
		if err != nil || why != unreadPattern {
			t.Errorf("%q: why = %q, err = %v", src, why, err)
		}
	}
}

func TestScriptBindingUnlistedNamesReadIncomplete(t *testing.T) {
	e, err := NewTSExtractor("javascript")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for _, c := range []struct{ path, src, why string }{
		{"a.js", "let // note\n  x = 1;\n", unreadStatement},
		{"a.ts", "using x = open();\n", unreadStatement},
		{"a.ts", "await using x = open();\n", unreadStatement},
		{"a.js", "using = 1;\n", ""},
		{"a.js", "function f() { if (x) { var a } }\nconst g = () => { for (var b of c) {} };\n", ""},
		{"a.js", "class C { static { var a } m() { { var b } } }\n", ""},
		{"a.ts", "declare global { var a: number }\n", ""},
		{"a.ts", "declare module \"m\" {}\ndeclare global {}\n", ""},
	} {
		_, why, err := e.ExtractReport("s", c.path, []byte(c.src))
		if err != nil || why != c.why {
			t.Errorf("%q: why = %q, want %q (err %v)", c.src, why, c.why, err)
		}
	}
}

func TestScriptBindingUsingDeclaration(t *testing.T) {
	got := symbolRanges(t, "javascript", "a.js", "using a = open();\nawait using b = open();\n")
	if !slices.Equal(got, []string{"a 1-1", "b 2-2"}) {
		t.Errorf("symbols = %v", got)
	}
}

func TestScriptNamespaceNamesAreListed(t *testing.T) {
	e, err := NewTSExtractor("typescript")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	for src, want := range map[string][]string{
		"namespace N {}\n":                                    {"TSNamespace N"},
		"export declare namespace A.B {}\n":                   {"TSNamespace A", "TSNamespace B"},
		"module M { export const a = 1; }\n":                  {"TSNamespace M", "JSConst a"},
		"namespace N { export function f() {} class C {} }\n": {"TSNamespace N", "JSFunc f", "JSClass C"},
		"declare module \"m\" {}\ndeclare global {}\n":        nil,
		"function f() { for (var i of []) {} }\n":             {"JSFunc f"},
		"for (var i = 0, j; i < 1; i++) {}\nnamespace N {}\n": {"JSConst i", "JSConst j", "TSNamespace N"},
		"if (ok) { var f = () => 1; }\n":                      {"JSConst f"},
		"namespace N { if (ok) { var v = 1; } }\n":            {"TSNamespace N"},
	} {
		nodes, out, why, err := e.ExtractDoor("s", "a.ts", []byte(src), DoorWant{})
		var got []string
		for _, n := range nodes {
			if n.Name != core.ModuleSymbolName {
				got = append(got, string(n.Kind)+" "+n.Name)
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if err != nil || why != "" || len(out.Unlisted) > 0 || !slices.Equal(got, want) {
			t.Errorf("%q: listed %q, unlisted %q, incomplete %q, err %v, want %q", src, got, out.Unlisted, why, err, want)
		}
	}
}

// The later parts of a dotted namespace name are exported from the part before.
func TestScriptNamespaceDottedPartsArePublic(t *testing.T) {
	e, err := NewTSExtractor("typescript")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	const src = "export {};\nnamespace D.E {}\nfunction h() { namespace I.J {} }\n"
	nodes, out, why, err := e.ExtractDoor("s", "a.ts", []byte(src), DoorWant{Visibility: true})
	if err != nil || why != "" {
		t.Fatal(why, err)
	}
	got := map[string]string{}
	for i, n := range nodes {
		if n.Kind == "TSNamespace" {
			got[n.Name] = out.Visibility[i]
		}
	}
	want := map[string]string{"D": visPrivate, "E": visPublic, "I": visPrivate, "J": visPrivate}
	if !maps.Equal(got, want) {
		t.Errorf("visibility = %v, want %v", got, want)
	}
}

// Every form of a var in a block or a loop head is listed.
func TestScriptBindingHoistedVarsAreListed(t *testing.T) {
	templates := []string{
		"for (var %s of source) {}", "for (var %s in source) {}", "for (var %s = source; ; ) {}",
		"if (ok) { var %s = source; }", "if (ok) var %s = source;", "{ { var %s = source; } }",
		"switch (ok) { case 1: var %s = source; }", "try {} catch (e) { var %s = source; }",
		"label: var %s = source;", "while (ok) { var %s = source; }",
	}
	forms := append(bindingForms(2), "%s")
	for _, c := range []struct{ dialect, path string }{{"javascript", "a.js"}, {"typescript", "a.ts"}} {
		e, err := NewTSExtractor(c.dialect)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		for _, template := range templates {
			var src strings.Builder
			var want []string
			for _, form := range forms {
				for strings.Contains(form, "%s") {
					name := fmt.Sprintf("n%d", len(want))
					want = append(want, name)
					form = strings.Replace(form, "%s", name, 1)
				}
				src.WriteString(strings.Replace(template, "%s", form, 1) + "\n")
			}
			slices.Sort(want)
			nodes, out, why, err := e.ExtractDoor("s", c.path, []byte(src.String()), DoorWant{})
			var got []string
			for _, n := range nodes {
				if n.Name != core.ModuleSymbolName && n.Name != "label" {
					got = append(got, n.Name)
				}
			}
			slices.Sort(got)
			if err != nil || why != "" || len(out.Unlisted) > 0 || !slices.Equal(got, want) {
				t.Errorf("%s %q: listed %q, unlisted %q, incomplete %q, err = %v, want %q", c.dialect, template, got, out.Unlisted, why, err, want)
			}
			t.Run(c.path+" "+template, func(t *testing.T) {
				compareNames(t, "compiler", runTypeScript(t, typeScriptBindings, c.path, src.String()), want)
			})
		}
	}
}
