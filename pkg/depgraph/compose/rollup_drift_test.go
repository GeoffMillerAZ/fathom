package compose

import (
	"context"
	"encoding/json"
	"fmt"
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
