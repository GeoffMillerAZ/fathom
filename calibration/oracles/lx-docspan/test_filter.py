"""Self-test of filter.py, one case per clause of the written F15-R4 rule and per difference shape:
`python3 -m unittest test_filter` from this directory."""

import unittest

from filter import apply, block_open, form_ok, rule_run, split_lines, units_above


def decl(name, line, lead=None, col=1, lead_col=1, raw=(0, 0), prefix=0):
    return {"kind": "function", "name": name, "line": line, "col": col, "lead_line": lead or line,
            "lead_col": lead_col, "doc_line": raw[0], "doc_end_line": raw[1], "prefix_doc_line": prefix}


def run(dialect, src, *decls):
    out = apply(dialect, src.encode(), {"decls": list(decls)})["decls"]
    return {d["name"]: ((d["rule_doc_line"], d["rule_doc_end_line"]), d["shape"]) for d in out}


class RuleTest(unittest.TestCase):
    def test_r1_run_of_own_line_comments(self):
        src = "// a\n// b\nint f();\n"
        self.assertEqual(run("c", src, decl("f", 3, raw=(1, 2)))["f"], ((1, 2), "agree"))

    def test_r1_comment_before_comment_is_not_code(self):
        src = "/* a */ /* b */\nint f();\n"
        self.assertEqual(run("c", src, decl("f", 2))["f"], ((1, 1), "native-none"))

    def test_r1_blank_line_inside_run_ends_it(self):
        src = "// a\n\n// b\nint f();\n"
        self.assertEqual(run("c", src, decl("f", 4, raw=(3, 3)))["f"], ((3, 3), "agree"))

    def test_r1_multi_line_block_and_mixed_forms(self):
        src = "/*\n * a\n */\n// b\nint f();\n"
        self.assertEqual(run("c", src, decl("f", 5, raw=(2, 4)))["f"], ((1, 4), "agree"))

    def test_r2_blank_line_gap(self):
        src = "/* a */\n\nint f();\n"
        self.assertEqual(run("c", src, decl("f", 3, raw=(1, 1)))["f"], ((0, 0), "blank-line-gap"))

    def test_r2_lead_not_name_line(self):
        src = "/** a */\n@Deprecated\nvoid f() {}\n"
        self.assertEqual(run("java", src, decl("f", 3, lead=2, raw=(1, 1)))["f"], ((1, 1), "agree"))

    def test_r2_directive_and_code_between(self):
        src = "/* a */\n#define X 1\nint f();\n"
        self.assertEqual(run("c", src, decl("f", 3, raw=(1, 1)))["f"], ((0, 0), "directive-between"))
        src = "/* a */\nA,\nB\n"
        self.assertEqual(run("c", src, decl("B", 3, raw=(1, 1)))["B"], ((0, 0), "code-between"))

    def test_r2_top_of_file(self):
        self.assertEqual(run("c", "int f();\n", decl("f", 1))["f"], ((0, 0), "agree-none"))

    def test_r3_forms(self):
        cases = [
            ("c", "// x", True), ("c", "/* x */", True), ("cpp", "/// x", True),
            ("java", "/** x */", True), ("java", "/* x */", False), ("java", "/**/", False), ("java", "// x", False),
            ("javascript", "/** x */", True), ("typescript", "/*** x */", True), ("typescript", "// x", False),
            ("csharp", "/// x", True), ("csharp", "//// x", False), ("csharp", "/** x */", True),
            ("csharp", "/*** x */", False), ("csharp", "// x", False),
            ("rust", "/// x", True), ("rust", "//// x", False), ("rust", "/** x */", True), ("rust", "/*** x */", False),
            ("rust", "/**/", False), ("rust", "//! x", False), ("rust", "/*! x */", False), ("rust", "// x", False),
        ]
        for dialect, text, want in cases:
            with self.subTest(dialect=dialect, text=text):
                self.assertEqual(form_ok(dialect, text), want)

    def test_r3_non_doc_form_directly_above_binds_nothing(self):
        src = "/// a\n// b\nfn f() {}\n"
        self.assertEqual(run("rust", src, decl("f", 3, raw=(1, 1)))["f"], ((0, 0), "non-doc-comment-between"))
        src = "//// a\nfn f() {}\n"
        self.assertEqual(run("rust", src, decl("f", 2))["f"], ((0, 0), "agree-none"))

    def test_r3_non_doc_form_ends_the_run(self):
        src = "// plain\n/// a\nfn f() {}\n"
        self.assertEqual(run("rust", src, decl("f", 3, raw=(2, 2)))["f"], ((2, 2), "agree"))

    def test_r3_rust_inner_doc_binds_nothing(self):
        src = "//! inner\nfn f() {}\n"
        self.assertEqual(run("rust", src, decl("f", 2))["f"], ((0, 0), "agree-none"))

    def test_r4_trailing_comment_on_line_above(self):
        src = "int a; /* t */\nint f();\n"
        self.assertEqual(run("c", src, decl("f", 2, raw=(1, 1)))["f"], ((0, 0), "trailing-comment-on-line-above"))
        src = "int a; /// t\nvoid F() {}\n"
        self.assertEqual(run("csharp", src, decl("F", 2, raw=(1, 1)))["F"], ((0, 0), "trailing-comment-on-line-above"))

    def test_r4_trailing_block_closing_above_with_code_before_its_opener(self):
        src = "int a; /* t\n  u */\nint f();\n"
        self.assertEqual(run("c", src, decl("f", 3))["f"], ((0, 0), "agree-none"))

    def test_r4_comment_on_lead_line(self):
        src = "/** c */ int f();\n"
        self.assertEqual(run("c", src, decl("f", 1, lead_col=10, raw=(1, 1)))["f"], ((0, 0), "comment-on-lead-line"))

    def test_r4_native_trailing_comment_of_declaration(self):
        src = "int x;\nint y; // t\n"
        self.assertEqual(run("c", src, decl("y", 2, raw=(2, 2)))["y"],
                         ((0, 0), "native-trailing-comment-of-declaration"))

    def test_r5_comment_inside_prefix(self):
        src = "/** a */\n@A\n/** b */\nvoid f() {}\n"
        self.assertEqual(run("java", src, decl("f", 4, lead=2, raw=(3, 3)))["f"], ((0, 0), "comment-inside-prefix"))
        src = "#[inline]\n/// a\nfn f() {}\n"
        self.assertEqual(run("rust", src, decl("f", 3, lead=1, raw=(2, 2), prefix=2))["f"],
                         ((0, 0), "comment-inside-prefix"))

    def test_r5_indentation_is_not_code(self):
        # F1 control: the same own-line comment inside a template prefix reads 0 however it is indented.
        for indent in ("", "  ", "\t", " \t "):
            with self.subTest(indent=repr(indent)):
                src = "// outer\ntemplate <typename T>\n" + indent + "// inner\nT f(T v) { return v; }\n"
                d = decl("f", 4, lead=2, col=3, raw=(1, 3))
                self.assertEqual(rule_run("cpp", split_lines(src.encode()), d), (0, 0, "comment-inside-prefix"))
                self.assertEqual(run("cpp", src, d)["f"], ((0, 0), "comment-inside-prefix"))
        for indent in ("    ", "\t"):
            with self.subTest(indent=repr(indent)):
                src = indent + "/** a */\n" + indent + "@Deprecated\n" + indent + "/** b */\n" + indent + "void f() {}\n"
                d = decl("f", 4, lead=2, col=len(indent) + 6, lead_col=len(indent) + 1, raw=(3, 3))
                self.assertEqual(run("java", src, d)["f"], ((0, 0), "comment-inside-prefix"))

    def test_r5_template_parameter_list_is_the_prefix(self):
        # I14: a comment inside a `template <...>` parameter list lies between the lead line and the name, and
        # I12 exempts only (...) and {...}, so the declaration reads 0 (gtest EqHelper::Compare, PrintValue).
        for indent in ("", "      "):
            with self.subTest(indent=repr(indent)):
                src = ("// the general case\ntemplate <\n    typename T1,\n" + indent +
                       "// not for a null pointer constant\n    typename T2>\nstatic bool Compare(T1 a, T2 b);\n")
                d = decl("Compare", 6, lead=2, col=13, raw=(4, 4))
                self.assertEqual(run("cpp", src, d)["Compare"], ((0, 0), "comment-inside-prefix"))
        # the control: the same comment inside the parameters' (...) does not count
        src = "// the general case\ntemplate <typename T1,\n    typename T2 = decltype(f(\n    // c\n    0))>\nbool g();\n"
        self.assertEqual(run("cpp", src, decl("g", 6, lead=2, raw=(1, 1)))["g"], ((1, 1), "agree"))

    def test_r5_indented_comment_after_code_does_not_count(self):
        # indentation is skipped, code before the comment on its line still makes it a trailing comment
        for indent in ("  ", "\t"):
            with self.subTest(indent=repr(indent)):
                src = "// outer\ntemplate <typename T>\n" + indent + "T /* t */\nf(T v) { return v; }\n"
                self.assertEqual(run("cpp", src, decl("f", 4, lead=2, raw=(1, 1)))["f"], ((1, 1), "agree"))

    def test_r5_non_doc_comment_in_prefix_does_not_count(self):
        src = "/** a */\n@Component({\n  // config\n})\nclass C {}\n"
        self.assertEqual(run("typescript", src, decl("C", 5, lead=2, raw=(1, 1)))["C"], ((1, 1), "agree"))

    def test_r5_body_of_a_typedef_is_not_the_prefix(self):
        src = "/** Doc for foo_t. */\ntypedef struct {\n  int a;\n  /* the b */\n  int b;\n} foo_t;\n"
        self.assertEqual(run("c", src, decl("foo_t", 6, lead=2, col=3, raw=(1, 1)))["foo_t"], ((1, 1), "agree"))
        src = "/* d */\ntypedef enum {\n  // the a\n  A,\n  B\n} e_t;\n"
        self.assertEqual(run("c", src, decl("e_t", 6, lead=2, col=3))["e_t"], ((1, 1), "native-none"))

    def test_r5_argument_list_of_a_decorator_is_not_the_prefix(self):
        src = "/** a */\n@Component({\n  /** prop doc */\n  selector: 'x'\n})\nclass C {}\n"
        self.assertEqual(run("typescript", src, decl("C", 6, lead=2, raw=(1, 1)))["C"], ((1, 1), "agree"))
        src = "/** a */\n@A(\"x\")\n/** b */\nclass C {}\n"
        self.assertEqual(run("typescript", src, decl("C", 4, lead=2, raw=(3, 3)))["C"], ((0, 0), "comment-inside-prefix"))

    def test_r5_comment_after_the_body_before_the_name_counts(self):
        src = "/** a */\ntypedef struct {\n  int a;\n}\n/* n */\nfoo_t;\n"
        self.assertEqual(run("c", src, decl("foo_t", 6, lead=2, raw=(1, 1)))["foo_t"], ((0, 0), "comment-inside-prefix"))

    def test_r6_one_block_one_declaration(self):
        src = "/** a */\nint x, y;\n"
        got = run("java", src, decl("x", 2, col=5, lead_col=1, raw=(1, 1)), decl("y", 2, col=8, lead_col=1, raw=(1, 1)))
        self.assertEqual(got["x"], ((1, 1), "agree"))
        self.assertEqual(got["y"], ((0, 0), "block-bound-to-earlier-declaration"))
        src = "// a\nint f() {} int g() {}\n"
        got = run("c", src, decl("g", 2, col=16, lead_col=12), decl("f", 2, col=5, lead_col=1, raw=(1, 1)))
        self.assertEqual(got["f"], ((1, 1), "agree"))
        self.assertEqual(got["g"], ((0, 0), "agree-none"))

    def test_python_docstring_passes_through(self):
        got = run("python", "def f():\n    '''d'''\n", dict(decl("f", 1), doc_line=2, doc_end_line=2))
        self.assertEqual(got["f"], ((2, 2), "agree"))
        self.assertEqual(run("python", "def f():\n    pass\n", decl("f", 1))["f"], ((0, 0), "agree-none"))

    def test_shapes_raw_versus_rule(self):
        src = "/* a */\nint f();\n"
        self.assertEqual(run("c", src, decl("f", 2, raw=(-1, -1)))["f"], ((1, 1), "native-position-unknown"))
        src = "// a\n// b\nint f();\n"
        self.assertEqual(run("c", src, decl("f", 3, raw=(2, 2)))["f"], ((1, 2), "rule-run-extends-above-native"))
        src = "/// a\nfn g() {} /// t\n/// b\nfn f() {}\n"
        self.assertEqual(run("rust", src, decl("f", 4, raw=(2, 3)))["f"], ((3, 3), "run-extent-differs"))
        src = "/** a */\n/* b */\nint f() {}\n"
        self.assertEqual(run("java", src, decl("f", 3, raw=(2, 2)))["f"], ((0, 0), "not-doc-form"))
        src = "/** a */\n/** b */\nfunction f() {}\n"
        self.assertEqual(run("javascript", src, decl("f", 3, raw=(2, 2)))["f"], ((1, 2), "rule-run-extends-above-native"))
        src = "/** a */\nint x = 1; // t\n"
        self.assertEqual(run("java", src, dict(decl("x", 2), other_comment_line=2))["x"],
                         ((1, 1), "native-took-trailing-comment"))
        src = "/* a */\nint x; /* t */\n"
        self.assertEqual(run("c", src, decl("x", 2, raw=(2, 2)))["x"], ((1, 1), "native-took-trailing-comment"))


class LexTest(unittest.TestCase):
    def test_block_then_line_comment_on_one_line_is_own_line(self):
        src = "/* a */ // b\nint g(void);\n"
        self.assertEqual(run("c", src, decl("g", 2))["g"], ((1, 1), "native-none"))
        src = "/** a */ // b\nint g;\n"
        self.assertEqual(run("java", src, decl("g", 2))["g"], ((0, 0), "agree-none"))
        src = "// x\n/** a */ /* b */ // c\nint g;\n"
        self.assertEqual(run("c", src, decl("g", 3))["g"], ((1, 2), "native-none"))
        src = "int a; /* a */ // b\nint g;\n"
        self.assertEqual(run("c", src, decl("g", 2))["g"], ((0, 0), "agree-none"))

    def test_slash_star_inside_a_line_comment_is_not_an_opener(self):
        src = "// see /* x\n/* doc\n */\nint f;\n"
        self.assertEqual(run("c", src, decl("f", 4, raw=(2, 3)))["f"], ((1, 3), "rule-run-extends-above-native"))
        lines = split_lines(b"// see /* x\n/* doc\n */\n")
        self.assertEqual(block_open(lines, 3, lines[2].find("*/")), (2, 0))
        self.assertEqual(units_above(lines, 3)[0], [(2, 3, "/* doc", True), (1, 1, "// see /* x", True)])

    def test_block_open(self):
        lines = split_lines(b"x\n/* a\n /* b\n c */\n")
        self.assertEqual(block_open(lines, 4, lines[3].find("*/")), (2, 0))
        lines = split_lines(b"/* a */ /* b */\n")
        self.assertEqual(block_open(lines, 1, lines[0].rfind("*/")), (1, 8))
        lines = split_lines(b"/**/\n")
        self.assertEqual(block_open(lines, 1, 2), (1, 0))

    def test_units_stop_reasons(self):
        lines = split_lines(b"#include <x>\n// a\r\n")
        units, stop = units_above(lines, 2)
        self.assertEqual((len(units), stop), (1, "directive"))
        units, stop = units_above(split_lines(b"#[attr]\n/// a\n"), 2)
        self.assertEqual((len(units), stop), (1, "code"))
        self.assertEqual(units_above(split_lines(b"\n// a\n"), 2)[1], "blank")
        self.assertEqual(units_above(split_lines(b"// a\n"), 1)[1], "top")


if __name__ == "__main__":
    unittest.main()
