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
//     the type or specifiers, makes it read 0, unless every #define of the name
//     in the same file expands to attributes only (__attribute__, __declspec,
//     [[...]]). A type alone on the line above the name and an own-line
//     [[nodiscard]] still bind.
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
		t.Run(tc.dialect+"/"+tc.path, func(t *testing.T) {
			e, err := NewTSExtractor(tc.dialect)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			nodes, out, _, err := e.ExtractDoor("svc", tc.path, []byte(tc.src), DoorWant{DocSpans: true})
			if err != nil || len(out.DocSpans) != len(nodes) {
				t.Fatalf("%d spans for %d nodes, err %v", len(out.DocSpans), len(nodes), err)
			}
			got := map[string]DocSpan{}
			for i, n := range nodes {
				got[fmt.Sprintf("%s@%d", n.Name[strings.LastIndex(n.Name, ".")+1:], n.Line)] = out.DocSpans[i]
			}
			for k, w := range tc.want {
				g, ok := got[k]
				if !ok {
					t.Errorf("no node %s: %v", k, got)
					continue
				}
				if g != w {
					t.Errorf("%s reads %d-%d, want %d-%d", k, g.Line, g.EndLine, w.Line, w.EndLine)
				}
			}
		})
	}
}
