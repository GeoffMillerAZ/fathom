package lang_test

import (
	"context"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func tsFingerprintRead(t *testing.T, reader *lang.Reader, path, src string) []lang.Symbol {
	t.Helper()
	res, err := reader.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	return res.Symbols
}

func tsFingerprintSymbol(t *testing.T, symbols []lang.Symbol, name string) lang.Symbol {
	t.Helper()
	for _, sym := range symbols {
		if sym.Name == name {
			return sym
		}
	}
	t.Fatalf("symbol %q missing from %+v", name, symbols)
	return lang.Symbol{}
}

func TestTypeScriptFingerprintsDoorRanges(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const prefix = "// café\r\n"
	const class = "@tag\r\nexport default class C {\r\n  @member\r\n  m() { return 'é'; }\r\n}"
	const member = "@member\r\n  m() { return 'é'; }"
	const src = prefix + class + "\r\nexport const a = 1, b = (x: number) => x + 2;\r\n"
	symbols := tsFingerprintRead(t, reader, "sample.ts", src)
	for _, tc := range []struct{ name, span string }{
		{"C", class}, {"C.m", member}, {"a", "a = 1"}, {"b", "b = (x: number) => x + 2"},
	} {
		f := tsFingerprintSymbol(t, symbols, tc.name)
		start := strings.Index(src, tc.span)
		end := start + len(tc.span)
		before := src[:start]
		through := src[:end]
		want := lang.SourceRange{
			StartByte: start, EndByte: end,
			Line: uint64(strings.Count(before, "\n") + 1), Col: uint64(len(before) - strings.LastIndexByte(before, '\n')),
			EndLine: uint64(strings.Count(through, "\n") + 1), EndCol: uint64(len(through) - strings.LastIndexByte(through, '\n')),
		}
		if f.Node == nil || *f.Node != want {
			t.Errorf("%s node got %+v want %+v", tc.name, f.Node, want)
		}
		if !strings.HasPrefix(f.BodyFingerprint, "v1:sha256:") ||
			!strings.HasPrefix(f.SignatureFingerprint, "v1:sha256:") || !strings.HasPrefix(f.ContextFingerprint, "v1:sha256:") {
			t.Errorf("%s missing exact values: %+v", tc.name, f)
		}
	}
}

func TestTypeScriptFingerprintsRegions(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const src = "function f(x: number) { return `a${x + 1}`; }\n"
	base := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", src), "f")
	if base.Node == nil {
		t.Fatal("TypeScript fingerprint has no node")
	}
	cases := []struct {
		name, path, src          string
		body, signature, context bool
	}{
		{"ordinary-comment", "sample.ts", "/** @ts-ignore */\n" + src, false, false, false},
		{"layout", "sample.ts", strings.Replace(src, "return ", "return    ", 1), false, false, false},
		{"template-layout", "sample.ts", strings.Replace(src, "x + 1", "x+1", 1), true, false, false},
		{"written-semicolon", "sample.ts", strings.Replace(src, "`;", "`", 1), true, false, false},
		{"parameter-type", "sample.ts", strings.Replace(src, "number", "string", 1), false, true, false},
		{"file-prologue", "sample.ts", "\"use strict\";\n" + src, false, false, true},
		{"module", "sample.ts", src + "export {};\n", false, false, true},
		{"export", "sample.ts", "export " + src, false, false, true},
		{"extension", "sample.mts", src, false, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, tc.path, tc.src), "f")
			if got.Node == nil || (base.BodyFingerprint != got.BodyFingerprint) != tc.body ||
				(base.SignatureFingerprint != got.SignatureFingerprint) != tc.signature ||
				(base.ContextFingerprint != got.ContextFingerprint) != tc.context {
				t.Fatalf("unexpected regional change: base %+v candidate %+v", base, got)
			}
		})
	}
}

func TestTypeScriptFingerprintBodylessAndRefusals(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const first = "function f(x: string): string;"
	const second = "function f(x: number): number;"
	const impl = "function f(x: string | number) { return x; }"
	const src = first + "\n" + second + "\n" + impl + "\n"
	var f []lang.Symbol
	for _, s := range tsFingerprintRead(t, reader, "sample.cts", src) {
		if s.Name == "f" {
			f = append(f, s)
		}
	}
	if len(f) != 3 {
		t.Fatalf("got %d overloads and implementation, want 3", len(f))
	}
	for i, span := range []string{first, second, impl} {
		s := f[i]
		if s.Node == nil || src[s.Node.StartByte:s.Node.EndByte] != span ||
			s.SignatureFingerprint == "" || s.ContextFingerprint == "" || (s.BodyFingerprint == "") != (i < 2) {
			t.Errorf("overload occurrence %d missing its own fact: %+v", i, s)
		}
	}
	for _, tc := range []struct{ name, path, src string }{
		{"tsx", "sample.tsx", impl},
		{"declaration", "sample.d.ts", first},
		{"ambient", "sample.ts", "declare " + first},
		{"bare-carriage-return", "sample.ts", "\r" + impl},
		{"unicode-line-separator", "sample.ts", "\u2028" + impl},
		{"error", "sample.ts", impl + "\nconst a = ;"},
		{"missing", "sample.ts", impl + "\nconst a: = 1;"},
		{"comment", "sample.ts", "function f() { return /*\n*/ 1; }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, tc.path, tc.src), "f")
			if s.Node != nil || s.BodyFingerprint != "" || s.SignatureFingerprint != "" ||
				s.ContextFingerprint != "" || s.FingerprintWithheld != "no-exact-node" {
				t.Fatalf("expected withheld fact, got %+v", s)
			}
		})
	}
}

func TestTypeScriptFingerprintOwnerAndSplitKeyword(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const text = " { m() { return 1; }}"
	a := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", "class A"+text), "A.m")
	b := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", "class B"+text), "B.m")
	if a.Node == nil || b.Node == nil || a.ContextFingerprint == b.ContextFingerprint ||
		a.BodyFingerprint != b.BodyFingerprint || a.SignatureFingerprint != b.SignatureFingerprint {
		t.Fatalf("owner must change only context: %+v / %+v", a, b)
	}
	for _, tc := range []struct{ keyword, reason string }{
		{"get", "no-exact-node"}, {"static", "no-exact-node"}, {"async", "no-exact-node"}, {"static;", ""},
	} {
		t.Run(tc.keyword, func(t *testing.T) {
			src := "class A { " + tc.keyword + "\n  m() { return 1; }\n}"
			s := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", src), "A.m")
			if s.FingerprintWithheld != tc.reason || (s.Node == nil) != (tc.reason != "") {
				t.Fatalf("unexpected split member fact: %+v", s)
			}
		})
	}
}

func TestTypeScriptFingerprintNamespaceLabels(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const member = "export class C { m() { return 1; } }"
	var values []lang.Symbol
	for _, src := range []string{
		"namespace A.B { " + member + " }",
		"namespace A . B { " + member + " }",
		"namespace A { export namespace B { " + member + " } }",
		"module A.B { " + member + " }",
	} {
		values = append(values, tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", src), "C.m"))
	}
	for _, s := range values {
		if s.Node == nil || s.ContextFingerprint == "" || s.ContextFingerprint != values[0].ContextFingerprint {
			t.Fatalf("each spelling must carry the same ordered names: %+v / %+v", values[0], s)
		}
	}
}

func TestTypeScriptFingerprintWithholdsSplitClassBody(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	header := "class C { static"
	a := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", header+" m() {} }"), "C")
	b := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", header+"\n m() {} }"), "C")
	if a.Node == nil || (b.Node == nil && b.FingerprintWithheld != "no-exact-node") ||
		(b.Node != nil && b.BodyFingerprint != a.BodyFingerprint) {
		t.Fatalf("grammar split cannot invent a statement end in the class body: %+v / %+v", a, b)
	}
}

func TestTypeScriptFingerprintRestrictedProductions(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, tc := range []struct{ name, src string }{
		{"return", "function f() { return /*\n*/ 1; }"},
		{"throw", "function f() { throw /*\n*/ new Error(); }"},
		{"yield", "function* f() { yield /*\n*/ 1; }"},
		{"break", "function f() { i: for (;;) { break /*\n*/ i; } }"},
		{"postfix", "function f() { let x = 1, y = 2; x /*\n*/ ++y; }"},
		{"let", "function f() { let\n x = 1; }"},
		{"paragraph", "function f() {}\u2029"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", tc.src), "f")
			if f.Node != nil || f.FingerprintWithheld != "no-exact-node" {
				t.Fatalf("restricted production must withhold: %+v", f)
			}
		})
	}
}

func TestTypeScriptFingerprintNativeModuleIndicator(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const function = "function f() {}"
	read := func(prefix string) lang.Symbol {
		return tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", prefix+function), "f")
	}
	base := read("")
	for _, tc := range []struct {
		name, prefix string
		module       bool
	}{
		{"internal import alias", "import X = N.A;\n", false},
		{"namespace export", "export /* comment */ as namespace X;\n", false},
		{"nested export", "namespace N { export const value = 1; }\n", false},
		{"external import assignment", "import X = require(\"pkg\");\n", true},
		{"exported internal alias", "export import X = N.A;\n", true},
		{"re-export", "export * as X from \"pkg\";\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := read(tc.prefix)
			if got.Node == nil || (base.ContextFingerprint != got.ContextFingerprint) != tc.module ||
				got.BodyFingerprint != base.BodyFingerprint || got.SignatureFingerprint != base.SignatureFingerprint {
				t.Fatalf("external module indicator must follow the native parser: %+v / %+v", base, got)
			}
		})
	}
	nested := "function f() { function g() { return import.meta; } }"
	if got := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", nested), "f"); got.Node == nil ||
		got.ContextFingerprint == base.ContextFingerprint {
		t.Fatalf("nested import.meta must make the file a module: %+v", got)
	}
}

func TestTypeScriptFingerprintTemplateBridgeIsOpaque(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const src = "export const bridge = `a${1 /*\n*/ + 2}`;"
	const span = "bridge = `a${1 /*\n*/ + 2}`"
	a := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", src), "bridge")
	b := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", strings.Replace(src, "/*\n*/", "/*\nchanged*/", 1)), "bridge")
	if a.Node == nil || src[a.Node.StartByte:a.Node.EndByte] != span || b.Node == nil ||
		a.BodyFingerprint == "" || a.BodyFingerprint == b.BodyFingerprint ||
		a.SignatureFingerprint != b.SignatureFingerprint || a.ContextFingerprint != b.ContextFingerprint {
		t.Fatalf("interior comment must belong to one template token: %+v / %+v", a, b)
	}
	outside := "function bridge() { return /*\n*/ 1; }"
	rejected := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", outside), "bridge")
	if rejected.Node != nil || rejected.FingerprintWithheld != "no-exact-node" {
		t.Fatalf("the statement bridge outside the template must withhold: %+v", rejected)
	}
}

func TestTypeScriptFingerprintNestedTemplateDeclaration(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const nested = "function nested() { return 1; }"
	const outer = "outer = `value ${(() => { " + nested +
		" function sibling() { return 2; } return nested(); })()}`"
	const src = "export const " + outer + ";"
	a := tsFingerprintRead(t, reader, "sample.ts", src)
	b := tsFingerprintRead(t, reader, "sample.ts", strings.Replace(src, "return 1", "return 3", 1))
	for _, item := range []struct {
		name, span string
		changes    bool
	}{
		{"outer", outer, true},
		{"nested", nested, true},
		{"sibling", "function sibling() { return 2; }", false},
	} {
		first := tsFingerprintSymbol(t, a, item.name)
		second := tsFingerprintSymbol(t, b, item.name)
		if first.Node == nil || src[first.Node.StartByte:first.Node.EndByte] != item.span ||
			second.Node == nil || first.BodyFingerprint == "" || (first.BodyFingerprint != second.BodyFingerprint) != item.changes ||
			first.SignatureFingerprint != second.SignatureFingerprint || first.ContextFingerprint != second.ContextFingerprint {
			t.Errorf("%s: expected exact fingerprint at its own span: %+v / %+v", item.name, first, second)
		}
	}
	layout := tsFingerprintRead(t, reader, "sample.ts", strings.Replace(src, "return 1", "return   1", 1))
	for _, item := range []struct {
		name    string
		changes bool
	}{{"outer", true}, {"nested", false}, {"sibling", false}} {
		first := tsFingerprintSymbol(t, a, item.name)
		got := tsFingerprintSymbol(t, layout, item.name)
		if got.Node == nil || (first.BodyFingerprint != got.BodyFingerprint) != item.changes ||
			first.SignatureFingerprint != got.SignatureFingerprint || first.ContextFingerprint != got.ContextFingerprint {
			t.Errorf("%s: expected layout change to affect only the opaque token: %+v / %+v", item.name, first, got)
		}
	}
}

func TestTypeScriptFingerprintInterfaceAccessors(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	for _, name := range []string{"adapter", "eb", "fn", "plugins", "schema"} {
		t.Run(name, func(t *testing.T) {
			src := "interface Box { get " + name + "(): number }"
			s := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", src), "Box."+name)
			if s.Node != nil || s.BodyFingerprint != "" || s.SignatureFingerprint != "" ||
				s.ContextFingerprint != "" || s.FingerprintWithheld != "no-exact-node" {
				t.Fatalf("interface getter must retain only its symbol: %+v", s)
			}
		})
	}
	for _, tc := range []struct {
		name, src, span string
		body            bool
	}{
		{"Box.value", "interface Box { set value(next: number) }", "", false},
		{"Box.get", "interface Box { get(): number; }", "get(): number;", false},
		{"Box.set", "interface Box { set(next: number): void; }", "set(next: number): void;", false},
		{"Box.value", "class Box { get value() { return 1; } }", "get value() { return 1; }", true},
		{"Box.value", "abstract class Box { abstract value(): number; }", "abstract value(): number;", false},
		{"value", "function value(): number;\nfunction value() { return 1; }", "function value(): number;", false},
	} {
		t.Run(tc.src, func(t *testing.T) {
			s := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.ts", tc.src), tc.name)
			if tc.span == "" {
				if s.Node != nil || s.BodyFingerprint != "" || s.SignatureFingerprint != "" ||
					s.ContextFingerprint != "" || s.FingerprintWithheld != "no-exact-node" {
					t.Fatalf("interface setter must retain only its symbol: %+v", s)
				}
				return
			}
			if s.Node == nil || tc.src[s.Node.StartByte:s.Node.EndByte] != tc.span ||
				s.SignatureFingerprint == "" || s.ContextFingerprint == "" ||
				(s.BodyFingerprint != "") != tc.body || s.FingerprintWithheld != "" {
				t.Fatalf("existing exact fact changed: %+v", s)
			}
		})
	}
}
