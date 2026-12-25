package change

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var packPython = map[string]string{
	"app/__init__.py": "from .deep import Thing\n",
	"app/deep.py":     "class Thing:\n    pass\n",
	"app/util.py":     "def registered(fn):\n    return fn\n\n\n@registered\ndef helper(a: \"x:y\" = {1: 2}[1]):\n    return a\n\n\nclass Store:\n    \"\"\"doc.\"\"\"\n\n    LIMIT = 3\n\n    @property\n    def size(self):\n        return 1\n\n    def load(self, key):\n        return key\n",
	"app/over.py":     "from typing import overload\n\n\n@overload\ndef pick(a: int) -> int: ...\n@overload\ndef pick(a: str) -> str: ...\ndef pick(a):\n    return a\n",
	"app/main.py":     "import importlib\nfrom os.path import *\nfrom app import Thing\nfrom app.util import helper as aid, Store\nfrom .over import pick\n\n\nclass Run:\n    def go(self, store: Store):\n        importlib.import_module(\"x\")\n        Thing()\n        return aid(pick(store.load(1)))\n\n    def other(self):\n        return 0\n",
	"app/use.py":      "from app.main import Run\n\n\ndef drive():\n    return Run().go(None)\n",
}

var packTypeScript = map[string]string{
	"src/deep.ts":  "export interface Shape {\n  area(): number\n}\n",
	"src/index.ts": "export * from './deep'\nexport { load as fetch } from './load'\n",
	"src/load.ts":  "export function load(a: string): string\nexport function load(a: number): number\nexport function load(a: any): any {\n  return a\n}\n",
	"src/util.js":  "export const twice = (n) => {\n  return n * 2\n}\n",
	"src/store.ts": "function dec(x: any, y: any) {}\n\nexport class Store {\n  @dec\n  get(k: string = ':{') {\n    return k\n  }\n\n  set = (k: string) => {\n    return k\n  }\n}\n",
	"src/main.ts":  "import type { Shape } from '.'\nimport { fetch } from './index'\nimport { twice } from './util.js'\nimport { Store } from './store'\nexport * from 'elsewhere'\n\nexport function run(s: Shape, store: Store) {\n  import(store.get())\n  return twice(fetch(1)) + store.set('a')\n}\n",
	"src/use.ts":   "import { run } from './main'\n\nexport const go = () => {\n  return run(null as any, null as any)\n}\n",
}

func scriptPlan(t *testing.T, files map[string]string, budget int, name, at string) PackPlanResult {
	t.Helper()
	dir := t.TempDir()
	for n, c := range files {
		if err := os.MkdirAll(filepath.Join(dir, filepath.Dir(n)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, n), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	repo, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	before, _, found := strings.Cut(files[name], at)
	if !found {
		t.Fatalf("%s lacks %q", name, at)
	}
	line := strings.Count(before, "\n") + 1
	got, err := PlanPack(context.Background(), repo, []PackAnchor{{Path: name, Line: line, EndLine: line}}, budget)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// spanText is the text of each span of a step, keyed by path and first line.
func spanText(files map[string]string, spans []PackSpan, step string) map[string]string {
	out := map[string]string{}
	for _, s := range spans {
		if s.Step == step {
			out[s.Path+":"+strconv.Itoa(int(s.Range.Line))] = files[s.Path][s.Range.StartByte:s.Range.EndByte]
		}
	}
	return out
}

func keys(m map[string]string) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestPackScriptCandidatesPython(t *testing.T) {
	got := scriptPlan(t, packPython, 1<<20, "app/main.py", "return aid")
	headers := spanText(packPython, got.Spans, PackHeaderStep)
	want := []string{"app/deep.py:1", "app/main.py:8", "app/over.py:4", "app/util.py:10", "app/util.py:19", "app/util.py:5"}
	if !slices.Equal(keys(headers), want) {
		t.Fatalf("headers %v, want %v", keys(headers), want)
	}
	for at, text := range map[string]string{
		"app/main.py:8":  "class Run:",
		"app/util.py:5":  "@registered\ndef helper(a: \"x:y\" = {1: 2}[1]):",
		"app/util.py:10": "class Store:",
		"app/over.py:4":  "@overload\ndef pick(a: int) -> int: ...\n@overload\ndef pick(a: str) -> str: ...\ndef pick(a):",
	} {
		if headers[at] != text {
			t.Errorf("header %s is %q, want %q", at, headers[at], text)
		}
	}
	if refs := keys(spanText(packPython, got.Spans, PackReferrerStep)); !slices.Equal(refs, []string{"app/use.py:4"}) {
		t.Errorf("referrers %v", refs)
	}
	for _, stop := range []PackGap{{"app/main.py", 2, "star-import-unresolved"}, {"app/main.py", 10, "dynamic-import"}} {
		if !slices.Contains(got.Stops, stop) {
			t.Errorf("stops %v lack %v", got.Stops, stop)
		}
	}
}

func TestPackOpensOnlyGradedLanguages(t *testing.T) {
	graded := packGradedLanguages
	if want := []string{"go", "python", "typescript", "javascript"}; !slices.Equal(graded, want) {
		t.Fatalf("graded %v, want %v", graded, want)
	}
	// A language off the list is refused.
	packGradedLanguages = []string{"go", "python"}
	t.Cleanup(func() { packGradedLanguages = graded })
	for _, c := range []struct {
		name, source string
		graded       bool
	}{
		{"a.go", "package a\n\nfunc f() {}\n", true},
		{"a.py", "def f():\n    pass\n", true},
		{"a.pyi", "def f(): ...\n", true},
		{"a.ts", "function f() {}\n", false},
		{"a.tsx", "function f() {}\n", false},
		{"a.mts", "function f() {}\n", false},
		{"a.cts", "function f() {}\n", false},
		{"a.js", "function f() {}\n", false},
		{"a.jsx", "function f() {}\n", false},
		{"a.mjs", "function f() {}\n", false},
		{"a.cjs", "function f() {}\n", false},
	} {
		got := scriptPlan(t, map[string]string{c.name: c.source}, 1<<20, c.name, "f(")
		refused := len(got.Spans) == 0 && len(got.Unheld) == 1 && got.Unheld[0].Reason == "unmeasured"
		if c.graded && (len(got.Spans) == 0 || len(got.Unheld) != 0) || !c.graded && !refused {
			t.Errorf("%s: spans %v, unheld %v", c.name, got.Spans, got.Unheld)
		}
	}
}

func TestPackScriptCandidatesTypeScript(t *testing.T) {
	got := scriptPlan(t, packTypeScript, 1<<20, "src/main.ts", "return twice")
	headers := spanText(packTypeScript, got.Spans, PackHeaderStep)
	want := []string{"src/deep.ts:1", "src/load.ts:1", "src/store.ts:3", "src/store.ts:4", "src/store.ts:9", "src/util.js:1"}
	if !slices.Equal(keys(headers), want) {
		t.Fatalf("headers %v, want %v", keys(headers), want)
	}
	for at, text := range map[string]string{
		"src/load.ts:1":  "export function load(a: string): string\nexport function load(a: number): number\nexport function load(a: any): any {",
		"src/store.ts:3": "export class Store {",
		"src/store.ts:4": "  @dec\n  get(k: string = ':{') {",
		"src/store.ts:9": "  set = (k: string) => {",
		"src/util.js:1":  "export const twice = (n) => {",
	} {
		if headers[at] != text {
			t.Errorf("header %s is %q, want %q", at, headers[at], text)
		}
	}
	if refs := keys(spanText(packTypeScript, got.Spans, PackReferrerStep)); !slices.Equal(refs, []string{"src/use.ts:3"}) {
		t.Errorf("referrers %v", refs)
	}
	for _, stop := range []PackGap{{"src/main.ts", 5, "star-import-unresolved"}, {"src/main.ts", 8, "dynamic-import"}} {
		if !slices.Contains(got.Stops, stop) {
			t.Errorf("stops %v lack %v", got.Stops, stop)
		}
	}
}

func TestPackScriptCandidatesUnread(t *testing.T) {
	files := map[string]string{"a.py": "from b import g\n\n\ndef f():\n    g()\n", "b.py": "def g(:\n"}
	got := scriptPlan(t, files, 1<<20, "a.py", "g()")
	gap := PackGap{Path: "b.py", Reason: "syntax"}
	if !slices.Contains(got.Unread, gap) || !slices.Contains(got.Stops, gap) {
		t.Fatalf("unread %v, stops %v", got.Unread, got.Stops)
	}
}

func TestPackCoversNeededScriptDeclarations(t *testing.T) {
	for _, c := range []struct {
		files    map[string]string
		name, at string
		needed   []string
	}{
		{packPython, "app/main.py", "return aid", []string{"def helper", "class Store", "def load", "def pick(a):", "class Thing"}},
		{packTypeScript, "src/main.ts", "return twice", []string{"interface Shape", "class Store", "set = ", "const twice", "function load(a: any)"}},
	} {
		for _, budget := range []int{8 << 10, 32 << 10} {
			got := scriptPlan(t, c.files, budget, c.name, c.at)
			all := ""
			for _, s := range got.Spans {
				all += c.files[s.Path][s.Range.StartByte:s.Range.EndByte] + "\n"
			}
			for _, needed := range c.needed {
				if !strings.Contains(all, needed) {
					t.Errorf("%s at %d lacks %q", c.name, budget, needed)
				}
			}
			if got.Used > budget || !reflect.DeepEqual(got, scriptPlan(t, c.files, budget, c.name, c.at)) {
				t.Errorf("%s at %d: used %d or two runs differ", c.name, budget, got.Used)
			}
		}
	}
}

func TestPackScriptCandidatesPythonImportForms(t *testing.T) {
	files := map[string]string{
		"app/__init__.py": "",
		"app/util.py":     "def helper():\n    pass\n",
		"app/importer.py": "def load():\n    pass\n\n\ndef save():\n    pass\n",
		"importlib_x.py":  "def a():\n    pass\n",
		"facade.py":       "from app.importer import load, save\n",
		"main.py":         "import app.util\nfrom importlib_x import a as b\nfrom facade import load, save\n\n\ndef run():\n    app.util.helper()\n    b()\n    load()\n    save()\n",
	}
	got := scriptPlan(t, files, 1<<20, "main.py", "b()")
	want := []string{"app/importer.py:1", "app/importer.py:5", "app/util.py:1", "importlib_x.py:1"}
	if headers := keys(spanText(files, got.Spans, PackHeaderStep)); !slices.Equal(headers, want) {
		t.Fatalf("headers %v, want %v", headers, want)
	}
}

// A TypeScript or JavaScript file with a syntax error still gives the
// declarations the parser recovers, and the file is a stop.
func TestPackScriptRecoversFromSyntaxError(t *testing.T) {
	for _, name := range []string{"b.ts", "b.js"} {
		files := map[string]string{
			"a.ts": "import { g } from './" + name + "'\n\nexport function f() {\n  return g()\n}\n",
			name:   "export function g() {\n  return 1\n}\n\nexport const broken = )\n",
		}
		got := scriptPlan(t, files, 1<<20, "a.ts", "g()")
		if headers := keys(spanText(files, got.Spans, PackHeaderStep)); !slices.Equal(headers, []string{name + ":1"}) {
			t.Errorf("%s: headers %v", name, headers)
		}
		if gap := (PackGap{Path: name, Reason: "syntax"}); !slices.Contains(got.Stops, gap) || len(got.Unread) != 0 {
			t.Errorf("%s: unread %v, stops %v", name, got.Unread, got.Stops)
		}
	}
}

// A large script anchor waits for the headers of what it writes, which are
// given without their doc comments.
func TestPackScriptHeadersBeforeALargeAnchor(t *testing.T) {
	files := map[string]string{
		"a.js": "/** A long note on the limit. */\nconst limit = 1\n\nfunction f() {\n  return limit\n" + strings.Repeat("  // filler\n", 6) + "}\n",
	}
	got := scriptPlan(t, files, 110, "a.js", "return limit")
	if len(got.Spans) != 2 || !got.Spans[0].Partial || got.Spans[1].Step != PackHeaderStep || spanText(files, got.Spans, PackHeaderStep)["a.js:2"] != "const limit = 1" {
		t.Fatalf("spans %v", got.Spans)
	}
	if len(got.Omitted) != 1 || got.Omitted[0].Step != PackAnchorStep {
		t.Fatalf("omitted %v", got.Omitted)
	}
	roomy := scriptPlan(t, files, 150, "a.js", "return limit")
	if len(roomy.Spans) != 2 || roomy.Spans[0].Step != PackHeaderStep || roomy.Spans[1].Step != PackAnchorStep || len(roomy.Omitted) != 0 {
		t.Fatalf("spans %v, omitted %v", roomy.Spans, roomy.Omitted)
	}
}
