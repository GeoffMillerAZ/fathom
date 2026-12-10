"""Fixtures for the LX-74v index-path and count-equality rules.

The revision fixtures need the digest-bound runtime: LX74H_RUNTIME names a
directory holding cue-v0.16.1 and native-lsp (runtime-artifacts.sha256 in
lx74b-holdout). They are skipped without it. The element alignment
fixtures need nothing.
"""
import os
from pathlib import Path
import unittest

import v
import count
import test_rules

RUNTIME = os.environ.get("LX74H_RUNTIME")


def read(before, after, path="p/x.cue"):
    raws = (before.encode(), after.encode())
    natives = count.Natives(test_rules.receipts([(path, r) for r in raws if r]),
                            str(Path(RUNTIME).resolve() / "cue-v0.16.1"))
    return v.revision(*(natives.side(path, r) for r in raws))


def paths(rev, side="before"):
    """(name, indexed path, unique) of the list-element endpoints on a side."""
    return sorted((e.name, e.indexed, e.unique) for e in rev.endpoints if e.side == side)


def counts(rev, side="before"):
    return sorted((e.indexed, e.count) for e in rev.endpoints if e.side == side and e.unique)


def details(rev, side="before"):
    return sorted((e.indexed, e.count, e.detail) for e in rev.endpoints if e.side == side and e.unique)


NONE = {"equal": 0, "changed": 0, "added": 0, "removed": 0}


@unittest.skipUnless(RUNTIME, "LX74H_RUNTIME not set")
class IndexPath(unittest.TestCase):
    def test_sibling_elements(self):
        r = read('package p\nl: [{name: "a", port: 1}, {name: "b"}]\n', "")
        self.assertEqual(paths(r), [("l.name", "l[0].name", True), ("l.name", "l[1].name", True)])

    def test_nested_lists_index_every_level(self):
        r = read("package p\nm: [[{n: 1}], [{n: 2}, {n: 3}]]\n", "")
        self.assertEqual([p for _, p, _ in paths(r)], ["m[0][0].n", "m[1][0].n", "m[1][1].n"])

    def test_index_after_its_label(self):
        r = read("package p\na: b: [{n: 1}, {n: 2}]\n", "")
        self.assertEqual([p for _, p, _ in paths(r)], ["a.b[0].n", "a.b[1].n"])
        r = read("package p\nl: [{s: {n: 1}}, {s: {n: 2}}]\n", "")
        self.assertEqual([p for _, p, _ in paths(r)], ["l[0].s", "l[1].s", "l[0].s.n", "l[1].s.n"])
        r = read("package p\nl: [{m: [{n: 1}, {n: 2}]}, {m: []}]\n", "")
        self.assertEqual([p for _, p, _ in paths(r)], ["l[0].m", "l[1].m", "l[0].m[0].n", "l[0].m[1].n"])

    def test_one_element_written_twice_stays_repeated(self):
        r = read("package p\nl: [{n: 1} | {n: 2}]\n", "")
        self.assertEqual(paths(r), [("l.n", "l[0].n", False), ("l.n", "l[0].n", False)])

    def test_written_item_position(self):
        # A comprehension is one written item. A list item ends at a written
        # comma (the pinned formatter refuses a newline alone in a list).
        r = read("package p\nl: [for x in y {n: x}, {n: 2}]\ny: [1]\n", "")
        self.assertEqual([p for _, p, _ in paths(r)], ["l[0].n", "l[1].n"])
        r = read("package p\nl: [\n\t{n: 1}, // c\n\t{n: 2}\n]\n", "")
        self.assertEqual([p for _, p, _ in paths(r)], ["l[0].n", "l[1].n"])

    def test_top_level_list_and_imports(self):
        # A list at the file level indexes before the first label. An import
        # is counted with the fields, so a field named like it repeats.
        r = read('package p\n[{list: 1}, {list: 2}]\n', 'package p\nimport "list"\nlist: 1\n')
        self.assertEqual(paths(r), [("list", "[0].list", True), ("list", "[1].list", True)])
        self.assertEqual([(e.indexed, e.why) for e in r.endpoints if e.side == "after"],
                         [("list", "no enclosing list")])

    def test_other_side_counts_too(self):
        # The name repeats only before; the single after occurrence is an endpoint too.
        r = read("package p\nl: [{n: 1}, {n: 2}]\n", "package p\nl: [{n: 1}]\n")
        self.assertEqual(paths(r, "after"), [("l.n", "l[0].n", True)])


class IndexedName(unittest.TestCase):
    def test_index_joins_after_its_label(self):
        self.assertEqual(v.indexed_name(["a", "b", "n"], [(2, 1)]), "a.b[1].n")
        self.assertEqual(v.indexed_name(["n"], [(0, 0), (0, 2)]), "[0][2].n")

    def test_index_below_the_written_path_is_not_placed(self):
        # A list deeper than the field's own path has no place in its name.
        self.assertIsNone(v.indexed_name(["n"], [(1, 0)]))
        self.assertIsNone(v.indexed_name(["a", "n"], [(1, 0), (2, 1)]))


@unittest.skipUnless(RUNTIME, "LX74H_RUNTIME not set")
class CountEquality(unittest.TestCase):
    def test_equal_count(self):
        r = read("package p\nl: [{n: 1}, {n: 2}]\n", "package p\nl: [{n: 1}, {n: 3}]\n")
        self.assertEqual(counts(r), [("l[0].n", "equal"), ("l[1].n", "equal")])

    def test_count_differs(self):
        r = read("package p\nl: [{n: 1}, {n: 2}]\n", "package p\nl: [{n: 0}, {n: 1}, {n: 2}]\n")
        self.assertEqual(counts(r), [("l[0].n", "differs"), ("l[1].n", "differs")])

    def test_every_enclosing_level(self):
        # Outer counts equal, inner counts differ: the inner endpoints differ.
        r = read("package p\nm: [[{n: 1}], [{n: 2}]]\n", "package p\nm: [[{n: 1}], [{n: 2}, {n: 3}]]\n")
        self.assertEqual(counts(r), [("m[0][0].n", "equal"), ("m[1][0].n", "differs")])
        # Inner counts equal, outer counts differ: every endpoint differs.
        r = read("package p\nm: [[{n: 1}], [{n: 2}]]\n", "package p\nm: [[{n: 1}], [{n: 2}], []]\n")
        self.assertEqual(counts(r), [("m[0][0].n", "differs"), ("m[1][0].n", "differs")])

    def test_written_items(self):
        # A trailing comma adds no element; scalars and an empty list count.
        r = read("package p\nl: [{n: 1}, {n: 2},]\n", "package p\nl: [\n\t{n: 1},\n\t{n: 2},\n]\n")
        self.assertEqual(counts(r), [("l[0].n", "equal"), ("l[1].n", "equal")])

    def test_list_absent_or_ambiguous(self):
        r = read("package p\nl: [{n: 1}, {n: 2}]\n", "package p\nl: {n: 1}\n")
        self.assertEqual(counts(r), [("l[0].n", "absent"), ("l[1].n", "absent")])
        r = read("package p\nl: [{n: 1}, {n: 2}]\n", "package p\nl: [{n: 1}, {n: 2}] | [{n: 3}, {n: 4}]\n")
        self.assertEqual(counts(r), [("l[0].n", "unidentified"), ("l[1].n", "unidentified")])

    def test_list_written_twice_on_its_side(self):
        r = read("package p\nl: [{n: 1}, {n: 2}]\nl: [...#T]\n#T: {n: int}\n", "package p\nl: [{n: 1}, {n: 2}]\n")
        self.assertEqual(details(r), [("l[0].n", "unidentified", "written twice on its side"),
                                      ("l[1].n", "unidentified", "written twice on its side")])
        self.assertEqual(details(r, "after"), [("l[0].n", "unidentified", "written twice on the other side"),
                                               ("l[1].n", "unidentified", "written twice on the other side")])

    def test_list_off_the_field_value_has_no_written_path(self):
        # A list in a let value, a comprehension clause, a call argument or an
        # interpolation is not the value of the field it is written under.
        b = "package p\na: {\n\tlet c = list.Concat([[{n: 1}], [{n: 2}]])\n\t[{n: 3}, {n: 4}]\n}\n"
        r = read(b, b.replace("n: 4", "n: 5"))
        why = "let value, clause source, call argument or interpolation"
        self.assertEqual(details(r), [("a[0].n", "equal", ""), ("a[0][0].n", "unidentified", why),
                                      ("a[1].n", "equal", ""), ("a[1][0].n", "unidentified", why)])
        self.assertEqual(r.admitted["equal-count"], {"equal": 1, "changed": 1, "added": 0, "removed": 0})
        b = "package p\nl: [for x in [{n: 1}, {n: 2}] {m: x}]\n"
        r = read(b, b)
        self.assertEqual(details(r), [("l[0][0].n", "unidentified", why), ("l[0][1].n", "unidentified", why)])
        r = read('package p\na: "\\([{n: 1}, {n: 2}][0].n)"\n', "")
        self.assertEqual(details(r), [("a[0].n", "unidentified", why), ("a[1].n", "unidentified", why)])

    def test_dynamic_items(self):
        # Equal written counts in a list with a comprehension, let or `...` item:
        # counted, and left out of the static sensitivity row.
        r = read("package p\nl: [{n: 1}, {n: 2}, ...]\n", "package p\nl: [{n: 1}, {n: 2}, ...]\n")
        self.assertEqual(r.dynamic, 4)
        self.assertEqual(r.admitted["equal-count, Q4 kept"], {"equal": 2, "changed": 0, "added": 0, "removed": 0})
        self.assertEqual(r.admitted["static equal-count, Q4 kept"], NONE)
        r = read("package p\nl: [{n: 1}, {n: 2}]\n", "package p\nl: [{n: 1}, {n: 3}]\n")
        self.assertEqual(r.dynamic, 0)
        self.assertEqual(r.admitted["static equal-count, Q4 kept"], r.admitted["equal-count, Q4 kept"])

    def test_admission(self):
        r = read("package p\nl: [{n: 1}, {n: 2}]\n", "package p\nl: [{n: 1}, {n: 3}]\n")
        self.assertEqual(r.admitted["all"], {"equal": 1, "changed": 1, "added": 0, "removed": 0})
        self.assertEqual(r.admitted["equal-count"], r.admitted["all"])
        r = read("package p\nl: [{n: 1}, {n: 2}]\n", "package p\nl: [{n: 1}, {n: 2}, {n: 3}]\n")
        self.assertEqual(r.admitted["all"], {"equal": 2, "changed": 0, "added": 1, "removed": 0})
        self.assertEqual(r.admitted["equal-count"], {"equal": 0, "changed": 0, "added": 0, "removed": 0})
        self.assertEqual([(lst.key, lst.before, lst.after) for lst in r.unequal], [("l", 2, 3)])
        # An indexed path written twice on the other side answers nothing.
        r = read("package p\nl: [{n: 1}, {n: 2}]\n", "package p\nl: [{n: 1} | {n: 5}, {n: 2}]\n")
        self.assertEqual(r.admitted["all"], {"equal": 1, "changed": 0, "added": 0, "removed": 0})

    def test_admission_with_q4_kept(self):
        # Q4 kept: the endpoint's own label is attested and every field above it
        # passes Q4, a V1 list-element endpoint counting as identified.
        r = read("package p\na: l: [{n: 1}, {n: 2}]\na: x: 1\n", "package p\na: l: [{n: 1}, {n: 3}]\na: x: 1\n")
        self.assertEqual(r.admitted["equal-count"], {"equal": 1, "changed": 1, "added": 0, "removed": 0})
        self.assertEqual(r.admitted["equal-count, Q4 kept"], {"equal": 0, "changed": 0, "added": 0, "removed": 0})
        self.assertEqual(r.refused["equal-count"], {"parent repeated: chain reopened": 4})
        r = read("package p\nl: [{s: {m: [{x: 1}, {x: 2}]}}, {s: {}}]\n",
                 "package p\nl: [{s: {m: [{x: 1}, {x: 5}]}}, {s: {}}]\n")
        self.assertEqual(r.admitted["equal-count, Q4 kept"], {"equal": 2, "changed": 2, "added": 0, "removed": 0})
        r = read("package p\n{l: [{n: 1}, {n: 2}]}\n", "package p\n{l: [{n: 1}, {n: 3}]}\n")
        self.assertEqual(r.admitted["all, Q4 kept"], {"equal": 0, "changed": 0, "added": 0, "removed": 0})
        self.assertEqual(r.refused["all"], {"file level not plain (Q10)": 4})

    def test_fields_under_v1_endpoints(self):
        # A field Q4 refused only under a list-element repeat, answered by name
        # once the V1 endpoint above it is identified (a context row, not V3).
        r = read("package p\nl: [{s: {m: 1}}, {s: {}}]\n", "package p\nl: [{s: {m: 2}}, {s: {}}]\n")
        self.assertEqual(r.admitted["under: all, Q4 kept"], {"equal": 0, "changed": 1, "added": 0, "removed": 0})
        self.assertEqual(r.admitted["under: equal-count, Q4 kept"], r.admitted["under: all, Q4 kept"])
        r = read("package p\nl: [{s: {m: 1}}, {s: {}}]\n", "package p\nl: [{s: {m: 2}}, {s: {}}, {s: {}}]\n")
        self.assertEqual(r.admitted["under: all, Q4 kept"], {"equal": 0, "changed": 1, "added": 0, "removed": 0})
        self.assertEqual(r.admitted["under: equal-count, Q4 kept"], {"equal": 0, "changed": 0, "added": 0, "removed": 0})


class Alignment(unittest.TestCase):
    def test_append_is_named(self):
        self.assertEqual(v.align(["a", "b", "c"], ["a", "b", "c", "d"]),
                         {"class": "index pairing names it", "shifted": 0, "index changed": 0})
        self.assertEqual(v.align(["a", "b", "c"], ["a", "x", "c", "d"]),
                         {"class": "index pairing names it", "shifted": 0, "index changed": 1})

    def test_no_element_kept_equal(self):
        # Every element rewritten: nothing a shift could be measured on.
        self.assertEqual(v.align(["a", "b"], ["x", "y", "z"]),
                         {"class": "no element kept equal", "shifted": 0, "index changed": 2})
        self.assertEqual(v.align(["a"], []), {"class": "no element kept equal", "shifted": 0, "index changed": 0})

    def test_insert_shifts_every_later_element(self):
        self.assertEqual(v.align(["a", "b", "c"], ["x", "a", "b", "c"]),
                         {"class": "shift", "shifted": 3, "index changed": 3})
        self.assertEqual(v.align(["a", "b", "c", "d"], ["a", "c", "d"]),
                         {"class": "shift", "shifted": 2, "index changed": 2})


if __name__ == "__main__":
    unittest.main()
