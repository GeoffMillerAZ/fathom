import unittest

from presence import check_ref, miss_reason, parser, source_exceptions, tokens, typedef_names


class PresenceTest(unittest.TestCase):
    def test_controls(self):
        src = b'function f() {\n  target();\n  other();\n  targetLong();\n  // target();\n  "target";\n}\n'
        rows = tokens(src, "javascript", ".js")
        for label, line in [("shifted", 3), ("substring", 4), ("comment", 5), ("string", 6),
                            ("absent", None), ("out of range", 9)]:
            with self.subTest(label=label):
                self.assertIsNotNone(miss_reason({"to": "target"}, line, rows, 8, "javascript"))
        self.assertIsNone(miss_reason({"to": "target"}, 2, rows, 8, "javascript"))

    def test_written_string_member(self):
        view = tokens(b'obj["a.b"]();\nconst s = "a.b";\nobj["a.b.long"]();', "javascript", ".js")
        ref = {"to": 'obj["a.b"]'}
        self.assertIsNone(miss_reason(ref, 1, view, 3, "javascript"))
        for line in (2, 3):
            self.assertIsNotNone(miss_reason(ref, line, view, 3, "javascript"))

    def test_cpp_initializer_and_malformed_capture(self):
        view = tokens(b"auto f() { return Box{}.get(); }", "cpp", ".cpp")
        self.assertIsNone(miss_reason({"to": "Box{}.get"}, 1, view, 1, "cpp"))
        self.assertIsNotNone(miss_reason({"to": "bad;declaration{}.get"}, 1, view, 1, "cpp"))

    def test_recovered_constructor_requires_written_site(self):
        src = b'condition ? new\n  Widget!() : other();\n// new Widget!();\nnew WidgetLong!();'
        view = tokens(src, "typescript", ".ts")
        ref = {"to": "newWidget"}
        self.assertIsNone(miss_reason(ref, 2, view, 4, "typescript"))
        for line in (1, 3, 4):
            self.assertIsNotNone(miss_reason(ref, line, view, 4, "typescript"))

    def classified(self, dialect, suffix, src, target, old_line, final_line, final_lines):
        tree = parser(dialect, suffix).parse(src)
        view = tokens(src, dialect, suffix, root=tree.root_node)
        ref = {"to": target, "line": final_line}
        if final_lines is not None:
            ref["lines"] = final_lines
        return check_ref({"lines": [old_line]}, ref, view, source_exceptions(tree.root_node, dialect),
                         1 + src.count(b"\n"), dialect)

    def test_unnamed_requires_outer_invocation(self):
        for dialect, suffix, src, target, construct in (
            ("c", ".c", b"void f() {\n factory()\n  ();\n nearby();\n}", "factory()", "returned callable"),
            ("javascript", ".js", b"function f() {\n (function(){ nearby(); /* ( */ })\n  ();\n}",
             "(function(){nearby();/*(*/})", "anonymous IIFE"),
        ):
            with self.subTest(construct=construct):
                evidence, reason = self.classified(dialect, suffix, src, target, 2, 3, [3])
                self.assertIsNone(reason)
                self.assertEqual([(s["kind"], s["construct"]) for s in evidence], [("unnamed", construct)])
                for line, lines in ((2, [2]), (0, None), (4, [4])):
                    self.assertIsNotNone(self.classified(dialect, suffix, src, target, 2, line, lines)[1])

    def test_typedef_disambiguates_an_original_written_declarator(self):
        src = b"typedef void *Type;\nvoid f() {\n Type (\n  *pointer)\n  (Type);\n return factory(*input)\n  (arg);\n}"
        root = parser("c", ".c").parse(src).root_node
        sites = source_exceptions(root, "c", typedef_names(root))
        self.assertEqual(sites["Type (\n  *pointer)", 3][0][:3], ("named", "function-pointer declarator", 4))
        self.assertEqual(sites["factory(*input)", 6][0][:3], ("unnamed", "returned callable", 7))

    def test_only_malformed_missing_member_can_omit_lines(self):
        src = b"void f() {\n v.*(member);\n v.real();\n}"
        evidence, reason = self.classified("cpp", ".cpp", src, "v.", 2, 0, None)
        self.assertIsNone(reason)
        self.assertEqual([s["kind"] for s in evidence], ["no_line"])
        self.assertIsNotNone(self.classified("cpp", ".cpp", src, "v.", 2, 3, [3])[1])
        self.assertIsNotNone(self.classified("cpp", ".cpp", src, "v.real", 3, 0, None)[1])
        self.assertIsNone(self.classified("cpp", ".cpp", src, "v.real", 3, 3, [3])[1])


if __name__ == "__main__":
    unittest.main()
