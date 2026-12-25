package lang_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// A .ts, .mts or .cts file holds no JSX, so a < cuts nothing there. In the other
// JavaScript and TypeScript files a < cuts where an expression can start, since
// only there can it open JSX text. Quotes cut everywhere.
func TestTypeScriptSignatureKeepsTypeParameters(t *testing.T) {
	r := newReader(t)
	signature := func(t *testing.T, path, src string) string {
		t.Helper()
		res, err := r.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range res.Symbols {
			if s.Name == "f" || strings.HasSuffix(s.Name, ".f") {
				return s.Signature
			}
		}
		t.Fatalf("%s: no symbol f in %q", path, src)
		return ""
	}
	const generic = "function f<T extends Array<number>, U = Map<T, T[]>>(x: T, y?: U): Promise<T>"
	for _, path := range []string{"a.ts", "a.mts", "a.cts", "a.d.ts", "a.tsx"} {
		if got := signature(t, path, generic+" { return x }\n"); got != generic {
			t.Errorf("%s:\n got %q\nwant %q", path, got, generic)
		}
	}
	for _, tc := range []struct{ path, src, want string }{
		{"a.ts", `function f(a: <T>(x: T) => T, b = <any>1) {}`, `function f(a: <T>(x: T) => T, b = <any>1)`},
		{"a.ts", `function f<T = "secret">(x: T) {}`, `function f<T = ***`},
		{"a.ts", "function f(x: A<`secret`>) {}", `function f(x: A<***`},
		{"a.tsx", `function f(x: A<B>[], y = g<C>(), z = h()<D, i[0]<E) {}`, `function f(x: A<B>[], y = g<C>(), z = h()<D, i[0]<E)`},
		{"a.tsx", `function f(a: <T>(x: T) => T) {}`, `function f(a: ***`},
		{"a.tsx", `function f(a = <b>secret</b>) {}`, `function f(a = ***`},
		{"a.jsx", `function f(a = g(<b>secret</b>)) {}`, `function f(a = g(***`},
		{"a.js", `function f(a, b = [a, <b>secret</b>]) {}`, `function f(a, b = [a, ***`},
		{"a.mjs", `function f(a = () => <b>secret</b>) {}`, `function f(a = () => ***`},
		{"a.cjs", `function f(a = x ? <b>secret</b> : null) {}`, `function f(a = x ? ***`},
		{"a.js", `function f(a = x && <b>secret</b>) {}`, `function f(a = x && ***`},
		{"a.js", `function f(a = x || <b>secret</b>) {}`, `function f(a = x || ***`},
		{"a.js", `function f(a = {k: <b>secret</b>}) {}`, `function f(a = {k: ***`},
		{"a.js", `function f(a = () => { return <b>secret</b> }) {}`, `function f(a = () => { return ***`},
		{"a.js", `function f(a = () => { if (g(1)) <b>secret</b> }) {}`, `function f(a = () => { if (g(1)) ***`},
		{"a.js", `function f(a = () => { x() } , b = <>secret</>) {}`, `function f(a = () => { x() } , b = ***`},
		{"a.js", `function f(a = /* c */ <b>secret</b>) {}`, `function f(a = ***`},
		{"a.ts", "declare function f<T>(\n  x: T,\n  y: number,\n): T;", `function f<T>( x: T, y: number, ): T;`},
		{"a.ts", "function f<T>(\n  x: T): T\nfunction f(x: any) { return x }", `function f<T>( x: T): T`},
		{"a.d.ts", "interface I {\n  f<T>(\n    x: T /* c */,\n  ): T;\n}", `f<T>( x: T , ): T`},
		{"a.tsx", "abstract class C {\n  abstract f<T>(\n    x: T): T;\n}", `abstract f<T>( x: T): T`},
	} {
		if got := signature(t, tc.path, tc.src+"\n"); got != tc.want {
			t.Errorf("%s %s:\n got %q\nwant %q", tc.path, tc.src, got, tc.want)
		}
	}
}

// 25 seeded secrets in each of JSX text, JSX attributes, default values and
// templates, inside the signature of a generic function. None is printed.
func TestTypeScriptSignatureSecretsStayMasked(t *testing.T) {
	r := newReader(t)
	forms := map[string][]struct{ ext, param string }{
		"jsx text": {{".tsx", "a = <b>%s</b>"}, {".jsx", "a = [<p>%s</p>]"}, {".js", "a = x ? <p>%s</p> : y"},
			{".tsx", "a = g(<>%s</>)"}, {".jsx", "a = () => <i>don't %s</i>"}},
		"jsx attribute": {{".tsx", `a = <b k="%s" />`}, {".jsx", `a = <b k='%s' />`}, {".js", `a = <b k={"%s"} />`},
			{".tsx", "a = <b k={`%s`} />"}, {".jsx", `a = x && <b data-k="%s">t</b>`}},
		"default value": {{".ts", `a = "%s"`}, {".tsx", `a = g<T>('%s')`}, {".mts", `a: A<"%s">`},
			{".cts", `a = <any>"%s"`}, {".js", `a = {k: "%s"}`}},
		"template": {{".ts", "a = `%s`"}, {".tsx", "a = tag`x ${b} %s`"}, {".mts", "a: `%s-${string}`"},
			{".ts", "a = g<`%s`>()"}, {".js", "a = `\n%s\n`"}},
	}
	for name, list := range forms {
		for i := range 25 {
			form, secret := list[i%len(list)], fmt.Sprintf("Zq9seeded%02d", i)
			generics := "<T>"
			if form.ext == ".js" || form.ext == ".jsx" {
				generics = ""
			}
			src := "function f" + generics + "(" + fmt.Sprintf(form.param, secret) + ") {}\n"
			res, err := r.Extract(context.Background(), lang.File{Path: "s" + form.ext, Src: []byte(src)})
			if err != nil {
				t.Fatal(err)
			}
			read := 0
			for _, s := range res.Symbols {
				if strings.Contains(s.Signature, "Zq9seeded") {
					t.Errorf("%s %d %q: printed %q", name, i, src, s.Signature)
				}
				if strings.HasSuffix(s.Signature, "***") {
					read++
				}
			}
			if read == 0 {
				t.Errorf("%s %d %q: no masked signature was read", name, i, src)
			}
		}
	}
}

// 40 seeded parameter changes of generic functions, each behind the first <,
// change the printed signature. The fingerprint changes too where there is one.
// A .tsx file has none, which reads as unknown and never as equal.
func TestTypeScriptSignatureShowsGenericParameterChanges(t *testing.T) {
	r := newReader(t)
	read := func(path, src string) lang.Symbol {
		res, err := r.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range res.Symbols {
			if s.Name == "f" {
				return s
			}
		}
		t.Fatalf("%s: no symbol f in %q", path, src)
		return lang.Symbol{}
	}
	changes := [][2]string{
		{"<T>(x: T)", "<T, U>(x: T, y: U)"}, {"<T>(x: T)", "<T>(x: T[])"}, {"<T>(x: T)", "<T>(x?: T)"},
		{"<T>(x: T)", "<T extends object>(x: T)"}, {"<T>(x: A<T>)", "<T>(x: B<T>)"},
		{"<T>(x: T, y: number)", "<T>(x: T)"}, {"<T = number>(x: T)", "<T = boolean>(x: T)"},
		{"<T>(x: T): T", "<T>(x: T): T | null"}, {"<T>(...x: T[])", "<T>(x: T[])"}, {"<T>(x: T)", "<T>(y: T)"},
	}
	for _, ext := range []string{".ts", ".mts", ".cts", ".tsx"} {
		for _, c := range changes {
			old, new := read("a"+ext, "function f"+c[0]+" {}\n"), read("a"+ext, "function f"+c[1]+" {}\n")
			same := old.SignatureFingerprint == new.SignatureFingerprint
			if ext == ".tsx" {
				same = old.SignatureFingerprint != "" || new.SignatureFingerprint != ""
			}
			if old.Signature == new.Signature || same || ext != ".tsx" && old.SignatureFingerprint == "" {
				t.Errorf("%s %v: not seen: %q %q", ext, c, old.Signature, new.Signature)
			}
		}
	}
}
