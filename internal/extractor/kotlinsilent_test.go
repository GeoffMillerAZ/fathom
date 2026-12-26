package extractor

import (
	"slices"
	"testing"
)

// TestKotlinAndRubyMethodsAreNeverSilentlyAbsent (LP2-246): a Kotlin function
// or a Ruby method has a symbol, or the read says why it may be missing.
func TestKotlinAndRubyMethodsAreNeverSilentlyAbsent(t *testing.T) {
	for _, tc := range []struct {
		name, dialect, path, src, why string
		want                          []string // name and signature
	}{
		{"function type receiver", "kotlin", "a.kt",
			"fun (() -> A).x() {}\nfun <T> (suspend (T) -> Unit).y(): T = z\n", "",
			[]string{"x fun (() -> A).x()", "y fun <T> (suspend (T) -> Unit).y(): T"}},
		{"context and annotations", "kotlin", "a.kt",
			"context(c: C<T>)\nprivate fun <T> T.a(): Int = 0\n" +
				"@A\n@B context(r: R) /* n */\n@get:C public fun b() {}\n" +
				"@[D E] fun d(): Int = 0\n", "",
			[]string{"a context(c: C<T>) private fun <T> T.a(): Int",
				"b @A @B context(r: R) @get:C public fun b()",
				"d @[D E] fun d(): Int"}},
		{"raw string ending in a quote", "kotlin", "a.kt",
			"val q = \"\"\"a=\"b\"\"\"\"\ncontext(r: R)\nfun a() {}\n", "",
			[]string{"a context(r: R) fun a()"}},
		{"no lead from a label or a file annotation", "kotlin", "a.kt",
			"@file:A\nfun a() {\n    x@ for (i in y) return@x\n    fun b() {}\n}\n", "",
			[]string{"a fun a()", "b fun b()"}},
		{"fun read as a name", "kotlin", "a.kt",
			"@A(B::class)\ninternal fun P.lost() {\n}\ninternal fun P.kept() {\n}\n", "syntax-error",
			[]string{"kept internal fun P.kept()"}},
		{"fun in a broken class header", "kotlin", "a.kt",
			"public actual abstract class D<T : Any>\nactual constructor(actual final override val c: Int) : P<T> {\n    actual final override fun lost() {\n        while (true) {\n        }\n    }\n}\n",
			"syntax-error", nil},
		{"fun read as an anonymous function", "kotlin", "a.kt",
			"public actual class S<\n    T : A.C\n    >\nactual constructor(\n    b: T.() -> Unit\n) {\n    private fun kept() {\n    }\n}\ninternal fun lost(u: U): Boolean {\n}\n",
			"syntax-error", []string{"kept private fun kept()"}},
		{"ruby receivers and empty methods", "ruby", "a.rb",
			"def self.a; end\ndef subject.b(x, y)\n  x\nend\ndef ANY.==(_) end\n" +
				"class C\n  def C.d() end\n  def E.f\n  end\nend\ndef g(h) end\n", "",
			[]string{"a def self.a", "subject.b def subject.b(x, y)", "ANY.== def ANY.==(_)",
				"C.d def C.d()", "C.E.f def E.f", "g def g(h)"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := NewTSExtractor(tc.dialect)
			if err != nil {
				t.Fatal(err)
			}
			nodes, why, err := e.ExtractReport("svc", tc.path, []byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, n := range nodes {
				if n.Signature != "" {
					got = append(got, n.Name+" "+n.Signature)
				}
			}
			slices.Sort(got)
			slices.Sort(tc.want)
			if why != tc.why || !slices.Equal(got, tc.want) {
				t.Errorf("why %q, want %q\n got %q\nwant %q", why, tc.why, got, tc.want)
			}
		})
	}
}
