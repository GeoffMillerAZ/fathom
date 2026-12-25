package view_test

import (
	"context"
	"io/fs"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// unreadTree is a tree with one candidate x in file target and one file that is not read.
type unreadTree struct {
	target, importer, src string
	extra                 map[string]string
}

const broken = "\nexport const = ;\n"

var importingTrees = map[string]unreadTree{
	"stem, syntax error": {target: "src/money.ts", importer: "src/b.ts", src: `import { x } from "./money"` + broken},
	"stem with ending":   {target: "src/money.ts", importer: "src/b.ts", src: `import { x } from "./money.js"` + broken},
	"stem, vue":          {target: "src/money.ts", importer: "src/B.vue", src: `<script>import { x } from "./money"</script>`},
	"stem, html":         {target: "src/money.ts", importer: "index.html", src: `<script type="module" src="/src/money.ts"></script>`},
	"stem, svelte":       {target: "src/money.ts", importer: "src/B.svelte", src: `<script>import { x } from "./money"</script>`},
	"stem, astro":        {target: "src/money.ts", importer: "src/B.astro", src: `import { x } from "./money";`},
	"stem, declaration":  {target: "src/money.ts", importer: "src/env.d.ts", src: `import type { x } from "./money";`},
	"index directory":    {target: "src/money/index.ts", importer: "src/b.vue", src: `import { x } from "./money"`},
	"index dot":          {target: "src/money/index.ts", importer: "src/money/b.vue", src: `import { x } from "."`},
	"index dot dot":      {target: "src/money/index.ts", importer: "src/money/sub/b.vue", src: `import { x } from '..'`},
	"root index":         {target: "index.ts", importer: "b.vue", src: `import { x } from "./"`},
	"package name": {target: "p/lib/money.ts", importer: "b.vue", src: `import { x } from "@acme/bank"`,
		extra: map[string]string{"p/package.json": `{"name":"@acme/bank"}`}},
	"paths wildcard": {target: "src/a/money/index.ts", importer: "b.vue", src: `import { x } from "~/a/money"`,
		extra: map[string]string{"tsconfig.json": `{"compilerOptions":{"paths":{"~/*":["src/*"],},},}`}},
	"paths exact": {target: "src/a/money.ts", importer: "b.vue", src: `import { x } from "@cash"`,
		extra: map[string]string{"tsconfig.json": `{"compilerOptions":{"paths":{"@cash":["./src/a/money.ts"]}}}`}},
	"paths renamed": {target: "libs/money/src/index.ts", importer: "b.vue", src: `import { x } from "@lib/money"`,
		extra: map[string]string{"tsconfig.base.json": `{"compilerOptions":{"baseUrl":"libs","paths":{"@lib/*":["*/src/index"]}}}`}},
	"paths through extends": {target: "src/a/money.ts", importer: "app/b.vue", src: `import { x } from "@cash"`,
		extra: map[string]string{"app/tsconfig.json": `{"extends":"../cfg/base"}`,
			"cfg/base.json": `{"compilerOptions":{"paths":{"@cash":["../src/a/money"]}}}`}},
	"paths to a build": {target: "src/a/money.ts", importer: "b.vue", src: `import { x } from "@cash"`,
		extra: map[string]string{"tsconfig.json": `{"compilerOptions":{"paths":{"@cash":["dist/money"]}}}`}},
	"package imports": {target: "src/a/money.ts", importer: "b.vue", src: `import { x } from "#cash"`,
		extra: map[string]string{"package.json": `{"imports":{"#cash":{"default":"./src/a/money.ts"}}}`}},
	"package exports": {target: "shared/money.ts", importer: "b.vue", src: `import { x } from "bank/cash"`,
		extra: map[string]string{"p/package.json": `{"name":"bank","exports":{"./cash":"../shared/money.ts"}}`}},
	"config not read": {target: "src/money.ts", importer: "b.vue", src: `import { x } from "@q"`,
		extra: map[string]string{"tsconfig.json": `{`}},
	"computed import":  {target: "src/money.ts", importer: "b.vue", src: `import(name)`},
	"computed require": {target: "src/money.ts", importer: "src/b.ts", src: "require('./' + name)" + broken},
	"template require": {target: "src/money.ts", importer: "b.vue", src: "require(`./${name}`)"},
	"glob":             {target: "src/money.ts", importer: "b.vue", src: `import.meta.glob("./m/*.ts")`},
	"bytes not text":   {target: "src/money.ts", importer: "b.ts", src: "\x00"},
	"symlink":          {target: "src/money.ts", importer: "src/link.ts", src: ""},
	"through a barrel": {target: "src/money.ts", importer: "b.vue", src: `import { x } from "./hub"`,
		extra: map[string]string{"src/hub.ts": `export * from "./money";`}},
}

var otherTrees = map[string]unreadTree{
	"syntax error elsewhere": {target: "src/money.ts", importer: "src/b.ts", src: `import { z } from "./other"` + broken},
	"literal import":         {target: "src/money.ts", importer: "b.vue", src: `import("./other"); require('z', y)`},
	"vue":                    {target: "src/money.ts", importer: "b.vue", src: `<p></p>`},
	"dot elsewhere":          {target: "src/money/index.ts", importer: "src/b.vue", src: `import y from "."`},
	"other alias": {target: "src/a/money.ts", importer: "b.vue", src: `import { y } from "~/other"`,
		extra: map[string]string{"tsconfig.json": `{"compilerOptions":{"paths":{"~/*":["src/*"]}}}`}},
}

func readUnread(t *testing.T, c unreadTree) view.UnusedExportsResult {
	t.Helper()
	tree := fstest.MapFS{
		c.target:   {Data: []byte(`import "q"; export const x = 1;`)},
		c.importer: {Data: []byte(c.src)},
	}
	if c.src == "" {
		tree[c.importer] = &fstest.MapFile{Data: []byte("o"), Mode: fs.ModeSymlink}
	}
	for name, src := range c.extra {
		tree[name] = &fstest.MapFile{Data: []byte(src)}
	}
	got, err := view.ReadUnusedExports(context.Background(), tree, view.TreeOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestUnusedTypeScriptExportsUnreadImporters(t *testing.T) {
	if len(importingTrees) < 20 {
		t.Fatal(len(importingTrees))
	}
	for name, c := range importingTrees {
		got := readUnread(t, c)
		at := slices.IndexFunc(got.Candidates, func(u view.UnusedExport) bool { return u.Path == c.target && u.Name == "x" })
		if got.Status != "read" || at < 0 || !slices.Contains(got.Candidates[at].Reasons, view.UnusedUnreadImporter) {
			t.Errorf("%s: %s %q %v", name, got.Status, candidateKeys(got), got.Unknown)
		}
	}
	for name, c := range otherTrees {
		got := readUnread(t, c)
		if got.Status != "read" || !slices.Contains(candidateKeys(got), c.target+" x none-found") {
			t.Errorf("%s: %s %q %v", name, got.Status, candidateKeys(got), got.Unknown)
		}
	}
	got := readUnread(t, importingTrees["stem, syntax error"])
	if !slices.Equal(got.Unknown, []view.UnusedExportsGap{{Path: "src/b.ts", Reason: "parse-error"}}) {
		t.Errorf("unknown: %v", got.Unknown)
	}
}

func TestUnusedTypeScriptExportsLastExport(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"only export":      {map[string]string{"a.ts": `export const x = 1;`}, []string{"a.ts x last-export"}},
		"all unused":       {map[string]string{"a.ts": `export const x = 1, y = 2;`}, []string{"a.ts x last-export", "a.ts y last-export"}},
		"side effect":      {map[string]string{"a.ts": `export const x = 1;`, "b.ts": `import "./a";`}, []string{"a.ts x last-export"}},
		"require":          {map[string]string{"a.ts": `export const x = 1; require("q");`}, []string{"a.ts x last-export"}},
		"has an import":    {map[string]string{"a.ts": `import "q"; export const x = 1;`}, []string{"a.ts x none-found"}},
		"has a meta":       {map[string]string{"a.ts": `export const x = import.meta.url;`}, []string{"a.ts x none-found"}},
		"empty export":     {map[string]string{"a.ts": `export {}; export const x = 1;`}, []string{"a.ts x none-found"}},
		"star":             {map[string]string{"a.ts": `export * from "q"; export const x = 1;`}, []string{"a.ts x none-found"}},
		"module ending":    {map[string]string{"a.mts": `export const x = 1;`}, []string{"a.mts x none-found"}},
		"another is used":  {map[string]string{"a.js": `export const x = 1, y = 2;`, "b.js": `import { y } from "./a.js";`}, []string{"a.js x none-found"}},
		"javascript alone": {map[string]string{"a.js": `export const x = 1;`}, []string{"a.js x last-export"}},
	} {
		if got := candidateKeys(unusedExports(t, c.files)); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestUnusedTypeScriptExportsUsedInFile(t *testing.T) {
	got := unusedExports(t, map[string]string{"a.tsx": `import { imported, passed } from "q";
export const deadConst = 1;
export function deadRecursive(): void { deadRecursive(); }
export class DeadClass { static make(): DeadClass { return new DeadClass(); } }
export interface DeadTree { next?: DeadTree }
export type DeadShadowed = number;
export const DeadMerged = 1;
export type DeadMerged = typeof DeadMerged;
export const deadParam = 1;
export function deadOther(deadParam: number) { return deadParam; }
export const deadBlock = 1;
export function deadOther2() { const deadBlock = 2; return deadBlock; }
export const deadMember = 1;
export type deadQualified = q.deadMember;
export function deadGeneric<DeadShadowed>(a: DeadShadowed) { return q.deadConst; }
export { imported as deadImport };
export const usedConst = 1;
const a = usedConst;
export function usedCall() {}
usedCall();
export class UsedType {}
let b: UsedType;
export class UsedBase {}
class C extends UsedBase {}
export const usedShort = 1;
const d = { usedShort };
export const UsedTag = () => null;
const e = <UsedTag />;
export enum UsedEnum { A }
const f = UsedEnum.A;
export const usedQuery = 1;
let g: typeof usedQuery;
export namespace UsedSpace { export type T = 1 }
let h: UsedSpace.T;
export const usedDefault = 1;
export default usedDefault;
const local = 1; export { local as usedAlias }; use(local);
export { passed as usedPassed }; passed();
export { x as usedFrom } from "q";
`})
	for _, c := range got.Candidates {
		dead := len(c.Name) > 3 && (c.Name[:4] == "dead" || c.Name[:4] == "Dead")
		if c.UsedInFile == dead && c.Name != "default" {
			t.Errorf("%s used_in_file %v", c.Name, c.UsedInFile)
		}
	}
	if len(got.Candidates) < 28 {
		t.Fatal(candidateKeys(got))
	}
	anonymous := unusedExports(t, map[string]string{"a.ts": `export default function () {}`, "b.ts": `export default { a: 1 };`})
	if len(anonymous.Candidates) != 2 || anonymous.Candidates[0].UsedInFile || !anonymous.Candidates[1].UsedInFile {
		t.Fatalf("default: %+v", anonymous.Candidates)
	}
}

// The dependency reader does not follow a configuration that extends another, so its aliases are
// followed here. A specifier that an alias covers and that names no module is as an unread file.
func TestUnusedTypeScriptExportsAliasImports(t *testing.T) {
	config := map[string]string{
		"app/tsconfig.json": `{"extends":"astro/tsconfigs/strict","compilerOptions":{"paths":{"@/*":["./src/*"],"@built":["./dist/cash"]}}}`,
		"app/src/a.ts":      `import "q"; export const used = 1, dead = 2;`,
		"app/src/b.ts":      `import { used } from "@/a";`,
	}
	want := []string{"app/src/a.ts dead none-found"}
	if got := candidateKeys(unusedExports(t, config)); !slices.Equal(got, want) {
		t.Errorf("alias: %q", got)
	}
	config["app/src/c.ts"] = `import { dead } from "@built";`
	want = []string{"app/src/a.ts dead unread-importer"}
	if got := candidateKeys(unusedExports(t, config)); !slices.Equal(got, want) {
		t.Errorf("alias into a build: %q", got)
	}
	based := map[string]string{
		"tsconfig.json": `{"extends":"x","compilerOptions":{"baseUrl":"src"}}`,
		"src/lib/a.ts":  `import "q"; export const used = 1;`,
		"src/b.ts":      `import { used } from "lib/a";`,
	}
	if got := candidateKeys(unusedExports(t, based)); len(got) != 0 {
		t.Errorf("base url: %q", got)
	}
}
