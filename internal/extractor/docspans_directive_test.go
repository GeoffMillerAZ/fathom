package extractor

import (
	"fmt"
	"strings"
	"testing"
)

// TestDocSpansPreprocessorBreak (LX-6 W2b, the run-1 reader-only wrongs):
// the reader cannot run the preprocessor, so for c, cpp and csharp it reads 0
// where the native lead may sit below a directive or a macro that expands to
// nothing, never binding across either:
//
//   - a directive line from the lead down to the name (the tree-sitter node
//     start may hold an #if that wraps an attribute, or an #endif the parse
//     folded into the definition) makes the definition read 0; a directive that
//     wraps the whole definition, so that the node starts below it, reads as
//     before (the run above the lead ends at it), and so does one inside a
//     (...) or {...} (I12);
//   - in c and cpp an own-line macro-like line (an identifier or a call alone
//     on its line) that the parse folds into the definition's start, ahead of
//     the type or specifiers, makes it read 0, unless source order shows the
//     name #defined as attributes only (__attribute__, __declspec, [[...]]) at
//     the use (TestDocSpansFoldedMacroSourceOrder). A type alone on the line
//     above the name and an own-line [[nodiscard]] still bind.
//
// Each red case is a run-1 wrong (label 0, reader bound); the controls bind
// or read 0 as before.
func TestDocSpansPreprocessorBreak(t *testing.T) {
	for _, tc := range []struct {
		dialect, path, src string
		want               map[string]DocSpan // last name segment @ line
	}{
		// csharp run-1 repro: tree-sitter-c-sharp puts the #if that wraps the
		// attribute list inside class_declaration, so its start is the #if line.
		{"csharp", "repro.cs", "    /// <summary>Doc.</summary>\n#if X\n    [Serializable]\n#endif\n    public class A { }\n",
			map[string]DocSpan{"A@5": {}}},
		{"csharp", "shapes.cs", "class C\n{\n" +
			"    /// <summary>Doc.</summary>\n#if X\n    [Serializable]\n#endif\n    public class A { }\n\n" + // 3-7: the attribute wrapped
			"    /// <summary>Above.</summary>\n#if X\n#endif\n    [Serializable]\n    public class B { }\n\n" + // 9-13: #if/#endif above the attribute, 0 as before
			"#if X\n    /// <summary>Inside.</summary>\n    public class D { }\n#endif\n\n" + // 15-18: wraps doc and class, binds as before
			"    /// <summary>Wrapped.</summary>\n#if X\n    public class E { }\n#endif\n\n" + // 20-23: wraps the class, 0 as before
			"    /// <summary>Plain.</summary>\n    [Serializable]\n    public class F { }\n\n" + // 25-27: control
			"    /// <summary>Pragma.</summary>\n    [Serializable]\n#pragma warning disable CS0618\n    public void G() { }\n#pragma warning restore CS0618\n}\n", // 29-33: conservative 0
			map[string]DocSpan{"A@7": {}, "B@13": {}, "D@17": {16, 16}, "E@22": {}, "F@27": {25, 25}, "G@32": {}}},
		// csharp control: the folded-macro rule is c and cpp only, so a modifier
		// alone on its own line above the rest of the declaration still binds.
		{"csharp", "modifier.cs", "class C\n{\n    /// <summary>Doc.</summary>\n    public\n    static void M() { }\n}\n",
			map[string]DocSpan{"M@5": {3, 3}}},
		// c run-1 repro shape: an attribute inside #ifdef/#endif between the
		// comment and the function; the parse folds the #endif into the
		// definition as an ERROR. The directives in the body are past the name.
		{"c", "pool.c", "\n#ifdef __MVS__\n/* TODO: revisit. */\n__attribute__((destructor))\n#endif\nvoid pool_cleanup(void) {\n  unsigned int i;\n\n  if (nthreads == 0)\n    return;\n\n#ifndef __MVS__\n  /* TODO: revisit. */\n  post(&exit_message, WORK_CPU);\n#endif\n\n  for (i = 0; i < nthreads; i++)\n    if (thread_join(threads + i))\n      abort();\n\n  if (threads != default_threads)\n    xfree(threads);\n\n  mutex_destroy(&mutex);\n  cond_destroy(&cond);\n\n  threads = NULL;\n  nthreads = 0;\n}\n",
			map[string]DocSpan{"pool_cleanup@6": {}}},
		{"c", "macros.c", "#ifdef BUILD\n#define EXP_A __attribute__((visibility(\"default\")))\n#else\n#define EXP_A\n#endif\n" +
			"#define EXP_B __attribute__((visibility(\"default\")))\n#define EXP_C __declspec(dllexport)\n\n" +
			"/* a */\nEXP_A\nint fa(void) { return 0; }\n\n" + // 9-11: also #defined empty, 0
			"/* b */\nEXP_B\nint fb(void) { return 0; }\n\n" + // 13-15: an attribute, binds
			"/* c */\nEXP_C\nint fc(void) { return 0; }\n\n" + // 17-19: __declspec, binds
			"/* d */\nEXP_H\nint fd(void) { return 0; }\n\n" + // 21-23: no #define in the file, 0
			"/* e */\nsize_t\nfe(void) { return 0; }\n\n" + // 25-27: a type above the name, binds
			"/* f */\nCURLcode\nff(void) { return 0; }\n\n" + // 29-31: a type above the name, binds
			"/* g */\nint fg(void) {\n#ifdef X\n  g();\n#endif\n  return 0;\n}\n\n" + // 33-34: a directive in the body, binds
			"/* h */\nstatic\nint\nfh(void) { return 0; }\n\n" + // 41-44: specifiers alone on lines, binds
			"/* i */\ntypedef enum {\n  I_A,\n#ifndef X\n  I_B,\n#endif\n  I_C\n} fi_t;\n", // 46-53: a directive in the body before the name, binds (I12)
			map[string]DocSpan{"fa@11": {}, "fb@15": {13, 13}, "fc@19": {17, 17}, "fd@23": {}, "fe@27": {25, 25}, "ff@31": {29, 29}, "fg@34": {33, 33}, "fh@44": {41, 41}, "fi_t@53": {46, 46}}},
		// cpp run-1 repro shape: own-line macros that expand to nothing, folded
		// by tree-sitter-cpp into the definition.
		{"cpp", "repro.cpp", "// Prints.\nA_\nB_\nvoid p(int x) {\n  g();\n}\n",
			map[string]DocSpan{"p@4": {}}},
		{"cpp", "shapes.cpp", "#define EXP [[gnu::visibility(\"default\")]]\n#define EXP2 __attribute__((visibility(\"default\")))\n\n" +
			"// a\nEXP\nint fa(int x) { return x; }\n\n" + // 4-6: an attribute macro, binds
			"// b\n[[nodiscard]]\nint fb(int x) { return x; }\n\n" + // 8-10: binds
			"// c\nEXP_H\nint fc(int x) { return x; }\n\n" + // 12-14: defined elsewhere, 0
			"// d\nstd::string\nfd() { return {}; }\n\n" + // 16-18: binds
			"#if X\n// e\ntemplate <class T>\nvoid fe(T) {}\n#endif\n\n" + // 20-24: wraps the whole definition, binds
			"// f\nEXP2\nstatic inline int ff(int x) { return x; }\n", // 26-28: an attribute macro, binds
			map[string]DocSpan{"fa@6": {4, 4}, "fb@10": {8, 8}, "fc@14": {}, "fd@18": {16, 16}, "fe@23": {21, 21}, "ff@28": {26, 26}}},
	} {
		t.Run(tc.dialect+"/"+tc.path, func(t *testing.T) { checkDoorDocSpans(t, tc.dialect, tc.path, tc.src, tc.want) })
	}
}

// checkDoorDocSpans reads src through the door and compares each wanted span,
// keyed by the node's last name segment @ line.
func checkDoorDocSpans(t *testing.T, dialect, path, src string, want map[string]DocSpan) {
	t.Helper()
	e, err := NewTSExtractor(dialect)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	nodes, out, _, err := e.ExtractDoor("svc", path, []byte(src), DoorWant{DocSpans: true})
	if err != nil || len(out.DocSpans) != len(nodes) {
		t.Fatalf("%d spans for %d nodes, err %v", len(out.DocSpans), len(nodes), err)
	}
	got := map[string]DocSpan{}
	for i, n := range nodes {
		got[fmt.Sprintf("%s@%d", n.Name[strings.LastIndex(n.Name, ".")+1:], n.Line)] = out.DocSpans[i]
	}
	for k, w := range want {
		g, ok := got[k]
		if !ok {
			t.Errorf("no node %s: %v", k, got)
			continue
		}
		if g != w {
			t.Errorf("%s reads %d-%d, want %d-%d", k, g.Line, g.EndLine, w.Line, w.EndLine)
		}
	}
}

// TestDocSpansFoldedMacroSourceOrder (LX-6 W2 FIX 1): a folded own-line macro
// keeps the doc only when the file's directives, walked in source order up to
// the use, leave the name #defined as attributes only. The state starts
// unknown (a header may define it); an unconditional attribute-only #define
// makes it attribute, any other unconditional #define non-attribute, #undef
// undefined, and a #define or #undef inside a conditional block ambiguous
// until a later unconditional one. A strict file-wide include guard is not a
// conditional. Every state but attribute reads 0.
func TestDocSpansFoldedMacroSourceOrder(t *testing.T) {
	for _, tc := range []struct {
		dialect, path, src string
		want               map[string]DocSpan
	}{
		// The foreman repro: flags.h defines W2_API empty, so the first use is
		// unknown here (0); the later attribute #define licenses only the second.
		{"c", "macro-order.c", "#include \"flags.h\"\n\n" +
			"/// Doc before a macro whose current expansion is empty.\nW2_API\nint dropped(void) { return 0; }\n\n" + // 3-5
			"#undef W2_API\n#define W2_API __attribute__((used))\n\n" +
			"/// Doc before the same macro when it expands to an attribute.\nW2_API\nint kept(void) { return 0; }\n", // 10-12
			map[string]DocSpan{"dropped@5": {}, "kept@12": {10, 10}}},
		// A #define after the use is not evidence at the use.
		{"c", "late.c", "/* a */\nLATE\nint fa(void) { return 0; }\n\n#define LATE __attribute__((used))\n",
			map[string]DocSpan{"fa@3": {}}},
		// #undef between the #define and the use leaves it undefined.
		{"c", "undef.c", "#define U __attribute__((used))\n#undef U\n\n/* u */\nU\nint fu(void) { return 0; }\n",
			map[string]DocSpan{"fu@6": {}}},
		// A redefinition that is not attributes only.
		{"c", "redef.c", "#define N __attribute__((used))\n#undef N\n#define N\n\n/* n */\nN\nint fn(void) { return 0; }\n",
			map[string]DocSpan{"fn@7": {}}},
		// #define inside #ifdef/#else, both attributes: ambiguous, 0.
		{"c", "cond.c", "#ifdef A\n#define B __attribute__((used))\n#else\n#define B __attribute__((cold))\n#endif\n\n/* b */\nB\nint fb(void) { return 0; }\n",
			map[string]DocSpan{"fb@9": {}}},
		// Ambiguous, then an unconditional #undef and attribute #define: binds.
		{"c", "settle.c", "#ifdef A\n#define M\n#endif\n#undef M\n#define M __attribute__((used))\n\n/* m */\nM\nint fm(void) { return 0; }\n",
			map[string]DocSpan{"fm@9": {7, 7}}},
		// A strict file-wide include guard is not a conditional: binds.
		{"c", "guard.h", "/* Guarded header. */\n#ifndef G_H\n#define G_H\n\n#define G_API __attribute__((visibility(\"default\")))\n\n" +
			"/* g */\nG_API\nint fg(void) { return 0; }\n\n#endif /* G_H */\n", // 7-9
			map[string]DocSpan{"fg@9": {7, 7}}},
		// An #ifndef/#define pair that does not wrap the rest of the file is a
		// conditional: ambiguous, 0.
		{"c", "notguard.c", "#ifndef G_H\n#define G_H\n#define G_API __attribute__((used))\n#endif\n\n/* g */\nG_API\nint fg(void) { return 0; }\n",
			map[string]DocSpan{"fg@8": {}}},
		// The I9 fixture shape: an unconditional attribute #define before the use.
		{"c", "fixture.c", "#define FX_EXPORT __attribute__((visibility(\"default\")))\n\n/* x */\nFX_EXPORT\nint fx(void) { return 0; }\n",
			map[string]DocSpan{"fx@5": {3, 3}}},
		{"cpp", "order.cpp", "// a\nEXP\nint fa(int x) { return x; }\n\n#define EXP [[gnu::visibility(\"default\")]]\n\n// b\nEXP\nint fb(int x) { return x; }\n",
			map[string]DocSpan{"fa@3": {}, "fb@9": {7, 7}}},
		// The C# modifier control (K511): the folded-macro rule is c and cpp only.
		{"csharp", "modifier.cs", "class C\n{\n    /// <summary>Doc.</summary>\n    public\n    static void M() { }\n}\n",
			map[string]DocSpan{"M@5": {3, 3}}},
	} {
		t.Run(tc.dialect+"/"+tc.path, func(t *testing.T) { checkDoorDocSpans(t, tc.dialect, tc.path, tc.src, tc.want) })
	}
}

// TestDocSpansFoldedMacroResets (LX-6 W2 FIX 1 round 2): source order is
// evidence only for what the file shows. An attribute-only #define stops
// being evidence at the use when
//
//   - an #include, #include_next, #import, or a #pragma push_macro or
//     pop_macro sits after the macro's latest #define or #undef and before
//     the use: a header or a restored definition may change it (unknown);
//   - an identifier of the expansion (the attribute keyword, an attribute
//     name or argument, or an argument at the use) is the subject of a
//     #define or #undef anywhere in the file before the use (ambiguous).
//
// Each red case is one the run-3 critic found (or its generalization); the
// door bound it on the FIX 1 reader and Clang reads 0. The controls bind.
func TestDocSpansFoldedMacroResets(t *testing.T) {
	for _, tc := range []struct {
		dialect, path, src string
		want               map[string]DocSpan
	}{
		// K521: pop_macro restores the earlier empty definition.
		{"c", "popmacro.c", "#define W2_API\n#pragma push_macro(\"W2_API\")\n#undef W2_API\n#define W2_API __attribute__((used))\n#pragma pop_macro(\"W2_API\")\n\n" +
			"/// Doc after pop_macro restores the empty definition.\nW2_API\nint b1(void) { return 0; }\n", // 7-9
			map[string]DocSpan{"b1@9": {}}},
		// K522: an #include after the attribute #define may redefine it.
		{"c", "inc-after.c", "#define W2_API __attribute__((used))\n#include \"redef.h\"\n\n" +
			"/// Doc after an include that redefines the macro empty.\nW2_API\nint a1(void) { return 0; }\n", // 4-6
			map[string]DocSpan{"a1@6": {}}},
		{"c", "inc-nexts.c", "#include \"flags.h\"\n#undef W2_API\n#define W2_API __attribute__((used))\n#include \"redef.h\"\n\n" +
			"/// Doc, include between attribute define and use.\nW2_API\nint p3(void) { return 0; }\n", // 6-8
			map[string]DocSpan{"p3@8": {}}},
		{"c", "incnext.c", "#define W2_API __attribute__((used))\n#include_next <redef.h>\n\n/* n */\nW2_API\nint fn(void) { return 0; }\n",
			map[string]DocSpan{"fn@6": {}}},
		{"c", "import.c", "#define W2_API __attribute__((used))\n#import \"redef.h\"\n\n/* m */\nW2_API\nint fm(void) { return 0; }\n",
			map[string]DocSpan{"fm@6": {}}},
		// K523: the attribute keyword itself #defined in the file.
		{"c", "declspec.c", "#define __declspec(x)\n#define W2_API __declspec(dllexport)\n\n" +
			"/// Doc, __declspec defined empty.\nW2_API\nint k1(void) { return 0; }\n", // 4-6
			map[string]DocSpan{"k1@6": {}}},
		{"c", "attrempty.c", "#define __attribute__(x)\n#define W2_API __attribute__((used))\n\n" +
			"/// Doc, __attribute__ defined empty.\nW2_API\nint k2(void) { return 0; }\n", // 4-6
			map[string]DocSpan{"k2@6": {}}},
		// R-b: an attribute name or argument token #defined or #undefined
		// before the use, after or before the attribute #define.
		{"c", "argtoken.c", "#define W2_API __attribute__((used))\n#define used\n\n/* a */\nW2_API\nint fa(void) { return 0; }\n",
			map[string]DocSpan{"fa@6": {}}},
		{"c", "argundef.c", "#undef dllexport\n#define W2_API __declspec(dllexport)\n\n/* u */\nW2_API\nint fu(void) { return 0; }\n",
			map[string]DocSpan{"fu@6": {}}},
		{"c", "useargs.c", "#define W2_API(x) __attribute__((x))\n#define dllexport\n\n/* d */\nW2_API(dllexport)\nint fd(void) { return 0; }\n",
			map[string]DocSpan{"fd@6": {}}},
		{"cpp", "brackets.cpp", "#define nodiscard\n#define EXP [[nodiscard]]\n\n// b\nEXP\nint fb(int x) { return x; }\n",
			map[string]DocSpan{"fb@6": {}}},
		// Controls: an #include before the attribute #define and an unrelated
		// #define leave it attribute, so the doc binds. (Round 2 also had a
		// push_macro before and a pop_macro after the use here; since round 3
		// either word turns the exception off for the file, see
		// TestDocSpansFoldedMacroUnmodelledFile.)
		{"c", "before.c", "#include \"flags.h\"\n#undef W2_API\n#define W2_API __attribute__((used))\n#define UNRELATED 1\n\n" +
			"/* c */\nW2_API\nint fc(void) { return 0; }\n", // 6-8
			map[string]DocSpan{"fc@8": {6, 6}}},
		{"cpp", "brackets-ok.cpp", "#include <string>\n#define EXP [[gnu::visibility(\"default\")]]\n\n// e\nEXP\nint fe(int x) { return x; }\n",
			map[string]DocSpan{"fe@6": {4, 4}}},
	} {
		t.Run(tc.dialect+"/"+tc.path, func(t *testing.T) { checkDoorDocSpans(t, tc.dialect, tc.path, tc.src, tc.want) })
	}
}

// TestDocSpansFoldedMacroUnmodelledFile (LX-6 W2 FIX 1 round 3): the reader
// models the directives it can read, so in c and cpp the folded-macro
// attribute exception is off for the whole file (every folded own-line macro
// reads 0) when the file holds any preprocessor form the reader does not
// model:
//
//   - a line whose first non-blank characters are %: (a digraph directive);
//   - the trigraph ??=;
//   - a backslash at the end of a line that is, or continues, a directive,
//     or a line splice inside an identifier;
//   - the text _Pragma or __pragma;
//   - the text push_macro or pop_macro.
//
// Each red case is one the round 2 critic found (K551, K552) or its
// generalization; the door bound it on the round 2 reader and Clang reads 0.
// The control (K553) keeps the "before the use" check honest: a token
// redefined after the use is no evidence, so the doc still binds.
func TestDocSpansFoldedMacroUnmodelledFile(t *testing.T) {
	const push = "#define K5_API\n#pragma push_macro(\"K5_API\")\n#undef K5_API\n#define K5_API __attribute__((used))\n"
	for _, tc := range []struct {
		dialect, path, src string
		want               map[string]DocSpan
	}{
		// K551: digraph and spliced spellings of #define, #include and #pragma.
		{"c", "def-digraph.c", "%:define __attribute__(x)\n#define K5_API __attribute__((used))\n\n/// Doc.\nK5_API\nint d1(void) { return 0; }\n",
			map[string]DocSpan{"d1@6": {}}},
		{"c", "def-splice.c", "#def\\\nine __attribute__(x)\n#define K5_API __attribute__((used))\n\n/// Doc.\nK5_API\nint d2(void) { return 0; }\n",
			map[string]DocSpan{"d2@7": {}}},
		{"c", "def-splice2.c", "#define __attri\\\nbute__(x)\n#define K5_API __attribute__((used))\n\n/// Doc.\nK5_API\nint d3(void) { return 0; }\n",
			map[string]DocSpan{"d3@7": {}}},
		{"c", "inc-splice.c", "#define K5_API __attribute__((used))\n#inc\\\nlude \"redef.h\"\n\n/// Doc.\nK5_API\nint i2(void) { return 0; }\n",
			map[string]DocSpan{"i2@7": {}}},
		{"c", "prag-digraph.c", push + "%:pragma pop_macro(\"K5_API\")\n\n/// Doc.\nK5_API\nint p2(void) { return 0; }\n",
			map[string]DocSpan{"p2@9": {}}},
		{"c", "prag-splice.c", push + "#pra\\\ngma pop_macro(\"K5_API\")\n\n/// Doc.\nK5_API\nint p3(void) { return 0; }\n",
			map[string]DocSpan{"p3@10": {}}},
		{"c", "prag-splice2.c", push + "#pragma pop_\\\nmacro(\"K5_API\")\n\n/// Doc.\nK5_API\nint p4(void) { return 0; }\n",
			map[string]DocSpan{"p4@10": {}}},
		// A // comment ending in a backslash swallows the #define line below
		// it: a continued line that starts with # counts as a directive.
		{"c", "comment-splice.c", "#include \"empty.h\"\n// x \\\n#define K5_API __attribute__((used))\n\n/// Doc.\nK5_API\nint cs(void) { return 0; }\n",
			map[string]DocSpan{"cs@7": {}}},
		// K552: the _Pragma operator, on its own line, inline, and in a macro.
		{"c", "op1.c", push + "int z0;\n_Pragma(\"pop_macro(\\\"K5_API\\\")\")\nint z1;\n\n/// Doc.\nK5_API\nint p6(void) { return 0; }\n",
			map[string]DocSpan{"p6@11": {}}},
		{"c", "op2.c", push + "int z0; _Pragma(\"pop_macro(\\\"K5_API\\\")\") int z1;\n\n/// Doc.\nK5_API\nint p7(void) { return 0; }\n",
			map[string]DocSpan{"p7@9": {}}},
		{"c", "op3.c", push + "#define POP _Pragma(\"pop_macro(\\\"K5_API\\\")\")\nint z0;\nPOP\nint z1;\n\n/// Doc.\nK5_API\nint p8(void) { return 0; }\n",
			map[string]DocSpan{"p8@12": {}}},
		// The trigraph ??= and a splice inside an identifier outside any directive.
		{"c", "trigraph.c", "??=define __attribute__(x)\n#define K5_API __attribute__((used))\n\n/// Doc.\nK5_API\nint t1(void) { return 0; }\n",
			map[string]DocSpan{"t1@6": {}}},
		{"c", "splice-ident.c", "#define K5_API\n_Pra\\\ngma(\"push_\\\nmacro(\\\"K5_API\\\")\")\n#undef K5_API\n#define K5_API __attribute__((used))\n" +
			"_Pra\\\ngma(\"pop_\\\nmacro(\\\"K5_API\\\")\")\n\n/// Doc.\nK5_API\nint s1(void) { return 0; }\n",
			map[string]DocSpan{"s1@13": {}}},
		// The cpp switch is the same: a digraph #define of the attribute name.
		{"cpp", "br-digraph.cpp", "%:define nodiscard\n#define EXP [[nodiscard]]\n\n// b\nEXP\nint fb(int x) { return x; }\n",
			map[string]DocSpan{"fb@6": {}}},
		// A push_macro and pop_macro that leave the attribute in place: Clang
		// binds, the switch reads 0 (a shortfall by the round 3 ruling).
		{"c", "push-before.c", "#include \"flags.h\"\n#pragma push_macro(\"W2_API\")\n#undef W2_API\n#define W2_API __attribute__((used))\n\n" +
			"/* c */\nW2_API\nint fc(void) { return 0; }\n#pragma pop_macro(\"W2_API\")\n", // 6-8
			map[string]DocSpan{"fc@8": {}}},
		// K553 control: the attribute keyword #undef'd and a header read after
		// the use are no evidence at the use, so the doc binds.
		{"c", "undef-after.c", "#define K5_API __attribute__((used))\n\n/// Doc.\nK5_API\nint q4(void) { return 0; }\n#undef __attribute__\n#include \"redef.h\"\n",
			map[string]DocSpan{"q4@5": {3, 3}}},
		// Control: a backslash continuation outside any directive and away
		// from an identifier leaves the exception on.
		{"c", "cont-ok.c", "#define K5_API __attribute__((used))\nint z0 = 1 + \\\n  2;\n\n/// Doc.\nK5_API\nint c1(void) { return 0; }\n",
			map[string]DocSpan{"c1@7": {5, 5}}},
	} {
		t.Run(tc.dialect+"/"+tc.path, func(t *testing.T) { checkDoorDocSpans(t, tc.dialect, tc.path, tc.src, tc.want) })
	}
}
