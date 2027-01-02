package lang_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
	"github.com/geoffmilleraz/fathom/internal/langroute"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestLX10CallSiteLines(t *testing.T) {
	r := newReader(t)
	for _, tc := range []struct {
		name, path, source, target string
		lines                      [][]int
		count                      int
	}{
		{"Go calls and callable value", "p.go", "package p\nfunc g() {}\nfunc f() {\n g(); g()\n _ = func() { g() }\n h := g\n h()\n}\n", "p.g", [][]int{{4, 4, 5, 6}}, 2},
		{"Go import alias", "p.go", "package p\nimport output \"fmt\"\nfunc f() {\n output.Println()\n}\n", "fmt.Println", [][]int{{4}}, 1},
		{"Python duplicate owners", "p.py", "def f():\n g(); g()\n g()\n\ndef f():\n g()\n", "g", [][]int{{2, 2, 3}, {6}}, 2},
		{"Go physical line", "p.go", "package p\nfunc g() {}\n//line adjusted.go:101\nfunc f() {\n g()\n}\n", "p.g", [][]int{{5}}, 1},
		{"hosted script module", "App.vue", "<script setup>\nrun(); run()\nfunction f() {\n run()\n}\n</script>\n", "run", [][]int{{2, 2}, {4}}, 2},
		{"TypeScript multiline member", "p.ts", "function f(obj: object) {\n obj\n  .g();\n}\n", "obj.g", [][]int{{3}}, 1},
		{"C sharp multiline member", "p.cs", "class C {\n void F(C obj) {\n  obj\n   .G();\n }\n void G() {}\n}\n", "obj.G", [][]int{{4}}, 1},
		{"C++ multiline qualified template", "p.cpp", "int f() {\n return Box<\n  int>::Get();\n}\n", "Box.Get", [][]int{{3}}, 1},
		{"C++ qualified name before template arguments", "p.cpp", "int f() {\n return ns::Get<\n  other::T>();\n}\n", "ns.Get", [][]int{{2}}, 1},
		{"C header", "p.h", "int g(void);\nstatic inline int f(void) {\n return g();\n}\n", "g", [][]int{{3}}, 1},
		{"Rust shared macro capture", "p.rs", "fn f() {\n assert_eq!(g(), g());\n assert_eq!(\n  g(),\n  g()\n );\n}\n", "g", [][]int{{2, 2, 4, 5}}, 2},
		{"C sharp conditional recovery", "p.cs", "namespace N;\nclass Live {\n int F(int b) => Sum(\n#if true\n Next(b),\n#endif\n b);\n}\n#if false\nclass Hidden {}\n#endif\n", "Next", [][]int{{5}}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := extract(t, r, tc.path, tc.source)
			if len(res.References) != tc.count {
				t.Fatalf("reference count = %d, want %d: %+v", len(res.References), tc.count, res.References)
			}
			var got [][]int
			for _, ref := range res.References {
				if ref.To == tc.target {
					if ref.Line == 0 || len(ref.Lines) == 0 || ref.Line != ref.Lines[0] {
						t.Errorf("invalid first occurrence: %+v", ref)
					}
					got = append(got, ref.Lines)
				}
			}
			if !reflect.DeepEqual(got, tc.lines) {
				t.Errorf("lines for %s = %v, want %v", tc.target, got, tc.lines)
			}
		})
	}
}

func TestLX10StandaloneFileLimit(t *testing.T) {
	const source = "package p\nfunc f() { g() }\n"
	r := newReader(t, lang.WithLimits(lang.Limits{MaxFileBytes: len(source)}))
	if got := extract(t, r, "p.go", source); len(got.References) != 1 || got.References[0].Line != 2 {
		t.Fatalf("at byte limit: %+v", got)
	}
	if got := extract(t, r, "p.go", source+"\n"); got.Skipped != lang.SkipOversize || len(got.References) != 0 {
		t.Fatalf("past byte limit: %+v", got)
	}
}

func TestLX10Ring1ToolReferenceCensus(t *testing.T) {
	r := newReader(t)
	router, err := langroute.NewRouter()
	if err != nil {
		t.Fatal(err)
	}
	defer router.Close()
	for _, tc := range []struct {
		dialect, fixture, path string
		siblings               []string
		lines                  []int
	}{
		{"dockerfile", "multistage.dockerfile", "Dockerfile", nil, []int{0, 4, 0, 14, 17, 0, 11}},
		{"docker-compose", "extends-include.yaml", "compose.yaml", nil, []int{6, 7, 2, 3, 10, 15, 13}},
		{"kubernetes", "refs.yaml", "k/refs.yaml", nil, []int{22, 27, 12, 15, 9, 17, 32, 35, 45, 48, 42}},
		{"helm", "stack/templates/deployment.yaml", "stack/templates/deployment.yaml", []string{"stack/Chart.yaml"}, []int{4, 6, 13, 16}},
		{"helm", "stack/templates/service.yaml", "stack/templates/service.yaml", []string{"stack/Chart.yaml"}, []int{4, 15, 13}},
		{"helm", "stack/Chart.yaml", "stack/Chart.yaml", nil, nil},
		{"kustomize", "full.yaml", "kustomization.yaml", nil, []int{7, 18, 32, 30, 8, 13, 9, 15, 8, 49, 52, 56, 7, 10, 11, 40, 18, 32, 30, 45, 43}},
		{"terraform", "basic.tf", "main.tf", nil, []int{18, 19, 14, 6, 24}},
		{"cloudformation", "basic.yaml", "cfn.yaml", nil, []int{27, 27, 25, 30, 55, 34, 40, 41, 34, 36, 20, 59, 60}},
		{"github-actions", "workflow-basic.yml", ".github/workflows/ci.yml", nil, []int{29, 27, 27, 11, 20, 16}},
	} {
		t.Run(tc.dialect+"/"+tc.fixture, func(t *testing.T) {
			src, err := os.ReadFile(dialectsDir + "/" + tc.dialect + "/testdata/" + tc.fixture)
			if err != nil {
				t.Fatal(err)
			}
			res := extract(t, r, tc.path, string(src), tc.siblings...)
			if res.Dialect != tc.dialect || res.Incomplete {
				t.Fatalf("fixture read: dialect %q, incomplete %v", res.Dialect, res.Incomplete)
			}
			if len(res.References) != len(tc.lines) {
				t.Fatalf("reference count = %d, want %d", len(res.References), len(tc.lines))
			}
			refs := []core.SourceRef{{Path: tc.path}}
			for _, sibling := range tc.siblings {
				refs = append(refs, core.SourceRef{Path: sibling})
			}
			index := func() *langroute.SiblingIndex { return langroute.BuildSiblingIndex(refs) }
			product, err := router.ExtractFile(nil, "_", index, tc.path, src)
			if err != nil || product.Skipped != "" || product.CallLines != nil {
				t.Fatalf("product route: skipped %q, error %v, occurrence sidecars %v", product.Skipped, err, product.CallLines)
			}
			door, err := router.ExtractFileDoc("_", index, tc.path, src)
			if err != nil || door.Skipped != "" {
				t.Fatalf("door skipped %q, error %v", door.Skipped, err)
			}
			if tc.dialect == "dockerfile" {
				if door.Doc == nil || product.Doc != nil {
					t.Fatal("Dockerfile semantic document routed outside the standalone door")
				}
			} else if !reflect.DeepEqual(product.Nodes, door.Nodes) {
				t.Fatal("fixture nodes differ across routes")
			}
			if tc.dialect == "kustomize" {
				var remoteLines []int
				for _, ref := range res.Unresolved {
					if ref.Reason == "remote" {
						remoteLines = append(remoteLines, ref.Line)
					}
				}
				if !reflect.DeepEqual(remoteLines, []int{10, 11}) {
					t.Errorf("remote Kustomize declaration lines = %v, want [10 11]", remoteLines)
				}
			}
			for i, ref := range res.References {
				if ref.Line != tc.lines[i] || ref.Line > 1+strings.Count(string(src), "\n") {
					t.Errorf("reference line = %d, want %d for %+v", ref.Line, tc.lines[i], ref)
				}
				if ref.Line == 0 && (tc.dialect != "dockerfile" || ref.Edge != "call") {
					t.Errorf("document reference without a physical line: %+v", ref)
				}
				if len(ref.Lines) != 0 {
					t.Errorf("document reference has code occurrences: %+v", ref)
				}
			}
		})
	}
}

func TestLX10InvocationAndRecoveryLines(t *testing.T) {
	r := newReader(t)
	for _, tc := range []struct {
		name, path, source string
		want               map[string]int
	}{
		{"returned callable", "p.c", "void test(void) {\n factory()\n  ();\n nearby();\n}\n",
			map[string]int{"factory()": 3, "factory": 2, "nearby": 4}},
		{"split C pointer declarator", "p.c", "#include \"types.h\"\nvoid test(void) {\n Type (\n  *pointer)\n  (ArgumentType);\n nearby();\n}\n",
			map[string]int{"Type": 3, "Type (\n  *pointer)": 4, "nearby": 6}},
		{"returned callable with pointer argument", "p.c", "void test(void) {\n return factory(*input)\n  (arg);\n}\n",
			map[string]int{"factory(*input)": 3, "factory": 2}},
		{"anonymous IIFE", "p.js", "function test() {\n (function() { nearby(); /* ( */ })\n  ();\n}\n",
			map[string]int{"(function(){nearby();/*(*/})": 3, "nearby": 2}},
		{"missing member leaf", "p.cpp", "void test() {\n v.*(member);\n v.real();\n}\n",
			map[string]int{"v.": 0, "v.real": 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := extract(t, r, tc.path, tc.source)
			got := make(map[string]int)
			for _, ref := range res.References {
				got[ref.To] = ref.Line
				if ref.Line == 0 && len(ref.Lines) != 0 || ref.Line != 0 && !reflect.DeepEqual(ref.Lines, []int{ref.Line}) {
					t.Errorf("bad occurrence list for %+v", ref)
				}
			}
			if len(res.References) != len(tc.want) || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("reference targets and lines = %v, want %v", got, tc.want)
			}
		})
	}
}
