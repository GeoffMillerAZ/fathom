package view

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestPackageAndTsconfigLinksAgreeWithNativeTools(t *testing.T) {
	plain := func(name string) FileResult {
		return FileResult{Path: name, Src: []byte{}, Result: lang.Result{Skipped: lang.SkipUnclassified}}
	}
	src := func(name, text string) FileResult { return FileResult{Path: name, Src: []byte(text)} }
	for _, tc := range []struct {
		name  string
		files []FileResult
		want  []string
	}{
		{"tsconfig", []FileResult{
			src("a/tsconfig.json", `{
  // a comment
  "extends": ["./base", "../root.json", "@scope/config", "./sub", "./gone"],
  "files": ["src/a.ts", "src/gone.ts", "${configDir}/x.ts", "../../up.ts"],
  "references": [{"path": "../b"}, {"path": "../b/tsconfig.build.json"}, {"path": "../gone"}, {"path": "../x/**/tsconfig.json"},],
  "include": ["nothing/**"]
}`),
			plain("a/base.json"), plain("root.json"), plain("a/src/a.ts"),
			src("b/tsconfig.json", "{}"), src("b/tsconfig.build.json", "{}"),
		}, []string{
			"3 extends linked a/base.json", "3 extends linked root.json", "3 extends unknown package-name",
			"3 extends missing a/sub.json", "3 extends missing a/gone.json",
			"4 files linked a/src/a.ts", "4 files missing a/src/gone.ts", "4 files unknown needs-render", "4 files unknown outside-tree",
			"5 references linked b/tsconfig.json", "5 references linked b/tsconfig.build.json", "5 references missing gone/tsconfig.json", "5 references unknown bad-pattern",
		}},
		{"package entries", []FileResult{
			src("package.json", `{
 "scripts": {"build": "x"},
 "main": "./lib",
 "module": "dist/index.mjs",
 "types": "src/types",
 "bin": {"a": "bin/a.js", "b": "bin/gone.js", "c": "ignored/c.js"},
 "exports": {
  ".": {"import": "./src/i.mjs", "require": ["./src/gone.cjs", "./src/i.cjs"], "default": null},
  "./f/*": "./src/f/*.js",
  "./g/*": "./src/g/*.js",
  "./old/": "./src/",
  "./pkg": "other"
 }
}`),
			src(".gitignore", "ignored/\n"),
			plain("lib/index.js"), plain("src/types.d.ts"), plain("bin/a.js"),
			plain("src/i.mjs"), plain("src/i.cjs"), plain("src/f/one.js"), plain("src/f/deep/two.js"),
		}, []string{
			"3 main linked lib/index.js", "4 module unknown built-output", "5 types linked src/types.d.ts",
			"6 bin linked bin/a.js", "6 bin missing bin/gone.js", "6 bin unknown target-not-in-tree",
			"8 exports linked src/i.mjs", "8 exports unknown fallback", "8 exports linked src/i.cjs",
			"9 exports linked src/f/deep/two.js", "9 exports linked src/f/one.js",
			"10 exports unknown pattern-matches-nothing", "11 exports unknown bad-pattern",
		}},
		{"a moved entry in a committed output folder is missing", []FileResult{
			src("package.json", `{"scripts": {"test": "x"}, "bin": "lib/gone.js", "main": "gone"}`),
			plain("lib/other.js"),
		}, []string{"1 bin missing lib/gone.js", "1 main missing gone"}},
		{"a types target with a script extension names its declarations", []FileResult{
			src("package.json", `{"types": "./index.js", "exports": null}`),
			plain("index.d.ts"), plain("index.js"),
			src("m/package.json", `{"types": "./i.mjs"}`), plain("m/i.d.mts"),
			src("c/package.json", `{"types": "./i.cjs"}`), plain("c/i.d.cts"),
			src("s/package.json", `{"types": "./i.js"}`), plain("s/i.ts"),
			src("g/package.json", `{"types": "./i.mjs"}`), plain("g/i.d.ts"),
		}, []string{
			"1 types linked index.d.ts", "1 types linked m/i.d.mts", "1 types linked c/i.d.cts",
			"1 types linked s/i.ts", "1 types missing g/i.mjs",
		}},
		{"workspaces", []FileResult{
			src("package.json", `{"workspaces": {"packages": [
  "packages/*",
  "!packages/skip",
  "apps/{web,api}",
  "tools/gone",
  "none/*",
  "x/+(a)"
]}}`),
			src("packages/a/package.json", "{}"), src("packages/skip/package.json", "{}"),
			src("apps/web/package.json", "{}"), src("apps/api/package.json", "{}"),
			src("packages/a/node_modules/d/package.json", "{}"),
		}, []string{
			"2 workspaces linked packages/a/package.json", "4 workspaces linked apps/web/package.json",
			"4 workspaces linked apps/api/package.json", "5 workspaces missing tools/gone/package.json",
			"6 workspaces unknown pattern-matches-nothing", "7 workspaces unknown bad-pattern",
		}},
		{"gaps", []FileResult{
			src("package.json", "{"),
			{Path: "a/package.json", Err: "unreadable"},
			{Path: "vendor", Err: lang.SkipFolder},
			src("b/package.json", `{"main": "../vendor/x.js"}`),
		}, []string{"1 names unknown parse-error", "1 names unknown unreadable", "1 main unknown skipped-folder"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, l := range Links(tc.files) {
				if l.Family != "manifest" {
					continue
				}
				end := l.Reason
				if l.To != nil {
					end = l.To.Path
				} else if l.Target != nil {
					end = l.Target.Path
				}
				got = append(got, fmt.Sprintf("%d %s %s %s", l.Line, l.Edge, l.Status, end))
			}
			slices.Sort(got)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}
