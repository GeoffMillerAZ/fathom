package extractor

import (
	"fmt"
	"sort"
	"testing"
)

// scriptDefs extracts src as path through lang's dialect and renders each
// definition as "Kind Name" (calls appended when withCalls), sorted.
func scriptDefs(t *testing.T, lang, path, src string, withCalls bool) []string {
	t.Helper()
	e, err := NewTSExtractor(lang)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	nodes, err := e.Extract("svc", path, []byte(src))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	var out []string
	for _, n := range nodes {
		s := fmt.Sprintf("%s %s", n.Kind, n.Name)
		if withCalls {
			calls := append([]string(nil), n.Calls...)
			sort.Strings(calls)
			s += fmt.Sprintf(" %v", calls)
		}
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func hasDef(defs []string, want string) bool {
	for _, d := range defs {
		if d == want {
			return true
		}
	}
	return false
}

// TestB10ModuleExportsFunctionIsNoExportsSymbol (#364 B10): `module.exports =
// <function>` declares no binding named exports; the single-level member
// pattern named one. An assignment to a member of another object keeps its
// function.
func TestB10ModuleExportsFunctionIsNoExportsSymbol(t *testing.T) {
	for _, src := range []string{
		"module.exports = function debounce(fn) { return fn }\n",
		"module.exports = async (req, res) => {}\n",
		"module.exports = function () {}\n",
	} {
		defs := scriptDefs(t, "javascript", "src/a.js", src, false)
		if hasDef(defs, "JSFunc exports") {
			t.Errorf("%q: a function named exports was stated: %v", src, defs)
		}
	}
	defs := scriptDefs(t, "javascript", "src/b.js", "app.handle = function () {}\nexports.run = function () {}\n", false)
	for _, want := range []string{"JSFunc handle", "JSFunc run"} {
		if !hasDef(defs, want) {
			t.Errorf("member assignment lost %q: %v", want, defs)
		}
	}
}
