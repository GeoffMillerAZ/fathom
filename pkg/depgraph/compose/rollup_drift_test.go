package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func driftRun(t *testing.T, files map[string]string, maxFiles int) RollupReport {
	t.Helper()
	return driftRunAt(t, writeRollupTree(t, files), maxFiles)
}

func driftRunAt(t *testing.T, root string, maxFiles int) RollupReport {
	t.Helper()
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = repo.Close() })
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	report, err := Rollup(context.Background(), repo, reader, maxFiles)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func driftOf(t *testing.T, report RollupReport, name string) *RollupDrift {
	t.Helper()
	d := rollupUnitByID(t, report, "npm-package:"+name).Drift
	if d == nil {
		t.Fatalf("%s has no drift", name)
	}
	return d
}

func driftManifest(name string, fields map[string]any) string {
	m := map[string]any{"name": name}
	for k, v := range fields {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// driftLock is an npm lockfile that holds names, none asking for a peer.
func driftLock(names ...string) string {
	packages := map[string]any{}
	for _, name := range names {
		packages["node_modules/"+name] = map[string]string{"version": "1.0.0"}
	}
	b, _ := json.Marshal(map[string]any{"lockfileVersion": 3, "packages": packages})
	return string(b)
}

// TestDependencyDrift seeds 20 undeclared names and 20 unused entries beside
// 40 sound ones: each must be found and no sound one flagged.
func TestDependencyDrift(t *testing.T) {
	declared, used := map[string]string{}, map[string]string{}
	var src, want strings.Builder
	var undeclared, unused []string
	forms := []string{
		"import a%[1]d from '%[2]s';\n",
		"export * from '%[2]s/sub';\n",
		"const b%[1]d = require('%[2]s');\n",
		"const c%[1]d = import('%[2]s/deep/path');\n",
	}
	for i := range 20 {
		missing := fmt.Sprintf("missing-%02d", i)
		if i%2 == 0 {
			missing = fmt.Sprintf("@gone/m%02d", i)
		}
		undeclared = append(undeclared, missing)
		fmt.Fprintf(&src, forms[i%4], i, missing)
		stale := fmt.Sprintf("stale-%02d", i)
		unused = append(unused, stale)
		declared[stale] = "1"
	}
	// 40 sound: 30 declared and imported, 10 specifiers that need no entry.
	for i := range 30 {
		name := fmt.Sprintf("ok-%02d", i)
		if i%2 == 0 {
			name = fmt.Sprintf("@ok/p%02d", i)
		}
		used[name] = "1"
		fmt.Fprintf(&want, forms[i%4], i, name)
	}
	for i, spec := range []string{"fs", "fs/promises", "node:test", "node:path", "path", "./local", "../up", "#inner", "@s/a", "@s/a/sub", "ok-01/x.css?inline", "virtual:x"} {
		fmt.Fprintf(&want, "import s%d from '%s';\n", i, spec)
	}
	half := func(m map[string]string, odd int) map[string]string {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		out := map[string]string{}
		for i, k := range keys {
			if i%2 == odd {
				out[k] = m[k]
			}
		}
		return out
	}
	files := map[string]string{
		"package.json": `{"workspaces":["p/*"]}`,
		"p/a/package.json": driftManifest("@s/a", map[string]any{
			"dependencies": half(declared, 0), "devDependencies": half(declared, 1),
			"peerDependencies": half(used, 0), "optionalDependencies": half(used, 1),
		}),
		"p/a/src/bad.ts":                  src.String(),
		"p/a/src/good.test.tsx":           want.String(),
		"p/a/node_modules/x/index.js":     "import 'never-read';\n",
		"p/a/src/local.ts":                "export default 1\n",
		"p/a/src/nested/fixture/data.mjs": "",
	}
	files["package-lock.json"] = driftLock(slices.Concat(slices.Collect(maps.Keys(declared)), slices.Collect(maps.Keys(used)))...)
	report := driftRun(t, files, 100)
	d := driftOf(t, report, "@s/a")
	var got, stale []string
	for _, n := range d.Undeclared {
		got = append(got, n.Name)
		if n.File != "p/a/src/bad.ts" || n.Line < 1 {
			t.Errorf("undeclared %+v", n)
		}
	}
	for _, u := range d.Unused {
		stale = append(stale, u.Name)
		if !slices.Equal(u.Reasons, []string{"none-found"}) {
			t.Errorf("unused %+v", u)
		}
	}
	slices.Sort(undeclared)
	slices.Sort(unused)
	if !slices.Equal(got, undeclared) {
		t.Errorf("undeclared %v, want %v", got, undeclared)
	}
	if !slices.Equal(stale, unused) {
		t.Errorf("unused %v, want %v", stale, unused)
	}
	if len(d.Unplaced) != 0 || len(d.Unread) != 0 {
		t.Errorf("unplaced %v unread %v", d.Unplaced, d.Unread)
	}
	a, _ := json.Marshal(report)
	b, _ := json.Marshal(driftRun(t, files, 100))
	if string(a) != string(b) {
		t.Error("rerun differs")
	}
}

func TestDependencyDriftReasons(t *testing.T) {
	report := driftRun(t, map[string]string{
		"package.json": `{"workspaces":["p/*"],"devDependencies":{"runner":"1","@types/rooty":"1"}}`,
		"p/a/package.json": driftManifest("a", map[string]any{
			"scripts":              map[string]string{"go": "cross-env X=1 scripted --flag&&other"},
			"dependencies":         map[string]string{"scripted": "1", "@types/node": "1", "peered": "1", "@types/typed": "1", "@types/s__scoped": "1", "plain": "1"},
			"devDependencies":      map[string]string{"resolved": "1", "ts-preset": "1", "eslint-plugin-z": "1", "typescript": "1", "keyed": "1"},
			"peerDependencies":     map[string]string{"peered": "1"},
			"optionalDependencies": map[string]string{},
			"jest":                 map[string]any{"preset": "keyed/presets/x"},
		}),
		"p/a/i.ts": "import 'runner'\nimport 'rooty'\nimport type { T } from 'typed'\nimport '@s/scoped'\nimport 'virtual:x'\n" +
			"import '@/alias'\nimport '~lib/x'\nimport 'comp/x'\nimport 'based/y'\nimport 'free'\n" +
			"const bin = import.meta.resolve('resolved/bin.js')\nimport.meta.resolve('only-resolved')\n",
		"p/a/tsconfig.json": `{"extends":"../../tsconfig.base.json"}`,
		"tsconfig.base.json": `{
  // shared
  "compilerOptions": {"paths": {"~lib/*": ["./lib/*"], "comp/*": ["./c/*"]}},
}`,
		"p/a/test/tsconfig.json":   `{"compilerOptions":{"baseUrl":"./root"}}`,
		"p/a/test/root/based/y.ts": "",
		"p/a/jest.config.js":       "module.exports = { preset: 'ts-preset' }\n",
		"p/a/.eslintrc.json":       `{}`,
		"package-lock.json": driftLock("runner", "@types/rooty", "scripted", "@types/node", "peered", "@types/typed", "@types/s__scoped",
			"plain", "resolved", "ts-preset", "eslint-plugin-z", "typescript", "keyed"),
	}, 100)
	d := driftOf(t, report, "a")
	var names, unplaced, unused []string
	for _, n := range d.Undeclared {
		names = append(names, fmt.Sprintf("%s:%d", n.Name, n.Line))
	}
	for _, n := range d.Unplaced {
		unplaced = append(unplaced, n.Name+"="+n.Reason)
	}
	for _, u := range d.Unused {
		unused = append(unused, u.Name+"="+strings.Join(u.Reasons, ","))
	}
	if want := []string{"free:10"}; !slices.Equal(names, want) {
		t.Errorf("undeclared %v, want %v", names, want)
	}
	if want := []string{"@/alias=unknown-alias", "based=unknown-alias", "comp=unknown-alias", "rooty=declared-at-root", "runner=declared-at-root", "~lib=unknown-alias"}; !slices.Equal(unplaced, want) {
		t.Errorf("unplaced %v, want %v", unplaced, want)
	}
	want := []string{"@types/node=types-package", "eslint-plugin-z=config-file-unread", "keyed=config-file-unread", "peered=peer",
		"plain=none-found", "scripted=script", "ts-preset=config-file-unread", "typescript=config-file-unread"}
	if !slices.Equal(unused, want) {
		t.Errorf("unused %v, want %v", unused, want)
	}
}

// TestDependencyDriftUnsearched: an entry whose name could be written in an
// input that was not searched is not none-found. It names that input.
func TestDependencyDriftUnsearched(t *testing.T) {
	big := strings.Repeat(" ", lang.DefaultMaxFileBytes+1)
	for _, tc := range []struct {
		name, file, body, link string
	}{
		{name: "member-config", file: "p/a/.eslintrc.json", body: big},
		{name: "root-config", file: ".babelrc", body: big},
		{name: "linked-config", file: ".prettierrc", link: "p/a/package.json"},
		{name: "root-manifest", file: "package.json", body: "{"},
		{name: "root-scripts", file: "package.json", body: `{"scripts":["dep"]}`},
		{name: "member-scripts", file: "p/a/package.json", body: `{"name":"a","scripts":"dep","dependencies":{"dep":"1"},"peerDependencies":{"held":"1"},"devDependencies":{"held":"1"}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{
				"pnpm-workspace.yaml": "packages: ['p/*']\n",
				"p/a/package.json":    `{"name":"a","dependencies":{"dep":"1"},"peerDependencies":{"held":"1"},"devDependencies":{"held":"1"}}`,
				"pnpm-lock.yaml":      "lockfileVersion: '9.0'\npackages:\n  dep@1.0.0: {}\n  held@1.0.0: {}\n",
			}
			if tc.link == "" {
				files[tc.file] = tc.body
			}
			root := writeRollupTree(t, files)
			if tc.link != "" {
				if err := os.Symlink(tc.link, filepath.Join(root, tc.file)); err != nil {
					t.Skip(err)
				}
			}
			got := driftOf(t, driftRunAt(t, root, 100), "a").Unused
			want := []RollupUnused{
				{Name: "dep", Reasons: []string{"input-unread"}, Unread: []string{tc.file}},
				{Name: "held", Reasons: []string{"peer"}},
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("unused %+v, want %+v", got, want)
			}
		})
	}
}

// TestDependencyDriftUnread: an unread or unreadable source file leaves the
// package with no unused list, and says why.
func TestDependencyDriftUnread(t *testing.T) {
	for _, tc := range []struct {
		name, file, body, code string
		max                    int
	}{
		{"template", "t.js", "const x = 'y'; import(`z-${x}`)\n", "computed-import", 100},
		{"computed", "c.js", "require(process.env.M)\n", "computed-import", 100},
		{"syntax", "s.ts", "import {{{ from\n", "parse-error", 100},
		{"loader", "l.mjs", "const require = createRequire(import.meta.url)\nrequire('dep')\n", "unread-loader", 100},
		{"component", "v.vue", "<script>import 'dep'</script>\n", "unread-language", 100},
		{"limit", "z.js", "import 'dep'\n", "file-limit", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := driftOf(t, driftRun(t, map[string]string{
				"package.json":     `{"workspaces":["p/*"]}`,
				"p/a/package.json": `{"name":"a","dependencies":{"dep":"1"}}`,
				"p/a/a.js":         "import 'gone'\n",
				"p/a/" + tc.file:   tc.body,
			}, tc.max), "a")
			if d.Unused != nil || !slices.ContainsFunc(d.Unread, func(c RollupCause) bool { return c.Code == tc.code }) {
				t.Errorf("unused %v, unread %v, want %s", d.Unused, d.Unread, tc.code)
			}
			if len(d.Undeclared) != 1 {
				t.Errorf("undeclared %v", d.Undeclared)
			}
		})
	}
}

// TestDependencyDriftPeers: a name a declared package asks for as a peer says
// so, unused or undeclared. A lockfile that was not read, or does not hold a
// declared package, leaves every unused entry peers-unread.
func TestDependencyDriftPeers(t *testing.T) {
	files := map[string]string{
		"package.json":     `{"workspaces":["p/*"],"devDependencies":{"rootdep":"1"}}`,
		"p/a/package.json": `{"name":"a","dependencies":{"plugin":"1","host":"1","rooted":"1","b":"1"}}`,
		"p/b/package.json": `{"name":"b","peerDependencies":{"asked-by-member":"1"}}`,
		"p/a/i.js":         "import 'plugin'\nimport 'b'\nimport 'engine'\n",
	}
	lock := `{"lockfileVersion":3,"packages":{"":{},
  "node_modules/plugin":{"version":"1.0.0","peerDependencies":{"host":"*","engine":"*"}},
  "node_modules/rootdep":{"version":"1.0.0","peerDependencies":{"rooted":"*"}},
  "node_modules/host":{"version":"1.0.0"},
  "node_modules/rooted":{"version":"1.0.0"}}}`
	for _, tc := range []struct {
		name, lock string
		unused     []RollupUnused
		engine     []string
	}{
		{"held", lock, []RollupUnused{
			{Name: "host", Reasons: []string{"peer-of"}, PeerOf: []string{"plugin"}},
			{Name: "rooted", Reasons: []string{"peer-of"}, PeerOf: []string{"rootdep"}},
		}, []string{"plugin"}},
		{"not-held", strings.Replace(lock, "node_modules/rootdep", "node_modules/other", 1), []RollupUnused{
			{Name: "host", Reasons: []string{"peer-of", "peers-unread"}, PeerOf: []string{"plugin"}},
			{Name: "rooted", Reasons: []string{"peers-unread"}},
		}, []string{"plugin"}},
		{"no-lockfile", "", []RollupUnused{
			{Name: "host", Reasons: []string{"peers-unread"}},
			{Name: "rooted", Reasons: []string{"peers-unread"}},
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree := maps.Clone(files)
			if tc.lock != "" {
				tree["package-lock.json"] = tc.lock
			}
			d := driftOf(t, driftRun(t, tree, 100), "a")
			if !reflect.DeepEqual(d.Unused, tc.unused) {
				t.Errorf("unused %+v, want %+v", d.Unused, tc.unused)
			}
			want := RollupImport{Name: "engine", File: "p/a/i.js", Line: 3, PeerOf: tc.engine}
			if tc.engine != nil {
				want.Reason = "peer-of"
			}
			if !reflect.DeepEqual(d.Undeclared, []RollupImport{want}) {
				t.Errorf("undeclared %+v, want %+v", d.Undeclared, want)
			}
		})
	}
}

// TestDependencyDriftPeersAlias: an "npm:" dependency is held under the name
// it installs.
func TestDependencyDriftPeersAlias(t *testing.T) {
	d := driftOf(t, driftRun(t, map[string]string{
		"package.json":      `{"workspaces":["p/*"],"devDependencies":{"ts5":"npm:typed@5","s5":"npm:@s/typed"}}`,
		"p/a/package.json":  `{"name":"a","dependencies":{"dep":"1"}}`,
		"package-lock.json": driftLock("dep", "typed", "@s/typed"),
	}, 100), "a")
	if want := []RollupUnused{{Name: "dep", Reasons: []string{"none-found"}}}; !reflect.DeepEqual(d.Unused, want) {
		t.Errorf("unused %+v, want %+v", d.Unused, want)
	}
}

// TestDependencyDriftNested: a loader written inside a string is not an
// import.
func TestDependencyDriftNested(t *testing.T) {
	d := driftOf(t, driftRun(t, map[string]string{
		"package.json":     `{"workspaces":["p/*"]}`,
		"p/a/package.json": `{"name":"a"}`,
		"p/a/a.mjs": `export * from 'data:text/javascript,import.meta.resolve("x"); import.meta.resolve("bare-pkg")'` + "\n" +
			`const q = /'/; import.meta.resolve("after-regex"); const s = 'require("in-string")'; import.meta.resolve("plain")` + "\n",
	}, 100), "a")
	var got []string
	for _, n := range d.Undeclared {
		got = append(got, n.Name)
	}
	if len(got) != 0 {
		t.Errorf("undeclared %v, want none", got)
	}
	if d.Unused == nil {
		t.Errorf("unread %v", d.Unread)
	}
}

// TestDependencyDriftExtendsPackage: a config that extends another package's
// config may take an alias from it, so a name no lockfile holds is unknown.
func TestDependencyDriftExtendsPackage(t *testing.T) {
	files := map[string]string{
		"package.json":      `{"workspaces":["p/*"]}`,
		"p/a/package.json":  `{"name":"a"}`,
		"p/a/tsconfig.json": `{"extends":"@other/tsconfig"}`,
		"p/a/i.js":          "import '@site/src'\nimport 'real'\n",
	}
	for _, tc := range []struct {
		name, lock          string
		undeclared, unknown []string
	}{
		{"locked", driftLock("real"), []string{"real"}, []string{"@site/src"}},
		{"no-lockfile", "", nil, []string{"@site/src", "real"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree := maps.Clone(files)
			if tc.lock != "" {
				tree["package-lock.json"] = tc.lock
			}
			d := driftOf(t, driftRun(t, tree, 100), "a")
			var undeclared, unknown []string
			for _, n := range d.Undeclared {
				undeclared = append(undeclared, n.Name)
			}
			for _, n := range d.Unplaced {
				if n.Reason == "unknown-alias" {
					unknown = append(unknown, n.Name)
				}
			}
			if !slices.Equal(undeclared, tc.undeclared) || !slices.Equal(unknown, tc.unknown) {
				t.Errorf("undeclared %v unknown %v, want %v %v", undeclared, unknown, tc.undeclared, tc.unknown)
			}
		})
	}
}

// TestDependencyDriftTypeOnly: an undeclared name says it is type only when
// every import of it is one.
func TestDependencyDriftTypeOnly(t *testing.T) {
	d := driftOf(t, driftRun(t, map[string]string{
		"package.json":     `{"workspaces":["p/*"]}`,
		"p/a/package.json": `{"name":"a"}`,
		"p/a/a.ts": "import type A from 'default'\nimport type {\n  B,\n} from 'braces'\nexport type * from 'star'\n" +
			"let q: typeof import('query')\nimport type C from 'both'\nimport type from 'named-type'\n" +
			"import types from 'ident'\nexport type D = string\nimport 'after'\nimport { type E } from 'inline'\n",
		"p/a/b.ts":   "import 'both'\n",
		"p/a/c.d.ts": "import { F } from 'declared-file'\n",
		"p/a/d.js":   "/** @type {import('jsdoc').G} */\nlet g\n",
		"p/a/e.js": "/** @type {import('cast').T} */ const c = require('cast')\n/* c */ import v from 'led'\n" +
			"/*\n * note\n */ import w from 'closed'\n/**\n@type {import('block').T}\n*/\nlet h\n",
	}, 100), "a")
	got := map[string]bool{}
	for _, n := range d.Undeclared {
		got[n.Name] = n.TypeOnly
	}
	want := map[string]bool{"default": true, "braces": true, "star": true, "query": true, "declared-file": true, "jsdoc": true,
		"both": false, "cast": false, "led": false, "closed": false, "block": true, "named-type": false, "ident": false, "after": false, "inline": false}
	if !maps.Equal(got, want) {
		t.Errorf("type only %v, want %v", got, want)
	}
}
