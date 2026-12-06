"""T60-R6 controls for conditional module writes in the frozen witness."""
import unittest

from native_history import parse
from prepare import expected


class WrittenOccurrenceTest(unittest.TestCase):
    def test_direct_change_with_conditional_rebinding(self):
        before = b"value = 0\nif enabled:\n    value = 2\n"
        after = b"value = 1\nif enabled:\n    value = 2\n"
        self.check_repeat(before, after, [2, 2])

    def test_direct_addition_after_two_conditional_writes(self):
        sentinel = b"def sentinel():\n    return 0\n"
        before = sentinel + b"if enabled:\n    value = 0\nelse:\n    value = 1\n"
        after = sentinel + b"value = 2\n"
        self.check_repeat(before, after, [2, 1])

    def check_repeat(self, before, after, counts):
        left, right = [self.parse_usable(raw) for raw in (before, after)]
        entries, _, repeated, _, identities, residuals = expected(left, right, True, ([], []))
        self.assertFalse(entries)
        self.assertEqual(repeated, counts)
        self.assertEqual(identities, [{"kind": "PythonVar", "name": "value"}])
        self.assertEqual(residuals["unknown-occurrence"], counts)
        for rows in (left, right):
            for row in rows:
                if "conditional" in row.tags:
                    self.assertIsNone(row.regions)

    def test_scopes_and_uninitialized_annotations_do_not_create_module_writes(self):
        records = self.parse_usable(
            b"value = 0\n"
            b"def f():\n    if enabled:\n        value = 1\n"
            b"class C:\n    if enabled:\n        value = 2\n"
            b"if enabled:\n    value: int\n"
        )
        values = [row for row in records if row.name == "value"]
        self.assertEqual(len(values), 1)
        self.assertIsNotNone(values[0].regions)

    def test_tuple_counts_only_bare_top_level_written_names(self):
        for target, expected_names in (
            ("left, right", ["left", "right"]),
            ("left, (right)", ["left"]),
            ("(left), right", ["right"]),
            ("(left, right)", []),
            ("left, *right", ["left"]),
        ):
            with self.subTest(target=target):
                raw = f"def f():\n    pass\nif enabled:\n    {target} = value\n".encode()
                occurrences = self.parse_usable(raw)
                self.assertEqual([r.name for r in occurrences if r.shape == "assignment"], expected_names)

    def test_shared_target_blocks_a_false_removal(self):
        sentinel = b"def sentinel():\n    return 0\n"
        old = self.parse_usable(sentinel + b"value = 1\n")
        new = self.parse_usable(sentinel + b"value = other = 1\n")
        entries, _, _, _, _, residuals = expected(old, new, True, ([], []))
        self.assertFalse(entries)
        self.assertEqual(residuals["no-fingerprint"], [1, 1])
        self.assertEqual([r.name for r in new if r.shape == "assignment"], ["value"])

    def test_same_name_kind_boundary_with_incomplete_context(self):
        old = self.parse_usable(b"if enabled:\n    target = 0\ndef target():\n    return 1\n")
        new = self.parse_usable(b"target = 0\n")
        entries, _, _, boundaries, _, residuals = expected(old, new, True, ([], []))
        self.assertFalse(entries)
        self.assertEqual(boundaries, [{"kind": "PythonFunc", "name": "target"}])
        self.assertEqual(residuals["kind-changed"], [1, 0])
        self.assertEqual(residuals["no-fingerprint"], [1, 1])

    def test_different_kind_with_exact_context_can_remove_and_add(self):
        old = self.parse_usable(b"def target():\n    return 1\n")
        new = self.parse_usable(b"target = 0\n")
        entries, _, _, boundaries, _, _ = expected(old, new, True, ([], []))
        self.assertEqual(sorted(r["change"] for r in entries), ["added", "removed"])
        self.assertFalse(boundaries)

    def parse_usable(self, raw):
        records, refused, unusable = parse(raw, "ok")
        self.assertIsNone(refused)
        self.assertIsNone(unusable)
        return records


if __name__ == "__main__":
    unittest.main()
