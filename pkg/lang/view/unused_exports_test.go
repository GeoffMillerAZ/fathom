package view_test

import (
	"context"
	"fmt"
	"reflect"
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
		}, []string{"a.js default none-found", "h.js default none-found"}},
		"cycle": {map[string]string{
			"a.js": `export * from "./b.js";`, "b.js": `export * from "./a.js"; export const z = 1;`,
			"c.js": `import { nothing } from "./a.js";`,
		}, []string{"b.js z none-found"}},
		"package entry": {map[string]string{
			"package.json": `{"exports":{".":"./index.js"}}`,
			"index.js":     `export { x } from "./a.js";`, "a.js": `export const x = 1;`,
		}, []string{"a.js x package-entry", "index.js x package-entry"}},
		"test only and dynamic": {map[string]string{
			"a.js": `export const x = 1;`, "a.test.js": `import { x } from "./a.js";`,
			"b.js": `import(name);`,
		}, []string{"a.js x dynamic-import,test-only"}},
		"unread importer": {map[string]string{
			"a.js": `export const { x, y: [z] } = o;`, "i.html": `<p>`,
		}, []string{"a.js x unread-importer", "a.js z unread-importer"}},
		"htm page": {map[string]string{
			"a.js": `export const x = 1;`, "index.htm": `<p>`,
		}, []string{"a.js x unread-importer"}},
		"root absolute import": {map[string]string{
			"a.js": `export const x = 1;`, "b.js": `import { x } from "/js/a.js";`,
		}, []string{"a.js x unread-importer"}},
		"unresolved re-export": {map[string]string{
			"a.js": `export const x = 1;`, "b.js": `export * from "/js/a.js";`,
		}, []string{"a.js x unread-importer"}},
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
	if got.Status != "unknown" || len(got.Candidates) != 0 ||
		!slices.Equal(got.Unknown, []view.UnusedExportsGap{{Path: "bad.js", Reason: "parse-error"}}) {
		t.Fatalf("%+v", got)
	}
}

func TestUnusedExportsNamesUnreadTypeScript(t *testing.T) {
	gaps := func(names ...string) []view.UnusedExportsGap {
		out := []view.UnusedExportsGap{}
		for _, name := range names {
			out = append(out, view.UnusedExportsGap{Path: name, Reason: "typescript"})
		}
		return out
	}
	only := unusedExports(t, map[string]string{
		"a.ts":   "export function used(){}\nexport function dead(){}\n",
		"b.ts":   "import { used } from './a.js'\n",
		"c.tsx":  "export const c = 1\n",
		"d.mts":  "export const d = 1\n",
		"e.cts":  "export const e = 1\n",
		"f.d.ts": "export declare const f: number\n",
		"g.html": "<p></p>\n",
	})
	if only.Status != "unknown" || len(only.Candidates) != 0 || !slices.Equal(only.Unknown, gaps("a.ts", "b.ts", "c.tsx", "d.mts", "e.cts")) {
		t.Fatalf("TypeScript only: %+v", only)
	}
	mixed := unusedExports(t, map[string]string{
		"a.js": "export const dead = 1;\n",
		"b.ts": "export const b = 1\n",
	})
	if mixed.Status != "read" || !slices.Equal(candidateKeys(mixed), []string{"a.js dead unread-importer"}) || !slices.Equal(mixed.Unknown, gaps("b.ts")) {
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
