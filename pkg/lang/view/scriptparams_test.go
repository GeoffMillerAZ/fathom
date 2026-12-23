package view_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const scriptFixtures = "testdata/script-params"

func scriptSide(t *testing.T, name string) view.ScriptParameterSide {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(scriptFixtures, name))
	if err != nil {
		t.Fatal(err)
	}
	return view.ScriptParameterSide{Path: name, Source: src}
}

func TestDiffScriptParameters(t *testing.T) {
	shorter := []string{"f:b:removed"}
	for name, c := range map[string]struct {
		ext           string
		want, unknown []string
	}{
		"functions": {"ts", []string{
			"Space.inside:b:removed",
			"absorbed:a:removed:ok", "absorbed:b:removed:ok", "absorbed:rest:added:ok",
			"added:b:added", "added:c:added:ok", "added:d:added:ok",
			"arrow:a:removed", "arrow:b:moved",
			"default:b:added",
			"expression:b:added",
			"moved:a:moved", "moved:b:annotation_changed", "moved:b:made_required", "moved:b:moved",
			"optional:a:made_optional",
			"removed:b:removed",
			"renamed:after:added:ok", "renamed:before:removed:ok",
			"required:a:made_required",
			"restGone:a:annotation_changed", "restGone:a:kind_changed", "restGone:a:made_required",
			"toRest:a:kind_changed", "toRest:a:made_optional",
			"values:a:annotation_changed", "values:a:default_changed",
		}, nil},
		"classes": {"ts", []string{
			"Base.load:b:added",
			"Inline.run:a:removed",
			"Service.#hidden:a:removed",
			"Service.constructor:b:removed",
			"Service.handle:a:moved", "Service.handle:b:moved",
			"Service.run:b:added",
			"ambient:a:removed",
		}, []string{
			"Decorated.run:decorator", "Service.make:static-changed", "Service.over:overload",
			"Service.turns:accessor", "Service.twice:duplicate-name", "Service.wrapped:decorator",
			"api.get:unread-form", "api:unread-form", "memo:unread-form", "over:overload",
		}},
		"plain": {"js", []string{
			"K.m:a:moved", "K.m:r:moved", "K.m:x:added",
			"f:b:removed",
			"g:a:moved", "g:b:moved",
			"single:b:added",
			"swapped::added", "swapped:b:removed",
		}, []string{
			":computed-name", "Thing.m:unread-form", "exports.handle:unread-form", "loose:rebound",
			"rebound:rebound", "repeated:duplicate-parameter", "shape:destructured-parameter",
			"swapped:destructured-parameter",
		}},
		"view":   {"tsx", []string{"Row:id:moved", "Row:open:moved", "View:ref:removed"}, nil},
		"jsx":    {"jsx", shorter, nil},
		"mjs":    {"mjs", shorter, nil},
		"cjs":    {"cjs", shorter, nil},
		"mts":    {"mts", shorter, nil},
		"cts":    {"cts", shorter, nil},
		"broken": {"ts", nil, []string{":syntax-error"}},
	} {
		t.Run(name, func(t *testing.T) {
			before, after := scriptSide(t, name+".old."+c.ext), scriptSide(t, name+".new."+c.ext)
			doc := view.DiffScriptParameters(t.Context(), before, after)
			got := changeList(doc)
			slices.Sort(got)
			slices.Sort(c.want)
			if !slices.Equal(got, c.want) {
				t.Errorf("changes\n got %q\nwant %q", got, c.want)
			}
			var unknown []string
			for _, u := range doc.Unknown {
				unknown = append(unknown, u.Name+":"+u.Reason)
			}
			slices.Sort(unknown)
			if !slices.Equal(unknown, c.unknown) {
				t.Errorf("unknown\n got %q\nwant %q", unknown, c.unknown)
			}
			if again := view.DiffScriptParameters(t.Context(), before, after); !reflect.DeepEqual(doc, again) {
				t.Error("two reads differ")
			}
		})
	}
}

func TestDiffScriptParametersRefusals(t *testing.T) {
	ts := view.ScriptParameterSide{Path: "a.ts", Source: []byte("function f(a) {}\n")}
	js := view.ScriptParameterSide{Path: "a.js", Source: ts.Source}
	for want, side := range map[string]view.ScriptParameterSide{
		"dialect-changed": js,
		"not-script":      {Path: "a.py", Source: ts.Source},
		"missing-source":  {Path: "a.ts"},
		"partial-input":   {Path: "a.ts", Source: ts.Source, Result: lang.Result{Incomplete: true}},
	} {
		doc := view.DiffScriptParameters(t.Context(), ts, side)
		if doc.Functions != nil || len(doc.Unknown) != 1 || doc.Unknown[0].Reason != want {
			t.Errorf("%s: got %+v", want, doc)
		}
	}
}

// The record is written by calibration/oracles/lang-library/script-params,
// which reads the fixtures with the TypeScript compiler.
func TestScriptParametersAgreeWithTypeScript(t *testing.T) {
	type parameter struct {
		Name      string `json:"name"`
		Line      int    `json:"line"`
		Rest      bool   `json:"rest"`
		Optional  bool   `json:"optional"`
		Default   bool   `json:"has_default"`
		Annotated bool   `json:"annotated"`
	}
	var record struct {
		Files map[string]struct {
			SyntaxError bool `json:"syntax_error"`
			Functions   []struct {
				Name       string      `json:"name"`
				Unsure     bool        `json:"unsure"`
				Parameters []parameter `json:"parameters"`
			} `json:"functions"`
		} `json:"files"`
	}
	raw, err := os.ReadFile(filepath.Join(scriptFixtures, "record.json"))
	if err == nil {
		err = json.Unmarshal(raw, &record)
	}
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(scriptFixtures)
	if err != nil || len(entries) != len(record.Files)+1 {
		t.Fatalf("the record holds %d of %d fixtures: %v", len(record.Files), len(entries)-1, err)
	}
	compared := 0
	for file, want := range record.Files {
		rows, _, reason := extractor.ReadScriptParameters(t.Context(), file, scriptSide(t, file).Source)
		if want.SyntaxError != (reason == extractor.ScriptSyntaxError) {
			t.Errorf("%s: reason %q, syntax error %v", file, reason, want.SyntaxError)
		}
		trusted := map[string][]parameter{}
		for _, row := range rows {
			if row.Form != extractor.ScriptFunction || row.Unknown != "" {
				continue
			}
			list := []parameter{}
			for _, p := range row.Parameters {
				list = append(list, parameter{p.Name, p.Line, p.Rest, p.Optional, p.Default != "", p.Annotation != ""})
			}
			trusted[row.Name] = list
		}
		sure := map[string][]parameter{}
		for _, f := range want.Functions {
			if !f.Unsure {
				sure[f.Name] = append([]parameter{}, f.Parameters...)
			}
		}
		compared += len(sure)
		if !reflect.DeepEqual(trusted, sure) {
			t.Errorf("%s:\n got %v\nwant %v", file, trusted, sure)
		}
	}
	if compared < 50 {
		t.Errorf("compared only %d functions", compared)
	}
}

// Each pair once read as no change, a wrong verdict or a leak.
func TestDiffScriptParametersBlockers(t *testing.T) {
	// Each old and new pair lists the changes, then the unknown rows.
	for _, c := range []struct{ ext, old, new, want string }{
		{"js", "export default {get(a){}}", "export default {get(){}}", "| default.get:unread-form default:unread-form"},
		{"js", "export default ((a)=>{})", "export default (()=>{})", "| default:unread-form"},
		{"js", "export default memo(function(a){})", "export default memo(function(){})", "| default:unread-form"},
		{"js", "export default function(a){}", "export default other", "| default:unread-form"},
		{"ts", "export = function(a){}", "export = function(){}", "| module.exports:unread-form"},
		{"cjs", "exports = module.exports = function(a){}", "exports = module.exports = function(){}", "| module.exports:unread-form"},
		{"js", "let f; f = (a)=>{}", "let f; f = ()=>{}", "| f:rebound"},
		{"ts", "namespace A./* CANARY */B { export function f(a) {} }", "namespace A./* CANARY */B { export function f() {} }", "A.B.f:a:removed |"},
		{"ts", "const f = memo((a)=>{})", "const f = memo(()=>{})", "| f:unread-form"},
		{"ts", "const f = ((a)=>{}) satisfies H", "const f = (()=>{}) satisfies H", "| f:unread-form"},
		{"js", "const f = Object.freeze({get(x){}})", "const f = Object.freeze({get(){}})", "| f:unread-form"},
		{"js", "const f = {a: {get(x){}}}", "const f = {a: {get(){}}}", "| f:unread-form"},
		{"js", "class C { g = function*(a){}; p = ((a)=>{}) }", "class C { g = function*(){}; p = (()=>{}) }", "C.g:a:removed | C.p:unread-form"},
		{"ts", "class C {}", "class C { constructor(a: string, b?: string) {} }", "C.constructor:a:added C.constructor:b:added:ok |"},
		{"ts", "class C { constructor(a) {} }", "class C {}", "C.constructor:a:removed |"},
		{"ts", "class C extends B {}", "class C extends B { constructor(a) { super() } }", "| C.constructor:inherited-constructor"},
		{"js", "class C extends B {}", "class C extends B { constructor(a) { super() } }", "| C.constructor:inherited-constructor"},
		{"ts", "function f(a: string) {}", "function f(...r: number[]) {}", "f:a:removed f:r:added:ok |"},
		{"ts", "function f(a: string[]) {}", "function f(...a: string[]) {}", "f:a:kind_changed f:a:made_optional |"},
		{"ts", "function f(a: number = 1) {}", "function f(a?: number) {}", "f:a:default_changed |"},
		{"ts", "function f(a?: number) {}", "function f(a: number = 1) {}", "f:a:default_changed |"},
		{"js", "function f(a = 1) {}", "function f(...a) {}", "f:a:default_changed f:a:kind_changed:ok |"},
	} {
		side := func(src string) view.ScriptParameterSide {
			return view.ScriptParameterSide{Path: "a." + c.ext, Source: []byte(src + "\n")}
		}
		doc := view.DiffScriptParameters(t.Context(), side(c.old), side(c.new))
		changes := changeList(doc)
		slices.Sort(changes)
		var unknown []string
		for _, u := range doc.Unknown {
			unknown = append(unknown, u.Name+":"+u.Reason)
		}
		slices.Sort(unknown)
		got := strings.TrimSpace(strings.Join(changes, " ") + " | " + strings.Join(unknown, " "))
		if got != strings.TrimSpace(c.want) {
			t.Errorf("%s -> %s\n got %q\nwant %q", c.old, c.new, got, c.want)
		}
	}
}
