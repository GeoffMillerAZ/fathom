"""Fixtures for the LX-74h native enclosing-chain rule.

The rule reads the LX-74b independent lexer's tokens only. A chain is the
tuple of construct frames that enclose a field's label, outermost first.
Each frame is (labels, kind, ops): the number of field labels written
before the frame on the path from the file level, the frame's kind, and
the `|` and `&` operators written at the frame's own bracket depth in the
item that holds it. A plain struct brace after a label, with no operator,
is direct struct membership and is not a frame, so `a: b: 1` and
`a: {b: 1}` give `b` the same empty chain.

Kinds: `{` reads `struct` (after a label), `if` or `for` (a comprehension
body), `let` (a let value), `embed` (a struct-level embedding),
`ellipsis` (a struct-level `...T`), `element` (inside a list) or
`operand` (inside parentheses). `[` reads `list`, `index` or `label` (a
pattern label). `(` reads `call`, `paren` or `label` (a parenthesized
label). An interpolation reads `interp`, or `label` when its string is a
field label.
"""
import unittest

from chain import analyze


def chain(src, label, nth=0):
    data = src.encode()
    at = -1
    for _ in range(nth + 1):
        at = data.index(label.encode(), at + 1)
    return analyze(data).chain(at)


class ChainRule(unittest.TestCase):
    def test_direct_struct_membership(self):
        self.assertEqual(chain("a: b: 1\n", "b"), ())
        self.assertEqual(chain("a: {b: 1}\n", "b"), ())
        self.assertEqual(chain("a: {\n\tb: {\n\t\tc: 1\n\t}\n}\n", "c"), ())
        self.assertEqual(chain("#D: x?: int\n", "x"), ())
        self.assertEqual(chain("X=a: {b: 1}\n", "b"), ())
        self.assertEqual(chain("a: 1\n", "a"), ())

    def test_list_element(self):
        self.assertEqual(chain("a: [{b: 1}]\n", "b"),
                         ((1, "list", ""), (1, "element", "")))
        src = "a: {\n\tb: 1 // c: 2\n\tc: [\n\t\t{d: 1},\n\t]\n}\n"
        self.assertEqual(chain(src, "d"), ((2, "list", ""), (2, "element", "")))
        self.assertEqual(chain("a: [...{b: int}]\n", "b"),
                         ((1, "list", ""), (1, "element", "")))

    def test_comprehension_bodies(self):
        self.assertEqual(chain("if c { x: 1 }\n", "x"), ((0, "if", ""),))
        self.assertEqual(chain("for k, v in s { x: v }\n", "x"), ((0, "for", ""),))
        self.assertEqual(chain("for x in y\nif x > 0 {\n\tz: 1\n}\n", "z"),
                         ((0, "for", ""),))
        self.assertEqual(chain("s: {\n\tif a { x: 1 }\n}\n", "x"), ((1, "if", ""),))
        self.assertEqual(chain("s: {\n\tfor k, v in t {\n\t\t(k): v\n\t\tn: 1\n\t}\n}\n", "n:"),
                         ((1, "for", ""),))

    def test_list_comprehension_clause(self):
        self.assertEqual(chain("a: [for x in y {b: x}]\n", "b"),
                         ((1, "list", ""), (1, "for", "")))
        self.assertEqual(chain("a: [for k, v in y if v {b: v}]\n", "b"),
                         ((1, "list", ""), (1, "for", "")))
        self.assertEqual(chain("a: [if c {b: 1}]\n", "b"),
                         ((1, "list", ""), (1, "if", "")))
        self.assertNotEqual(chain("a: [for x in y {b: x}]\n", "b"), chain("a: [{b: x}]\n", "b"))
        self.assertEqual(chain("a: [{b: 1}, for x in y {b: x}]\n", "b", 1),
                         ((1, "list", ""), (1, "for", "")))

    def test_let_and_embedding(self):
        self.assertEqual(chain("let L = {x: 1}\n", "x"), ((0, "let", ""),))
        self.assertEqual(chain("let L = 1\nx: {y: L}\n", "y"), ())
        self.assertEqual(chain("{x: 1}\n", "x"), ((0, "embed", ""),))
        self.assertEqual(chain("{x: 1} & {y: 2}\n", "x"), ((0, "embed", "&"),))
        self.assertEqual(chain("a: {\n\t#B\n\t{c: 1}\n}\n", "c"), ((1, "embed", ""),))

    def test_operands(self):
        self.assertEqual(chain("a: {x: 1} | {x: 2}\n", "x"), ((1, "struct", "|"),))
        self.assertEqual(chain("a: {x: 1} | {x: 2}\n", "x", 1), ((1, "struct", "|"),))
        self.assertEqual(chain("a: #X & {x: 1}\n", "x"), ((1, "struct", "&"),))
        self.assertEqual(chain("a: *{x: 1} | {}\n", "x"), ((1, "struct", "|"),))
        self.assertEqual(chain("a: {x: 1} & {y: 2} | {z: 3}\n", "y"), ((1, "struct", "&|"),))
        self.assertEqual(chain("a: {x: 1 | 2}\n", "x"), ())
        self.assertEqual(chain("a: b: {x: 1} | {x: 2}\n", "x"), ((2, "struct", "|"),))

    def test_parentheses_and_calls(self):
        self.assertEqual(chain("a: close({b: 1})\n", "b"),
                         ((1, "call", ""), (1, "operand", "")))
        self.assertEqual(chain("a: (b & {c: 1})\n", "c"),
                         ((1, "paren", ""), (1, "operand", "&")))
        self.assertEqual(chain("a: x[{c: 1}.c]\n", "c:"),
                         ((1, "index", ""), (1, "element", "")))

    def test_struct_level_ellipsis_and_label_expressions(self):
        self.assertEqual(chain("a: {...{b: int}}\n", "b"), ((1, "ellipsis", ""),))
        self.assertEqual(chain("[{b: int}]: _\n", "b"), ((0, "label", ""), (0, "element", "")))
        self.assertEqual(chain("({b: \"k\"}.b): 1\n", "b:"), ((0, "label", ""), (0, "operand", "")))
        self.assertEqual(chain("\"\\({a: 1}.a)\": 2\n", "a:"),
                         ((0, "label", ""), (0, "operand", "")))
        self.assertEqual(chain("x: \"\\({a: 1}.a)\"\n", "a:"),
                         ((1, "interp", ""), (1, "operand", "")))
        self.assertEqual(chain("[string]: {x: 1}\n", "x"), ())

    def test_k14_fields(self):
        self.assertEqual(analyze(b"a: {b: int}\n").k14(), [])
        self.assertEqual(len(analyze(b"a: {...{b: int}}\n").k14()), 1)
        self.assertEqual(len(analyze(b"[{b: int}]: _\n").k14()), 1)
        self.assertEqual(len(analyze(b"({b: \"k\"}.b): 1\n").k14()), 1)
        self.assertEqual(analyze(b"a: [...{b: int}]\n").k14(), [])
        self.assertEqual(analyze(b"#A: {...}\n#B: [...#A]\n").k14(), [])
        self.assertEqual(len(analyze(b"a: {...{b: {c: 1}}}\n").k14()), 2)
        self.assertEqual(len(analyze(b"a: {...close({b: int})}\n").k14()), 1)
        self.assertEqual(len(analyze(b"a: {...[{b: int}]}\n").k14()), 1)
        self.assertEqual(len(analyze(b"a: {...#A & {b: int}}\n").k14()), 1)
        self.assertEqual(analyze(b"a: [...close({b: int})]\n").k14(), [])

    def test_labels(self):
        got = analyze(b"package p\nimport \"list\"\na: b?: 1\nX=c: [{d!: 2}]\nlet e = {f: 1}\nfor k, v in a {g: 1}\n").labels()
        data = b"package p\nimport \"list\"\na: b?: 1\nX=c: [{d!: 2}]\nlet e = {f: 1}\nfor k, v in a {g: 1}\n"
        self.assertEqual([data[at:at + 1] for at in got], [b"a", b"b", b"c", b"d", b"f", b"g"])

    def test_top_level_constructs(self):
        self.assertEqual(analyze(b"package p\nimport \"x\"\na: 1\n").top_level(), set())
        self.assertEqual(analyze(b"package p\nif true { x: 1 }\n").top_level(), {"comprehension"})
        self.assertEqual(analyze(b"package p, if false { x: 1 }\n").top_level(), {"comprehension"})
        self.assertEqual(analyze(b"let x = 1\na: x\n").top_level(), {"let"})
        self.assertEqual(analyze(b"@if(x)\npackage p\na: 1\n").top_level(), {"attribute"})
        self.assertEqual(analyze(b"a: 1 @tag(x)\n").top_level(), set())
        self.assertEqual(analyze(b"#A\na: 1\n").top_level(), {"embedding"})
        self.assertEqual(analyze(b"{a: 1}\n").top_level(), {"embedding"})
        self.assertEqual(analyze(b"[string]: int\n").top_level(), set())


if __name__ == "__main__":
    unittest.main()
