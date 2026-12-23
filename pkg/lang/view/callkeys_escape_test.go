package view_test

import (
	"slices"
	"testing"
	"testing/fstest"
)

// A process or os value that leaves the reader's sight leaves an entry, so that an absent key is
// never read as unused.
func TestReadCallKeysEscapedRoots(t *testing.T) {
	for _, tc := range []struct {
		name, file, src string
		want            []string
	}{
		{"parameter default pattern", "a.ts", "export function run({ env, cwd } = process) {\n  return env.HOME_DIR\n}\n", []string{"unresolved env"}},
		{"javascript default pattern", "a.js", "function run({ env: e } = process) { return e.A }", []string{"unresolved env: e"}},
		{"pull from globalThis", "b.js", "const { env } = globalThis.process\nconsole.log(env.API_HOST)\n", []string{"unresolved env"}},
		{"alias", "c.js", "const proc = process\nconsole.log(proc.env.API_PORT)\n", []string{"unresolved process"}},
		{"values", "d.ts", "f(process); g({ process }); h([globalThis.process]); const a = process || {}; function r() { return process as any }", []string{
			"unresolved process", "unresolved process", "unresolved globalThis.process", "unresolved process", "unresolved process",
		}},
		{"rest and computed", "e.js", "const { ...rest } = process; process[k]", []string{"unresolved ...rest", "unresolved process[k]"}},
		{"imported", "f.mjs", "import p from 'node:process'\nconst q = p\n", []string{"unresolved p"}},
		{"followed pull", "g.js", "const { env } = process\nenv.A\n", []string{"literal env.A"}},
		{"member use", "h.ts", "process.argv; process.exit(1); process.exitCode = 1; process?.on('x', f); globalThis.process.cwd();\n" +
			"process['pid']; process.versions.node; const { argv } = process; delete process.title", []string{}},
		{"tests only", "i.js", "typeof process !== 'undefined'; if (process) {}; !process; process === x; process && 1; process ? 1 : 2", []string{}},
		{"tested chains", "k.js", "typeof process !== 'undefined' && process && process.versions; if (a && process) {}; if (a || (b && process)) {}", []string{}},
		{"shadowed pull", "l.js", "function f(process) { const { ...rest } = process }", []string{}},
		{"shadowed", "j.js", "function f(process) { g(process); return process }\nfunction h() { const process = spawn(); return process }", []string{}},
		{"python alias", "d.py", "import os\no = os\nprint(o.environ[\"DB_URL\"])\n", []string{"unresolved os"}},
		{"python values", "e.py", "import os as s\nf(s)\ndef g(m=(s)):\n    return s\n", []string{"unresolved s", "unresolved s", "unresolved s"}},
		{"python member use", "h.py", "import os\nos.path.join(a, b)\nos.getcwd()\n(os).sep\nx: os.PathLike\nos = 1\n", []string{}},
		{"python shadowed", "j.py", "def f(os):\n    return os\ndef g():\n    os = h()\n    return os\n", []string{}},
	} {
		got := []string{}
		for _, s := range readEnv(t, fstest.MapFS{tc.file: {Data: []byte(tc.src)}}).Sites {
			got = append(got, s.Class+" "+tc.src[s.Range.StartByte:s.Range.EndByte])
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s:\ngot  %q\nwant %q", tc.name, got, tc.want)
		}
	}
}
