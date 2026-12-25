package extractor

import (
	"reflect"
	"slices"
	"testing"
)

// LP2-29: an assignment of a function or class to module.exports, or to a
// longer member path, is a definition. An anonymous module.exports value is
// "default", a path is named by its last property.
func TestScriptWholeModuleAndPathAssignments(t *testing.T) {
	for _, tc := range []struct{ dialect, path, src string }{
		{"javascript", "a.js", ""},
		{"typescript", "a.ts", ""},
		{"typescript", "a.tsx", ""},
	} {
		e, err := NewTSExtractor(tc.dialect)
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		for src, want := range map[string][]string{
			"module.exports = () => one();\n":                    {"default:JSFunc"},
			"module.exports = function () {};\n":                 {"default:JSFunc"},
			"module.exports = function* gen() {};\n":             {"gen:JSFunc"},
			"module.exports = function named() {};\n":            {"named:JSFunc"},
			"module.exports = class { m() {} };\n":               {"default:JSClass", "default.m:JSMethod"},
			"module.exports = class Box {};\n":                   {"Box:JSClass"},
			"process.stderr.hasColors = () => true;\n":           {"hasColors:JSFunc"},
			"a.b.c.Deep = class {};\n":                           {"Deep:JSClass"},
			"a.b.go = function () {};\na.c.go = () => 1;\n":      {"go:JSFunc", "go:JSFunc"},
			"module.exports = { x };\nprocess.stderr.on = 1;\n":  nil,
			"function f() { module.exports = () => 1; }\n":       {"f:JSFunc"},
			"a[0].b.c = () => 1;\nmodule.exports = wrap(a.b);\n": {"c:JSFunc"},
		} {
			nodes, err := e.Extract("svc", tc.path, []byte(src))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, n := range nodes {
				if n.Name != "<module>" {
					got = append(got, n.Name+":"+string(n.Kind))
				}
			}
			slices.Sort(got)
			slices.Sort(want)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s %q: definitions %v, want %v", tc.path, src, got, want)
			}
		}
	}
}
