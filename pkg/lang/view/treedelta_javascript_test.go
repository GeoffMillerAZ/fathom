package view_test

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestTraceMovedSymbolsJavaScript(t *testing.T) {
	reader := lineageReader(t)
	const fn = "export function f(x) { return Math.abs(x) + 1; }\n"
	const keep = "export const keep = 1;\n"
	const esm = "{\"type\": \"module\"}\n"
	type files = map[string]string
	type move = struct {
		old, new files
		want     string
	}
	same := func(from, to, src, want string) move {
		return move{files{from: src}, files{to: src}, want}
	}
	for label, tc := range map[string]move{
		"plain":      {files{"a.js": fn}, files{"a.js": keep, "b.js": fn}, "moved"},
		"commonjs":   {files{"a.cjs": "function f(x) { return x; }\n"}, files{"b.cjs": "function f(x) { return x; }\n"}, "moved"},
		"export":     {files{"a.cjs": "exports.f = (x) => x;\n"}, files{"b.cjs": "exports.f = (x) => x;\n"}, "moved"},
		"recursion":  {files{"a.js": "export function f(x) { return x && f(x - 1); }\n"}, files{"b.js": "export function f(x) { return x && f(x - 1); }\n"}, "moved"},
		"jsx before": {files{"a.js": "export function f() { return <p/>; }\n"}, files{"b.js": fn}, "no-fingerprint"},
		"jsx after":  {files{"a.js": fn}, files{"b.jsx": fn}, "no-equal-tokens"},
		"jsx file":   {files{"a.jsx": fn}, files{"b.jsx": fn}, "no-fingerprint"},
		"broken old": {files{"a.js": fn, "x.js": "function (\n"}, files{"b.js": fn}, "unread-file"},
		"broken new": {files{"a.js": fn}, files{"b.js": fn, "x.mjs": "function (\n"}, "unread-file"},
		"broken ts":  {files{"a.js": fn}, files{"b.js": fn, "x.ts": "function (\n"}, "moved"},
		"renamed":    {files{"a.js": fn}, files{"b.js": "export function g(x) { return Math.abs(x) + 1; }\n"}, "no-equal-tokens"},
		"to ts":      {files{"a.js": fn}, files{"b.ts": fn}, "no-equal-tokens"},
		"to mjs":     {files{"a.js": fn}, files{"b.mjs": fn}, "no-equal-tokens"},
		"copies":     {files{"a.js": fn}, files{"b.js": fn, "c.js": fn}, "tie"},
		"import": {
			files{"a.js": "import h from './h.js';\nexport function f() { return h(); }\n"},
			files{"d/b.js": "import h from './h.js';\nexport function f() { return h(); }\n"}, "outside-name"},
		"new file binds a global": {
			files{"a.js": fn}, files{"b.js": "const Math = {};\n" + fn}, "outside-name"},
		"constant": {
			files{"a.js": "const K = 1;\nexport function f() { return K; }\n"},
			files{"b.js": "const K = 2;\nexport function f() { return K; }\n"}, "outside-name"},
		"closure": {
			files{"a.js": "function o(k) { function f() { return k; } }\n"},
			files{"b.js": "function p(k) { function f() { return k; } }\n"}, "outside-name"},
		"require": {
			files{"a.js": "export function f() { return require('./h'); }\n"},
			files{"d/b.js": "export function f() { return require('./h'); }\n"}, "outside-name"},
		"dynamic import": {
			files{"a.js": "export function f() { return import('./h'); }\n"},
			files{"d/b.js": "export function f() { return import('./h'); }\n"}, "outside-name"},
		"other package type": {
			files{"a/a.js": fn, "a/package.json": esm}, files{"a/package.json": esm, "b/b.js": fn}, "module-system"},
		"type edited": {
			files{"a.js": fn, "package.json": "{}\n"}, files{"b.js": fn, "package.json": esm}, "module-system"},
		"same type": {
			files{"a/a.js": fn, "package.json": esm}, files{"b/b.js": fn, "package.json": esm}, "moved"},
		"bad package": {
			files{"a.js": fn, "package.json": "{"}, files{"b.js": fn, "package.json": "{"}, "module-system"},
		"this arrow export":        same("a.cjs", "b.cjs", "exports.f = () => this.k;\n", "outside-name"),
		"this const arrow":         same("a.js", "b.js", "export const f = () => this.k;\n", "outside-name"),
		"this exported func":       same("a.cjs", "b.cjs", "exports.f = function () { return this.k; };\n", "outside-name"),
		"this own":                 same("a.js", "b.js", "export function f() { return this.k; }\n", "moved"),
		"export reads a file name": same("a.js", "b.js", "import f from './f.js';\nexports.f = (x) => f(x);\n", "outside-name"),
		"for of block":             same("a.js", "b.js", "for (const K of [1]) { function f() { return K; } }\n", "outside-name"),
		"for var head":             same("a.js", "b.js", "for (var K of [1]) {}\nexport function f() { return K; }\n", "unread-file"), // LP2-204: a hoisted var reads incomplete
		"for in head":              same("a.js", "b.js", "for (let K in {}) { function f() { return K; } }\n", "outside-name"),
		"catch parameter":          same("a.js", "b.js", "try {} catch (K) { function f() { return K; } }\n", "outside-name"),
		"arguments of a file":      same("a.js", "b.js", "export const f = () => arguments[0];\n", "outside-name"),
		"arguments own":            same("a.js", "b.js", "export function f() { return arguments[0]; }\n", "moved"),
		"jest":                     same("a.js", "b.js", "export function f() { jest.mock('./h'); }\n", "outside-name"),
		"vi":                       same("a.js", "b.js", "export function f() { vi.mock('./h'); }\n", "outside-name"),
	} {
		trace := view.TraceRenamedSymbols(lineageTree(t, reader, tc.old), lineageTree(t, reader, tc.new))
		if got := lineageVerdict(trace, "f"); got != tc.want {
			t.Errorf("%s: got %q, want %q: %+v", label, got, tc.want, trace)
		}
	}
	// An unread JavaScript path still blocks Go.
	const goFn = "package a\n\nfunc F() int { return 1 }\n"
	tree := append(lineageTree(t, reader, files{"b.go": goFn}), view.FileResult{Path: "x.js", Err: "unreadable"})
	if got := lineageVerdict(view.TraceRenamedSymbols(lineageTree(t, reader, files{"a.go": goFn}), tree), "F"); got != "unread-file" {
		t.Errorf("unread javascript path: got %q", got)
	}
	// TypeScript is not traced: its symbols are never listed.
	trace := view.TraceRenamedSymbols(
		lineageTree(t, reader, files{"a.ts": fn}), lineageTree(t, reader, files{"b.js": fn}))
	if len(trace.Moved)+len(trace.Unknown) != 0 {
		t.Errorf("typescript: %+v", trace)
	}
}

// A renamed file moves its functions and object methods, and none is moved
// that the TypeScript compiler reads as other tokens.
func TestTypeScriptAgreesOnMovedJavaScript(t *testing.T) {
	reader := lineageReader(t)
	const fn = "export function f(x) { return x + 1; }\n"
	cases := []struct {
		name, old, new string
		same           bool
	}{
		{"f", fn, fn, true},
		{"f", fn, "// note\nexport function f(x) {\n  return x + 1; /* n */\n}\n", true},
		{"f", fn, "export function f(x) { return x + 2; }\n", false},
		{"f", fn, "export function f(x) { return x - 1; }\n", false},
		{"o.m", "export const o = { m() { return 1; } };\n", "export const o = { m() { return 1; } };\n", true},
		{"o.m", "export const o = { m() { return 1; } };\n", "export const o = { m() { return 2; } };\n", false},
		{"o.k", "export const o = { k: () => 2 };\n", "export const o = { k: () => 2 };\n", true},
		{"o.k", "export const o = { k: () => 2 };\n", "export const o = { k: () => 3 };\n", false},
	}
	for _, c := range cases {
		trace := view.TraceRenamedSymbols(
			lineageTree(t, reader, map[string]string{"a.js": c.old}), lineageTree(t, reader, map[string]string{"b.js": c.new}))
		if moved := lineageVerdict(trace, c.name) == "moved"; moved != c.same {
			t.Errorf("%q to %q: %+v", c.old, c.new, trace)
		}
	}
	module := os.Getenv("FATHOM_TYPESCRIPT")
	if module == "" {
		return
	}
	for _, c := range cases {
		input, _ := json.Marshal([]string{c.old, c.new})
		cmd := exec.Command("node", "-e", typeScriptDeclaration, module, c.name)
		cmd.Stdin = bytes.NewReader(input)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		var tokens []string
		if err := json.Unmarshal(out, &tokens); err != nil || len(tokens) != 2 || tokens[0] == "" || tokens[1] == "" {
			t.Fatalf("compiler: %s %v", out, err)
		}
		if same := tokens[0] == tokens[1]; same != c.same {
			t.Errorf("%q to %q: compiler says %v", c.old, c.new, same)
		}
	}
}

// The tokens of one function or object method in each of two sources.
const typeScriptDeclaration = `
const ts = require(process.argv[1]), name = process.argv[2].split(".").pop();
console.log(JSON.stringify(JSON.parse(require("fs").readFileSync(0, "utf8")).map(src => {
  const file = ts.createSourceFile("a.js", src, ts.ScriptTarget.Latest, true);
  const tokens = n => n.getChildCount(file) ? n.getChildren(file).flatMap(tokens) : [n.getText(file)];
  let found = "";
  (function walk(n) {
    if ((ts.isFunctionDeclaration(n) || ts.isMethodDeclaration(n)) && n.name.getText() === name ||
        ts.isPropertyAssignment(n) && n.name.getText() === name) found = tokens(n).join(" ");
    ts.forEachChild(n, walk);
  })(file);
  return found;
})));
`
