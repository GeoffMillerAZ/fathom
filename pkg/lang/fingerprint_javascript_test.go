package lang_test

import (
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestJavaScriptFingerprintAuthoredNodes(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const src = "// é\r\nexport const a = 1, b = (x) => x + 2;\r\n" +
		"Owner.run = function (x) { return x; };\r\n" +
		"exports.list = (n) => n;\r\n" +
		"module.exports.walk = async () => { await tick(); };\r\n" +
		"class Box { method() { return 1; } }\r\n"
	for _, tc := range []struct{ name, span string }{
		{"a", "a = 1"},
		{"b", "b = (x) => x + 2"},
		{"run", "Owner.run = function (x) { return x; }"},
		{"list", "exports.list = (n) => n"},
		{"walk", "module.exports.walk = async () => { await tick(); }"},
		{"Box", "class Box { method() { return 1; } }"},
		{"Box.method", "method() { return 1; }"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			symbol := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.js", src), tc.name)
			start, end := strings.Index(src, tc.span), strings.Index(src, tc.span)+len(tc.span)
			want := lang.SourceRange{
				StartByte: start, EndByte: end,
				Line: uint64(strings.Count(src[:start], "\n") + 1), Col: uint64(start - strings.LastIndexByte(src[:start], '\n')),
				EndLine: uint64(strings.Count(src[:end], "\n") + 1), EndCol: uint64(end - strings.LastIndexByte(src[:end], '\n')),
			}
			if symbol.Node == nil || *symbol.Node != want ||
				symbol.SignatureFingerprint == "" || symbol.BodyFingerprint == "" || symbol.ContextFingerprint == "" ||
				symbol.FingerprintWithheld != "" {
				t.Fatalf("want exact JavaScript evidence at %+v, got %+v", want, symbol)
			}
		})
	}
}

func TestJavaScriptFingerprintT50Withholds(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, tc := range []struct{ path, source, name string }{
		{"sample.js", "function View() { return <p>Hello</p>; }\n", "View"},
		{"sample.jsx", "function plain() { return 1; }\n", "plain"},
		{"sample.js", "\uFEFFfunction plain() { return 1; }\n", "plain"},
		{"script", "#!/usr/bin/env node\nfunction plain() { return 1; }\n", "plain"},
		{"sample.js", "Owner.prototype.proto = function () { return 1; };\n", "proto"},
		{"sample.cjs", "exports.value = 1;\n", "value"},
		{"sample.cjs", "module.exports.wrapped = wrapper(() => 1);\n", "wrapped"},
		{"sample.js", "<!-- legacy script comment\nfunction plain() { return 1; }\n", "plain"},
	} {
		t.Run(tc.path+"/"+tc.name, func(t *testing.T) {
			symbol := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, tc.path, tc.source), tc.name)
			if symbol.FingerprintWithheld != "no-exact-node" || symbol.Node != nil ||
				symbol.SignatureFingerprint != "" || symbol.BodyFingerprint != "" || symbol.ContextFingerprint != "" {
				t.Fatalf("expected explicit T50 withhold, got %+v", symbol)
			}
		})
	}
}

func TestJavaScriptFingerprintT50Context(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const code = "function f() { return `<!-- ${1}`; }\n"
	for _, extension := range []string{"js", "cjs", "mjs"} {
		path := "sample." + extension
		script := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, path, code), "f")
		module := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, path, code+"export {};\n"), "f")
		if script.Node == nil || module.Node == nil ||
			script.BodyFingerprint != module.BodyFingerprint || script.SignatureFingerprint != module.SignatureFingerprint ||
			script.ContextFingerprint == module.ContextFingerprint {
			t.Errorf("%s plain module indicator must change context only: script %+v, module %+v", extension, script, module)
		}
	}
	plain := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.js", "First.work = () => 1;\n"), "work")
	renamed := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.js", "Second.work = () => 1;\n"), "work")
	if plain.Node == nil || renamed.Node == nil ||
		plain.BodyFingerprint != renamed.BodyFingerprint || plain.SignatureFingerprint == renamed.SignatureFingerprint ||
		plain.ContextFingerprint != renamed.ContextFingerprint {
		t.Fatalf("assignment target must change signature only: before %+v, after %+v", plain, renamed)
	}
}

func TestJavaScriptFingerprintEnclosingClassExpression(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	// A class expression without a written class name uses its direct
	// declarator name in the native context of an enclosed declaration.
	const tail = " = class { run() { function leaf() { return 1; } } };\n"
	first := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.js", "const First"+tail), "leaf")
	second := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, "sample.js", "const Other"+tail), "leaf")
	if first.Node == nil || second.Node == nil ||
		first.BodyFingerprint != second.BodyFingerprint || first.SignatureFingerprint != second.SignatureFingerprint ||
		first.ContextFingerprint == second.ContextFingerprint {
		t.Fatalf("enclosing class expression name must change context only: before %+v, after %+v", first, second)
	}
}
