"""Fixtures for the LX-74v count (V-W0 to V-W6): the native step facts,
the token rule for `placed`, the rules V-Q1 to V-Q5 and the legacy switch.

The step-fact and `placed` fixtures read tokens only. The revision
fixtures need the digest-bound runtime: LX74H_RUNTIME names a directory
holding cue-v0.16.1 and native-lsp (runtime-artifacts.sha256 in
lx74b-holdout). They are skipped without it.
"""
import os
from pathlib import Path
import sys
import tempfile
import unittest

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "lx74h-count"))
sys.path.insert(0, str(HERE.parent / "lx74v-sizing"))

import w  # noqa: E402
import count  # noqa: E402
import rules  # noqa: E402
import test_rules  # noqa: E402
import v  # noqa: E402

RUNTIME = os.environ.get("LX74H_RUNTIME")


def placed(src):
    return [f.placed for f in w.list_facts(src)]


def cause(src, n=0):
    return w.list_facts(src)[n].cause


def sides(before, after, path="p/x.cue"):
    raws = (before.encode(), after.encode())
    natives = count.Natives(test_rules.receipts([(path, r) for r in raws if r]),
                            str(Path(RUNTIME).resolve() / "cue-v0.16.1"))
    return tuple(natives.side(path, r) for r in raws)


def read(before, after, cfg=None):
    b, a = sides(before, after)
    return w.Eval(w.Rev(b, a), cfg or w.FINAL)


def entries(ev):
    return [e for e in ev.entries() if e[0] != "equal"]


def legacy_sizing(before, after, withhold=True):
    """The sizing's answered endpoints with equal pairs, as v.py counts them."""
    b, a = sides(before, after)
    result = rules.compare(b, a)
    r = v.revision(b, a, result)
    m = "static equal-count" if withhold else "equal-count"
    return (len(result["answered_eq"]) + v.answered(r.admitted[f"{m}, Q4 kept"])[0]
            + v.answered(r.admitted[f"under: {m}, Q4 kept"])[0])


class StepFacts(unittest.TestCase):
    def test_depth_is_a_label_count(self):
        self.assertEqual([f.depth for f in w.list_facts("l: [{a: 1}]\n")], [1])
        self.assertEqual([f.depth for f in w.list_facts("a: b: [{x: 1}]\n")], [2])
        self.assertEqual([f.depth for f in w.list_facts('"a.b": [{x: 1}]\n')], [1])
        self.assertEqual([f.depth for f in w.list_facts("a: {b: [{x: [1]}]}\n")], [2, 3])

    def test_items_and_index_count_every_written_item(self):
        f = w.list_facts("l: [1, {a: 1}, {a: 2},]\n")[0]
        self.assertEqual(f.items, 3)
        self.assertEqual(f.index, {0: 0, 1: 1, 2: 2})
        f = w.list_facts("l: [\n\t{a: 1}, // c\n\t{a: 2},\n]\n")[0]
        self.assertEqual(f.items, 2)

    def test_a_comprehension_and_an_ellipsis_are_one_item(self):
        f = w.list_facts("l: [for x in y {a: x}, {a: 1}, ...{a: int}]\n")[0]
        self.assertEqual((f.items, f.dynamic, f.dynamic_legacy), (3, True, True))
        f = w.list_facts("l: [if c {a: 1}]\n")[0]
        self.assertEqual((f.items, f.dynamic), (1, True))
        f = w.list_facts("l: [{a: 1}, ...]\n")[0]
        self.assertEqual((f.items, f.dynamic), (2, True))
        f = w.list_facts("l: [{for: 1}, {if: 2}]\n")[0]
        self.assertEqual((f.items, f.dynamic), (2, False))

    def test_try_is_dynamic_but_not_legacy_dynamic(self):
        f = w.list_facts("l: [try {a: 1}, {a: 2}]\n")[0]
        self.assertEqual((f.items, f.dynamic, f.dynamic_legacy), (2, True, False))

    def test_an_empty_item_differs_from_the_separator_counter(self):
        # A written comma after an inserted one (I5): the separator counter
        # counts the empty item, `index` does not.
        f = w.list_facts("l: [{a: 1} // c\n, {a: 2}]\n")[0]
        self.assertEqual((f.items, f.index, f.empty_inside), (2, {0: 0, 2: 1}, True))

    def test_nested(self):
        self.assertEqual([f.nested for f in w.list_facts("m: [[{n: 1}], {x: [1]}]\n")], [False, True, False])


class Placed(unittest.TestCase):
    """The reading's table, one row per test line."""

    def test_field_values(self):
        self.assertEqual(placed("l: [{a: 1}]\n"), [True])
        self.assertEqual(placed("a: b: [{x: 1}]\n"), [True])
        self.assertEqual(placed("X=l: [{a: 1}]\n"), [True])
        self.assertEqual(placed("l?: [{a: 1}] @go(L)\n"), [True])
        self.assertEqual(placed('"l-x": [{a: 1}]\n'), [True])
        self.assertEqual(placed("#L: [{a: 1}]\n"), [True])
        self.assertEqual(placed("l!: [{a: 1}]\n"), [True])

    def test_directly_nested_lists(self):
        self.assertEqual(placed("m: [[{n: 1}], [{n: 2}]]\n"), [True, True, True])
        self.assertEqual(placed("m: [[{n: 1}] + [{n: 2}]]\n"), [True, False, False])
        self.assertEqual(w.list_facts("m: [[{n: 1}] + [{n: 2}]]\n")[1].category, "directly nested lists")
        # An unplaced outer list unplaces every list nested in it.
        self.assertEqual(placed("m: X=[[{n: 1}]]\n"), [False, False])
        self.assertEqual(w.list_facts("m: X=[[{n: 1}]]\n")[1].category, "aliases")

    def test_not_bare(self):
        self.assertEqual(placed("l: X=[{a: 1}]\n"), [False])
        self.assertEqual(w.list_facts("l: X=[{a: 1}]\n")[0].category, "aliases")
        self.assertEqual(placed("l: ([{a: 1}])\n"), [False])
        self.assertEqual(w.list_facts("l: ([{a: 1}])\n")[0].category, "parentheses")
        self.assertEqual(placed("l: {[{a: 1}]}\n"), [False])
        self.assertEqual(placed("[{a: 1}]\n"), [False])
        self.assertEqual(placed("l: [{a: 1}] + [{a: 2}]\n"), [False, False])
        self.assertTrue(cause("l: [{a: 1}] + [{a: 2}]\n", 0).startswith("A4"))
        self.assertTrue(cause("l: [{a: 1}] + [{a: 2}]\n", 1).startswith("A2"))
        self.assertEqual(placed("l: #L & [{a: 1}]\n"), [False])
        self.assertEqual(placed("l: *[{a: 1}] | []\n"), [False, False])
        self.assertEqual(placed("l: [{a: 1}][0]\n"), [False])
        self.assertTrue(cause("l: [{a: 1}][0]\n").startswith("A4"))

    def test_constructs_of_the_attribution(self):
        def cat(src, n=0):
            return w.list_facts(src)[n].category
        self.assertEqual(cat("let y = [{a: 1}]\n"), "comprehension clauses and let values")
        self.assertEqual(cat("for x in [{a: 1}] {}\n"), "comprehension clauses and let values")
        self.assertEqual(cat("l: X=[{a: 1}]\n"), "aliases")
        self.assertEqual(cat("Y=l: X=[{a: 1}]\n"), "aliases")
        self.assertEqual(cat("l: [{a: 1}] + [{a: 2}]\n", 1), "operands of an operator")
        self.assertEqual(cat("l: *[{a: 1}] | []\n"), "operands of an operator")
        self.assertEqual(cat("l: {[{a: 1}]}\n"), "embeddings and the file level")
        self.assertEqual(cat("x: f([{a: 1}])\n"), "calls")
        self.assertEqual(cat("l: [{a: 1}][0]\n"), "index, slice or selector operands")
        self.assertEqual(cat("[string]: [{a: 1}]\n"), "labels that are not static")
        self.assertEqual(cat('x: "\\([{a: 1}][0].a)"\n'), "interpolations")

    def test_labels_that_are_not_static(self):
        self.assertEqual(placed("[string]: [{a: 1}]\n"), [False])
        self.assertEqual(placed("(k): [{a: 1}]\n"), [False])
        self.assertEqual(placed('"\\(k)": [{a: 1}]\n'), [False])
        for src in ("[string]: [{a: 1}]\n", "(k): [{a: 1}]\n", '"\\(k)": [{a: 1}]\n'):
            self.assertTrue(cause(src).startswith("A3"), src)
        # I7: a non-static label above the holder does not unplace a list.
        self.assertEqual(placed("[string]: {l: [{a: 1}]}\n"), [True])

    def test_constructs_between_the_field_and_the_file_level(self):
        self.assertEqual(placed("a: {for x in s {l: [{b: 1}]}}\n"), [False])
        self.assertEqual(w.list_facts("a: {for x in s {l: [{b: 1}]}}\n")[0].category, "struct comprehensions")
        self.assertEqual(placed("a: [for x in s {l: [{b: 1}]}]\n"), [True, False])
        self.assertTrue(w.list_facts("a: [for x in s {l: [{b: 1}]}]\n")[0].dynamic)
        self.assertEqual(placed("a: {if c {l: [{b: 1}]}}\n"), [False])
        self.assertTrue(cause("a: {if c {l: [{b: 1}]}}\n").startswith("C1"))
        self.assertEqual(placed("let y = {l: [{b: 1}]}\n"), [False])
        self.assertTrue(cause("let y = {l: [{b: 1}]}\n").startswith("C2"))
        self.assertEqual(placed("x: f({l: [{b: 1}]})\n"), [False])
        self.assertTrue(cause("x: f({l: [{b: 1}]})\n").startswith("C3"))
        self.assertEqual(placed('x: "\\({l: [{b: 1}]})"\n'), [False])
        self.assertTrue(cause('x: "\\({l: [{b: 1}]})"\n').startswith("C4"))
        self.assertEqual(placed("for x in [{l: [{b: 1}]}] {}\n"), [False, False])
        self.assertTrue(cause("for x in [{l: [{b: 1}]}] {}\n", 1).startswith("C5"))
        self.assertEqual(placed("x: {l: [{b: 1}]}.l\n"), [False])
        self.assertTrue(cause("x: {l: [{b: 1}]}.l\n").startswith("C6"))
        self.assertEqual(placed("x: (#A & {l: [{b: 1}]}).out\n"), [False])
        self.assertTrue(cause("x: (#A & {l: [{b: 1}]}).out\n").startswith("C6"))
        # C3 on a callee: a struct directly followed by `(`.
        self.assertEqual(placed("x: {l: [{b: 1}]}(1)\n"), [False])
        self.assertEqual(cause("x: {l: [{b: 1}]}(1)\n"), "C3 a call (callee)")
        self.assertEqual(placed("x: [{l: [{b: 1}]}][0]\n"), [False, False])
        self.assertTrue(cause("x: [{l: [{b: 1}]}][0]\n", 1).startswith("C6"))
        self.assertEqual(placed("x: {l: [{b: 1}]} & #X\n"), [True])
        self.assertEqual(placed("x: [{l: [{b: 1}]}] + y\n"), [False, True])
        self.assertEqual(placed("a: [{b: 1}, ...{b: int}]\n"), [True])

    def test_try(self):
        # I6: `try` is a clause keyword for C5.
        self.assertEqual(placed("s: {try {l: [{b: 1}]}}\n"), [False])
        self.assertTrue(cause("s: {try {l: [{b: 1}]}}\n").startswith("C5"))
        self.assertEqual(placed("s: {try v = y.z {l: [{b: v}]}}\n"), [False])
        self.assertEqual(placed("s: {try: {l: [{b: 1}]}}\n"), [True])

    def test_index_brackets_are_counted_apart(self):
        # I8: a list inside index brackets is not placed, and is reported.
        f = w.list_facts("x: y[[{a: 1}][0].a]\n")
        self.assertEqual(([g.placed for g in f], [g.in_index for g in f]), ([False], [True]))


@unittest.skipUnless(RUNTIME, "LX74H_RUNTIME not set")
class Rules(unittest.TestCase):
    def test_draft_one_shape_change(self):
        # The case that broke draft 1: `a.b.c` changes shape, so V-Q1(d)
        # fails and it reads unknown-occurrence. `a.b` reads changed twice.
        ev = read("package p\na: [{b: {c: 1}}, {b: {c: 2}}]\n", "package p\na: [{b: [{c: 1}]}, {b: [{c: 2}]}]\n")
        self.assertEqual(entries(ev), [("changed", "a", ""), ("changed", "a.b", "1:0"), ("changed", "a.b", "1:1")])
        self.assertEqual(ev.reason(0, "a.b.c"), "V-Q1(d) shape")
        # The sizing's rules state the false `removed` the review found.
        ev = read("package p\na: [{b: {c: 1}}, {b: {c: 2}}]\n", "package p\na: [{b: [{c: 1}]}, {b: [{c: 2}]}]\n",
                  w.LEGACY)
        self.assertIn(("removed", "a.b.c", "1:0"), entries(ev))

    def test_holder_written_twice(self):
        ev = read("package p\nl: [{a: 1}, {x: 0}]\nl: [{x: 0}, {x: 0}]\n", "package p\nl: [{a: 1}, {a: 2}]\n")
        self.assertEqual([e for e in ev.entries() if e[1] == "l.a"], [])
        # V-Q3 refuses it, not V-Q4 behind it: the reason isolates the rule.
        self.assertEqual(ev.reason(0, "l.a"), "V-Q3 list not known: holder or label chain written twice")
        self.assertEqual(ev.reason(1, "l.a"),
                         "V-Q3 list not known: holder or label chain written twice (other side)")

    def test_label_chain_written_twice(self):
        # The holder `s.l` is written once, its ancestor `s` twice.
        ev = read("package p\ns: {l: [{a: 1}, {a: 2}]}\ns: {x: 1}\n", "package p\ns: {l: [{a: 1}, {a: 3}]}\ns: {x: 1}\n")
        self.assertEqual([e for e in ev.entries() if e[1] == "s.l.a"], [])
        self.assertEqual(ev.reason(0, "s.l.a"), "V-Q3 list not known: holder or label chain written twice")

    def test_key_repeated_on_its_own_side(self):
        # V-Q2: `l.a` at 1:0 is counted twice before, so it states nothing,
        # not `removed l.a 1:0` twice.
        ev = read("package p\nl: [{a: 1, a: 1}, {a: 2}]\n", "package p\nl: [{b: 1}, {a: 2}]\n")
        self.assertEqual(entries(ev), [("added", "l.b", ""), ("changed", "l", "")])
        self.assertEqual(ev.reason(0, "l.a"), "V-Q2 key repeated")

    def test_list_named_by_the_steps_above_it(self):
        # The inner list at 1:1 differs in items. Named without the outer
        # step, it would take the list at 1:0 and state a false `added`.
        ev = read("package p\nm: [[{n: 1}], [{n: 2}]]\n", "package p\nm: [[{n: 1}], [{n: 2}, {n: 3}]]\n")
        self.assertEqual(entries(ev), [("changed", "m", "")])
        self.assertEqual([ev.status(1, o) for o in ev.rev.by_name[1]["m.n"]],
                         ["", "V-Q3 items differ", "V-Q3 items differ"])

    def test_list_with_no_field_on_the_other_side(self):
        ev = read("package p\nl: [{a: 1}, {a: 2}]\n", "package p\nl: [1, 2]\n")
        self.assertEqual(entries(ev), [("changed", "l", "")])
        self.assertEqual(ev.reason(0, "l.a"), "V-Q3 list not known: no field of that side in it (other side)")

    def test_two_literals_under_one_holder_on_the_other_side(self):
        # After writes two lists under `l`, one of them with the same item
        # count: the list at that position is not written once.
        ev = read("package p\nl: [{a: 1}, {a: 2}]\n", "package p\nl: [{b: 1}, {b: 2}] + [{b: 3}]\n")
        self.assertEqual([e for e in ev.entries() if e[1] == "l.a"], [])
        self.assertEqual(ev.reason(0, "l.a"), "V-Q3 list not known: literals disagree (other side)")

    def test_parent_key_counted_twice(self):
        ev = read("package p\na: {x: 1}\na: {y: 2}\n", "package p\na: {x: 1}\na: {y: 3}\n")
        self.assertEqual(entries(ev), [])
        self.assertEqual(ev.reason(0, "a.y"), "V-Q4 parent key counted twice")

    def test_list_path_condition(self):
        # The language server names `c` inside a slice's brackets `a.c`, one
        # label under `a`, but its list sits at depth 2 (the slice's `:`),
        # not at `a`'s label count 1.
        ev = read("package p\na: y[1:[{c: 1}][0].c]\n", "package p\na: y[1:[{c: 2}][0].c]\n")
        self.assertEqual(entries(ev), [("changed", "a", "")])
        self.assertEqual(ev.reason(0, "a.c"), "V-Q4 list path condition")

    def test_swap_reads_changed_at_both_positions(self):
        ev = read("package p\nl: [{a: 1}, {a: 2}]\n", "package p\nl: [{a: 2}, {a: 1}]\n")
        self.assertEqual(entries(ev), [("changed", "l", ""), ("changed", "l.a", "1:0"), ("changed", "l.a", "1:1")])

    def test_index_counts_every_item(self):
        ev = read("package p\nl: [1, {a: 1}, {a: 2}]\n", "package p\nl: [{a: 1}, {a: 2}, 1]\n")
        self.assertEqual(entries(ev), [("added", "l.a", "1:0"), ("changed", "l", ""), ("changed", "l.a", "1:1"),
                                       ("removed", "l.a", "1:2")])

    def test_trailing_comma_adds_no_item(self):
        ev = read("package p\nl: [{a: 1}, {a: 2},]\n", "package p\nl: [{a: 1}, {a: 3}]\n")
        self.assertEqual(entries(ev), [("changed", "l", ""), ("changed", "l.a", "1:1")])

    def test_unequal_items_dynamic_and_unplaced_lists_state_nothing(self):
        for before, after in (("l: [{a: 1}, {a: 2}]", "l: [{a: 0}, {a: 1}, {a: 2}]"),
                              ("l: [{a: 1}, {a: 2}, ...]", "l: [{a: 1}, {a: 3}, ...]"),
                              ("l: X=[{a: 1}, {a: 2}]", "l: X=[{a: 1}, {a: 3}]"),
                              ("l: [{a: 1}, {a: 2}] + []", "l: [{a: 1}, {a: 3}] + []"),
                              ("l: ([{a: 1}, {a: 2}])", "l: ([{a: 1}, {a: 3}])")):
            ev = read(f"package p\n{before}\n", f"package p\n{after}\n")
            self.assertEqual([e for e in ev.entries() if e[1] == "l.a"], [], before)

    def test_quoted_label_never_equals_an_element(self):
        ev = read('package p\n"l[0]": {a: 1}\nl: [{a: 1}, {a: 2}]\n', 'package p\n"l[0]": {a: 2}\nl: [{a: 1}, {a: 3}]\n')
        self.assertEqual(entries(ev), [("changed", "l", ""), ("changed", "l.a", "1:1"), ("changed", "l[0]", ""),
                                       ("changed", "l[0].a", "")])

    def test_equal_index_at_a_different_depth(self):
        # `1:0` before, `2:0` after: V-Q1(d) refuses the name as a whole,
        # unknown-occurrence on both sides.
        ev = read('package p\n"x.y": [{a: 1}, {a: 2}]\n', "package p\nx: y: [{a: 1}, {a: 2}]\n")
        self.assertEqual([e for e in ev.entries() if e[1] == "x.y.a"], [])
        self.assertEqual((ev.reason(0, "x.y.a"), ev.reason(1, "x.y.a")), (w.FAIL_D, w.FAIL_D))

    def test_placed_is_read_on_every_step(self):
        # K701: the inner list is placed, the outer one is an operand of `+`.
        # V-Q1(c) reads every step, not the innermost alone.
        ev = read("package p\nx: [{l: [{b: 1}, {b: 2}]}] + y\n", "package p\nx: [{l: [{b: 1}, {b: 3}]}] + y\n")
        self.assertEqual([e for e in ev.entries() if e[1] == "x.l.b"], [])
        for s in (0, 1):
            self.assertEqual(ev.reason(s, "x.l.b"), "V-Q1(c) unplaced: operands of an operator", s)

    def test_placed_is_read_on_both_sides(self):
        # K702: the list is placed on one side only, either side.
        for before, after in (("l: [{a: 1}, {a: 2}]", "l: [{a: 1}, {a: 3}] + []"),
                              ("l: [{a: 1}, {a: 2}] + []", "l: [{a: 1}, {a: 3}]")):
            ev = read(f"package p\n{before}\n", f"package p\n{after}\n")
            self.assertEqual([e for e in ev.entries() if e[1] == "l.a"], [], before)
            for s in (0, 1):
                self.assertEqual(ev.reason(s, "l.a"), "V-Q1(c) unplaced: operands of an operator", (before, s))

    def test_dynamic_on_neither_side(self):
        # K703: the list is dynamic on one side only, either side. Read on
        # one side, the other states `added l.a 1:1` (or `removed`).
        for before, after in (("l: [{a: 1}, {x: 1}, ...]", "l: [{a: 1}, {a: 2}, {x: 1}]"),
                              ("l: [{a: 1}, {a: 2}, {x: 1}]", "l: [{a: 1}, {x: 1}, ...]")):
            ev = read(f"package p\n{before}\n", f"package p\n{after}\n")
            self.assertEqual([e for e in ev.entries() if e[1] == "l.a"], [], before)
            for s in (0, 1):
                self.assertEqual([ev.status(s, o) for o in ev.rev.by_name[s]["l.a"]],
                                 ["V-Q3 dynamic"] * len(ev.rev.by_name[s]["l.a"]), (before, s))

    def test_label_chain_past_the_holders_parent(self):
        # K705: `s`, two labels above the holder `s.t.l`, is written twice.
        # V-Q4 refuses `s.t.l.a` too, behind V-Q3. The reason isolates V-Q3.
        ev = read("package p\ns: {t: {l: [{a: 1}, {a: 2}]}}\ns: {x: 1}\n",
                  "package p\ns: {t: {l: [{a: 1}, {a: 3}]}}\ns: {x: 1}\n")
        self.assertEqual([e for e in ev.entries() if e[1] == "s.t.l.a"], [])
        self.assertEqual(ev.reason(0, "s.t.l.a"), "V-Q3 list not known: holder or label chain written twice")

    def test_a_repeat_inside_one_item_is_indexed(self):
        # K707: Q5's repeat of `l.a` sits in one item before. The sizing's
        # P5 calls its cause "chain reopened" and indexes nothing. V-Q1(a)
        # indexes it: key 1:0 is counted twice (V-Q2), 1:1 is `added`.
        ev = read("package p\nl: [{a: 1, a: 1}, {x: 1}]\n", "package p\nl: [{a: 1}, {a: 2}]\n")
        self.assertEqual(ev.rev.causes["l.a"], "chain reopened")
        self.assertEqual(entries(ev), [("added", "l.a", "1:1"), ("changed", "l", ""), ("removed", "l.x", "")])
        self.assertEqual([ev.status(1, o) for o in ev.rev.by_name[1]["l.a"]],
                         ["V-Q2 key repeated on the other side", ""])

    def test_each_half_of_v_q1_b(self):
        # K706. Another symbol of the name (an import), every field of it in
        # a list: V-Q1(b), not the file-level list's V-Q1(c).
        ev = read('package p\nimport "list"\n[{list: 1}, {list: 2}]\n', "package p\n[{list: 1}, {list: 3}]\n")
        self.assertEqual(entries(ev), [])
        self.assertEqual((ev.reason(0, "list"), ev.reason(1, "list")), (w.FAIL_B, w.FAIL_B))
        # A field of the name outside lists, no other symbol: V-Q1(b), not
        # the shape check behind it (V-W5 counts names that fail (d) alone).
        ev = read("package p\na: [{b: 1}, {b: 2}]\n", "package p\na: {b: 1}\n")
        self.assertEqual(entries(ev), [("changed", "a", "")])
        self.assertEqual((ev.reason(0, "a.b"), ev.reason(1, "a.b"), ev.gate["a.b"]), (w.FAIL_B, w.FAIL_B, w.FAIL_B))

    def test_children_of_an_indexed_parent_keep_their_names(self):
        ev = read("package p\nl: [{a: {x: 1}}, {a: {y: 2}}]\n", "package p\nl: [{a: {x: 1}}, {a: {y: 3}}]\n")
        self.assertEqual(entries(ev), [("changed", "l", ""), ("changed", "l.a", "1:1"), ("changed", "l.a.y", "")])
        self.assertIn(("equal", "l.a.x", ""), ev.entries())

    def test_nested_lists(self):
        ev = read("package p\nm: [[{n: 1}], [{n: 2}, {n: 3}]]\n", "package p\nm: [[{n: 1}], [{n: 2}, {n: 4}]]\n")
        self.assertEqual(entries(ev), [("changed", "m", ""), ("changed", "m.n", "1:1/1:1")])

    def test_a_parent_that_is_a_residual_takes_its_children(self):
        # I3: `l.a` at 1:1 has no counterpart list item and its list differs
        # in item count, so it is a residual and `l.a.x` under it is not stated.
        ev = read("package p\nl: [{a: {x: 1}}, {a: {y: 2}}]\n", "package p\nl: [{a: {x: 1}}, {a: {y: 2}}, {}]\n")
        self.assertEqual([e for e in ev.entries() if e[1].startswith("l.a")], [])
        # The clause reaches names that are not indexed too: `a` is refused
        # after (the userinfo rule rewrote its label), so `a` before is a
        # residual and LX-74h's `removed a.x` is taken back.
        b, a = "package p\na: {x: 1}\n", 'package p\n"u:p@a": {}\n'
        self.assertEqual(entries(read(b, a, w.LX74H)), [("removed", "a.x", "")])
        self.assertEqual(entries(read(b, a)), [])
        self.assertEqual(read(b, a).reason(0, "a.x"), "V-Q4 parent a residual")

    def test_imports_keep_a_name_from_being_indexed(self):
        ev = read('package p\nimport "list"\nl: [{list: 1}, {list: 2}]\n', 'package p\nimport "list"\nl: [{list: 1}, {list: 3}]\n')
        self.assertEqual(ev.reason(0, "l.list"), "")
        ev = read('package p\n[{list: 1}, {list: 2}]\n', 'package p\nimport "list"\nlist: 1\n')
        self.assertEqual(ev.reason(1, "list"), "V-Q1(b) another symbol or a field outside lists")


@unittest.skipUnless(RUNTIME, "LX74H_RUNTIME not set")
class OwedFixtures(unittest.TestCase):
    """The two shapes F152-R7 owes, on the pinned cue v0.16.1."""

    @classmethod
    def setUpClass(cls):
        with tempfile.TemporaryDirectory() as tmp:
            cls.got = w.fixtures(str(Path(RUNTIME).resolve() / "cue-v0.16.1"), Path(tmp) / "w")

    def cue(self, name, n):
        row = self.got[name]["cue"][n]
        return row["exit"], row["stderr"]

    def test_value_alias_on_a_list_parses_and_is_not_placed(self):
        for name in ("alias-on-a-list.cue", "alias-on-a-list-referenced.cue"):
            row = self.got[name]
            self.assertEqual(self.cue(name, 0), (0, ""), name)
            for n in (1, 2):
                code, err = self.cue(name, n)
                self.assertEqual(code, 1, name)
                self.assertIn("unreferenced alias or let clause X", err, name)
            self.assertEqual(row["native side"], "eligible", name)
            self.assertEqual([(x["placed"], x["cause"]) for x in row["lists"]], [(False, "A2 value alias")], name)
        self.assertIn('reference "X" not found', self.cue("alias-on-a-list-referenced.cue", 1)[1])

    def test_try_list_item_is_a_syntax_error(self):
        for n in (0, 1, 2):
            code, err = self.cue("try-list-item.cue", n)
            self.assertEqual(code, 1)
            self.assertIn("missing ',' in list literal", err)
        self.assertEqual(self.got["try-list-item.cue"]["native side"], "gap-syntax")

    def test_try_clause_needs_the_experiment(self):
        for name in ("try-after-for.cue", "try-struct.cue"):
            self.assertEqual(self.cue(name, 0), (0, ""), name)
            for n in (1, 2):
                code, err = self.cue(name, n)
                self.assertEqual(code, 1, name)
                self.assertIn("try clause requires the try experiment", err, name)
            self.assertEqual(self.got[name]["native side"], "eligible", name)
        self.assertEqual([(x["placed"], x["dynamic"]) for x in self.got["try-after-for.cue"]["lists"]],
                         [(True, False), (True, True)])
        self.assertEqual([(x["placed"], x["cause"]) for x in self.got["try-struct.cue"]["lists"]],
                         [(False, "C5 a comprehension clause or a let value")])


@unittest.skipUnless(RUNTIME, "LX74H_RUNTIME not set")
class LegacySwitch(unittest.TestCase):
    """With every switch off the engine gives the sizing's answered endpoints."""

    CASES = (
        ("l: [{n: 1}, {n: 2}]", "l: [{n: 1}, {n: 3}]"),
        ("l: [{n: 1}, {n: 2}]", "l: [{n: 1}, {n: 2}, {n: 3}]"),
        ("l: [{n: 1}, {n: 2}, ...]", "l: [{n: 1}, {n: 3}, ...]"),
        ("a: l: [{n: 1}, {n: 2}]\na: x: 1", "a: l: [{n: 1}, {n: 3}]\na: x: 1"),
        ("l: [{s: {m: [{x: 1}, {x: 2}]}}, {s: {}}]", "l: [{s: {m: [{x: 1}, {x: 5}]}}, {s: {}}]"),
        ("l: [{s: {m: 1}}, {s: {}}]", "l: [{s: {m: 2}}, {s: {}}]"),
        ("l: [{n: 1}, {n: 2}]", "l: [{n: 1} | {n: 5}, {n: 2}]"),
        ("a: [{b: {c: 1}}, {b: {c: 2}}]", "a: [{b: [{c: 1}]}, {b: [{c: 2}]}]"),
        ("a: {\n\tlet c = list.Concat([[{n: 1}], [{n: 2}]])\n\t[{n: 3}, {n: 4}]\n}",
         "a: {\n\tlet c = list.Concat([[{n: 1}], [{n: 2}]])\n\t[{n: 3}, {n: 5}]\n}"),
        ('"l[0]": {a: 1}\nl: [{a: 1}, {a: 2}]', '"l[0]": {a: 2}\nl: [{a: 1}, {a: 3}]'),
        ("m: [[{n: 1}], [{n: 2}]]", "m: [[{n: 1}], [{n: 2}, {n: 3}]]"),
        ("l: [{a: {x: 1}}, {a: {y: 2}}]", "l: [{a: {x: 1}}, {a: {y: 2}}, {}]"),
    )

    def test_legacy_equals_the_sizing(self):
        for before, after in self.CASES:
            b, a = f"package p\n{before}\n", f"package p\n{after}\n"
            for withhold, cfg in ((True, w.LEGACY), (False, w.LEGACY_UNWITHHELD)):
                self.assertEqual(read(b, a, cfg).answered()[0], legacy_sizing(b, a, withhold), (before, withhold))

    def test_no_candidates_is_lx74h(self):
        for before, after in self.CASES:
            b, a = f"package p\n{before}\n", f"package p\n{after}\n"
            bs, as_ = sides(b, a)
            self.assertEqual(read(b, a, w.LX74H).answered()[0], len(rules.compare(bs, as_)["answered_eq"]), before)

    def test_switches_end_at_the_note(self):
        self.assertEqual(w.SWITCHES[0][1], w.LEGACY)
        self.assertEqual(w.SWITCHES[-1][1], w.FINAL)


if __name__ == "__main__":
    unittest.main()
