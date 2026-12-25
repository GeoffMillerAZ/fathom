package compose

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestTestUnitMembership(t *testing.T) {
	test := "def test_a():\n    pass\n"
	files := map[string]string{
		"py/pyproject.toml":           "[tool.pytest.ini_options]\ntestpaths = [\"tests\"]\n",
		"py/tests/test_a.py":          test,
		"py/tests/b_test.py":          "import unittest\nclass B(unittest.TestCase):\n    def test_b(self):\n        pass\n",
		"py/tests/test_c.py":          "class TestC:\n    def test_c(self):\n        pass\n",
		"py/tests/test_empty.py":      "\"\"\"\ndef test_no():\n\"\"\"\nclass TestX:\n    def __init__(self):\n        pass\n    def test_x(self):\n        pass\n",
		"py/tests/test_skip.py":       "import pytest\npytest.importorskip(\"x\")\n" + test,
		"py/tests/helper.py":          "x = 1\n",
		"py/tests/build/test_d.py":    test,
		"py/tests/one/test_same.py":   test,
		"py/tests/two/test_same.py":   test,
		"py/tests/hook/conftest.py":   "collect_ignore = [\"test_e.py\"]\n",
		"py/tests/hook/test_e.py":     test,
		"py/other/test_f.py":          test,
		"py/tests/three/test_twin.py": test,
		"py/tests/four/test_twin.py":  "x = 1\n",
		"arg/pytest.ini":              "[pytest]\naddopts = -p no:cacheprovider tests\n",
		"arg/test_i.py":               test,
		"value/pytest.ini":            "[pytest]\naddopts = -ra -p no:cacheprovider --tb short -n auto\n",
		"value/test_j.py":             test,
		"custom/pytest.ini":           "[pytest]\npython_files =\n    check_*.py\n",
		"custom/x.py":                 test,
		"keys/tox.ini":                "[pytest]\naddopts = -q\n    -k fast\n",
		"keys/test_g.py":              test,
		"none/test_h.py":              test,
		"js/jest.config.js":           "// c\n/** @type {import('jest').Config} */\nmodule.exports = {\n  testRegex: '\\\\.spec\\\\.ts$',\n  testPathIgnorePatterns: ['<rootDir>/skip/'],\n};\n",
		"js/a.spec.ts":                "",
		"js/skip/b.spec.ts":           "",
		"js/c.test.ts":                "",
		"def/package.json":            `{"jest":{"roots":["<rootDir>/src"]}}`,
		"def/src/__tests__/a.ts":      "",
		"def/src/b.test.tsx":          "",
		"def/c.test.ts":               "",
		"computed/jest.config.ts":     "export default { testMatch: [pattern] };\n",
		"computed/src/util.ts":        "",
		"preset/jest.config.json":     `{"preset":"other"}`,
		"preset/a.test.ts":            "",
		"glob/jest.config.cjs":        "const config = { testMatch: ['<rootDir>/t/**/*.{spec,int}.ts'] };\nmodule.exports = config;\n",
		"glob/t/a.int.ts":             "",
		"glob/t/deep/b.spec.ts":       "",
		"glob/u/c.spec.ts":            "",
	}
	fsys := fstest.MapFS{}
	var roles []view.FileRole
	for name, src := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(src)}
		roles = append(roles, view.FileRole{Path: name, Role: view.RoleSource})
	}
	got := FindTestUnits(context.Background(), fsys, roles, 1<<20)

	members := map[string]string{
		"py/tests/test_a.py": "py", "py/tests/b_test.py": "py", "py/tests/test_c.py": "py",
		"js/a.spec.ts": "js", "def/src/__tests__/a.ts": "def", "def/src/b.test.tsx": "def",
		"value/test_j.py": "value", "glob/t/a.int.ts": "glob", "glob/t/deep/b.spec.ts": "glob",
	}
	unknown := []string{
		"py/tests/test_empty.py", "py/tests/test_skip.py", "py/tests/build/test_d.py",
		"py/tests/one/test_same.py", "py/tests/two/test_same.py", "py/tests/three/test_twin.py", "py/tests/four/test_twin.py", "arg/test_i.py",
		"py/tests/hook/test_e.py", "py/other/test_f.py",
		"custom/x.py", "keys/test_g.py", "none/test_h.py", "js/skip/b.spec.ts", "def/c.test.ts",
		"computed/src/util.ts", "preset/a.test.ts", "glob/u/c.spec.ts",
	}
	for name, dir := range members {
		if m := got[name]; m.Unit == nil || m.Unit.Dir != dir || m.Unknown != "" {
			t.Errorf("%s: %+v %q, want a member of %s", name, m.Unit, m.Unknown, dir)
		}
	}
	for _, name := range unknown {
		if m := got[name]; m.Unit != nil || m.Unknown == "" {
			t.Errorf("%s: %+v %q, want unknown", name, m.Unit, m.Unknown)
		}
	}
	for _, name := range []string{"py/tests/helper.py", "js/c.test.ts"} {
		if m, ok := got[name]; ok && m.Unit != nil {
			t.Errorf("%s: %+v, want no unit", name, m.Unit)
		}
	}
}
