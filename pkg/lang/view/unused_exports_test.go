package view_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func unusedExports(t *testing.T, files map[string]string) view.UnusedExportsResult {
	t.Helper()
	tree := fstest.MapFS{}
	for name, src := range files {
		tree[name] = &fstest.MapFile{Data: []byte(src)}
	}
	got, err := view.ReadUnusedExports(context.Background(), tree, view.TreeOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func candidateKeys(got view.UnusedExportsResult) []string {
	out := []string{}
	for _, c := range got.Candidates {
		out = append(out, c.Path+" "+c.Name+" "+strings.Join(c.Reasons, ","))
	}
	return out
}

func TestUnusedExports(t *testing.T) {
	files := map[string]string{}
	var want []string
	for i := range 8 {
		n := fmt.Sprint(i)
		p := func(name string) string { return "s" + n + "/" + name }
		// Five seeded unused and five seeded uses per group.
		files[p("lib.js")] = `export const dead = 1, named = 2;
export function deadFn() {}
export class DeadClass {}
export default function () {}
const a = 1;
export { a as deadAlias, a as chained };
export const member = 1, starred = 2;
export function used() {}
`
		files[p("hub.js")] = `export * from "./lib.js";
export { chained as through } from "./lib.js";
`
		files[p("use.js")] = `import { named, used } from "./lib.js";
import * as ns from "./lib.js";
import { through, starred } from "./hub.js";
ns.member; ns["used"];
`
		for _, name := range []string{"DeadClass", "dead", "deadAlias", "deadFn", "default"} {
			want = append(want, p("lib.js")+" "+name+" none-found")
		}
	}
	got := unusedExports(t, files)
	if got.Status != "read" || !slices.Equal(sortedStrings(candidateKeys(got)), sortedStrings(want)) {
		t.Fatalf("status %s, candidates %q", got.Status, candidateKeys(got))
	}
	if again := unusedExports(t, files); !reflect.DeepEqual(got, again) {
		t.Fatal("a second read differs")
	}
}

func sortedStrings(in []string) []string {
	slices.Sort(in)
	return in
}

func TestUnusedExportsUsesAndReasons(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"namespace passed on": {map[string]string{
			"a.js": `export const x = 1; export default 2;`,
			"b.js": `import * as ns from "./a.js"; f(ns);`,
		}, []string{}},
		"literal import and require": {map[string]string{
			"a.js": `export const x = 1;`, "c.js": `export const y = 1;`,
			"b.js": `import("./a.js"); require("./c");`,
		}, []string{}},
		"star drops default and namespace export": {map[string]string{
			"a.js": `export default 1; export const x = 1;`,
			"h.js": `export * from "./a.js"; export * as all from "./c.js";`,
			"c.js": `export const y = 1;`,
			"b.js": `import { x, all } from "./h.js";`,
		}, []string{"a.js default none-found"}},
		"default keyword in specifiers": {map[string]string{
			"a.js": `export default 1;`, "c.js": `export default 2;`, "d.js": `const y = 1; export { y as default };`,
			"h.js": `export { default } from "./a.js"; export { default as n } from "./c.js";`,
			"b.js": `import dflt, { n } from "./h.js"; import { default as y } from "./d.js";`,
		}, []string{}},
		"unused default re-export": {map[string]string{
			"a.js": `export default 1;`, "h.js": `export { /* c */ default } from "./a.js";`,
		}, []string{"a.js default last-export", "h.js default last-export"}},
		"cycle": {map[string]string{
			"a.js": `export * from "./b.js";`, "b.js": `export * from "./a.js"; export const z = 1;`,
			"c.js": `import { nothing } from "./a.js";`,
		}, []string{"b.js z none-found"}},
		"package entry": {map[string]string{
			"package.json": `{"exports":{".":"./index.js"}}`,
			"index.js":     `export { x } from "./a.js";`, "a.js": `export const x = 1;`,
		}, []string{"a.js x last-export,package-entry", "index.js x last-export,package-entry"}},
		"test only and dynamic": {map[string]string{
			"a.js": `export const x = 1;`, "a.test.js": `import { x } from "./a.js";`,
			"b.js": `import(name);`,
		}, []string{"a.js x dynamic-import,last-export,test-only"}},
		"unread importer": {map[string]string{
			"a.js": `export const { x, y: [z] } = o;`, "i.html": `<p>`,
		}, []string{"a.js x last-export", "a.js z last-export"}},
		"htm page": {map[string]string{
			"a.js": `export const x = 1;`, "index.htm": `<p>`,
		}, []string{"a.js x last-export"}},
		"root absolute import": {map[string]string{
			"a.js": `export const x = 1;`, "b.js": `import { x } from "/js/a.js";`,
		}, []string{"a.js x last-export,unread-importer"}},
		"unresolved re-export": {map[string]string{
			"a.js": `export const x = 1;`, "b.js": `export * from "/js/a.js";`,
		}, []string{"a.js x last-export,unread-importer"}},
		"vendored": {map[string]string{
			"vendor/v.js": `export { x } from "../a.js"; export const own = 1;`, "a.js": `export const x = 1;`,
		}, []string{}},
	} {
		if got := candidateKeys(unusedExports(t, c.files)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestUnusedExportsUnknown(t *testing.T) {
	got := unusedExports(t, map[string]string{"a.js": `export const x = 1;`, "c.js": `module.exports = 1;`})
	if got.Status != "read" || !slices.Equal(got.Unknown, []view.UnusedExportsGap{{Path: "c.js", Reason: "commonjs"}}) {
		t.Fatalf("%+v", got)
	}
	got = unusedExports(t, map[string]string{"a.js": `export const x = 1;`, "bad.js": `export const = ;`})
	if got.Status != "read" || !slices.Equal(candidateKeys(got), []string{"a.js x last-export"}) ||
		!slices.Equal(got.Unknown, []view.UnusedExportsGap{{Path: "bad.js", Reason: "parse-error"}}) {
		t.Fatalf("%+v", got)
	}
}

func TestUnusedExportsNamesUnreadTypeScript(t *testing.T) {
	only := unusedExports(t, map[string]string{
		"a.ts":   "export function used(){}\nexport function dead(){}\n",
		"b.ts":   "import { used } from './a.js'\n",
		"c.tsx":  "export const c = 1\n",
		"d.mts":  "export const d = 1\n",
		"e.cts":  "export const e = 1\n",
		"f.d.ts": "export declare const f: number\n",
		"g.html": "<p></p>\n",
	})
	want := []string{"a.ts dead none-found", "c.tsx c last-export", "d.mts d none-found", "e.cts e none-found"}
	if only.Status != "read" || !slices.Equal(candidateKeys(only), want) || len(only.Unknown) != 0 {
		t.Fatalf("TypeScript only: %+v", only)
	}
	mixed := unusedExports(t, map[string]string{
		"a.js": "export const dead = 1;\n",
		"b.ts": "export const b = 1\n",
	})
	if mixed.Status != "read" || !slices.Equal(candidateKeys(mixed), []string{"a.js dead last-export", "b.ts b last-export"}) {
		t.Fatalf("mixed: %+v", mixed)
	}
	declared := unusedExports(t, map[string]string{
		"a.d.ts":  "export declare const a: number\n",
		"b.d.mts": "export declare const b: number\n",
		"c.d.cts": "export declare const c: number\n",
	})
	if declared.Status != "unknown" || !slices.Equal(declared.Unknown, []view.UnusedExportsGap{{Path: ".", Reason: "no-javascript-module"}}) {
		t.Fatalf("declarations: %+v", declared)
	}
}

// TestUnusedTypeScriptExports reads a seeded tree. A name starting with dead has no use and a name
// starting with used has one.
func TestUnusedTypeScriptExports(t *testing.T) {
	root := os.DirFS("testdata/unusedts")
	got, err := view.ReadUnusedExports(context.Background(), root, view.TreeOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "read" || len(got.Unknown) != 0 {
		t.Fatalf("status %s, unknown %v", got.Status, got.Unknown)
	}
	seed := regexp.MustCompile(`\b(?:dead|used)[A-Z]\w*`)
	dead, used := map[string]bool{}, map[string]bool{}
	err = fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(root, name)
		for _, word := range seed.FindAllString(string(src), -1) {
			// Members of a namespace are no export of the file.
			switch {
			case strings.HasSuffix(word, "Inner") || word == "usedRequired" || word == "usedReexported":
			case strings.HasPrefix(word, "dead"):
				dead[word] = true
			default:
				used[word] = true
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(dead) < 40 || len(used) < 40 {
		t.Fatalf("%d unused and %d uses seeded", len(dead), len(used))
	}
	listed := map[string]int{}
	for _, c := range got.Candidates {
		if strings.HasPrefix(c.Name, "used") {
			t.Errorf("use listed: %s %s", c.Path, c.Name)
		}
		if !slices.Equal(c.Reasons, []string{view.UnusedNoneFound}) {
			t.Errorf("reasons: %s %s %v", c.Path, c.Name, c.Reasons)
		}
		listed[c.Name]++
	}
	for name := range dead {
		if listed[name] != 1 {
			t.Errorf("%s listed %d times", name, listed[name])
		}
	}
}

func TestUnusedTypeScriptExportsReasons(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"declaration file with an import": {map[string]string{
			"a.ts": `export const x = 1;`, "env.d.ts": `import type { y } from "y";`,
		}, []string{"a.ts x last-export"}},
		"declaration file without": {map[string]string{
			"a.ts": `export const x = 1;`, "env.d.ts": `export declare const y: number;`,
		}, []string{"a.ts x last-export"}},
		"manifest names a built file": {map[string]string{
			"p/package.json": `{"types":"./dist/index.d.ts"}`, "p/src/a.ts": `export const x = 1;`,
			"q/package.json": `{"main":"./a.ts"}`, "q/a.ts": `export const y = 1;`, "q/b.ts": `export const z = 1;`,
		}, []string{"p/src/a.ts x last-export,package-entry", "q/a.ts y last-export,package-entry", "q/b.ts z last-export"}},
		"export assignment": {map[string]string{
			"a.ts": `const x = 1; export = x;`, "b.ts": `export const y = 1;`,
		}, []string{"b.ts y last-export"}},
		"star target with no use": {map[string]string{
			"a.ts": `export type A = 1;`, "i.ts": `export * from "./a";`,
		}, []string{}},
		"abstract default class": {map[string]string{
			"a.ts": `export default abstract class {}`,
		}, []string{"a.ts default last-export"}},
	} {
		if got := candidateKeys(unusedExports(t, c.files)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	broken := unusedExports(t, map[string]string{"a.ts": `export const x = 1;`, "b.ts": `export interface = ;`})
	if broken.Status != "read" || !slices.Equal(candidateKeys(broken), []string{"a.ts x last-export,unread-importer"}) {
		t.Fatalf("syntax error: %s %v", broken.Status, broken.Candidates)
	}
}

// The grammar rejects these valid forms, so they are blanked for a second parse.
func TestUnusedTypeScriptExportsGrammarGaps(t *testing.T) {
	got := unusedExports(t, map[string]string{
		"a.ts": `export interface Get {
  (key: string): Array<string>
  // second
  <K>(key: K): K
}
export type * from "./b";
export type T = import("./b").Box<string>;
`,
		"b.ts": `export type Box<T> = T;`,
	})
	want := []string{"a.ts Get none-found", "a.ts T none-found"}
	if got.Status != "read" || !slices.Equal(candidateKeys(got), want) {
		t.Fatalf("status %s %v: %q", got.Status, got.Unknown, candidateKeys(got))
	}
}
