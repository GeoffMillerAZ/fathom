package deps_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func readTSJSFixture(t *testing.T, repo fstest.MapFS, file, dialect, src string, opts ...deps.Option) deps.FileDeps {
	t.Helper()
	reader, err := deps.New(opts...)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reader.ReadFile(context.Background(), repo, deps.Input{Path: file, Dialect: dialect}, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func tsjsTargets(got deps.FileDeps, kind deps.Kind) []string {
	var out []string
	for _, edge := range got.Edges {
		if edge.Kind == kind {
			out = append(out, edge.To)
		}
	}
	return out
}

func TestTSJSDependencyForms(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	for _, tc := range []struct {
		dialect, fixture string
		targets          []string
		dynamicLines     []int
	}{
		{"typescript", "forms.ts", []string{"side.ts", "types.ts", "namespace.ts", "equals.ts", "named.ts", "all.ts", "barrel.ts", "type-import.ts", "dynamic.ts", "template.ts"}, []int{12, 13}},
		{"javascript", "forms.js", []string{"side.js", "named.js", "exported.js", "barrel.js", "namespace.js", "common.cjs", "resolved.cjs", "template.js", "nested.js"}, []int{9, 10}},
	} {
		t.Run(tc.dialect, func(t *testing.T) {
			repo := fstest.MapFS{}
			if tc.dialect == "typescript" {
				repo["common.ts"] = &fstest.MapFile{}
				repo["nested.ts"] = &fstest.MapFile{}
				repo["tsconfig.json"] = &fstest.MapFile{Data: []byte(`{"compilerOptions":{"module":"commonjs"}}`)}
			}
			for _, name := range tc.targets {
				repo[name] = &fstest.MapFile{}
			}
			src, err := os.ReadFile("testdata/tsjs/" + tc.fixture)
			if err != nil {
				t.Fatal(err)
			}
			got := readTSJSFixture(t, repo, tc.fixture, "", string(src), deps.TrustUnmeasured(tc.dialect))
			if got.Dialect != tc.dialect || got.Complete || !reflect.DeepEqual(tsjsTargets(got, deps.KindImport), tc.targets) {
				t.Fatalf("imports: %+v", got)
			}
			var lines, unresolved []int
			for _, unknown := range got.Unknowns {
				if tc.dialect == "typescript" && unknown.Code == deps.UnknownUnresolvedAlias && (unknown.Line == 9 || unknown.Line == 18) {
					unresolved = append(unresolved, unknown.Line)
					continue
				}
				if unknown.Code != deps.UnknownDynamicImport || unknown.Raw != "***" {
					t.Fatalf("unexpected unknown: %+v", unknown)
				}
				lines = append(lines, unknown.Line)
			}
			if tc.dialect == "typescript" && !slices.Equal(unresolved, []int{9, 18}) {
				t.Fatalf("unresolved require lines: %v", unresolved)
			}
			if !slices.Equal(lines, tc.dynamicLines) {
				t.Fatalf("computed import lines: %v", lines)
			}
		})
	}
}

func TestTSJSResolutionFixtures(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	repo := fstest.MapFS{
		"tsconfig.json": {Data: []byte(`{
		  // At equal prefix specificity, the first applicable mapping wins.
		  "compilerOptions": {
		    "moduleResolution": "bundler", "module": "esnext",
		    "paths": {"@ui/*": ["./missing/*", "./src/ui/*"], "@exact": ["./src/exact"]},
		  },
		}`)},
		"package.json": {Data: []byte(`{"name":"sample","type":"module","exports": {
		  "./feature":{"types":"./src/feature.d.ts","import":"./src/feature.mjs","default":"./src/fallback.mjs"}
		}}`)},
		"src/ui/button/index.ts": {},
		"src/exact.ts":           {},
		"src/widget.ts":          {},
		"src/widget.js":          {},
		"src/feature.d.ts":       {},
		"src/feature.mjs":        {},
		"src/fallback.mjs":       {},
	}
	got := readTSJSFixture(t, repo, "src/main.ts", "typescript", `import '@ui/button';
import '@exact';
import './widget.js';
export * from 'sample/feature';`, deps.TrustUnmeasured("typescript"))
	if !got.Complete || !slices.Equal(tsjsTargets(got, deps.KindImport), []string{"src/ui/button/index.ts", "src/exact.ts", "src/widget.ts", "src/feature.d.ts", "src/feature.mjs"}) {
		t.Fatalf("config, index, substitution and export precedence: %+v", got)
	}
	if !slices.Equal(tsjsTargets(got, deps.KindConfigRef), []string{"package.json", "tsconfig.json"}) {
		t.Fatalf("config inputs: %+v", got)
	}
}

func TestTSJSDependencyDisclosures(t *testing.T) {
	for _, tc := range []struct {
		name, file, src, config string
		code                    deps.UnknownCode
	}{
		{"malformed TS", "x.ts", "import { x from './target';", "", deps.UnknownParseError},
		{"malformed JS", "x.js", "require('./target'", "", deps.UnknownParseError},
		{"unsupported config", "x.ts", "import './target';", `{"extends":"./base.json"}`, deps.UnknownConfigExtendsUnread},
		{"JSDoc with unsupported config", "x.js", "/** @type {import('./target.js').T} */ let a;", `{"extends":"./base.json"}`, deps.UnknownConfigExtendsUnread},
		{"malformed config", "x.ts", "import './target';", `{"compilerOptions":`, deps.UnknownParseError},
		{"symlink shadows fallback", "x.ts", "import './bad';", "", deps.UnknownUnsupportedConstruct},
		{"missing file", "x.js", "import './missing';", "", deps.UnknownUnresolvedAlias},
		{"relative escape", "x.js", "import '../../host';", "", deps.UnknownUnsupportedConstruct},
		{"require escape", "x.js", "const load = require; load('./target')", "", deps.UnknownUnsupportedConstruct},
		{"triple reference", "x.ts", "/// <reference path='./target.ts' />", "", deps.UnknownUnsupportedConstruct},
		{"JSDoc module in TypeScript", "x.ts", "/** @type {import('./target').T} */ let a;", "", deps.UnknownUnsupportedConstruct},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := fstest.MapFS{
				"target.ts": {},
				"bad.ts":    {Mode: fs.ModeSymlink, Data: []byte("target.ts")},
				"bad.js":    {},
			}
			if tc.config != "" {
				repo["tsconfig.json"] = &fstest.MapFile{Data: []byte(tc.config)}
			}
			got := readTSJSFixture(t, repo, tc.file, "", tc.src, deps.TrustUnmeasured("typescript"), deps.TrustUnmeasured("javascript"))
			if got.Complete || !slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == tc.code }) {
				t.Fatalf("want %s: %+v", tc.code, got)
			}
			if tc.name == "symlink shadows fallback" && len(tsjsTargets(got, deps.KindImport)) > 0 {
				t.Fatalf("unsafe higher-priority candidate bypassed: %+v", got)
			}
		})
	}
}

func TestTSJSPackageLock(t *testing.T) {
	repo := fstest.MapFS{
		"package.json": {Data: []byte(`{"dependencies":{"@sample/lib":"^1.2.0","other":"*"}}`)},
		"package-lock.json": {Data: []byte(`{"lockfileVersion":3,"packages":{
		  "":{"dependencies":{"@sample/lib":"^1.2.0","other":"*"}},
		  "node_modules/@sample/lib":{"version":"1.2.3"},
		  "node_modules/other":{"version":"2.0.0","link":true}
		}}`)},
	}
	got := readTSJSFixture(t, repo, "main.js", "", "require('@sample/lib'); require('other');", deps.TrustUnmeasured("javascript"))
	var pinned, unpinned bool
	for _, e := range got.Edges {
		pinned = pinned || e.To == "npm:@sample/lib" && e.Version == "1.2.3"
		unpinned = unpinned || e.To == "npm:other" && e.Version == ""
	}
	if !pinned || !unpinned || got.Complete || !slices.Contains(tsjsTargets(got, deps.KindConfigRef), "package-lock.json") {
		t.Fatalf("lock evidence: %+v", got)
	}
}

func TestTSJSLoaderUncertainty(t *testing.T) {
	for _, tc := range []struct {
		name, file, src string
	}{
		{"JavaScript shadow", "main.js", "function use(require) { return require('./target.js'); }"},
		{"TypeScript shadow", "main.ts", "const use = (require: (value: string) => unknown) => require('./target.js');"},
		{"assigned loader", "main.js", "require = other; require('./target.js');"},
		{"escaped loader", "main.js", `requ\u0069re('./target.js');`},
		{"module subscript", "main.js", `module["require"]("./target.js");`},
		{"computed global", "main.js", `globalThis[loader]("./target.js");`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := fstest.MapFS{"target.js": {}}
			got := readTSJSFixture(t, repo, tc.file, "", tc.src, deps.TrustUnmeasured("typescript"), deps.TrustUnmeasured("javascript"))
			if got.Complete || len(tsjsTargets(got, deps.KindImport)) != 0 ||
				!slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownUnsupportedConstruct }) {
				t.Fatalf("unproven loader yielded a binding: %+v", got)
			}
		})
	}
}

func TestTSJSCompilerPackageAmbiguity(t *testing.T) {
	repo := fstest.MapFS{
		"package.json":                          {Data: []byte(`{"dependencies":{"sample":"1.2.3","fs":"0.0.1"}}`)},
		"node_modules/@types/sample/index.d.ts": {},
	}
	got := readTSJSFixture(t, repo, "main.js", "", "require('sample');\nrequire('fs');", deps.TrustUnmeasured("javascript"))
	if got.Complete || !slices.Equal(tsjsTargets(got, deps.KindImport), []string{"node:fs"}) ||
		!slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownUnsupportedConstruct }) {
		t.Fatalf("unproven package or built-in version: %+v", got)
	}
}

func TestTSJSResolutionCaps(t *testing.T) {
	t.Run("paths", func(t *testing.T) {
		paths := make(map[string][]string)
		for i := range 4097 {
			paths[fmt.Sprintf("input%d", i)] = []string{"./target"}
		}
		config, err := json.Marshal(map[string]any{"compilerOptions": map[string]any{"paths": paths}})
		if err != nil {
			t.Fatal(err)
		}
		repo := fstest.MapFS{"tsconfig.json": {Data: config}, "target.ts": {}}
		got := readTSJSFixture(t, repo, "main.ts", "", "import 'input1';", deps.TrustUnmeasured("typescript"))
		if got.Complete || len(tsjsTargets(got, deps.KindImport)) != 0 ||
			!slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownUnsupportedConstruct && u.Line == 0 }) {
			t.Fatalf("oversize alias map: %+v", got)
		}
	})
	t.Run("exports", func(t *testing.T) {
		branch := strings.Repeat(`{"default":`, 16) + `"./target.js"` + strings.Repeat("}", 16)
		repo := fstest.MapFS{
			"package.json": {Data: []byte(`{"name":"sample","exports":` + branch + "}")},
			"target.js":    {},
		}
		got := readTSJSFixture(t, repo, "main.js", "", "require('sample');", deps.TrustUnmeasured("javascript"))
		if got.Complete || len(tsjsTargets(got, deps.KindImport)) != 0 ||
			!slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownReadLimit }) {
			t.Fatalf("oversize exports nesting: %+v", got)
		}
	})
}

func TestTSJSDialectAdmission(t *testing.T) {
	repo := fstest.MapFS{}
	js := readTSJSFixture(t, repo, "main.js", "", "")
	if !js.Measured || js.Trusted || !js.Complete {
		t.Fatalf("JavaScript admission: %+v", js)
	}
	ts := readTSJSFixture(t, repo, "main.ts", "", "")
	if !ts.Measured || ts.Trusted || !ts.Complete || len(ts.Unknowns) != 0 {
		t.Fatalf("TypeScript admission: %+v", ts)
	}
	tsUnknown := readTSJSFixture(t, repo, "main.ts", "", "import(name);")
	if !tsUnknown.Measured || tsUnknown.Trusted || tsUnknown.Complete ||
		!slices.ContainsFunc(tsUnknown.Unknowns, func(u deps.Unknown) bool { return u.Code == deps.UnknownDynamicImport }) {
		t.Fatalf("TypeScript dynamic import completeness: %+v", tsUnknown)
	}
	resolver := tsjsTypedResolver(func(_ context.Context, request deps.ResolveRequest) deps.ResolveResult {
		if request.From != "main.js" || request.Raw != "./target.cjs" ||
			request.Kind != deps.KindImport || request.Line != 2 || request.Repo == nil {
			t.Fatalf("bad resolver request: %+v", request)
		}
		return deps.ResolveResult{Edges: []deps.Edge{{Kind: request.Kind, Resolution: deps.ResolvedFile, To: "other.cjs"}}}
	})
	repo["other.cjs"] = &fstest.MapFile{}
	custom := readTSJSFixture(t, repo, "main.js", "", "\nrequire('./target.cjs');", deps.WithResolver("javascript", resolver))
	if custom.Measured || custom.Trusted || custom.Complete ||
		!slices.Equal(tsjsTargets(custom, deps.KindImport), []string{"other.cjs"}) {
		t.Fatalf("override inherited measurement: %+v", custom)
	}
}

type tsjsTypedResolver func(context.Context, deps.ResolveRequest) deps.ResolveResult

func (f tsjsTypedResolver) Resolve(ctx context.Context, req deps.ResolveRequest) deps.ResolveResult {
	return f(ctx, req)
}

func TestTSJSJSDocTypeImports(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	repo := fstest.MapFS{
		"target.d.ts":   {},
		"target.js":     {},
		"tsconfig.json": {Data: []byte(`{"compilerOptions":{"module":"esnext","moduleResolution":"bundler","paths":{"@type":["./target.js"]}}}`)},
	}
	for _, tc := range []struct {
		name, source string
		imports      map[int]string
		gap          deps.UnknownCode
	}{
		{"type and multiline operand", `/** @typedef {import('./target.js').T} T */
/**
 * @param {Array<import
 * ( "@type"
 * ).T>} values
 */
function use(values) {}`, map[int]string{1: "***", 4: "@type"}, ""},
		{"computed", "/** @type {import(name).T} */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"computed string", "/** @type {import('./target.js' + suffix).T} */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"template", "/** @type {import(`./target.js`).T} */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"malformed call", "/** @type {import('./target.js',).T} */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"malformed type", "/** @type {import('./target.js').} */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"missing type close", "/** @type {import('./target.js').T */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"prose", "/** Example {import('./target.js').T} */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"non-type tag", "/** @example {import('./target.js').T} */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"tag-like text in inline link", `/** {@link
 * @type {import('./target.js').T}
 * }
 */
let value;`, nil, deps.UnknownUnsupportedConstruct},
		{"standalone property", "/** @property {import('./target.js').T} child */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"property of object typedef", `/** @typedef {Object} Value
 * @property {import('./target.js').T} child
 */
let value;`, map[int]string{2: "***"}, ""},
		{"cast", "let value = /** @type {import('./target.js').T} */ (previous);", map[int]string{1: "***"}, ""},
		{"trailing comment", "run(); /** @type {import('./target.js').T} */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"duplicate type tag", `/** @type {import('./target.js').T}
 * @type {import('@type').T}
 */
let value;`, map[int]string{1: "***"}, deps.UnknownUnsupportedConstruct},
		{"CRLF operand line", "/**\r\n * @type {import(\r\n * '@type').T}\r\n */\r\nlet value;", map[int]string{3: "@type"}, ""},
		{"malformed named tag", "/** @param {import('./target.js').T} [value */\nfunction use(value) {}", nil, deps.UnknownUnsupportedConstruct},
		{"mixed tag mechanisms", `/** @type {import('./target.js').T}
 * @import { T } from './target.js'
 */
let value;`, map[int]string{1: "***"}, deps.UnknownUnsupportedConstruct},
		{"qualified call", "/** @type {module.import('./target.js').T} */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"import tag", "/** @import { T } from './target.js' */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
		{"unattached", "/** @type {import('./target.js').T} */", nil, deps.UnknownUnsupportedConstruct},
		{"nonattachment", "function use() { return; }\n/** @type {import('./target.js').T} */\n;", nil, deps.UnknownUnsupportedConstruct},
		{"ambiguous mode", `/** @type {import('./target.js', { with: { 'resolution-mode': 'require' } }).T} */
let value;`, nil, deps.UnknownUnsupportedConstruct},
		{"mixed tags", `/**
 * @param {import('./target.js').T} value
 * @returns {import(name).T}
 */
function use(value) { return value; }`, map[int]string{2: "***"}, deps.UnknownUnsupportedConstruct},
		{"unresolved", "/** @type {import('./missing.js').T} */\nlet value;", nil, deps.UnknownUnresolvedAlias},
		{"escape", "/** @type {import('../target.js').T} */\nlet value;", nil, deps.UnknownUnsupportedConstruct},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := readTSJSFixture(t, repo, "main.js", "", tc.source, deps.TrustUnmeasured("javascript"))
			seen := 0
			for _, e := range got.Edges {
				if e.Kind != deps.KindImport {
					continue
				}
				seen++
				if tc.imports[e.Line] != e.Raw || e.To != "target.d.ts" || e.Resolution != deps.ResolvedFile {
					t.Fatalf("unexpected type import: %+v", e)
				}
			}
			if seen != len(tc.imports) || got.Complete != (tc.gap == "") || tc.gap != "" &&
				!slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Code == tc.gap }) {
				t.Fatalf("want imports %v and gap %q: %+v", tc.imports, tc.gap, got)
			}
		})
	}
}

func TestTSJSJSDocResolutionModeAndAmbiguity(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	repo := fstest.MapFS{
		"package.json":  {Data: []byte(`{"name":"sample","exports":{"./kind":{"require":"./requires.d.ts","import":"./imports.d.ts"}}}`)},
		"tsconfig.json": {Data: []byte(`{"compilerOptions":{"moduleResolution":"node16","module":"node16"}}`)},
		"requires.d.ts": {},
		"imports.d.ts":  {},
	}
	for file, target := range map[string]string{"main.cjs": "requires.d.ts", "main.mjs": "imports.d.ts"} {
		got := readTSJSFixture(t, repo, file, "", "/** @type {import('sample/kind').T} */\nlet value;", deps.TrustUnmeasured("javascript"))
		if !got.Complete || !slices.Equal(tsjsTargets(got, deps.KindImport), []string{target}) {
			t.Fatalf("%s did not use its file's module mode: %+v", file, got)
		}
	}
	got := readTSJSFixture(t, repo, "main.cjs", "", "/** @type {import('./requires.d.ts').T | import('./imports.d.ts').T} */\nlet value;", deps.TrustUnmeasured("javascript"))
	if got.Complete || len(tsjsTargets(got, deps.KindImport)) != 2 || !slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool {
		return u.Code == deps.UnknownUnsupportedConstruct && u.Line == 1
	}) {
		t.Fatalf("two withheld operands on one line need a gap: %+v", got)
	}
}

// A1: a specifier ending in "/" names a directory, so Node's CJS loader and
// TypeScript skip the sibling file and bind the directory index.
func TestTSJSTrailingSlashSpecifierNamesDirectory(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	repo := fstest.MapFS{"src/utils.ts": {}, "src/utils/index.ts": {}}
	got := readTSJSFixture(t, repo, "src/index.ts", "typescript", `import { x } from "./utils/";`, deps.TrustUnmeasured("typescript"))
	if targets := tsjsTargets(got, deps.KindImport); !slices.Equal(targets, []string{"src/utils/index.ts"}) {
		t.Fatalf("trailing slash binds the directory index, got %v: %+v", targets, got)
	}
}

// A2: "." and ".." are directory requests for Node and TypeScript, so they
// bind the directory index ahead of a sibling file named like the directory.
func TestTSJSDotSpecifiersNameDirectory(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	repo := fstest.MapFS{"src.ts": {}, "src/index.ts": {}, "src/utils.ts": {}, "src/utils/index.ts": {}}
	got := readTSJSFixture(t, repo, "src/utils/index.ts", "typescript", `export * from ".";
export * from "..";
export * from "../utils/.";`, deps.TrustUnmeasured("typescript"))
	if targets := tsjsTargets(got, deps.KindImport); !slices.Equal(targets, []string{"src/utils/index.ts", "src/index.ts", "src/utils/index.ts"}) {
		t.Fatalf("dot specifiers bind the directory index, got %v: %+v", targets, got)
	}
}

// #352 paths: a "paths" substitution ending in "/" names a directory.
// tsc --traceResolution (5.6.3, node10) resolves both "@exact" and
// "@app/utils" to src/utils/index.ts, never the sibling src/utils.ts.
func TestTSJSTrailingSlashThroughPathsAlias(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	repo := fstest.MapFS{
		"tsconfig.json":      {Data: []byte(`{"compilerOptions":{"module":"commonjs","moduleResolution":"node10","paths":{"@exact":["./src/utils/"],"@app/*":["./src/*/"]}}}`)},
		"src/utils.ts":       {},
		"src/utils/index.ts": {},
	}
	got := readTSJSFixture(t, repo, "main.ts", "typescript", "import { x } from \"@exact\";\nimport { y } from \"@app/utils\";", deps.TrustUnmeasured("typescript"))
	if targets := tsjsTargets(got, deps.KindImport); !slices.Equal(targets, []string{"src/utils/index.ts", "src/utils/index.ts"}) {
		t.Fatalf("a slash-terminated paths substitution binds the directory index, got %v: %+v", targets, got)
	}
}

// tsjsNeverBindsSibling asserts a directory request on line 1 never binds
// the sibling file: it binds want, or, when want is empty, reads unknown.
func tsjsNeverBindsSibling(t *testing.T, repo fstest.MapFS, src string, want ...string) {
	t.Helper()
	got := readTSJSFixture(t, repo, "main.ts", "typescript", src, deps.TrustUnmeasured("typescript"))
	if targets := tsjsTargets(got, deps.KindImport); !slices.Equal(targets, want) {
		t.Fatalf("targets %v, want %v: %+v", targets, want, got)
	}
	if len(want) == 0 && (got.Complete || !slices.ContainsFunc(got.Unknowns, func(u deps.Unknown) bool { return u.Line == 1 })) {
		t.Fatalf("an unresolved directory request must read unknown: %+v", got)
	}
}

// #352: a non-relative specifier ending in "/" is refused before the
// paths, baseUrl and package-subpath joins (it is not a valid path), so it
// reads unknown instead of binding the sibling file tsc would skip
// (tsc 5.6.3 resolves each to the directory index).
func TestTSJSTrailingSlashSpecifierNeverReachesJoins(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	t.Run("paths", func(t *testing.T) {
		tsjsNeverBindsSibling(t, fstest.MapFS{
			"tsconfig.json":      {Data: []byte(`{"compilerOptions":{"module":"commonjs","moduleResolution":"node10","paths":{"@app/*":["./src/*"]}}}`)},
			"src/utils.ts":       {},
			"src/utils/index.ts": {},
		}, `import { x } from "@app/utils/";`)
	})
	t.Run("baseUrl", func(t *testing.T) {
		tsjsNeverBindsSibling(t, fstest.MapFS{
			"tsconfig.json":  {Data: []byte(`{"compilerOptions":{"module":"commonjs","moduleResolution":"node10","baseUrl":"."}}`)},
			"utils.ts":       {},
			"utils/index.ts": {},
		}, `import { y } from "utils/";`)
	})
	t.Run("package-subpath", func(t *testing.T) {
		tsjsNeverBindsSibling(t, fstest.MapFS{
			"tsconfig.json":                     {Data: []byte(`{"compilerOptions":{"module":"commonjs","moduleResolution":"node10"}}`)},
			"node_modules/lib/package.json":     {Data: []byte(`{"name":"lib"}`)},
			"node_modules/lib/utils.d.ts":       {},
			"node_modules/lib/utils/index.d.ts": {},
		}, `import { x } from "lib/utils/";`)
	})
}

// #352 modes: directory requests under the modes no test covered, each
// checked against tsc 5.6.3 --traceResolution.
func TestTSJSDirectoryRequestModes(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	const src = `import { x } from "./utils/";`
	t.Run("node16-esm-is-an-error", func(t *testing.T) {
		tsjsNeverBindsSibling(t, fstest.MapFS{
			"package.json":   {Data: []byte(`{"type":"module"}`)},
			"tsconfig.json":  {Data: []byte(`{"compilerOptions":{"module":"node16","moduleResolution":"node16"}}`)},
			"utils.ts":       {},
			"utils/index.ts": {},
		}, src)
	})
	t.Run("bundler-binds-index", func(t *testing.T) {
		tsjsNeverBindsSibling(t, fstest.MapFS{
			"tsconfig.json":  {Data: []byte(`{"compilerOptions":{"module":"esnext","moduleResolution":"bundler"}}`)},
			"utils.ts":       {},
			"utils/index.ts": {},
		}, src, "utils/index.ts")
	})
	t.Run("main-entry-wins-over-index", func(t *testing.T) {
		tsjsNeverBindsSibling(t, fstest.MapFS{
			"tsconfig.json":      {Data: []byte(`{"compilerOptions":{"module":"commonjs","moduleResolution":"node10"}}`)},
			"utils.ts":           {},
			"utils/package.json": {Data: []byte(`{"main":"entry.js"}`)},
			"utils/entry.ts":     {},
			"utils/index.ts":     {},
		}, src, "utils/entry.ts")
	})
	t.Run("no-index-never-binds-sibling", func(t *testing.T) {
		tsjsNeverBindsSibling(t, fstest.MapFS{
			"tsconfig.json":  {Data: []byte(`{"compilerOptions":{"module":"commonjs","moduleResolution":"node10"}}`)},
			"utils.ts":       {},
			"utils/other.ts": {},
		}, src)
	})
}

// #352 round 1: only a literal trailing separator keeps the directory marker
// through a "paths" substitution; "/." and "/.." are not markers there.
// tsc 6.0.2 --traceResolution (node10) resolves "@up" -> ["./src/lib/.."]
// and "@dot" -> ["./src/."] to the file src.ts, probed before src/index.ts.
func TestTSJSDotSegmentsThroughPathsAliasProbeFileFirst(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	repo := fstest.MapFS{
		"tsconfig.json":    {Data: []byte(`{"compilerOptions":{"module":"commonjs","moduleResolution":"node10","paths":{"@up":["./src/lib/.."],"@dot":["./src/."]}}}`)},
		"src.ts":           {},
		"src/index.ts":     {},
		"src/lib/index.ts": {},
	}
	got := readTSJSFixture(t, repo, "main.ts", "typescript", "import { x } from \"@up\";\nimport { y } from \"@dot\";", deps.TrustUnmeasured("typescript"))
	if targets := tsjsTargets(got, deps.KindImport); !slices.Equal(targets, []string{"src.ts", "src.ts"}) {
		t.Fatalf("a paths substitution ending in /. or /.. probes the file first, got %v: %+v", targets, got)
	}
}

func TestTSJSModernTypeScript(t *testing.T) {
	deps.TSJSUseCandidateAdmissionForTest(t)
	repo := fstest.MapFS{"tsconfig.json": &fstest.MapFile{Data: []byte(`{"compilerOptions":{"module":"commonjs"}}`)}, "a.ts": &fstest.MapFile{}, "b.ts": &fstest.MapFile{}}
	src := "export type * from './a'\nexport type * as B from './b'\ninterface E<out T> {}\n"
	got := readTSJSFixture(t, repo, "m.ts", "", src, deps.TrustUnmeasured("typescript"))
	if targets := tsjsTargets(got, deps.KindImport); !slices.Equal(targets, []string{"a.ts", "b.ts"}) {
		t.Fatalf("imports: %+v", got)
	}
	for _, unknown := range got.Unknowns {
		t.Errorf("unexpected unknown: %+v", unknown)
	}
}
